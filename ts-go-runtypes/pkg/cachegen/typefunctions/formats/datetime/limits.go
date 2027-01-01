package datetime

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const day = 24 * time.Hour

// valueSet is a format's values in time order, and how a limit reads.
type valueSet struct {
	// read gives the earliest and latest time a limit can stand for; ok is false when unsure.
	read func(limit string) (earliest, latest time.Time, ok bool)
	// next is the first value at or after moment, false when none.
	next func(moment time.Time) (time.Time, bool)
	// tick is the smallest distance between two limits.
	tick time.Duration
	// relative says how `now` limits compare.
	relative relativeScale
	// utc is the Go layout that shows a limit with an offset in UTC; empty for none.
	utc string
}

// show is a limit as written, with its time in UTC when an offset moves it: two limits may look in order and not be.
func (values valueSet) show(key, limit string) string {
	text := fmt.Sprintf("`%s: %q`", key, limit)
	if _, offset, _ := stripTimeZone(limit); offset == 0 || values.utc == "" {
		return text
	}
	at, _, _ := values.read(limit)
	return text + " (" + at.Format(values.utc) + ")"
}

// relativeScale is the shortest and longest step of a `now` limit, cut to what the layout writes.
// With a zero step only equal limits compare, such as for a layout that can wrap (MM-DD, mm:ss).
type relativeScale struct {
	shortStep, longStep time.Duration
	// shortDay and longDay differ where a day can hold a clock change.
	shortDay, longDay time.Duration
	// between: values can lie between two neighbouring steps.
	between bool
}

// limitMessages reports limits that no value fits, whatever the moment `now` is.
func limitMessages(params map[string]any, label string, values valueSet) []string {
	lowerKey, lower, lowerExclusive := edge(params, "min", "gt")
	upperKey, upper, upperExclusive := edge(params, "max", "lt")
	veryFirst, _ := values.next(time.Date(-400000, 1, 1, 0, 0, 0, 0, time.UTC))
	first := veryFirst
	if start, _, ok := values.read(lower); lowerKey != "" && ok {
		if lowerExclusive {
			start = start.Add(values.tick)
		}
		next, found := values.next(start)
		if !found {
			return []string{label + ": no value fits " + values.show(lowerKey, lower)}
		}
		first = next
	}
	if upperKey == "" {
		return nil
	}
	sameOne := lower == upper && (lowerExclusive || upperExclusive)
	if lowerKey != "" && (sameOne || relativesNeverFit(lower, upper, lowerExclusive, upperExclusive, values.relative)) {
		return []string{label + ": no value fits both " + values.show(lowerKey, lower) + " and " + values.show(upperKey, upper)}
	}
	_, end, ok := values.read(upper)
	if !ok {
		return nil
	}
	if upperExclusive {
		end = end.Add(-values.tick)
	}
	if !first.After(end) {
		return nil
	}
	if lowerKey == "" || veryFirst.After(end) {
		return []string{label + ": no value fits " + values.show(upperKey, upper)}
	}
	return []string{label + ": no value fits both " + values.show(lowerKey, lower) + " and " + values.show(upperKey, upper)}
}

// edge is the limit of one side; ValidateParams already refused two.
func edge(params map[string]any, inclusiveKey, exclusiveKey string) (key, limit string, exclusive bool) {
	if limit, ok := stringParam(params, inclusiveKey); ok {
		return inclusiveKey, limit, false
	}
	if limit, ok := stringParam(params, exclusiveKey); ok {
		return exclusiveKey, limit, true
	}
	return "", "", false
}

// relativesNeverFit compares two `now` limits by the most steps the upper can ever be ahead of the lower.
// Months vary in length, so they only count when the lower limit has at least as many.
func relativesNeverFit(lower, upper string, lowerExclusive, upperExclusive bool, scale relativeScale) bool {
	from, okFrom := relativeAmounts(lower)
	to, okTo := relativeAmounts(upper)
	if !okFrom || !okTo {
		return false
	}
	needed := 0.0
	if lowerExclusive {
		needed++
	}
	if upperExclusive {
		needed++
	}
	if from == to {
		return needed > 0
	}
	years, months, days := from.years-to.years, from.months-to.months, to.days-from.days
	months += years * 12
	if scale.shortStep == 0 || months < 0 {
		return false
	}
	// The least days between dates that many months apart: 31 January plus a month can be 3 March.
	monthDays := math.Max(months*30-3, 0)
	if years != 0 {
		monthDays -= 3 // from 29 February, a year and a month end on another day than 13 months
	}
	dayLength := scale.longDay
	if days < 0 {
		dayLength = scale.shortDay
	}
	ahead := days*float64(dayLength) + to.exact - from.exact - monthDays*float64(day)
	step := scale.shortStep
	if ahead < 0 {
		step = scale.longStep
	}
	if scale.between {
		needed = math.Min(needed, 1)
	}
	return math.Ceil(ahead/float64(step)) < needed
}

// amounts is a `now` limit in signed parts; exact is its hours, minutes and seconds, in nanoseconds.
type amounts struct{ years, months, days, exact float64 }

func (parts *amounts) addDate(designator byte, count float64) {
	switch designator {
	case 'Y':
		parts.years += count
	case 'M':
		parts.months += count
	case 'W':
		parts.days += count * 7
	case 'D':
		parts.days += count
	}
}

func (parts *amounts) addTime(designator byte, count float64) {
	switch designator {
	case 'H':
		parts.exact += count * float64(time.Hour)
	case 'M':
		parts.exact += count * float64(time.Minute)
	case 'S':
		parts.exact += count * float64(time.Second)
	}
}

func (parts amounts) times(sign float64) amounts {
	return amounts{years: parts.years * sign, months: parts.months * sign, days: parts.days * sign, exact: parts.exact * sign}
}

// relativeAmounts: ok is false for a fixed or invalid limit, or one too large to count exactly.
func relativeAmounts(limit string) (parts amounts, ok bool) {
	parsed, isRelative, message := parseRelative(limit)
	parts = parsed.amounts
	const most = 1_000_000
	fits := math.Abs(parts.years) <= most && math.Abs(parts.months) <= most && math.Abs(parts.days) <= most &&
		math.Abs(parts.exact) <= most*float64(time.Hour)
	return parts, isRelative && message == "" && fits
}

// timeGrid is what a time layout can write in one day: every step up to last.
// ISO has no last: it takes any number of fraction digits, and a leap second.
type timeGrid struct {
	step, last time.Duration
	endless    bool
}

func timeGridOf(layout string) timeGrid {
	switch layout {
	case "":
		return timeGrid{step: day}
	case "HH:mm:ss[.mmm]":
		return timeGrid{step: time.Millisecond, last: day - time.Millisecond}
	case "HH:mm:ss":
		return timeGrid{step: time.Second, last: day - time.Second}
	case "HH:mm":
		return timeGrid{step: time.Minute, last: day - time.Minute}
	case "HH":
		return timeGrid{step: time.Hour, last: day - time.Hour}
	case "mm:ss":
		return timeGrid{step: time.Second, last: time.Hour - time.Second}
	case "mm":
		return timeGrid{step: time.Minute, last: time.Hour - time.Minute}
	case "ss":
		return timeGrid{step: time.Second, last: time.Minute - time.Second}
	}
	return timeGrid{step: time.Millisecond, endless: true}
}

func (grid timeGrid) wraps() bool { return !grid.endless && grid.last < day-time.Hour && grid.last > 0 }

// dateGrid is the first and last date a layout can write; months and days are the step between two.
type dateGrid struct {
	first, last  time.Time
	months, days int
}

func dateGridOf(kind boundKind, layout string) dateGrid {
	if kind == timeKind {
		midnight := time.UnixMilli(0).UTC()
		return dateGrid{first: midnight, last: midnight}
	}
	switch layout {
	case "MM-DD", "DD-MM":
		return dateGrid{first: date(defaultFillYear, 1, 1), last: date(defaultFillYear, 12, 31), days: 1}
	case "YYYY-MM":
		return dateGrid{first: date(0, 1, 1), last: date(9999, 12, 1), months: 1}
	}
	return dateGrid{first: date(0, 1, 1), last: date(9999, 12, 31), days: 1}
}

func date(year, month, dayOfMonth int) time.Time {
	return time.Date(year, time.Month(month), dayOfMonth, 0, 0, 0, 0, time.UTC)
}

// textValues must read a limit as the emitted check does.
func textValues(kind boundKind, layout boundLayout) valueSet {
	dates := dateGridOf(kind, layout.date)
	times := timeGridOf(layout.time)
	if kind == dateTimeKind && times.endless {
		dates.first = dates.first.Add(time.Minute - day) // an offset up to +23:59 puts the first date's midnight earlier
	}
	set := valueSet{
		tick: time.Millisecond,
		next: func(moment time.Time) (time.Time, bool) { return nextText(moment, dates, times) },
		utc:  "2006-01-02T15:04:05.999Z",
	}
	if kind == timeKind {
		set.utc = "15:04:05.999Z"
	}
	set.read = func(limit string) (time.Time, time.Time, bool) {
		if parts, isRelative := relativeAmounts(limit); isRelative && kind == timeKind {
			if times.wraps() {
				return time.Time{}, time.Time{}, false
			}
			// Now is any time of the day, and the emitted check does not wrap the sum at midnight.
			earliest := dates.first.Add(time.Duration(parts.exact))
			return earliest.Truncate(times.step), earliest.Add(day - time.Millisecond).Truncate(times.step), true
		}
		key, ok := comparableLiteral(limit, kind, layout)
		at := time.UnixMilli(int64(key)).UTC()
		return at, at, ok
	}
	set.relative = relativeScale{shortDay: day, longDay: day}
	switch {
	case times.wraps(), dates.last.Year() == defaultFillYear:
	case layout.date != "YYYY-MM":
		set.relative.shortStep, set.relative.longStep = times.step, times.step
	case layout.time == "":
		set.relative.shortStep, set.relative.longStep = 28*day, 31*day
	}
	return set
}

func nextText(moment time.Time, dates dateGrid, times timeGrid) (time.Time, bool) {
	if moment.Before(dates.first) {
		return dates.first, true
	}
	current := dates.last
	if moment.Before(dates.last) {
		current = date(moment.Year(), int(moment.Month()), moment.Day())
		if dates.months > 0 {
			current = date(moment.Year(), int(moment.Month()), 1)
		}
	}
	if times.endless {
		return moment, true
	}
	offset := moment.Sub(current)
	if rest := offset % times.step; rest > 0 {
		offset += times.step - rest
	}
	if offset <= times.last {
		return current.Add(offset), true
	}
	next := current.AddDate(0, dates.months, dates.days)
	return next, next.After(current) && !next.After(dates.last)
}

// instantValues: a native Date holds any millisecond.
func instantValues() valueSet {
	set := textValues(dateTimeKind, instantLayout)
	set.next = func(moment time.Time) (time.Time, bool) { return moment, true }
	return set
}

// nestedLimits: nothing checks a limit inside the date or time half of a date-time.
func nestedLimits(params map[string]any, label string) []string {
	var messages []string
	for _, half := range []string{"date", "time"} {
		nested, _ := params[half].(map[string]any)
		for _, key := range boundSpellings {
			if _, ok := nested[key]; ok {
				messages = append(messages, label+": `"+key+"` inside `"+half+"` is not checked: write it next to `"+half+"`, on the whole date-time")
				break
			}
		}
	}
	return messages
}

// yearWithoutPlace rejects a limit outside the year 2000, the year of every value whose layout writes none.
func yearWithoutPlace(params map[string]any, label string, layout boundLayout) []string {
	if layout.date != "MM-DD" && layout.date != "DD-MM" {
		return nil
	}
	var messages []string
	for _, bound := range boundOps {
		limit, ok := stringParam(params, bound.key)
		if ok && isValidLiteral(limit, dateTimeKind, layout) && !strings.HasPrefix(limit, strconv.Itoa(defaultFillYear)+"-") {
			messages = append(messages, fmt.Sprintf("%s: `%s: %q` has a year, but `%s` has no place for one: write the year as %d",
				label, bound.key, limit, layout.date, defaultFillYear))
		}
	}
	return messages
}

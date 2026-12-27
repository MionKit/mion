package datetime

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const day = 24 * time.Hour

// valueSet is what limitMessages needs to know of a format: its values in time order, and how a limit reads.
type valueSet struct {
	// read gives the earliest and latest time a limit can stand for; ok is false when that is not certain.
	read func(limit string) (earliest, latest time.Time, ok bool)
	// next is the first value at or after t, false when there is none.
	next func(t time.Time) (time.Time, bool)
	// tick is the smallest distance between two limits.
	tick time.Duration
	// relative says how `now` limits compare with each other.
	relative relativeScale
}

// relativeScale is the size of one step of a `now` limit after it is cut to what the layout writes, as its shortest and
// longest length. A zero step means that the result can wrap (MM-DD, mm:ss), so only equal limits compare.
type relativeScale struct {
	shortStep, longStep time.Duration
	// shortDay and longDay differ where a day can hold a clock change.
	shortDay, longDay time.Duration
	// between: values can lie between two neighbouring steps.
	between bool
}

// limitMessages reports limits that no value fits, whatever the moment for one relative to now.
func limitMessages(params map[string]any, label string, values valueSet) []string {
	lowerKey, lower, lowerExclusive := edge(params, "min", "gt")
	upperKey, upper, upperExclusive := edge(params, "max", "lt")
	first, _ := values.next(time.Date(-400000, 1, 1, 0, 0, 0, 0, time.UTC))
	hasFirst := true
	if start, _, ok := values.read(lower); lowerKey != "" && ok {
		if lowerExclusive {
			start = start.Add(values.tick)
		}
		if first, hasFirst = values.next(start); !hasFirst {
			return []string{fmt.Sprintf("%s: no value fits `%s: %q`", label, lowerKey, lower)}
		}
	}
	if upperKey == "" {
		return nil
	}
	if lowerKey != "" && relativesNeverFit(lower, upper, lowerExclusive, upperExclusive, values.relative) {
		return []string{fmt.Sprintf("%s: no value fits both `%s: %q` and `%s: %q`", label, lowerKey, lower, upperKey, upper)}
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
	if veryFirst, _ := values.next(time.Date(-400000, 1, 1, 0, 0, 0, 0, time.UTC)); lowerKey == "" || veryFirst.After(end) {
		return []string{fmt.Sprintf("%s: no value fits `%s: %q`", label, upperKey, upper)}
	}
	return []string{fmt.Sprintf("%s: no value fits both `%s: %q` and `%s: %q`", label, lowerKey, lower, upperKey, upper)}
}

// edge is the limit written for one side; ValidateParams refuses two before it gets here.
func edge(params map[string]any, inclusiveKey, exclusiveKey string) (key, limit string, exclusive bool) {
	if limit, ok := stringParam(params, inclusiveKey); ok {
		return inclusiveKey, limit, false
	}
	if limit, ok := stringParam(params, exclusiveKey); ok {
		return exclusiveKey, limit, true
	}
	return "", "", false
}

// relativesNeverFit compares two `now` limits by the most steps the upper one can ever be ahead of the lower one.
// Years and months vary in length, so they only count when the lower limit has at least as many of each.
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
	if scale.shortStep == 0 || years < 0 || months < 0 {
		return false
	}
	dayLength := scale.longDay
	if days < 0 {
		dayLength = scale.shortDay
	}
	// Every year has more than 360 days and two dates a month apart more than 27.
	ahead := days*float64(dayLength) + to.exact - from.exact - (years*360+months*27)*float64(day)
	step := scale.shortStep
	if ahead < 0 {
		step = scale.longStep
	}
	if scale.between {
		needed = math.Min(needed, 1)
	}
	return math.Ceil(ahead/float64(step)) < needed
}

// amounts is a `now` limit in signed parts; exact holds the hours, minutes and seconds, in nanoseconds.
type amounts struct{ years, months, days, exact float64 }

// relativeAmounts reads a limit parseRelative accepts; ok is false for a fixed one, or one too large to count exactly.
func relativeAmounts(limit string) (parts amounts, ok bool) {
	parsed, isRelative, message := parseRelative(limit)
	if !isRelative || message != "" {
		return amounts{}, false
	}
	if parsed.bare {
		return amounts{}, true
	}
	inTime := false
	number := ""
	for _, char := range limit[len("now+P"):] {
		if char >= '0' && char <= '9' {
			number += string(char)
			continue
		}
		if char == 'T' {
			inTime = true
			continue
		}
		count, err := strconv.Atoi(number)
		if err != nil || count > 1_000_000 {
			return amounts{}, false
		}
		number = ""
		value := float64(count * parsed.sign)
		switch {
		case char == 'Y':
			parts.years = value
		case char == 'M' && !inTime:
			parts.months = value
		case char == 'W':
			parts.days += value * 7
		case char == 'D':
			parts.days += value
		case char == 'H':
			parts.exact += value * float64(time.Hour)
		case char == 'M':
			parts.exact += value * float64(time.Minute)
		case char == 'S':
			parts.exact += value * float64(time.Second)
		}
	}
	return parts, true
}

// timeGrid is what a time layout can write in one day: every step up to last. An ISO time has any number of fraction
// digits and a leap second, so it has no last.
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

// dateGrid is the first and last date a layout can write, and the months and days between two of them.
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

// textValues are the values of the string formats, read as the emitted check reads them.
func textValues(kind boundKind, layout boundLayout) valueSet {
	dates := dateGridOf(kind, layout.date)
	times := timeGridOf(layout.time)
	set := valueSet{
		tick: time.Millisecond,
		next: func(t time.Time) (time.Time, bool) { return nextText(t, dates, times) },
	}
	set.read = func(limit string) (time.Time, time.Time, bool) {
		if parts, isRelative := relativeAmounts(limit); isRelative && kind == timeKind {
			if times.wraps() {
				return time.Time{}, time.Time{}, false
			}
			// Now is any time of the day, and the sum is not wrapped into one.
			earliest := dates.first.Add(time.Duration(parts.exact))
			return earliest.Truncate(times.step), earliest.Add(day - time.Millisecond).Truncate(times.step), true
		}
		key, ok := comparableLiteral(limit, kind, layout)
		moment := time.UnixMilli(int64(key)).UTC()
		return moment, moment, ok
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

func nextText(t time.Time, dates dateGrid, times timeGrid) (time.Time, bool) {
	if t.Before(dates.first) {
		return dates.first, true
	}
	current := dates.last
	if t.Before(dates.last) {
		current = date(t.Year(), int(t.Month()), t.Day())
		if dates.months > 0 {
			current = date(t.Year(), int(t.Month()), 1)
		}
	}
	if times.endless {
		return t, true
	}
	// t can be years after the last date, more than a Duration holds.
	if t.Before(current.AddDate(0, 2, 0)) {
		offset := t.Sub(current)
		if rest := offset % times.step; rest > 0 {
			offset += times.step - rest
		}
		if offset <= times.last {
			return current.Add(offset), true
		}
	}
	next := current.AddDate(0, dates.months, dates.days)
	return next, next.After(current) && !next.After(dates.last)
}

// instantValues are the values of a native Date: every millisecond.
func instantValues() valueSet {
	set := textValues(dateTimeKind, instantLayout)
	set.next = func(t time.Time) (time.Time, bool) { return t, true }
	return set
}

// nestedLimits rejects a limit inside the date or time half of a date-time, where nothing checks it.
func nestedLimits(params map[string]any, label string) []string {
	var messages []string
	for _, half := range []string{"date", "time"} {
		nested, _ := params[half].(map[string]any)
		for _, key := range boundSpellings {
			if _, ok := nested[key]; ok {
				messages = append(messages, label+": `"+key+"` inside `"+half+"` is not checked: write it next to `"+half+"`, on the whole date-time")
			}
		}
	}
	return messages
}

// yearWithoutPlace rejects a limit with a year on a layout that writes none: such a value counts as one of the year 2000.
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

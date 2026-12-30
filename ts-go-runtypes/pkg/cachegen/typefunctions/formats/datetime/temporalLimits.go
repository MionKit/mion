package datetime

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// temporalText matches every spelling `from()` takes, and more: a limit it misses throws there.
var temporalText = func() *regexp.Regexp {
	const clock = `\d\d(?::?\d\d(?::?\d\d(?:[.,]\d{1,9})?)?)?`
	const offset = `(?:[Zz]|[+-]` + clock + `)?`
	const date = `(?:[+-]\d{6}|\d{4})-?\d\d(?:-?\d\d)?`
	return regexp.MustCompile(`^(?:` + date + `(?:[Tt ]` + clock + offset + `)?|[Tt]?` + clock + offset + `)(?:\[[^\]]*\])*$`)
}()

// temporalPlain is the only spelling read: date, hour, minute, second, fraction, offset, annotations.
var temporalPlain = regexp.MustCompile(`^(?:(\d{4})-(\d\d)(?:-(\d\d))?)?(?:(?:^|[Tt ])(\d\d):(\d\d)(?::(\d\d)(?:\.(\d{1,9}))?)?([Zz]|[+-]\d\d:\d\d)?)?((?:\[[^\]]*\])*)$`)

// temporalMonth is the year and month a date starts with.
var temporalMonth = regexp.MustCompile(`^(?:[+-]\d{6}|\d{4})-?\d\d`)

type limitReading int

const (
	limitUnsure limitReading = iota
	limitRead
	// limitRefused: `from()` throws on it.
	limitRefused
)

// readTemporalLimit reads a fixed limit; a time zone, which the build cannot look up, leaves a range of times.
func readTemporalLimit(typeName, limit string) (earliest, latest time.Time, reading limitReading) {
	if maybeType(limit) {
		return time.Time{}, time.Time{}, limitUnsure // createJsonSchemaFn works with it
	}
	if !temporalText.MatchString(limit) {
		return time.Time{}, time.Time{}, limitRefused
	}
	match := temporalPlain.FindStringSubmatch(limit)
	if match == nil {
		return time.Time{}, time.Time{}, limitUnsure
	}
	hasDate, hasDay, hasTime := match[1] != "", match[3] != "", match[4] != ""
	offset, annotations := match[8], match[9]
	if !hasTime && !hasDay && typeName == "PlainTime" {
		return time.Time{}, time.Time{}, limitUnsure // 2020-13 is the time 20:20 with the offset -13
	}
	year, month, dayOfMonth := number(match[1]), number(match[2]), 1
	if hasDay {
		dayOfMonth = number(match[3])
	}
	if hasDate && (month < 1 || month > 12 || dayOfMonth < 1 || !validDayForMonth(year, true, month, dayOfMonth) || dayOfMonth > 31) {
		return time.Time{}, time.Time{}, limitRefused
	}
	hour, minute, second := number(match[4]), number(match[5]), min(number(match[6]), 60)
	if hour > 23 || minute > 59 || number(match[6]) > 60 {
		return time.Time{}, time.Time{}, limitRefused
	}
	if second == 60 {
		second = 59 // as from() does
	}
	nanos := number((match[7] + "000000000")[:9])
	clock := time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute + time.Duration(second)*time.Second + time.Duration(nanos)
	isUTC := strings.EqualFold(offset, "Z")
	moment := date(year, month, dayOfMonth).Add(clock)
	switch typeName {
	case "PlainTime":
		if !hasTime || isUTC {
			return time.Time{}, time.Time{}, limitRefused
		}
		moment = time.UnixMilli(0).UTC().Add(clock)
	case "PlainDate", "PlainDateTime":
		if !hasDay || isUTC {
			return time.Time{}, time.Time{}, limitRefused
		}
		if typeName == "PlainDate" {
			moment = date(year, month, dayOfMonth)
		}
	case "PlainYearMonth":
		if !hasDate || isUTC {
			return time.Time{}, time.Time{}, limitRefused
		}
		moment = date(year, month, 1)
	case "Instant", "ZonedDateTime":
		zoned := typeName == "ZonedDateTime"
		if !hasDay || !zoned && offset == "" || zoned && annotations == "" {
			return time.Time{}, time.Time{}, limitRefused
		}
		return zonedRange(moment, offset, zoned, annotations)
	default:
		return time.Time{}, time.Time{}, limitUnsure
	}
	return moment, moment, limitRead
}

// unusedPart is what a fixed limit holds and its type has no use for: `from()` drops it, or moves the limit by it.
func unusedPart(typeName, limit string) string {
	if !temporalText.MatchString(limit) {
		return ""
	}
	text, brackets := limit, ""
	if at := strings.IndexByte(limit, '['); at >= 0 {
		text, brackets = limit[:at], limit[at:]
	}
	// A limit that starts with its `T` is all time.
	date, clock := text, ""
	if at := strings.IndexAny(text, "Tt "); at >= 0 {
		date, clock = text[:at], text[at:]
	} else if typeName == "PlainTime" {
		date, clock = "", text
	}
	offset := ""
	if at := strings.IndexAny(clock, "+-"); at >= 0 {
		offset = clock[at:]
	}
	switch typeName {
	case "PlainDate":
		if clock != "" {
			return clock
		}
	case "PlainYearMonth":
		if month := temporalMonth.FindString(text); month != text {
			return text[len(month):]
		}
	case "PlainTime":
		if date != "" {
			return date
		}
		if offset != "" {
			return offset
		}
	case "PlainDateTime":
		if offset != "" {
			return offset
		}
	}
	if typeName != "ZonedDateTime" {
		return brackets
	}
	zone := strings.IndexByte(brackets, ']') + 1
	if !strings.Contains(brackets[:zone], "=") {
		return brackets[zone:]
	}
	unused := ""
	for _, bracket := range strings.SplitAfter(brackets, "]") {
		if strings.Contains(bracket, "=") {
			unused += bracket
		}
	}
	return unused
}

func zonedRange(wallClock time.Time, offset string, zoned bool, annotations string) (earliest, latest time.Time, reading limitReading) {
	if strings.EqualFold(offset, "Z") || offset == "" && annotations == "[UTC]" {
		return wallClock, wallClock, limitRead
	}
	if offset == "" {
		return wallClock.Add(-27 * time.Hour), wallClock.Add(27 * time.Hour), limitRead
	}
	hours, minutes := number(offset[1:3]), number(offset[4:6])
	if hours > 23 || minutes > 59 {
		return time.Time{}, time.Time{}, limitRefused
	}
	shift := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if offset[0] == '-' {
		shift = -shift
	}
	moment := wallClock.Add(-shift)
	if zoned {
		// Old zones have seconds in their offset, and from() takes it rounded to the minute.
		return moment.Add(-time.Minute), moment.Add(time.Minute), limitRead
	}
	return moment, moment, limitRead
}

// number reads digits a regexp matched; an absent group is 0.
func number(digits string) int {
	value, _ := strconv.Atoi(digits)
	return value
}

// temporalValues: a PlainYearMonth steps by day, as `compare` also reads the day another calendar's month starts on.
func temporalValues(typeName string) valueSet {
	set := valueSet{tick: time.Nanosecond, next: func(moment time.Time) (time.Time, bool) { return moment, true }}
	set.read = func(limit string) (time.Time, time.Time, bool) {
		if strings.HasPrefix(limit, "now") {
			return time.Time{}, time.Time{}, false
		}
		earliest, latest, reading := readTemporalLimit(typeName, limit)
		return earliest, latest, reading == limitRead
	}
	set.relative = relativeScale{shortStep: time.Nanosecond, longStep: time.Nanosecond, shortDay: day, longDay: day}
	switch typeName {
	case "PlainTime":
		midnight := time.UnixMilli(0).UTC()
		set.next = func(moment time.Time) (time.Time, bool) {
			if moment.Before(midnight) {
				return midnight, true
			}
			return moment, moment.Before(midnight.Add(day))
		}
		set.relative = relativeScale{} // add() wraps at midnight
	case "PlainDate", "PlainYearMonth":
		set.next = func(moment time.Time) (time.Time, bool) {
			midnight := date(moment.Year(), int(moment.Month()), moment.Day())
			if midnight.Before(moment) {
				midnight = midnight.AddDate(0, 0, 1)
			}
			return midnight, true
		}
		set.relative.shortStep, set.relative.longStep = day, day
		if typeName == "PlainYearMonth" {
			set.relative.shortStep, set.relative.longStep, set.relative.between = 28*day, 31*day, true
		}
	case "ZonedDateTime":
		set.relative.shortDay, set.relative.longDay = 20*time.Hour, 28*time.Hour
	}
	return set
}

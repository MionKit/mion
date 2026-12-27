// Package datetime holds the date / time / dateTime string-format emitters, kept out of the string package so
// they can share the min/max bound logic, plus the native `Date` format emitter. bounds.go is the codegen-free
// core: it validates a bound string (absolute literal OR a relative `now±P…` ISO-8601 duration) and enforces the
// per-kind component restriction, a date format taking only date components, a time format only time ones.
package datetime

import (
	"strconv"
	"strings"
)

// boundKind selects which duration components and which absolute-literal layouts a bound may use.
type boundKind int

const (
	dateKind boundKind = iota
	timeKind
	dateTimeKind
)

// boundLayout: a date format sets date, a time format time, a dateTime all three.
type boundLayout struct{ date, time, split string }

// instantLayout reads a native Date's bounds.
var instantLayout = boundLayout{date: "ISO", time: "ISO", split: "T"}

// relativeDuration captures which component groups an ISO-8601 duration uses; only presence is needed, to apply
// the per-kind restriction. Ordering invariants are checked while parsing.
type relativeDuration struct {
	sign        int // +1 for now+P…, -1 for now-P…, +1 for bare `now`
	bare        bool
	hasDatePart bool
	hasTimePart bool
	// amounts are the signed parts.
	amounts amounts
	// raw is the original spec, passed verbatim to the runtime pure fn so JS owns the calendar arithmetic.
	raw string
}

// parseRelative parses a `now`, `now+P…`, or `now-P…` spec; isRelative false means the caller treats it as an
// absolute literal. A malformed relative spec answers isRelative true with err set, so the caller emits a
// diagnostic instead of falling through to absolute-literal parsing.
func parseRelative(spec string) (parsed relativeDuration, isRelative bool, err string) {
	if !strings.HasPrefix(spec, "now") {
		return relativeDuration{}, false, ""
	}
	rest := spec[len("now"):]
	if rest == "" {
		return relativeDuration{sign: 1, bare: true, raw: spec}, true, ""
	}
	sign := 0
	switch rest[0] {
	case '+':
		sign = 1
	case '-':
		sign = -1
	default:
		// 'nowP1Y' starts with 'now', so the author meant relative; flag it rather than read it as a literal.
		return relativeDuration{raw: spec}, true, "relative bound must be 'now', 'now+P…' or 'now-P…'"
	}
	duration := rest[1:]
	hasDate, hasTime, parts, durErr := parseISODuration(duration)
	if durErr != "" {
		return relativeDuration{raw: spec}, true, durErr
	}
	return relativeDuration{sign: sign, hasDatePart: hasDate, hasTimePart: hasTime, amounts: parts.times(float64(sign)), raw: spec}, true, ""
}

// parseISODuration validates an ISO-8601 duration (`P[n]Y[n]M[n]W[n]D` then optional `T[n]H[n]M[n]S`).
// `M` is months before the `T` and minutes after it, so splitting on `T` first is what makes the per-kind
// restriction precise.
func parseISODuration(duration string) (hasDate, hasTime bool, parts amounts, err string) {
	if !strings.HasPrefix(duration, "P") {
		return false, false, amounts{}, "duration must start with 'P' (ISO-8601)"
	}
	body := duration[1:]
	if body == "" {
		return false, false, amounts{}, "duration 'P' must specify at least one component"
	}
	datePart := body
	timePart := ""
	if idx := strings.IndexByte(body, 'T'); idx >= 0 {
		datePart = body[:idx]
		timePart = body[idx+1:]
		if timePart == "" {
			return false, false, amounts{}, "duration 'T' must be followed by a time component"
		}
	}
	if datePart != "" {
		if msg := scanComponents(datePart, "YMWD", parts.addDate); msg != "" {
			return false, false, amounts{}, msg
		}
		hasDate = true
	}
	if timePart != "" {
		if msg := scanComponents(timePart, "HMS", parts.addTime); msg != "" {
			return false, false, amounts{}, msg
		}
		hasTime = true
	}
	if !hasDate && !hasTime {
		return false, false, amounts{}, "duration specifies no components"
	}
	return hasDate, hasTime, parts, ""
}

// scanComponents verifies `part` is a sequence of `<number><designator>` pairs, each designator in `allowed`,
// in any order and at most once, and hands each to add. Returns a message on the first problem.
func scanComponents(part, allowed string, add func(designator byte, count float64)) string {
	seen := map[byte]bool{}
	i := 0
	for i < len(part) {
		start := i
		for i < len(part) && part[i] >= '0' && part[i] <= '9' {
			i++
		}
		if i == start {
			return "duration component missing a number before '" + string(part[i]) + "'"
		}
		if i >= len(part) {
			return "duration number '" + part[start:i] + "' has no unit designator"
		}
		designator := part[i]
		if strings.IndexByte(allowed, designator) < 0 {
			return "duration uses '" + string(designator) + "' which is not valid here"
		}
		if seen[designator] {
			return "duration repeats the '" + string(designator) + "' component"
		}
		seen[designator] = true
		count, _ := strconv.ParseFloat(part[start:i], 64)
		add(designator, count)
		i++
	}
	return ""
}

// validateBound validates one bound for `kind`: an absolute literal against the field's own layout, a relative
// spec against the per-kind component restriction.
func validateBound(bound, label, paramName string, kind boundKind, layout boundLayout) []string {
	parsed, isRelative, relErr := parseRelative(bound)
	if isRelative {
		if relErr != "" {
			return []string{label + ": `" + paramName + "` " + strconv.Quote(bound) + " is not a valid relative bound — " + relErr}
		}
		return restrictComponents(parsed, label, paramName, kind)
	}
	if !isValidLiteral(bound, kind, layout) {
		return []string{label + ": `" + paramName + "` " + strconv.Quote(bound) + " is not a valid " + layoutLabel(kind, layout) + " value"}
	}
	return nil
}

// restrictComponents enforces that a relative duration only uses components belonging to `kind`; bare `now` is always fine.
func restrictComponents(parsed relativeDuration, label, paramName string, kind boundKind) []string {
	if parsed.bare {
		return nil
	}
	switch kind {
	case dateKind:
		if parsed.hasTimePart {
			return []string{label + ": `" + paramName + "` " + strconv.Quote(parsed.raw) +
				" uses time components, which are not allowed for a date format (only Y/M/W/D)"}
		}
	case timeKind:
		if parsed.hasDatePart {
			return []string{label + ": `" + paramName + "` " + strconv.Quote(parsed.raw) +
				" uses date components, which are not allowed for a time format (only T-section H/M/S)"}
		}
	}
	return nil
}

// boundSpellings lists the JSON Schema names too: an empty bound keeps the name the user wrote.
var boundSpellings = []string{"min", "minimum", "max", "maximum", "gt", "exclusiveMinimum", "lt", "exclusiveMaximum"}

func emptyBounds(params map[string]any, formatName string) []string {
	var errs []string
	for _, key := range boundSpellings {
		if bound, has := stringParam(params, key); has && bound == "" {
			errs = append(errs, formatName+": `"+key+"` cannot be empty (leave it out for no bound)")
		}
	}
	return errs
}

// validateMinMax validates the min/max/gt/lt bounds individually, then their combination.
// An edge given twice (min AND gt) is rejected because one silently dominates, mirroring the number/bigint families.
func validateMinMax(params map[string]any, label string, kind boundKind, layout boundLayout, values valueSet) []string {
	errs := emptyBounds(params, label)
	if len(errs) != 0 {
		return errs
	}
	for _, key := range []string{"min", "max", "gt", "lt"} {
		if bound, has := stringParam(params, key); has {
			errs = append(errs, validateBound(bound, label, key, kind, layout)...)
		}
	}
	if len(errs) != 0 {
		return errs
	}
	if hasBound(params, "min") && hasBound(params, "gt") {
		errs = append(errs, label+": cannot specify both `min` and `gt` (a lower bound is inclusive or exclusive, not both)")
	}
	if hasBound(params, "max") && hasBound(params, "lt") {
		errs = append(errs, label+": cannot specify both `max` and `lt` (an upper bound is inclusive or exclusive, not both)")
	}
	if len(errs) != 0 {
		return errs
	}
	return limitMessages(params, label, values)
}

func hasBound(params map[string]any, key string) bool {
	_, has := stringParam(params, key)
	return has
}

func stringParam(params map[string]any, key string) (string, bool) {
	raw, ok := params[key]
	if !ok {
		return "", false
	}
	value, isString := raw.(string)
	return value, isString
}

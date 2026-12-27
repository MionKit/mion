// Package numeric holds the numberFormat (FormatNumber<P> + the int8/16/32 defaults) and bigintFormat
// (FormatBigInt<P> + the 64-bit defaults) emitters, together because they share one param surface
// (min/max/lt/gt/multipleOf) and the same error/literal helpers.
package numeric

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// bigIntRawString returns a bigint param's raw decimal digits, unwrapping the `{val, …}` meta object.
// A param arrives as a string from tsgo's TypeToString, usually with a trailing `n`; the strip is defensive so
// both "123n" and "123" work. Full precision is preserved, never through float64.
func bigIntRawString(params map[string]any, key string) (string, bool) {
	raw, ok := params[key]
	if !ok {
		return "", false
	}
	switch typed := formats.ParamVal(raw).(type) {
	case string:
		// The digits are emitted unquoted as a bigint literal, so anything but `-?[0-9]+` is refused (format-invalid-params).
		digits := strings.TrimSuffix(typed, "n")
		if !isDecimalInteger(digits) {
			return "", false
		}
		return digits, true
	case float64:
		// Defensive: a small bigint literal could arrive numeric.
		return strconv.FormatInt(int64(typed), 10), true
	}
	return "", false
}

// readBigIntParam parses a bigint param into a *big.Int for the ValidateParams range checks.
func readBigIntParam(params map[string]any, key string) (*big.Int, bool) {
	rawString, ok := bigIntRawString(params, key)
	if !ok {
		return nil, false
	}
	value, ok := new(big.Int).SetString(rawString, 10)
	if !ok {
		return nil, false
	}
	return value, true
}

// bigIntLiteral renders a bigint param as a JS bigint literal for the emitted source, at full precision.
func bigIntLiteral(params map[string]any, key string) (string, bool) {
	rawString, ok := bigIntRawString(params, key)
	if !ok {
		return "", false
	}
	return rawString + "n", true
}

// isDecimalInteger mirrors typefunctions.IsDecimalInteger, copied because this package sits below it.
func isDecimalInteger(text string) bool {
	if text == "" || text == "-" {
		return false
	}
	for i, c := range text {
		if i == 0 && c == '-' {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// malformedBigIntParams lists the present bigint params whose value is not a decimal integer, for format-invalid-params.
func malformedBigIntParams(params map[string]any) []string {
	var bad []string
	for _, key := range []string{"max", "min", "lt", "gt", "multipleOf"} {
		if _, present := params[key]; !present {
			continue
		}
		if _, ok := bigIntRawString(params, key); !ok {
			bad = append(bad, key)
		}
	}
	return bad
}

// limitMessages reports limits that leave no value. read is exact, literal is how the author wrote the limit, and step is
// the distance between the values the format takes, nil when any number is.
func limitMessages(label string, read func(key string) (*big.Rat, bool), literal func(key string) string, step *big.Rat) []string {
	stricter := func(inclusive, exclusive string, sign int) (*big.Rat, string) {
		limit, hasLimit := read(inclusive)
		other, hasOther := read(exclusive)
		if hasOther && (!hasLimit || other.Cmp(limit)*sign >= 0) {
			return other, exclusive
		}
		return limit, inclusive
	}
	low, lowKey := stricter("min", "gt", 1)
	high, highKey := stricter("max", "lt", -1)
	if low == nil || high == nil {
		return nil
	}
	spelled := "`" + lowKey + ": " + literal(lowKey) + "` and `" + highKey + ": " + literal(highKey) + "`"
	order := low.Cmp(high)
	if order > 0 || order == 0 && (lowKey == "gt" || highKey == "lt") {
		return []string{label + ": no value fits both " + spelled}
	}
	if step == nil {
		return nil
	}
	steps := new(big.Rat).Quo(low, step)
	// Div rounds down, as the denominator is positive.
	count := new(big.Int).Div(steps.Num(), steps.Denom())
	if !steps.IsInt() || lowKey == "gt" {
		count.Add(count, big.NewInt(1))
	}
	first := new(big.Rat).SetInt(count)
	first.Mul(first, step)
	if order := first.Cmp(high); order < 0 || order == 0 && highKey == "max" {
		return nil
	}
	if step.Cmp(big.NewRat(1, 1)) == 0 {
		return []string{label + ": no whole number fits both " + spelled}
	}
	return []string{label + ": no multiple of " + literal("multipleOf") + " fits both " + spelled}
}

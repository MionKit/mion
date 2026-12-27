package formats

import (
	"fmt"
	"math"
	"strconv"
)

// ParamVal unwraps the `{val, errorMessage, desc}` param meta-object.
// The current TS param surfaces declare plain literals, so the unwrap is defensive parity, kept in ONE place.
func ParamVal(raw any) any {
	if obj, isMap := raw.(map[string]any); isMap {
		return obj["val"]
	}
	return raw
}

// ReadNumberParam extracts a numeric param value, unwrapping the meta object first.
// float64 is the canonical JSON-decoded form; the int variants and strings are accepted too.
func ReadNumberParam(params map[string]any, key string) (float64, bool) {
	raw, ok := params[key]
	if !ok {
		return 0, false
	}
	switch typed := ParamVal(raw).(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case string:
		if value, err := strconv.ParseFloat(typed, 64); err == nil {
			return value, true
		}
	}
	return 0, false
}

// PatternSampleLengthHints maps a format's length bounds to the pattern generator's hints (0 = unbounded, UTF-16 units).
// The only derivation: the sample pass and the emitter's failure replay must share Engine.GeneratePattern's memo key.
func PatternSampleLengthHints(params map[string]any) (int, int) {
	if length, ok := ReadNumberParam(params, "length"); ok && length > 0 {
		return int(length), int(length)
	}
	minLength := 0
	if value, ok := ReadNumberParam(params, "minLength"); ok && value > 0 {
		minLength = int(value)
	}
	maxLength := 0
	if value, ok := ReadNumberParam(params, "maxLength"); ok && value > 0 {
		maxLength = int(value)
	}
	return minLength, maxLength
}

// ReadBoolParam reads a boolean param, unwrapping the meta object; present is false when the value isn't a bool.
func ReadBoolParam(params map[string]any, key string) (value, present bool) {
	raw, ok := params[key]
	if !ok {
		return false, false
	}
	boolVal, isBool := ParamVal(raw).(bool)
	if !isBool {
		return false, false
	}
	return boolVal, true
}

// ReadCharParam reads a `{val, ignoreCase?}` param into the set and regex flags; an empty or missing set is ok=false.
func ReadCharParam(params map[string]any, key string) (val, flags string, ok bool) {
	obj, isMap := params[key].(map[string]any)
	if !isMap {
		return "", "", false
	}
	val, isString := obj["val"].(string)
	if !isString || val == "" {
		return "", "", false
	}
	if ignore, _ := obj["ignoreCase"].(bool); ignore {
		flags = "i"
	}
	return val, flags, true
}

// ValidateCounts checks a pair of lengths or counts, and any single ones in alsoKeys: whole, 0 or more, minimum not above
// maximum. A value ReadNumberParam cannot read is skipped.
func ValidateCounts(params map[string]any, label, minKey, maxKey string, alsoKeys ...string) []string {
	var messages []string
	for _, key := range append([]string{minKey, maxKey}, alsoKeys...) {
		if value, ok := ReadNumberParam(params, key); ok {
			messages = append(messages, ValidateCount(value, label, key)...)
		}
	}
	minValue, hasMin := ReadNumberParam(params, minKey)
	maxValue, hasMax := ReadNumberParam(params, maxKey)
	if len(messages) == 0 && hasMin && hasMax && maxValue < minValue {
		messages = append(messages, fmt.Sprintf("%s: `%s: %v` cannot be less than `%s: %v`", label, maxKey, maxValue, minKey, minValue))
	}
	return messages
}

func ValidateCount(value float64, label, key string) []string {
	if value >= 0 && value == math.Trunc(value) {
		return nil
	}
	return []string{label + ": `" + key + "` must be a whole number, 0 or more"}
}

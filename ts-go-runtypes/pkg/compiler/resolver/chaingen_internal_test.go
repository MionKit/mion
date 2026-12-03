package resolver

import "testing"

// Each want is `!isNaN(key)` in JS.
func TestIsJsNumeric_MirrorsJsNumberOfAString(t *testing.T) {
	for key, want := range map[string]bool{
		"": true, " ": true, "1": true, "-1": true, "+1": true, " 1 ": true, ".5": true, "1.": true, "1e3": true,
		"1e1000": true, "-1e1000": true, "Infinity": true, "-Infinity": true, "+Infinity": true,
		"0x10": true, "0o7": true, "0b1": true, "0X1F": true,
		"\u00a01\ufeff": true, "\u20281\u3000": true,
		"\u00851": false, "+-Infinity": false, "--1": false, "+0x10": false, "0x": false, "1_000": false,
		"inf": false, "NaN": false, "abc": false, "1e": false, "0x1p2": false, "infinity": false,
	} {
		if got := isJsNumeric(key); got != want {
			t.Errorf("isJsNumeric(%q) = %v, want %v", key, got, want)
		}
	}
}

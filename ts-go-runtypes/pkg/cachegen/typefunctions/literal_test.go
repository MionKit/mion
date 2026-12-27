package typefunctions

import (
	"math"
	"testing"
)

// TestJSLiteralFromAny_Numbers — Go prints an infinite number as `+Inf`, a name JavaScript does not know.
func TestJSLiteralFromAny_Numbers(t *testing.T) {
	for _, row := range []struct {
		value any
		want  string
	}{
		{math.Inf(1), "1e999"},
		{math.Inf(-1), "-1e999"},
		{1.5, "1.5"},
		{float64(1000000), "1e+06"},
		{1e21, "1e+21"},
		{1e-7, "1e-07"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
		{int64(7), "7"},
	} {
		if got, err := jsLiteralFromAny(row.value); err != nil || got != row.want {
			t.Errorf("jsLiteralFromAny(%v) = %s, %v, want %s", row.value, got, err, row.want)
		}
	}
}

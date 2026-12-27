package datetime

import "testing"

// bounds_test.go unit-tests the parse/validate core directly (no
// resolver round-trip): the same-format component restriction, absolute
// literal parsing per layout, and min<=max ordering.

func TestParseRelative(t *testing.T) {
	cases := []struct {
		spec       string
		isRelative bool
		wantErr    bool
		hasDate    bool
		hasTime    bool
		bare       bool
	}{
		{"now", true, false, false, false, true},
		{"now+P1Y", true, false, true, false, false},
		{"now-P2M10D", true, false, true, false, false},
		{"now+PT1H", true, false, false, true, false},
		{"now+P1DT2H", true, false, true, true, false},
		{"now+P1W", true, false, true, false, false},
		{"2020-01-01", false, false, false, false, false},
		{"now+1Y", true, true, false, false, false},  // missing P
		{"nowP1Y", true, true, false, false, false},  // missing sign
		{"now+P", true, true, false, false, false},   // empty duration
		{"now+PT", true, true, false, false, false},  // empty time section
		{"now+P1Z", true, true, false, false, false}, // bad designator
	}
	for _, tc := range cases {
		t.Run(tc.spec, func(t *testing.T) {
			parsed, isRel, errMsg := parseRelative(tc.spec)
			if isRel != tc.isRelative {
				t.Fatalf("isRelative: got %v want %v", isRel, tc.isRelative)
			}
			if !tc.isRelative {
				return
			}
			if (errMsg != "") != tc.wantErr {
				t.Fatalf("err: got %q wantErr %v", errMsg, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if parsed.hasDatePart != tc.hasDate || parsed.hasTimePart != tc.hasTime || parsed.bare != tc.bare {
				t.Fatalf("components: got date=%v time=%v bare=%v want date=%v time=%v bare=%v",
					parsed.hasDatePart, parsed.hasTimePart, parsed.bare, tc.hasDate, tc.hasTime, tc.bare)
			}
		})
	}
}

func TestValidateBound_ComponentRestriction(t *testing.T) {
	cases := []struct {
		name    string
		bound   string
		kind    boundKind
		layout  boundLayout
		wantErr bool
	}{
		{"date rejects time", "now+PT1H", dateKind, boundLayout{date: "YYYY-MM-DD"}, true},
		{"date accepts date", "now+P1Y", dateKind, boundLayout{date: "YYYY-MM-DD"}, false},
		{"date rejects mixed", "now+P1DT5M", dateKind, boundLayout{date: "YYYY-MM-DD"}, true},
		{"time rejects date", "now+P1D", timeKind, boundLayout{time: "HH:mm"}, true},
		{"time accepts time", "now-PT30M", timeKind, boundLayout{time: "HH:mm"}, false},
		{"dateTime accepts both", "now+P1DT2H", dateTimeKind, instantLayout, false},
		{"bare now always ok (date)", "now", dateKind, boundLayout{date: "YYYY-MM-DD"}, false},
		{"bare now always ok (time)", "now", timeKind, boundLayout{time: "HH:mm"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validateBound(tc.bound, "FormatX", "min", tc.kind, tc.layout)
			if (len(errs) > 0) != tc.wantErr {
				t.Fatalf("got %+v wantErr %v", errs, tc.wantErr)
			}
		})
	}
}

func TestValidateBound_AbsoluteLiteral(t *testing.T) {
	cases := []struct {
		name    string
		bound   string
		kind    boundKind
		layout  boundLayout
		wantErr bool
	}{
		{"date ymd ok", "2020-01-01", dateKind, boundLayout{date: "YYYY-MM-DD"}, false},
		{"date dmy ok", "31-12-2020", dateKind, boundLayout{date: "DD-MM-YYYY"}, false},
		{"date wrong layout", "08:30", dateKind, boundLayout{date: "YYYY-MM-DD"}, true},
		{"date bad month", "2020-13-01", dateKind, boundLayout{date: "YYYY-MM-DD"}, true},
		{"date feb29 leap ok", "2020-02-29", dateKind, boundLayout{date: "YYYY-MM-DD"}, false},
		{"date feb29 non-leap", "2021-02-29", dateKind, boundLayout{date: "YYYY-MM-DD"}, true},
		{"time hhmm ok", "08:30", timeKind, boundLayout{time: "HH:mm"}, false},
		{"time bad hour", "25:00", timeKind, boundLayout{time: "HH:mm"}, true},
		{"time iso tz ok", "08:30:00.000Z", timeKind, boundLayout{time: "ISO"}, false},
		{"time date literal", "2020-01-01", timeKind, boundLayout{time: "HH:mm"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validateBound(tc.bound, "FormatX", "min", tc.kind, tc.layout)
			if (len(errs) > 0) != tc.wantErr {
				t.Fatalf("bound %q: got %+v wantErr %v", tc.bound, errs, tc.wantErr)
			}
		})
	}
}

var ymd = boundLayout{date: "YYYY-MM-DD"}

func TestValidateMinMax_Ordering(t *testing.T) {
	// Two absolute literals, min > max → error.
	errs := validateMinMax(map[string]any{"min": "2020-06-01", "max": "2020-01-01"}, "FormatStringDate", dateKind, ymd, textValues(dateKind, ymd))
	if len(errs) == 0 {
		t.Fatalf("expected min>max error")
	}
	// min < max → ok.
	if errs := validateMinMax(map[string]any{"min": "2020-01-01", "max": "2020-06-01"}, "FormatStringDate", dateKind, ymd, textValues(dateKind, ymd)); len(errs) != 0 {
		t.Fatalf("expected no error, got %+v", errs)
	}
	// Relative min vs absolute max → ordering skipped (not statically
	// comparable), each still individually valid → no error.
	if errs := validateMinMax(map[string]any{"min": "now-P1Y", "max": "2020-01-01"}, "FormatStringDate", dateKind, ymd, textValues(dateKind, ymd)); len(errs) != 0 {
		t.Fatalf("expected ordering skipped, got %+v", errs)
	}
}

// TestValidateMinMax_LtGtOrdering covers the exclusive bounds (gt/lt): the
// lower×upper ordering pairs (gt>lt, min>lt, gt>max all error) AND the
// inclusive⊕exclusive mutual-exclusivity (min+gt, max+lt rejected — a bound
// edge is one or the other, never both).
func TestValidateMinMax_LtGtOrdering(t *testing.T) {
	cases := []struct {
		name    string
		params  map[string]any
		wantErr bool
	}{
		{"gt < lt ok", map[string]any{"gt": "2020-01-01", "lt": "2020-06-01"}, false},
		{"gt > lt err", map[string]any{"gt": "2020-06-01", "lt": "2020-01-01"}, true},
		{"gt == lt err", map[string]any{"gt": "2020-01-01", "lt": "2020-01-01"}, true},
		{"min > lt err", map[string]any{"min": "2020-06-01", "lt": "2020-01-01"}, true},
		{"gt > max err", map[string]any{"gt": "2020-06-01", "max": "2020-01-01"}, true},
		// inclusive⊕exclusive: a lower (or upper) edge can't be both.
		{"min + gt rejected", map[string]any{"min": "2020-01-01", "gt": "2020-02-01"}, true},
		{"max + lt rejected", map[string]any{"max": "2020-12-01", "lt": "2020-11-01"}, true},
		{"min + lt ok (distinct edges)", map[string]any{"min": "2020-01-01", "lt": "2020-11-01"}, false},
		{"gt + max ok (distinct edges)", map[string]any{"gt": "2020-02-01", "max": "2020-12-01"}, false},
		{"gt invalid literal err", map[string]any{"gt": "08:30"}, true},
		{"lt relative date-only ok", map[string]any{"lt": "now+P1Y"}, false},
		{"lt relative time-on-date err", map[string]any{"lt": "now+PT1H"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validateMinMax(tc.params, "FormatStringDate", dateKind, ymd, textValues(dateKind, ymd))
			if (len(errs) > 0) != tc.wantErr {
				t.Fatalf("got %+v wantErr %v", errs, tc.wantErr)
			}
		})
	}
}

// The declared layout is tried first, then any other: `10:30` is mm:ss under mm:ss, HH:mm under HH.
func TestDateTimeLiteral_TimeHalfInItsLayout(t *testing.T) {
	const minute, hour = 60_000, 3_600_000
	midnight := epochMs(2020, 1, 1, 0)
	cases := []struct {
		timeHalf, layout string
		want             float64
	}{
		{"10:30", "mm:ss", 10*minute + 30_000},
		{"10:30", "HH:mm", 10*hour + 30*minute},
		{"10:30", "HH", 10*hour + 30*minute},
		{"10:30", "mm", 10*hour + 30*minute},
		{"10", "HH", 10 * hour},
		{"10", "mm", 10 * minute},
		{"50", "ss", 50_000},
		{"10", "ISO", 10 * hour},
		{"10:30:15Z", "mm:ss", 10*hour + 30*minute + 15_000},
	}
	for _, tc := range cases {
		got, ok := comparableLiteral("2020-01-01T"+tc.timeHalf, dateTimeKind, boundLayout{date: "ISO", time: tc.layout, split: "T"})
		if !ok || got != midnight+tc.want {
			t.Errorf("%s as %s: got %v (ok %v), want %v", tc.timeHalf, tc.layout, got-midnight, ok, tc.want)
		}
	}
	if _, ok := comparableLiteral("2020-01-01T50", dateTimeKind, instantLayout); ok {
		t.Error("T50 is no hour: want it refused outside mm and ss")
	}
}

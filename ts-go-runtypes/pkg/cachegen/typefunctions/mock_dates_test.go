package typefunctions

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

func mockLayouts(date, time string) mockParams {
	return mockParams{"date": mockParams{"format": date}, "time": mockParams{"format": time}}
}

func TestMock_DateDraws(t *testing.T) {
	const text, class = reflection.KindString, reflection.KindClass
	with := func(params mockParams, key string, value any) mockParams {
		params[key] = value
		return params
	}
	checkMockDraws(t, []mockFormatRow{
		{"a date", text, "date", nil, `mockDateLayout(mockEpochMs(c.r,253402214400000),"ISO")`},
		{"a yearless date", text, "date", mockParams{"format": "MM-DD"}, `mockDateLayout(mockEpochMs(c.r,253402214400000),"MM-DD")`},
		{"a yearless date with a limit", text, "date", mockParams{"format": "MM-DD", "min": "06-01"}, `mockDateLayout(mockLimitedMs(c.r,978220800000,959817600000),"MM-DD")`},
		{"dates between two", text, "date", mockParams{"gt": "2020-01-01", "lt": "2020-01-10"}, `mockDateLayout(mockLimitedMs(c.r,1578528000000,1577923200000),"ISO")`},
		{"after a month", text, "date", mockParams{"format": "YYYY-MM", "gt": "2020-12"}, `mockDateLayout(mockLimitedMs(c.r,253402214400000,1609459200000),"YYYY-MM")`},
		{"after this month", text, "date", mockParams{"format": "YYYY-MM", "gt": "now"}, `mockDateLayout(mockLimitedMs(c.r,253402214400000,mockNextMonth(rNow0(c.r.now()))),"YYYY-MM")`},
		{"before now", text, "date", mockParams{"lt": "now"}, `mockDateLayout(mockEpochMs(c.r,Math.min(253402214400000,rNow0(c.r.now())-86400000)),"ISO")`},
		{"a minimum and a wider one", text, "date", mockParams{"min": "2020-01-02", "gt": "2020-01-02"}, `mockDateLayout(mockLimitedMs(c.r,253402214400000,1578009600000),"ISO")`},
		{"a date limit of one digit", text, "date", mockParams{"min": "2020-1-2"}, `mockDateLayout(mockLimitedMs(c.r,253402214400000,1577923200000),"ISO")`},
		{"a time", text, "time", nil, `mockTimeLayout(mockEpochMs(c.r,86399999,0),"ISO")`},
		{"after a minute", text, "time", mockParams{"format": "HH:mm", "gt": "08:00"}, `mockTimeLayout(mockLimitedMs(c.r,86340000,28860000),"HH:mm")`},
		{"seconds", text, "time", mockParams{"format": "mm:ss", "max": "45:30"}, `mockTimeLayout(mockLimitedMs(c.r,2730000,0),"mm:ss")`},
		{"a time with a zone", text, "time", mockParams{"min": "10:30:00.123+01:30"}, `mockTimeLayout(mockLimitedMs(c.r,86399999,32400123),"ISO")`},
		{"a time after now", text, "time", mockParams{"gt": "now"}, `mockTimeLayout(mockLimitedMs(c.r,86399999,Math.max(0,rNow0(c.r.now())+1)),"ISO")`},
		{"a date and time", text, "dateTime", nil, `mockDateLayout(mockEpochMs(c.r,253402214400000),"ISO")+"T"+mockTimeLayout(mockEpochMs(c.r,86399999,0),"ISO")`},
		{"layouts", text, "dateTime", with(with(mockLayouts("DD-MM-YYYY", "HH:mm"), "splitChar", " "), "gt", "2020-01-01 10:30"), `mockDateTimeLayout(mockLimitedMs(c.r,253402300740000,1577874660000),"DD-MM-YYYY"," ","HH:mm")`},
		{"minutes past the hour", text, "dateTime", with(mockLayouts("ISO", "mm:ss"), "min", "2020-01-01T45:30"), `mockDateTimeLayout(mockLimitedMs(c.r,253402217999000,1577839530000),"ISO","T","mm:ss")`},
		{"one part, no hour", text, "dateTime", with(mockLayouts("ISO", "mm"), "min", "2020-01-01T30"), `mockDateTimeLayout(mockLimitedMs(c.r,253402217940000,1577838600000),"ISO","T","mm")`},
		{"a time before now", text, "time", mockParams{"format": "HH:mm", "lt": "now"}, `mockTimeLayout(mockLimitedMs(c.r,Math.min(86340000,rNow0(c.r.now())-60000),0),"HH:mm")`},
		{"from a day to now", text, "date", mockParams{"min": "2020-01-01", "max": "now"}, `mockDateLayout(mockLimitedMs(c.r,Math.min(253402214400000,rNow0(c.r.now())),1577836800000),"ISO")`},
		{"from now, as instants", text, "dateTime", mockParams{"min": "now"}, `mockDateTimeLayout(mockLimitedMs(c.r,253402300799999,rNow0(c.r.now())),"ISO","T","ISO")`},
		{"a Date", class, "nativeDate", nil, "mockDateOf(c,v)"},
		{"a Date, a minimum", class, "nativeDate", mockParams{"min": "2020-01-01T00:00"}, "new Date(mockEpochMs(c.r,c.r.now(),1577836800000))"},
		{"a Date before", class, "nativeDate", mockParams{"lt": "2020-01-01T00:00"}, "new Date(mockEpochMs(c.r,Math.min(1577836799999,c.r.now())))"},
		{"a Date of the last day", class, "nativeDate", mockParams{"min": "now-P1D", "max": "now"}, "new Date(mockLimitedMs(c.r,rNow0(c.r.now()),rNow1(c.r.now()),c.r.now()))"},
		{"a time limit of one digit", text, "time", mockParams{"format": "HH:mm", "min": "1:30"}, `mockTimeLayout(mockLimitedMs(c.r,86340000,5400000),"HH:mm")`},
		{"a time limit with a sign", text, "time", mockParams{"format": "HH:mm", "min": "+1:30"}, `mockTimeLayout(mockLimitedMs(c.r,86340000,5400000),"HH:mm")`},
		{"a limit with another separator", text, "dateTime", mockParams{"min": "2020-01-01t00:00"}, `mockDateTimeLayout(mockLimitedMs(c.r,253402300799999,1577836800000),"ISO","T","ISO")`},
		{"a limit read in minutes", text, "dateTime", mockParams{"min": "2020-01-01T45:30"}, `mockDateTimeLayout(mockLimitedMs(c.r,253402300799999,1577839530000),"ISO","T","ISO")`},
		{"a limit read in minutes from 24 on", text, "dateTime", mockParams{"min": "2020-01-01T24:30"}, `mockDateTimeLayout(mockLimitedMs(c.r,253402300799999,1577838270000),"ISO","T","ISO")`},

		{"a yearless date-time", text, "dateTime", with(mockLayouts("MM-DD", "ISO"), "min", "2000-01-01T03:00:00+05:00"), `mockDateTimeLayout(mockLimitedMs(c.r,978307199999,946684800000),"MM-DD","T","ISO")`},
		{"after the last time", text, "time", mockParams{"gt": "23:59:59.999Z"}, ""},
		{"past the year 9999", text, "dateTime", mockParams{"min": "9999-12-31T23:00:00-05:00"}, ""},
		{"a Date past the year 9999", class, "nativeDate", mockParams{"min": "9999-12-31T23:00:00-05:00"}, "new Date(mockEpochMs(c.r,c.r.now(),253402315200000))"},
		{"before the year 0", text, "dateTime", mockParams{"max": "0000-01-01T03:00:00+05:00"}, ""},
		{"before a yearless January", text, "dateTime", with(mockLayouts("MM-DD", "ISO"), "max", "2000-01-01T03:00:00+05:00"), ""},
		{"a layout nobody knows", text, "date", mockParams{"format": "nope"}, ""},
		{"a time layout nobody knows", text, "time", mockParams{"format": "nope"}, ""},
		{"a date limit nobody can read", text, "date", mockParams{"max": "x"}, ""},
		{"an empty date limit", text, "date", mockParams{"gt": ""}, ""},
		{"a broken now", text, "date", mockParams{"lt": "now+1"}, ""},
		{"a half layout nobody knows", text, "dateTime", mockLayouts("nope", "ISO"), ""},
		{"a Date limit nobody can read", class, "nativeDate", mockParams{"max": "x"}, ""},
	})
}

const zonedNow = "const zonedNow0=function(c){return c.r.isSeeded?globalThis.Temporal.Instant.fromEpochMilliseconds(c.r.now()).toZonedDateTimeISO('UTC'):globalThis.Temporal.Now.zonedDateTimeISO()};"

func TestMock_TemporalDraws(t *testing.T) {
	const utc = ").toZonedDateTimeISO('UTC')"
	for _, row := range []struct {
		name   string
		params mockParams
		// want is what the hoisted function returns. Empty: the mock throws `mockWrongRules`.
		want string
	}{
		{"temporalInstant", mockParams{"min": "2020-01-01T00:00Z"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,temporal.Instant.from("2020-01-01T00:00Z").epochNanoseconds,undefined))`},
		{"temporalInstant", mockParams{"max": "now"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,undefined,zonedNow0(c).toInstant().epochNanoseconds))`},
		{"temporalZonedDateTime", mockParams{"gt": "now-P1M"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,zonedNow0(c).subtract(temporal.Duration.from("P1M")).epochNanoseconds+1n,undefined)` + utc},
		{"temporalPlainDate", mockParams{"gt": "2020-01-01", "lt": "now+P1Y"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,86400000000000n,temporal.PlainDate.from("2020-01-01").toZonedDateTime('UTC').epochNanoseconds+86400000000000n,zonedNow0(c).toPlainDate().add(temporal.Duration.from("P1Y")).toZonedDateTime('UTC').epochNanoseconds-86400000000000n)` + utc + ".toPlainDate()"},
		{"temporalPlainTime", mockParams{"min": "08:00"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,temporal.PlainDate.from('1970-01-01').toPlainDateTime(temporal.PlainTime.from("08:00")).toZonedDateTime('UTC').epochNanoseconds,undefined,0n,86399999999999n)` + utc + ".toPlainTime()"},
		{"temporalPlainDateTime", mockParams{"max": "now"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,undefined,zonedNow0(c).toPlainDateTime().toZonedDateTime('UTC').epochNanoseconds)` + utc + ".toPlainDateTime()"},
		{"temporalPlainYearMonth", mockParams{"min": "2020-01", "max": "now"}, `temporal.PlainYearMonth.from('0000-01').add({months:Number(mockTemporalKey(c.r,1n,BigInt(temporal.PlainYearMonth.from('0000-01').until(temporal.PlainYearMonth.from("2020-01"),{largestUnit:'months'}).months),BigInt(temporal.PlainYearMonth.from('0000-01').until(zonedNow0(c).toPlainDate().toPlainYearMonth(),{largestUnit:'months'}).months)))})`},
		{"temporalPlainDate", mockParams{"max": "now+1"}, ""},
		{"temporalPlainDate", mockParams{"max": "nowish"}, ""},
		{"temporalPlainDate", mockParams{"min": "2020-01-01", "gt": "2020-01-01"}, ""},
	} {
		nodes := []*reflection.RunType{mockFormatted("root", reflection.KindClass, row.name, row.params)}
		got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
		if row.want == "" {
			if !strings.HasSuffix(got, "throw new Error("+quoteJS(mockWrongRules)+")}") {
				t.Errorf("%s %v: want the error of wrong rules, got %s", row.name, row.params, got)
			}
			continue
		}
		function := "const temporalMock0=function(c){mockNeedsTemporal(globalThis.Temporal);const temporal=globalThis.Temporal;return " + row.want + "};"
		if !strings.Contains(got, function) || !strings.HasSuffix(got, "===undefined?temporalMock0(c):given0}") {
			t.Errorf("%s %v:\n got %s\nwant %s", row.name, row.params, got, function)
		}
		if strings.Contains(row.want, "zonedNow0") != strings.Contains(got, zonedNow) {
			t.Errorf("%s %v: the clock: %s", row.name, row.params, got)
		}
		for _, profile := range []target.Profile{typedProfile(false), scriptcProfile()} {
			typed := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if untypedWord.MatchString(typed) || !strings.Contains(typed, "temporalMock0=function(c:MockCall)") {
				t.Errorf("%s %v is untyped: %s", row.name, row.params, typed)
			}
		}
	}
	for _, info := range reflection.OrderableTemporalInfos() {
		if info.Mock.Step == "" || info.Mock.ToKey[1] == "" || info.Mock.FromKey[0] == "" {
			t.Errorf("%s takes limits and has no mock", info.Name)
		}
	}
	nodes := []*reflection.RunType{mockFormatted("root", reflection.KindClass, "temporalInstant", nil)}
	if got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(got, "fromEpochMilliseconds(mockInt(") || strings.Contains(got, "temporalMock") {
		t.Errorf("without limits the kind draws: %s", got)
	}
}

// TestMock_DateHoists: equal limits share one parsed clock, and one function per Temporal type.
func TestMock_DateHoists(t *testing.T) {
	soon := func(id string) *reflection.RunType {
		return mockFormatted(id, reflection.KindString, "date", mockParams{"min": "now", "max": "now+P1D"})
	}
	day := func(id string) *reflection.RunType {
		return mockFormatted(id, reflection.KindClass, "temporalPlainDate", mockParams{"min": "now", "max": "now+P1D"})
	}
	nodes := append(mockObjectGraph(mockMember{name: "a", item: "a1"}, mockMember{name: "b", item: "b1"}, mockMember{name: "c", item: "c1"}, mockMember{name: "d", item: "d1"}),
		soon("a1"), soon("b1"), day("c1"), day("d1"))
	got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	for part, want := range map[string]int{"const rNow": 2, "const temporalMock": 1, zonedNow: 1, "const mockLimitedMs=": 1} {
		if count := strings.Count(got, part); count != want {
			t.Errorf("%q: want %d, got %d in %s", part, want, count, got)
		}
	}
}

var (
	validateLimit = regexp.MustCompile(`(?:>=|<=|>|<)(\d+|rNow0\(\))`)
	clockLine     = regexp.MustCompile(`const rNow0=[^;]*;`)
)

// TestMock_ReadsTheValidatorsLimits: a limit is the same number or clock in both, one step inward for `gt` and `lt`.
func TestMock_ReadsTheValidatorsLimits(t *testing.T) {
	const minute, hour, day = 60_000, 3_600_000, 86_400_000
	dates := map[string]string{"ISO": "2020-05-06", "YYYY-MM-DD": "2020-05-06", "DD-MM-YYYY": "06-05-2020", "MM-DD-YYYY": "05-06-2020", "YYYY-MM": "2020-05", "MM-DD": "05-06", "DD-MM": "06-05"}
	times := map[string]string{"ISO": "10:20:30.400Z", "HH:mm:ss[.mmm]TZ": "10:20:30.400Z", "HH:mm:ss[.mmm]": "10:20:30.400", "HH:mm:ss": "10:20:30", "HH:mm": "10:20", "mm:ss": "20:30", "HH": "10", "mm": "20", "ss": "30"}
	steps := map[string]int{"HH:mm:ss": 1000, "mm:ss": 1000, "ss": 1000, "HH:mm": minute, "mm": minute, "HH": hour}
	limited := func(params mockParams, key, bound string) mockParams {
		params = maps.Clone(params)
		params[key] = bound
		return params
	}
	compare := func(name string, params mockParams, limit string, step int) {
		for _, key := range []string{"min", "max", "gt", "lt"} {
			for _, bound := range []string{limit, "now"} {
				nodes := []*reflection.RunType{mockFormatted("root", reflection.KindString, name, limited(params, key, bound))}
				check := joinEntries(t, FamilyByKey("validate").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitFunctions}, []ExtraRoot{{ID: "root"}}))
				mock := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
				read := validateLimit.FindStringSubmatch(check)
				if read == nil {
					t.Fatalf("%s %v %s: no limit in %s", name, params, key, check)
				}
				shift := map[string]int{"gt": step, "lt": -step}[key]
				var want string
				if number, err := strconv.Atoi(read[1]); err == nil {
					want = strconv.Itoa(number + shift)
				} else {
					want = "rNow0(c.r.now())"
					if key == "gt" && step == 31*day {
						want = "mockNextMonth(" + want + ")"
					} else if shift != 0 {
						want += fmt.Sprintf("%+d", shift)
					}
					if clock := purefnLocalNames.Replace(clockLine.FindString(check)); clock == "" || !strings.Contains(mock, clock) {
						t.Errorf("%s %v %s: want the clock %q in %s", name, params, key, clock, mock)
					}
				}
				if key == "lt" && step == 31*day {
					continue // One day is enough below a month.
				}
				if !regexp.MustCompile(`[,(]` + regexp.QuoteMeta(want) + `[,)]`).MatchString(mock) {
					t.Errorf("%s %v %s %s: want %s in %s", name, params, key, bound, want, mock)
				}
			}
		}
	}
	stepOf := func(layout string) int { return max(1, steps[layout]) }
	for date, dateLimit := range dates {
		step := day
		if date == "YYYY-MM" {
			step = 31 * day
		}
		compare("date", mockParams{"format": date}, dateLimit, step)
		for time, timeLimit := range times {
			compare("dateTime", mockLayouts(date, time), "2000-05-06T"+timeLimit, stepOf(time))
		}
	}
	for time, limit := range times {
		compare("time", mockParams{"format": time}, limit, stepOf(time))
	}
}

func TestMock_NowLimitsFromTheDiskCache(t *testing.T) {
	limits := mockParams{"min": "now-P1D", "lt": "now"}
	nodes := append(mockObjectGraph(mockMember{name: "a", item: "a1"}, mockMember{name: "b", item: "b1"}),
		mockFormatted("a1", reflection.KindString, "date", limits), mockFormatted("b1", reflection.KindClass, "temporalPlainDate", limits))
	lookup := newFakeLookup()
	for _, node := range nodes {
		lookup.setEach(node.ID)
	}
	for _, family := range []string{"validate", "mock"} {
		root := t.TempDir()
		render := func() string {
			opts := RenderOpts{EmitMode: constants.EmitFunctions, Store: diskcache.New(root, "fp"), Lookup: lookup}
			return joinEntries(t, FamilyByKey(family).Collect(protocol.Dump{RunTypes: nodes}, opts, []ExtraRoot{{ID: "root"}}))
		}
		cold := render()
		if files, _ := filepath.Glob(filepath.Join(root, "*", "*", "*")); len(files) == 0 || !strings.Contains(cold, "now-P1D") {
			t.Fatalf("%s: nothing cached: %s", family, cold)
		}
		if warm := render(); warm != cold {
			t.Errorf("%s:\ncold %s\nwarm %s", family, cold, warm)
		}
	}
}

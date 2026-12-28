package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func TestMock_DateDraws(t *testing.T) {
	const text, class = reflection.KindString, reflection.KindClass
	layouts := func(date, time string) mockParams {
		return mockParams{"date": mockParams{"format": date}, "time": mockParams{"format": time}}
	}
	with := func(params mockParams, key string, value any) mockParams {
		params[key] = value
		return params
	}
	checkMockDraws(t, []mockFormatRow{
		{"a date", text, "date", nil, `mockDateLayout(mockEpochMs(c.r,253402214400000),"ISO")`},
		{"a yearless date", text, "date", mockParams{"format": "MM-DD"}, `mockDateLayout(mockEpochMs(c.r,253402214400000),"MM-DD")`},
		{"a yearless date with a limit", text, "date", mockParams{"format": "MM-DD", "min": "06-01"}, `mockDateLayout(mockEpochMs(c.r,978220800000,959817600000),"MM-DD")`},
		{"dates between two", text, "date", mockParams{"gt": "2020-01-01", "lt": "2020-01-10"}, `mockDateLayout(mockEpochMs(c.r,1578528000000,1577923200000),"ISO")`},
		{"after a month", text, "date", mockParams{"format": "YYYY-MM", "gt": "2020-12"}, `mockDateLayout(mockEpochMs(c.r,253402214400000,1609459200000),"YYYY-MM")`},
		{"after this month", text, "date", mockParams{"format": "YYYY-MM", "gt": "now"}, `mockDateLayout(mockEpochMs(c.r,253402214400000,mockNextMonth(rNow0(c.r.now()))),"YYYY-MM")`},
		{"before now", text, "date", mockParams{"lt": "now"}, `mockDateLayout(mockEpochMs(c.r,Math.min(253402214400000,rNow0(c.r.now())-86400000)),"ISO")`},
		{"a minimum and a wider one", text, "date", mockParams{"min": "2020-01-02", "gt": "2020-01-02"}, `mockDateLayout(mockEpochMs(c.r,253402214400000,1578009600000),"ISO")`},
		{"a date limit of one digit", text, "date", mockParams{"min": "2020-1-2"}, `mockDateLayout(mockEpochMs(c.r,253402214400000,1577923200000),"ISO")`},
		{"a time", text, "time", nil, `mockTimeLayout(mockEpochMs(c.r,86399999,0),"ISO")`},
		{"after a minute", text, "time", mockParams{"format": "HH:mm", "gt": "08:00"}, `mockTimeLayout(mockEpochMs(c.r,86340000,28860000),"HH:mm")`},
		{"seconds", text, "time", mockParams{"format": "mm:ss", "max": "45:30"}, `mockTimeLayout(mockEpochMs(c.r,2730000,0),"mm:ss")`},
		{"a time with a zone", text, "time", mockParams{"min": "10:30:00.123+01:30"}, `mockTimeLayout(mockEpochMs(c.r,86399999,37800123),"ISO")`},
		{"a time after now", text, "time", mockParams{"gt": "now"}, `mockTimeLayout(mockEpochMs(c.r,86399999,Math.max(0,rNow0(c.r.now())+1)),"ISO")`},
		{"a date and time", text, "dateTime", nil, `mockDateLayout(mockEpochMs(c.r,253402214400000),"ISO")+"T"+mockTimeLayout(mockEpochMs(c.r,86399999,0),"ISO")`},
		{"nothing between", text, "dateTime", mockParams{"splitChar": ""}, `mockDateLayout(mockEpochMs(c.r,253402214400000),"ISO")+""+mockTimeLayout(mockEpochMs(c.r,86399999,0),"ISO")`},
		{"nothing between, a limit", text, "dateTime", mockParams{"splitChar": "", "min": "2020-01-01T00:00"}, `mockDateTimeLayout(mockEpochMs(c.r,253402300799999,1577836800000),"ISO","","ISO")`},
		{"layouts", text, "dateTime", with(with(layouts("DD-MM-YYYY", "HH:mm"), "splitChar", " "), "gt", "2020-01-01 10:30"), `mockDateTimeLayout(mockEpochMs(c.r,253402300740000,1577874660000),"DD-MM-YYYY"," ","HH:mm")`},
		{"minutes past the hour", text, "dateTime", with(layouts("ISO", "mm:ss"), "min", "2020-01-01T45:30"), `mockDateTimeLayout(mockEpochMs(c.r,253402217999000,1577839530000),"ISO","T","mm:ss")`},
		{"a Date", class, "nativeDate", nil, "mockDate(c.r,c.o.minDate,c.o.maxDate)"},
		{"a Date, a minimum", class, "nativeDate", mockParams{"min": "2020-01-01T00:00"}, "new Date(mockEpochMs(c.r,c.r.now(),1577836800000))"},
		{"a Date before", class, "nativeDate", mockParams{"lt": "2020-01-01T00:00"}, "new Date(mockEpochMs(c.r,Math.min(1577836799999,c.r.now())))"},
		{"a Date of the last day", class, "nativeDate", mockParams{"min": "now-P1D", "max": "now"}, "new Date(mockEpochMs(c.r,Math.min(c.r.now(),rNow0(c.r.now())),rNow1(c.r.now())))"},

		{"a layout that is no text", text, "date", mockParams{"format": 5.0}, ""},
		{"a layout nobody knows", text, "date", mockParams{"format": "nope"}, ""},
		{"a time layout that is no text", text, "time", mockParams{"format": 5.0}, ""},
		{"a time layout nobody knows", text, "time", mockParams{"format": "nope"}, ""},
		{"a date limit that is no text", text, "date", mockParams{"min": 5.0}, ""},
		{"a date limit nobody can read", text, "date", mockParams{"max": "x"}, ""},
		{"an empty date limit", text, "date", mockParams{"gt": ""}, ""},
		{"a broken now", text, "date", mockParams{"lt": "now+1"}, ""},
		{"a time limit that is no text", text, "time", mockParams{"min": 5.0}, ""},
		{"a time limit of one digit", text, "time", mockParams{"format": "HH:mm", "min": "1:30"}, ""},
		{"a time limit with a sign", text, "time", mockParams{"format": "HH:mm", "min": "+1:30"}, ""},
		{"a separator that is no text", text, "dateTime", mockParams{"splitChar": 5.0}, ""},
		{"a half that is no object", text, "dateTime", mockParams{"date": "ISO"}, ""},
		{"a half layout that is no text", text, "dateTime", mockParams{"time": mockParams{"format": 5.0}}, ""},
		{"a half layout nobody knows", text, "dateTime", layouts("nope", "ISO"), ""},
		{"a limit with another separator", text, "dateTime", mockParams{"min": "2020-01-01t00:00"}, ""},
		{"a limit read in minutes", text, "dateTime", mockParams{"min": "2020-01-01T45:30"}, ""},
		{"a date-time limit that is no text", text, "dateTime", mockParams{"min": 5.0}, ""},
		{"a Date limit that is no text", class, "nativeDate", mockParams{"min": 5.0}, ""},
		{"a Date limit nobody can read", class, "nativeDate", mockParams{"max": "x"}, ""},
	})
}

const zonedNow = "const zonedNow0=function(c){return c.r.isSeeded?globalThis.Temporal.Instant.fromEpochMilliseconds(c.r.now()).toZonedDateTimeISO('UTC'):globalThis.Temporal.Now.zonedDateTimeISO()};"

func TestMock_TemporalDraws(t *testing.T) {
	const utc = ").toZonedDateTimeISO('UTC')"
	for _, row := range []struct {
		name   string
		params mockParams
		// want is what the hoisted function returns. Empty: the walker keeps the type.
		want string
	}{
		{"temporalInstant", mockParams{"min": "2020-01-01T00:00Z"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,temporal.Instant.from("2020-01-01T00:00Z").epochNanoseconds,undefined))`},
		{"temporalInstant", mockParams{"max": "now"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,undefined,zonedNow0(c).toInstant().epochNanoseconds))`},
		{"temporalZonedDateTime", mockParams{"gt": "now-P1M"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,zonedNow0(c).subtract(temporal.Duration.from("P1M")).epochNanoseconds+1n,undefined)` + utc},
		{"temporalPlainDate", mockParams{"gt": "2020-01-01", "lt": "now+P1Y"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,86400000000000n,temporal.PlainDate.from("2020-01-01").toZonedDateTime('UTC').epochNanoseconds+86400000000000n,zonedNow0(c).toPlainDate().add(temporal.Duration.from("P1Y")).toZonedDateTime('UTC').epochNanoseconds-86400000000000n)` + utc + ".toPlainDate()"},
		{"temporalPlainTime", mockParams{"min": "08:00"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,temporal.PlainDate.from('1970-01-01').toPlainDateTime(temporal.PlainTime.from("08:00")).toZonedDateTime('UTC').epochNanoseconds,undefined,0n,86399999999999n)` + utc + ".toPlainTime()"},
		{"temporalPlainDateTime", mockParams{"max": "now"}, `temporal.Instant.fromEpochNanoseconds(mockTemporalKey(c.r,1n,undefined,zonedNow0(c).toPlainDateTime().toZonedDateTime('UTC').epochNanoseconds)` + utc + ".toPlainDateTime()"},
		{"temporalPlainYearMonth", mockParams{"min": "2020-01", "max": "now"}, `temporal.PlainYearMonth.from('0000-01').add({months:Number(mockTemporalKey(c.r,1n,BigInt(temporal.PlainYearMonth.from('0000-01').until(temporal.PlainYearMonth.from("2020-01"),{largestUnit:'months'}).months),BigInt(temporal.PlainYearMonth.from('0000-01').until(zonedNow0(c).toPlainDate().toPlainYearMonth(),{largestUnit:'months'}).months)))})`},
		{"temporalPlainYearMonth", mockParams{"min": "2020-01-01[u-ca=hebrew]"}, ""},
		{"temporalPlainDate", mockParams{"min": 5.0}, ""},
		{"temporalPlainDate", mockParams{"max": "now+1"}, ""},
		{"temporalPlainDate", mockParams{"max": "nowish"}, ""},
		{"temporalPlainDate", mockParams{"min": "2020-01-01", "gt": "2020-01-01"}, ""},
	} {
		nodes := []*reflection.RunType{mockFormatted("root", reflection.KindClass, row.name, row.params)}
		got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
		if row.want == "" {
			if got != "" {
				t.Errorf("%s %v: the walker keeps it, got %s", row.name, row.params, got)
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
		typed := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)})
		if untypedWord.MatchString(typed) || !strings.Contains(typed, "temporalMock0=function(c:MockCall)") {
			t.Errorf("%s %v is untyped: %s", row.name, row.params, typed)
		}
	}
	nodes := []*reflection.RunType{mockFormatted("root", reflection.KindClass, "temporalInstant", nil)}
	if got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(got, "fromEpochMilliseconds(mockInt(") || strings.Contains(got, "temporalMock") {
		t.Errorf("without limits the kind draws: %s", got)
	}
}

// TestMock_DateHoists: equal limits share their parsed clock, and two of the same Temporal type share one function.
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
	for part, want := range map[string]int{"const rNow": 2, "const temporalMock": 1, zonedNow: 1, "const mockEpochMs=": 1} {
		if count := strings.Count(got, part); count != want {
			t.Errorf("%q: want %d, got %d in %s", part, want, count, got)
		}
	}
}

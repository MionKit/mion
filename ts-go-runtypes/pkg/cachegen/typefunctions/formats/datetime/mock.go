package datetime

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The ranges, the order of the clock reads and the edge rules are the walker's (packages/run-types/src/mocking/mockDateTimeBounds.ts).

const lastDateMs = 253402214400000 // 9999-12-31

// mockLimit is a limit's key: fixed, or live code that reads the mock's clock.
type mockLimit struct {
	fixed int64
	live  *codenode.Node
}

func (limit mockLimit) plus(ms int64) mockLimit {
	if limit.live == nil {
		return mockLimit{fixed: limit.fixed + ms}
	}
	sign := ""
	if ms >= 0 {
		sign = "+"
	}
	return mockLimit{live: codenode.Code(limit.live, sign+strconv.FormatInt(ms, 10))}
}

// tightest calls Math.min or Math.max, after settling the fixed limits at build time; nil for no limit.
func tightest(call string, settle func([]int64) int64, limits []mockLimit) *codenode.Node {
	var fixed []int64
	var parts []*codenode.Node
	for _, limit := range limits {
		if limit.live == nil {
			fixed = append(fixed, limit.fixed)
		} else {
			parts = append(parts, limit.live)
		}
	}
	if len(fixed) > 0 {
		parts = append([]*codenode.Node{codenode.Text(strconv.FormatInt(settle(fixed), 10))}, parts...)
	}
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return parts[0]
	}
	args := codenode.List{Separator: ","}
	for _, part := range parts {
		args.Add(part)
	}
	return codenode.Atom(call+"(", args.Done(), ")")
}

type dateMocker struct {
	call   *codenode.Accessor
	ctx    formats.EmitContext
	params map[string]any
	kind   boundKind
	layout boundLayout
}

// noLimits is false for a limit of any type.
func noLimits(params map[string]any) bool {
	for _, bound := range boundOps {
		if _, present := params[bound.key]; present {
			return false
		}
	}
	return true
}

// limit: present is false for none, ok is false for one the walker must read.
func (mocker dateMocker) limit(key string) (limit mockLimit, present, ok bool) {
	raw, present := mocker.params[key]
	if !present {
		return mockLimit{}, false, true
	}
	bound, _ := raw.(string)
	if _, isRelative, problem := parseRelative(bound); isRelative {
		if problem != "" {
			return mockLimit{}, true, false
		}
		clock := relativeClock(mocker.ctx, bound, mocker.layout)
		return mockLimit{live: codenode.Atom(clock, "(", mocker.now(), ")")}, true, true
	}
	key64, readable := comparableLiteral(bound, mocker.kind, mocker.layout)
	return mockLimit{fixed: int64(key64)}, true, readable && mocker.walkerReadsAlike(bound)
}

func (mocker dateMocker) now() *codenode.Node {
	return codenode.Wrap("", mocker.call.Member("r", true).Node(), ".now()")
}

var plainTimeText = regexp.MustCompile(`^(\d\d)(:\d\d(:\d\d(\.\d{3})?)?)?([Zz]|[+-]\d\d:\d\d)?$`)

// walkerReadsAlike is false for a time the runtime reads another way, such as `1:5` or `45:30` as an hour.
func (mocker dateMocker) walkerReadsAlike(bound string) bool {
	if mocker.kind == dateKind {
		return true
	}
	if mocker.kind == dateTimeKind {
		_, half, found := strings.Cut(bound, mocker.layout.split)
		if !found {
			return false
		}
		bound = half
	}
	parts := plainTimeText.FindStringSubmatch(bound)
	if parts == nil {
		return false
	}
	isTwoParts := parts[2] != "" && parts[3] == ""
	return !isTwoParts || parts[1] <= "23" || mocker.layout.time == "mm:ss"
}

// key draws one key between the limits. The upper ones are read first, as the walker does.
func (mocker dateMocker) key(first, last []mockLimit) (*codenode.Node, bool) {
	step := timeGridOf(mocker.layout.time).step.Milliseconds()
	for _, bound := range []struct {
		key   string
		edge  *[]mockLimit
		steps int64
	}{{"max", &last, 0}, {"lt", &last, -1}, {"min", &first, 0}, {"gt", &first, 1}} {
		limit, present, ok := mocker.limit(bound.key)
		if !ok {
			return nil, false
		}
		if !present {
			continue
		}
		if bound.key == "gt" && mocker.kind == dateKind && mocker.layout.date == "YYYY-MM" {
			limit = mocker.nextMonth(limit)
		} else if bound.steps != 0 {
			limit = limit.plus(bound.steps * step)
		}
		*bound.edge = append(*bound.edge, limit)
	}
	args := []*codenode.Node{tightest("Math.min", slices.Min[[]int64], last)}
	if lower := tightest("Math.max", slices.Max[[]int64], first); lower != nil {
		args = append(args, lower)
	}
	return formats.MockDraw(mocker.ctx, mocker.call, purefnids.MockEpochMs, args...), true
}

func (mocker dateMocker) nextMonth(limit mockLimit) mockLimit {
	if limit.live != nil {
		return mockLimit{live: codenode.Atom(mocker.ctx.UsePureFn(purefnids.MockNextMonth), "(", limit.live, ")")}
	}
	return mockLimit{fixed: time.UnixMilli(limit.fixed).UTC().AddDate(0, 1, 0).UnixMilli()}
}

func (mocker dateMocker) text(id string, key *codenode.Node, layouts ...string) *codenode.Node {
	args := codenode.List{Separator: ","}
	args.Add(key)
	for _, layout := range layouts {
		args.Add(jsquote.Double(layout))
	}
	return codenode.Atom(mocker.ctx.UsePureFn(id), "(", args.Done(), ")")
}

func (mocker dateMocker) date() (*codenode.Node, bool) {
	mocker.kind, mocker.layout = dateKind, boundLayout{date: mocker.layout.date}
	var first []mockLimit
	last := []mockLimit{{fixed: lastDateMs}}
	// Without limits a yearless date keeps the full range, or its seeded values would change.
	if grid := dateGridOf(dateKind, mocker.layout.date); !noLimits(mocker.params) && grid.last.Year() == defaultFillYear {
		first, last = []mockLimit{{fixed: grid.first.UnixMilli()}}, []mockLimit{{fixed: grid.last.UnixMilli()}}
	}
	key, ok := mocker.key(first, last)
	if !ok {
		return nil, false
	}
	return mocker.text(purefnids.MockDateLayout, key, mocker.layout.date), true
}

func (mocker dateMocker) time() (*codenode.Node, bool) {
	mocker.kind, mocker.layout = timeKind, boundLayout{time: mocker.layout.time}
	key, ok := mocker.key([]mockLimit{{fixed: 0}}, []mockLimit{{fixed: lastTimeMs(mocker.layout.time)}})
	if !ok {
		return nil, false
	}
	return mocker.text(purefnids.MockTimeLayout, key, mocker.layout.time), true
}

func lastTimeMs(layout string) int64 {
	grid := timeGridOf(layout)
	if grid.endless {
		return (day - time.Millisecond).Milliseconds()
	}
	return grid.last.Milliseconds()
}

func (dateEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	format, _ := readFormat(annotation.Params)
	if _, known := dateFormatPureFn(format); !known {
		return nil, false
	}
	return dateMocker{call: call, ctx: ctx, params: annotation.Params, layout: boundLayout{date: format}}.date()
}

func (timeEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	format, _ := readFormat(annotation.Params)
	if _, known := timeFormatPureFn(format); !known {
		return nil, false
	}
	return dateMocker{call: call, ctx: ctx, params: annotation.Params, layout: boundLayout{time: format}}.time()
}

// EmitMock without limits draws each half; with them, one instant.
func (dateTimeEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	params := annotation.Params
	_, _, layout, ok := dateTimeParts(params)
	if !ok {
		return nil, false
	}
	separator := layout.split
	if raw, present := params["splitChar"].(string); present {
		// An empty one is printed as it is, and only its limits are read with a T.
		separator = raw
	}
	mocker := dateMocker{call: call, ctx: ctx, params: params, kind: dateTimeKind, layout: layout}
	if noLimits(params) {
		date, _ := mocker.date()
		time, _ := mocker.time()
		return codenode.Code(date, "+"+jsquote.Double(separator)+"+", time), true
	}
	key, ok := mocker.key(nil, []mockLimit{{fixed: lastDateMs + lastTimeMs(layout.time)}})
	if !ok {
		return nil, false
	}
	return mocker.text(purefnids.MockDateTimeLayout, key, layout.date, separator, layout.time), true
}

// EmitMock is always cut at now, so a Date with limits is never in the future. Without any the kind draws.
func (nativeDateEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	if noLimits(annotation.Params) {
		return nil, true
	}
	mocker := dateMocker{call: call, ctx: ctx, params: annotation.Params, kind: dateTimeKind, layout: instantLayout}
	key, ok := mocker.key(nil, []mockLimit{{live: mocker.now()}})
	if !ok {
		return nil, false
	}
	return codenode.Atom("new Date(", key, ")"), true
}

// EmitMock settles nothing at build time: each call parses its limits, so one that throws does so when a mock is asked for.
func (e temporalFormatEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	params := annotation.Params
	if noLimits(params) {
		return nil, true
	}
	inner := codenode.Argument("c")
	first, okFirst := e.mockEdge(params, "min", "gt", "+", inner, ctx)
	last, okLast := e.mockEdge(params, "max", "lt", "-", inner, ctx)
	if !okFirst || !okLast {
		return nil, false
	}
	edges := []*codenode.Node{codenode.Text(e.info.Mock.Step), first, last}
	if e.info.Name == "PlainTime" {
		// A missing edge stays inside the day.
		edges = append(edges, codenode.Text("0n"), codenode.Text("86399999999999n"))
	}
	return formats.HoistCall(ctx, "temporalMock", e.info.Name+formats.ParamsKey(params), mockCallParam(ctx, inner), call, func() *codenode.Node {
		mock := e.info.Mock
		return codenode.Code(ctx.UsePureFn(purefnids.MockNeedsTemporal), "(globalThis.Temporal);const temporal=globalThis.Temporal;return ",
			mock.FromKey[0], formats.MockDraw(ctx, inner, purefnids.MockTemporalKey, edges...), mock.FromKey[1])
	}), true
}

func mockCallParam(ctx formats.EmitContext, local *codenode.Accessor) codenode.Param {
	param := codenode.Param{Local: local}
	if ctx.EmitsTypes() {
		param.Type = codenode.NameType(codenode.MockCall)
	}
	return param
}

// mockEdge is a side's limit as a number. ok is false for a broken `now`, or two limits on one side.
func (e temporalFormatEmitter) mockEdge(params map[string]any, inclusive, exclusive, away string, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	raw, present := params[inclusive]
	step := ""
	if beyond, isExclusive := params[exclusive]; isExclusive {
		if present {
			return nil, false
		}
		raw, step = beyond, away+e.info.Mock.Step
	} else if !present {
		return codenode.Text("undefined"), true
	}
	bound, _ := raw.(string)
	value, ok := e.mockLimit(bound, call, ctx)
	if !ok {
		return nil, false
	}
	return codenode.Code(e.info.Mock.ToKey[0], value, e.info.Mock.ToKey[1]+step), true
}

func (e temporalFormatEmitter) mockLimit(bound string, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	_, isRelative, problem := parseRelative(bound)
	if problem != "" {
		return nil, false
	}
	if !isRelative {
		// Another calendar counts other months; only the runtime can tell.
		if e.info.Name == "PlainYearMonth" && strings.Contains(bound, "[") {
			return nil, false
		}
		return codenode.Atom("temporal." + e.info.Name + ".from(" + jsquote.Double(bound) + ")"), true
	}
	// A seeded value depends on neither the live clock nor the host's zone.
	now := ctx.Hoist("zonedNow", "zonedNow", func() *codenode.Node {
		local := codenode.Argument("c")
		random := local.Member("r", true)
		return codenode.Function(codenode.FunctionCode{Params: []codenode.Param{mockCallParam(ctx, local)}, Body: codenode.Code(
			"return ", random, ".isSeeded?globalThis.Temporal.Instant.fromEpochMilliseconds(", random,
			".now()).toZonedDateTimeISO('UTC'):globalThis.Temporal.Now.zonedDateTimeISO()")})
	})
	value := codenode.Atom(now, "(", call, ")"+e.info.Mock.NowPart)
	if shift := bound[len("now"):]; shift != "" {
		op := ".add("
		if shift[0] == '-' {
			op = ".subtract("
		}
		value = codenode.Atom(value, op+"temporal.Duration.from("+jsquote.Double(shift[1:])+"))")
	}
	if e.info.Name == "PlainYearMonth" {
		value = codenode.Atom(value, ".toPlainYearMonth()")
	}
	return value, true
}

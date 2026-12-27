package datetime

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// boundcodegen.go emits min/max checks for date/time/dateTime/native-Date values. Absolute bounds bake as a number
// on the runtime scale; relative `now±P…` bounds hoist a relativeNowKey fn, so JS owns the calendar arithmetic.

// scaleFor returns the relativeNowKey scale arg for a bound kind.
// dateStrToMs floors a date value to UTC midnight, so a date relative bound floors `now` too ('epochDate'), or a
// value of exactly "now-P1Y" would fall below a bound still carrying the current time-of-day.
// dateTime keeps the full instant ('epoch').
func scaleFor(kind boundKind) string {
	switch kind {
	case timeKind:
		return "'timeOfDay'"
	case dateKind:
		return "'epochDate'"
	default:
		return "'epoch'"
	}
}

// boundExpr renders a bound: a baked number if absolute, a call to the hoisted relativeNowKey fn if relative.
func boundExpr(ctx formats.EmitContext, params map[string]any, key string, kind boundKind, layout boundLayout) *codenode.Node {
	bound, present := stringParam(params, key)
	if !present {
		return nil
	}
	if _, isRelative, relErr := parseRelative(bound); isRelative {
		if relErr != "" {
			return nil // already reported by ValidateParams
		}
		// The spec is parsed once in the prologue; only the clock read runs per check.
		args := "(" + strconv.Quote(bound) + "," + scaleFor(kind) + ")"
		clock := ctx.Hoist("rNow", args, func() *codenode.Node {
			return codenode.Wrap("", pureFnAlias(ctx, purefnids.RelativeNowKey), args)
		})
		return codenode.Wrap("", clock, "()")
	}
	keyVal, ok := comparableLiteral(bound, kind, layout)
	if !ok {
		return nil
	}
	return codenode.Text(strconv.FormatInt(int64(keyVal), 10))
}

// valueKeyExpr mirrors Go's dateTimeEpochMs, never Date.parse: that reads a 'T'-joined value as local time, not UTC.
// split is where a dateTime separates its halves, read by that kind alone.
func valueKeyExpr(ctx formats.EmitContext, v *codenode.Accessor, kind boundKind, layout boundLayout, split *codenode.Node) *codenode.Node {
	if kind == timeKind {
		return codenode.Atom(pureFnAlias(ctx, purefnids.TimeStrToMs), "(", v, ","+strconv.Quote(layout.time)+")")
	}
	if kind == dateKind {
		return codenode.Atom(pureFnAlias(ctx, purefnids.DateStrToMs), "(", v, ","+strconv.Quote(layout.date)+")")
	}
	return codenode.Code(pureFnAlias(ctx, purefnids.DateStrToMs), "(", v, ".substring(0,", split, "),'"+layout.date+"')+",
		pureFnAlias(ctx, purefnids.TimeStrToMs), "(", v, ".substring(", split, "+1),'"+valueTimeLayout(layout)+"')")
}

// valueTimeLayout answers ISO for a layout that starts with the hour: that reading takes missing parts as 0, so a value with a
// broken time half gets one error, not one per bound too.
func valueTimeLayout(layout boundLayout) string {
	switch layout.time {
	case "mm", "ss", "mm:ss":
		return layout.time
	}
	return "ISO"
}

type boundOp struct{ key, op string }

// boundOps is the ordered set of bound params and the operator the value must satisfy to PASS; gt/lt are the
// exclusive twins of min/max, mirroring the numeric format family.
// Surviving bounds AND together, at most one per edge: validateMinMax rejects min with gt, and max with lt.
var boundOps = []boundOp{
	{"min", ">="},
	{"max", "<="},
	{"gt", ">"},
	{"lt", "<"},
}

// boundErrorKeys: ops are the bounds the format's errors check loops over.
func boundErrorKeys(ops []boundOp, extra ...string) []string {
	for _, bound := range ops {
		extra = append(extra, bound.key)
	}
	return formats.ErrorKeyList(extra...)
}

// renderedBound's key is as the params spell it, its limit is code.
type renderedBound struct {
	boundOp
	limit *codenode.Node
}

// renderBounds leaves out a bound nobody can parse: format-invalid-params reports it.
func renderBounds(ctx formats.EmitContext, params map[string]any, kind boundKind, layout boundLayout) []renderedBound {
	var bounds []renderedBound
	for _, bound := range boundOps {
		if limit := boundExpr(ctx, params, bound.key, kind, layout); limit != nil {
			bounds = append(bounds, renderedBound{bound, limit})
		}
	}
	return bounds
}

func (bound renderedBound) accepts(valueKey *codenode.Node) *codenode.Node {
	return codenode.Group(valueKey, bound.op, bound.limit)
}

func addBoundChecks(checks *codenode.List, bounds []renderedBound, valueKey *codenode.Node) {
	for _, bound := range bounds {
		checks.Item("", bound.accepts(valueKey), "")
	}
}

// boundValidateChecks reads the value key once: two bounds go into one hoisted function.
func boundValidateChecks(checks *codenode.List, ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, kind boundKind, layout boundLayout) {
	bounds := renderBounds(ctx, params, kind, layout)
	if len(bounds) == 0 {
		return
	}
	split := codenode.Text("dtp")
	if len(bounds) > 1 {
		value, key := codenode.Argument("s"), formats.ParamsKey(map[string]any{"kind": kind, "params": params})
		checks.Item("", formats.HoistCall(ctx, "inBounds", key, formats.Param(ctx, value, "string"), v, func() *codenode.Node {
			inRange := codenode.List{Separator: "&&"}
			addBoundChecks(&inRange, bounds, codenode.Text("key"))
			var body codenode.Builder
			if kind == dateTimeKind {
				body.Add("const ", split, "=", splitSearch(ctx, value, layout.split), ";")
			}
			body.Add("const key=", valueKeyExpr(ctx, value, kind, layout, split), ";return ", inRange.Done())
			return body.Done()
		}), "")
		return
	}
	var key *codenode.Node
	if kind == dateTimeKind {
		value := codenode.Argument("s")
		key = formats.HoistCall(ctx, "dtKey", strconv.Quote(layout.split)+layout.date+","+valueTimeLayout(layout), formats.Param(ctx, value, "string"), v, func() *codenode.Node {
			return codenode.Code("const ", split, "=", splitSearch(ctx, value, layout.split), ";return ", valueKeyExpr(ctx, value, kind, layout, split))
		})
	} else {
		key = valueKeyExpr(ctx, v, kind, layout, split)
	}
	addBoundChecks(checks, bounds, key)
}

// boundTypeErrorChecks pushes one error per failed bound, the bound's key in its formatPath.
func boundTypeErrorChecks(statements *codenode.Statements, ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, split *codenode.Node, path, errorsArr *codenode.Accessor, fmtName string, kind boundKind, layout boundLayout) {
	bounds := renderBounds(ctx, params, kind, layout)
	if len(bounds) == 0 {
		return
	}
	key := valueKeyExpr(ctx, v, kind, layout, split)
	if len(bounds) > 1 {
		local := codenode.Text(ctx.NextLocalVar("bKey"))
		statements.Add("const ", local, "=", key)
		key = local
	}
	addBoundErrors(statements, ctx, params, bounds, key, path, errorsArr, "string", fmtName)
}

func addBoundErrors(statements *codenode.Statements, ctx formats.EmitContext, params map[string]any, bounds []renderedBound, valueKey *codenode.Node, path, errorsArr *codenode.Accessor, expected, fmtName string) {
	for _, bound := range bounds {
		boundVal, _ := stringParam(params, bound.key)
		statements.Add("if(", codenode.Not(bound.accepts(valueKey)), ")",
			formats.FormatErrCall(ctx, path, errorsArr, expected, fmtName, bound.key, strconv.Quote(boundVal)))
	}
}

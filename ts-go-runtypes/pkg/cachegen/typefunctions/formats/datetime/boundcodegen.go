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
func boundExpr(ctx formats.EmitContext, params map[string]any, key string, kind boundKind, layout string) *codenode.Node {
	bound, present := stringParam(params, key)
	if !present || bound == "" {
		return nil
	}
	if _, isRelative, relErr := parseRelative(bound); isRelative {
		if relErr != "" {
			return nil // already reported by ValidateParams
		}
		// The spec is parsed once in the prologue; only the clock read runs per check.
		args := "(" + strconv.Quote(bound) + "," + scaleFor(kind) + ")"
		clock := formats.Hoist(ctx, "rNow", args, func() *codenode.Node {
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
func valueKeyExpr(ctx formats.EmitContext, v *codenode.Accessor, kind boundKind, layout string, split *codenode.Node) *codenode.Node {
	if kind == timeKind {
		return codenode.Atom(pureFnAlias(ctx, purefnids.TimeStrToMs), "(", v, ","+strconv.Quote(layout)+")")
	}
	if kind == dateKind {
		return codenode.Atom(pureFnAlias(ctx, purefnids.DateStrToMs), "(", v, ","+strconv.Quote(layout)+")")
	}
	// dateTime: layout here is the splitChar, and the static bake defaults the nested layouts to ISO too.
	return codenode.Code(pureFnAlias(ctx, purefnids.DateStrToMs), "(", v, ".substring(0,", split, "),'ISO') + ",
		pureFnAlias(ctx, purefnids.TimeStrToMs), "(", v, ".substring(", split, "+1),'ISO')")
}

// boundOps is the ordered set of bound params and the operator the value must satisfy to PASS; gt/lt are the
// exclusive twins of min/max, mirroring the numeric format family.
// Surviving bounds AND together, at most one per edge: validateMinMax rejects min with gt, and max with lt.
var boundOps = []struct {
	key string
	op  string
}{
	{"min", ">="},
	{"max", "<="},
	{"gt", ">"},
	{"lt", "<"},
}

// boundErrorKeys: ops are the bounds the format's errors check loops over.
func boundErrorKeys(ops []struct{ key, op string }, extra ...string) []string {
	for _, bound := range ops {
		extra = append(extra, bound.key)
	}
	return formats.ErrorKeyList(extra...)
}

// boundValidateChecks reads the value key once: two bounds go into one hoisted function.
func boundValidateChecks(checks *codenode.List, ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, kind boundKind, layout string) {
	split := codenode.Text("dtp")
	if hasTwoBounds(params) {
		value := codenode.Argument("s")
		checks.Item("", formats.HoistCall(ctx, "inBounds", boundsKey(params, kind, layout), formats.AnyParam(ctx, value), v, func() *codenode.Node {
			bounds := codenode.List{Separator: " && "}
			boundValidateChecksFromKey(&bounds, ctx, params, codenode.Text("key"), kind, layout)
			inRange := bounds.Done()
			// Bounds nobody can parse render nothing: format-invalid-params reports them.
			if inRange == nil {
				return nil
			}
			var body codenode.Builder
			if kind == dateTimeKind {
				body.Add("const ", split, " = ", splitSearch(ctx, value, layout), ";")
			}
			body.Add("const key = ", valueKeyExpr(ctx, value, kind, layout, split), ";return ", inRange)
			return body.Done()
		}), "")
		return
	}
	var key *codenode.Node
	if kind == dateTimeKind {
		value := codenode.Argument("s")
		key = formats.HoistCall(ctx, "dtKey", strconv.Quote(layout), formats.AnyParam(ctx, value), v, func() *codenode.Node {
			return codenode.Code("const ", split, " = ", splitSearch(ctx, value, layout), ";return ", valueKeyExpr(ctx, value, kind, layout, split))
		})
	} else {
		key = valueKeyExpr(ctx, v, kind, layout, split)
	}
	boundValidateChecksFromKey(checks, ctx, params, key, kind, layout)
}

// boundsKey is the hoist key of the bounds check: params, and the two inputs not in them.
func boundsKey(params map[string]any, kind boundKind, layout string) string {
	paramsKey := formats.ParamsKey(params)
	if paramsKey == "" {
		return ""
	}
	return strconv.Itoa(int(kind)) + strconv.Quote(layout) + paramsKey
}

func hasTwoBounds(params map[string]any) bool {
	count := 0
	for _, bound := range boundOps {
		if value, present := stringParam(params, bound.key); present && value != "" {
			count++
		}
	}
	return count > 1
}

func boundCompare(valueKey *codenode.Node, op string, bound *codenode.Node) *codenode.Node {
	return codenode.Group(valueKey, " "+op+" ", bound)
}

// boundValidateChecksFromKey takes the value key ready made: native Date passes getTime().
func boundValidateChecksFromKey(checks *codenode.List, ctx formats.EmitContext, params map[string]any, valueKey *codenode.Node, kind boundKind, layout string) {
	for _, bound := range boundOps {
		if expr := boundExpr(ctx, params, bound.key, kind, layout); expr != nil {
			checks.Item("", boundCompare(valueKey, bound.op, expr), "")
		}
	}
}

// boundTypeErrorChecks pushes one error per failed bound, the bound's key in its formatPath.
func boundTypeErrorChecks(statements *codenode.Statements, ctx formats.EmitContext, params map[string]any, key, path *codenode.Node, errorsArr, fmtName string, kind boundKind, layout string) {
	if ctx != nil && hasTwoBounds(params) {
		local := codenode.Text(ctx.NextLocalVar("bKey"))
		statements.Add("const ", local, " = ", key)
		key = local
	}
	boundTypeErrorChecksFromKey(statements, ctx, params, key, path, errorsArr, "string", fmtName, kind, layout)
}

// boundTypeErrorChecksFromKey takes the value key ready made: native Date passes getTime().
func boundTypeErrorChecksFromKey(statements *codenode.Statements, ctx formats.EmitContext, params map[string]any, valueKey, path *codenode.Node, errorsArr, expected, fmtName string, kind boundKind, layout string) {
	for _, bound := range boundOps {
		expr := boundExpr(ctx, params, bound.key, kind, layout)
		if expr == nil {
			continue
		}
		boundVal, _ := stringParam(params, bound.key)
		statements.Add("if (", codenode.Not(boundCompare(valueKey, bound.op, expr)), ") ",
			formats.FormatErrCall(ctx, path, errorsArr, expected, fmtName, bound.key, strconv.Quote(boundVal)))
	}
}

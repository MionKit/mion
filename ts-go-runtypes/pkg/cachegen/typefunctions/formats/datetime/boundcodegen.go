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
		clock := codenode.Wrap("", pureFnAlias(ctx, purefnids.RelativeNowKey), "("+strconv.Quote(bound)+","+scaleFor(kind)+")")
		return codenode.Wrap("", hoistOrInline(ctx, "rNow", clock), "()")
	}
	keyVal, ok := comparableLiteral(bound, kind, layout)
	if !ok {
		return nil
	}
	return codenode.Text(strconv.FormatInt(int64(keyVal), 10))
}

// valueKeyExpr mirrors the Go-side dateTimeEpochMs bake, never Date.parse: that reads a 'T'-joined value as local time and would diverge from the UTC-baked bounds.
func valueKeyExpr(ctx formats.EmitContext, vλl string, kind boundKind, layout string) *codenode.Node {
	if kind == timeKind {
		return codenode.Wrap("", pureFnAlias(ctx, purefnids.TimeStrToMs), "("+vλl+","+strconv.Quote(layout)+")")
	}
	if kind == dateKind {
		return codenode.Wrap("", pureFnAlias(ctx, purefnids.DateStrToMs), "("+vλl+","+strconv.Quote(layout)+")")
	}
	// dateTime: layout here is the splitChar, and the static bake defaults the nested layouts to ISO too.
	var key codenode.Builder
	key.Text("((dtp) => ")
	key.Node(pureFnAlias(ctx, purefnids.DateStrToMs))
	key.Text("(", vλl, ".substring(0,dtp),'ISO') + ")
	key.Node(pureFnAlias(ctx, purefnids.TimeStrToMs))
	key.Text("(", vλl, ".substring(dtp+1),'ISO'))(", splitSearch(vλl, layout), ")")
	return key.Done()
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

// boundValidateChecks adds the min/max/gt/lt comparisons, none when no bound is set.
func boundValidateChecks(checks *codenode.List, ctx formats.EmitContext, params map[string]any, vλl string, kind boundKind, layout string) {
	boundValidateChecksFromKey(checks, ctx, params, valueKeyExpr(ctx, vλl, kind, layout), kind, layout)
}

// boundCompare is `(valueKey op bound)`, parentheses included.
func boundCompare(valueKey *codenode.Node, op string, bound *codenode.Node) *codenode.Node {
	var compare codenode.Builder
	compare.Text("(")
	compare.Node(valueKey)
	compare.Text(" ", op, " ")
	compare.Node(bound)
	compare.Text(")")
	return compare.Done()
}

// boundValidateChecksFromKey is boundValidateChecks with a caller-supplied value key, for the native Date
// emitter whose key is the Date's getTime() rather than a parsed string.
func boundValidateChecksFromKey(checks *codenode.List, ctx formats.EmitContext, params map[string]any, valueKey *codenode.Node, kind boundKind, layout string) {
	for _, bound := range boundOps {
		if expr := boundExpr(ctx, params, bound.key, kind, layout); expr != nil {
			checks.Item("", boundCompare(valueKey, bound.op, expr), "")
		}
	}
}

// boundTypeErrorChecks adds error-push statements (one per failed bound),
// tagging formatPath ['min'] / ['max'] / ['gt'] / ['lt'].
func boundTypeErrorChecks(statements *codenode.List, ctx formats.EmitContext, params map[string]any, vλl, pathExpr, errorsArr, fmtName string, kind boundKind, layout string) {
	expected := "string"
	if kind == dateTimeKind && fmtName == "nativeDate" {
		expected = "Date"
	}
	boundTypeErrorChecksFromKey(statements, ctx, params, valueKeyExpr(ctx, vλl, kind, layout), pathExpr, errorsArr, expected, fmtName, kind, layout)
}

// boundTypeErrorChecksFromKey is boundTypeErrorChecks with a
// caller-supplied value key expression (native Date passes getTime()).
func boundTypeErrorChecksFromKey(statements *codenode.List, ctx formats.EmitContext, params map[string]any, valueKey *codenode.Node, pathExpr, errorsArr, expected, fmtName string, kind boundKind, layout string) {
	for _, bound := range boundOps {
		expr := boundExpr(ctx, params, bound.key, kind, layout)
		if expr == nil {
			continue
		}
		boundVal, _ := stringParam(params, bound.key)
		statements.Item("if (!", boundCompare(valueKey, bound.op, expr),
			") "+formats.FormatErrCall(pathExpr, errorsArr, expected, fmtName, bound.key, strconv.Quote(boundVal)))
	}
}

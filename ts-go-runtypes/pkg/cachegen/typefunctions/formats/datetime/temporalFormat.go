package datetime

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// temporalFormatEmitter implements the FormatTemporalX<{min,max}> family over the orderable builtin Temporal
// types, meaning every type with a static `compare` except Duration, which is a length. One emitter is registered
// per type, each carrying the reflection.TemporalInfo naming its constructor, its `Temporal.Now.*` accessor and
// the duration components a relative `now±P` bound may use.
// The uniform static `compare` is why these need no numeric key scale, unlike the string date/time formats.
type temporalFormatEmitter struct {
	info reflection.TemporalInfo
}

func init() {
	for _, info := range reflection.OrderableTemporalInfos() {
		formats.Register(temporalFormatEmitter{info: info})
	}
}

func (e temporalFormatEmitter) Name() string                    { return e.info.FormatName }
func (e temporalFormatEmitter) Kind() reflection.ReflectionKind { return reflection.KindClass }

func (temporalFormatEmitter) ErrorKeys() []string { return boundErrorKeys(temporalBoundOps) }

// relBoundKind maps RelComponentKind to the shared boundKind, so relative bounds reuse the string-date
// component restriction.
func (e temporalFormatEmitter) relBoundKind() boundKind {
	switch e.info.RelComponentKind {
	case "time":
		return timeKind
	case "dateTime":
		return dateTimeKind
	default:
		return dateKind
	}
}

// ValidateParams checks relative `now±P…` grammar and per-type units: calendar units on Instant throw in `.add()`.
// Absolute literals (rich tz + calendar grammar) are left to the hoisted `.from()`, which throws at validator creation.
func (e temporalFormatEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	var errs []string
	for _, key := range []string{"min", "max", "gt", "lt"} {
		bound, ok := stringParam(annotation.Params, key)
		if !ok || bound == "" {
			continue
		}
		parsed, isRelative, relErr := parseRelative(bound)
		if !isRelative {
			continue // absolute literal, validated at runtime by from()
		}
		if relErr != "" {
			errs = append(errs, "Format"+temporalTitle(e.info)+": `"+key+"` "+strconv.Quote(bound)+
				" is not a valid relative bound — "+relErr)
			continue
		}
		errs = append(errs, restrictComponents(parsed, key, e.relBoundKind())...)
	}
	// Same rule as the string-date and number/bigint families: one edge is inclusive or exclusive, never both.
	if hasBound(annotation.Params, "min") && hasBound(annotation.Params, "gt") {
		errs = append(errs, "Format"+temporalTitle(e.info)+": cannot specify both `min` and `gt` (a lower bound is inclusive or exclusive, not both)")
	}
	if hasBound(annotation.Params, "max") && hasBound(annotation.Params, "lt") {
		errs = append(errs, "Format"+temporalTitle(e.info)+": cannot specify both `max` and `lt` (an upper bound is inclusive or exclusive, not both)")
	}
	return errs
}

// temporalBoundOps maps each bound param to the sign the static `compare` result must satisfy to PASS.
// Surviving bounds AND together, at most one per edge (see ValidateParams).
var temporalBoundOps = []struct {
	key string
	op  string
}{
	{"min", ">="},
	{"max", "<="},
	{"gt", ">"},
	{"lt", "<"},
}

// temporalTitle renders the user-facing format name for diagnostics, e.g. "TemporalPlainDate".
func temporalTitle(info reflection.TemporalInfo) string {
	return "Temporal" + info.Name
}

// temporalBoundExpr hoists each `.from(...)` parse into the prologue; `Temporal.Now.X()` must read the clock per call.
func (e temporalFormatEmitter) temporalBoundExpr(ctx formats.EmitContext, bound string) *codenode.Node {
	if !strings.HasPrefix(bound, "now") {
		return hoistOrInline(ctx, "tBound", codenode.Text(e.info.Builtin+".from("+strconv.Quote(bound)+")"))
	}
	rest := bound[len("now"):]
	if rest == "" {
		return codenode.Text(e.info.NowExpr) // bare `now`
	}
	op := "add"
	if rest[0] == '-' {
		op = "subtract"
	}
	duration := hoistOrInline(ctx, "tDur", codenode.Text("Temporal.Duration.from("+strconv.Quote(rest[1:])+")"))
	return codenode.Wrap(e.info.NowExpr+"."+op+"(", duration, ")")
}

// hoistOrInline returns the hoisted const name, or `init` itself when there is no context to hoist into.
func hoistOrInline(ctx formats.EmitContext, prefix string, init *codenode.Node) *codenode.Node {
	if hoisted := formats.HoistConst(ctx, prefix, init); hoisted != nil {
		return hoisted
	}
	return init
}

// boundCompare builds `(Temporal.X.compare(v, <bound>) <op> 0)`.
func (e temporalFormatEmitter) boundCompare(ctx formats.EmitContext, vλl, bound, op string) *codenode.Node {
	return codenode.Wrap("("+e.info.Builtin+".compare("+vλl+", ", e.temporalBoundExpr(ctx, bound), ") "+op+" 0)")
}

func (e temporalFormatEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	checks := codenode.List{Separator: " && "}
	for _, bound := range temporalBoundOps {
		if value, ok := stringParam(annotation.Params, bound.key); ok && value != "" {
			checks.Item("", e.boundCompare(ctx, vλl, value, bound.op), "")
		}
	}
	return checks.Done()
}

func (e temporalFormatEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	statements := codenode.List{Separator: ";"}
	for _, bound := range temporalBoundOps {
		if value, ok := stringParam(annotation.Params, bound.key); ok && value != "" {
			statements.Item("if (!", e.boundCompare(ctx, vλl, value, bound.op),
				") "+formats.FormatErrCall(pathExpr, errorsArr, e.info.Builtin, e.info.FormatName, bound.key, strconv.Quote(value)))
		}
	}
	return statements.Done()
}

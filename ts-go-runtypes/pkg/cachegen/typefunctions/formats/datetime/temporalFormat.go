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

// ValidateParams refuses calendar units on Instant, which throw in `.add()`.
// A fixed limit is refused when `.from()` surely throws or drops a part of it; one the build cannot read is left to that call.
func (e temporalFormatEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	label := "Format" + temporalTitle(e.info)
	errs := emptyBounds(annotation.Params, label)
	if len(errs) != 0 {
		return errs
	}
	for _, key := range []string{"min", "max", "gt", "lt"} {
		bound, ok := stringParam(annotation.Params, key)
		if !ok {
			continue
		}
		parsed, isRelative, relErr := parseRelative(bound)
		if !isRelative {
			if _, _, reading := readTemporalLimit(e.info.Name, bound); reading == limitRefused {
				errs = append(errs, label+": `"+key+"` "+strconv.Quote(bound)+" is not a valid "+e.info.Name+" value")
			} else if part := unusedPart(e.info.Name, bound); part != "" {
				errs = append(errs, label+": `"+key+"` "+strconv.Quote(bound)+" holds `"+part+"`, which "+e.info.Name+" does not use: leave it out")
			}
			continue
		}
		if relErr != "" {
			errs = append(errs, label+": `"+key+"` "+strconv.Quote(bound)+
				" is not a valid relative bound — "+relErr)
			continue
		}
		errs = append(errs, restrictComponents(parsed, label, key, e.relBoundKind())...)
	}
	// Same rule as the string-date and number/bigint families: one edge is inclusive or exclusive, never both.
	if hasBound(annotation.Params, "min") && hasBound(annotation.Params, "gt") {
		errs = append(errs, label+": cannot specify both `min` and `gt` (a lower bound is inclusive or exclusive, not both)")
	}
	if hasBound(annotation.Params, "max") && hasBound(annotation.Params, "lt") {
		errs = append(errs, label+": cannot specify both `max` and `lt` (an upper bound is inclusive or exclusive, not both)")
	}
	if len(errs) != 0 {
		return errs
	}
	return limitMessages(annotation.Params, label, temporalValues(e.info.Name))
}

// temporalBoundOps maps each bound param to the sign the static `compare` result must satisfy to PASS.
// Surviving bounds AND together, at most one per edge (see ValidateParams).
var temporalBoundOps = []boundOp{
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
		return formats.HoistText(ctx, "tBound", e.info.Builtin+".from("+strconv.Quote(bound)+")")
	}
	rest := bound[len("now"):]
	if rest == "" {
		return codenode.Text(e.info.NowExpr + e.info.NowCast) // bare `now`
	}
	op := "add"
	if rest[0] == '-' {
		op = "subtract"
	}
	duration := formats.HoistText(ctx, "tDur", "Temporal.Duration.from("+strconv.Quote(rest[1:])+")")
	return codenode.Wrap(e.info.NowExpr+"."+op+"(", duration, ")"+e.info.NowCast)
}

func (e temporalFormatEmitter) boundCompare(ctx formats.EmitContext, v *codenode.Accessor, bound, op string) *codenode.Node {
	return codenode.Group(e.info.Builtin+".compare(", v, ",", e.temporalBoundExpr(ctx, bound), ")"+op+"0")
}

func (e temporalFormatEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	checks := codenode.List{Separator: "&&"}
	for _, bound := range temporalBoundOps {
		if value, ok := stringParam(annotation.Params, bound.key); ok {
			checks.Add(e.boundCompare(ctx, v, value, bound.op))
		}
	}
	return checks.Done()
}

func (e temporalFormatEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	statements := codenode.Statements{}
	for _, bound := range temporalBoundOps {
		if value, ok := stringParam(annotation.Params, bound.key); ok {
			statements.Add("if(", codenode.Not(e.boundCompare(ctx, v, value, bound.op)), ")",
				formats.FormatErrCall(ctx, path, errorsArr, e.info.Builtin, e.info.FormatName, bound.key, strconv.Quote(value)))
		}
	}
	return statements.Done()
}

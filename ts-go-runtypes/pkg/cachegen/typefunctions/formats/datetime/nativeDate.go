package datetime

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nativeDateEmitter is FormatDate<P>; its bounds take date and time durations, since a Date carries both.
// The class arm checks instanceof and non-NaN, and the default serialisers write the Date.
// KindClass because liftRules (pkg/cachegen/runtype/intersection_collapse.go) lifts the brand onto the SubKindDate node.
type nativeDateEmitter struct{}

func init() {
	formats.Register(nativeDateEmitter{})
}

func (nativeDateEmitter) Name() string                    { return "nativeDate" }
func (nativeDateEmitter) Kind() reflection.ReflectionKind { return reflection.KindClass }

func (nativeDateEmitter) ErrorKeys() []string { return boundErrorKeys(boundOps) }

func (nativeDateEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	return validateMinMax(annotation.Params, "FormatDate", dateTimeKind, instantLayout, instantValues())
}

// EmitValidateCheck adds only the bound guard: the host class arm emits the base Date check itself.
func (nativeDateEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	bounds := renderBounds(ctx, annotation.Params, dateTimeKind, instantLayout)
	if len(bounds) == 0 {
		return nil
	}
	checks := codenode.List{Separator: "&&"}
	addBoundChecks(&checks, bounds, epochKey(v))
	return checks.Done()
}

func (nativeDateEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	bounds := renderBounds(ctx, annotation.Params, dateTimeKind, instantLayout)
	if len(bounds) == 0 {
		return nil
	}
	statements := codenode.Statements{}
	addBoundErrors(&statements, ctx, annotation.Params, bounds, epochKey(v), path, errorsArr, "Date", "nativeDate")
	return statements.Done()
}

// epochKey is a Date's value key: no string to parse.
func epochKey(v *codenode.Accessor) *codenode.Node {
	return codenode.Wrap("", v.Node(), ".getTime()")
}

package datetime

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nativeDateEmitter implements the format named "nativeDate", FormatDate<P>, branding the native JS `Date`.
// Its bounds allow both date AND time duration components, since a Date carries both, and they are added on top
// of the base-kind Date check (instanceof + non-NaN); Date serialises through the existing default serialisers.
// Kind is KindClass because splitBuiltinClassBrand (pkg/cachegen/runtype/intersection_collapse.go) lifts the
// brand off the `Date & {brand}` intersection onto a KindClass / SubKindDate node.
type nativeDateEmitter struct{}

func init() {
	formats.Register(nativeDateEmitter{})
}

func (nativeDateEmitter) Name() string                    { return "nativeDate" }
func (nativeDateEmitter) Kind() reflection.ReflectionKind { return reflection.KindClass }

func (nativeDateEmitter) ErrorKeys() []string { return boundErrorKeys(boundOps) }

// ValidateParams validates the min/max bounds with dateTimeKind; the layout key "T" is only read by the
// best-effort static ordering parse for absolute dateTime literals.
func (nativeDateEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	return validateMinMax(annotation.Params, dateTimeKind, "T")
}

// EmitValidateCheck adds only the bound guard: the host class arm emits the base Date check itself.
func (nativeDateEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	bounds := renderBounds(ctx, annotation.Params, dateTimeKind, "T")
	if len(bounds) == 0 {
		return nil
	}
	checks := codenode.List{Separator: " && "}
	addBoundChecks(&checks, bounds, epochKey(v))
	return checks.Done()
}

func (nativeDateEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	bounds := renderBounds(ctx, annotation.Params, dateTimeKind, "T")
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

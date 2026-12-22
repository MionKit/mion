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
	checks := codenode.List{Separator: " && "}
	boundValidateChecksFromKey(&checks, ctx, annotation.Params, codenode.Wrap("", v.Node(), ".getTime()"), dateTimeKind, "T")
	return checks.Done()
}

func (nativeDateEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	// The value key is the Date's epoch ms directly, so no string parsing is needed.
	statements := codenode.List{Separator: ";"}
	boundTypeErrorChecksFromKey(&statements, ctx, annotation.Params, codenode.Wrap("", v.Node(), ".getTime()"), path, errorsArr, "Date", "nativeDate", dateTimeKind, "T")
	return statements.Done()
}

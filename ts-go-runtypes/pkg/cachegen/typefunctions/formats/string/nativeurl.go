package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nativeUrlEmitter runs the url format's checks over a URL object's href; it lives here for the unexported pattern helpers.
// KindClass because splitBuiltinClassBrand lifts the brand onto the SubKindUrl node, whose class arm emits the instanceof.
type nativeUrlEmitter struct{}

func init() {
	formats.Register(nativeUrlEmitter{})
}

func (nativeUrlEmitter) Name() string                    { return "nativeUrl" }
func (nativeUrlEmitter) Kind() reflection.ReflectionKind { return reflection.KindClass }

func (nativeUrlEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("maxLength", "minLength", "pattern")
}

func (nativeUrlEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	return namedPatternValidate(ctx, annotation, v.Member("href", true))
}

func (nativeUrlEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	return namedPatternErrorsAs(ctx, annotation, v.Member("href", true), path, errorsArr, "URL", "nativeUrl")
}

// ValidateParams: a URL object is never rewritten, so `transform` is refused.
func (nativeUrlEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string
	if _, present := params["transform"]; present {
		errs = append(errs, "Url: `transform` is not supported, a URL object is never rewritten")
	}
	maxLen, hasMax := formats.ReadNumberParam(params, "maxLength")
	minLen, hasMin := formats.ReadNumberParam(params, "minLength")
	if hasMax && hasMin && maxLen < minLen {
		errs = append(errs, "Url: `maxLength` cannot be less than `minLength`")
	}
	return errs
}

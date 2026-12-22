package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// urlEmitter implements the format named "url": FormatUrl / FormatUrlHttp / FormatUrlFile, a pure pattern format.
type urlEmitter struct{}

func init() {
	formats.Register(urlEmitter{})
}

func (urlEmitter) Name() string                    { return "url" }
func (urlEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (urlEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("maxLength", "minLength", "pattern")
}

func (urlEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	return namedPatternValidate(ctx, annotation, v)
}

func (urlEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	return namedPatternErrors(ctx, annotation, v, path, errorsArr, "url")
}

// EmitFormatTransform applies only the declared `transform`: a URL path is case-sensitive, so a blanket
// lowercase is the field's decision, not the format's.
func (urlEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, _ formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return formats.EmitStringTransform(annotation.Params, v)
}

// ValidateParams: the only cross-param rule a URL carries is the shape of its `transform` block.
func (urlEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	return formats.ValidateTransformParams(annotation.Params, "FormatUrl")
}

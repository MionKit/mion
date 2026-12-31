package formats

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// CodeContext keeps the lines and pure function ids an emitter asks for, so its code can run on its own.
type CodeContext struct {
	*ScratchEmitContext
	Lines   []string
	PureFns []string
	shared  map[string]string
}

func NewCodeContext() *CodeContext {
	return &CodeContext{ScratchEmitContext: NewScratchEmitContext(), shared: map[string]string{}}
}

func (ctx *CodeContext) UsePureFn(id string) *codenode.Node {
	ctx.PureFns = append(ctx.PureFns, id)
	return codenode.Text("utl.getPureFn(" + jsquote.Double(id) + ")")
}

func (ctx *CodeContext) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	if name, known := ctx.shared[prefix+key]; known {
		return codenode.Text(name)
	}
	value := build()
	if value == nil {
		return nil
	}
	name := ctx.NextLocalVar(prefix)
	ctx.Lines = append(ctx.Lines, "const "+name+"="+value.Src())
	if key != "" {
		ctx.shared[prefix+key] = name
	}
	return codenode.Text(name)
}

func (ctx *CodeContext) Prologue() string { return strings.Join(ctx.Lines, ";") }

// Sampler is an OPTIONAL Emitter capability: the values a mock builds from the samples the user wrote.
type Sampler interface {
	// WrittenSamples returns whole values, and the params that judge them: a part with no written sample holds a filler
	// and loses its rules. isGenerated tells the build's own pattern samples apart.
	WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any)
}

// RewriteCheck is a function body returning a format's `rewrite` and `errors`, both as its emitters print them.
// Empty when the format rewrites nothing or checks nothing.
func RewriteCheck(emitter Emitter, annotation *reflection.FormatAnnotation) (body string, pureFns []string) {
	transformer, ok := emitter.(FormatTransformer)
	if !ok {
		return "", nil
	}
	ctx, value := NewCodeContext(), codenode.Argument("v")
	rewrite := transformer.EmitFormatTransform(annotation, value, ctx)
	if rewrite == nil {
		return "", nil
	}
	errors := emitter.EmitValidationErrorsCheck(annotation, value, codenode.Argument("pth"), codenode.Argument("er"), ctx)
	if errors == nil {
		return "", nil
	}
	return ctx.Prologue() + ";return{rewrite:v=>" + rewrite.Src() + ",errors:v=>{const pth=[],er=[];" + errors.Src() + ";return er}}", ctx.PureFns
}

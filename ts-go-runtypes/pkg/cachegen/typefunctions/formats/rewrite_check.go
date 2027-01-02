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
	// WrittenSamples returns whole values and the params judging them: a part with no sample holds a filler and no rules.
	// isGenerated tells the build's own pattern samples apart.
	WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any)
}

// RewriteCheck is a function body returning a format's printed `rewrite` and `errors`, empty when it lacks either.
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

// RewriteRule is the rule LiteralCheck reports when the rewrite changes the literal.
const RewriteRule = "transform"

// LiteralCheck is a RewriteCheck body that judges one literal, whatever the sample: its rewrite first, then its rules.
func LiteralCheck(emitter Emitter, annotation *reflection.FormatAnnotation, literal string, withRules, withRewrite bool) (body string, pureFns []string) {
	ctx, value := NewCodeContext(), codenode.Argument("v")
	rules, rewrite := "", ""
	if withRules {
		if errors := emitter.EmitValidationErrorsCheck(annotation, value, codenode.Argument("pth"), codenode.Argument("er"), ctx); errors != nil {
			rules = errors.Src()
		}
	}
	if transformer, ok := emitter.(FormatTransformer); ok && withRewrite {
		if rewritten := transformer.EmitFormatTransform(annotation, value, ctx); rewritten != nil {
			rewrite = "const text=" + rewritten.Src() + ";if(text!==v)return[{format:{formatPath:['" + RewriteRule + "'],val:''},text}];"
		}
	}
	if rules == "" && rewrite == "" {
		return "", nil
	}
	// A pattern that does not compile throws here: outside a `try` it would end the engine for every later check.
	return "const judge=()=>{" + ctx.Prologue() + ";const v=" + literal + ",pth=[],er=[];" + rewrite + rules +
		// `errorType` names the part of the value that is wrong, such as a label of a domain.
		";return er.map(({format})=>format.errorType?{format:{val:format.val,formatPath:[format.errorType+' '+format.formatPath.join('.')]}}:{format})};" +
		"let found;return{rewrite:()=>found[0]?.text??'',errors:()=>{if(found)return found;try{found=judge()}catch{found=[]}return[]}}", ctx.PureFns
}

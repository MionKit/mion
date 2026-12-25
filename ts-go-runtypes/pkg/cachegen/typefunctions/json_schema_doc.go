package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// JsonSchemaDocEmitter is the `jsonSchema` (jsc) family: a build-time factory whose fn RETURNS the type's JSON Schema
// document, which consumers call once and post-process at runtime (portable strip, target check).
// The renderer's own walk handles children, cycles close via `$defs`, and no cross-entry deps are emitted.
type JsonSchemaDocEmitter struct{}

// Args — single ignored value arg, the walker's minimal frame shape.
func (JsonSchemaDocEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports — every node has a document (the renderer is total).
func (JsonSchemaDocEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

// IsRTInlined — always: the document renders whole at the root.
func (JsonSchemaDocEmitter) IsRTInlined(ctx *InlineContext) bool {
	return true
}

// EmitVisitor has no kind switch: it renders the whole document at the root and never enters a child frame.
// Union layouts come from the encoders' REAL buildFlatLayout, so the document and the `[index, value]` wire cannot disagree.
func (JsonSchemaDocEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, expectedCType CodeType) RTCode {
	reflection.WalkGraphResolved(rt, ctx.ResolveRef, func(node *reflection.RunType) reflection.WalkAction {
		reportInvalidParams(node, ctx)
		return reflection.WalkContinue
	})
	doc := schemadoc.RenderDocumentWire(rt, ctx.ResolveRef, wireHooksForContext(ctx))
	for _, warning := range doc.Warnings {
		ctx.EmitDiagnostic(diagnostics.CodeJsonSchemaRuleLeftOut, warning.Where, warning.Rule)
	}
	return RTCode{Node: textNode("return " + doc.Source + ";"), Type: CodeRB}

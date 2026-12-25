package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// JsonSchemaDocEmitter is the `jsonSchema` (jsc) family: its fn returns the document jsonSchemaDoc.ts post-processes.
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
}

func (JsonSchemaDocEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

func wireHooksForContext(ctx *EmitContext) schemadoc.WireHooks {
	return schemadoc.WireHooks{
		UnionLayout: func(union *reflection.RunType) *schemadoc.UnionWireLayout {
			return unionWireLayoutFor(union, ctx)
		},
		FixedTuples: ctx.FixedTuples(),
		AbsentMarker: func(child *reflection.RunType) string {
			return absentMarkerOf(child, ctx)
		},
		TemplateKeyPattern: func(key *reflection.RunType) string {
			pattern, _ := buildTemplateLiteralRegex(key)
			return pattern
		},
	}
}

// unionWireLayoutFor only copies the encoders' keyed layout, so the document and the `[index, value]` wire agree.
func unionWireLayoutFor(union *reflection.RunType, ctx *EmitContext) *schemadoc.UnionWireLayout {
	layout := wireUnionOf(union, ctx, wireKeyed)
	wire := &schemadoc.UnionWireLayout{NeedsDiscriminator: layout.NeedsDiscriminator, LinkedProps: hasLinkedProps(layout)}
	for _, member := range layout.AtomicMembers {
		wire.Atomics = append(wire.Atomics, schemadoc.UnionWireAtomic{Node: member.Resolved, Index: member.OriginalIndex})
	}
	for _, member := range layout.ObjectMembers {
		wire.Objects = append(wire.Objects, member.Resolved)
	}
	for _, mergedProp := range layout.MergedProps {
		prop := schemadoc.UnionWireProp{
			Name: mergedProp.Name, IsSafeName: mergedProp.IsSafeName, Required: mergedProp.Required,
			NeedsDiscriminator: mergedProp.NeedsDiscriminator,
		}
		for _, candidate := range mergedProp.Candidates {
			prop.Candidates = append(prop.Candidates, candidate.Resolved)
		}
		wire.MergedProps = append(wire.MergedProps, prop)
	}
	return wire
}

func hasLinkedProps(layout FlatLayout) bool {
	differing := 0
	for _, mergedProp := range layout.MergedProps {
		if !sameInEveryMember(mergedProp, len(layout.ObjectMembers)) {
			differing++
		}
	}
	return differing > 1
}

func sameInEveryMember(mergedProp FlatMergedProp, memberCount int) bool {
	if len(mergedProp.Candidates) != 1 || mergedProp.HasStrippedCandidate {
		return false
	}
	candidate := mergedProp.Candidates[0]
	return len(candidate.Members) == memberCount && (mergedProp.Required || candidate.Optional)
}

// EmitDependencyCall is unreachable (IsRTInlined is always true).
func (JsonSchemaDocEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	panic("typefns: the jsonSchema emitter never dep-calls (the document renders whole at the root)")
}

// IsNoopType is false: the root always returns the rendered document.
func (JsonSchemaDocEmitter) IsNoopType(_ *reflection.RunType, _ *EmitContext) bool {
	return false
}

// Finalize — the body is always the single return statement; never a noop.
func (JsonSchemaDocEmitter) Finalize(codenode.Value, *codenode.Accessor) (*codenode.Node, bool) {
	return nil, false
}

// ReturnName — unused (the body always returns explicitly).
func (JsonSchemaDocEmitter) ReturnName() string {
	return "v"
}

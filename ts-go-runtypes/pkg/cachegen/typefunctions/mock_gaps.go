package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// mockGap is why a native program cannot hold the mock of a type.
// A union, optional member or list leaves such a type out, as one with no value; anywhere else its mock throws.
type mockGap struct{ what, wayOut string }

const (
	mockToOptional = "Make the place that holds it optional, or run this mock on Node."
	mockToNode     = "Run this mock on Node."
)

var (
	mockGapSerialize  = mockGap{"a class with its own `serialize`", mockToOptional}
	mockGapKey        = mockGap{"a Set item or Map key of undefined", mockToOptional}
	mockGapLoop       = mockGap{"a Map or Set in a type that holds itself", mockToOptional}
	mockGapHidden     = mockGap{"a Map or Set of a class with a private or protected member", mockToOptional}
	mockGapConversion = mockGap{"a Set or Map that a rule turns into one of another type", mockToNode}
)

// mockGapOf says what stands in the way at rt itself, the zero mockGap for nothing.
func mockGapOf(rt *reflection.RunType, ctx *EmitContext) mockGap {
	if rt == nil || rt.Kind != reflection.KindClass {
		return mockGap{}
	}
	if isSetOrMap(rt) {
		return mockCollectionGap(rt, ctx)
	}
	if registration, isRegistered := scriptcClassReg(rt, ctx); isRegistered && registration.HasSerialize {
		// Its deserialize reads the wire, which a mock does not have.
		return mockGapSerialize
	}
	return mockGap{}
}

func mockCollectionGap(rt *reflection.RunType, ctx *EmitContext) mockGap {
	switch profile := ctx.Profile(); {
	case profile.RefusesMockUndefinedKeys() && mockIsUndefined(ctx.ResolveRef(iterableInnerTypes(rt, ctx)[0])):
		return mockGapKey
	case !profile.RefusesMockCollectionsBehindTwoTypes():
		return mockGap{}
	case mockOnLoop(rt, ctx):
		return mockGapLoop
	case mockReachesHiddenMember(rt, ctx):
		return mockGapHidden
	}
	return mockGap{}
}

func (gap mockGap) throw(ctx *EmitContext) RTCode {
	return RTCode{Type: CodeRB, Node: mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock `"+mockPlaceText(ctx)+"` in a native program, which cannot hold "+gap.what+". "+gap.wayOut)))}
}

// mockPlaceText names the node by the members that lead to it, from the type the function is for.
func mockPlaceText(ctx *EmitContext) string {
	place := ""
	for i, item := range ctx.walker.Stack {
		if i == 0 {
			place = rtTypeName(item.RT)
			if isSetOrMap(item.RT) {
				var inner []string
				for _, of := range iterableInnerTypes(item.RT, ctx) {
					inner = append(inner, rtTypeName(ctx.ResolveRef(of)))
				}
				place += "<" + strings.Join(inner, ", ") + ">"
			}
		} else if item.RT.Kind == reflection.KindProperty || item.RT.Kind == reflection.KindPropertySignature {
			place = reflection.MemberPath(place, item.RT.Name)
		} else if item.RT.Kind == reflection.KindTupleMember && item.RT.Position != nil {
			place += "[" + strconv.Itoa(*item.RT.Position) + "]"
		}
	}
	return place
}

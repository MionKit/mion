package typefunctions

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// mockGap is why a native program cannot hold the mock of a type. A union, an optional member or a list leaves such a type
// out, as one with no value; anywhere else its mock throws.
type mockGap struct{ what, wayOut string }

const (
	mockToOptional = "Make the place that holds it optional, or run this mock on Node."
	mockToValues   = "Supply its value with a function in the `values` option."
	mockToNode     = "Run this mock on Node."
	mockToData     = "Leave `nonDataTypes` off, or run this mock on Node."
)

var (
	mockGapBare       = mockGap{"a RegExp or function outside an object", mockToOptional}
	mockGapArms       = mockGap{"any arm of the union", mockToOptional}
	mockGapSerialize  = mockGap{"a class with its own `serialize`", mockToOptional}
	mockGapKey        = mockGap{"a Set item or Map key of undefined or RegExp", mockToOptional}
	mockGapLoop       = mockGap{"a Map or Set in a type that holds itself", mockToOptional}
	mockGapHidden     = mockGap{"a Map or Set of a class with a private or protected member", mockToOptional}
	mockGapCount      = mockGap{"key rules beside a method or a member that is no data", mockToValues}
	mockGapConversion = mockGap{"a Set or Map that a rule turns into one of another type", mockToNode}
	mockGapNoData     = mockGap{"a value that is no data", mockToData}
)

// mockGapOf says what stands in the way at rt itself, the zero mockGap for nothing.
//
//mion:kind-subset
func mockGapOf(rt *reflection.RunType, ctx *EmitContext) mockGap {
	if !ctx.Profile().BuildsNative() {
		return mockGap{}
	}
	switch rt.Kind {
	case reflection.KindRegexp, reflection.KindFunction, reflection.KindCallSignature:
		if mockIsBare(rt, ctx) {
			return mockGapBare
		}
	case reflection.KindTuple:
		if slices.ContainsFunc(tupleMembers(rt, ctx), func(slot *reflection.RunType) bool {
			return !slot.Optional && !isRestTupleMember(slot) && mockIsBare(slot.Child, ctx)
		}) {
			return mockGapBare
		}
	case reflection.KindPromise:
		if mockIsBare(rt.Child, ctx) {
			return mockGapBare
		}
	case reflection.KindUnion:
		if ctx.Profile().RefusesMockArmsTheTypeLacks() && len(rt.Children) > 0 && !slices.ContainsFunc(rt.Children, func(arm *reflection.RunType) bool {
			return reflection.ValueNonData(arm, ctx.ResolveRef) == reflection.Data
		}) {
			return mockGapArms
		}
	case reflection.KindObjectLiteral:
		return mockMemberGap(rt, ctx)
	case reflection.KindClass:
		if isSetOrMap(rt) {
			return mockCollectionGap(rt, ctx)
		}
		if registration, isRegistered := scriptcClassReg(rt, ctx); isRegistered && registration.HasSerialize {
			// Its deserialize reads the wire, which a mock does not have.
			return mockGapSerialize
		}
		return mockMemberGap(rt, ctx)
	}
	return mockGap{}
}

func mockCollectionGap(rt *reflection.RunType, ctx *EmitContext) mockGap {
	switch profile := ctx.Profile(); {
	case profile.RefusesMockUndefinedOrRegExpKeys() && mockIsUndefinedOrRegExp(ctx.ResolveRef(iterableInnerTypes(rt, ctx)[0])):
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

func mockMemberGap(rt *reflection.RunType, ctx *EmitContext) mockGap {
	if ctx.Profile().RefusesMockCountsOfDroppedKeys() && mockBoundsOf(rt).hasKeyRules() && mockHasHiddenKey(rt, ctx) {
		return mockGapCount
	}
	for _, ref := range objectMembers(rt) {
		if member := ctx.ResolveRef(ref); mockLosesList(member, ctx) {
			return mockGap{"its member `" + member.Name + "`, which is no data", mockToOptional}
		}
	}
	return mockGap{}
}

// mockLosesList: `DataOnly<T>` keeps a list, Map or Set of non-data, `T_<id>` drops it.
//
//mion:kind-subset
func mockLosesList(member *reflection.RunType, ctx *EmitContext) bool {
	if member == nil || member.Optional || member.IsStatic || !isMockField(member) {
		return false
	}
	child := ctx.ResolveRef(member.Child)
	switch child.Kind {
	case reflection.KindArray, reflection.KindTuple:
	case reflection.KindClass:
		if !isSetOrMap(child) {
			return false
		}
	default:
		return false
	}
	return reflection.ValueNonData(child, ctx.ResolveRef) != reflection.Data
}

// mockIsBare: such a value is held only as a member, where its key can be missing.
//
//mion:kind-subset
func mockIsBare(rt *reflection.RunType, ctx *EmitContext) bool {
	if !ctx.Profile().RefusesMockNonDataValues() {
		return false
	}
	resolved := ctx.ResolveRef(rt)
	if resolved == nil {
		return false
	}
	switch resolved.Kind {
	case reflection.KindRegexp, reflection.KindFunction, reflection.KindCallSignature:
		return true
	case reflection.KindUnion:
		return len(resolved.Children) > 0 && !slices.ContainsFunc(resolved.Children, func(arm *reflection.RunType) bool {
			return ctx.ResolveRef(arm).Kind != reflection.KindSymbol && !mockIsBare(arm, ctx)
		})
	}
	return false
}

// mockHasNoItem: no value goes in a list, slot or collection of rt.
func mockHasNoItem(rt *reflection.RunType, ctx *EmitContext) bool {
	return mockHasNoValue(rt, ctx) || mockIsBare(rt, ctx)
}

// mockCountAsked is count for an item that only `values` can answer for. Nil: nothing can.
func mockCountAsked(item *reflection.RunType, named mockNamed, count *codenode.Node, ctx *EmitContext) *codenode.Node {
	resolved := ctx.ResolveRef(item)
	if !named.isSet() || mockGapOf(resolved, ctx).wayOut != mockToValues {
		return nil
	}
	return codenode.Code(named.isNamed(), "?", codenode.Group(count), ":(void(", count, "),0)")
}

func (gap mockGap) throw(ctx *EmitContext) RTCode {
	return RTCode{Type: CodeRB, Node: mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock `"+mockPlaceText(ctx)+"` in a native program, which cannot hold "+gap.what+". "+gap.wayOut)))}
}

// mockPlaceText names the node by the members that lead to it, from the type the function is for.
func mockPlaceText(ctx *EmitContext) string {
	var place strings.Builder
	for i, item := range ctx.walker.Stack {
		if i == 0 {
			place.WriteString(rtTypeName(item.RT))
			if isSetOrMap(item.RT) {
				var inner []string
				for _, of := range iterableInnerTypes(item.RT, ctx) {
					inner = append(inner, rtTypeName(ctx.ResolveRef(of)))
				}
				place.WriteString("<" + strings.Join(inner, ", ") + ">")
			}
		} else if item.RT.Kind == reflection.KindProperty || item.RT.Kind == reflection.KindPropertySignature {
			place.WriteString("." + item.RT.Name)
		}
	}
	return place.String()
}

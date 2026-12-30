package typefunctions

import (
	"slices"
	"strconv"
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
//mion:every-kind TestKindHelpers_EveryKindHasARow
func mockGapOf(rt *reflection.RunType, ctx *EmitContext) mockGap {
	if rt == nil {
		return mockGap{}
	}
	if mockIsBare(rt, ctx) && rt.Kind != reflection.KindUnion {
		return mockGapBare
	}
	switch rt.Kind {
	case reflection.KindTuple:
		if slices.ContainsFunc(tupleMembers(rt, ctx), func(slot *reflection.RunType) bool {
			return !slot.Optional && !isRestTupleMember(slot) && mockIsBare(slot.Child, ctx)
		}) {
			return mockGapBare
		}
		return mockGap{}
	case reflection.KindPromise:
		if mockIsBare(rt.Child, ctx) {
			return mockGapBare
		}
		return mockGap{}
	case reflection.KindUnion:
		if ctx.Profile().RefusesMockArmsTheTypeLacks() && len(rt.Children) > 0 && !slices.ContainsFunc(rt.Children, func(arm *reflection.RunType) bool {
			return valueNonData(arm, ctx) == reflection.Data
		}) {
			return mockGapArms
		}
		return mockGap{}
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
	case reflection.KindRef, reflection.KindNever, reflection.KindAny, reflection.KindUnknown,
		reflection.KindVoid, reflection.KindObject, reflection.KindString, reflection.KindNumber,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return mockGap{}
	}
	panic("unreachable")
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
	if !ctx.Profile().DataOnlyValues() || !isMockField(member) || member.Optional {
		return false
	}
	child := ctx.ResolveRef(member.Child)
	if child == nil {
		return false
	}
	switch child.Kind {
	case reflection.KindArray, reflection.KindTuple:
	case reflection.KindClass:
		if !isSetOrMap(child) {
			return false
		}
	default:
		return false
	}
	return valueNonData(child, ctx) != reflection.Data
}

// mockIsBare: such a value is held only as a member, where its key can be missing.
func mockIsBare(rt *reflection.RunType, ctx *EmitContext) bool {
	if !ctx.Profile().RefusesMockNonDataValues() {
		return false
	}
	resolved := ctx.ResolveRef(rt)
	if resolved == nil {
		return false
	}
	if resolved.Kind == reflection.KindUnion {
		return len(resolved.Children) > 0 && !slices.ContainsFunc(resolved.Children, func(arm *reflection.RunType) bool {
			return nonDataOf(ctx.ResolveRef(arm), ctx) != reflection.NonDataSymbol && !mockIsBare(arm, ctx)
		})
	}
	return resolved.Kind == reflection.KindRegexp || isCallableValue(resolved, ctx)
}

// mockHasNoItem: no value goes in a list, slot or collection of rt.
func mockHasNoItem(rt *reflection.RunType, ctx *EmitContext) bool {
	return mockHasNoValue(rt, ctx) || mockIsBare(rt, ctx)
}

// mockCountOf is count, drawn all the same when no item goes in, so the values after the list do not move.
// hasNone: not even `values` can answer for an item.
func mockCountOf(item *reflection.RunType, named mockNamed, count *codenode.Node, ctx *EmitContext) (asked *codenode.Node, hasNone bool) {
	if !mockHasNoItem(item, ctx) {
		return count, false
	}
	if !named.isSet() || mockGapOf(ctx.ResolveRef(item), ctx) != mockGapCount {
		return count, true
	}
	return codenode.Code(named.isNamed(), "?", codenode.Group(count), ":(void(", count, "),0)"), false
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

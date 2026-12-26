package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// jsonWireSupports is the ONE supported-kind set for every JSON-wire family, so a kind gaining JSON support lands here once.
// KindNever / KindPromise / SubKindNonSerializable are SUPPORTED so each family's EmitVisitor can emit a throwing factory.
// KindArray needs a non-nil child, or EmitVisitor panics.
// KindIntersection is a defensive noop: tsgo resolves intersections, but a resolution path could leave one.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func jsonWireSupports(rt *reflection.RunType) bool {
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindVoid,
		reflection.KindNull, reflection.KindUndefined,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindSymbol,
		reflection.KindObject, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindEnum:
		return true
	case reflection.KindNever:
		return true
	case reflection.KindArray:
		return rt.Child != nil
	case reflection.KindObjectLiteral:
		return true
	case reflection.KindProperty, reflection.KindPropertySignature:
		return true
	case reflection.KindIndexSignature:
		return true
	case reflection.KindTuple:
		return true
	case reflection.KindTupleMember:
		return true
	case reflection.KindUnion:
		return len(rt.Children) > 0
	case reflection.KindIntersection:
		return true
	case reflection.KindTemplateLiteral:
		return true
	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		return true
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindDate, reflection.SubKindUrl, reflection.SubKindNone,
			reflection.SubKindMap, reflection.SubKindSet,
			reflection.SubKindNonSerializable:
			return true
		}
		return reflection.IsTemporalSubKind(rt.SubKind)
	case reflection.KindPromise:
		return true
	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

// placeholderRefs adds `| null` to each BatchNull slot (wireTupleSlot) in a fixedTuples root tuple's encoder types,
// so a typed encoder takes the batch placeholder as is.
func placeholderRefs(rt *reflection.RunType, ctx *EmitContext) typeRefs {
	refs := refsOf(rt.ID)
	root := ctx.ResolveRef(rt)
	if !ctx.FixedTuples() || rt.ID == "" || root == nil || root.Kind != reflection.KindTuple {
		return refs
	}
	tuple := wireTupleOf(root, ctx)
	restIndex := tuple.RestIndex
	// Indexed access past a middle rest names the rest's type, not the trailing slot's.
	if tuple.MiddleRest() {
		return refs
	}
	if !slices.ContainsFunc(tuple.Slots, func(slot wireTupleSlot) bool { return slot.BatchNull }) {
		return refs
	}
	value, wire, compact := refs.typeOf(rowValue), refs.typeOf(rowWire), refs.typeOf(rowCompact)
	inputSlots := make([]codenode.TSItem, len(tuple.Slots))
	wireSlots, compactSlots := make([]codenode.TSItem, len(tuple.Slots)), make([]codenode.TSItem, len(tuple.Slots))
	for i, slot := range tuple.Slots {
		orNull := func(of *codenode.TSType) *codenode.TSType {
			if slot.BatchNull {
				return codenode.UnionType(of, typeNull)
			}
			return of
		}
		wireSlot := func(of *codenode.TSType) codenode.TSItem {
			if i == restIndex && slot.BatchNull {
				return codenode.TSItem{Type: orNull(of.Items()).Parens().Array()}
			}
			return codenode.TSItem{Type: orNull(of)}
		}
		inputSlots[i] = codenode.TSItem{Type: orNull(value.At(i))}
		switch {
		case i == restIndex:
			inputSlots[i] = codenode.TSItem{Type: inputSlots[i].Type.Parens().Array(), Rest: true}
		case slot.Member.Optional:
			inputSlots[i] = codenode.TSItem{Type: inputSlots[i].Type.Parens(), Optional: true}
		}
		wireSlots[i], compactSlots[i] = wireSlot(wire.At(i)), wireSlot(compact.At(i))
	}
	refs.input = codenode.TupleType(inputSlots...)
	refs.wire = codenode.TupleType(wireSlots...)
	refs.compact = codenode.TupleType(compactSlots...)
	return refs
}

func acceptsNull(rt *reflection.RunType, ctx *EmitContext) bool {
	walk := &acceptsNullWalk{}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.acceptsNullVisitor, OnNil: false, OnReentry: false, KeepSeen: true,
	}
	return walk.check.Visit(rt)
}

// acceptsNullWalk is acceptsNull's walk: an OR, so a nil node and a re-entry answer false.
type acceptsNullWalk struct {
	check reflection.CheckWalk[bool]
}

//mion:visitor TestJsonChecks_EveryKindHasARow
func (walk *acceptsNullWalk) acceptsNullVisitor(rt *reflection.RunType) bool {
	switch rt.Kind {
	case reflection.KindNull, reflection.KindAny, reflection.KindUnknown:
		return true
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if walk.check.Visit(member) {
				return true
			}
		}
		return false
	case reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// emitElementLoop is the in-place walk prepare / restore / compact-restore share for arrays and rest tuple items.
func emitElementLoop(child *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, start int, end *codenode.Node) RTCode {
	return emitElementLoopSkipping(child, ctx, v, start, end, false)
}

// emitElementLoopSkipping is emitElementLoop that leaves a `null` item alone when skipNull is set.
func emitElementLoopSkipping(child *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, start int, end *codenode.Node, skipNull bool) RTCode {
	index := ctx.counterFrom("i", start)
	item := v.Index(index)
	ctx.SetChildAccessor(item)
	childRT := ctx.CompileChild(child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if skipNull {
		childRT = statements("if(", item, "!==null){", childRT.Node, "}")
	}
	// Array.isArray first: the bound reads `.length`, so `{"length": 1e9}` would loop a billion times.
	return whenArray(ctx, v, countLoop(index, end, childRT))
}

package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// jsonWireSupports is the ONE supported-kind set for every JSON-wire family (prepare, restore,
// stringify and the compact / safe variants), so a kind gaining JSON support lands here once.
// KindNever / KindPromise / SubKindNonSerializable are SUPPORTED so each family's Emit can surface
// its own runtime-throwing factory; KindArray gates on a non-nil child, which Emit would panic on.
// KindIntersection is resolved by tsgo at the checker layer; supported as a defensive noop in case
// a resolution path produces an unresolved intersection.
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

// placeholderRefs types a fixedTuples root tuple's encoder input and wires with `null |` on each BatchNull slot
// (wireTupleSlot), so a typed encoder takes the batch placeholder as is. Plain refs for any other root.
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
	inputs := make([]string, 0, len(tuple.Slots))
	wires := make([]string, 0, len(tuple.Slots))
	placeholders := false
	for i, slot := range tuple.Slots {
		member := slot.Member
		input := TypeRef(rt.ID) + "[" + strconv.Itoa(i) + "]"
		// %X stands for the wire's own name, W_<id> or C_<id>: both index the same slots.
		wire := "%X[" + strconv.Itoa(i) + "]"
		takesNull := slot.BatchNull
		if takesNull {
			placeholders = true
			input = "null | " + input
		}
		switch {
		case i == restIndex:
			input = "...(" + input + ")[]"
			if takesNull {
				wire = "(null | " + wire + "[number])[]"
			}
		case member.Optional:
			input = "(" + input + ")?"
		}
		if takesNull && i != restIndex {
			wire = "null | " + wire
		}
		inputs = append(inputs, input)
		wires = append(wires, wire)
	}
	if !placeholders {
		return refs
	}
	refs.input = "[" + strings.Join(inputs, ", ") + "]"
	wire := "[" + strings.Join(wires, ", ") + "]"
	refs.wire = strings.ReplaceAll(wire, "%X", WireTypeRef(rt.ID))
	refs.compact = strings.ReplaceAll(wire, "%X", CompactTypeRef(rt.ID))
	return refs
}

// acceptsNull reports whether rt's value can be null.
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
// A CodeNS child propagates so the walker latches the unsupported leaf.
func emitElementLoop(child *reflection.RunType, ctx *EmitContext, v, start, end string) RTCode {
	return emitElementLoopSkipping(child, ctx, v, start, end, false)
}

// emitElementLoopSkipping is emitElementLoop that leaves a `null` item alone when skipNull is set.
func emitElementLoopSkipping(child *reflection.RunType, ctx *EmitContext, v, start, end string, skipNull bool) RTCode {
	iVar := ctx.NextLocalVar("i")
	item := v + "[" + iVar + "]"
	ctx.SetChildAccessor(item)
	childRT := ctx.CompileChild(child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	if skipNull {
		childRT.Code = "if (" + item + " !== null) {" + childRT.Code + "}"
	}
	// Array.isArray first: the bound reads the value's `.length`, so `{"length": 1e9}` would loop a billion times.
	// A non-array is left untouched for the check that follows to refuse.
	body := "if (Array.isArray(" + v + ")) {for (let " + iVar + " = " + start + "; " + iVar + " < " + end + "; " + iVar + "++) {" + childRT.Code + "}}"
	return RTCode{Code: body, Type: CodeS}
}

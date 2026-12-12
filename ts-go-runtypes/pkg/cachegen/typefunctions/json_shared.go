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
	}
	return false
}

// passesNullPlaceholder reports a fixedTuples root params slot that cannot hold null: a batch `null` passes instead
// of throwing, the server writes the mapped value. Without fixedTuples the client sends plain wire form instead.
func passesNullPlaceholder(child *reflection.RunType, ctx *EmitContext) bool {
	return ctx.FixedTuples() && !acceptsNull(child, ctx, map[*reflection.RunType]bool{})
}

// placeholderRefs types a fixedTuples root tuple's encoder input and wire with `null |` on each slot where
// passesNullPlaceholder holds, so a typed encoder takes the batch placeholder as is. Plain refs for any other root.
func placeholderRefs(rt *reflection.RunType, ctx *EmitContext) typeRefs {
	refs := refsOf(rt.ID)
	root := ctx.ResolveRef(rt)
	if !ctx.FixedTuples() || rt.ID == "" || root == nil || root.Kind != reflection.KindTuple {
		return refs
	}
	members := tupleMembers(root, ctx)
	restIndex := tupleRestIndex(members)
	// Indexed access past a middle rest names the rest's type, not the trailing slot's.
	if restIndex >= 0 && restIndex != len(members)-1 {
		return refs
	}
	inputs := make([]string, 0, len(members))
	wires := make([]string, 0, len(members))
	placeholders := false
	for i, member := range members {
		input := TypeRef(rt.ID) + "[" + strconv.Itoa(i) + "]"
		wire := WireTypeRef(rt.ID) + "[" + strconv.Itoa(i) + "]"
		takesNull := member.Child != nil && ctx.ResolveRef(member.Child) != nil && passesNullPlaceholder(member.Child, ctx)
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
	refs.wire = "[" + strings.Join(wires, ", ") + "]"
	return refs
}

func acceptsNull(rt *reflection.RunType, ctx *EmitContext, seen map[*reflection.RunType]bool) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil || seen[rt] {
		return false
	}
	seen[rt] = true
	switch rt.Kind {
	case reflection.KindNull, reflection.KindAny, reflection.KindUnknown:
		return true
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if acceptsNull(member, ctx, seen) {
				return true
			}
		}
	}
	return false
}

// emitElementLoop is the shared in-place element walk the mutating JSON families (prepare /
// restore / compact-restore) use for arrays and rest tuple tails. Empty child code collapses the
// loop to a noop; a CodeNS child propagates so the walker latches the unsupported leaf.
func emitElementLoop(child *reflection.RunType, ctx *EmitContext, v, start string) RTCode {
	return emitElementLoopSkipping(child, ctx, v, start, false)
}

// emitElementLoopSkipping is emitElementLoop that leaves a `null` item alone when skipNull is set.
func emitElementLoopSkipping(child *reflection.RunType, ctx *EmitContext, v, start string, skipNull bool) RTCode {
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
	// Guarded by Array.isArray: the loop bound is the VALUE's own `.length`, so a wire object such
	// as `{"length": 1e9}` would otherwise drive a billion iterations (and, on the restoring
	// families, a billion property writes) before validate ever saw it. A non-array is left
	// untouched for the check that follows to refuse.
	body := "if (Array.isArray(" + v + ")) {for (let " + iVar + " = " + start + "; " + iVar + " < " + v + ".length; " + iVar + "++) {" + childRT.Code + "}}"
	return RTCode{Code: body, Type: CodeS}
}

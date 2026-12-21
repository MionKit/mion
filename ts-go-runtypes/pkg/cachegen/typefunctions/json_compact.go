package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// CompactForJsonEmitter is the encode walk of the `compact` JSON strategy, a sibling of PrepareForJsonCloneEmitter that
// differs in ONE arm: an object literal or plain class instance becomes a POSITIONAL ARRAY of its declared properties,
// no key names on the wire. Every other arm is reused from the prepareForJsonClone helpers, and recursion routes back
// through THIS emitter via ctx.CompileChild, so a nested object inside an array, tuple or union member goes positional
// too. Pairs with CompactFromJsonEmitter, which rebuilds the keyed object from positions.
// Wire shape of `{a, b?: string, c}` in canonical order: `[v.a, (v.b === undefined ? 0 : v.b), v.c]`; the decoder
// maps a missing slot's placeholder (firstFreeAbsentMarker) back to absent.
type CompactForJsonEmitter struct{}

func (CompactForJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports mirrors the prepareForJson surface: compact handles the same kinds, only the object wire shape differs.
func (CompactForJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (CompactForJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// EmitDependencyCall is prepareForJsonClone's value-expression dep call, the compact encode never mutating its input.
// The walker namespaces childID into the `cj` family, so a nested dep call resolves the child's compact entry.
func (CompactForJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, "")
}

// Finalize: a primitive root has nothing to positionalize, so its empty body elides the composite to `JSON.stringify(v)`.
func (CompactForJsonEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (CompactForJsonEmitter) ReturnName() string { return "v" }

// IsNoopType delegates to prepareForJsonClone's predicate: cj reuses pjs's emit for every arm except objects, and BOTH
// treat objects as never-noop, so the delegation is exact.
func (CompactForJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForPrepareJsonSafe(rt, ctx)
}

// EmitVisitor mirrors PrepareForJsonCloneEmitter.EmitVisitor; only object-literal and plain-class arms go positional.
func (CompactForJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown, reflection.KindNull, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindObject, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindPropertySignature, reflection.KindTupleMember:
		return RTCode{Type: CodeS}

	case reflection.KindNever, reflection.KindSymbol, reflection.KindPromise, reflection.KindFunction,
		reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindBigInt:
		return textExpr(v + ".toString()")

	case reflection.KindRegexp:
		// Unsupported: a RegExp is a pattern the receiver would run, not data, so it is dropped like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		return textExpr("null")

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			return textExpr(v + ".toJSON()")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return textExpr(v + ".toISOString()")
		case reflection.SubKindUrl:
			return textExpr(v + ".href")
		case reflection.SubKindNone:
			structural := emitObjectCompactForJson(rt, ctx, v)
			return wrapSafeWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableCompactForJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectCompactForJson(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturePrepareForJsonClone(rt, ctx, v)

	case reflection.KindTuple:
		return emitTuplePrepareForJsonClone(rt, ctx, v)

	case reflection.KindUnion:
		// Layout rules live in union_flat_compact.go; nested objects inside members go positional via CompileChild.
		return emitUnionPrepareForJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireCompact))

	case reflection.KindLiteral:
		return emitLiteralPrepareForJsonClone(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayPrepareForJsonClone(rt, ctx, v)
	}
	panic("unreachable")
}

func (CompactForJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// compactDeclaredSlot is one declared object property occupying a positional slot, in canonical child order.
type compactDeclaredSlot struct {
	name          string
	isSafeName    bool
	optional      bool
	nonEnumerable bool                // guarded: placeholder driven by own-enumerability
	childRef      *reflection.RunType // the property's value-type ref (.Child)
	placeholder   string              // the absent marker, see firstFreeAbsentMarker
}

// objectHasIndexSignature keeps an object keyed: positional saves nothing on a record and only declared names on a mix.
func objectHasIndexSignature(rt *reflection.RunType, ctx *EmitContext) bool {
	return wireObjectOf(rt, ctx, wireKeyed).HasIndex()
}

// collectCompactDeclaredSlots is the compact wire model's props with their drop diagnostics, in canonical member order.
// It is THE source of slot order, shared by the compact ENCODE and DECODE emitters so each property's position is
// identical on both sides. Callers route a keyed object (wireCompactKeyed) to the keyed path first.
func collectCompactDeclaredSlots(rt *reflection.RunType, ctx *EmitContext) []compactDeclaredSlot {
	var slots []compactDeclaredSlot
	for _, member := range wireObjectOf(rt, ctx, wireCompact).Members {
		// A required roleAbsent member (keyed only) still has a slot: its restore writes it back as `undefined`.
		if member.Role != roleProp && member.Role != roleAbsent {
			reportMemberDrop(member, ctx)
			continue
		}
		prop := member.Member
		slots = append(slots, compactDeclaredSlot{
			name:          prop.Name,
			isSafeName:    prop.IsSafeName,
			optional:      prop.Optional,
			nonEnumerable: member.EnumGuard,
			childRef:      prop.Child,
			placeholder:   member.Marker,
		})
	}
	return slots
}

// absentFromKeyedWire: an optional property only holding `undefined` never has its key on a keyed wire (roleAbsent).
func absentFromKeyedWire(slot compactDeclaredSlot, ctx *EmitContext) bool {
	return slot.optional && wireShapeOf(ctx.ResolveRef(slot.childRef), ctx) == wireAbsent
}

// emitObjectCompactForJson puts declared props at 0..N-1 in canonical order; a placeholder keeps later ones aligned.
func emitObjectCompactForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}

	// Checked BEFORE slot collection so drop diagnostics are not emitted twice.
	if wireCompactKeyed(rt, ctx) {
		return emitObjectPrepareForJsonClone(rt, ctx, v)
	}

	var array codeBuilder
	array.text("[")
	for i, slot := range collectCompactDeclaredSlots(rt, ctx) {
		if i > 0 {
			array.text(",")
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		code, ok := safeMemberCode(slot.childRef, accessor, slot.optional || slot.nonEnumerable, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		switch {
		case slot.nonEnumerable:
			// A guarded (lib-global-inherited / `@nonEnumerable`) property holds its value only when it is own-enumerable on
			// v (`JSON.stringify` semantics), else the placeholder the decoder maps back to absent.
			array.text("(!" + propertyIsEnumerableGuard(v, slot.name) + " || " + accessor + " === undefined ? " + slot.placeholder + " : ")
			array.code(code)
			array.text(")")
		case slot.optional:
			// Absent optional takes the placeholder compactFromJson maps back to absent, keeping positions aligned.
			array.text("(" + accessor + " === undefined ? " + slot.placeholder + " : ")
			array.code(code)
			array.text(")")
		default:
			array.code(code)
		}
	}
	array.text("]")
	return array.done(CodeE)
}

// emitNativeIterableCompactForJson mirrors emitNativeIterablePrepareForJsonClone EXCEPT its JSON-compatible fast path:
// clone may shortcut to `Array.from(v)` on JSON-compatible inner types, but compact POSITIONALIZES nested object
// elements, so the `allIdentity` gate keeps that shortcut only when compact changes nothing.
func emitNativeIterableCompactForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	entryVar := ctx.NextLocalVar("e")
	entryCodes := make([]RTCode, 0, len(innerTypes))
	allIdentity := true
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := entryVar
		if isMap {
			accessor = entryVar + "[" + strconv.Itoa(i) + "]"
		}
		code, ok := safeChildCode(innerType, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if code.Src() != accessor {
			allIdentity = false
		}
		entryCodes = append(entryCodes, code)
	}
	arrVar := ctx.NextLocalVar("a")
	arrAnn := cloneTypeAnn(rt, ctx, ": ")
	loop := "const " + arrVar + arrAnn + " = [];for (const " + entryVar + " of " + v + ") " + arrVar + ".push("
	if allIdentity {
		return textBlock(loop + entryVar + ");return " + arrVar)
	}
	var body codeBuilder
	body.text(loop)
	if isMap {
		body.text("[")
		body.code(joinedCodes(entryCodes, ","))
		body.text("]")
	} else {
		body.code(entryCodes[0])
	}
	body.text(");return " + arrVar)
	return body.done(CodeRB)
}

package typefunctions

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// CompactForJsonEmitter is the encode walk of the `compact` JSON strategy, a sibling of PrepareForJsonCloneEmitter that
// differs in ONE arm: an object literal or plain class instance becomes a POSITIONAL ARRAY of its declared properties,
// no key names on the wire. Every other arm is reused from the prepareForJsonClone helpers, and recursion routes back
// through THIS emitter via ctx.CompileChild, so a nested object inside an array, tuple or union member goes positional
// too. Pairs with CompactFromJsonEmitter, which rebuilds the keyed object from positions.
// Wire shape of `{a, b?: string, c}`, in the order of compactPlaces: `[v.a, v.c, (v.b === undefined ? 0 : v.b)]`; the decoder
// maps a missing slot's placeholder (firstFreeAbsentMarker) back to absent.
type CompactForJsonEmitter struct{}

func (CompactForJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports mirrors the prepareForJson surface: compact handles the same kinds, only the object wire shape differs.
func (CompactForJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (CompactForJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// EmitDependencyCall is a value expression, as in prepareForJsonClone: the compact encode never mutates its input.
func (CompactForJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.Accessor())
}

// Finalize: a primitive root has nothing to positionalize, so its empty body elides the composite to `JSON.stringify(v)`.
func (CompactForJsonEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

func (CompactForJsonEmitter) ReturnName() string { return "v" }

// IsNoopType delegates to prepareForJsonClone's predicate: cj reuses pjs's emit for every arm except objects, and BOTH
// treat objects as never-noop, so the delegation is exact.
func (CompactForJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForPrepareJsonSafe(rt, ctx)
}

// EmitVisitor mirrors PrepareForJsonCloneEmitter.EmitVisitor; only object-literal and plain-class arms go positional.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (CompactForJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown, reflection.KindNull, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindObject, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindPropertySignature, reflection.KindTupleMember:
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		return neverItem(ctx)

	case reflection.KindSymbol, reflection.KindPromise, reflection.KindFunction,
		reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindBigInt:
		return expr(ctx.methodOwner(v, typeBigint), ".toString()")

	case reflection.KindRegexp:
		// A RegExp is a pattern the receiver would run, not data, so it is dropped like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		return textExpr("null")

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			return expr(v, ".toJSON()")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return expr(ctx.methodOwner(v, typeDate), ".toISOString()")
		case reflection.SubKindUrl:
			return expr(v, ".href")
		case reflection.SubKindNone:
			if handlerOwnsWire(rt, ctx) {
				return classHandlerEncode(rt, v)
			}
			structural := emitObjectCompactForJson(rt, ctx, v)
			return classSafeCloneCode(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitIterableEncode(rt, ctx, v, wireCompact)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectCompactForJson(rt, ctx, v)

	case reflection.KindIndexSignature:
		return indexSignaturePrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindTuple:
		return tuplePrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindUnion:
		// Layout rules live in union_flat_compact.go; nested objects inside members go positional via CompileChild.
		return unionPrepareForJsonCloneCode(rt, ctx, v, wireUnionOf(rt, ctx, wireCompact))

	case reflection.KindLiteral:
		return literalPrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindArray:
		return arrayPrepareForJsonCloneCode(rt, ctx, v)
	}
	panic("unreachable")
}

func (CompactForJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// compactDeclaredSlot is one declared object property occupying a positional slot.
type compactDeclaredSlot struct {
	name          string
	place         int // its index in the positional array, see compactPlaces
	isSafeName    bool
	optional      bool
	nonEnumerable bool                // optional and guarded: placeholder driven by own-enumerability
	childRef      *reflection.RunType // the property's value-type ref (.Child)
	placeholder   string              // the absent marker, see firstFreeAbsentMarker
	restoresName  bool                // a restore always writes the key, see restoresInheritedName
}

// objectHasIndexSignature keeps an object keyed: positional saves nothing on a record and only declared names on a mix.
func objectHasIndexSignature(rt *reflection.RunType, ctx *EmitContext) bool {
	return wireObjectOf(rt, ctx, wireKeyed).HasIndex()
}

// compactKey is what places a key in a positional array.
type compactKey struct {
	name     string
	optional bool
}

// compactPlaces is THE order of a positional array: required keys by name, then optional keys by name, compared by bytes.
// It reads only what the type id holds, so one id has one order, whatever the written order of its keys.
// Changing it breaks stored compact JSON.
func compactPlaces(keys []compactKey) []int {
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(left, right int) int {
		if keys[left].optional != keys[right].optional {
			if keys[left].optional {
				return 1
			}
			return -1
		}
		return strings.Compare(keys[left].name, keys[right].name)
	})
	places := make([]int, len(keys))
	for place, i := range order {
		places[i] = place
	}
	return places
}

// collectCompactDeclaredSlots is the compact wire model's props with their drop diagnostics, in written order.
// Positional readers and writers index by `place`, keyed ones ignore it. Callers route a keyed object (wireCompactKeyed) to the keyed path first.
func collectCompactDeclaredSlots(rt *reflection.RunType, ctx *EmitContext) []compactDeclaredSlot {
	var slots []compactDeclaredSlot
	var keys []compactKey
	for _, member := range wireObjectOf(rt, ctx, wireCompact).Members {
		// A roleAbsent member (keyed only) still has a slot: its restore may write it back as `undefined`.
		if member.Role != roleProp && member.Role != roleAbsent {
			reportMemberDrop(member, ctx)
			continue
		}
		prop := member.Member
		keys = append(keys, compactKey{prop.Name, prop.Optional})
		slots = append(slots, compactDeclaredSlot{
			name:          prop.Name,
			isSafeName:    prop.IsSafeName,
			optional:      prop.Optional,
			nonEnumerable: prop.Optional && member.EnumGuard,
			childRef:      prop.Child,
			placeholder:   member.Marker,
			restoresName:  restoresInheritedName(prop, ctx),
		})
	}
	for i, place := range compactPlaces(keys) {
		slots[i].place = place
	}
	return slots
}

// writtenLate: a restore writes the key after the literal, only when the wire holds a value.
func (slot compactDeclaredSlot) writtenLate() bool { return slot.optional && !slot.restoresName }

func (slot compactDeclaredSlot) positionalRead(accessor *codenode.Accessor) *codenode.Node {
	return codenode.Group(accessor, "==="+slot.placeholder+"?undefined:", accessor)
}

// absentEntry writes `undefined` for a required key, and for an inherited name a read would find on the prototype.
func (slot compactDeclaredSlot) absentEntry() []RTCode {
	if slot.optional && !slot.restoresName {
		return nil
	}
	return []RTCode{objectEntry(slot.name, slot.isSafeName, textExpr("undefined"))}
}

// absentFromKeyedWire: a property only holding `undefined` never has its key on a keyed wire (roleAbsent).
func absentFromKeyedWire(slot compactDeclaredSlot, ctx *EmitContext) bool {
	return wireShapeOf(ctx.ResolveRef(slot.childRef), ctx) == wireAbsent
}

// emitObjectCompactForJson puts each declared prop at its place; a placeholder keeps later ones aligned.
func emitObjectCompactForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}

	// Checked BEFORE slot collection so drop diagnostics are not emitted twice.
	if wireCompactKeyed(rt, ctx) {
		return objectPrepareForJsonCloneCode(rt, ctx, v)
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	items := make([]RTCode, len(slots))
	for _, slot := range slots {
		accessor := v.Member(slot.name, slot.isSafeName)
		code, ok := safeMemberCode(slot.childRef, accessor, slot.optional, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		switch {
		case slot.nonEnumerable:
			// Counts only when own-enumerable, as in `JSON.stringify`; else the decoder maps its placeholder back to absent.
			code = expr(codenode.Group("!", propertyIsEnumerableGuard(v, slot.name), "||", accessor, "===undefined?"+slot.placeholder+":", code.Node))
		case slot.optional:
			// Absent optional takes the placeholder compactFromJson maps back to absent, keeping positions aligned.
			code = expr(codenode.Group(accessor, "===undefined?"+slot.placeholder+":", code.Node))
		}
		items[slot.place] = code
	}
	return wrapped("[", commaCodes(items), "]", CodeE)
}

package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wire_model.go decides each type's JSON wire shape once; the encoders, decoders and the W_<id> printer read it and
// only render. It never reads the target profile: the wire is the same on every target.

// wireForm is how an object travels: keyed (mutate and clone) or positional (compact).
type wireForm uint8

const (
	wireKeyed wireForm = iota
	wireCompact
)

// wireShape is what a node's JSON is.
type wireShape uint8

const (
	// wireRaw: the value itself.
	wireRaw wireShape = iota
	// wireAnyValue: any JSON value, and JSON drops a key holding `undefined` (any, unknown).
	wireAnyValue
	// wireText: a string the value converts to and from (bigint, Date, URL, temporals).
	wireText
	// wireItems: an array of the items (array, Set).
	wireItems
	// wireEntries: an array of `[key, value]` pairs (Map).
	wireEntries
	// wireObject: declared members, keyed or positional (wireObjectOf).
	wireObject
	// wireTuple: positional slots (wireTupleOf).
	wireTuple
	// wireUnion: the flat layout (wireUnionOf).
	wireUnion
	// wireAbsent: `undefined`, a dropped key or a `null` array slot.
	wireAbsent
	// wireNever: no value.
	wireNever
	// wireNonData: never written, the encoder throws.
	wireNonData
	// wireMember: a property, tuple member or index signature travels as its child.
	wireMember
	// wireNone: a kind that never reaches a wire.
	wireNone
)

// wireShapeOf is the one classifier over every kind: what its JSON is. The W_ printer reads it.
func wireShapeOf(rt *reflection.RunType, ctx *EmitContext) wireShape {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		return wireAnyValue
	case reflection.KindObject, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindNull, reflection.KindEnum,
		reflection.KindTemplateLiteral:
		return wireRaw
	case reflection.KindBigInt:
		return wireText
	case reflection.KindLiteral:
		return wireShapeOfLiteral(rt)
	case reflection.KindVoid, reflection.KindUndefined:
		return wireAbsent
	case reflection.KindNever:
		return wireNever
	case reflection.KindSymbol, reflection.KindRegexp, reflection.KindPromise, reflection.KindFunction,
		reflection.KindParameter:
		return wireNonData
	case reflection.KindArray:
		return wireItems
	case reflection.KindTuple:
		return wireTuple
	case reflection.KindUnion:
		return wireUnion
	case reflection.KindObjectLiteral:
		if isCallableValue(rt, ctx) {
			return wireNonData
		}
		return wireObject
	case reflection.KindClass:
		return wireShapeOfClass(rt, ctx)
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember,
		reflection.KindIndexSignature:
		return wireMember
	case reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature:
		return wireNonData
	// Resolved before any emitter runs.
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return wireNone
	}
	panic("unreachable")
}

// wireShapeOfLiteral: a bigint literal travels as its digits, a symbol literal never.
func wireShapeOfLiteral(rt *reflection.RunType) wireShape {
	switch literalFlavour(rt) {
	case litBigInt:
		return wireText
	case litSymbol:
		return wireNonData
	}
	return wireRaw
}

// wireShapeOfClass: builtins with a string form, Map and Set as arrays, a user class as its data members.
func wireShapeOfClass(rt *reflection.RunType, ctx *EmitContext) wireShape {
	switch rt.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return wireText
	case reflection.SubKindMap:
		return wireEntries
	case reflection.SubKindSet:
		return wireItems
	case reflection.SubKindNonSerializable:
		return wireNonData
	}
	if reflection.IsTemporalSubKind(rt.SubKind) {
		return wireText
	}
	if isStrippedUnionMember(rt, ctx) {
		return wireNonData
	}
	return wireObject
}

// jsonKinds is the set of JSON value kinds a node's wire can be.
type jsonKinds uint8

const (
	jsonString jsonKinds = 1 << iota
	jsonNumber
	jsonBoolean
	jsonNull
	jsonArray
	jsonObject
	jsonEveryKind = jsonString | jsonNumber | jsonBoolean | jsonNull | jsonArray | jsonObject
)

// jsonKindsVisitor maps rt's wire shape to the JSON kinds it can write in the given form.
// A named user class can be any kind but null: a registration the build can't see writes what its serialize returns.
// No guard; recursion ends in unionKindsOf.
func jsonKindsVisitor(rt *reflection.RunType, ctx *EmitContext, form wireForm) jsonKinds {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return 0
	}
	switch wireShapeOf(rt, ctx) {
	case wireRaw:
		return rawJsonKinds(rt)
	case wireText:
		return jsonString
	case wireItems, wireEntries, wireTuple:
		return jsonArray
	case wireObject:
		if isNamedUserClass(rt) {
			return jsonEveryKind &^ jsonNull
		}
		if form == wireCompact && !wireCompactKeyed(rt, ctx) {
			return jsonArray
		}
		return jsonObject
	case wireAbsent:
		return jsonNull
	case wireAnyValue:
		return jsonEveryKind
	case wireUnion:
		return unionKindsOf(rt, ctx, form)
	case wireMember:
		return jsonKindsVisitor(rt.Child, ctx, form)
	case wireNonData:
		// A stripped named class.
		if isNamedUserClass(rt) {
			return jsonEveryKind &^ jsonNull
		}
		return 0
	case wireNever, wireNone:
		// Never written.
		return 0
	}
	panic("unreachable")
}

// unionKindsOf is the kinds a union writes. They depend on the unions its merged props hold, which may lead back to it.
func unionKindsOf(rt *reflection.RunType, ctx *EmitContext, form wireForm) jsonKinds {
	return ctx.unionKindsTable().read(wireObjectKey{rt, form}, ctx)
}

// unionKindsTable works out the kinds of unions that hold each other together, each such group once: laying one out
// from inside the other would follow every path through the group. So the answer never depends on who asks first.
type unionKindsTable struct {
	unions map[wireObjectKey]*unionKindsEntry
	// unsettled is every union whose group is not complete yet, in the order met.
	unsettled []*unionKindsEntry
	// reader is the union being laid out for the first time, nil outside of it.
	reader *unionKindsEntry
}

type unionKindsEntry struct {
	key wireObjectKey
	// kinds is what the union reads as: none until its group settles, then final.
	kinds   jsonKinds
	settled bool
	// order is when the union was met, oldest the earliest unsettled union it leads to: equal for a group's first.
	order, oldest int
	// readsGroup: it read a union of its own group, maybe itself, so its first kinds are a guess.
	readsGroup bool
}

func (ctx *EmitContext) unionKindsTable() *unionKindsTable {
	table := &ctx.unionKinds
	if ctx.walker != nil {
		table = &ctx.walker.unionKinds
	}
	if table.unions == nil {
		table.unions = map[wireObjectKey]*unionKindsEntry{}
	}
	return table
}

func (table *unionKindsTable) read(key wireObjectKey, ctx *EmitContext) jsonKinds {
	union := table.unions[key]
	if union == nil {
		union = table.add(key, ctx)
	}
	if table.reader != nil && !union.settled {
		table.reader.readsGroup = true
		table.reader.oldest = min(table.reader.oldest, union.oldest)
	}
	return union.kinds
}

// add lays the union out once to meet every union it reads (Tarjan's strongly connected components), and settles the
// group when the union is the first of it.
func (table *unionKindsTable) add(key wireObjectKey, ctx *EmitContext) *unionKindsEntry {
	union := &unionKindsEntry{key: key, order: len(table.unions), oldest: len(table.unions)}
	table.unions[key] = union
	first := len(table.unsettled)
	table.unsettled = append(table.unsettled, union)

	outerReader := table.reader
	table.reader = union
	kinds := union.layoutKinds(ctx)
	table.reader = nil
	if union.oldest == union.order {
		group := table.unsettled[first:]
		if union.readsGroup {
			settleUnionKinds(group, ctx)
		} else {
			union.kinds = kinds
		}
		for _, member := range group {
			member.settled = true
		}
		table.unsettled = table.unsettled[:first]
	}
	table.reader = outerReader
	return union
}

func (union *unionKindsEntry) layoutKinds(ctx *EmitContext) jsonKinds {
	return layoutUnion(union.key.node, ctx, union.key.form, false, true).WireKinds
}

// minUnionKindsRounds is the rounds a group gets on top of one per union, the longest way a kind can travel in it.
const minUnionKindsRounds = 8

// settleUnionKinds starts the whole group from no kinds and lays every union out again until each writes the kinds the
// others read of it. All read the kinds of the round before, so neither ids nor who asked first decide. A group that
// goes round in circles then only adds kinds, which ends: reading a kind that is never written is safe.
func settleUnionKinds(group []*unionKindsEntry, ctx *EmitContext) {
	written := make([]jsonKinds, len(group))
	for round, settled := 0, false; !settled; round++ {
		for i, union := range group {
			written[i] = union.layoutKinds(ctx)
			if round >= minUnionKindsRounds+len(group) {
				written[i] |= union.kinds
			}
		}
		settled = true
		for i, union := range group {
			settled = settled && union.kinds == written[i]
			union.kinds = written[i]
		}
	}
}

// rawJsonKinds is the kind of a value JSON writes as is; bare `object` is any object, an array included.
func rawJsonKinds(rt *reflection.RunType) jsonKinds {
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return jsonString
	case reflection.KindNumber:
		return jsonNumber
	case reflection.KindBoolean:
		return jsonBoolean
	case reflection.KindNull:
		return jsonNull
	case reflection.KindObject:
		return jsonObject | jsonArray
	case reflection.KindLiteral:
		return jsonKindOfValue(rt.Literal)
	case reflection.KindEnum:
		var kinds jsonKinds
		for _, value := range rt.Values {
			kinds |= jsonKindOfValue(value)
		}
		if kinds == 0 {
			return jsonString | jsonNumber
		}
		return kinds
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindClass, reflection.KindTypeParameter, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindObjectLiteral, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return jsonEveryKind
	}
	panic("unreachable")
}

func jsonKindOfValue(value any) jsonKinds {
	switch value.(type) {
	case nil:
		return jsonNull
	case bool:
		return jsonBoolean
	case string:
		return jsonString
	}
	return jsonNumber
}

// isNamedUserClass: a plain class a user can register a serializer for.
func isNamedUserClass(rt *reflection.RunType) bool {
	return rt.Kind == reflection.KindClass && rt.SubKind == reflection.SubKindNone && userClassName(rt) != ""
}

// decodeRaw is the decode class of a member whose JSON is its value.
const decodeRaw = "raw"

// decodeClassOf names how rt's JSON is read back: raw, a text subkind, undefined, or the member's own decode.
// Mergeable object members are not classed here: the union reads them as one merged arm (unionArmsOf).
func decodeClassOf(rt *reflection.RunType, ctx *EmitContext, form wireForm) string {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return decodeRaw
	}
	if decodesRaw(rt, ctx, form) {
		return decodeRaw
	}
	switch wireShapeOf(rt, ctx) {
	case wireText:
		if rt.Kind == reflection.KindBigInt || (rt.Kind == reflection.KindLiteral && literalFlavour(rt) == litBigInt) {
			return "bigint"
		}
		if rt.Kind == reflection.KindClass {
			return "text:" + strconv.Itoa(int(rt.SubKind))
		}
		return "member:" + rt.ID
	case wireAbsent:
		return "undefined"
	case wireObject, wireNonData:
		// A named class never decodes raw (it is not JSON-compatible), so it is classed here.
		if isNamedUserClass(rt) {
			return "class:" + rt.ID
		}
		return "member:" + rt.ID
	case wireRaw, wireAnyValue, wireItems, wireEntries, wireTuple, wireUnion, wireNever, wireMember, wireNone:
		return "member:" + rt.ID
	}
	panic("unreachable")
}

// decodesRaw: rt's JSON is its value, so the decoder leaves it as read.
func decodesRaw(rt *reflection.RunType, ctx *EmitContext, form wireForm) bool {
	if !isJsonCompatible(rt, ctx) {
		return false
	}
	return form == wireKeyed || newCompactFromJsonNoopWalk(ctx).check.Visit(rt)
}

// untypedKindsGuard reads v `as unknown`: `Array.isArray` narrows `any` to `any[]`, which a fixed-tuple wire refuses.
func untypedKindsGuard(ctx *EmitContext, kinds jsonKinds, v *codenode.Accessor) *codenode.Node {
	if ctx.walker == nil || ctx.TypedInput() || kinds&jsonArray == 0 {
		return jsonKindsGuard(kinds, v)
	}
	return jsonKindsGuard(kinds, v.As(ctx.walker.ts().only(typeUnknown), codenode.InParens))
}

// jsonKindsGuard is the JS test that v's JSON value is one of kinds.
func jsonKindsGuard(kinds jsonKinds, v *codenode.Accessor) *codenode.Node {
	if kinds&jsonEveryKind == jsonEveryKind {
		return codenode.True()
	}
	terms := make([]*codenode.Node, 0, 4)
	if kinds&jsonString != 0 {
		terms = append(terms, typeofCheck(v, "string"))
	}
	if kinds&jsonNumber != 0 {
		terms = append(terms, typeofCheck(v, "number"))
	}
	if kinds&jsonBoolean != 0 {
		terms = append(terms, typeofCheck(v, "boolean"))
	}
	switch kinds & (jsonNull | jsonArray | jsonObject) {
	case jsonNull | jsonArray | jsonObject:
		terms = append(terms, typeofCheck(v, "object"))
	case jsonArray | jsonObject:
		terms = append(terms, objectGuard(v, nil))
	default:
		if kinds&jsonNull != 0 {
			terms = append(terms, codenode.Wrap("", v.Node(), " === null"))
		}
		if kinds&jsonArray != 0 {
			terms = append(terms, isArray(v))
		}
		if kinds&jsonObject != 0 {
			terms = append(terms, codenode.Wrap("(", unknownKeysObjectGuard(v), ")"))
		}
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return codenode.Wrap("(", codenode.Join(terms, " || "), ")")
}

// unionArm is one arm of a union's wire: an atomic member, or every mergeable object member as one.
type unionArm struct {
	kinds jsonKinds
	class string
}

// needsDiscriminator reports two arms sharing a JSON kind with different decode classes: the value alone can't say
// which one to decode, so the union writes every arm `[index, value]`.
func needsDiscriminator(arms []unionArm) bool {
	for kind := jsonString; kind <= jsonObject; kind <<= 1 {
		class := ""
		for _, arm := range arms {
			if arm.kinds&kind == 0 {
				continue
			}
			if class == "" {
				class = arm.class
			} else if arm.class != class {
				return true
			}
		}
	}
	return false
}

// memberRole is what an object member is on the wire.
type memberRole uint8

const (
	// roleProp: a data property, written.
	roleProp memberRole = iota
	// roleIndex: an index signature (pattern props included), its own rules.
	roleIndex
	// roleStatic, roleMethod: dropped with a diagnostic.
	roleStatic
	roleMethod
	// roleStripped: a property whose name or value is never data, dropped with a diagnostic.
	roleStripped
	// roleSkip: no value to write (a member kind without one, an unresolved ref).
	roleSkip
	// roleAbsent: a property that only holds `undefined`, so a keyed wire never has its key; a positional slot is `null`.
	roleAbsent
)

// wireMemberInfo is one object member, in member order.
type wireMemberInfo struct {
	Role memberRole
	// Member is the resolved member node; nil for roleSkip on an unresolved ref.
	Member *reflection.RunType
	// EnumGuard: the key is written only when own-enumerable (`@nonEnumerable`, inherited names).
	EnumGuard bool
	// Marker is a compact slot's absent marker (compact form only).
	Marker string
}

// wireObjectModel is an object's or user class's wire: its members in member order.
type wireObjectModel struct {
	Members []wireMemberInfo
	// Keyed: the compact form keeps the keyed object (wireCompactKeyed).
	Keyed bool
}

// Props returns the written data properties, in wire order.
func (model wireObjectModel) Props() []wireMemberInfo {
	props := make([]wireMemberInfo, 0, len(model.Members))
	for _, member := range model.Members {
		if member.Role == roleProp {
			props = append(props, member)
		}
	}
	return props
}

// HasIndex reports an index signature (or pattern-keyed member) among the members.
func (model wireObjectModel) HasIndex() bool {
	for _, member := range model.Members {
		if member.Role == roleIndex {
			return true
		}
	}
	return false
}

// wireObjectOf classifies rt's members once for every family. It emits no diagnostics: reportMemberDrop does, at the
// reader's own loop position.
func wireObjectOf(rt *reflection.RunType, ctx *EmitContext, form wireForm) wireObjectModel {
	if ctx.walker == nil {
		return buildWireObject(rt, ctx, form)
	}
	key := wireObjectKey{rt, form}
	if model, ok := ctx.walker.wireObjects[key]; ok {
		return model
	}
	model := buildWireObject(rt, ctx, form)
	if ctx.walker.wireObjects == nil {
		ctx.walker.wireObjects = map[wireObjectKey]wireObjectModel{}
	}
	ctx.walker.wireObjects[key] = model
	return model
}

type wireObjectKey struct {
	node *reflection.RunType
	form wireForm
}

func buildWireObject(rt *reflection.RunType, ctx *EmitContext, form wireForm) wireObjectModel {
	var model wireObjectModel
	for _, child := range objectMembers(rt) {
		model.Members = append(model.Members, wireMemberOf(ctx.ResolveRef(child), ctx))
	}
	if form == wireCompact {
		model.Keyed = model.HasIndex()
		var absent []int
		for i := range model.Members {
			member := &model.Members[i]
			if member.Role == roleAbsent {
				member.Role = roleProp
				absent = append(absent, i)
			}
			if member.Role != roleProp {
				continue
			}
			marker, free := firstFreeAbsentMarker(encodedWireClasses(member.Member.Child, ctx))
			member.Marker = marker
			if !free && (member.Member.Optional || holdsAnyValue(member.Member.Child, ctx)) {
				model.Keyed = true
			}
		}
		if model.Keyed {
			for _, i := range absent {
				model.Members[i].Role = roleAbsent
			}
		}
	}
	return model
}

// wireCompactKeyed reports an object compact keeps keyed: an index signature, or a slot that may be missing and has no
// free absent marker (`a?: unknown`, or `a: unknown` holding undefined), whose present `null` the positional form would
// read as absent.
func wireCompactKeyed(rt *reflection.RunType, ctx *EmitContext) bool {
	return wireObjectOf(rt, ctx, wireCompact).Keyed
}

// holdsAnyValue: an any or unknown slot can hold `undefined`, which a positional slot would write as `null`.
func holdsAnyValue(child *reflection.RunType, ctx *EmitContext) bool {
	rt := ctx.ResolveRef(child)
	return rt != nil && wireShapeOf(rt, ctx) == wireAnyValue
}

// wireWalkedMembers is rt's members a codec walks: every resolved member but statics and methods, which never
// reach the wire. Predicates read it so they skip exactly what the emitters skip.
func wireWalkedMembers(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var walked []*reflection.RunType
	for _, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		if member.Member != nil && member.Role != roleStatic && member.Role != roleMethod {
			walked = append(walked, member.Member)
		}
	}
	return walked
}

func wireMemberOf(member *reflection.RunType, ctx *EmitContext) wireMemberInfo {
	info := wireMemberInfo{Role: roleSkip, Member: member}
	switch {
	case member == nil:
	case member.IsStatic:
		info.Role = roleStatic
	case isMethodMember(member.Kind):
		info.Role = roleMethod
	case member.Kind == reflection.KindIndexSignature:
		info.Role = roleIndex
	case member.Kind != reflection.KindProperty && member.Kind != reflection.KindPropertySignature:
	case member.Child == nil || ctx.ResolveRef(member.Child) == nil:
	case isStrippedPropertyName(member.Name) || isStrippedUnionMember(ctx.ResolveRef(member.Child), ctx):
		info.Role = roleStripped
	case wireShapeOf(ctx.ResolveRef(member.Child), ctx) == wireAbsent:
		info.Role = roleAbsent
	default:
		info.Role = roleProp
		info.EnumGuard = isEnumerabilityGuarded(member)
	}
	return info
}

// isStrippedPropertyName: a name that can never be a data property (unsafe or symbol-keyed).
func isStrippedPropertyName(name string) bool {
	return reflection.IsUnsafePropertyName(name) || reflection.IsSymbolKeyedName(name)
}

// reportMemberDropIf is reportMemberDrop for a walk that a predicate also runs, quiet there.
func reportMemberDropIf(report bool, info wireMemberInfo, ctx *EmitContext) {
	if report {
		reportMemberDrop(info, ctx)
	}
}

// reportMemberDrop emits the drop diagnostic for a static, method or stripped member.
func reportMemberDrop(info wireMemberInfo, ctx *EmitContext) {
	switch info.Role {
	case roleStatic:
		ctx.EmitDiagnosticSlot(SlotStaticDropped, memberLabel(info.Member))
	case roleMethod:
		ctx.EmitDiagnosticSlot(SlotMethodDropped, memberLabel(info.Member))
	case roleStripped:
		strippedPropertyDrop(ctx.ResolveRef(info.Member.Child), info.Member.Name, ctx)
	}
}

// tupleSlotRole is what a tuple slot holds.
type tupleSlotRole uint8

const (
	slotRequired tupleSlotRole = iota
	slotOptional
	slotRest
	// slotEmpty: no resolvable child, written `null`.
	slotEmpty
)

// wireTupleSlot is one tuple position on the wire.
type wireTupleSlot struct {
	Role   tupleSlotRole
	Member *reflection.RunType
	// Short: the JSON keeps the value's length (fixed tuples off): a rest spreads inline, and a missing optional item
	// is written `null` only before a present one.
	Short bool
	// Reshaped: the JSON slot differs from the value: under fixed tuples an optional item always takes its absent
	// marker and a rest is one nested array.
	Reshaped bool
	// Absent is what a missing optional item is on the wire: the absent marker (fixed) or `null` (short).
	Absent string
	// BatchNull: at a fixed root, the slot also takes the batch `null` placeholder (its type cannot hold null).
	BatchNull bool
}

// wireTupleModel is a tuple's wire. Fixed writes it full length, a rest as one array in its slot; short keeps the
// value's length, a rest spread inline.
type wireTupleModel struct {
	Fixed     bool
	Slots     []wireTupleSlot
	RestIndex int
}

// Tail counts the slots after a middle rest, which a short wire keeps at the value's end, read back from its length.
func (model wireTupleModel) Tail() int {
	if model.RestIndex < 0 {
		return 0
	}
	return len(model.Slots) - model.RestIndex - 1
}

// afterRest reports a member after a middle rest, which has no fixed index in the short value.
func (model wireTupleModel) afterRest(member *reflection.RunType) bool {
	return model.RestIndex >= 0 && member.Position != nil && *member.Position > model.RestIndex
}

// Read is the member's item of the short value v.
func (model wireTupleModel) Read(member *reflection.RunType, v *codenode.Accessor) *codenode.Accessor {
	if !model.afterRest(member) {
		return v.At(positionOf(member))
	}
	return v.FromEnd(len(model.Slots) - *member.Position)
}

// Index is the member's JS index into the short value v, as an error path names it.
func (model wireTupleModel) Index(member *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	if !model.afterRest(member) {
		return textNode(positionStr(member))
	}
	return codenode.Wrap("(", v.Node(), ".length - "+strconv.Itoa(len(model.Slots)-*member.Position)+")")
}

// Item casts a tail item to its own type: TypeScript types an item read from the end as any item of the tuple.
func (model wireTupleModel) Item(member *reflection.RunType, v *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	item := model.Read(member, v)
	if !model.afterRest(member) || member.Child == nil {
		return item
	}
	return castTS(ctx.ResolveRef(member.Child), item, ctx)
}

// RestEnd is where a loop over the short value's rest items stops.
func (model wireTupleModel) RestEnd(v *codenode.Accessor) *codenode.Node {
	if tail := model.Tail(); tail > 0 {
		return codenode.Wrap("", v.Node(), ".length - "+strconv.Itoa(tail))
	}
	return lengthOf(v)
}

// RestSlice copies the short value's rest items, stopping before the tail.
func (model wireTupleModel) RestSlice(v *codenode.Accessor, rest *reflection.RunType) *codenode.Node {
	if tail := model.Tail(); tail > 0 {
		return codenode.Wrap("", v.Node(), ".slice("+positionStr(rest)+", -"+strconv.Itoa(tail)+")")
	}
	return codenode.Wrap("", v.Node(), ".slice("+positionStr(rest)+")")
}

// LengthFails is the JS test of a refused length, nil when any passes; a middle rest's head and tail must not overlap.
func (model wireTupleModel) LengthFails(v *codenode.Accessor) *codenode.Node {
	if model.RestIndex < 0 {
		return codenode.Wrap("", v.Node(), ".length > "+strconv.Itoa(len(model.Slots)))
	}
	if model.Tail() == 0 {
		return nil
	}
	return codenode.Wrap("", v.Node(), ".length < "+strconv.Itoa(model.Required()))
}

// Required counts the slots a value must fill: no optional one, no rest.
func (model wireTupleModel) Required() int {
	required := 0
	for _, slot := range model.Slots {
		if !slot.Member.Optional && !isRestTupleMember(slot.Member) {
			required++
		}
	}
	return required
}

// FixedLengthFails is the JS test that v is not the fixed-length wire form: every slot, a rest as one array.
func (model wireTupleModel) FixedLengthFails(v *codenode.Accessor) *codenode.Node {
	badLength := ".length !== " + strconv.Itoa(len(model.Slots))
	if model.RestIndex < 0 {
		return codenode.Wrap("", v.Node(), badLength)
	}
	return codenode.Code(v, badLength+" || !Array.isArray(", v.At(model.RestIndex), ")")
}

// Reshaped reports a tuple whose JSON differs from its value: some slot is reshaped.
func (model wireTupleModel) Reshaped() bool {
	for _, slot := range model.Slots {
		if slot.Reshaped {
			return true
		}
	}
	return false
}

// isReshapedTupleMember reports a tuple member whose JSON slot differs from its value (wireTupleSlot.Reshaped).
func isReshapedTupleMember(rt *reflection.RunType, ctx *EmitContext) bool {
	return rt != nil && rt.Kind == reflection.KindTupleMember && wireTupleSlotOf(rt, ctx.FixedTuples(), ctx).Reshaped
}

// HasOptional: some slot is a declared optional item.
func (model wireTupleModel) HasOptional() bool {
	for _, slot := range model.Slots {
		if slot.Member.Optional {
			return true
		}
	}
	return false
}

// MiddleRest: a rest slot with items after it, which a positional type reference cannot name.
func (model wireTupleModel) MiddleRest() bool {
	return model.RestIndex >= 0 && model.RestIndex != len(model.Slots)-1
}

// AllRequired: every slot holds a declared required item, so the value has exactly len(Slots) items.
func (model wireTupleModel) AllRequired() bool {
	for _, slot := range model.Slots {
		if slot.Member.Child == nil || slot.Member.Optional || isRestTupleMember(slot.Member) {
			return false
		}
	}
	return len(model.Slots) > 0
}

// wireTupleOf lays out rt's slots once for every family.
func wireTupleOf(rt *reflection.RunType, ctx *EmitContext) wireTupleModel {
	if ctx.walker == nil {
		return buildWireTuple(rt, ctx)
	}
	if model, ok := ctx.walker.wireTuples[rt]; ok {
		return model
	}
	model := buildWireTuple(rt, ctx)
	if ctx.walker.wireTuples == nil {
		ctx.walker.wireTuples = map[*reflection.RunType]wireTupleModel{}
	}
	ctx.walker.wireTuples[rt] = model
	return model
}

func buildWireTuple(rt *reflection.RunType, ctx *EmitContext) wireTupleModel {
	members := tupleMembers(rt, ctx)
	model := wireTupleModel{Fixed: ctx.FixedTuples(), RestIndex: tupleRestIndex(members)}
	for _, member := range members {
		model.Slots = append(model.Slots, wireTupleSlotOf(member, model.Fixed, ctx))
	}
	return model
}

func wireTupleSlotOf(member *reflection.RunType, fixed bool, ctx *EmitContext) wireTupleSlot {
	slot := wireTupleSlot{Member: member, Short: !fixed, Reshaped: fixed && (member.Optional || isRestTupleMember(member))}
	switch {
	case member.Child == nil || ctx.ResolveRef(member.Child) == nil:
		slot.Role = slotEmpty
		return slot
	case isRestTupleMember(member):
		slot.Role = slotRest
	case member.Optional:
		slot.Role = slotOptional
		slot.Absent = "null"
		if fixed {
			slot.Absent = absentMarkerOf(member.Child, ctx)
		}
	}
	slot.BatchNull = fixed && !acceptsNull(member.Child, ctx)
	return slot
}

// wireRootWrapped reports a root written inside a `[x]` envelope: `undefined` and `void`, which DataOnly keeps but
// `JSON.stringify(undefined)` turns into no document at all. Every other root serializes natively or alwaysThrows.
func wireRootWrapped(root *reflection.RunType) bool {
	return root != nil && (root.Kind == reflection.KindUndefined || root.Kind == reflection.KindVoid)
}

// wireUnionOf is the union's flat layout in the given form.
func wireUnionOf(rt *reflection.RunType, ctx *EmitContext, form wireForm) FlatLayout {
	return buildFlatLayoutForm(rt, ctx, form, true)
}

// wireIndexSkipped reports an index signature no family writes; for-in never sees a symbol key.
// The reader emits the drop diagnostic (symbolKeyedIndexSignatureDrop, indexSignatureValueDrop).
func wireIndexSkipped(signature *reflection.RunType, ctx *EmitContext) bool {
	if isSymbolKeyedIndexSig(signature, ctx) {
		return true
	}
	value := ctx.ResolveRef(signature.Child)
	if value == nil {
		return false
	}
	return isCallableValue(value, ctx) || (!ctx.keepsNestedNonData() && valueNonData(value, ctx) != reflection.Data)
}

// reportIndexDrops emits the drop diagnostic of each of rt's index signatures no family writes.
func reportIndexDrops(rt *reflection.RunType, ctx *EmitContext) {
	for _, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		if member.Role == roleIndex && member.Member.Child != nil {
			reportIndexDrop(member.Member, ctx)
		}
	}
}

// reportIndexDrop emits the drop diagnostic of a signature wireIndexSkipped skips.
func reportIndexDrop(signature *reflection.RunType, ctx *EmitContext) {
	if symbolKeyedIndexSignatureDrop(signature, ctx) {
		return
	}
	if value := ctx.ResolveRef(signature.Child); value != nil {
		indexSignatureValueDrop(signature, value, ctx)
	}
}

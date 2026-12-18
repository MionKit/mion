package typefunctions

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// CloneWireTypeGen prints the `W_<id>` modules from the clone encoder's own layout calls, so both read one decision.
// Data members print as in `T_<id>`, so an unchanged shape prints the same text and stays an alias of its `T_`.
type CloneWireTypeGen struct {
	resolve func(id string) *reflection.RunType
	emit    *EmitContext
}

var _ typeprint.Printer = (*CloneWireTypeGen)(nil)

// NewCloneWireTypeGen reads the same render options as the clone encoder.
func NewCloneWireTypeGen(resolve func(id string) *reflection.RunType, opts RenderOpts) *CloneWireTypeGen {
	deref := func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		if resolve == nil {
			return nil
		}
		return resolve(rt.ID)
	}
	return &CloneWireTypeGen{
		resolve: resolve,
		emit:    &EmitContext{walker: &Walker{FixedTuples: opts.FixedTuples, derefFn: deref}},
	}
}

// Text prints node's wire type, each nested node with its own module a `w:<id>` placeholder.
func (g *CloneWireTypeGen) Text(node *reflection.RunType) (string, error) {
	walk := typeprint.NewWalk(g, g.resolve, "")
	node = walk.Deref(node)
	if node == nil {
		return "", fmt.Errorf("no reflected type")
	}
	walk.RootID = node.ID
	return typeprint.Print(walk, node)
}

// Reference points a nested module-worthy node at its own `W_<id>` module.
func (g *CloneWireTypeGen) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, typeprint.WireModuleKey)
}

func (g *CloneWireTypeGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", typeprint.AnonymousCycle()
}

// Format: a format brand is type-level, and the encoder writes the base value.
func (g *CloneWireTypeGen) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

// Meta: user metadata is a type-level brand, and the encoder writes the base alone.
func (g *CloneWireTypeGen) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

func (g *CloneWireTypeGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *CloneWireTypeGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *CloneWireTypeGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *CloneWireTypeGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CloneWireTypeGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *CloneWireTypeGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *CloneWireTypeGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *CloneWireTypeGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *CloneWireTypeGen) Symbol(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *CloneWireTypeGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *CloneWireTypeGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CloneWireTypeGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CloneWireTypeGen) Regexp(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *CloneWireTypeGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireLiteralText(n)
}

// wireLiteralText: a bigint literal travels as its digits in a string.
func wireLiteralText(n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return nonDataWire, nil
	}
	if typeprint.HasFlag(n, "bigint") {
		digits, ok := n.Literal.(string)
		if !ok {
			return "", typeprint.Unsupported(n)
		}
		return schemadoc.QuoteSingle(strings.TrimSuffix(digits, "n")), nil
	}
	return typeprint.LiteralText(n)
}

func (g *CloneWireTypeGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *CloneWireTypeGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

func (g *CloneWireTypeGen) Array(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireArrayText(w, n)
}

func wireArrayText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	itemText, err := wireSlotText(w, n.Child, false)
	if err != nil {
		return "", err
	}
	return typeprint.ReadonlyPrefix(n.Readonly) + itemText.wrapped + "[]", nil
}

// slot is an array slot's printed type: wrapped is the text a `?` or `[]` follows.
type slot struct{ bare, wrapped string }

// wireSlotText prints the type in an array slot; a short tuple writes a missing item before a present one as `null`.
func wireSlotText(w *typeprint.Walk, item *reflection.RunType, mayBeMissing bool) (slot, error) {
	item = w.Deref(item)
	text, err := typeprint.Print(w, item)
	if err != nil {
		return slot{}, err
	}
	if !mayBeMissing || text == "null" {
		return slot{bare: text, wrapped: typeprint.WrapForSuffix(item, text)}, nil
	}
	return slot{bare: text + " | null", wrapped: "(" + text + " | null)"}, nil
}

// holdsUndefined: rt's wire can be `undefined`; a union writes its `undefined` member as `null`.
func holdsUndefined(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.walker.resolveRef(rt)
	return rt != nil && wireShapeOf(rt, ctx) == wireAbsent
}

// keyMayBeMissing: JSON drops a key whose value is `undefined`, so its wire key is optional.
func keyMayBeMissing(child *reflection.RunType, ctx *EmitContext) bool {
	if resolved := ctx.walker.resolveRef(child); resolved != nil && wireShapeOf(resolved, ctx) == wireAnyValue {
		return true
	}
	return holdsUndefined(child, ctx)
}

func (g *CloneWireTypeGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Class prints what the clone encoder writes: ISO strings for dates, URLs and temporals.
func (g *CloneWireTypeGen) Class(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, wireShapeFunc(w, g.emit))
	}
	return wireNativeClassText(w, g.emit, n)
}

// wireNativeClassText prints a platform class's wire, the same in every JSON strategy.
func wireNativeClassText(w *typeprint.Walk, emit *EmitContext, n *reflection.RunType) (string, error) {
	switch n.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return "string", nil
	case reflection.SubKindMap:
		arguments := typeprint.NativeArguments(w, n)
		if len(arguments) != 2 {
			return "", typeprint.Unsupported(n)
		}
		keyText, err := wireSlotText(w, arguments[0], false)
		if err != nil {
			return "", err
		}
		valueText, err := wireSlotText(w, arguments[1], false)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("[%s, %s][]", keyText.bare, valueText.bare), nil
	case reflection.SubKindSet:
		arguments := typeprint.NativeArguments(w, n)
		if len(arguments) != 1 {
			return "", typeprint.Unsupported(n)
		}
		itemText, err := wireSlotText(w, arguments[0], false)
		if err != nil {
			return "", err
		}
		return itemText.wrapped + "[]", nil
	}
	if _, ok := reflection.TemporalInfoBySubKind(n.SubKind); ok {
		return "string", nil
	}
	if schemadoc.IsRegExpNode(n) || n.SubKind == reflection.SubKindNonSerializable {
		return nonDataWire, nil
	}
	return typeprint.ClassText(w, n)
}

// Union prints each arm as the keyed flat layout writes it (wireUnionText).
func (g *CloneWireTypeGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	layout := wireUnionOf(n, g.emit, wireKeyed)
	objects, err := wireObjectArmsText(w, g.emit, layout, func(member FlatObject) (string, error) {
		return typeprint.Print(w, member.Resolved)
	})
	if err != nil {
		return "", err
	}
	return wireUnionText(w, layout, objects)
}

// wireObjectArmsText prints the object members one by one, or as one merged object once a prop's candidates are
// written `[subIdx, value]`: no member's own type says which.
func wireObjectArmsText(w *typeprint.Walk, emit *EmitContext, layout FlatLayout, memberText func(FlatObject) (string, error)) ([]string, error) {
	if len(layout.ObjectMembers) == 0 {
		return nil, nil
	}
	for _, prop := range layout.MergedProps {
		if prop.NeedsDiscriminator {
			merged, err := wireMergedKeyedText(w, emit, layout)
			return []string{merged}, err
		}
	}
	arms := make([]string, 0, len(layout.ObjectMembers))
	for _, member := range layout.ObjectMembers {
		text, err := memberText(member)
		if err != nil {
			return nil, err
		}
		arms = append(arms, text)
	}
	return arms, nil
}

// wireUnionText joins the atomic members and the object arms, each written `[index, value]` when the union needs the
// discriminator, the object arms under index -1. An arm's value sits in an array slot, so `undefined` there is `null`.
func wireUnionText(w *typeprint.Walk, layout FlatLayout, objects []string) (string, error) {
	arms := make([]string, 0, len(layout.AtomicMembers)+len(objects))
	for _, atomic := range layout.AtomicMembers {
		if layout.NeedsDiscriminator {
			text, err := wireSlotText(w, atomic.Resolved, false)
			if err != nil {
				return "", err
			}
			arms = append(arms, fmt.Sprintf("[%d, %s]", atomic.OriginalIndex, text.bare))
			continue
		}
		text, err := typeprint.Print(w, atomic.Resolved)
		if err != nil {
			return "", err
		}
		arms = append(arms, text)
	}
	if layout.NeedsDiscriminator && len(objects) > 0 {
		arms = append(arms, "[-1, "+strings.Join(schemadoc.SortArms(objects), " | ")+"]")
	} else {
		arms = append(arms, objects...)
	}
	if len(arms) == 0 {
		return "never", nil
	}
	return strings.Join(schemadoc.SortArms(arms), " | "), nil
}

// wireMergedKeyedText prints the keyed merged object.
func wireMergedKeyedText(w *typeprint.Walk, emit *EmitContext, layout FlatLayout) (string, error) {
	propParts := make([]string, 0, len(layout.MergedProps))
	for _, prop := range layout.MergedProps {
		key := prop.Name
		if !prop.IsSafeName {
			key = schemadoc.QuoteSingle(prop.Name)
		}
		valueText, err := wireMergedPropText(w, prop)
		if err != nil {
			return "", err
		}
		opt := "?"
		if prop.Required && !wireMergedKeyMayBeMissing(emit, prop) {
			opt = ""
		}
		propParts = append(propParts, fmt.Sprintf("%s%s: %s", key, opt, valueText))
	}
	return "{" + strings.Join(propParts, "; ") + "}", nil
}

// wireMergedPropText always has a candidate: buildFlatLayout opens a merged property only with a resolved one.
func wireMergedPropText(w *typeprint.Walk, prop FlatMergedProp) (string, error) {
	var arms []string
	for subIndex, candidate := range prop.Candidates {
		if !prop.NeedsDiscriminator {
			candText, err := typeprint.Print(w, candidate.Resolved)
			if err != nil {
				return "", err
			}
			arms = append(arms, candText)
			continue
		}
		candText, err := wireSlotText(w, candidate.Resolved, false)
		if err != nil {
			return "", err
		}
		arms = append(arms, fmt.Sprintf("[%d, %s]", subIndex, candText.bare))
	}
	return strings.Join(arms, " | "), nil
}

// wireMergedKeyMayBeMissing: a bare candidate that can hold `undefined` lets JSON drop the key; a wrapped one is a pair.
func wireMergedKeyMayBeMissing(emit *EmitContext, prop FlatMergedProp) bool {
	if prop.NeedsDiscriminator {
		return false
	}
	for _, candidate := range prop.Candidates {
		if keyMayBeMissing(candidate.Resolved, emit) {
			return true
		}
	}
	return false
}

// ObjectLiteral: a lone string index is `Record<string, V>`; no structural brand, the encoder writes the base.
func (g *CloneWireTypeGen) ObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.ObjectText(w, n, wireShapeFunc(w, g.emit))
}

// wireShapeFunc keeps what a keyed encoder writes: no readonly, every key a string that reads every index's value.
func wireShapeFunc(w *typeprint.Walk, emit *EmitContext) typeprint.ShapeFunc {
	drop := func(member *reflection.RunType) bool { return isNonWireMember(w, emit, member) }
	return func(n *reflection.RunType) (typeprint.Shape, error) {
		shape, err := typeprint.CollectShape(w, n, drop, true, typeprint.MemberKey)
		shape.SortMembers()
		for i := range shape.Indexes {
			shape.Indexes[i].Readonly = false
		}
		shape.WidenIndexes = true
		shape.WidenTemplateKeys()
		shape.WidenFieldValues()
		return shape, err
	}
}

// isNonWireMember is a DataOnly<T> drop plus the index signatures the encoder skips; others it writes or throws on.
func isNonWireMember(w *typeprint.Walk, emit *EmitContext, member *reflection.RunType) bool {
	if member.Kind == reflection.KindIndexSignature {
		return typeprint.IsNonDataMember(w, member) || wireIndexSkipped(member, emit) || valueAbsent(member, emit)
	}
	return typeprint.IsNonDataMember(w, member) || valueAbsent(member, emit)
}

// valueAbsent: a member only holding `undefined` has no key on a keyed wire.
func valueAbsent(member *reflection.RunType, emit *EmitContext) bool {
	value := emit.walker.resolveRef(member.Child)
	return value != nil && wireShapeOf(value, emit) == wireAbsent
}

func (g *CloneWireTypeGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wirePropertyText(w, g.emit, n)
}

func (g *CloneWireTypeGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wirePropertyText(w, g.emit, n)
}

// wirePropertyText: a required key that can hold `undefined` is optional on the wire, as JSON drops it.
func wirePropertyText(w *typeprint.Walk, emit *EmitContext, n *reflection.RunType) (string, error) {
	if n.Optional || !keyMayBeMissing(n.Child, emit) {
		return typeprint.DataPropertyText(w, n, false)
	}
	optional := *n
	optional.Optional = true
	return typeprint.DataPropertyText(w, &optional, false)
}

// Method: a data shape drops its methods, and a method printed as a type refuses.
func (g *CloneWireTypeGen) Method(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CloneWireTypeGen) MethodSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CloneWireTypeGen) CallSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CloneWireTypeGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.IndexSignatureText(w, n, false)
}

// Tuple keeps readonly: an encoder passes a tuple needing no change through as is.
func (g *CloneWireTypeGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, n.Readonly)
}

// TupleMember mirrors the encoder's fixed-length tuples: an optional slot may hold the absent marker.
// A tuple slot holding `undefined` is `null` on the wire, like an array item.
func (g *CloneWireTypeGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireTupleMemberText(w, g.emit, n)
}

func wireTupleMemberText(w *typeprint.Walk, emit *EmitContext, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	tupleSlot := wireTupleSlotOf(n, emit.FixedTuples(), emit)
	// A short tuple's JSON writes a missing optional item before a present one as `null`.
	inner, err := wireSlotText(w, n.Child, tupleSlot.Short && n.Optional)
	if err != nil {
		return "", err
	}
	if tupleSlot.Short {
		return typeprint.TupleMemberSpelling(n, inner.wrapped, inner.bare), nil
	}
	switch tupleSlot.Role {
	case slotRest:
		return inner.wrapped + "[]", nil
	case slotOptional:
		return inner.bare + " | " + tupleSlot.Absent, nil
	}
	return inner.bare, nil
}

func (g *CloneWireTypeGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Parameter: the wire prints no function, so a parameter refuses.
func (g *CloneWireTypeGen) Parameter(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

// nonDataWire is the wire of a non-data node no encoder writes (a non-data member is left out of its object): its
// function always throws. `null`, the same on every target, until scriptc compiles `never[]` (SC2009); then `never`.
const nonDataWire = "null"

func (g *CloneWireTypeGen) nonData(*reflection.RunType) (string, error) {
	return nonDataWire, nil
}

// PrintVisitor spells n's kind: one switch over every kind.
func (g *CloneWireTypeGen) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return g.Never(w, n)
	case reflection.KindAny:
		return g.Any(w, n)
	case reflection.KindUnknown:
		return g.Unknown(w, n)
	case reflection.KindVoid:
		return g.Void(w, n)
	case reflection.KindObject:
		return g.Object(w, n)
	case reflection.KindString:
		return g.String(w, n)
	case reflection.KindNumber:
		return g.Number(w, n)
	case reflection.KindBoolean:
		return g.Boolean(w, n)
	case reflection.KindSymbol:
		return g.Symbol(w, n)
	case reflection.KindBigInt:
		return g.BigInt(w, n)
	case reflection.KindNull:
		return g.Null(w, n)
	case reflection.KindUndefined:
		return g.Undefined(w, n)
	case reflection.KindRegexp:
		return g.Regexp(w, n)
	case reflection.KindLiteral:
		return g.Literal(w, n)
	case reflection.KindTemplateLiteral:
		return g.TemplateLiteral(w, n)
	case reflection.KindProperty:
		return g.Property(w, n)
	case reflection.KindMethod:
		return g.Method(w, n)
	case reflection.KindFunction:
		return g.Function(w, n)
	case reflection.KindParameter:
		return g.Parameter(w, n)
	case reflection.KindPromise:
		return g.Promise(w, n)
	case reflection.KindClass:
		return g.Class(w, n)
	case reflection.KindEnum:
		return g.Enum(w, n)
	case reflection.KindUnion:
		return g.Union(w, n)
	case reflection.KindArray:
		return g.Array(w, n)
	case reflection.KindTuple:
		return g.Tuple(w, n)
	case reflection.KindTupleMember:
		return g.TupleMember(w, n)
	case reflection.KindObjectLiteral:
		return g.ObjectLiteral(w, n)
	case reflection.KindIndexSignature:
		return g.IndexSignature(w, n)
	case reflection.KindPropertySignature:
		return g.PropertySignature(w, n)
	case reflection.KindMethodSignature:
		return g.MethodSignature(w, n)
	case reflection.KindCallSignature:
		return g.CallSignature(w, n)
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}

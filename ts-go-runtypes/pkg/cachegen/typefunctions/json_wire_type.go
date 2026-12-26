package typefunctions

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// CloneWireTypePrinter prints the `W_<id>` modules from the clone encoder's own layout calls, so both read one decision.
// Data members print as in `T_<id>`, so an unchanged shape prints the same text and stays an alias of its `T_`.
type CloneWireTypePrinter struct {
	resolve func(id string) *reflection.RunType
	emit    *EmitContext
	// childPrefix names a nested module: `W_`, or `T_` to compare the wire with the value type.
	childPrefix string
}

var _ typeprint.Printer = (*CloneWireTypePrinter)(nil)

// NewCloneWireTypePrinter reads the same render options as the clone encoder.
func NewCloneWireTypePrinter(resolve func(id string) *reflection.RunType, opts RenderOpts, childPrefix string) *CloneWireTypePrinter {
	return &CloneWireTypePrinter{resolve: resolve, emit: newWireEmit(resolve, opts), childPrefix: childPrefix}
}

// newWireEmit is the encoder context both wire printers read their layout decisions from.
func newWireEmit(resolve func(id string) *reflection.RunType, opts RenderOpts) *EmitContext {
	deref := func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		if resolve == nil {
			return nil
		}
		return resolve(rt.ID)
	}
	return &EmitContext{walker: &Walker{FixedTuples: opts.FixedTuples, facts: NewFactsTable(), derefFn: deref}}
}

// Text prints node's wire type and the ids of the nested modules it names.
func (printer *CloneWireTypePrinter) Text(node *reflection.RunType) (string, []string, error) {
	return printWireModule(printer, printer.resolve, node)
}

// printWireModule is the Text both wire printers share.
func printWireModule(printer typeprint.Printer, resolve func(id string) *reflection.RunType, node *reflection.RunType) (string, []string, error) {
	walk := typeprint.NewWalk(printer, resolve, "")
	node = walk.Deref(node)
	if node == nil {
		return "", nil, fmt.Errorf("no reflected type")
	}
	walk.RootID = node.ID
	text, err := typeprint.Print(walk, node)
	if err != nil {
		return "", nil, err
	}
	return text, walk.Modules(), nil
}

// Reference names a nested module-worthy node by its own module.
func (printer *CloneWireTypePrinter) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, printer.childPrefix)
}

func (printer *CloneWireTypePrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", typeprint.AnonymousCycle()
}

// Format: a format brand is type-level, and the encoder writes the base value.
func (printer *CloneWireTypePrinter) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

// Meta: user metadata is a type-level brand, and the encoder writes the base alone.
func (printer *CloneWireTypePrinter) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

// PrintVisitor spells n's kind as the clone encoder writes it.
//
//mion:visitor TestWireTypePrinters_PrintsOrRefusesEachKind
func (printer *CloneWireTypePrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return "never", nil
	case reflection.KindAny:
		return "any", nil
	case reflection.KindUnknown:
		return "unknown", nil
	case reflection.KindObject:
		return "object", nil
	case reflection.KindNumber:
		return "number", nil
	case reflection.KindBoolean:
		return "boolean", nil
	case reflection.KindString, reflection.KindBigInt:
		return "string", nil
	case reflection.KindVoid, reflection.KindNull, reflection.KindUndefined:
		return "null", nil
	case reflection.KindSymbol, reflection.KindRegexp, reflection.KindPromise, reflection.KindFunction:
		return nonDataWire, nil
	case reflection.KindLiteral:
		return wireLiteralText(n)
	case reflection.KindTemplateLiteral:
		return typeprint.TemplateLiteral(n)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return wirePropertyText(w, printer.emit, n)
	case reflection.KindClass:
		return printer.printClass(w, n)
	case reflection.KindEnum:
		return typeprint.EnumValues(n)
	case reflection.KindUnion:
		return printer.printUnion(w, n)
	case reflection.KindArray:
		return wireArrayText(w, n)
	case reflection.KindTuple:
		// Keeps readonly: an encoder passes a tuple needing no change through as is.
		return typeprint.TupleText(w, n, n.Readonly)
	case reflection.KindTupleMember:
		// Mirrors the encoder's fixed-length tuples: an optional slot may hold the absent marker.
		// A tuple slot holding `undefined` is `null` on the wire, like an array item.
		return wireTupleMemberText(w, printer.emit, n)
	case reflection.KindObjectLiteral:
		// A lone string index is `Record<string, V>`; no structural brand, the encoder writes the base.
		return typeprint.ObjectText(w, n, wireShapeFunc(w, printer.emit))
	case reflection.KindIndexSignature:
		return typeprint.IndexSignatureText(w, n, false)
	case reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// A data shape drops its methods, and a method printed as a type refuses.
		// The wire prints no function, so a parameter refuses.
		// The serializer collapses the others before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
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

// printClass prints what the clone encoder writes: ISO strings for dates, URLs and temporals.
func (printer *CloneWireTypePrinter) printClass(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, wireShapeFunc(w, printer.emit))
	}
	return wireNativeClassText(w, printer.emit, n)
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

// printUnion prints each arm as the keyed flat layout writes it (wireUnionText).
func (printer *CloneWireTypePrinter) printUnion(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	layout := wireUnionOf(n, printer.emit, wireKeyed)
	objects, err := wireObjectArmsText(w, printer.emit, layout, func(member FlatObject) (string, error) {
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

// wirePropertyText: a required key that can hold `undefined` is optional on the wire, as JSON drops it.
func wirePropertyText(w *typeprint.Walk, emit *EmitContext, n *reflection.RunType) (string, error) {
	if n.Optional || !keyMayBeMissing(n.Child, emit) {
		return typeprint.DataPropertyText(w, n, false)
	}
	optional := *n
	optional.Optional = true
	return typeprint.DataPropertyText(w, &optional, false)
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

// nonDataWire is the wire of a non-data node no encoder writes (a non-data member is left out of its object): its
// function always throws. `null`, the same on every target, until scriptc compiles `never[]` (SC2009); then `never`.
const nonDataWire = "null"

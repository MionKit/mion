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

var _ typeprint.Generator = (*CloneWireTypeGen)(nil)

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
	return "undefined", nil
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
	return "undefined", nil
}

func (g *CloneWireTypeGen) Regexp(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Literal: a bigint literal travels as its digits in a string.
func (g *CloneWireTypeGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return g.nonData(n)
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
	itemText, err := g.slotText(w, n.Child)
	if err != nil {
		return "", err
	}
	return typeprint.ReadonlyPrefix(n.Readonly) + itemText.wrapped + "[]", nil
}

// slot is an array slot's printed type: wrapped is the text a `?` or `[]` follows.
type slot struct{ bare, wrapped string }

// slotText prints the type in an array slot: JSON writes `undefined` there as `null`, so a slot that can hold it
// takes `null` too, and the value before JSON.stringify keeps `undefined`.
func (g *CloneWireTypeGen) slotText(w *typeprint.Walk, item *reflection.RunType) (slot, error) {
	return g.slotTextOf(w, item, false)
}

// slotTextOf is slotText for a slot JSON may also write `null` in because the item can be missing.
func (g *CloneWireTypeGen) slotTextOf(w *typeprint.Walk, item *reflection.RunType, mayBeMissing bool) (slot, error) {
	item = w.Deref(item)
	text, err := typeprint.Print(w, item)
	if err != nil {
		return slot{}, err
	}
	if !mayBeMissing && !g.holdsUndefined(item) {
		return slot{bare: text, wrapped: typeprint.WrapForSuffix(item, text)}, nil
	}
	return slot{bare: text + " | null", wrapped: "(" + text + " | null)"}, nil
}

// holdsUndefined: rt's wire can be `undefined` and has no `null` already; an enveloped union writes a tuple.
func (g *CloneWireTypeGen) holdsUndefined(rt *reflection.RunType) bool {
	rt = g.emit.walker.resolveRef(rt)
	if rt == nil {
		return false
	}
	switch wireShapeOf(rt, g.emit) {
	case wireAbsent:
		return true
	case wireUnion:
		if wireUnionOf(rt, g.emit, wireKeyed).AtomicNeedsTuple {
			return false
		}
		for _, arm := range rt.Children {
			if g.holdsUndefined(arm) {
				return true
			}
		}
	}
	return false
}

// keyMayBeMissing: JSON drops a key whose value is `undefined`, so its wire key is optional.
func (g *CloneWireTypeGen) keyMayBeMissing(child *reflection.RunType) bool {
	if resolved := g.emit.walker.resolveRef(child); resolved != nil && wireShapeOf(resolved, g.emit) == wireAnyValue {
		return true
	}
	return g.holdsUndefined(child)
}

func (g *CloneWireTypeGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Class prints what the clone encoder writes: ISO strings for dates, URLs and temporals.
func (g *CloneWireTypeGen) Class(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, g.shape(w))
	}
	switch n.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return "string", nil
	case reflection.SubKindMap:
		arguments := typeprint.NativeArguments(w, n)
		if len(arguments) != 2 {
			return "", typeprint.Unsupported(n)
		}
		keyText, err := g.slotText(w, arguments[0])
		if err != nil {
			return "", err
		}
		valueText, err := g.slotText(w, arguments[1])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("[%s, %s][]", keyText.bare, valueText.bare), nil
	case reflection.SubKindSet:
		arguments := typeprint.NativeArguments(w, n)
		if len(arguments) != 1 {
			return "", typeprint.Unsupported(n)
		}
		itemText, err := g.slotText(w, arguments[0])
		if err != nil {
			return "", err
		}
		return itemText.wrapped + "[]", nil
	}
	if _, ok := reflection.TemporalInfoBySubKind(n.SubKind); ok {
		return "string", nil
	}
	if schemadoc.IsRegExpNode(n) || n.SubKind == reflection.SubKindNonSerializable {
		return g.nonData(n)
	}
	return typeprint.ClassText(w, n)
}

// Union prints the encoder's `[index, value]` envelope for a union its flat layout wraps, else the data arms.
func (g *CloneWireTypeGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if layout := wireUnionOf(n, g.emit, wireKeyed); layout.AtomicNeedsTuple {
		return g.unionEnvelopeText(w, layout)
	}
	return typeprint.UnionText(w, n, g.isNonWireArm)
}

// isNonWireArm is a union arm the encoder drops: DataOnly's, plus one holding non-data deeper inside.
func (g *CloneWireTypeGen) isNonWireArm(w *typeprint.Walk, arm *reflection.RunType) bool {
	return typeprint.IsNonDataArm(w, arm) || isStrippedUnionMember(w.Deref(arm), g.emit)
}

// unionEnvelopeText prints a flat layout the encoder wraps, object members merged under index -1.
// An arm's value sits in an array slot, so `undefined` there is `null`.
func (g *CloneWireTypeGen) unionEnvelopeText(w *typeprint.Walk, layout FlatLayout) (string, error) {
	arms := make([]string, 0, len(layout.AtomicMembers)+1)
	for _, atomic := range layout.AtomicMembers {
		atomText, err := g.slotText(w, atomic.Resolved)
		if err != nil {
			return "", err
		}
		arms = append(arms, fmt.Sprintf("[%d, %s]", atomic.OriginalIndex, atomText.bare))
	}
	if len(layout.ObjectMembers) > 0 {
		propParts := make([]string, 0, len(layout.MergedProps))
		for _, prop := range layout.MergedProps {
			key := prop.Name
			if !prop.IsSafeName {
				key = schemadoc.QuoteSingle(prop.Name)
			}
			valueText, err := g.mergedPropText(w, prop)
			if err != nil {
				return "", err
			}
			opt := "?"
			if prop.Required && !g.mergedKeyMayBeMissing(prop) {
				opt = ""
			}
			propParts = append(propParts, fmt.Sprintf("%s%s: %s", key, opt, valueText))
		}
		arms = append(arms, fmt.Sprintf("[-1, {%s}]", strings.Join(propParts, "; ")))
	}
	if len(arms) == 0 {
		return "never", nil
	}
	return strings.Join(arms, " | "), nil
}

// mergedPropText always has a candidate: buildFlatLayout opens a merged property only with a resolved one.
func (g *CloneWireTypeGen) mergedPropText(w *typeprint.Walk, prop FlatMergedProp) (string, error) {
	var arms []string
	for subIndex, candidate := range prop.Candidates {
		if !prop.NeedsSubWrap {
			candText, err := typeprint.Print(w, candidate.Resolved)
			if err != nil {
				return "", err
			}
			arms = append(arms, candText)
			continue
		}
		candText, err := g.slotText(w, candidate.Resolved)
		if err != nil {
			return "", err
		}
		arms = append(arms, fmt.Sprintf("[%d, %s]", subIndex, candText.bare))
	}
	return strings.Join(arms, " | "), nil
}

// mergedKeyMayBeMissing: a bare candidate that can hold `undefined` lets JSON drop the key; a wrapped one is a pair.
func (g *CloneWireTypeGen) mergedKeyMayBeMissing(prop FlatMergedProp) bool {
	if prop.NeedsSubWrap {
		return false
	}
	for _, candidate := range prop.Candidates {
		if g.keyMayBeMissing(candidate.Resolved) {
			return true
		}
	}
	return false
}

// ObjectLiteral: a lone string index is `Record<string, V>`; no structural brand, the encoder writes the base.
func (g *CloneWireTypeGen) ObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.ObjectText(w, n, g.shape(w))
}

// shape keeps what the clone encoder writes: no readonly, every key a string that reads every index's value.
func (g *CloneWireTypeGen) shape(w *typeprint.Walk) typeprint.ShapeFunc {
	drop := func(member *reflection.RunType) bool { return g.isNonWireMember(w, member) }
	return func(n *reflection.RunType) (typeprint.Shape, error) {
		shape, err := typeprint.CollectShape(w, n, drop, true, typeprint.MemberKey)
		shape.SortMembers()
		for i := range shape.Indexes {
			shape.Indexes[i].Readonly = false
		}
		shape.WidenIndexes = true
		shape.WidenTemplateKeys()
		return shape, err
	}
}

// isNonWireMember is a DataOnly<T> drop, a value holding non-data deeper inside, or an index signature the encoder
// skips; the encoder writes every other member.
func (g *CloneWireTypeGen) isNonWireMember(w *typeprint.Walk, member *reflection.RunType) bool {
	if typeprint.IsNonDataMember(w, member) {
		return true
	}
	switch member.Kind {
	case reflection.KindIndexSignature:
		return wireIndexSkipped(member, g.emit)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return isStrippedUnionMember(w.Deref(member.Child), g.emit)
	}
	return false
}

func (g *CloneWireTypeGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.property(w, n)
}

func (g *CloneWireTypeGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.property(w, n)
}

// property: a required key that can hold `undefined` is optional on the wire, as JSON drops it.
func (g *CloneWireTypeGen) property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if n.Optional || !g.keyMayBeMissing(n.Child) {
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

// Tuple: JSON has no readonly.
func (g *CloneWireTypeGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, false)
}

// TupleMember mirrors the encoder's fixed-length tuples: an optional slot may hold the absent marker.
// A tuple slot holding `undefined` is `null` on the wire, like an array item.
func (g *CloneWireTypeGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	tupleSlot := wireTupleSlotOf(n, g.emit.FixedTuples(), g.emit)
	// A short tuple's JSON writes a missing optional item before a present one as `null`.
	inner, err := g.slotTextOf(w, n.Child, tupleSlot.Short && n.Optional)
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

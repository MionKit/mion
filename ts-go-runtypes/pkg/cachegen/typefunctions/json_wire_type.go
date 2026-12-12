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
	// nonDataNull spells a node JSON cannot write as `null`: its encoder always throws, so `null` never holds a value,
	// and scriptc cannot spell `never`.
	nonDataNull bool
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
		resolve:     resolve,
		emit:        &EmitContext{walker: &Walker{FixedTuples: opts.FixedTuples, derefFn: deref}},
		nonDataNull: opts.Scriptc,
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
	return typeprint.ArrayText(w, n)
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
		keyText, valueText, err := typeprint.MapEntryTexts(w, n)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("[%s, %s][]", keyText, valueText), nil
	case reflection.SubKindSet:
		itemText, err := typeprint.SetItemText(w, n, true)
		if err != nil {
			return "", err
		}
		return itemText + "[]", nil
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
	if layout := buildFlatLayout(n, g.emit); layout.AtomicNeedsTuple {
		return unionEnvelopeText(w, layout)
	}
	return typeprint.UnionText(w, n, typeprint.IsNonDataArm)
}

// unionEnvelopeText prints a flat layout the encoder wraps, object members merged under index -1.
func unionEnvelopeText(w *typeprint.Walk, layout FlatLayout) (string, error) {
	arms := make([]string, 0, len(layout.AtomicMembers)+1)
	for _, atomic := range layout.AtomicMembers {
		atomText, err := typeprint.Print(w, atomic.Resolved)
		if err != nil {
			return "", err
		}
		arms = append(arms, fmt.Sprintf("[%d, %s]", atomic.OriginalIndex, atomText))
	}
	if len(layout.ObjectMembers) > 0 {
		propParts := make([]string, 0, len(layout.MergedProps))
		for _, prop := range layout.MergedProps {
			key := prop.Name
			if !prop.IsSafeName {
				key = schemadoc.QuoteSingle(prop.Name)
			}
			valueText, err := mergedPropText(w, prop)
			if err != nil {
				return "", err
			}
			opt := "?"
			if prop.Required {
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
func mergedPropText(w *typeprint.Walk, prop FlatMergedProp) (string, error) {
	var arms []string
	for subIndex, candidate := range prop.Candidates {
		candText, err := typeprint.Print(w, candidate.Resolved)
		if err != nil {
			return "", err
		}
		if prop.NeedsSubWrap {
			arms = append(arms, fmt.Sprintf("[%d, %s]", subIndex, candText))
		} else {
			arms = append(arms, candText)
		}
	}
	return strings.Join(arms, " | "), nil
}

// ObjectLiteral: a lone string index is `Record<string, V>`; no structural brand, the encoder writes the base.
func (g *CloneWireTypeGen) ObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.ObjectText(w, n, g.shape(w))
}

// shape keeps what the clone encoder writes; JSON has no readonly, and a string key reads every index's value.
func (g *CloneWireTypeGen) shape(w *typeprint.Walk) typeprint.ShapeFunc {
	drop := func(member *reflection.RunType) bool { return isNonWireMember(w, member) }
	return func(n *reflection.RunType) (typeprint.Shape, error) {
		shape, err := typeprint.CollectShape(w, n, drop, true, typeprint.MemberKey)
		shape.SortMembers()
		for i := range shape.Indexes {
			shape.Indexes[i].Readonly = false
		}
		shape.WidenIndexes = true
		return shape, err
	}
}

// isNonWireMember is a DataOnly<T> drop plus the index signatures the encoder skips: symbol keys and function values.
// Any other value keeps its signature, as the encoder writes (or throws on) each key.
func isNonWireMember(w *typeprint.Walk, member *reflection.RunType) bool {
	switch {
	case typeprint.IsNonDataMember(w, member):
		return true
	case member.Kind != reflection.KindIndexSignature:
		return false
	}
	indexKey := w.Deref(member.Index)
	if indexKey != nil && indexKey.Kind == reflection.KindSymbol {
		return true
	}
	return reflection.NonDataOf(w.Deref(member.Child), w.Deref) == reflection.NonDataFunction
}

func (g *CloneWireTypeGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.DataPropertyText(w, n, false)
}

func (g *CloneWireTypeGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.DataPropertyText(w, n, false)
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
func (g *CloneWireTypeGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if !g.emit.FixedTuples() || w.Container() == nil {
		return typeprint.TupleMemberText(w, n)
	}
	inner := w.Deref(n.Child)
	innerText, err := typeprint.Print(w, inner)
	if err != nil {
		return "", err
	}
	switch {
	case typeprint.HasFlag(n, "rest"):
		return typeprint.WrapForSuffix(inner, innerText) + "[]", nil
	case n.Optional:
		return innerText + " | " + absentMarkerOf(inner, g.emit), nil
	}
	return innerText, nil
}

func (g *CloneWireTypeGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Parameter: the wire prints no function, so a parameter refuses.
func (g *CloneWireTypeGen) Parameter(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CloneWireTypeGen) nonData(n *reflection.RunType) (string, error) {
	if g.nonDataNull {
		return "null", nil
	}
	return "", typeprint.Unsupported(n)
}

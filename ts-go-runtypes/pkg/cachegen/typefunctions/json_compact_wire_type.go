package typefunctions

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// CompactWireTypeGen prints the `C_<id>` modules from the compact encoder's own slot and union layout calls.
// Only objects and unions differ from the clone wire, so every other kind reads the same shared wire helpers.
type CompactWireTypeGen struct {
	resolve func(id string) *reflection.RunType
	emit    *EmitContext
}

var _ typeprint.Printer = (*CompactWireTypeGen)(nil)

// NewCompactWireTypeGen reads the same render options as the compact encoder.
func NewCompactWireTypeGen(resolve func(id string) *reflection.RunType, opts RenderOpts) *CompactWireTypeGen {
	clone := NewCloneWireTypeGen(resolve, opts)
	return &CompactWireTypeGen{resolve: resolve, emit: clone.emit}
}

// Text prints node's compact wire type, each nested node with its own module a `c:<id>` placeholder.
func (g *CompactWireTypeGen) Text(node *reflection.RunType) (string, error) {
	walk := typeprint.NewWalk(g, g.resolve, "")
	node = walk.Deref(node)
	if node == nil {
		return "", fmt.Errorf("no reflected type")
	}
	walk.RootID = node.ID
	return typeprint.Print(walk, node)
}

func (g *CompactWireTypeGen) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, typeprint.CompactModuleKey)
}

func (g *CompactWireTypeGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", typeprint.AnonymousCycle()
}

func (g *CompactWireTypeGen) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g *CompactWireTypeGen) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

func (g *CompactWireTypeGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *CompactWireTypeGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *CompactWireTypeGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *CompactWireTypeGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CompactWireTypeGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *CompactWireTypeGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *CompactWireTypeGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *CompactWireTypeGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *CompactWireTypeGen) Symbol(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return nonDataWire, nil
}

func (g *CompactWireTypeGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *CompactWireTypeGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CompactWireTypeGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *CompactWireTypeGen) Regexp(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return nonDataWire, nil
}

func (g *CompactWireTypeGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireLiteralText(n)
}

func (g *CompactWireTypeGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *CompactWireTypeGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

func (g *CompactWireTypeGen) Array(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireArrayText(w, n)
}

func (g *CompactWireTypeGen) Promise(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return nonDataWire, nil
}

// Class: a user class instance is an object to the compact encoder; a platform class keeps its clone wire.
func (g *CompactWireTypeGen) Class(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		if wireCompactKeyed(n, g.emit) {
			return typeprint.ClassDataText(w, n, wireShapeFunc(w, g.emit))
		}
		return g.positionalText(w, n)
	}
	return wireNativeClassText(w, g.emit, n)
}

// ObjectLiteral is the encoder's positional array over collectCompactDeclaredSlots, or the keyed form it keeps.
func (g *CompactWireTypeGen) ObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if wireCompactKeyed(n, g.emit) {
		return typeprint.ObjectText(w, n, wireShapeFunc(w, g.emit))
	}
	return g.positionalText(w, n)
}

// positionalText: a required slot is an array slot, an optional or guarded one holds its absent marker instead.
func (g *CompactWireTypeGen) positionalText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	slots := collectCompactDeclaredSlots(n, g.emit)
	parts := make([]string, 0, len(slots))
	for _, slot := range slots {
		text, err := wireSlotText(w, slot.childRef, false)
		if err != nil {
			return "", err
		}
		if slot.optional || slot.nonEnumerable {
			text.bare += " | " + slot.placeholder
		}
		parts = append(parts, text.bare)
	}
	return "[" + strings.Join(parts, ", ") + "]", nil
}

// Union reads the compact flat layout: a positional merged array, or keyed object arms (wireUnionText).
// An index signature member keeps every object member keyed, never its own positional module.
func (g *CompactWireTypeGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	layout := wireUnionOf(n, g.emit, wireCompact)
	var objects []string
	if layout.PositionalMerged {
		merged, err := g.mergedPositionalText(w, layout)
		if err != nil {
			return "", err
		}
		objects = []string{merged}
	} else {
		var err error
		objects, err = wireObjectArmsText(w, g.emit, layout, func(member FlatObject) (string, error) {
			return typeprint.ObjectText(w, member.Resolved, wireShapeFunc(w, g.emit))
		})
		if err != nil {
			return "", err
		}
	}
	return wireUnionText(w, layout, objects)
}

// mergedPositionalText: one slot per merged property, its candidates or its placeholder; a missing value is `null`.
func (g *CompactWireTypeGen) mergedPositionalText(w *typeprint.Walk, layout FlatLayout) (string, error) {
	parts := make([]string, 0, len(layout.MergedProps))
	for _, prop := range layout.MergedProps {
		text, err := wireMergedPropText(w, prop)
		if err != nil {
			return "", err
		}
		switch {
		case prop.Placeholder != "":
			text += " | " + prop.Placeholder
		case wireMergedKeyMayBeMissing(g.emit, prop):
			text += " | null"
		}
		parts = append(parts, text)
	}
	return "[" + strings.Join(parts, ", ") + "]", nil
}

func (g *CompactWireTypeGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wirePropertyText(w, g.emit, n)
}

func (g *CompactWireTypeGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wirePropertyText(w, g.emit, n)
}

func (g *CompactWireTypeGen) Method(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CompactWireTypeGen) MethodSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CompactWireTypeGen) CallSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *CompactWireTypeGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.IndexSignatureText(w, n, false)
}

func (g *CompactWireTypeGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, n.Readonly)
}

func (g *CompactWireTypeGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return wireTupleMemberText(w, g.emit, n)
}

func (g *CompactWireTypeGen) Function(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return nonDataWire, nil
}

func (g *CompactWireTypeGen) Parameter(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

// PrintVisitor spells n's kind: one switch over every kind.
func (g *CompactWireTypeGen) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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

package typefunctions

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// CompactWireTypePrinter prints the `C_<id>` modules from the compact encoder's own slot and union layout calls.
// Only objects and unions differ from the clone wire, so every other kind reads the same shared wire helpers.
type CompactWireTypePrinter struct {
	resolve func(id string) *reflection.RunType
	emit    *EmitContext
}

var _ typeprint.Printer = (*CompactWireTypePrinter)(nil)

// NewCompactWireTypePrinter reads the same render options as the compact encoder.
func NewCompactWireTypePrinter(resolve func(id string) *reflection.RunType, opts RenderOpts) *CompactWireTypePrinter {
	clone := NewCloneWireTypePrinter(resolve, opts)
	return &CompactWireTypePrinter{resolve: resolve, emit: clone.emit}
}

// Text prints node's compact wire type, each nested node with its own module a `c:<id>` placeholder.
func (g *CompactWireTypePrinter) Text(node *reflection.RunType) (string, error) {
	walk := typeprint.NewWalk(g, g.resolve, "")
	node = walk.Deref(node)
	if node == nil {
		return "", fmt.Errorf("no reflected type")
	}
	walk.RootID = node.ID
	return typeprint.Print(walk, node)
}

func (g *CompactWireTypePrinter) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, typeprint.CompactModuleKey)
}

func (g *CompactWireTypePrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", typeprint.AnonymousCycle()
}

func (g *CompactWireTypePrinter) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g *CompactWireTypePrinter) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

// PrintVisitor spells n's kind as the compact encoder writes it.
func (g *CompactWireTypePrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
		return wirePropertyText(w, g.emit, n)
	case reflection.KindClass:
		return g.printClass(w, n)
	case reflection.KindEnum:
		return typeprint.EnumValues(n)
	case reflection.KindUnion:
		return g.printUnion(w, n)
	case reflection.KindArray:
		return wireArrayText(w, n)
	case reflection.KindTuple:
		return typeprint.TupleText(w, n, n.Readonly)
	case reflection.KindTupleMember:
		return wireTupleMemberText(w, g.emit, n)
	case reflection.KindObjectLiteral:
		return g.printObjectLiteral(w, n)
	case reflection.KindIndexSignature:
		return typeprint.IndexSignatureText(w, n, false)
	case reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses the last five before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}

// printClass: a user class instance is an object to the compact encoder; a platform class keeps its clone wire.
func (g *CompactWireTypePrinter) printClass(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		if wireCompactKeyed(n, g.emit) {
			return typeprint.ClassDataText(w, n, wireShapeFunc(w, g.emit))
		}
		return g.positionalText(w, n)
	}
	return wireNativeClassText(w, g.emit, n)
}

// printObjectLiteral is the encoder's positional array over collectCompactDeclaredSlots, or the keyed form it keeps.
func (g *CompactWireTypePrinter) printObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if wireCompactKeyed(n, g.emit) {
		return typeprint.ObjectText(w, n, wireShapeFunc(w, g.emit))
	}
	return g.positionalText(w, n)
}

// positionalText: a required slot is an array slot, an optional or guarded one holds its absent marker instead.
func (g *CompactWireTypePrinter) positionalText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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

// printUnion reads the compact flat layout: a positional merged array, or keyed object arms (wireUnionText).
// An index signature member keeps every object member keyed, never its own positional module.
func (g *CompactWireTypePrinter) printUnion(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
func (g *CompactWireTypePrinter) mergedPositionalText(w *typeprint.Walk, layout FlatLayout) (string, error) {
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

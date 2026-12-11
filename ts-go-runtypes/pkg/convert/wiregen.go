package convert

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*cloneWireGen)(nil)

func (g *cloneWireGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g *cloneWireGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *cloneWireGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *cloneWireGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *cloneWireGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *cloneWireGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *cloneWireGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *cloneWireGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *cloneWireGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *cloneWireGen) Symbol(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *cloneWireGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *cloneWireGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *cloneWireGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *cloneWireGen) Regexp(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *cloneWireGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return g.nonData(n)
	}
	if typeprint.HasFlag(n, "bigint") {
		digits, ok := n.Literal.(string)
		if !ok {
			return "", typeprint.Unsupported(n)
		}
		return quoteSingle(strings.TrimSuffix(digits, "n")), nil
	}
	return typeprint.LiteralText(n)
}

func (g *cloneWireGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *cloneWireGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

// nonData answers a node no JSON encoder can write: the encoder always throws, so `null` holds no value under scriptc,
// which has no array form for `never`; elsewhere it refuses.
func (g *cloneWireGen) nonData(n *reflection.RunType) (string, error) {
	if g.ctx.flags&flagsWireNonDataNull != 0 {
		return "null", nil
	}
	return "", typeprint.Unsupported(n)
}

func (g *cloneWireGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.arrayText(n)
}

func (g *cloneWireGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Class prints what the clone encoder writes: ISO strings for dates, URLs and temporals, entry arrays
// for maps, item arrays for sets.
func (g *cloneWireGen) Class(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return g.ctx.classDataText(n)
	}
	switch n.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return "string", nil
	case reflection.SubKindMap:
		keyText, valueText, err := g.ctx.mapEntryTexts(n)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("[%s, %s][]", keyText, valueText), nil
	case reflection.SubKindSet:
		itemText, err := g.ctx.setItemText(n, true)
		if err != nil {
			return "", err
		}
		return itemText + "[]", nil
	}
	if _, ok := reflection.TemporalInfoBySubKind(n.SubKind); ok {
		return "string", nil
	}
	if isRegExpNode(n) || n.SubKind == reflection.SubKindNonSerializable {
		return g.nonData(n)
	}
	return withErr(g.ctx.classSpelling(n))
}

// shape keeps what the clone encoder writes; JSON has no readonly, and a string key reads every index's value.
func (g *cloneWireGen) shape(n *reflection.RunType) (objectShape, *Diagnostic) {
	shape, diag := g.ctx.collectShape(n, g.ctx.isNonWireMember, true, g.ctx.memberKey)
	shape.sortMembers()
	for i := range shape.indexes {
		shape.indexes[i].readonly = false
	}
	shape.widenIndexes = true
	return shape, diag
}

func (g *cloneWireGen) ObjectLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.objectText(n)
}

func (g *cloneWireGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.dataPropertyText(w, n, false)
}

func (g *cloneWireGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.dataPropertyText(w, n, false)
}

// Method: a data shape drops its methods, and a method printed as a type refuses.
func (g *cloneWireGen) Method(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *cloneWireGen) MethodSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *cloneWireGen) CallSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *cloneWireGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.indexSignatureText(w, n, false)
}

// Tuple: JSON has no readonly.
func (g *cloneWireGen) Tuple(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.tupleText(n, false)
}

// TupleMember prints a fixed slot when the encoder writes fixed-length tuples.
func (g *cloneWireGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if g.ctx.wireHooks.FixedTuples && w.Container() != nil {
		return g.ctx.fixedTupleMemberText(w, n)
	}
	return g.ctx.tupleMemberText(w, n)
}

func (g *cloneWireGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

// Parameter: the wire prints no function, so a parameter refuses.
func (g *cloneWireGen) Parameter(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

// Union prints the encoder's [index, value] envelope for a union it wraps, else the data arms.
func (g *cloneWireGen) Union(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if g.ctx.wireHooks.UnionLayout != nil {
		if wire := g.ctx.wireHooks.UnionLayout(n); wire != nil && wire.Wraps {
			return withErr(g.ctx.wireUnionEnvelopeText(wire))
		}
	}
	return g.ctx.unionText(n, g.ctx.isNonDataArm)
}

// Reference points a nested module-worthy node at its own `W_<id>` module.
func (g *cloneWireGen) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return moduleRef(w, n, typeprint.WireModuleKey)
}

func (g *cloneWireGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

// Meta: user metadata is a type-level brand, and the encoder writes the base alone.
func (g *cloneWireGen) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

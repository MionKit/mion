package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*dataOnlyGen)(nil)

// Format: emitted code never carries a format brand; the params live in the run types cache.
func (g *dataOnlyGen) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g *dataOnlyGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *dataOnlyGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *dataOnlyGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *dataOnlyGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "void", nil
}

func (g *dataOnlyGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *dataOnlyGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *dataOnlyGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *dataOnlyGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *dataOnlyGen) Symbol(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "symbol", nil
}

func (g *dataOnlyGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "bigint", nil
}

func (g *dataOnlyGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *dataOnlyGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *dataOnlyGen) Regexp(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "RegExp", nil
}

// Literal widens a unique symbol to `symbol`: a module type cannot name the declaring const.
func (g *dataOnlyGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return "symbol", nil
	}
	return typeprint.LiteralText(n)
}

func (g *dataOnlyGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *dataOnlyGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

func (g *dataOnlyGen) Array(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.ArrayText(w, n)
}

func (g *dataOnlyGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.promiseText(n)
}

func (g *dataOnlyGen) Class(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, g.shape)
	}
	if text, _, ok, err := g.ctx.nativeClassBase(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}

// shape keeps public data members, guarded ones optional; a template-literal key reads as the string code indexes with.
func (g *dataOnlyGen) shape(n *reflection.RunType) (typeprint.Shape, error) {
	drop := func(member *reflection.RunType) bool { return typeprint.IsNonDataMember(g.ctx.walk, member) }
	shape, err := typeprint.CollectShape(g.ctx.walk, n, drop, true, typeprint.MemberKey)
	shape.SortMembers()
	shape.WidenTemplateKeys()
	return shape, err
}

func (g *dataOnlyGen) ObjectLiteral(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.ObjectText(w, n, g.shape)
}

func (g *dataOnlyGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.DataPropertyText(w, n, n.Readonly)
}

func (g *dataOnlyGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.DataPropertyText(w, n, n.Readonly)
}

// Method: a data shape drops its methods, and a method printed as a type refuses.
func (g *dataOnlyGen) Method(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *dataOnlyGen) MethodSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *dataOnlyGen) CallSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return "", typeprint.Unsupported(n)
}

func (g *dataOnlyGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.IndexSignatureText(w, n, n.Readonly)
}

func (g *dataOnlyGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, n.Readonly)
}

func (g *dataOnlyGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleMemberText(w, n)
}

func (g *dataOnlyGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return withErr(g.ctx.functionTypeText(n))
}

func (g *dataOnlyGen) Parameter(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.parameterText(w, n)
}

func (g *dataOnlyGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.UnionText(w, n, typeprint.IsNonDataArm)
}

// Reference points a nested module-worthy node at its own `T_<id>` module.
func (g *dataOnlyGen) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, typeprint.TypeModuleKey)
}

func (g *dataOnlyGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

// Meta: emitted code never carries user metadata.
func (g *dataOnlyGen) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

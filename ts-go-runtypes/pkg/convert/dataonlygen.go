package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*dataOnlyGen)(nil)

func (g *dataOnlyGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return g.ctx.formatBrand(n)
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

func (g *dataOnlyGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.LiteralText(n)
}

func (g *dataOnlyGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *dataOnlyGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

func (g *dataOnlyGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedArrayText(n)
}

func (g *dataOnlyGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.promiseText(n)
}

func (g *dataOnlyGen) Class(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return g.ctx.classDataText(n)
	}
	if text, ok, err := g.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}

// shape keeps the public data members, guarded ones optional.
func (g *dataOnlyGen) shape(n *reflection.RunType) (objectShape, *Diagnostic) {
	shape, diag := g.ctx.collectShape(n, g.ctx.isNonDataMember, true, g.ctx.memberKey)
	shape.sortMembers()
	return shape, diag
}

func (g *dataOnlyGen) ObjectLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedObjectText(n)
}

func (g *dataOnlyGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.dataPropertyText(w, n, n.Readonly)
}

func (g *dataOnlyGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.dataPropertyText(w, n, n.Readonly)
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
	return g.ctx.indexSignatureText(w, n, n.Readonly)
}

func (g *dataOnlyGen) Tuple(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.tupleText(n, n.Readonly)
}

func (g *dataOnlyGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.tupleMemberText(w, n)
}

func (g *dataOnlyGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return withErr(g.ctx.functionTypeText(n))
}

func (g *dataOnlyGen) Parameter(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.parameterText(w, n)
}

func (g *dataOnlyGen) Union(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.unionText(n, g.ctx.isNonDataArm)
}

// Reference points a nested module-worthy node at its own `T_<id>` module.
func (g *dataOnlyGen) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return moduleRef(w, n, typeprint.TypeModuleKey)
}

func (g *dataOnlyGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

func (g *dataOnlyGen) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return g.ctx.metaText(n, base)
}

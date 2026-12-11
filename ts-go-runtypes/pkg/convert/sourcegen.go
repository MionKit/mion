package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*sourceTypeGen)(nil)

func (g *sourceTypeGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return g.ctx.formatBrand(n)
}

func (g *sourceTypeGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *sourceTypeGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *sourceTypeGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *sourceTypeGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "void", nil
}

func (g *sourceTypeGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *sourceTypeGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *sourceTypeGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *sourceTypeGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *sourceTypeGen) Symbol(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "symbol", nil
}

func (g *sourceTypeGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "bigint", nil
}

func (g *sourceTypeGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *sourceTypeGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *sourceTypeGen) Regexp(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "RegExp", nil
}

func (g *sourceTypeGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.LiteralText(n)
}

func (g *sourceTypeGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *sourceTypeGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	text, diag := g.ctx.enumSpelling(n)
	return text, errOf(diag)
}

func (g *sourceTypeGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedArrayText(n)
}

func (g *sourceTypeGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.promiseText(n)
}

func (g *sourceTypeGen) Class(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if text, ok, err := g.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}

func (g *sourceTypeGen) shape(n *reflection.RunType) (typeprint.Shape, error) {
	return typeprint.CollectShape(g.ctx.walk, n, nil, false, typeprint.MemberKey)
}

func (g *sourceTypeGen) ObjectLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedObjectText(n)
}

func (g *sourceTypeGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedPropertyText(w, n, typeprint.MemberKey)
}

func (g *sourceTypeGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedPropertyText(w, n, typeprint.MemberKey)
}

func (g *sourceTypeGen) Method(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.methodText(w, n, typeprint.MemberKey)
}

func (g *sourceTypeGen) MethodSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.methodText(w, n, typeprint.MemberKey)
}

func (g *sourceTypeGen) CallSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.callSignatureText(w, n)
}

func (g *sourceTypeGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.IndexSignatureText(w, n, n.Readonly)
}

func (g *sourceTypeGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, n.Readonly)
}

func (g *sourceTypeGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleMemberText(w, n)
}

func (g *sourceTypeGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return withErr(g.ctx.functionTypeText(n))
}

func (g *sourceTypeGen) Parameter(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.parameterText(w, n)
}

func (g *sourceTypeGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.UnionText(w, n, nil)
}

// Reference names a node the conversion set declares.
func (g *sourceTypeGen) Reference(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	text, diag, isRef := g.ctx.declRef(n, TargetType)
	return text, isRef, errOf(diag)
}

func (g *sourceTypeGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

func (g *sourceTypeGen) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return g.ctx.metaText(n, base)
}

package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*declGen)(nil)

func (g *declGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return g.ctx.formatBrand(n)
}

func (g *declGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *declGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *declGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *declGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "void", nil
}

func (g *declGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *declGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *declGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *declGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *declGen) Symbol(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "symbol", nil
}

func (g *declGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "bigint", nil
}

func (g *declGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *declGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *declGen) Regexp(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "RegExp", nil
}

func (g *declGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		text, diag := g.ctx.uniqueSymbolText(n)
		return text, errOf(diag)
	}
	return typeprint.LiteralText(n)
}

func (g *declGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *declGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	text, diag := g.ctx.declarations.enumRef(n)
	return text, errOf(diag)
}

func (g *declGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedArrayText(n)
}

func (g *declGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.promiseText(n)
}

func (g *declGen) Class(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		// Its body prints in its own context, so a class closes its own cycles by name.
		return withErr(g.ctx.declarations.classRef(n))
	}
	if text, ok, err := g.ctx.nativeClassText(n); ok {
		return text, err
	}
	if n.ClassRef != nil && n.SubKind == reflection.SubKindNonSerializable {
		return typeprint.TypeArgumentsText(w, g.ctx.declarations.builtinRef(n), n)
	}
	return withErr(g.ctx.classSpelling(n))
}

// shape keeps every member, @nonEnumerable and accessor copies tagged, symbol keys spelled.
func (g *declGen) shape(n *reflection.RunType) (typeprint.Shape, error) {
	shape, err := typeprint.CollectShape(g.ctx.walk, n, nil, true, g.ctx.declMemberKey)
	shape.SortMembers()
	return shape, err
}

func (g *declGen) ObjectLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedObjectText(n)
}

func (g *declGen) Property(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedPropertyText(w, n, g.ctx.declMemberKey)
}

func (g *declGen) PropertySignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedPropertyText(w, n, g.ctx.declMemberKey)
}

func (g *declGen) Method(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.methodText(w, n, g.ctx.declMemberKey)
}

func (g *declGen) MethodSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.methodText(w, n, g.ctx.declMemberKey)
}

func (g *declGen) CallSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.callSignatureText(w, n)
}

func (g *declGen) IndexSignature(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.IndexSignatureText(w, n, n.Readonly)
}

func (g *declGen) Tuple(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleText(w, n, n.Readonly)
}

func (g *declGen) TupleMember(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TupleMemberText(w, n)
}

func (g *declGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return withErr(g.ctx.functionTypeText(n))
}

func (g *declGen) Parameter(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.parameterText(w, n)
}

func (g *declGen) Union(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.UnionText(w, n, nil)
}

// Reference names a recursive shape by its declared alias.
func (g *declGen) Reference(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	text, diag, isAlias := g.ctx.declarations.aliasRef(g.ctx, n)
	return text, isAlias, errOf(diag)
}

func (g *declGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

func (g *declGen) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return g.ctx.metaText(n, base)
}

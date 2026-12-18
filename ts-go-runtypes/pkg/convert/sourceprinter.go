package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Printer = (*sourceTypePrinter)(nil)

func (g *sourceTypePrinter) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return g.ctx.formatBrand(n)
}

// PrintVisitor spells n's kind: one switch over every kind.
func (g *sourceTypePrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return "never", nil
	case reflection.KindAny:
		return "any", nil
	case reflection.KindUnknown:
		return "unknown", nil
	case reflection.KindVoid:
		return "void", nil
	case reflection.KindObject:
		return "object", nil
	case reflection.KindString:
		return "string", nil
	case reflection.KindNumber:
		return "number", nil
	case reflection.KindBoolean:
		return "boolean", nil
	case reflection.KindSymbol:
		return "symbol", nil
	case reflection.KindBigInt:
		return "bigint", nil
	case reflection.KindNull:
		return "null", nil
	case reflection.KindUndefined:
		return "undefined", nil
	case reflection.KindRegexp:
		return "RegExp", nil
	case reflection.KindLiteral:
		return typeprint.LiteralText(n)
	case reflection.KindTemplateLiteral:
		return typeprint.TemplateLiteral(n)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return g.ctx.typedPropertyText(w, n, typeprint.MemberKey)
	case reflection.KindMethod, reflection.KindMethodSignature:
		return g.ctx.methodText(w, n, typeprint.MemberKey)
	case reflection.KindFunction:
		return withErr(g.ctx.functionTypeText(n))
	case reflection.KindParameter:
		return g.ctx.parameterText(w, n)
	case reflection.KindPromise:
		return g.ctx.promiseText(n)
	case reflection.KindClass:
		return g.printClass(n)
	case reflection.KindEnum:
		return withErr(g.ctx.enumSpelling(n))
	case reflection.KindUnion:
		return typeprint.UnionText(w, n, nil)
	case reflection.KindArray:
		return g.ctx.typedArrayText(n)
	case reflection.KindTuple:
		return typeprint.TupleText(w, n, n.Readonly)
	case reflection.KindTupleMember:
		return typeprint.TupleMemberText(w, n)
	case reflection.KindObjectLiteral:
		return g.ctx.typedObjectText(n)
	case reflection.KindIndexSignature:
		return typeprint.IndexSignatureText(w, n, n.Readonly)
	case reflection.KindCallSignature:
		return g.ctx.callSignatureText(w, n)
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}

func (g *sourceTypePrinter) printClass(n *reflection.RunType) (string, error) {
	if text, ok, err := g.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}

func (g *sourceTypePrinter) shape(n *reflection.RunType) (typeprint.Shape, error) {
	return typeprint.CollectShape(g.ctx.walk, n, nil, false, typeprint.MemberKey)
}

// Reference names a node the conversion set declares.
func (g *sourceTypePrinter) Reference(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	text, diag, isRef := g.ctx.declRef(n, TargetType)
	return text, isRef, errOf(diag)
}

func (g *sourceTypePrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

func (g *sourceTypePrinter) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return g.ctx.metaText(n, base)
}

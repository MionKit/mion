package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Printer = (*dataOnlyPrinter)(nil)

// Format: emitted code never carries a format brand; the params live in the run types cache.
func (g *dataOnlyPrinter) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

// PrintVisitor spells n's kind as plain DataOnly<T>: no brand, no metadata.
func (g *dataOnlyPrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
		return g.printLiteral(n)
	case reflection.KindTemplateLiteral:
		return typeprint.TemplateLiteral(n)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return typeprint.DataPropertyText(w, n, n.Readonly)
	case reflection.KindFunction:
		return withErr(g.ctx.functionTypeText(n))
	case reflection.KindParameter:
		return g.ctx.parameterText(w, n)
	case reflection.KindPromise:
		return g.ctx.promiseText(n)
	case reflection.KindClass:
		return g.printClass(w, n)
	case reflection.KindEnum:
		return typeprint.EnumValues(n)
	case reflection.KindUnion:
		return typeprint.UnionText(w, n, typeprint.IsNonDataArm)
	case reflection.KindArray:
		return typeprint.ArrayText(w, n)
	case reflection.KindTuple:
		return typeprint.TupleText(w, n, n.Readonly)
	case reflection.KindTupleMember:
		return typeprint.TupleMemberText(w, n)
	case reflection.KindObjectLiteral:
		return typeprint.ObjectText(w, n, g.shape)
	case reflection.KindIndexSignature:
		return typeprint.IndexSignatureText(w, n, n.Readonly)
	case reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// A data shape drops its methods, and a method printed as a type refuses.
		// The serializer collapses the others before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}

// printLiteral widens a unique symbol to `symbol`: a module type cannot name the declaring const.
func (g *dataOnlyPrinter) printLiteral(n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return "symbol", nil
	}
	return typeprint.LiteralText(n)
}

func (g *dataOnlyPrinter) printClass(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, g.shape)
	}
	if text, _, ok, err := g.ctx.nativeClassBase(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}

// shape keeps public data members, guarded ones optional; a template-literal key reads as the string code indexes with.
func (g *dataOnlyPrinter) shape(n *reflection.RunType) (typeprint.Shape, error) {
	drop := func(member *reflection.RunType) bool { return typeprint.IsNonDataMember(g.ctx.walk, member) }
	shape, err := typeprint.CollectShape(g.ctx.walk, n, drop, true, typeprint.MemberKey)
	shape.SortMembers()
	shape.WidenTemplateKeys()
	return shape, err
}

// Reference points a nested module-worthy node at its own `T_<id>` module.
func (g *dataOnlyPrinter) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, typeprint.TypeModuleKey)
}

func (g *dataOnlyPrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

// Meta: emitted code never carries user metadata.
func (g *dataOnlyPrinter) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

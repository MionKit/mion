package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Printer = (*dataOnlyPrinter)(nil)

// Format: emitted code never carries a format brand; the params live in the run types cache.
func (printer *dataOnlyPrinter) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

// PrintVisitor spells n's kind as plain DataOnly<T>: no brand, no metadata.
//
//mion:visitor TestPrinters_PrintOrRefuseEachKind
func (printer *dataOnlyPrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
		return printer.printLiteral(n)
	case reflection.KindTemplateLiteral:
		return typeprint.TemplateLiteral(n)
	case reflection.KindProperty, reflection.KindPropertySignature:
		return typeprint.DataPropertyText(w, n, n.Readonly)
	case reflection.KindFunction:
		return withErr(printer.ctx.functionTypeText(n))
	case reflection.KindParameter:
		return printer.ctx.parameterText(w, n)
	case reflection.KindPromise:
		return printer.ctx.promiseText(n)
	case reflection.KindClass:
		return printer.printClass(w, n)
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
		return typeprint.ObjectText(w, n, printer.shape)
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
func (printer *dataOnlyPrinter) printLiteral(n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return "symbol", nil
	}
	return typeprint.LiteralText(n)
}

func (printer *dataOnlyPrinter) printClass(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return typeprint.ClassDataText(w, n, printer.shape)
	}
	if text, ok, err := printer.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(printer.ctx.classSpelling(n))
}

// shape keeps public data members, guarded ones optional; a template or formatted key reads as string.
func (printer *dataOnlyPrinter) shape(n *reflection.RunType) (typeprint.Shape, error) {
	drop := func(member *reflection.RunType) bool { return typeprint.IsNonDataMember(printer.ctx.walk, member) }
	shape, err := typeprint.CollectShape(printer.ctx.walk, n, drop, true, typeprint.MemberKey)
	shape.SortMembers()
	shape.WidenCheckedKeys()
	shape.MergeRepeatedKeys()
	return shape, err
}

// Reference points a nested module-worthy node at its own `T_<id>` module.
func (printer *dataOnlyPrinter) Reference(w *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return typeprint.ModuleRef(w, n, constants.TypeRefPrefix)
}

func (printer *dataOnlyPrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", printer.ctx.anonymousCycleDiag()
}

// Meta: emitted code never carries user metadata.
func (printer *dataOnlyPrinter) Meta(_ *typeprint.Walk, _ *reflection.RunType, base string) (string, error) {
	return base, nil
}

package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Printer = (*sourceTypePrinter)(nil)

func (printer *sourceTypePrinter) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	if diag := joinedFormatDiag(n, printer.ctx.decl); diag != nil {
		return "", true, diag
	}
	return printer.ctx.formatBrand(n)
}

//mion:visitor TestPrinters_PrintOrRefuseEachKind
func (printer *sourceTypePrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
		return printer.ctx.typedPropertyText(w, n, typeprint.MemberKey)
	case reflection.KindMethod, reflection.KindMethodSignature:
		return printer.ctx.methodText(w, n, typeprint.MemberKey)
	case reflection.KindFunction:
		return withErr(printer.ctx.functionTypeText(n))
	case reflection.KindParameter:
		return printer.ctx.parameterText(w, n)
	case reflection.KindPromise:
		return printer.ctx.promiseText(n)
	case reflection.KindClass:
		return printer.printClass(n)
	case reflection.KindEnum:
		return withErr(printer.ctx.enumSpelling(n))
	case reflection.KindUnion:
		return typeprint.UnionText(w, n, nil)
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
	case reflection.KindCallSignature:
		return printer.ctx.callSignatureText(w, n)
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", typeprint.Unsupported(n)
	}
	panic("unreachable")
}

func (printer *sourceTypePrinter) printClass(n *reflection.RunType) (string, error) {
	if text, ok, err := printer.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(printer.ctx.classSpelling(n))
}

func (printer *sourceTypePrinter) shape(n *reflection.RunType) (typeprint.Shape, error) {
	return typeprint.CollectShape(printer.ctx.walk, n, nil, false, typeprint.MemberKey)
}

// Reference names a node the conversion set declares.
func (printer *sourceTypePrinter) Reference(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	text, diag, isRef := printer.ctx.declRef(n, TargetType)
	return text, isRef, errOf(diag)
}

func (printer *sourceTypePrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", printer.ctx.anonymousCycleDiag()
}

func (printer *sourceTypePrinter) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return printer.ctx.wrappedText(n, base)
}

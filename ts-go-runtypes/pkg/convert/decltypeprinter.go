package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Printer = (*declTypePrinter)(nil)

func (printer *declTypePrinter) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	brand, known, err := printer.ctx.formatBrand(n)
	if err != nil || !known || n.Kind != reflection.KindTemplateLiteral && n.Kind != reflection.KindLiteral {
		return brand, known, err
	}
	printBase := typeprint.TemplateLiteral
	if n.Kind == reflection.KindLiteral {
		printBase = printer.printLiteral
	}
	base, err := printBase(n)
	// The parentheses keep a `[]` written after it on both.
	return "(" + base + " & " + brand + ")", true, err
}

//mion:visitor TestPrinters_PrintOrRefuseEachKind
func (printer *declTypePrinter) PrintVisitor(w *typeprint.Walk, n *reflection.RunType) (string, error) {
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
		return printer.ctx.typedPropertyText(w, n, printer.ctx.declMemberKey)
	case reflection.KindMethod, reflection.KindMethodSignature:
		return printer.ctx.methodText(w, n, printer.ctx.declMemberKey)
	case reflection.KindFunction:
		return withErr(printer.ctx.functionTypeText(n))
	case reflection.KindParameter:
		return printer.ctx.parameterText(w, n)
	case reflection.KindPromise:
		return printer.ctx.promiseText(n)
	case reflection.KindClass:
		return printer.printClass(w, n)
	case reflection.KindEnum:
		return withErr(printer.ctx.declarations.enumRef(printer.ctx, n))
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

func (printer *declTypePrinter) printLiteral(n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return withErr(printer.ctx.uniqueSymbolText(n))
	}
	return typeprint.LiteralText(n)
}

func (printer *declTypePrinter) printClass(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		// Its body prints in its own context, so a class closes its own cycles by name.
		return withErr(printer.ctx.declarations.classRef(printer.ctx, n))
	}
	if text, ok, err := printer.ctx.nativeClassText(n); ok {
		return text, err
	}
	if n.ClassRef != nil && n.SubKind == reflection.SubKindNonSerializable {
		name, diag := printer.ctx.declarations.builtinRef(printer.ctx, n)
		if diag != nil {
			return "", diag
		}
		return typeprint.TypeArgumentsText(w, name, n)
	}
	return withErr(printer.ctx.classSpelling(n))
}

// shape keeps every member, @nonEnumerable and accessor copies tagged, symbol keys spelled.
func (printer *declTypePrinter) shape(n *reflection.RunType) (typeprint.Shape, error) {
	shape, err := typeprint.CollectShape(printer.ctx.walk, n, nil, true, printer.ctx.declMemberKey)
	shape.SortMembers()
	return shape, err
}

// Reference names a recursive shape by its declared alias.
func (printer *declTypePrinter) Reference(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	text, diag, isAlias := printer.ctx.declarations.aliasRef(printer.ctx, n)
	return text, isAlias, errOf(diag)
}

func (printer *declTypePrinter) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", printer.ctx.anonymousCycleDiag()
}

func (printer *declTypePrinter) Meta(_ *typeprint.Walk, n *reflection.RunType, base string) (string, error) {
	return printer.ctx.wrappedText(n, base)
}

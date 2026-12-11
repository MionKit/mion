package convert

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// withErr hands a diagnostic-returning printer's result to the walk.
func withErr(text string, diag *Diagnostic) (string, error) { return text, errOf(diag) }

// arrayText prints `T[]`, readonly kept; the element takes parens when its text needs them.
func (ctx *printContext) arrayText(n *reflection.RunType) (string, error) {
	item := ctx.walk.Deref(n.Child)
	itemText, err := typeprint.Print(ctx.walk, item)
	if err != nil {
		return "", err
	}
	return typeprint.ReadonlyPrefix(n.Readonly) + typeprint.WrapForSuffix(item, itemText) + "[]", nil
}

// typedArrayText is arrayText in the FormattedArray wrapper when the array carries a structural payload.
func (ctx *printContext) typedArrayText(n *reflection.RunType) (string, error) {
	text, err := ctx.arrayText(n)
	if err != nil {
		return "", err
	}
	return withErr(ctx.collectionSpelling(n, text, "FormattedArray"))
}

// promiseText prints `Promise<T>`.
func (ctx *printContext) promiseText(n *reflection.RunType) (string, error) {
	text, err := typeprint.Print(ctx.walk, n.Child)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Promise<%s>", text), nil
}

// mapEntryTexts prints a Map's key and value type arguments.
func (ctx *printContext) mapEntryTexts(n *reflection.RunType) (string, string, error) {
	arguments := ctx.nativeArguments(n)
	if len(arguments) != 2 {
		return "", "", errOf(unsupportedDiag(n, ctx.decl))
	}
	keyText, err := typeprint.Print(ctx.walk, arguments[0])
	if err != nil {
		return "", "", err
	}
	valueText, err := typeprint.Print(ctx.walk, arguments[1])
	if err != nil {
		return "", "", err
	}
	return keyText, valueText, nil
}

// setItemText prints a Set's item type argument, wrapped for a `[]` suffix when wrap is set.
func (ctx *printContext) setItemText(n *reflection.RunType, wrap bool) (string, error) {
	arguments := ctx.nativeArguments(n)
	if len(arguments) != 1 {
		return "", errOf(unsupportedDiag(n, ctx.decl))
	}
	item := ctx.walk.Deref(arguments[0])
	text, err := typeprint.Print(ctx.walk, item)
	if err != nil || !wrap {
		return text, err
	}
	return typeprint.WrapForSuffix(item, text), nil
}

// nativeClassText spells a native class by its global name for the type outputs; ok is false for any other class.
func (ctx *printContext) nativeClassText(n *reflection.RunType) (text string, ok bool, err error) {
	switch n.SubKind {
	case reflection.SubKindDate:
		return "Date", true, nil
	case reflection.SubKindUrl:
		return "URL", true, nil
	case reflection.SubKindMap:
		keyText, valueText, err := ctx.mapEntryTexts(n)
		if err != nil {
			return "", true, err
		}
		text, err := withErr(ctx.collectionSpelling(n, fmt.Sprintf("Map<%s, %s>", keyText, valueText), "FormattedMap"))
		return text, true, err
	case reflection.SubKindSet:
		itemText, err := ctx.setItemText(n, false)
		if err != nil {
			return "", true, err
		}
		text, err := withErr(ctx.collectionSpelling(n, fmt.Sprintf("Set<%s>", itemText), "FormattedSet"))
		return text, true, err
	}
	if info, ok := reflection.TemporalInfoBySubKind(n.SubKind); ok {
		// The registry's Builtin is the qualified global spelling, in scope whenever the lib is
		// loaded, which the convert-temporal-lib-missing guard already established.
		return info.Builtin, true, nil
	}
	if isRegExpNode(n) {
		return "RegExp", true, nil
	}
	return "", false, nil
}

// classDataText prints a user class instance's data projection: its public data members, structurally.
func (ctx *printContext) classDataText(n *reflection.RunType) (string, error) {
	members, indexes, diag := ctx.objectMembers(n)
	if diag != nil {
		return "", diag
	}
	return withErr(ctx.objectLiteralText(members, indexes))
}

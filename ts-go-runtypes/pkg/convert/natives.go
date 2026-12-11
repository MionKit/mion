package convert

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// withErr hands a diagnostic-returning printer's result to the walk.
func withErr(text string, diag *Diagnostic) (string, error) { return text, errOf(diag) }

// typedArrayText is typeprint.ArrayText in the FormattedArray wrapper when the array carries a structural payload.
func (ctx *printContext) typedArrayText(n *reflection.RunType) (string, error) {
	text, err := typeprint.ArrayText(ctx.walk, n)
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

// nativeClassText spells a native class by its global name for the type outputs; ok is false for any other class.
func (ctx *printContext) nativeClassText(n *reflection.RunType) (text string, ok bool, err error) {
	switch n.SubKind {
	case reflection.SubKindDate:
		return "Date", true, nil
	case reflection.SubKindUrl:
		return "URL", true, nil
	case reflection.SubKindMap:
		keyText, valueText, err := typeprint.MapEntryTexts(ctx.walk, n)
		if err != nil {
			return "", true, err
		}
		text, err := withErr(ctx.collectionSpelling(n, fmt.Sprintf("Map<%s, %s>", keyText, valueText), "FormattedMap"))
		return text, true, err
	case reflection.SubKindSet:
		itemText, err := typeprint.SetItemText(ctx.walk, n, false)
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

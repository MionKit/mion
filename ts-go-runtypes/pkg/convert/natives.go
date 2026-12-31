package convert

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// withErr hands a diagnostic-returning printer's result to the walk.
func withErr(text string, diag *Diagnostic) (string, error) { return text, errOf(diag) }

func (ctx *printContext) promiseText(n *reflection.RunType) (string, error) {
	text, err := typeprint.Print(ctx.walk, n.Child)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Promise<%s>", text), nil
}

// nativeClassText spells a native class by its global name; ok is false for any other class.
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
		return fmt.Sprintf("%sMap<%s, %s>", readonlyClassPrefix(n), keyText, valueText), true, nil
	case reflection.SubKindSet:
		itemText, err := typeprint.SetItemText(ctx.walk, n, false)
		if err != nil {
			return "", true, err
		}
		return fmt.Sprintf("%sSet<%s>", readonlyClassPrefix(n), itemText), true, nil
	}
	if info, ok := reflection.TemporalInfoBySubKind(n.SubKind); ok {
		// Builtin is the qualified global name; the convert-temporal-lib-missing guard already ensured its lib loads.
		return info.Builtin, true, nil
	}
	if isRegExpNode(n) {
		return "RegExp", true, nil
	}
	return "", false, nil
}

// readonlyClassPrefix turns `Map` / `Set` into the read-only lib name the node was written with.
func readonlyClassPrefix(node *reflection.RunType) string {
	if node.Readonly {
		return "Readonly"
	}
	return ""
}

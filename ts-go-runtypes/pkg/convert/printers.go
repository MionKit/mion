package convert

import (
	"errors"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// newPrinterFunc builds a context's output printer: each output passes its own.
type newPrinterFunc func(ctx *printContext) outputPrinter

func newSourceTypePrinter(ctx *printContext) outputPrinter { return &sourceTypePrinter{ctx: ctx} }
func newDeclTypePrinter(ctx *printContext) outputPrinter   { return &declTypePrinter{ctx: ctx} }
func newDataOnlyPrinter(ctx *printContext) outputPrinter   { return &dataOnlyPrinter{ctx: ctx} }

// sourceTypePrinter prints the `mion convert` type target and the builders escape text.
type sourceTypePrinter struct{ ctx *printContext }

// declTypePrinter prints api-types declarations.
type declTypePrinter struct{ ctx *printContext }

// dataOnlyPrinter prints the DataOnly<T> projection of the `T_<id>` modules.
type dataOnlyPrinter struct{ ctx *printContext }

// diagOf turns a walk error into the context's diagnostic.
func (ctx *printContext) diagOf(err error) *Diagnostic {
	if err == nil {
		return nil
	}
	var diag *Diagnostic
	if errors.As(err, &diag) {
		return diag
	}
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl), Message: err.Error()}
}

// errOf hands a diagnostic to the walk as an error, nil staying nil.
func errOf(diag *Diagnostic) error {
	if diag == nil {
		return nil
	}
	return diag
}

// metaText restores the `base & {…}` user-metadata intersection TypeMeta collapsed; re-resolving collapses it back.
// A union base binds looser than `&`, and an arrow base would swallow the intersection into its return type.
func (ctx *printContext) metaText(node *reflection.RunType, base string) (string, error) {
	if len(node.TypeMeta) == 0 {
		return base, nil
	}
	if node.Kind == reflection.KindUnion || node.Kind == reflection.KindFunction {
		base = "(" + base + ")"
	}
	parts := []string{base}
	for _, metaRef := range node.TypeMeta {
		meta := ctx.walk.Deref(metaRef)
		if meta == nil {
			return "", unsupportedDiag(node, ctx.decl)
		}
		metaText, err := typeprint.Print(ctx.walk, meta)
		if err != nil {
			return "", err
		}
		parts = append(parts, metaText)
	}
	return strings.Join(parts, " & "), nil
}

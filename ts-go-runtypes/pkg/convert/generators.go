package convert

import (
	"errors"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// generator picks the output's generator from the context's flags.
func (ctx *printContext) generator() outputGen {
	switch {
	case ctx.flags&flagsJsonWire != 0:
		return &cloneWireGen{ctx: ctx}
	case ctx.flags&flagsDataOnly != 0:
		return &dataOnlyGen{ctx: ctx}
	case ctx.flags&flagsDeclareNamedTypes != 0:
		return &declGen{ctx: ctx}
	}
	return &sourceTypeGen{ctx: ctx}
}

// sourceTypeGen prints the `mion convert` type target and the builders escape text.
type sourceTypeGen struct{ ctx *printContext }

// declGen prints api-types declarations.
type declGen struct{ ctx *printContext }

// dataOnlyGen prints the DataOnly<T> projection of the `T_<id>` modules.
type dataOnlyGen struct{ ctx *printContext }

// cloneWireGen prints the clone JSON wire form of the `W_<id>` modules.
type cloneWireGen struct{ ctx *printContext }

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

// metaText restores the collapsed `base & {…}` intersection TypeMeta holds: the open user-metadata
// objects. Re-resolving collapses it back. A union base binds looser than `&`, and an arrow base
// would swallow the intersection into its return type.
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

// moduleRef points a nested module-worthy node at its own module through key; the root prints in place.
func moduleRef(w *typeprint.Walk, node *reflection.RunType, key func(id string) string) (string, bool, error) {
	if w.Depth() > 0 && typeprint.ModuleWorthy(node) {
		return typeprint.DeclRef(key(node.ID)), true, nil
	}
	return "", false, nil
}

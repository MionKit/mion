package convert

import (
	"errors"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// generator picks the output's generator from the context's flags.
func (ctx *printContext) generator() typeprint.Generator {
	legacy := legacyGen{ctx: ctx}
	switch {
	case ctx.flags&flagsJsonWire != 0:
		return &cloneWireGen{legacy}
	case ctx.flags&flagsDataOnly != 0:
		return &dataOnlyGen{legacy}
	case ctx.flags&flagsDeclareNamedTypes != 0:
		return &declGen{legacy}
	}
	return &sourceTypeGen{legacy}
}

// sourceTypeGen prints the `mion convert` type target and the builders escape text.
type sourceTypeGen struct{ legacyGen }

// declGen prints api-types declarations.
type declGen struct{ legacyGen }

// dataOnlyGen prints the DataOnly<T> projection of the `T_<id>` modules.
type dataOnlyGen struct{ legacyGen }

// cloneWireGen prints the clone JSON wire form of the `W_<id>` modules.
type cloneWireGen struct{ legacyGen }

// legacyGen routes every kind through the flagged switch while the outputs move to their own generators.
type legacyGen struct{ ctx *printContext }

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

func (g legacyGen) Reference(w *typeprint.Walk, node *reflection.RunType) (string, bool, error) {
	ctx := g.ctx
	if refText, refDiag, isRef := ctx.declRef(node, TargetType); isRef {
		return refText, true, errOf(refDiag)
	}
	if ctx.flags&flagsReferenceChildren != 0 && w.Depth() > 0 && typeprint.ModuleWorthy(node) {
		if ctx.flags&flagsJsonWire != 0 {
			return typeprint.DeclRef(typeprint.WireModuleKey(node.ID)), true, nil
		}
		return typeprint.DeclRef(typeprint.TypeModuleKey(node.ID)), true, nil
	}
	if ctx.flags&flagsDeclareNamedTypes != 0 {
		if aliasText, aliasDiag, isAlias := ctx.declarations.aliasRef(ctx, node); isAlias {
			return aliasText, true, errOf(aliasDiag)
		}
	}
	return "", false, nil
}

func (g legacyGen) BackEdge(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "", g.ctx.anonymousCycleDiag()
}

func (g legacyGen) Format(_ *typeprint.Walk, _ *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g legacyGen) Meta(_ *typeprint.Walk, node *reflection.RunType, base string) (string, error) {
	ctx := g.ctx
	if len(node.TypeMeta) == 0 || ctx.flags&flagsJsonWire != 0 {
		return base, nil
	}
	// TypeMeta holds the open user-metadata objects a collapsed `base & {…}` intersection carried.
	// The type target restores the intersection spelling, and re-resolving collapses it back.
	// A union base binds looser than `&`, and an arrow base would swallow the intersection into its
	// return type.
	if node.Kind == reflection.KindUnion || node.Kind == reflection.KindFunction {
		base = "(" + base + ")"
	}
	parts := []string{base}
	for _, metaRef := range node.TypeMeta {
		meta := ctx.walk.Deref(metaRef)
		if meta == nil {
			return "", unsupportedDiag(node, ctx.decl)
		}
		metaText, metaDiag := ctx.typeExpr(meta)
		if metaDiag != nil {
			return "", metaDiag
		}
		parts = append(parts, metaText)
	}
	return strings.Join(parts, " & "), nil
}

func (g legacyGen) core(node *reflection.RunType) (string, error) {
	text, diag := g.ctx.typeExprCore(node)
	return text, errOf(diag)
}

func (g legacyGen) Never(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Any(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Unknown(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Void(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Object(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) String(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Number(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Boolean(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Symbol(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) BigInt(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Null(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Undefined(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Regexp(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Property(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Method(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Function(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Parameter(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) Class(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Union(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) Tuple(_ *typeprint.Walk, n *reflection.RunType) (string, error) { return g.core(n) }

func (g legacyGen) TupleMember(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) ObjectLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) IndexSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) PropertySignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) MethodSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

func (g legacyGen) CallSignature(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.core(n)
}

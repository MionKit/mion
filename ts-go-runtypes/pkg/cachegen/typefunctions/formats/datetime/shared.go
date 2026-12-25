package datetime

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// pureFnAlias is formats.PureFnAlias, for the date/time emitters that pick their pure fn from a format layout.
func pureFnAlias(ctx formats.EmitContext, id string) *codenode.Node {
	return formats.PureFnAlias(ctx, id)
}

func layoutValidate(ctx formats.EmitContext, params map[string]any, fnID string, v *codenode.Accessor, kind boundKind, layout string) *codenode.Node {
	checks := codenode.List{Separator: " && "}
	checks.Add(codenode.Atom(pureFnAlias(ctx, fnID), "(", v, ")"))
	boundValidateChecks(&checks, ctx, params, v, kind, layout)
	return checks.Done()
}

// layoutErrors is the errors twin of layoutValidate.
func layoutErrors(ctx formats.EmitContext, params map[string]any, fnID string, v *codenode.Accessor, path *codenode.Node, errorsArr, fmtName string, kind boundKind, layout string) *codenode.Node {
	statements := codenode.Statements{}
	statements.Add("if (", codenode.Not(codenode.Atom(pureFnAlias(ctx, fnID), "(", v, ")")), ") ",
		formats.FormatErrCall(ctx, path, errorsArr, "string", fmtName, "format", strconv.Quote(layout)))
	boundTypeErrorChecks(&statements, ctx, params, valueKeyExpr(ctx, v, kind, layout, nil), path, errorsArr, fmtName, kind, layout)
	return statements.Done()
}

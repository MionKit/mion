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

// layoutValidate ANDs the layout pure fn over vλl with its bounds.
func layoutValidate(ctx formats.EmitContext, params map[string]any, fnID, vλl string, kind boundKind, layout string) *codenode.Node {
	checks := codenode.List{Separator: " && "}
	checks.Item("", pureFnAlias(ctx, fnID), "("+vλl+")")
	boundValidateChecks(&checks, ctx, params, vλl, kind, layout)
	return checks.Done()
}

// layoutErrors is the errors twin of layoutValidate; fmtName tags every error.
func layoutErrors(ctx formats.EmitContext, params map[string]any, fnID, vλl, pathExpr, errorsArr, fmtName string, kind boundKind, layout string) *codenode.Node {
	statements := codenode.List{Separator: ";"}
	statements.Item("if (!(", pureFnAlias(ctx, fnID), "("+vλl+"))) "+
		formats.FormatErrCall(pathExpr, errorsArr, "string", fmtName, "format", strconv.Quote(layout)))
	boundTypeErrorChecks(&statements, ctx, params, vλl, pathExpr, errorsArr, fmtName, kind, layout)
	return statements.Done()
}

package convert

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// SourceText prints node through the `mion convert` printer for target (type or builders), outside any file, for
// the per-kind tables.
func SourceText(node *reflection.RunType, target Target) (string, error) {
	names := &nameTable{RT: "RT", TF: "TF", TFT: "TFT", InferType: "InferType", GetRunType: "getRunType", TypeFormat: "TypeFormat", taken: map[string]bool{}}
	ctx := (&printContext{names: names, opts: Options{Target: target}, decl: printedDeclLabel}).
		startWalk(newSourceTypePrinter, func(string) *reflection.RunType { return nil }, node.ID)
	print := ctx.typeExpr
	if target == TargetBuilders {
		print = ctx.builderExpr
	}
	text, diag := print(node)
	if diag != nil {
		return "", diag
	}
	return text, nil
}

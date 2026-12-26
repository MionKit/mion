package convert

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// SourceTypeText prints node through the `mion convert` type printer, outside any file, for the per-kind table.
func SourceTypeText(node *reflection.RunType) (string, error) {
	names := &nameTable{RT: "RT", TF: "TF", TFT: "TFT", InferType: "InferType", GetRunType: "getRunType", TypeFormat: "TypeFormat", taken: map[string]bool{}}
	ctx := (&printContext{names: names, opts: Options{Target: TargetType}, decl: printedDeclLabel}).
		startWalk(newSourceTypePrinter, func(string) *reflection.RunType { return nil }, node.ID)
	text, diag := ctx.typeExpr(node)
	if diag != nil {
		return "", diag
	}
	return text, nil
}

// SourceBuilderText prints node through the value-first builders printer, outside any file, for the per-kind table.
func SourceBuilderText(node *reflection.RunType) (string, error) {
	names := &nameTable{RT: "RT", TF: "TF", TFT: "TFT", InferType: "InferType", GetRunType: "getRunType", TypeFormat: "TypeFormat", taken: map[string]bool{}}
	ctx := (&printContext{names: names, opts: Options{Target: TargetBuilders}, decl: printedDeclLabel}).
		startWalk(newSourceTypePrinter, func(string) *reflection.RunType { return nil }, node.ID)
	text, diag := ctx.builderExpr(node)
	if diag != nil {
		return "", diag
	}
	return text, nil
}

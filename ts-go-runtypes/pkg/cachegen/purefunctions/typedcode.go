package purefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/tsannotate"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// createPureFnTS ships the author's typed text when there is one, the factory's first parameter being RTUtils by contract.
// The author's types already check (an implicit any is typed `any` in typedtext.go), so only `_` prefixes go in.
// names takes the type it writes.
func createPureFnTS(code, typedCode string, paramNames []string, names *codenode.NameList) string {
	if typedCode == "" {
		return tsannotate.Function(createPureFnJS(code, paramNames))
	}
	params := append([]string(nil), paramNames...)
	if len(params) > 0 {
		params[0] += ": " + names.Spell(codenode.RTUtils)
	}
	return tsannotate.TypedFunction(createPureFnJS(typedCode, params))
}

// ambientNames are the free names a typed module must declare for code's `typeof` checks; none outside emitMode ts.
func ambientNames(code string, emitMode constants.EmitMode) []string {
	if !emitMode.EmitsTypes() {
		return nil
	}
	return tsannotate.TypeofOnlyNames("function(){" + code + "}")
}

package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

const (
	userLiteral = "a  b;;c"
	dateName    = "first  name;;x"
	bigName     = "big  n;;y"
	fmtName     = "fmt  s;;z"
)

var (
	userPropNames   = []string{dateName, bigName, fmtName}
	everyUserString = []string{userLiteral, dateName, bigName, fmtName}
)

// userStringRows lists the user strings each family's output must hold as written.
var userStringRows = map[string][]string{
	"validate":                  everyUserString,
	"validateStrict":            everyUserString,
	"validateUnionKeys":         everyUserString,
	"validationErrors":          everyUserString,
	"validationErrorsStrict":    everyUserString,
	"validationErrorsUnionKeys": everyUserString,
	"parseClone":                everyUserString,
	"parseCloneStrict":          everyUserString,
	"parseCloneUnionKeys":       everyUserString,
	"parseMutate":               everyUserString,
	"parseMutateStrict":         everyUserString,
	"parseMutateUnionKeys":      everyUserString,
	"parseCompact":              everyUserString,
	"parseCompactUnionKeys":     everyUserString,
	"jsonSchema":                everyUserString,
	"prepareForJsonMutate":      {bigName},
	"restoreFromJsonMutate":     {dateName, bigName},
	"prepareForJsonClone":       userPropNames,
	"restoreFromJsonClone":      userPropNames,
	"compactForJson":            userPropNames,
	"compactFromJson":           userPropNames,
	"removeUnknownKeys":         userPropNames,
	"removeUnknownKeysShared":   userPropNames,
	"removeUnknownKeysRefuse":   userPropNames,
	"formatTransform":           {fmtName},
	"classSerializerReg":        nil, // names a registered class only, never a type's strings
}

// userStringDumps is a literal root and an object root whose props hold a Date, a bigint and a lowercased string.
func userStringDumps() []protocol.Dump {
	fmtString := &reflection.RunType{ID: "us_fmt", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{
		Name: "stringFormat", Params: map[string]any{"transform": map[string]any{"lowercase": true}}}}
	children := []*reflection.RunType{
		{ID: "us_date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "us_big", Kind: reflection.KindBigInt},
		fmtString,
	}
	nodes := append([]*reflection.RunType{}, children...)
	var props []*reflection.RunType
	for i, name := range userPropNames {
		id := "us_p" + string(rune('0'+i))
		nodes = append(nodes, &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, Child: makeRef(children[i].ID)})
		props = append(props, makeRef(id))
	}
	nodes = append(nodes, &reflection.RunType{ID: "us_obj", Kind: reflection.KindObjectLiteral, Children: props})
	return []protocol.Dump{
		{RunTypes: []*reflection.RunType{{ID: "us_lit", Kind: reflection.KindLiteral, Literal: userLiteral}}},
		{RunTypes: nodes},
	}
}

// stringLiteralValues reads every entry argument with the TypeScript parser and returns the value of every string literal.
func stringLiteralValues(t *testing.T, graph entrymodules.Graph) []string {
	t.Helper()
	const path = "/user_strings.ts"
	var values []string
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindStringLiteral || node.Kind == ast.KindNoSubstitutionTemplateLiteral {
			values = append(values, node.Text())
		}
		node.ForEachChild(visit)
		return false
	}
	for _, entry := range graph {
		for _, arg := range entry.Args {
			if arg == "" {
				continue
			}
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, "("+arg+")", core.ScriptKindTS)
			if sourceFile == nil || len(sourceFile.Diagnostics()) > 0 {
				t.Fatalf("entry argument does not parse:\n%s", arg)
			}
			sourceFile.AsNode().ForEachChild(visit)
		}
	}
	return values
}

// TestUserStrings_KeptAsWrittenEveryFamily: a literal and property names holding two spaces or `;;` in a row come out
// exactly as written, in every family, plain and typed, default and scriptc profile.
func TestUserStrings_KeptAsWrittenEveryFamily(t *testing.T) {
	for _, spec := range Families {
		if _, ok := userStringRows[spec.Key]; !ok {
			t.Errorf("family %q has no user-strings row", spec.Key)
		}
	}
	for key := range userStringRows {
		if _, ok := familiesByKey[key]; !ok {
			t.Errorf("user-strings row %q names no family", key)
		}
	}
	modes := []struct {
		name string
		opts RenderOpts
	}{
		{"plain", RenderOpts{EmitMode: constants.EmitFunctions}},
		{"typed", RenderOpts{EmitMode: constants.EmitTS, Profile: target.TypedOutput()}},
		{"scriptc", RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile(), FixedTuples: true}},
	}
	dumps := userStringDumps()
	for _, spec := range Families {
		for _, mode := range modes {
			var values []string
			for _, dump := range dumps {
				values = append(values, stringLiteralValues(t, spec.Collect(dump, mode.opts, nil))...)
			}
			for _, want := range everyUserString {
				squeezed := strings.ReplaceAll(strings.ReplaceAll(want, "  ", " "), ";;", ";")
				found := false
				for _, value := range values {
					found = found || strings.Contains(value, want)
					if strings.Contains(value, squeezed) {
						t.Errorf("[%s %s] a string literal holds the squeezed %q: %q", spec.Key, mode.name, squeezed, value)
					}
				}
				if !found && slices.Contains(userStringRows[spec.Key], want) {
					t.Errorf("[%s %s] no string literal holds %q as written; literals: %q", spec.Key, mode.name, want, values)
				}
			}
		}
	}
}

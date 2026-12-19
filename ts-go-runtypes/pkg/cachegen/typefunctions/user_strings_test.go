package typefunctions

import (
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

// userStringRow says which root's strings a family's output carries.
type userStringRow struct {
	literal, object bool
	why             string // set when the family shows neither root's strings
}

var userStringRows = map[string]userStringRow{
	"validate":                  {literal: true, object: true},
	"validateStrict":            {literal: true, object: true},
	"validateUnionKeys":         {literal: true, object: true},
	"validationErrors":          {literal: true, object: true},
	"validationErrorsStrict":    {literal: true, object: true},
	"validationErrorsUnionKeys": {literal: true, object: true},
	"parseClone":                {literal: true, object: true},
	"parseCloneStrict":          {literal: true, object: true},
	"parseCloneUnionKeys":       {literal: true, object: true},
	"parseMutate":               {literal: true, object: true},
	"parseMutateStrict":         {literal: true, object: true},
	"parseMutateUnionKeys":      {literal: true, object: true},
	"parseCompact":              {literal: true, object: true},
	"parseCompactUnionKeys":     {literal: true, object: true},
	"prepareForJsonMutate":      {object: true},
	"prepareForJsonClone":       {object: true},
	"restoreFromJsonMutate":     {object: true},
	"restoreFromJsonClone":      {object: true},
	"compactForJson":            {object: true},
	"compactFromJson":           {object: true},
	"removeUnknownKeys":         {object: true},
	"removeUnknownKeysShared":   {object: true},
	"removeUnknownKeysRefuse":   {object: true},
	"formatTransform":           {object: true},
	"jsonSchema":                {literal: true, object: true},
	"classSerializerReg":        {why: "names a registered class only, never a type's strings"},
}

const userLiteral = "a  b;;c"

var userPropNames = []string{"first  name;;x", "big  n;;y", "fmt  s;;z"}

func userStringDumps() map[string]protocol.Dump {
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
	return map[string]protocol.Dump{
		"literal": {RunTypes: []*reflection.RunType{{ID: "us_lit", Kind: reflection.KindLiteral, Literal: userLiteral}}},
		"object":  {RunTypes: nodes},
	}
}

// squeezed is a user string as the removed cleanup left it: space and `;` runs cut to one.
func squeezed(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "  ", " "), ";;", ";")
}

// stringLiteralValues reads every entry argument with the TypeScript parser and returns the value of every string literal.
func stringLiteralValues(t *testing.T, graph entrymodules.Graph) []string {
	t.Helper()
	var values []string
	for _, entry := range graph {
		for _, arg := range entry.Args {
			if arg != "" {
				values = append(values, argStringLiterals(t, arg)...)
			}
		}
	}
	return values
}

func argStringLiterals(t *testing.T, arg string) []string {
	t.Helper()
	const path = "/user_strings.ts"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, "("+arg+")", core.ScriptKindTS)
	if sourceFile == nil || len(sourceFile.Diagnostics()) > 0 {
		t.Fatalf("entry argument does not parse:\n%s", arg)
	}
	var values []string
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindStringLiteral || node.Kind == ast.KindNoSubstitutionTemplateLiteral {
			values = append(values, node.Text())
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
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
	expected := map[string][]string{"literal": {userLiteral}, "object": userPropNames}
	for _, spec := range Families {
		row := userStringRows[spec.Key]
		shows := map[string]bool{"literal": row.literal, "object": row.object}
		for rootName, dump := range userStringDumps() {
			for _, mode := range modes {
				values := stringLiteralValues(t, spec.Collect(dump, mode.opts, nil))
				for _, want := range expected[rootName] {
					for _, value := range values {
						if strings.Contains(value, squeezed(want)) {
							t.Errorf("[%s %s %s] a string literal holds the squeezed %q: %q", spec.Key, rootName, mode.name, squeezed(want), value)
						}
					}
				}
				if shows[rootName] && !holdsAny(values, expected[rootName]) {
					t.Errorf("[%s %s %s] no string literal holds a %s string as written; literals: %q", spec.Key, rootName, mode.name, rootName, values)
				}
			}
		}
	}
}

func holdsAny(values, wanted []string) bool {
	for _, value := range values {
		for _, want := range wanted {
			if strings.Contains(value, want) {
				return true
			}
		}
	}
	return false
}

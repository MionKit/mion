package typefunctions

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/scanner"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The MustValidateJson contract (reflection/must_validate_json.go): a JSON
// decoder converts only the exact wire form and leaves anything else for
// validate. Two directions, both over the rendered restoreFromJsonMutate and
// compactFromJson bodies:
//
//   - every kind the table flags renders a guard on the SAME variable before
//     every constructor call it makes;
//   - every constructor call any kind renders belongs to a flagged kind, so a
//     new transforming arm cannot ship without joining the table.
//
// The JS side runs the same predicate over every emitted decoder body as the
// GC-GUARD generated-code oracle (hand-written corpus + the secgen fuzz lane).

var jsonDecodeFamilies = []string{
	"restoreFromJsonMutate", "compactFromJson", "restoreFromJsonClone",
	"parseClone", "parseCloneStrict", "parseCloneUnionKeys",
	"parseMutate", "parseMutateStrict", "parseMutateUnionKeys",
	"parseCompact", "parseCompactUnionKeys",
}

// wireTransform is one conversion of a wire value, or the unwrap `x = x[1]` of a union envelope.
type wireTransform struct {
	text      string
	isGuarded bool
}

// wireTransforms counts a guard for what follows it in its own function.
func wireTransforms(module string) []wireTransform {
	file := parsePrint(module, core.ScriptKindTS)
	var transforms []wireTransform
	guarded := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if value := transformedValue(node); value != "" {
			text := scanner.GetSourceTextOfNodeFromSourceFile(file, node, false)
			transforms = append(transforms, wireTransform{text: text, isGuarded: guarded[value]})
		}
		if ast.IsFunctionLike(node) {
			outer := guarded
			guarded = maps.Clone(outer)
			node.ForEachChild(visit)
			guarded = outer
			return false
		}
		node.ForEachChild(visit)
		if value := guardedValue(node); value != "" {
			guarded[value] = true
		}
		return false
	}
	file.AsNode().ForEachChild(visit)
	return transforms
}

// transformedValue is the wire value node converts, "" for any other node.
func transformedValue(node *ast.Node) string {
	switch node.Kind {
	case ast.KindBinaryExpression:
		// A tuple member read is `const x1 = x[1]`, no assignment.
		assignment := node.AsBinaryExpression()
		value := valuePath(assignment.Left)
		if assignment.OperatorToken.Kind == ast.KindEqualsToken && value != "" && valuePath(assignment.Right) == value+"[1]" {
			return value
		}
	case ast.KindNewExpression:
		switch valuePath(node.Expression()) {
		case "Date", "URL", "Map", "Set":
			return onlyArgument(node)
		}
	case ast.KindCallExpression:
		callee := valuePath(node.Expression())
		if callee == "BigInt" || strings.HasPrefix(callee, "Temporal.") && strings.HasSuffix(callee, ".from") {
			return onlyArgument(node)
		}
		if callee == "Symbol" && len(node.Arguments()) == 1 && ast.IsCallExpression(node.Arguments()[0]) {
			value, isPart := strings.CutSuffix(valuePath(node.Arguments()[0].Expression()), ".substring")
			if isPart {
				return value
			}
		}
	}
	return ""
}

func onlyArgument(call *ast.Node) string {
	arguments := call.Arguments()
	if len(arguments) != 1 {
		return ""
	}
	// A date text: `new Date(hasOffset?v:v+'Z')`.
	if ast.IsConditionalExpression(arguments[0]) {
		return valuePath(arguments[0].AsConditionalExpression().WhenTrue)
	}
	return valuePath(arguments[0])
}

// guardedValue is the value whose wire shape node checks.
func guardedValue(node *ast.Node) string {
	switch node.Kind {
	case ast.KindBinaryExpression:
		comparison := node.AsBinaryExpression()
		operator := comparison.OperatorToken.Kind
		if (operator == ast.KindEqualsEqualsEqualsToken || operator == ast.KindExclamationEqualsEqualsToken) && ast.IsTypeOfExpression(comparison.Left) {
			return valuePath(comparison.Left.Expression())
		}
	case ast.KindCallExpression:
		callee := valuePath(node.Expression())
		if callee == "Array.isArray" || strings.HasSuffix(callee, ".test") {
			return onlyArgument(node)
		}
	}
	return ""
}

// valuePath spells a name and the members read off it, casts aside; "" for any other expression.
func valuePath(node *ast.Node) string {
	node = ast.SkipOuterExpressions(node, ast.OEKParentheses|ast.OEKAssertions)
	switch node.Kind {
	case ast.KindIdentifier:
		return node.Text()
	case ast.KindPropertyAccessExpression:
		if owner := valuePath(node.Expression()); owner != "" {
			return owner + "." + node.Name().Text()
		}
	case ast.KindElementAccessExpression:
		key := node.AsElementAccessExpression().ArgumentExpression
		owner := valuePath(node.Expression())
		if owner == "" {
			return ""
		}
		if ast.IsStringLiteralLike(key) {
			return owner + "[" + strconv.Quote(key.Text()) + "]"
		}
		if key.Kind == ast.KindNumericLiteral || key.Kind == ast.KindIdentifier {
			return owner + "[" + key.Text() + "]"
		}
	}
	return ""
}

func unguardedCalls(module string) []string {
	var unguarded []string
	for _, transform := range wireTransforms(module) {
		if !transform.isGuarded {
			unguarded = append(unguarded, transform.text)
		}
	}
	return unguarded
}

func TestWireTransforms_ReadsTheProgramNotItsSpacing(t *testing.T) {
	for _, row := range []struct {
		body      string
		found     int
		unguarded []string
	}{
		{"v = new Date( v )", 1, []string{"new Date( v )"}},
		{"v=new Date(v)", 1, []string{"new Date(v)"}},
		{"v=new Date(v.endsWith('Z')||!r.test(v)?v:v+'Z')", 1, []string{"new Date(v.endsWith('Z')||!r.test(v)?v:v+'Z')"}},
		{"v=typeof v==='string'?new Date(v.endsWith('Z')||!r.test(v)?v:v+'Z'):v", 1, nil},
		{"v = typeof v === 'string' ? new Date(v) : v", 1, nil},
		{"v=typeof v==='string'?new Date(v):v", 1, nil},
		{"if(typeof v!=='string')throw 1;return BigInt(v as string)", 1, nil},
		{"if(typeof v==='string')v.a=BigInt(v.a)", 1, []string{"BigInt(v.a)"}},
		{"if(Array.isArray(v)&&v.length===2){v=v[1]}", 1, nil},
		{"v=v[1];", 1, []string{"v=v[1]"}},
		{"v=v[1]", 1, []string{"v=v[1]"}},
		{"const v1 = v[1];w = v[1]", 0, nil},
		{"if(re0.test(v))v=Temporal.PlainDate.from(v)", 1, nil},
		{"return new Set(v)", 1, []string{"new Set(v)"}},
		{"return new Map(v.map(f))", 0, nil},
		{"return Symbol(v.substring(7))", 1, []string{"Symbol(v.substring(7))"}},
	} {
		// A check in one function says nothing of the same name in the next.
		module := "function other(v){return typeof v==='string'}function f(v){" + row.body + "}"
		if found := len(wireTransforms(module)); found != row.found {
			t.Errorf("%s: %d conversions, want %d", row.body, found, row.found)
		}
		if got := unguardedCalls(module); !slices.Equal(got, row.unguarded) {
			t.Errorf("%s: unguarded %q, want %q", row.body, got, row.unguarded)
		}
	}
}

func mkTemporal(subKind reflection.ReflectionSubKind) *reflection.RunType {
	return &reflection.RunType{ID: "tmp", Kind: reflection.KindClass, SubKind: subKind}
}

func mkIterable(subKind reflection.ReflectionSubKind, item *reflection.RunType) protocol.Dump {
	col := &reflection.RunType{ID: "col", Kind: reflection.KindClass, SubKind: subKind, Children: []*reflection.RunType{makeRef(item.ID)}}
	return protocol.Dump{RunTypes: []*reflection.RunType{item, col}}
}

// flaggedDumps: one dump per kind MustValidateJson flags, keyed by the root id.
func flaggedDumps() map[string]protocol.Dump {
	dumps := map[string]protocol.Dump{
		"big":  {RunTypes: []*reflection.RunType{{ID: "big", Kind: reflection.KindBigInt}}},
		"dat":  {RunTypes: []*reflection.RunType{mkDate()}},
		"url":  {RunTypes: []*reflection.RunType{{ID: "url", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl}}},
		"lbig": {RunTypes: []*reflection.RunType{{ID: "lbig", Kind: reflection.KindLiteral, Literal: "12", Flags: []string{"bigint"}}}},
		"col":  mkIterable(reflection.SubKindSet, mkStr()),
	}
	mapDump := mkIterable(reflection.SubKindMap, mkStr())
	mapDump.RunTypes[1].ID = "map"
	mapDump.RunTypes[1].Children = []*reflection.RunType{makeRef("str"), makeRef("str")}
	dumps["map"] = mapDump
	for _, info := range reflection.OrderableTemporalInfos() {
		tmp := mkTemporal(info.SubKind)
		tmp.ID = "tmp" + info.Name
		dumps[tmp.ID] = protocol.Dump{RunTypes: []*reflection.RunType{tmp}}
	}
	union := unionDump(mkDate(), mkStr())
	dumps["uni"] = union
	return dumps
}

// symbolLiteralDump is the shape the resolver emits for `typeof sym` where `const sym = Symbol('x')`.
func symbolLiteralDump() protocol.Dump {
	return protocol.Dump{RunTypes: []*reflection.RunType{
		{ID: "lsym", Kind: reflection.KindLiteral, Literal: map[string]any{"symbol": "x"}, Flags: []string{"symbol"}},
	}}
}

func TestMustValidateJson_FlagsEveryTransformingKind(t *testing.T) {
	for id, dump := range flaggedDumps() {
		root := dump.RunTypes[len(dump.RunTypes)-1]
		if !reflection.MustValidateJson(root) {
			t.Errorf("%s: MustValidateJson must flag kind %v subKind %v", id, root.Kind, root.SubKind)
		}
	}
	for _, plain := range []*reflection.RunType{mkStr(), {ID: "num", Kind: reflection.KindNumber}, {ID: "obj", Kind: reflection.KindObjectLiteral}} {
		if reflection.MustValidateJson(plain) {
			t.Errorf("%s: a kind that never converts a wire value must not be flagged", plain.ID)
		}
	}
}

func renderTypedWireModule(t *testing.T, dump protocol.Dump, opName string) string {
	t.Helper()
	root := dump.RunTypes[len(dump.RunTypes)-1]
	op, ok := operations.ByName(opName)
	if !ok {
		t.Fatalf("unknown operation %q", opName)
	}
	opts := []string{constants.TypedInputOption}
	dump.Sites = []protocol.Site{{
		File: "test.ts",
		ID:   root.ID,
		Demand: []protocol.SiteDemand{{
			FamilyTag:     op.FamilyTag,
			VariantSuffix: constants.ValidateVariantSuffix(opts),
			Options:       opts,
		}},
	}}
	return joinEntries(t, FamilyByKey(opName).Collect(dump, RenderOpts{EmitMode: "ts"}, nil))
}

var typedWireDecodeFamilies = []string{
	"restoreFromJsonClone",
	"compactFromJson",
	"parseClone",
	"parseCloneStrict",
	"parseCloneUnionKeys",
	"parseCompact",
	"parseCompactUnionKeys",
}

func TestMustValidateJson_EveryFlaggedArmIsGuarded(t *testing.T) {
	for id, dump := range flaggedDumps() {
		if len(wireTransforms(renderModule(t, dump, "restoreFromJsonMutate"))) == 0 {
			t.Errorf("%s: the check finds no conversion to look at", id)
		}
		for _, fam := range jsonDecodeFamilies {
			body := renderModule(t, dump, fam)
			if bad := unguardedCalls(body); len(bad) > 0 {
				t.Errorf("[%s %s] a transform runs on an unchecked wire value: %v\n%s", fam, id, bad, body)
			}
		}
		for _, fam := range typedWireDecodeFamilies {
			body := renderTypedWireModule(t, dump, fam)
			if bad := unguardedCalls(body); len(bad) > 0 {
				t.Errorf("[%s+typedInput %s] a transform runs on an unchecked wire value: %v\n%s", fam, id, bad, body)
			}
		}
	}
}

func TestMustValidateJson_ATransformOnlyAppearsUnderAFlaggedKind(t *testing.T) {
	unflagged := []protocol.Dump{
		{RunTypes: []*reflection.RunType{mkStr()}},
		{RunTypes: []*reflection.RunType{{ID: "num", Kind: reflection.KindNumber}}},
		{RunTypes: []*reflection.RunType{{ID: "bool", Kind: reflection.KindBoolean}}},
		objWithProp(mkStr(), true),
		{RunTypes: []*reflection.RunType{mkStr(), {ID: "arr", Kind: reflection.KindArray, Child: makeRef("str")}}},
		unionDump(mkStr(), &reflection.RunType{ID: "num", Kind: reflection.KindNumber}),
		symbolLiteralDump(),
	}
	for _, dump := range unflagged {
		for _, fam := range jsonDecodeFamilies {
			body := renderModule(t, dump, fam)
			if n := len(wireTransforms(body)); n > 0 {
				root := dump.RunTypes[len(dump.RunTypes)-1]
				t.Errorf("[%s %s] renders %d wire transform(s) but MustValidateJson does not flag it:\n%s", fam, root.ID, n, body)
			}
		}
		for _, fam := range typedWireDecodeFamilies {
			body := renderTypedWireModule(t, dump, fam)
			if n := len(wireTransforms(body)); n > 0 {
				root := dump.RunTypes[len(dump.RunTypes)-1]
				t.Errorf("[%s+typedInput %s] renders %d wire transform(s) but MustValidateJson does not flag it:\n%s", fam, root.ID, n, body)
			}
		}
	}
}

func TestMustValidateJson_UnionEnvelopeIsLeftForValidateWhenNotAnArray(t *testing.T) {
	body := renderModule(t, unionDump(mkDate(), mkStr()), "restoreFromJsonMutate")
	if !strings.Contains(body, "if(Array.isArray(v)&&v.length===2){const ") {
		t.Errorf("the union envelope unwrap must be guarded on the wire shape; got:\n%s", body)
	}
}

// A rebuilt Symbol() is never the symbol the literal type names, so no decoder converts one.
func TestMustValidateJson_SymbolLiteralHasNoWireForm(t *testing.T) {
	if reflection.MustValidateJson(symbolLiteralDump().RunTypes[0]) {
		t.Error("a symbol literal converts nothing, so it must not be flagged")
	}
	for _, fam := range jsonDecodeFamilies {
		body := renderModule(t, symbolLiteralDump(), fam)
		if strings.Contains(body, "Symbol:") || strings.Contains(body, "Symbol(") {
			t.Errorf("[%s] a symbol literal must emit no rebuild; got:\n%s", fam, body)
		}
	}
}

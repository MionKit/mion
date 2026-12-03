package purefunctions

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// staticLibTypes are the built in type names a static pure function may annotate with, beside the static entry's.
var staticLibTypes = map[string]bool{
	"Array": true, "ReadonlyArray": true, "Map": true, "ReadonlyMap": true, "Set": true, "ReadonlySet": true,
	"WeakMap": true, "WeakSet": true, "Date": true, "RegExp": true, "RegExpMatchArray": true, "RegExpExecArray": true,
	"Error": true, "Record": true, "Readonly": true, "Partial": true, "Iterable": true, "IterableIterator": true,
	"Uint8Array": true, "Uint16Array": true, "Uint32Array": true, "Int8Array": true, "Int16Array": true, "Int32Array": true,
	"Float32Array": true, "Float64Array": true, "ArrayBuffer": true, "DataView": true,
}

// StaticPureFnBinding is the name a pure function's static module exports, and every static body calls it by.
func StaticPureFnBinding(id string) string {
	return entrymodules.BindingName(entrymodules.ModuleName(id, entrymodules.KindPureFn))
}

// staticBody is the factory body with its source types kept, for emitMode static: comments go, and each
// `utl.<lookup>(<id>)` becomes the dependency's imported binding. untyped says why there is none: a static
// pure function annotates every parameter and result, with primitives, built in types and static entry types only.
func staticBody(sourceFile *ast.SourceFile, fnNode *ast.Node, wrap bool, utlName string, paramCount int, lowerings []textRange) (body, untyped string) {
	if !wrap && paramCount > 1 {
		return "", "its factory takes parameters"
	}
	target := fnNode
	if !wrap {
		target = fnNode.Body()
		if target == nil {
			return "", "its factory has no body"
		}
	}
	lowered := map[int]string{}
	for _, lowering := range lowerings {
		lowered[lowering.Start] = strings.Trim(lowering.Text, "'")
	}
	var ranges []textRange
	appendCommentRanges(sourceFile, target, &ranges)
	check := staticCheck{sourceFile: sourceFile, utlName: utlName, lowered: lowered, allowed: map[string]bool{}}
	for _, name := range entrymodules.StaticRuntimeTypes {
		check.allowed[name] = true
	}
	check.declareLocalTypes(target)
	check.visit(target, &ranges)
	if !wrap {
		check.checkReturned(target)
	} else {
		check.requireAnnotated(fnNode)
	}
	if check.reason != "" {
		return "", check.reason
	}
	text := sourceFile.Text()
	raw := spliceRanges(text[target.Pos():target.End()], ranges, target.Pos())
	if wrap {
		return "return " + strings.TrimSpace(raw) + ";", ""
	}
	if target.Kind == ast.KindBlock {
		return trimOuterBraces(raw), ""
	}
	return "return " + strings.TrimSpace(raw) + ";", ""
}

type staticCheck struct {
	sourceFile *ast.SourceFile
	utlName    string
	lowered    map[int]string
	allowed    map[string]bool
	reason     string
}

func (check *staticCheck) fail(reason string) {
	if check.reason == "" {
		check.reason = reason
	}
}

// declareLocalTypes allows the type parameters and local type declarations the body names.
func (check *staticCheck) declareLocalTypes(node *ast.Node) {
	node.ForEachChild(func(child *ast.Node) bool {
		switch child.Kind {
		case ast.KindTypeParameter, ast.KindTypeAliasDeclaration, ast.KindInterfaceDeclaration:
			if name := child.Name(); name != nil {
				check.allowed[name.Text()] = true
			}
		}
		check.declareLocalTypes(child)
		return false
	})
}

// visit checks every type the body spells and swaps each dependency lookup for its binding.
func (check *staticCheck) visit(node *ast.Node, ranges *[]textRange) {
	switch node.Kind {
	case ast.KindAnyKeyword, ast.KindUnknownKeyword:
		check.fail("it uses `" + scanner.TokenToString(node.Kind) + "`")
		return
	case ast.KindTypeReference:
		name := leftmostName(node.AsTypeReferenceNode().TypeName)
		if !check.allowed[name] && !staticLibTypes[name] {
			check.fail("it names the type `" + name + "`")
			return
		}
	case ast.KindTypeQuery:
		check.fail("it uses `typeof` in a type")
		return
	case ast.KindIdentifier:
		if check.utlName != "" && node.Text() == check.utlName {
			check.fail("it reads `" + check.utlName + "` beyond pure function lookups")
			return
		}
	case ast.KindCallExpression, ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindTypeAssertionExpression, ast.KindParenthesizedExpression, ast.KindNonNullExpression:
		// A cast on a lookup goes with it: the imported binding carries its own type.
		if binding, ok := check.depLookup(unwrapExpression(node)); ok {
			start := scanner.GetTokenPosOfNode(node, check.sourceFile, false)
			*ranges = append(*ranges, textRange{Start: start, End: node.End(), Text: binding})
			return
		}
	}
	node.ForEachChild(func(child *ast.Node) bool {
		check.visit(child, ranges)
		return check.reason != ""
	})
}

// depLookup is the binding a `utl.<method>(<id>)` call reads, false for any other call.
func (check *staticCheck) depLookup(call *ast.Node) (string, bool) {
	if call.Kind != ast.KindCallExpression {
		return "", false
	}
	callExpr := call.AsCallExpression()
	if check.utlName == "" || callExpr.Expression.Kind != ast.KindPropertyAccessExpression {
		return "", false
	}
	receiver := callExpr.Expression.AsPropertyAccessExpression().Expression
	if receiver.Kind != ast.KindIdentifier || receiver.Text() != check.utlName || callExpr.Arguments == nil || len(callExpr.Arguments.Nodes) == 0 {
		return "", false
	}
	arg := unwrapExpression(callExpr.Arguments.Nodes[0])
	if id, ok := check.lowered[arg.Pos()]; ok {
		return StaticPureFnBinding(id), true
	}
	if arg.Kind == ast.KindStringLiteral || arg.Kind == ast.KindNoSubstitutionTemplateLiteral {
		return StaticPureFnBinding(arg.Text()), true
	}
	return "", false
}

// checkReturned requires full annotations on each function the factory returns: it is the pure function.
func (check *staticCheck) checkReturned(body *ast.Node) {
	if body.Kind != ast.KindBlock {
		check.requireAnnotated(body)
		return
	}
	for _, statement := range body.AsBlock().Statements.Nodes {
		switch statement.Kind {
		case ast.KindReturnStatement:
			if expr := statement.AsReturnStatement().Expression; expr != nil {
				check.requireAnnotated(unwrapExpression(expr))
			}
		case ast.KindFunctionDeclaration:
			check.requireAnnotated(statement)
		}
	}
}

// requireAnnotated fails a function with a parameter or result left to inference; a non-function result passes.
func (check *staticCheck) requireAnnotated(fn *ast.Node) {
	switch fn.Kind {
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindFunctionDeclaration:
	default:
		return
	}
	for _, param := range fn.Parameters() {
		if param.AsParameterDeclaration().Type == nil {
			check.fail("parameter `" + param.Name().Text() + "` has no type")
			return
		}
	}
	if fn.Type() == nil {
		check.fail("its result has no type")
	}
}

func leftmostName(name *ast.Node) string {
	for name.Kind == ast.KindQualifiedName {
		name = name.AsQualifiedName().Left
	}
	return name.Text()
}

// staticEntry is a pure function's emitMode static module: the factory called once, its result exported. A
// built-in served from its package's artifact takes the generated typed body; an untyped one throws, and a static
// build reaching it reports purefn-static-untyped.
func staticEntry(entry Entry) *entrymodules.Entry {
	code, untyped := entry.StaticCode, entry.StaticUntyped
	if code == "" && untyped == "" {
		if body, ok := purefnids.Static(entry.Key()); ok {
			code, untyped = body.Code, body.Untyped
		} else {
			untyped = "its package build ships no typed body"
		}
	}
	binding := StaticPureFnBinding(entry.Key())
	out := &entrymodules.Entry{
		Key:      entry.Key(),
		Kind:     entrymodules.KindPureFn,
		Static:   true,
		SoftDeps: append([]string(nil), entry.PureFnDependencies...),
	}
	if untyped != "" {
		name := entry.BindingName
		if name == "" {
			name = entry.Key()
		}
		out.StaticRefusal = &entrymodules.StaticRefusal{Code: diagnostics.CodePurefnStaticUntyped, Args: []string{name, untyped}}
		out.ArgsText = "export function " + binding + "(): never {throw new Error(" + jsquote.Single("[purefn-static-untyped] "+name+": "+untyped) + ")}"
		out.SoftDeps = nil
		return out
	}
	out.ArgsText = "export const " + binding + " = (function () {" + code + "})();"
	return out
}

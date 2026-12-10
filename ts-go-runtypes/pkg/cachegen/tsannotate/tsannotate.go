// Package tsannotate types the generated JS an emitMode ts module ships as live code: every binding TypeScript would
// read as an implicit any is annotated `any`, and every unused parameter gains a `_` prefix, so the module type-checks
// under noImplicitAny and noUnusedParameters. Only insertions: stripping the types gives the input back, modulo the
// prefixes.
package tsannotate

import (
	"sort"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
)

type insertion struct {
	at   int
	text string
}

// parseWrapped parses code as one parenthesised expression, returning the text it parsed; nil when it does not parse.
func parseWrapped(code string) (*ast.SourceFile, string) {
	wrapped := "(" + code + ")"
	const path = "/generated.ts"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, wrapped, core.ScriptKindTS)
	if sourceFile == nil || len(sourceFile.Diagnostics()) > 0 {
		return nil, wrapped
	}
	return sourceFile, wrapped
}

// Function annotates one function expression or declaration, returning it unchanged when it does not parse.
func Function(code string) string {
	return annotateFunction(code, false)
}

// FunctionAllowDynamic annotates a shipped JS pure-function body and tags functions with injected `any` parameters
// with `// scriptc-allow SC6101 SC6107` so strict scriptc builds accept intentional dynamic pure-function helpers.
func FunctionAllowDynamic(code string) string {
	return annotateFunction(code, true)
}

func annotateFunction(code string, allowDynamic bool) string {
	sourceFile, wrapped := parseWrapped(code)
	if sourceFile == nil {
		return code
	}
	var insertions []insertion
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node == nil {
			return false
		}
		// Visit children before parent so a bare-parameter arrow closes `)` before `: any` at the same offset.
		node.ForEachChild(visit)
		insertions = append(insertions, annotate(wrapped, node, allowDynamic)...)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	sort.SliceStable(insertions, func(i, j int) bool { return insertions[i].at < insertions[j].at })
	var out strings.Builder
	cursor := 0
	for _, insert := range insertions {
		out.WriteString(wrapped[cursor:insert.at])
		out.WriteString(insert.text)
		cursor = insert.at
	}
	out.WriteString(wrapped[cursor:])
	text := out.String()
	return text[1 : len(text)-1]
}

// dynamicAllowBlockInsertion tags a function body whose signature received an untyped `any` parameter.
func dynamicAllowBlockInsertion(text string, body *ast.Node, params []*ast.Node) []insertion {
	if body == nil || body.Kind != ast.KindBlock {
		return nil
	}
	hasUntypedParam := false
	for _, param := range params {
		if param.AsParameterDeclaration().Type == nil {
			hasUntypedParam = true
			break
		}
	}
	if !hasUntypedParam {
		return nil
	}
	braceStart := scanner.SkipTrivia(text, body.Pos())
	if braceStart >= len(text) || text[braceStart] != '{' {
		return nil
	}
	return []insertion{{at: braceStart + 1, text: " // scriptc-allow SC6101 SC6107\n"}}
}

// annotate skips other kinds: a binding element shares its pattern's annotation, a named function or class is typed.
func annotate(text string, node *ast.Node, allowDynamic bool) []insertion {
	switch node.Kind {
	case ast.KindParameter:
		return parameterInsertions(text, node)
	case ast.KindVariableDeclaration:
		var out []insertion
		if annotation := variableAnnotation(node); annotation != "" {
			out = append(out, insertion{at: node.Name().End(), text: annotation})
		}
		if unusedLoopVariable(node) {
			out = append(out, insertion{at: scanner.SkipTrivia(text, node.Name().Pos()), text: "_"})
		}
		return out
	case ast.KindFunctionDeclaration:
		if !allowDynamic {
			return nil
		}
		fn := node.AsFunctionDeclaration()
		var params []*ast.Node
		if fn.Parameters != nil {
			params = fn.Parameters.Nodes
		}
		return dynamicAllowBlockInsertion(text, fn.Body, params)
	case ast.KindArrowFunction:
		fn := node.AsArrowFunction()
		out := recursiveFnReturnAnnotation(node, fn.EqualsGreaterThanToken.Pos())
		if allowDynamic {
			var params []*ast.Node
			if fn.Parameters != nil {
				params = fn.Parameters.Nodes
			}
			out = append(out, dynamicAllowBlockInsertion(text, fn.Body, params)...)
		}
		return out
	case ast.KindFunctionExpression:
		fn := node.AsFunctionExpression()
		out := recursiveFnReturnAnnotation(node, node.Body().Pos())
		if allowDynamic {
			var params []*ast.Node
			if fn.Parameters != nil {
				params = fn.Parameters.Nodes
			}
			out = append(out, dynamicAllowBlockInsertion(text, fn.Body, params)...)
		}
		return out
	}
	return nil
}

// recursiveFnReturnAnnotation satisfies noImplicitAny / SC0001 on recursive bindings.
func recursiveFnReturnAnnotation(node *ast.Node, before int) []insertion {
	if node.Type() != nil || node.Parent == nil || node.Parent.Kind != ast.KindVariableDeclaration {
		return nil
	}
	name := node.Parent.Name()
	if name == nil || name.Kind != ast.KindIdentifier || !reads(node.Body(), name.Text()) {
		return nil
	}
	return []insertion{{at: before, text: ": any"}}
}

// parameterInsertions makes a plain parameter optional: the JS no longer says which parameters were.
func parameterInsertions(text string, node *ast.Node) []insertion {
	param := node.AsParameterDeclaration()
	name := param.Name()
	start := scanner.SkipTrivia(text, name.Pos())
	var out []insertion
	if name.Kind == ast.KindIdentifier && !strings.HasPrefix(name.Text(), "_") && !usedIn(text, node.Parent, name.Text()) {
		out = append(out, insertion{at: start, text: "_"})
		// A `name is T` return type names the parameter too, and must follow the rename.
		if returnType := node.Parent.Type(); returnType != nil && returnType.Kind == ast.KindTypePredicate {
			if predicateName := returnType.AsTypePredicateNode().ParameterName; predicateName != nil && predicateName.Text() == name.Text() {
				out = append(out, insertion{at: scanner.SkipTrivia(text, predicateName.Pos()), text: "_"})
			}
		}
	}
	if param.Type != nil {
		return out
	}
	annotation := "?: any"
	if param.Initializer != nil || param.DotDotDotToken != nil || ast.IsBindingPattern(name) || node.Parent.Kind == ast.KindSetAccessor {
		annotation = ": any"
	}
	if isBareArrowParameter(text, node) {
		return append([]insertion{{at: scanner.SkipTrivia(text, node.Pos()), text: "("}}, append(out, insertion{at: name.End(), text: annotation + ")"})...)
	}
	return append(out, insertion{at: name.End(), text: annotation})
}

// unusedLoopVariable reports a for-in / for-of variable its loop body never reads, which `_` exempts from
// noUnusedLocals (a plain `const` gets no such exemption, so emitters must not leave one unread).
func unusedLoopVariable(node *ast.Node) bool {
	name := node.Name()
	list := node.Parent
	if name.Kind != ast.KindIdentifier || strings.HasPrefix(name.Text(), "_") || list == nil || list.Parent == nil {
		return false
	}
	loop := list.Parent
	if loop.Kind != ast.KindForInStatement && loop.Kind != ast.KindForOfStatement {
		return false
	}
	return !reads(loop.AsForInOrOfStatement().Statement, name.Text())
}

// usedIn reports name read in fn's body or in another parameter's default: `(a, b = a) => b` reads a.
func usedIn(text string, fn *ast.Node, name string) bool {
	body := fn.Body()
	if body == nil {
		return true
	}
	for _, param := range fn.Parameters() {
		if initializer := param.Initializer(); initializer != nil && reads(initializer, name) {
			return true
		}
	}
	return reads(body, name)
}

// reads reports name as an identifier anywhere under node, property names aside.
func reads(body *ast.Node, name string) bool {
	used := false
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if used || node == nil {
			return used
		}
		if node.Kind == ast.KindIdentifier && node.Text() == name {
			parent := node.Parent
			isPropertyName := parent != nil && ((parent.Kind == ast.KindPropertyAccessExpression && parent.Name() == node) ||
				(parent.Kind == ast.KindPropertyAssignment && parent.Name() == node))
			if !isPropertyName {
				used = true
				return true
			}
		}
		node.ForEachChild(visit)
		return used
	}
	visit(body)
	return used
}

// isBareArrowParameter reports `x => …`, an arrow whose one parameter opens it, after an optional `async`.
func isBareArrowParameter(text string, node *ast.Node) bool {
	arrow := node.Parent
	if arrow == nil || arrow.Kind != ast.KindArrowFunction {
		return false
	}
	start := scanner.SkipTrivia(text, node.Pos())
	arrowStart := scanner.SkipTrivia(text, arrow.Pos())
	if strings.HasPrefix(text[arrowStart:], "async") && arrowStart+len("async") < start {
		arrowStart = scanner.SkipTrivia(text, arrowStart+len("async"))
	}
	return arrowStart == start
}

// variableAnnotation returns "" or the annotation for a declaration TypeScript types too narrowly or as implicit any.
// An object literal counts, as code may write to it by key; a for-in / for-of head cannot take an annotation.
func variableAnnotation(node *ast.Node) string {
	declaration := node.AsVariableDeclaration()
	if declaration.Type != nil || ast.IsBindingPattern(declaration.Name()) {
		return ""
	}
	if node.Parent != nil && node.Parent.Kind == ast.KindCatchClause {
		return ": any"
	}
	if node.Parent != nil && node.Parent.Parent != nil {
		switch node.Parent.Parent.Kind {
		case ast.KindForInStatement, ast.KindForOfStatement:
			return ""
		}
	}
	initializer := declaration.Initializer
	switch {
	case initializer == nil:
		return ": any"
	case initializer.Kind == ast.KindObjectLiteralExpression:
		return ": any"
	case initializer.Kind == ast.KindArrayLiteralExpression && len(initializer.AsArrayLiteralExpression().Elements.Nodes) == 0:
		// An array, not `any`: a scriptc build cannot call `push` or read `length` on an `any` value.
		return ": any[]"
	}
	return ""
}

// TypeofOnlyNames lists the free names code reads only as `typeof X` operands, the runtime-detection idiom: TypeScript
// rejects one with no declaration in scope, so the module declares each `unknown`, which emits nothing.
func TypeofOnlyNames(code string) []string {
	sourceFile, _ := parseWrapped(code)
	if sourceFile == nil {
		return nil
	}
	typeofOnly := map[string]bool{}
	otherwise := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node == nil {
			return false
		}
		if node.Kind == ast.KindIdentifier {
			name := node.Text()
			parent := node.Parent
			switch {
			case parent != nil && parent.Kind == ast.KindTypeOfExpression:
				if !otherwise[name] {
					typeofOnly[name] = true
				}
			default:
				otherwise[name] = true
				delete(typeofOnly, name)
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	names := make([]string, 0, len(typeofOnly))
	for name := range typeofOnly {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

package purefunctions

import (
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/hashid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// typeAliasLength is the hash length of a `T$<hash>` import alias, one per module a signature reads types from.
const typeAliasLength = 10

// signatureFailure: untyped says what is not written, else typeName is a type the generated module cannot import.
type signatureFailure struct {
	node     *ast.Node
	untyped  string
	typeName string
	reason   string
}

// signatureOf reads the direct form's own fn, or every fn a factory returns, which must all read alike.
func (ctx *resolveCtx) signatureOf(fnNode *ast.Node, wrap bool) (*entrymodules.TypedPureFn, *signatureFailure) {
	fns, failure := registeredFns(fnNode, wrap)
	if failure != nil {
		return nil, failure
	}
	reader := &signatureReader{ctx: ctx, factory: fnNode, aliases: map[string]bool{}}
	sig := ""
	for _, fn := range fns {
		fnSig, failure := reader.fnSignature(fn)
		if failure != nil {
			return nil, failure
		}
		if sig != "" && fnSig != sig {
			return nil, &signatureFailure{node: fn, untyped: "its returned functions have different signatures"}
		}
		sig = fnSig
	}
	reader.public = true
	publicSig, failure := reader.fnSignature(fns[0])
	if failure != nil {
		return nil, failure
	}
	return &entrymodules.TypedPureFn{Sig: sig, PublicSig: publicSig, Imports: reader.imports, TypeNames: reader.typeNames.All()}, nil
}

func registeredFns(fnNode *ast.Node, wrap bool) ([]*ast.Node, *signatureFailure) {
	if wrap {
		return []*ast.Node{fnNode}, nil
	}
	body := fnNode.Body()
	if body == nil {
		return nil, &signatureFailure{node: fnNode, untyped: "the factory has no body"}
	}
	returned := []*ast.Node{ast.SkipParentheses(body)}
	if body.Kind == ast.KindBlock {
		returned = returnedFns(body)
	}
	if len(returned) == 0 {
		return nil, &signatureFailure{node: fnNode, untyped: "the factory returns no function"}
	}
	fns := make([]*ast.Node, len(returned))
	for i, node := range returned {
		if fns[i] = returnedFn(body, node); fns[i] == nil {
			return nil, &signatureFailure{node: node, untyped: "the factory returns something other than a function it writes"}
		}
	}
	return fns, nil
}

// returnedFn is node as a fn: a fn literal, or the only fn body declares at its top under that name.
func returnedFn(body, node *ast.Node) *ast.Node {
	if isFnLiteral(node) {
		return node
	}
	if node.Kind != ast.KindIdentifier || body.Kind != ast.KindBlock {
		return nil
	}
	var fn *ast.Node
	for _, statement := range body.Statements() {
		declared := declaredFn(statement, node.Text())
		if declared == nil {
			continue
		}
		if fn != nil {
			return nil
		}
		fn = declared
	}
	return fn
}

func isFnLiteral(node *ast.Node) bool {
	return node != nil && (node.Kind == ast.KindFunctionExpression || node.Kind == ast.KindArrowFunction)
}

// declaredFn is the fn statement declares under name: a function declaration with a body, or a `const` fn literal.
func declaredFn(statement *ast.Node, name string) *ast.Node {
	switch statement.Kind {
	case ast.KindFunctionDeclaration:
		if statement.Name() != nil && statement.Name().Text() == name && statement.Body() != nil {
			return statement
		}
	case ast.KindVariableStatement:
		list := statement.AsVariableStatement().DeclarationList
		if list.Flags&ast.NodeFlagsConst == 0 {
			return nil
		}
		for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
			if declaration.Name().Kind == ast.KindIdentifier && declaration.Name().Text() == name {
				if initializer := declaration.Initializer(); initializer != nil && isFnLiteral(ast.SkipParentheses(initializer)) {
					return ast.SkipParentheses(initializer)
				}
			}
		}
	}
	return nil
}

// returnedFns lists what each return of body gives, a nested fn's own returns left out; nil if one returns nothing.
func returnedFns(body *ast.Node) []*ast.Node {
	var out []*ast.Node
	bare := false
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		switch returnArm(node) {
		case armNested:
			return false
		case armReturn:
			if expression := node.Expression(); expression != nil {
				out = append(out, ast.SkipParentheses(expression))
			} else {
				bare = true
			}
		}
		node.ForEachChild(visit)
		return false
	}
	body.ForEachChild(visit)
	if bare {
		return nil
	}
	return out
}

const (
	armWalk = iota
	armReturn
	armNested
)

// returnArm sorts a node for returnedFns: a return, a fn or class whose returns are its own, or a node to walk.
func returnArm(node *ast.Node) int {
	switch {
	case node.Kind == ast.KindReturnStatement:
		return armReturn
	case ast.IsFunctionLike(node) || ast.IsClassLike(node):
		return armNested
	}
	return armWalk
}

// signatureReader writes signatures, each type a module declares read through that module's import alias.
type signatureReader struct {
	ctx     *resolveCtx
	factory *ast.Node
	imports []entrymodules.TypeImport
	aliases map[string]bool
	// typeNames are the run-types types the signature spells, the same in both writes.
	typeNames codenode.NameList
	// public writes PublicSig: each type through its public entry's alias.
	public bool
}

// fnSignature writes fn's type from its annotations; a parameter with a default value is optional in it.
func (reader *signatureReader) fnSignature(fn *ast.Node) (string, *signatureFailure) {
	var sig strings.Builder
	if typeParams := fn.TypeParameters(); len(typeParams) > 0 {
		parts := make([]string, len(typeParams))
		for i, typeParam := range typeParams {
			text, failure := reader.typeText(fn, typeParam)
			if failure != nil {
				return "", failure
			}
			parts[i] = text
		}
		sig.WriteString("<" + strings.Join(parts, ", ") + ">")
	}
	params := fn.Parameters()
	parts := make([]string, len(params))
	// A defaulted parameter is optional in the type only when no required one follows it.
	requiredAfter := false
	optionalAt := make([]bool, len(params))
	for i := len(params) - 1; i >= 0; i-- {
		decl := params[i].AsParameterDeclaration()
		optionalAt[i] = decl.QuestionToken != nil || decl.Initializer != nil && !requiredAfter
		requiredAfter = requiredAfter || decl.QuestionToken == nil && decl.Initializer == nil && decl.DotDotDotToken == nil
	}
	for i, param := range params {
		decl := param.AsParameterDeclaration()
		name := "arg" + strconv.Itoa(i)
		if decl.Name().Kind == ast.KindIdentifier {
			name = decl.Name().Text()
		}
		if decl.Type == nil {
			return "", &signatureFailure{node: param, untyped: "parameter `" + name + "` has no written type"}
		}
		text, failure := reader.typeText(fn, decl.Type)
		if failure != nil {
			return "", failure
		}
		rest, optional := "", ""
		if decl.DotDotDotToken != nil {
			rest = "..."
		}
		if optionalAt[i] {
			optional = "?"
		} else if decl.Initializer != nil {
			text += " | undefined"
		}
		parts[i] = rest + name + optional + ": " + text
	}
	if fn.Type() == nil {
		return "", &signatureFailure{node: fn, untyped: "it has no written return type"}
	}
	returned, failure := reader.typeText(fn, fn.Type())
	if failure != nil {
		return "", failure
	}
	sig.WriteString("(" + strings.Join(parts, ", ") + ") => " + returned)
	return sig.String(), nil
}

// typeText is node's text, comments dropped, with every name a module declares read through that module's alias.
func (reader *signatureReader) typeText(fn, node *ast.Node) (string, *signatureFailure) {
	sourceFile := ast.GetSourceFileOfNode(node)
	var ranges []textRange
	var failure *signatureFailure
	var visit ast.Visitor
	visit = func(child *ast.Node) bool {
		if failure == nil {
			failure = reader.readTypeName(fn, child, &ranges)
		}
		if failure == nil {
			child.ForEachChild(visit)
		}
		return false
	}
	visit(node)
	if failure != nil {
		return "", failure
	}
	appendCommentRanges(sourceFile, node, &ranges)
	start := scanner.SkipTrivia(sourceFile.Text(), node.Pos())
	return strings.TrimSpace(spliceRanges(sourceFile.Text()[start:node.End()], ranges, start)), nil
}

// readTypeName is the walk's one switch: a node naming something outside the type gets its alias range.
func (reader *signatureReader) readTypeName(fn, node *ast.Node, ranges *[]textRange) *signatureFailure {
	switch node.Kind {
	case ast.KindTypeReference:
		return reader.readEntityName(fn, node.AsTypeReferenceNode().TypeName, ranges)
	case ast.KindTypeQuery:
		return reader.readEntityName(fn, node.AsTypeQueryNode().ExprName, ranges)
	case ast.KindImportType:
		return &signatureFailure{node: node, typeName: textOf(node), reason: "it is an `import()` type: import the type by name"}
	case ast.KindComputedPropertyName:
		return reader.readComputedKey(fn, node)
	}
	return nil
}

// readComputedKey refuses a computed key from a module: it is a value, which a type-only import cannot reach.
func (reader *signatureReader) readComputedKey(fn, node *ast.Node) *signatureFailure {
	expression := node.AsComputedPropertyName().Expression
	if !ast.IsEntityNameExpression(expression) {
		return nil
	}
	text, failure := reader.qualified(fn, ast.GetFirstIdentifier(expression))
	if failure != nil {
		return failure
	}
	if text != "" {
		return &signatureFailure{node: node, typeName: textOf(node), reason: "it is a computed key from a module: write the key as a literal"}
	}
	return nil
}

func textOf(node *ast.Node) string {
	text := ast.GetSourceFileOfNode(node).Text()
	return text[scanner.SkipTrivia(text, node.Pos()):node.End()]
}

// readEntityName replaces the first identifier of name with its qualified text when the module must import it.
func (reader *signatureReader) readEntityName(fn, name *ast.Node, ranges *[]textRange) *signatureFailure {
	root := ast.GetFirstIdentifier(name)
	text, failure := reader.qualified(fn, root)
	if failure != nil || text == "" {
		return failure
	}
	sourceFile := ast.GetSourceFileOfNode(root)
	*ranges = append(*ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), root.Pos()), End: root.End(), Text: text})
	return nil
}

// qualified is root as the generated module writes it, empty to keep it as written: a global or a type parameter of fn.
func (reader *signatureReader) qualified(fn, root *ast.Node) (string, *signatureFailure) {
	written := reader.ctx.typeChecker.GetSymbolAtLocation(root)
	if written == nil {
		return "", nil
	}
	// An import that resolves nowhere stays as written: the type check reports it.
	symbol := comptimeargs.ResolveImportAlias(reader.ctx.typeChecker, written)
	if symbol == nil || symbol.Flags&ast.SymbolFlagsAlias != 0 || declaredInside(symbol, fn) || symbol.Flags&ast.SymbolFlagsTypeParameter == 0 && isGlobalSymbol(symbol) {
		return "", nil
	}
	// The module imports run-types' own public names by their real name, so a renamed import is written by it.
	if name, public := publicRunTypesName(symbol, reader.ctx.markerOpts.FS); public {
		return reader.typeNames.Spell(name), nil
	}
	name := root.Text()
	if len(symbol.Declarations) == 0 {
		return "", reader.notExported(root, name, "it resolves to no declaration")
	}
	if declaredInside(symbol, reader.factory) || symbol.Flags&ast.SymbolFlagsTypeParameter != 0 {
		return "", reader.notExported(root, name, "it is declared inside the pure function")
	}
	declaration := symbol.Declarations[0]
	// `import * as ns`: the alias is the whole module.
	if declaration.Kind == ast.KindSourceFile {
		return reader.alias(root, name, declaration.AsSourceFile().FileName(), "")
	}
	if insideAmbientModule(declaration) {
		ambient := marker.DeclaringModuleOfNode(declaration, reader.ctx.markerOpts.FS)
		return reader.aliasTarget(importpath.PackageSpec(ambient), ambient) + "." + symbol.Name, nil
	}
	if !atModuleTop(declaration) {
		return "", reader.notExported(root, name, "it is not declared at the top level of its module")
	}
	exportName := exportedName(declaration, symbol.Name)
	if exportName == "" {
		return "", reader.notExported(root, name, "its module does not export it")
	}
	alias, failure := reader.alias(root, name, ast.GetSourceFileOfNode(declaration).FileName(), exportName)
	if failure != nil {
		return "", failure
	}
	return alias + "." + exportName, nil
}

// alias imports a project file by its path, any other by the public subpath exporting exportName (empty: whole module).
func (reader *signatureReader) alias(root *ast.Node, name, file, exportName string) (string, *signatureFailure) {
	public := reader.ctx.publicSpecifier(file, exportName)
	// A source file outside the project's package (a monorepo's shared file) is imported by path too.
	if reader.ctx.isProjectFile(file) || public == "" && !reader.ctx.served && !strings.Contains(file, "/node_modules/") {
		return reader.aliasTarget(importpath.SourceFile(file), public), nil
	}
	if public == "" {
		packageName, _ := marker.PackageOfFile(file, reader.ctx.markerOpts.FS)
		return "", reader.notExported(root, name, "no public entry of `"+packageName+"` exports it")
	}
	return reader.aliasTarget(importpath.PackageSpec(public), public), nil
}

// aliasTarget is one alias per target and public pair: one file's types can reach different public entries.
// Keyed on the virtual spelling, so an alias is the same wherever the module is written.
func (reader *signatureReader) aliasTarget(target importpath.Target, public string) string {
	alias := TypeAlias(target.Virtual() + "#" + public)
	if !reader.aliases[alias] {
		reader.aliases[alias] = true
		reader.imports = append(reader.imports, entrymodules.TypeImport{Alias: alias, Target: target, Public: public})
	}
	if reader.public && public != "" {
		return TypeAlias(public)
	}
	return alias
}

// TypeAlias is the import alias of key, a specifier or a specifier and public entry pair.
func TypeAlias(key string) string {
	return "T$" + hashid.QuickHash(key, typeAliasLength)
}

func (reader *signatureReader) notExported(root *ast.Node, name, reason string) *signatureFailure {
	return &signatureFailure{node: root, typeName: name, reason: reason}
}

// atModuleTop: declared by a statement at the top level of its module.
func atModuleTop(declaration *ast.Node) bool {
	if declaration.Kind == ast.KindVariableDeclaration {
		list := declaration.Parent
		return list != nil && list.Parent != nil && list.Parent.Kind == ast.KindVariableStatement && list.Parent.Parent != nil && list.Parent.Parent.Kind == ast.KindSourceFile
	}
	return declaration.Parent != nil && declaration.Parent.Kind == ast.KindSourceFile
}

// exportedName is the name declaration's module exports it under, empty for none.
func exportedName(declaration *ast.Node, name string) string {
	if ast.GetCombinedModifierFlags(declaration)&ast.ModifierFlagsExport != 0 {
		return name
	}
	for _, statement := range ast.GetSourceFileOfNode(declaration).Statements.Nodes {
		if exported := localExportName(statement, name); exported != "" {
			return exported
		}
	}
	return ""
}

// localExportName is the name an `export {name as exported}` statement without a module specifier gives name.
func localExportName(statement *ast.Node, name string) string {
	if statement.Kind != ast.KindExportDeclaration {
		return ""
	}
	exportDecl := statement.AsExportDeclaration()
	if exportDecl.ModuleSpecifier != nil || exportDecl.ExportClause == nil || exportDecl.ExportClause.Kind != ast.KindNamedExports {
		return ""
	}
	for _, element := range exportDecl.ExportClause.AsNamedExports().Elements.Nodes {
		specifier := element.AsExportSpecifier()
		local := specifier.Name()
		if specifier.PropertyName != nil {
			local = specifier.PropertyName
		}
		if local.Text() == name {
			return specifier.Name().Text()
		}
	}
	return ""
}

// signatureDiagnostic reports failure where it is: purefn-untyped-signature or purefn-signature-type-not-exported.
func signatureDiagnostic(call *ast.Node, failure *signatureFailure) diagnostics.Diagnostic {
	site := siteFromNode(ast.GetSourceFileOfNode(failure.node), failure.node)
	if failure.untyped != "" {
		return diagnostics.New(diagnostics.CodePureFnUntypedSignature, site, siteName(call), failure.untyped)
	}
	return diagnostics.New(diagnostics.CodePureFnSignatureTypeNotExported, site, failure.typeName, siteName(call), failure.reason)
}

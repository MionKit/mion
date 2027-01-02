package tsimports

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// importedName is one name an import statement binds: its specifier, `* as X` clause or default name.
type importedName struct {
	symbol        *ast.Symbol
	usedInSpans   bool
	usedElsewhere bool
}

// DropLeftUnused removes each imported name whose every use is in spans, the ranges a rewrite is about to replace.
// A value import left with no name becomes `import {} from`, which runs its module exactly when the unused import did.
// No edit spans a line break, so no line of the file moves.
func DropLeftUnused(sourceFile *ast.SourceFile, file string, typeChecker *checker.Checker, spans [][2]int) []protocol.Replacement {
	// A JavaScript file also names imports from JSDoc types, which the walk does not visit.
	if len(spans) == 0 || ast.IsSourceFileJS(sourceFile) {
		return nil
	}
	byText := map[string]*importedName{}
	add := func(node *ast.Node) {
		symbol := comptimeargs.ResolveImportAlias(typeChecker, typeChecker.GetSymbolAtLocation(node.Name()))
		// An import TypeScript cannot resolve stays: a `@ts-expect-error` above it still has its error.
		if symbol != nil && symbol.Flags&ast.SymbolFlagsAlias == 0 {
			byText[node.Name().Text()] = &importedName{symbol: symbol}
		}
	}
	var clauses []*ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if !ast.IsImportDeclaration(statement) || statement.AsImportDeclaration().ImportClause == nil {
			continue
		}
		clause := statement.AsImportDeclaration().ImportClause
		clauses = append(clauses, clause)
		if clause.Name() != nil {
			add(clause)
		}
		bindings := clause.AsImportClause().NamedBindings
		switch {
		case bindings == nil:
		case ast.IsNamespaceImport(bindings):
			add(bindings)
		default:
			for _, specifier := range bindings.Elements() {
				add(specifier)
			}
		}
	}
	markUses(sourceFile, typeChecker, byText, spans)
	// A name with no use at all is the author's own, and stays.
	dropped := func(node *ast.Node) bool {
		name := byText[node.Name().Text()]
		return name != nil && name.usedInSpans && !name.usedElsewhere
	}
	var edits []protocol.Replacement
	for _, clause := range clauses {
		edits = append(edits, clauseEdits(sourceFile, clause, dropped)...)
	}
	for index := range edits {
		edits[index].File = file
	}
	return edits
}

func markUses(sourceFile *ast.SourceFile, typeChecker *checker.Checker, byText map[string]*importedName, spans [][2]int) {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsImportDeclaration(node) {
			return false
		}
		switch {
		case ast.IsIdentifier(node):
			if name := byText[node.Text()]; name != nil && name.namedBy(typeChecker, node) {
				name.markUse(sourceFile, spans, node)
			}
		case ast.IsJsxOpeningLikeElement(node), ast.IsJsxOpeningFragment(node):
			// `<div/>` may call `React.createElement` without naming React.
			for _, factory := range []string{typeChecker.GetJsxNamespace(node), typeChecker.GetJsxFragmentFactory(node)} {
				if name := byText[factory]; name != nil {
					name.markUse(sourceFile, spans, node)
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
}

// namedBy: identifier, spelled as name, is not a property or another declaration. In doubt it is a use, so the import stays.
func (name *importedName) namedBy(typeChecker *checker.Checker, identifier *ast.Node) bool {
	parent := identifier.Parent
	if ast.IsExportSpecifier(parent) {
		return parent.Parent.Parent.AsExportDeclaration().ModuleSpecifier == nil && parent.PropertyNameOrName() == identifier
	}
	symbol := typeChecker.GetSymbolAtLocation(identifier)
	if ast.IsShorthandPropertyAssignment(parent) && parent.Name() == identifier {
		symbol = checker.Checker_GetShorthandAssignmentValueSymbol(typeChecker, parent)
	}
	return symbol == nil || comptimeargs.ResolveImportAlias(typeChecker, symbol) == name.symbol
}

func (name *importedName) markUse(sourceFile *ast.SourceFile, spans [][2]int, node *ast.Node) {
	start := scanner.GetTokenPosOfNode(node, sourceFile, false)
	if slices.ContainsFunc(spans, func(span [2]int) bool { return span[0] <= start && start < span[1] }) {
		name.usedInSpans = true
	} else {
		name.usedElsewhere = true
	}
}

func clauseEdits(sourceFile *ast.SourceFile, clause *ast.Node, dropped func(*ast.Node) bool) []protocol.Replacement {
	start := func(node *ast.Node) int { return scanner.GetTokenPosOfNode(node, sourceFile, false) }
	bindings := clause.AsImportClause().NamedBindings
	var names, kept []*ast.Node
	if bindings != nil {
		names = []*ast.Node{bindings}
		if ast.IsNamedImports(bindings) {
			names = bindings.Elements()
		}
	}
	for _, name := range names {
		if !dropped(name) {
			kept = append(kept, name)
		}
	}
	dropsDefault := clause.Name() != nil && dropped(clause)
	switch {
	case !dropsDefault && len(kept) == len(names):
		return nil
	case len(kept) == 0 && (clause.Name() == nil || dropsDefault):
		if statement := clause.Parent; clause.IsTypeOnly() {
			return lineEdits(sourceFile, start(statement), statement.End(), "")
		}
		return lineEdits(sourceFile, start(clause), clause.End(), "{}")
	case len(kept) == 0:
		return lineEdits(sourceFile, clause.Name().End(), bindings.End(), "")
	}
	var edits []protocol.Replacement
	if dropsDefault {
		edits = lineEdits(sourceFile, start(clause.Name()), start(bindings), "")
	}
	last := kept[len(kept)-1]
	for index, name := range names {
		if name == last {
			// What follows the last kept name goes in one piece, the comma between them included.
			if index < len(names)-1 {
				edits = append(edits, lineEdits(sourceFile, last.End(), names[len(names)-1].End(), "")...)
			}
			break
		}
		if dropped(name) {
			edits = append(edits, lineEdits(sourceFile, start(name), start(names[index+1]), "")...)
		}
	}
	return edits
}

// lineEdits replaces [start, end) with text, one edit per line so that each line break stays.
func lineEdits(sourceFile *ast.SourceFile, start, end int, text string) []protocol.Replacement {
	var edits []protocol.Replacement
	for _, line := range strings.SplitAfter(sourceFile.Text()[start:end], "\n") {
		if content := strings.TrimRight(line, "\r\n"); content != "" {
			edits = append(edits, protocol.Replacement{Start: start, End: start + len(content), Text: text})
			text = ""
		}
		start += len(line)
	}
	return edits
}

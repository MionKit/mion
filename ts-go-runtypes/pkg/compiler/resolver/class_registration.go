package resolver

import (
	"path/filepath"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// classSerializerRegFnKey is the fn key of registerClassSerializer's trailing marker.
const classSerializerRegFnKey = "classSerializerReg"

// pendingClassReg is a registration read on a pool checker; commitPending gives serializeType its id.
type pendingClassReg struct {
	reg           protocol.ClassRegistration
	serializeType *checker.Type
}

// readClassRegistration reads a `registerClassSerializer(cls, handler?)` call for scriptc's typed class arm: the
// handler halves the object passed declares, what its `serialize` returns, and where generated code imports the class.
// A class generated code cannot name reports marker-scriptc-class-not-importable.
func (state scanState) readClassRegistration(file string, call *ast.Node, classType *checker.Type) (*pendingClassReg, []diagnostics.Diagnostic) {
	arguments := call.Arguments()
	if len(arguments) == 0 {
		return nil, nil
	}
	sourceFile := ast.GetSourceFileOfNode(call)
	callee := call.AsCallExpression().Expression
	pending := &pendingClassReg{reg: protocol.ClassRegistration{
		CalleeStart: scanner.GetTokenPosOfNode(callee, sourceFile, false),
		CalleeEnd:   callee.End(),
	}}
	clsArg := arguments[0]
	pending.reg.ImportFrom, pending.reg.ImportName, pending.reg.ImportProblem = state.classImport(clsArg, classType)
	if len(arguments) > 1 {
		state.readHandler(arguments[1], pending)
	}
	if pending.reg.ImportProblem == "" {
		return pending, nil
	}
	written := strings.TrimSpace(sourceFile.Text()[scanner.GetTokenPosOfNode(clsArg, sourceFile, false):clsArg.End()])
	return pending, []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeMarkerScriptcClassNotImportable,
		textpos.NodeSite(file, sourceFile, clsArg), written, pending.reg.ImportProblem)}
}

// readHandler records which halves the handler object declares and the type `serialize` returns.
func (state scanState) readHandler(handlerArg *ast.Node, pending *pendingClassReg) {
	handlerType := state.scanChecker.GetTypeAtLocation(handlerArg)
	if handlerType == nil {
		return
	}
	for _, property := range state.scanChecker.GetPropertiesOfType(checker.Checker_GetNonNullableType(state.scanChecker, handlerType)) {
		switch property.Name {
		case "deserialize":
			pending.reg.HasDeserialize = true
		case "serialize":
			pending.reg.HasSerialize = true
			pending.serializeType = state.serializeReturnType(property)
		}
	}
}

// serializeReturnType is what `serialize` returns, nil when it is `any` / `unknown` or cannot be read: its wire then prints `unknown`.
func (state scanState) serializeReturnType(property *ast.Symbol) *checker.Type {
	propertyType := checker.Checker_GetNonNullableType(state.scanChecker, state.scanChecker.GetTypeOfSymbol(property))
	signatures := state.scanChecker.GetSignaturesOfType(propertyType, checker.SignatureKindCall)
	if len(signatures) != 1 {
		return nil
	}
	returnType := checker.Checker_getReturnTypeOfSignature(state.scanChecker, signatures[0])
	if returnType == nil || checker.Type_flags(returnType)&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
		return nil
	}
	return returnType
}

// classImport says where generated code imports the class from: a bare package specifier as the user's file writes it,
// else the absolute path of the module that exports it. problem is set, and the rest empty, when it cannot be named.
func (state scanState) classImport(clsArg *ast.Node, classType *checker.Type) (from, name, problem string) {
	nameNode := clsArg
	if ast.IsPropertyAccessExpression(clsArg) {
		nameNode = clsArg.AsPropertyAccessExpression().Name()
	} else if !ast.IsIdentifier(clsArg) {
		return "", "", "pass the class by its name"
	}
	symbol := state.scanChecker.GetSymbolAtLocation(nameNode)
	if symbol == nil {
		return "", "", "the class does not resolve"
	}
	target := symbol
	if target.Flags&ast.SymbolFlagsAlias != 0 {
		target = state.scanChecker.GetAliasedSymbol(target)
	}
	if isGenericClass(target) {
		return "", "", "it is generic, so one registration covers several types"
	}
	if ast.IsPropertyAccessExpression(clsArg) {
		if module := state.namespaceImportModule(clsArg.AsPropertyAccessExpression().Expression); module != "" {
			return module, nameNode.Text(), ""
		}
		return "", "", "pass the class by its name"
	}
	if symbol.Flags&ast.SymbolFlagsAlias != 0 {
		return state.importedClass(nameNode, symbol)
	}
	return state.localClass(target, classType)
}

// importedClass resolves a class the user's file imports: a package import keeps its specifier, a relative one becomes
// the absolute path of the module it names, which exports the class under the imported name.
func (state scanState) importedClass(nameNode *ast.Node, symbol *ast.Symbol) (from, name, problem string) {
	declaration := checker.Checker_getDeclarationOfAliasSymbol(state.scanChecker, symbol)
	if declaration == nil {
		return "", "", "the class does not resolve"
	}
	name = nameNode.Text()
	switch {
	case ast.IsImportClause(declaration):
		name = "default"
	case ast.IsImportSpecifier(declaration):
		if propertyName := declaration.AsImportSpecifier().PropertyName; propertyName != nil {
			name = propertyName.Text()
		}
	default:
		return "", "", "import the class with a named or default import"
	}
	var specifier *ast.Node
	for node := declaration; node != nil; node = node.Parent {
		if ast.IsImportDeclaration(node) {
			specifier = node.AsImportDeclaration().ModuleSpecifier
			break
		}
	}
	if specifier == nil {
		return "", "", "the class does not resolve"
	}
	if text := specifier.Text(); !isRelativeSpecifier(text) {
		return text, name, ""
	}
	moduleFile := state.moduleFileOf(specifier)
	if moduleFile == "" {
		return "", "", "the class does not resolve"
	}
	return moduleFile, name, ""
}

// localClass resolves a class declared in the registering file: it must sit at the module's top level and be exported.
func (state scanState) localClass(target *ast.Symbol, classType *checker.Type) (from, name, problem string) {
	declaration := target.ValueDeclaration
	if declaration == nil {
		return "", "", "the class does not resolve"
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	if !isTopLevelDeclaration(declaration) {
		return "", "", "it is declared inside a function or block"
	}
	moduleSymbol := state.scanChecker.GetSymbolAtLocation(sourceFile.AsNode())
	if moduleSymbol == nil {
		return "", "", "it is not exported from its module"
	}
	for _, exported := range state.scanChecker.GetExportsOfModule(moduleSymbol) {
		resolved := exported
		if resolved.Flags&ast.SymbolFlagsAlias != 0 {
			resolved = state.scanChecker.GetAliasedSymbol(resolved)
		}
		if resolved == target {
			return sourceFile.FileName(), exported.Name, ""
		}
	}
	return "", "", "it is not exported from its module"
}

// namespaceImportModule is the package specifier of a `import * as ns` binding, "" for anything else or a relative one.
func (state scanState) namespaceImportModule(expression *ast.Node) string {
	if !ast.IsIdentifier(expression) {
		return ""
	}
	symbol := state.scanChecker.GetSymbolAtLocation(expression)
	if symbol == nil || symbol.Flags&ast.SymbolFlagsAlias == 0 {
		return ""
	}
	declaration := checker.Checker_getDeclarationOfAliasSymbol(state.scanChecker, symbol)
	if declaration == nil || !ast.IsNamespaceImport(declaration) {
		return ""
	}
	for node := declaration; node != nil; node = node.Parent {
		if ast.IsImportDeclaration(node) {
			specifier := node.AsImportDeclaration().ModuleSpecifier
			if text := specifier.Text(); !isRelativeSpecifier(text) {
				return text
			}
			return state.moduleFileOf(specifier)
		}
	}
	return ""
}

// moduleFileOf is the absolute file a module specifier resolves to, "" when it does not resolve to a source file.
func (state scanState) moduleFileOf(specifier *ast.Node) string {
	moduleSymbol := state.scanChecker.GetSymbolAtLocation(specifier)
	if moduleSymbol == nil || moduleSymbol.ValueDeclaration == nil || !ast.IsSourceFile(moduleSymbol.ValueDeclaration) {
		return ""
	}
	return moduleSymbol.ValueDeclaration.AsSourceFile().FileName()
}

func isRelativeSpecifier(specifier string) bool {
	return strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/")
}

// isTopLevelDeclaration reports a class or `const X = class …` declared directly in its module, not in a function or block.
func isTopLevelDeclaration(declaration *ast.Node) bool {
	statement := declaration
	if ast.IsVariableDeclaration(statement) && statement.Parent != nil {
		statement = statement.Parent.Parent
	}
	return statement != nil && statement.Parent != nil && ast.IsSourceFile(statement.Parent)
}

// isGenericClass reports a class declared with type parameters.
func isGenericClass(symbol *ast.Symbol) bool {
	for _, declaration := range symbol.Declarations {
		if ast.IsClassDeclaration(declaration) && declaration.AsClassDeclaration().TypeParameters != nil {
			return true
		}
	}
	return false
}

// classRegistrations indexes the program's importable registrations by class type id for the typed class arms; nil
// off scriptc. The first registration of a class wins.
func (sess *Session) classRegistrations() map[string]typefunctions.ClassRegistration {
	if !sess.opts.Target.IsScriptc() || !sess.opts.EmitMode.EmitsTypes() {
		return nil
	}
	var table map[string]typefunctions.ClassRegistration
	// The t/ and h/ modules that import the class both sit one directory under types/.
	moduleDir := filepath.Join(sess.resolveOutDir(), typesSubdir, constants.TypeModuleDir)
	for _, site := range sess.sites {
		registration := site.ClassReg
		if registration == nil || registration.ImportProblem != "" {
			continue
		}
		if _, seen := table[site.ID]; seen {
			continue
		}
		if table == nil {
			table = map[string]typefunctions.ClassRegistration{}
		}
		table[site.ID] = typefunctions.ClassRegistration{
			HasSerialize:   registration.HasSerialize,
			HasDeserialize: registration.HasDeserialize,
			SerializeID:    registration.SerializeID,
			TypeImport:     sess.classTypeImport(site.ID, registration, moduleDir),
		}
	}
	return table
}

// classTypeImport is the type-only import of a registered class for a module in moduleDir: a package specifier as
// written, else the path to the emitted copy of the module that exports it.
func (sess *Session) classTypeImport(typeID string, registration *protocol.ClassRegistration, moduleDir string) string {
	from := registration.ImportFrom
	if filepath.IsAbs(from) {
		target := from
		if sess.opts.SourceTreeOut != "" {
			if rel, err := filepath.Rel(sess.opts.SourceTreeSrc, from); err == nil && !strings.HasPrefix(rel, "..") {
				target = filepath.Join(sess.opts.SourceTreeOut, rel)
			}
		}
		if rel, err := filepath.Rel(moduleDir, target); err == nil {
			from = ensureDotPrefix(filepath.ToSlash(rel))
		}
	}
	local := typefunctions.ClassRef(typeID)
	if registration.ImportName == "default" {
		return "import type " + local + " from " + jsquote.Single(from) + ";"
	}
	return "import type {" + registration.ImportName + " as " + local + "} from " + jsquote.Single(from) + ";"
}

// classRegReplacements rewrite each importable registration's callee to its class's typed register function (target
// scriptc), imported from the `h/<id>` module: the handler then lands in typed slots, never an untyped store.
func (sess *Session) classRegReplacements(sites []protocol.Site) []protocol.Replacement {
	if !sess.opts.Target.IsScriptc() || !sess.opts.EmitMode.EmitsTypes() {
		return nil
	}
	var replacements []protocol.Replacement
	for _, site := range sites {
		registration := site.ClassReg
		if registration == nil || registration.ImportProblem != "" {
			continue
		}
		replacements = append(replacements, protocol.Replacement{
			File:       site.File,
			Start:      registration.CalleeStart,
			End:        registration.CalleeEnd,
			Text:       typefunctions.ClassRegisterRef(site.ID),
			ImportFrom: entrymodules.ImportSpecifier(entrymodules.ClassHandlerDeclKey(site.ID)),
		})
	}
	return replacements
}

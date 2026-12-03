package apimeta

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// GlobalCall is one `addStartMiddlewares` / `addEndMiddlewares` call, read but not yet placed.
type GlobalCall struct {
	Call       *ast.Node
	SourceFile *ast.SourceFile
	Callee     string
	Start      bool
	// Flag is the second argument, `true` when absent.
	Flag    bool
	Members []GlobalMember
	// Problem says why the call cannot be replayed; empty when it can.
	Problem string
}

// GlobalMember is one middleware a global call adds, in the order the call's object lists it.
type GlobalMember struct {
	Key    string
	Member *ChainMember
}

// ReadGlobalCall reads one call's list and flag, through the same order walk and member walk the routes take.
func ReadGlobalCall(typeChecker *checker.Checker, sourceFile *ast.SourceFile, call *ast.Node, callee string) *GlobalCall {
	global := &GlobalCall{Call: call, SourceFile: sourceFile, Callee: callee, Start: callee == AddStartMiddlewaresName, Flag: true}
	arguments := call.AsCallExpression().Arguments.Nodes
	if len(arguments) == 0 {
		global.Problem = "no middlewares are passed"
		return global
	}
	if len(arguments) > 1 {
		switch arguments[1].Kind {
		case ast.KindTrueKeyword:
		case ast.KindFalseKeyword:
			global.Flag = false
		default:
			global.Problem = "the second argument is not a `true` / `false` literal"
			return global
		}
	}
	order, problem := ReadOrder(typeChecker, arguments[0])
	if problem != "" {
		global.Problem = "the list " + problem
		return global
	}
	carrier := ChainParam(typeChecker, call)
	if carrier == nil {
		global.Problem = "the call carries no chain types (an older @mionjs/router declared it)"
		return global
	}
	level, problem := WalkChain(typeChecker, carrier.Routes)
	if problem != "" {
		global.Problem = problem
		return global
	}
	byKey := map[string]*ChainMember{}
	for _, entry := range level.Entries {
		if entry.Member == nil || entry.Member.Type == TypeRoute {
			global.Problem = "`" + entry.Key + "` is not a middleware"
			return global
		}
		byKey[entry.Key] = entry.Member
	}
	if !SameKeys(order.Keys, byKey) {
		global.Problem = "the keys read from source differ from the keys of its type"
		return global
	}
	for _, key := range order.Keys {
		global.Members = append(global.Members, GlobalMember{Key: key, Member: byKey[key]})
	}
	return global
}

// SameKeys: keys, each once, are exactly the keys of byKey.
func SameKeys[V any](keys []string, byKey map[string]V) bool {
	if len(keys) != len(byKey) {
		return false
	}
	for _, key := range keys {
		if _, ok := byKey[key]; !ok {
			return false
		}
	}
	return true
}

// ModuleOrder is the ES module evaluation order of what a module statically imports, itself last: depth first, in
// import order, each module once. Only imports the emitted JS keeps count: a type-only import, or one whose bindings
// are never used as values, evaluates nothing unless `verbatim` (verbatimModuleSyntax) keeps every import as written.
// A dynamic `import()` is not followed.
func ModuleOrder(typeChecker *checker.Checker, root *ast.SourceFile, verbatim bool) []*ast.SourceFile {
	var order []*ast.SourceFile
	seen := map[*ast.SourceFile]bool{}
	var visit func(sourceFile *ast.SourceFile)
	visit = func(sourceFile *ast.SourceFile) {
		if seen[sourceFile] {
			return
		}
		seen[sourceFile] = true
		for _, imported := range staticImports(typeChecker, sourceFile, verbatim) {
			visit(imported)
		}
		order = append(order, sourceFile)
	}
	visit(root)
	return order
}

// staticImports lists the program modules a module's import and re-export statements evaluate, in order.
func staticImports(typeChecker *checker.Checker, sourceFile *ast.SourceFile, verbatim bool) []*ast.SourceFile {
	var out []*ast.SourceFile
	for _, kept := range keptImports(typeChecker, sourceFile, verbatim) {
		if !opaque(kept.module) {
			out = append(out, kept.module)
		}
	}
	return out
}

// keptImport is one module an import or re-export statement the emitted JS keeps evaluates.
type keptImport struct {
	specifier *ast.Node
	module    *ast.SourceFile
}

// opaque: the build reads no statement of the module, a `.d.ts` or a file under node_modules.
func opaque(sourceFile *ast.SourceFile) bool {
	return sourceFile.IsDeclarationFile || strings.Contains(sourceFile.FileName(), "/node_modules/")
}

// moduleStatementKinds names each top-level statement kind: "arm:" kinds can evaluate another module, the rest none.
var moduleStatementKinds = map[ast.Kind]string{
	ast.KindImportDeclaration:          "arm:import",
	ast.KindExportDeclaration:          "arm:re-export",
	ast.KindImportEqualsDeclaration:    "arm:import-require",
	ast.KindBlock:                      "skip: a dynamic import() in it is not followed",
	ast.KindEmptyStatement:             "skip: no code",
	ast.KindVariableStatement:          "skip: a dynamic import() in it is not followed",
	ast.KindExpressionStatement:        "skip: a dynamic import() in it is not followed",
	ast.KindIfStatement:                "skip: a dynamic import() in it is not followed",
	ast.KindDoStatement:                "skip: a dynamic import() in it is not followed",
	ast.KindWhileStatement:             "skip: a dynamic import() in it is not followed",
	ast.KindForStatement:               "skip: a dynamic import() in it is not followed",
	ast.KindForInStatement:             "skip: a dynamic import() in it is not followed",
	ast.KindForOfStatement:             "skip: a dynamic import() in it is not followed",
	ast.KindContinueStatement:          "skip: no import",
	ast.KindBreakStatement:             "skip: no import",
	ast.KindReturnStatement:            "skip: no import at the top level",
	ast.KindWithStatement:              "skip: a dynamic import() in it is not followed",
	ast.KindSwitchStatement:            "skip: a dynamic import() in it is not followed",
	ast.KindLabeledStatement:           "skip: a dynamic import() in it is not followed",
	ast.KindThrowStatement:             "skip: a dynamic import() in it is not followed",
	ast.KindTryStatement:               "skip: a dynamic import() in it is not followed",
	ast.KindDebuggerStatement:          "skip: no import",
	ast.KindFunctionDeclaration:        "skip: runs nothing when the module loads",
	ast.KindClassDeclaration:           "skip: a dynamic import() in it is not followed",
	ast.KindInterfaceDeclaration:       "skip: types only",
	ast.KindTypeAliasDeclaration:       "skip: types only",
	ast.KindEnumDeclaration:            "skip: no import",
	ast.KindModuleDeclaration:          "skip: a namespace's imports are aliases, never modules",
	ast.KindNamespaceExportDeclaration: "skip: types only",
	ast.KindExportAssignment:           "skip: a dynamic import() in it is not followed",
	ast.KindMissingDeclaration:         "skip: a parse error",
}

func keptImports(typeChecker *checker.Checker, sourceFile *ast.SourceFile, verbatim bool) []keptImport {
	var out []keptImport
	resolver := typeChecker.GetEmitResolver()
	if !verbatim {
		// the checker marks an import used only while it checks the file; a checked file returns at once
		typeChecker.GetDiagnostics(context.Background(), sourceFile)
	}
	for _, statement := range sourceFile.Statements.Nodes {
		var specifier *ast.Node
		// one arm per "arm:" row of moduleStatementKinds
		switch statement.Kind {
		case ast.KindImportDeclaration:
			declaration := statement.AsImportDeclaration()
			if clause := declaration.ImportClause; clause != nil && (clause.IsTypeOnly() || !verbatim && !importKept(resolver, clause)) {
				continue
			}
			specifier = declaration.ModuleSpecifier
		case ast.KindExportDeclaration:
			declaration := statement.AsExportDeclaration()
			if declaration.IsTypeOnly || !verbatim && !exportKept(resolver, declaration.ExportClause) {
				continue
			}
			specifier = declaration.ModuleSpecifier
		case ast.KindImportEqualsDeclaration:
			declaration := statement.AsImportEqualsDeclaration()
			reference := declaration.ModuleReference
			if declaration.IsTypeOnly || reference.Kind != ast.KindExternalModuleReference {
				continue
			}
			if !verbatim && !ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport) && !resolver.IsReferencedAliasDeclaration(statement) {
				continue
			}
			specifier = reference.AsExternalModuleReference().Expression
		}
		if specifier == nil {
			continue
		}
		symbol := typeChecker.GetSymbolAtLocation(specifier)
		if symbol == nil {
			continue
		}
		for _, declaration := range symbol.Declarations {
			if declaration.Kind == ast.KindSourceFile {
				out = append(out, keptImport{specifier: specifier, module: declaration.AsSourceFile()})
			}
		}
	}
	return out
}

// OpaqueImport is an import of a module the build cannot scan for start and end calls.
type OpaqueImport struct {
	SourceFile *ast.SourceFile
	Specifier  *ast.Node
}

// OpaqueRouterImports lists the imports, from the given modules, of an opaque module that itself imports
// `@mionjs/router`: its code may add start or end middlewares the build never sees. mion's own packages add none.
func OpaqueRouterImports(typeChecker *checker.Checker, order []*ast.SourceFile, verbatim bool) []OpaqueImport {
	var out []OpaqueImport
	for _, sourceFile := range order {
		for _, kept := range keptImports(typeChecker, sourceFile, verbatim) {
			if opaque(kept.module) && !strings.HasPrefix(kept.specifier.Text(), "@mionjs/") && importsRouter(kept.module) {
				out = append(out, OpaqueImport{SourceFile: sourceFile, Specifier: kept.specifier})
			}
		}
	}
	return out
}

// importsRouter: a statement of the module imports or re-exports from `@mionjs/router` or one of its subpaths.
func importsRouter(sourceFile *ast.SourceFile) bool {
	for _, statement := range sourceFile.Statements.Nodes {
		var specifier *ast.Node
		switch statement.Kind {
		case ast.KindImportDeclaration:
			specifier = statement.AsImportDeclaration().ModuleSpecifier
		case ast.KindExportDeclaration:
			specifier = statement.AsExportDeclaration().ModuleSpecifier
		}
		if specifier != nil && specifier.Kind == ast.KindStringLiteral {
			if text := specifier.Text(); text == RouterModule || strings.HasPrefix(text, RouterModule+"/") {
				return true
			}
		}
	}
	return false
}

// importKept mirrors TypeScript's import elision: the import stays when one binding is used as a value.
func importKept(resolver *checker.EmitResolver, clause *ast.Node) bool {
	if clause.Name() != nil && resolver.IsReferencedAliasDeclaration(clause) {
		return true
	}
	bindings := clause.AsImportClause().NamedBindings
	if bindings == nil {
		return false
	}
	if bindings.Kind == ast.KindNamespaceImport {
		return resolver.IsReferencedAliasDeclaration(bindings)
	}
	for _, element := range bindings.AsNamedImports().Elements.Nodes {
		if resolver.IsReferencedAliasDeclaration(element) {
			return true
		}
	}
	return false
}

// exportKept mirrors TypeScript's re-export elision: `export * from` stays, `export {...} from` when one name is a value.
func exportKept(resolver *checker.EmitResolver, clause *ast.Node) bool {
	if clause == nil || clause.Kind != ast.KindNamedExports {
		return true
	}
	for _, element := range clause.AsNamedExports().Elements.Nodes {
		if resolver.IsValueAliasDeclaration(element) {
			return true
		}
	}
	return false
}

// PlacedGlobals is what one router's start and end lists are built from.
type PlacedGlobals struct {
	// Calls are the proven calls in run order.
	Calls []*GlobalCall
	// Unproven are the calls this router may run that cannot be replayed, each with its reason.
	Unproven []*GlobalCall
}

// PlaceGlobals orders the calls that run before an `initRoutes` call: every call in its module's import closure is
// proven when it is a top-level statement (in the router module, before the router call) or a statement of the
// block that calls `initRoutes`, before it. Calls in a module the closure misses cannot be tied to a router.
// order is the router module's ModuleOrder, closures every router module's, imports the program's kept imports.
// Calls in two or more imported modules lose their order when a module outside the closure imports one of them
// (or a module that reaches one) first: the router module then is not where evaluation starts.
func PlaceGlobals(initCall *ast.Node, initFile *ast.SourceFile, order []*ast.SourceFile, calls []*GlobalCall, closures [][]*ast.SourceFile, imports ModuleImports) PlacedGlobals {
	moduleIndex := map[*ast.SourceFile]int{}
	for index, sourceFile := range order {
		moduleIndex[sourceFile] = index
	}
	type placed struct {
		call       *GlobalCall
		module     int
		inFunction bool
	}
	var proven []placed
	var placedGlobals PlacedGlobals
	for _, global := range calls {
		index, inClosure := moduleIndex[global.SourceFile]
		if !inClosure {
			if !inAnyClosure(global.SourceFile, closures) {
				placedGlobals.Unproven = append(placedGlobals.Unproven, withProblem(global, "it sits in a module no `initRoutes` module imports"))
			}
			continue
		}
		if global.Problem != "" {
			placedGlobals.Unproven = append(placedGlobals.Unproven, global)
			continue
		}
		topLevel := isTopLevelStatement(global.Call)
		switch {
		case topLevel && global.SourceFile != initFile:
			proven = append(proven, placed{call: global, module: index})
		case topLevel && global.Call.Pos() < initCall.Pos():
			proven = append(proven, placed{call: global, module: index})
		case !topLevel && global.SourceFile == initFile && sameBlockBefore(global.Call, initCall):
			proven = append(proven, placed{call: global, module: index, inFunction: true})
		case topLevel:
			placedGlobals.Unproven = append(placedGlobals.Unproven, withProblem(global, "it runs after `initRoutes`"))
		default:
			placedGlobals.Unproven = append(placedGlobals.Unproven, withProblem(global, "it sits inside a function, a branch, a loop or a `try`"))
		}
	}
	callFiles := make([]*ast.SourceFile, 0, len(proven))
	for _, entry := range proven {
		callFiles = append(callFiles, entry.call.SourceFile)
	}
	if pulled := pulledEarly(initFile, order, imports, callFiles); pulled != nil {
		reason := "a module outside the router module's imports also imports `" + path.Base(pulled.FileName()) + "`, so the order its calls run in is not known"
		kept := proven[:0]
		for _, entry := range proven {
			if entry.call.SourceFile == initFile {
				kept = append(kept, entry)
				continue
			}
			placedGlobals.Unproven = append(placedGlobals.Unproven, withProblem(entry.call, reason))
		}
		proven = kept
	}
	slices.SortStableFunc(proven, func(a, b placed) int {
		if a.module != b.module {
			return a.module - b.module
		}
		if a.inFunction != b.inFunction {
			if a.inFunction {
				return 1
			}
			return -1
		}
		return a.call.Call.Pos() - b.call.Call.Pos()
	})
	for _, entry := range proven {
		placedGlobals.Calls = append(placedGlobals.Calls, entry.call)
	}
	return placedGlobals
}

// ModuleImports maps each program module to the program modules its kept imports evaluate, in order.
type ModuleImports map[*ast.SourceFile][]*ast.SourceFile

// ProgramImports reads the kept imports of every given module.
func ProgramImports(typeChecker *checker.Checker, sourceFiles []*ast.SourceFile, verbatim bool) ModuleImports {
	imports := ModuleImports{}
	for _, sourceFile := range sourceFiles {
		imports[sourceFile] = staticImports(typeChecker, sourceFile, verbatim)
	}
	return imports
}

// pulledEarly is the first closure module an outside module imports whose imports reach a module holding calls,
// when the calls sit in two or more modules other than the router module; nil otherwise.
func pulledEarly(initFile *ast.SourceFile, order []*ast.SourceFile, imports ModuleImports, callFiles []*ast.SourceFile) *ast.SourceFile {
	callModules := map[*ast.SourceFile]bool{}
	for _, sourceFile := range callFiles {
		if sourceFile != initFile {
			callModules[sourceFile] = true
		}
	}
	if len(callModules) < 2 {
		return nil
	}
	inClosure := map[*ast.SourceFile]bool{}
	for _, sourceFile := range order {
		inClosure[sourceFile] = true
	}
	for _, module := range order {
		if module == initFile || !reaches(module, callModules, imports, map[*ast.SourceFile]bool{}) {
			continue
		}
		for importer, imported := range imports {
			if !inClosure[importer] && slices.Contains(imported, module) {
				return module
			}
		}
	}
	return nil
}

func reaches(module *ast.SourceFile, targets map[*ast.SourceFile]bool, imports ModuleImports, seen map[*ast.SourceFile]bool) bool {
	if targets[module] {
		return true
	}
	if seen[module] {
		return false
	}
	seen[module] = true
	for _, imported := range imports[module] {
		if reaches(imported, targets, imports, seen) {
			return true
		}
	}
	return false
}

func inAnyClosure(sourceFile *ast.SourceFile, closures [][]*ast.SourceFile) bool {
	for _, closure := range closures {
		if slices.Contains(closure, sourceFile) {
			return true
		}
	}
	return false
}

func withProblem(global *GlobalCall, problem string) *GlobalCall {
	copied := *global
	if copied.Problem == "" {
		copied.Problem = problem
	}
	return &copied
}

// isTopLevelStatement: the call is a whole expression statement of its module.
func isTopLevelStatement(call *ast.Node) bool {
	statement := call.Parent
	return statement != nil && statement.Kind == ast.KindExpressionStatement && statement.Parent != nil && statement.Parent.Kind == ast.KindSourceFile
}

// sameBlockBefore: the call is a whole statement of the function block that holds the `initRoutes` statement, before it.
func sameBlockBefore(call, initCall *ast.Node) bool {
	statement := call.Parent
	if statement == nil || statement.Kind != ast.KindExpressionStatement || statement.Parent == nil || statement.Parent.Kind != ast.KindBlock {
		return false
	}
	block := statement.Parent
	if block.Parent == nil || !ast.IsFunctionLike(block.Parent) {
		return false
	}
	initStatement := initCall
	for initStatement != nil && initStatement.Parent != block {
		initStatement = initStatement.Parent
	}
	return initStatement != nil && statement.End() <= initStatement.Pos()
}

// GlobalList is a start or end list in run order, each key with the middleware it holds.
type GlobalList []GlobalMember

// Replay applies the proven calls to the router's defaults with the spread rules of `router.ts`.
func Replay(start, end GlobalList, calls []*GlobalCall) (GlobalList, GlobalList) {
	for _, global := range calls {
		switch {
		case global.Start && global.Flag:
			start = spread(global.Members, start)
		case global.Start:
			start = spread(start, global.Members)
		case global.Flag:
			end = spread(end, global.Members)
		default:
			end = spread(global.Members, end)
		}
	}
	return start, end
}

// spread mirrors `{...first, ...second}`: first's keys, then second's new ones; a repeated key takes second's value.
func spread(first, second GlobalList) GlobalList {
	out := GlobalList{}
	index := map[string]int{}
	for _, list := range []GlobalList{first, second} {
		for _, member := range list {
			if at, seen := index[member.Key]; seen {
				out[at] = member
				continue
			}
			index[member.Key] = len(out)
			out = append(out, member)
		}
	}
	return out
}

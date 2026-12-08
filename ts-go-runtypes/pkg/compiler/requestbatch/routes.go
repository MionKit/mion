package requestbatch

import (
	"sort"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/apimeta"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
)

// Rejection reasons: rpc-batch-element-unreadable's `{0}` argument, and, prefixed, rpc-batch-mapper-unreadable's.
const (
	reasonRuntimeList  = "the list is built at runtime, not written as an array literal"
	reasonSpread       = "a spread, whose routes are only known at runtime"
	reasonNotRoute     = "an item's type is not the `RouteSubRequest` a route call returns"
	reasonAnyType      = "an item's type is `any` (a bare `let x;` is `any` when `noImplicitAny` is off)"
	reasonIdNotLiteral = "an item's route id type is not a string literal (`string`, `any`, or an annotation that dropped it)"
)

// routeSubRequestName is the interface every route call returns; its Id type argument is the route id.
const routeSubRequestName = "RouteSubRequest"

// routeIdTypeArgument is the `Id` slot of `RouteSubRequest<PH, Id, RA>`.
const routeIdTypeArgument = 1

// itemRouteIds reads an item's routes from its type as written; a cast is trusted: the server runs only compiled batches.
func (scope *fileScope) itemRouteIds(node *ast.Node) ([]string, string) {
	if node == nil {
		return nil, reasonNotRoute
	}
	if node.Kind == ast.KindSpreadElement {
		return nil, reasonSpread
	}
	return scope.typeRouteIds(scope.typeChecker.GetTypeAtLocation(node))
}

// typeRouteIds reads every route id a RouteSubRequest type (or union of them) may run.
func (scope *fileScope) typeRouteIds(itemType *checker.Type) ([]string, string) {
	if itemType == nil {
		return nil, reasonNotRoute
	}
	members := []*checker.Type{itemType}
	if checker.Type_flags(itemType)&checker.TypeFlagsUnion != 0 {
		members = itemType.Types()
	}
	seen := map[string]bool{}
	var ids []string
	for _, member := range members {
		memberIds, reason := scope.routeSubRequestIds(member)
		if reason != "" {
			return nil, reason
		}
		for _, id := range memberIds {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids, ""
}

// tupleElementTypes returns the element types when routesArg has a fixed tuple type (no optional, rest or variadic slots).
func (scope *fileScope) tupleElementTypes(routesArg *ast.Node) ([]*checker.Type, bool) {
	if routesArg == nil {
		return nil, false
	}
	routesType := scope.typeChecker.GetTypeAtLocation(routesArg)
	if routesType == nil || !checker.IsTupleType(routesType) {
		return nil, false
	}
	tuple := routesType.TargetTupleType()
	if checker.TupleType_combinedFlags(tuple)&(checker.ElementFlagsOptional|checker.ElementFlagsVariable) != 0 {
		return nil, false
	}
	return scope.typeChecker.GetTypeArguments(routesType), true
}

// tupleInitElements returns the initializer's array-literal elements when routesArg is an un-reassigned same-file binding.
func (scope *fileScope) tupleInitElements(routesArg *ast.Node, count int) []*ast.Node {
	if routesArg == nil || routesArg.Kind != ast.KindIdentifier {
		return nil
	}
	initializer, reassigned := scope.bindingInitializer(routesArg)
	if reassigned || initializer == nil || initializer.Kind != ast.KindArrayLiteralExpression {
		return nil
	}
	if ast.GetSourceFileOfNode(initializer) != scope.sourceFile {
		return nil
	}
	elements := initializer.AsArrayLiteralExpression().Elements
	if elements == nil || len(elements.Nodes) != count {
		return nil
	}
	for _, element := range elements.Nodes {
		if element == nil || element.Kind == ast.KindSpreadElement {
			return nil
		}
	}
	return elements.Nodes
}

// routeSubRequestIds reads the Id type argument of the client package's RouteSubRequest: a literal or a union of them.
func (scope *fileScope) routeSubRequestIds(routeType *checker.Type) ([]string, string) {
	if checker.Type_flags(routeType)&checker.TypeFlagsAny != 0 {
		return nil, reasonAnyType
	}
	if routeType.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return nil, reasonNotRoute
	}
	symbol := routeType.Symbol()
	if symbol == nil || symbol.Name != routeSubRequestName || !marker.DeclaredInModule(symbol, ClientModule, scope.markerOpts.FS) {
		return nil, reasonNotRoute
	}
	arguments := scope.typeChecker.GetTypeArguments(routeType)
	if len(arguments) <= routeIdTypeArgument {
		return nil, reasonIdNotLiteral
	}
	// The same reader the client-bundle lane uses, so the server table and the bundle agree on every call.
	ids, kind := apimeta.ReadIds(arguments[routeIdTypeArgument])
	if kind != apimeta.IdsLiteral {
		return nil, reasonIdNotLiteral
	}
	return ids, ""
}

// isRouteCall tells a route call from a helper: the proxy types each route as a client-package function type
// (the kind check matters inside the client package's own files, where helpers are declared too).
func (scope *fileScope) isRouteCall(call *ast.Node) bool {
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	signature := checker.Checker_getResolvedSignature(scope.typeChecker, call, nil, 0)
	if signature == nil {
		return false
	}
	declaration := checker.Signature_declaration(signature)
	return declaration != nil && declaration.Kind == ast.KindFunctionType && marker.DeclaringModuleOfNode(declaration, scope.markerOpts.FS) == ClientModule
}

// mappingCall finds the route call holding an item's mappings; a reason marks a mapping seen but unreadable.
// A mapping it cannot see fails at runtime instead (batchIdLiteral).
func (scope *fileScope) mappingCall(item *ast.Node) (*ast.Node, string) {
	unwrapped := unwrap(item)
	if unwrapped == nil {
		return nil, ""
	}
	if scope.isRouteCall(unwrapped) {
		return unwrapped, ""
	}
	if unwrapped.Kind == ast.KindIdentifier {
		return scope.boundMappingCall(unwrapped)
	}
	if scope.reachesMapperCall(unwrapped) {
		return nil, reasonMapperOutsideRouteCall
	}
	return nil, ""
}

// boundMappingCall is mappingCall for an item written as a name.
func (scope *fileScope) boundMappingCall(identifier *ast.Node) (*ast.Node, string) {
	symbol := comptimeargs.ResolveImportAlias(scope.typeChecker, scope.typeChecker.GetSymbolAtLocation(identifier))
	if symbol == nil {
		return nil, ""
	}
	// A redeclared `var` may run any of its initializers.
	if len(symbol.Declarations) > 1 {
		return nil, ""
	}
	for _, declaration := range symbol.Declarations {
		variable := declaration
		for variable != nil && (variable.Kind == ast.KindBindingElement || variable.Kind == ast.KindObjectBindingPattern || variable.Kind == ast.KindArrayBindingPattern) {
			variable = variable.Parent
		}
		if variable == nil || variable.Kind != ast.KindVariableDeclaration {
			continue
		}
		initializer := variableInitializer(variable)
		if scope.writesMapper(symbol, variable) {
			return nil, reasonMappedRouteReassigned
		}
		if len(scope.assignedValues(symbol, variable)) > 0 || initializer == nil {
			return nil, ""
		}
		if variable == declaration && scope.isRouteCall(initializer) {
			return initializer, ""
		}
		if scope.reachesMapperCall(initializer) {
			return nil, reasonMapperOutsideRouteCall
		}
		return nil, ""
	}
	return nil, ""
}

// writesMapper reports whether a reassigned variable's initializer or any later write holds a mapper call.
func (scope *fileScope) writesMapper(symbol *ast.Symbol, declaration *ast.Node) bool {
	writes := scope.assignedValues(symbol, declaration)
	if len(writes) == 0 {
		return false
	}
	for _, value := range append(writes, variableInitializer(declaration)) {
		if value != nil && scope.containsMapperCall(value) {
			return true
		}
	}
	return false
}

// reachesMapperCall is containsMapperCall that also looks one call deep, into a declared helper's body.
func (scope *fileScope) reachesMapperCall(node *ast.Node) bool {
	if scope.containsMapperCall(node) {
		return true
	}
	if node.Kind != ast.KindCallExpression {
		return false
	}
	signature := checker.Checker_getResolvedSignature(scope.typeChecker, node, nil, 0)
	if signature == nil {
		return false
	}
	declaration := checker.Signature_declaration(signature)
	return declaration != nil && declaration.Body() != nil && scope.containsMapperCall(declaration.Body())
}

// containsMapperCall reports whether a branded mapper-factory call sits anywhere under node.
func (scope *fileScope) containsMapperCall(node *ast.Node) bool {
	finder := &mapperCallFinder{scope: scope}
	finder.visit(node)
	return finder.found
}

// mapperCallFinder is containsMapperCall's walk.
type mapperCallFinder struct {
	scope *fileScope
	found bool
}

func (finder *mapperCallFinder) visit(node *ast.Node) bool {
	if finder.found || node == nil {
		return finder.found
	}
	switch node.Kind {
	case ast.KindCallExpression:
		if finder.scope.isMapperFactoryCall(node) {
			finder.found = true
			return true
		}
	}
	node.ForEachChild(finder.visit)
	return finder.found
}

func variableInitializer(declaration *ast.Node) *ast.Node {
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration {
		return nil
	}
	variableDecl := declaration.AsVariableDeclaration()
	if variableDecl == nil || variableDecl.Initializer == nil {
		return nil
	}
	return unwrap(variableDecl.Initializer)
}

// bindingInitializer: reassigned means the initializer may not be what runs; nil and not reassigned is unreadable.
func (scope *fileScope) bindingInitializer(identifier *ast.Node) (initializer *ast.Node, reassigned bool) {
	symbol := comptimeargs.ResolveImportAlias(scope.typeChecker, scope.typeChecker.GetSymbolAtLocation(identifier))
	if symbol == nil {
		return nil, false
	}
	for _, declaration := range symbol.Declarations {
		initializer := variableInitializer(declaration)
		if initializer == nil {
			continue
		}
		if len(scope.assignedValues(symbol, declaration)) > 0 {
			return nil, true
		}
		return initializer, false
	}
	return nil, false
}

// assignedValues lists every write to a non-const variable, since the extractor reads only initializers. Only its
// own module can write it, so the declaring file is scanned once and memoised.
func (scope *fileScope) assignedValues(symbol *ast.Symbol, declaration *ast.Node) []*ast.Node {
	if declaration.Parent != nil && declaration.Parent.Flags&ast.NodeFlagsConst != 0 {
		return nil
	}
	declaringFile := ast.GetSourceFileOfNode(declaration)
	if declaringFile == nil {
		return nil
	}
	writes, ok := scope.assignedSymbols[declaringFile]
	if !ok {
		writes = scope.collectAssignments(declaringFile)
		scope.assignedSymbols[declaringFile] = writes
	}
	return writes[symbol]
}

// collectAssignments maps each symbol a file assigns, increments or for-in / for-of iterates with to its written values.
func (scope *fileScope) collectAssignments(sourceFile *ast.SourceFile) map[*ast.Symbol][]*ast.Node {
	writes := map[*ast.Symbol][]*ast.Node{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node == nil {
			return false
		}
		if node.Kind == ast.KindIdentifier && node.Parent != nil && ast.IsAssignmentTarget(node) {
			var symbol *ast.Symbol
			if node.Parent.Kind == ast.KindShorthandPropertyAssignment {
				symbol = checker.Checker_GetShorthandAssignmentValueSymbol(scope.typeChecker, node.Parent)
			} else {
				symbol = scope.typeChecker.GetSymbolAtLocation(node)
			}
			if symbol != nil {
				writes[symbol] = append(writes[symbol], writtenValue(node))
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return writes
}

// writtenValue is the expression a write to target stores; an increment answers itself.
func writtenValue(target *ast.Node) *ast.Node {
	write := ast.GetAssignmentTarget(target)
	if write == nil {
		return target
	}
	switch write.Kind {
	case ast.KindBinaryExpression:
		return write.AsBinaryExpression().Right
	case ast.KindForInStatement:
		return write.AsForInOrOfStatement().Expression
	case ast.KindForOfStatement:
		return write.AsForInOrOfStatement().Expression
	}
	return write
}

// calleeSymbol resolves `f` or `ns.f` to the symbol it ultimately names, import aliases skipped.
func (scope *fileScope) calleeSymbol(callee *ast.Node) *ast.Symbol {
	callee = unwrap(callee)
	if callee == nil {
		return nil
	}
	if callee.Kind == ast.KindPropertyAccessExpression {
		callee = callee.AsPropertyAccessExpression().Name()
	}
	if callee == nil {
		return nil
	}
	symbol := scope.typeChecker.GetSymbolAtLocation(callee)
	if symbol == nil {
		return nil
	}
	if resolved := checker.SkipAlias(symbol, scope.typeChecker); resolved != nil {
		return resolved
	}
	return symbol
}

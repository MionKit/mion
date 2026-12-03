package apimeta

import (
	"path"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The router functions whose calls the chain pass reads, matched by the name of their resolved declaration.
const (
	AddStartMiddlewaresName = "addStartMiddlewares"
	AddEndMiddlewaresName   = "addEndMiddlewares"
)

// The raw parameter verdicts a raw member carries in chain.json.
const (
	RawParamNone  = "none"
	RawParamClass = "class"
	RawParamLoose = "loose"
)

// The places a member can name a loose type outside its type ids.
const (
	LooseSlotRawRequest  = "rawRequest"
	LooseSlotRawResponse = "rawResponse"
	LooseSlotContext     = "context"
)

// LooseSlot is one place a member names `any` / `unknown`, with the type as the checker prints it.
type LooseSlot struct {
	Slot string `json:"slot"`
	Text string `json:"text"`
}

// ChainMember is one member a ChainApi type declares: the public Method facts plus the chain-only ones.
type ChainMember struct {
	*Method
	OnDemand      bool
	HandlerParams int
	ReturnsError  bool
	// RawRequestType / RawResponseType are set on a raw member only.
	RawRequestType  string
	RawResponseType string
	Loose           []LooseSlot
}

// ChainLevel is one level of a routes object in the type's key order; order from source is chainorder.go's job.
type ChainLevel struct {
	Pointer []string
	Entries []ChainEntry
}

// ChainEntry is a member or a group, keyed as in the routes object.
type ChainEntry struct {
	Key    string
	Member *ChainMember
	Group  *ChainLevel
}

// ChainCarrier is the type-only `chainTypes` parameter of `initRoutes` / `add*Middlewares`, read off the resolved signature.
type ChainCarrier struct {
	Routes *checker.Type
	Router *checker.Type
	Shared *checker.Type
}

// RouterCalls returns every call in sourceFile whose resolved signature is the router package's function `name`,
// whatever the callee looks like: `mion.initRoutes`, a destructured `initRoutes`, a renamed binding.
func RouterCalls(typeChecker *checker.Checker, markerOpts marker.Options, sourceFile *ast.SourceFile, name string) []*ast.Node {
	if !strings.Contains(sourceFile.Text(), name) {
		return nil
	}
	var out []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node == nil {
			return false
		}
		if node.Kind == ast.KindCallExpression && isRouterFunctionCall(typeChecker, markerOpts, node, name) {
			out = append(out, node)
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return out
}

func isRouterFunctionCall(typeChecker *checker.Checker, markerOpts marker.Options, call *ast.Node, name string) bool {
	signature := checker.Checker_getResolvedSignature(typeChecker, call, nil, 0)
	if signature == nil {
		return false
	}
	declaration := checker.Signature_declaration(signature)
	if declaration == nil {
		return false
	}
	declName := declaration.Name()
	if declName == nil || declName.Kind != ast.KindIdentifier || declName.Text() != name {
		return false
	}
	return marker.DeclaringModuleOfNode(declaration, markerOpts.FS) == RouterModule
}

// InitRoutesApiType is the instantiated PublicApi an `initRoutes` call returns.
func InitRoutesApiType(typeChecker *checker.Checker, call *ast.Node) *checker.Type {
	signature := checker.Checker_getResolvedSignature(typeChecker, call, nil, 0)
	if signature == nil {
		return nil
	}
	return checker.Checker_getReturnTypeOfSignature(typeChecker, signature)
}

// ChainTypesParamName names the type-only carrier parameter of `initRoutes` and the two global middleware functions.
const ChainTypesParamName = "chainTypes"

// ChainParam reads the carrier parameter of a router call: the one named ChainTypesParamName, its type holding
// `routes` and `router`. The name, not the shape, picks it: a routes object may have groups called routes and router.
func ChainParam(typeChecker *checker.Checker, call *ast.Node) *ChainCarrier {
	signature := checker.Checker_getResolvedSignature(typeChecker, call, nil, 0)
	if signature == nil {
		return nil
	}
	for _, parameter := range checker.Signature_parameters(signature) {
		if parameter.Name != ChainTypesParamName {
			continue
		}
		paramType := typeChecker.GetTypeOfSymbol(parameter)
		if paramType == nil {
			continue
		}
		paramType = typeChecker.GetNonNullableType(paramType)
		routes := typeChecker.GetTypeOfPropertyOfType(paramType, "routes")
		router := typeChecker.GetTypeOfPropertyOfType(paramType, "router")
		if routes == nil || router == nil {
			continue
		}
		carrier := &ChainCarrier{Routes: typeChecker.GetNonNullableType(routes), Router: typeChecker.GetNonNullableType(router)}
		if shared := typeChecker.GetTypeOfPropertyOfType(paramType, "shared"); shared != nil {
			carrier.Shared = typeChecker.GetNonNullableType(shared)
		}
		return carrier
	}
	return nil
}

// chainEntryKind is what one property of a ChainApi level is.
type chainEntryKind int

const (
	chainEntryRefused chainEntryKind = iota
	chainEntryRoute
	chainEntryMiddleware
	chainEntryHeadersMiddleware
	chainEntryRawMiddleware
	chainEntryGroup
)

// WalkChain reads a ChainApi type into levels of members by key; problem names what the build cannot read.
func WalkChain(typeChecker *checker.Checker, chainApiType *checker.Type) (*ChainLevel, string) {
	if chainApiType == nil {
		return nil, "the routes type is missing"
	}
	if checker.IsTypeAny(chainApiType) {
		return nil, "the routes type is `any`"
	}
	walker := &chainWalker{tree: &treeWalker{typeChecker: typeChecker, tree: &Tree{ById: map[string]*Method{}, Checker: typeChecker}}}
	return walker.level(chainApiType, nil, 0)
}

type chainWalker struct {
	tree *treeWalker
}

func (walker *chainWalker) checker() *checker.Checker { return walker.tree.typeChecker }

func (walker *chainWalker) level(levelType *checker.Type, pointer []string, nestLevel int) (*ChainLevel, string) {
	typeChecker := walker.checker()
	if flags := checker.Type_flags(levelType); flags&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsTypeParameter) != 0 {
		return nil, "`" + LevelName(pointer) + "` is typed `" + typeChecker.TypeToString(levelType) + "`"
	}
	if len(typeChecker.GetIndexInfosOfType(levelType)) > 0 {
		return nil, "`" + LevelName(pointer) + "` is a widened `Routes` type (" + typeChecker.TypeToString(levelType) + ")"
	}
	level := &ChainLevel{Pointer: pointer}
	for _, property := range typeChecker.GetPropertiesOfType(levelType) {
		if strings.HasPrefix(property.Name, symbolKeyPrefix) {
			continue
		}
		memberPointer := append(append([]string(nil), pointer...), property.Name)
		entry, problem := walker.visitEntry(typeChecker.GetTypeOfSymbol(property), property.Name, memberPointer, nestLevel)
		if problem != "" {
			return nil, problem
		}
		level.Entries = append(level.Entries, entry)
	}
	return level, ""
}

// LevelName is a level's pointer as an id, `*` for the root.
func LevelName(pointer []string) string {
	if len(pointer) == 0 {
		return "*"
	}
	return strings.Join(pointer, "/")
}

// entryKind reads what a property of a ChainApi level is from its type alone.
func (walker *chainWalker) entryKind(entryType *checker.Type) chainEntryKind {
	if entryType == nil {
		return chainEntryRefused
	}
	if walker.tree.isMethod(entryType) {
		typeChecker := walker.checker()
		number, _ := literalNumber(typeChecker, typeChecker.GetTypeOfPropertyOfType(entryType, "type"))
		switch number {
		case TypeRoute:
			return chainEntryRoute
		case TypeMiddleware:
			return chainEntryMiddleware
		case TypeHeadersMiddleware:
			return chainEntryHeadersMiddleware
		case TypeRawMiddleware:
			return chainEntryRawMiddleware
		}
		return chainEntryRefused
	}
	if checker.Type_flags(entryType)&checker.TypeFlagsObject != 0 {
		return chainEntryGroup
	}
	return chainEntryRefused
}

func literalNumber(typeChecker *checker.Checker, valueType *checker.Type) (int, bool) {
	value, ok := comptimeargs.TypeLiteralValue(typeChecker, valueType, comptimeargs.TypeValueOptions{}).(float64)
	return int(value), ok
}

// visitEntry is the one dispatch over the handler kinds a routes object holds.
func (walker *chainWalker) visitEntry(entryType *checker.Type, key string, pointer []string, nestLevel int) (ChainEntry, string) {
	id := strings.Join(pointer, "/")
	// a union of handlers differs per branch (sync or async, params): the build cannot tell which one runs
	if entryType != nil && walker.isHandlerUnion(entryType) {
		return ChainEntry{}, "`" + id + "` is one of several handlers (" + walker.checker().TypeToString(entryType) + "); give it one handler type"
	}
	switch walker.entryKind(entryType) {
	case chainEntryRoute, chainEntryMiddleware, chainEntryHeadersMiddleware:
		member, problem := walker.visitTypedMember(entryType, id, pointer, nestLevel)
		return ChainEntry{Key: key, Member: member}, problem
	case chainEntryRawMiddleware:
		member, problem := walker.visitRawMember(entryType, id, pointer, nestLevel)
		return ChainEntry{Key: key, Member: member}, problem
	case chainEntryGroup:
		group, problem := walker.level(entryType, pointer, nestLevel+1)
		return ChainEntry{Key: key, Group: group}, problem
	}
	return ChainEntry{}, "`" + id + "` is neither a route, a middleware nor a group of routes (" + walker.checker().TypeToString(entryType) + ")"
}

// isHandlerUnion: the entry, or the handler it carries, is a union.
func (walker *chainWalker) isHandlerUnion(entryType *checker.Type) bool {
	typeChecker := walker.checker()
	if typeChecker.GetNonNullableType(entryType).IsUnion() {
		return true
	}
	handler := typeChecker.GetTypeOfPropertyOfType(entryType, "handler")
	return handler != nil && typeChecker.GetNonNullableType(handler).IsUnion()
}

func (walker *chainWalker) visitTypedMember(entryType *checker.Type, id string, pointer []string, nestLevel int) (*ChainMember, string) {
	method, problem := walker.tree.method(entryType, id, pointer, nestLevel, false)
	if problem != "" {
		return nil, problem
	}
	return walker.memberFacts(entryType, method), ""
}

func (walker *chainWalker) visitRawMember(entryType *checker.Type, id string, pointer []string, nestLevel int) (*ChainMember, string) {
	method, problem := walker.tree.method(entryType, id, pointer, nestLevel, true)
	if problem != "" {
		return nil, problem
	}
	member := walker.memberFacts(entryType, method)
	var parameters []*ast.Symbol
	if signature := walker.handlerSignature(entryType); signature != nil {
		parameters = checker.Signature_parameters(signature)
	}
	member.RawRequestType = walker.rawParam(member, parameters, 1, LooseSlotRawRequest)
	member.RawResponseType = walker.rawParam(member, parameters, 2, LooseSlotRawResponse)
	return member, ""
}

// memberFacts reads what every kind carries from the handler's resolved signature.
func (walker *chainWalker) memberFacts(entryType *checker.Type, method *Method) *ChainMember {
	typeChecker := walker.checker()
	member := &ChainMember{Method: method, Loose: []LooseSlot{}}
	if onDemand := typeChecker.GetTypeOfPropertyOfType(entryType, "onDemand"); onDemand != nil {
		member.OnDemand = typeChecker.TypeToString(onDemand) == "true"
	}
	signature := walker.handlerSignature(entryType)
	if signature == nil {
		return member
	}
	parameters := checker.Signature_parameters(signature)
	member.HandlerParams = len(parameters)
	member.ReturnsError = walker.returnsError(checker.Checker_getReturnTypeOfSignature(typeChecker, signature))
	if len(parameters) > 0 {
		contextType := typeChecker.GetTypeOfSymbol(parameters[0])
		if isLoose(contextType) {
			member.Loose = append(member.Loose, LooseSlot{Slot: LooseSlotContext, Text: typeChecker.TypeToString(contextType)})
		} else if shared := typeChecker.GetTypeOfPropertyOfType(contextType, "shared"); isLoose(shared) {
			member.Loose = append(member.Loose, LooseSlot{Slot: LooseSlotContext, Text: typeChecker.TypeToString(contextType)})
		}
	}
	return member
}

// rawParam reads a raw handler's request or response parameter, listing a loose one.
func (walker *chainWalker) rawParam(member *ChainMember, parameters []*ast.Symbol, index int, slot string) string {
	if index >= len(parameters) {
		return RawParamNone
	}
	typeChecker := walker.checker()
	paramType := typeChecker.GetTypeOfSymbol(parameters[index])
	if isLoose(paramType) {
		member.Loose = append(member.Loose, LooseSlot{Slot: slot, Text: typeChecker.TypeToString(paramType)})
		return RawParamLoose
	}
	return RawParamClass
}

// handlerSignature is the first call signature of the member's `handler` type.
func (walker *chainWalker) handlerSignature(entryType *checker.Type) *checker.Signature {
	if entryType == nil {
		return nil
	}
	typeChecker := walker.checker()
	handlerType := typeChecker.GetTypeOfPropertyOfType(entryType, "handler")
	if handlerType == nil {
		return nil
	}
	signatures := checker.Checker_getSignaturesOfType(typeChecker, handlerType, checker.SignatureKindCall)
	if len(signatures) == 0 {
		return nil
	}
	return signatures[0]
}

// isLoose is the `any` / `unknown` flag, inferred or written: what matters is what the type is.
func isLoose(tsType *checker.Type) bool {
	return tsType != nil && checker.Type_flags(tsType)&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0
}

// returnsError reports whether a handler's return type, promise unwrapped, has an error member.
func (walker *chainWalker) returnsError(returnType *checker.Type) bool {
	if returnType == nil {
		return false
	}
	typeChecker := walker.checker()
	if awaited := checker.Checker_getAwaitedType(typeChecker, returnType); awaited != nil {
		returnType = awaited
	}
	members := []*checker.Type{returnType}
	if returnType.IsUnion() {
		members = returnType.Types()
	}
	return slices.ContainsFunc(members, func(member *checker.Type) bool { return walker.isErrorClass(member, 0) })
}

// maxErrorDepth bounds the base-class climb.
const maxErrorDepth = 32

// isErrorClass climbs the class bases to core's RpcError or the global Error.
func (walker *chainWalker) isErrorClass(tsType *checker.Type, depth int) bool {
	if tsType == nil || depth > maxErrorDepth || checker.Type_flags(tsType)&checker.TypeFlagsObject == 0 {
		return false
	}
	if symbol := tsType.Symbol(); symbol != nil && isErrorSymbol(symbol) {
		return true
	}
	target := tsType
	if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 && tsType.Target() != nil {
		target = tsType.Target()
	}
	if target.ObjectFlags()&checker.ObjectFlagsClassOrInterface == 0 {
		return false
	}
	for _, base := range checker.Checker_getBaseTypes(walker.checker(), target) {
		if walker.isErrorClass(base, depth+1) {
			return true
		}
	}
	return false
}

// isErrorSymbol matches core's RpcError, or the default lib's Error.
func isErrorSymbol(symbol *ast.Symbol) bool {
	for _, declaration := range symbol.Declarations {
		switch symbol.Name {
		case "RpcError":
			if strings.HasPrefix(marker.DeclaringModuleOfNode(declaration, nil), coreModule) {
				return true
			}
		case "Error":
			if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile != nil && sourceFile.IsDeclarationFile &&
				strings.HasPrefix(path.Base(sourceFile.FileName()), "lib.") {
				return true
			}
		}
	}
	return false
}

// SharedLoose reports whether the `ctx.shared` type is loose, or one of its members is.
func SharedLoose(typeChecker *checker.Checker, sharedType *checker.Type) bool {
	if sharedType == nil {
		return false
	}
	if isLoose(sharedType) {
		return true
	}
	for _, property := range typeChecker.GetPropertiesOfType(sharedType) {
		if isLoose(typeChecker.GetTypeOfSymbol(property)) {
			return true
		}
	}
	return false
}

// ParamsFacts are what the runtime reads off a params tuple's reflection row (core's getParamsFromRunType).
type ParamsFacts struct {
	Count    int
	Required int
	Names    []string
	Rest     bool
}

// ReadParamsFacts mirrors getParamsFromRunType: a tuple's members, else one optional rest slot.
func ReadParamsFacts(params *reflection.RunType, nodes map[string]*reflection.RunType) ParamsFacts {
	root := reflection.ResolveRef(params, nodes)
	if root == nil || root.Kind != reflection.KindTuple {
		return ParamsFacts{Count: 1, Names: []string{""}, Rest: true}
	}
	facts := ParamsFacts{Names: []string{}}
	for _, child := range root.Children {
		member := reflection.ResolveRef(child, nodes)
		if member == nil {
			continue
		}
		inner := reflection.ResolveRef(member.Child, nodes)
		rest := member.Kind == reflection.KindRest || (inner != nil && inner.Kind == reflection.KindRest) || slices.Contains(member.Flags, "rest")
		facts.Count++
		facts.Names = append(facts.Names, member.Name)
		if !member.Optional && !rest {
			facts.Required++
		}
		facts.Rest = rest
	}
	return facts
}

// HasReturnData mirrors runTypeHasData: anything but void, never and undefined.
func HasReturnData(returnType *reflection.RunType, nodes map[string]*reflection.RunType) bool {
	root := reflection.ResolveRef(returnType, nodes)
	if root == nil {
		return true
	}
	return root.Kind != reflection.KindVoid && root.Kind != reflection.KindNever && root.Kind != reflection.KindUndefined
}

// HeaderNames mirrors getHeaderNamesFromRunType: the names of a HeadersSubset, searched through a union; nil for none.
func HeaderNames(runType *reflection.RunType, nodes map[string]*reflection.RunType) []string {
	root := reflection.ResolveRef(runType, nodes)
	if root == nil {
		return nil
	}
	if root.Kind == reflection.KindUnion {
		for _, member := range root.Children {
			if names := HeaderNames(member, nodes); names != nil {
				return names
			}
		}
		return nil
	}
	if root.Kind != reflection.KindClass || root.TypeName != "HeadersSubset" {
		return nil
	}
	names := []string{}
	for _, child := range root.Children {
		prop := reflection.ResolveRef(child, nodes)
		if prop == nil || prop.Name != "headers" {
			continue
		}
		headers := reflection.ResolveRef(prop.Child, nodes)
		if headers == nil {
			return names
		}
		for _, header := range headers.Children {
			if headerProp := reflection.ResolveRef(header, nodes); headerProp != nil && headerProp.Name != "" {
				names = append(names, headerProp.Name)
			}
		}
		return names
	}
	return names
}

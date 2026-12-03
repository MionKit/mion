package resolver

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/jsonsize"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/apimeta"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// chain.json: every member and every route's ordered chain of each `initRoutes` call, server only. It never feeds a
// type id, a fn hash, the build version or the disk cache key: the pass only reads ids the marker sites assigned.

// ChainFileKind / ChainFileVersion head the file.
const (
	ChainFileKind    = "chain"
	ChainFileVersion = 1
)

// ChainFile is chain.json: one entry per `initRoutes` call, in file then position order.
type ChainFile struct {
	Kind    string        `json:"kind"`
	Version int           `json:"version"`
	Routers []ChainRouter `json:"routers"`
}

// ChainRouter is one `initRoutes` call. Complete says the order and the members are known; a loose type never changes it.
type ChainRouter struct {
	File     string                    `json:"file"`
	Complete bool                      `json:"complete"`
	Router   ChainRouterOptions        `json:"router"`
	Start    []string                  `json:"start"`
	End      []string                  `json:"end"`
	Members  map[string]ChainMemberRow `json:"members"`
	Routes   map[string]ChainRouteRow  `json:"routes"`
	NotFound map[string][]string       `json:"notFound"`
	Unproven []ChainUnproven           `json:"unproven"`
}

// ChainRouterOptions are the router options a chain depends on; null where the type holds no literal.
type ChainRouterOptions struct {
	BasePath          *string  `json:"basePath"`
	Suffix            *string  `json:"suffix"`
	PathTransform     bool     `json:"pathTransform"`
	SharedDataFactory bool     `json:"sharedDataFactory"`
	AlwaysAwait       *bool    `json:"alwaysAwait"`
	MaxBodySizeFactor *float64 `json:"maxBodySizeFactor"`
	ReleaseRawBody    *bool    `json:"releaseRawBody"`
	Widened           []string `json:"widened"`
	SharedLoose       bool     `json:"sharedLoose"`
}

// ChainMemberRow is one member; a raw middleware carries RawFacts, every other kind TypedFacts.
type ChainMemberRow struct {
	Type             int                 `json:"type"`
	Pointer          []string            `json:"pointer"`
	NestLevel        int                 `json:"nestLevel"`
	Internal         bool                `json:"internal"`
	IsAsync          bool                `json:"isAsync"`
	IsPublic         bool                `json:"isPublic"`
	OnDemand         bool                `json:"onDemand"`
	HandlerParams    int                 `json:"handlerParams"`
	ReturnsError     bool                `json:"returnsError"`
	Loose            []apimeta.LooseSlot `json:"loose"`
	Options          map[string]any      `json:"options"`
	WidenedOptions   []string            `json:"widenedOptions"`
	*ChainRawFacts                       // raw middlewares only
	*ChainTypedFacts                     // routes and typed middlewares only
}

// ChainRawFacts: a raw middleware is not part of the JSON types, so it has no type id.
type ChainRawFacts struct {
	RawRequestType  string `json:"rawRequestType"`
	RawResponseType string `json:"rawResponseType"`
}

// ChainTypedFacts are what the runtime reads off the reflection rows; the ids are null on mion's internal routes,
// whose ids live in the router package's own build.
type ChainTypedFacts struct {
	ParamsId           *string  `json:"paramsId"`
	ReturnId           *string  `json:"returnId"`
	HeadersId          *string  `json:"headersId"`
	ParamsCount        int      `json:"paramsCount"`
	ParamsRequired     int      `json:"paramsRequired"`
	ParamNames         []string `json:"paramNames"`
	ParamsRest         bool     `json:"paramsRest"`
	HasReturnData      bool     `json:"hasReturnData"`
	HeaderNames        []string `json:"headerNames"`
	ReturnHeaderNames  []string `json:"returnHeaderNames"`
	ParamsJsonMaxBytes *int     `json:"paramsJsonMaxBytes"`
}

// ChainRouteRow is one route's chain; Path and DeclaredBodySize are null when the build cannot know them.
type ChainRouteRow struct {
	Path             *string  `json:"path"`
	RouteIndex       int      `json:"routeIndex"`
	Methods          []string `json:"methods"`
	DeclaredBodySize *int     `json:"declaredBodySize"`
}

// ChainUnproven is one finding that makes a router incomplete.
type ChainUnproven struct {
	Code   string `json:"code"`
	Id     string `json:"id"`
	Reason string `json:"reason"`
}

// Render writes the file with sorted keys and a final newline, like the manifests.
func (file *ChainFile) Render() string {
	var buffer strings.Builder
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(file)
	text := []byte(buffer.String())
	if err != nil {
		panic("resolver: rendering chain.json: " + err.Error())
	}
	var sorted any
	if err := json.Unmarshal(text, &sorted); err != nil {
		panic("resolver: rendering chain.json: " + err.Error())
	}
	buffer.Reset()
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(sorted); err != nil {
		panic("resolver: rendering chain.json: " + err.Error())
	}
	return buffer.String()
}

// ####### mion's own members, mirrored from @mionjs/router (a parity case pins this table against it) #######

const (
	deserializeRequestId = "mionDeserializeRequest"
	serializeResponseId  = "mionSerializeResponse"
	notFoundId           = "mion@notFound"
	batchNotFoundId      = "mion@batchNotFound"
	thrownErrorsId       = "@thrownErrors"
	platformErrorId      = "mion@platformError"
	batchRouteKey        = "mion-batch"
	maxRouteNesting      = 10
	minChainBodySize     = 64
)

// Router option defaults, mirrored from DEFAULT_ROUTE_OPTIONS (packages/rpc-router/src/constants.ts).
const (
	defaultBasePath          = ""
	defaultSuffix            = ""
	defaultAlwaysAwait       = true
	defaultMaxBodySizeFactor = 2.0
	defaultReleaseRawBody    = true
)

// internalRaw is one of mion's raw members; the static router replaces them, so no loose type is listed for them.
func internalRaw(id string, alwaysRun bool, handlerParams int, returnsError bool) ChainMemberRow {
	return ChainMemberRow{Type: apimeta.TypeRawMiddleware, Pointer: []string{id}, Internal: true, HandlerParams: handlerParams,
		ReturnsError: returnsError, Loose: []apimeta.LooseSlot{}, Options: map[string]any{"alwaysRun": alwaysRun}, WidenedOptions: []string{},
		ChainRawFacts: &ChainRawFacts{RawRequestType: apimeta.RawParamNone, RawResponseType: apimeta.RawParamNone}}
}

// internalRoute is one of mion's two routes: no params, data returned, the built-in parser pinned.
func internalRoute(id string, returnsError bool, sanitizeParams any) ChainMemberRow {
	options := map[string]any{"alwaysRun": false, "parser": map[string]any{"params": "clone", "return": "clone"}}
	if sanitizeParams != nil {
		options["sanitizeParams"] = sanitizeParams
	}
	return ChainMemberRow{Type: apimeta.TypeRoute, Pointer: []string{id}, Internal: true, IsPublic: true, HandlerParams: 1,
		ReturnsError: returnsError, Loose: []apimeta.LooseSlot{}, Options: options, WidenedOptions: []string{},
		ChainTypedFacts: &ChainTypedFacts{ParamNames: []string{}, HasReturnData: true, HeaderNames: []string{}, ReturnHeaderNames: []string{}}}
}

// ####### the pass #######

// chainBuild is the per-program state of one chain.json build.
type chainBuild struct {
	sess        *Session
	typeChecker *checker.Checker
	globals     []*apimeta.GlobalCall
	closures    [][]*ast.SourceFile
	imports     apimeta.ModuleImports
	verbatim    bool
	baseDir     string
}

// chainInit is one `initRoutes` call.
type chainInit struct {
	call       *ast.Node
	sourceFile *ast.SourceFile
	// order is the router module's ES evaluation order, itself last.
	order []*ast.SourceFile
}

// buildChainFile builds chain.json for every `initRoutes` call of the program; nil when there is none.
func (sess *Session) buildChainFile() (*ChainFile, []diagnostics.Diagnostic) {
	if sess.Program == nil || sess.Program.TS == nil || !sess.importsRouter() {
		return nil, nil
	}
	build := &chainBuild{sess: sess, typeChecker: sess.checker, baseDir: sess.chainBaseDir()}
	var inits []chainInit
	var programFiles []*ast.SourceFile
	for _, sourceFile := range sess.Program.TS.SourceFiles() {
		if sourceFile == nil || sourceFile.IsDeclarationFile || strings.Contains(sourceFile.FileName(), "/node_modules/") {
			continue
		}
		programFiles = append(programFiles, sourceFile)
		for _, call := range apimeta.RouterCalls(sess.checker, sess.marker, sourceFile, apimeta.InitRoutesName) {
			inits = append(inits, chainInit{call: call, sourceFile: sourceFile})
		}
		for _, callee := range []string{apimeta.AddStartMiddlewaresName, apimeta.AddEndMiddlewaresName} {
			for _, call := range apimeta.RouterCalls(sess.checker, sess.marker, sourceFile, callee) {
				build.globals = append(build.globals, apimeta.ReadGlobalCall(sess.checker, sourceFile, call, callee))
			}
		}
	}
	if len(inits) == 0 {
		return nil, nil
	}
	sort.SliceStable(inits, func(i, j int) bool {
		if inits[i].sourceFile != inits[j].sourceFile {
			return build.relative(inits[i].sourceFile) < build.relative(inits[j].sourceFile)
		}
		return inits[i].call.Pos() < inits[j].call.Pos()
	})
	verbatim := false
	if options := sess.Program.TS.Options(); options != nil {
		verbatim = options.VerbatimModuleSyntax.IsTrue()
	}
	build.verbatim = verbatim
	build.imports = apimeta.ProgramImports(sess.checker, programFiles, verbatim)
	for index := range inits {
		inits[index].order = apimeta.ModuleOrder(sess.checker, inits[index].sourceFile, verbatim)
		build.closures = append(build.closures, inits[index].order)
	}
	file := &ChainFile{Kind: ChainFileKind, Version: ChainFileVersion, Routers: []ChainRouter{}}
	var diags []diagnostics.Diagnostic
	for _, init := range inits {
		router, routerDiags := build.router(init)
		file.Routers = append(file.Routers, router)
		diags = append(diags, routerDiags...)
	}
	return file, diags
}

// chainBaseDir is what `file` is relative to: the tsconfig directory, else the program's.
func (sess *Session) chainBaseDir() string {
	if sess.opts.TsconfigPath != "" {
		return filepath.Dir(sess.opts.TsconfigPath)
	}
	return sess.Program.Cwd
}

func (build *chainBuild) relative(sourceFile *ast.SourceFile) string {
	name := sourceFile.FileName()
	if build.baseDir != "" {
		if rel, err := filepath.Rel(build.baseDir, name); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(name)
}

// routerBuild is the state of one router while its chains are assembled.
type routerBuild struct {
	*chainBuild
	init           chainInit
	out            *ChainRouter
	diags          []diagnostics.Diagnostic
	options        ChainRouterOptions
	routeNames     map[string]bool
	middlewares    map[string]bool
	routerLiterals map[string]any
	// listsUnproven: a start or end list is not known, so no chain is.
	listsUnproven bool
	// unprovenIds are members whose facts or order are not proven: a chain holding one is left out of routes.
	unprovenIds map[string]bool
	jsonMax     map[string]*int
}

func (build *chainBuild) router(init chainInit) (ChainRouter, []diagnostics.Diagnostic) {
	router := &routerBuild{chainBuild: build, init: init, routeNames: map[string]bool{}, middlewares: map[string]bool{}, unprovenIds: map[string]bool{}, jsonMax: map[string]*int{}}
	router.out = &ChainRouter{File: build.relative(init.sourceFile), Complete: true, Members: map[string]ChainMemberRow{},
		Routes: map[string]ChainRouteRow{}, NotFound: map[string][]string{}, Unproven: []ChainUnproven{}, Start: []string{}, End: []string{}}
	router.assemble()
	router.out.Router = router.options
	return *router.out, router.diags
}

func (router *routerBuild) site() diagnostics.Site {
	return textpos.NodeSite(router.init.sourceFile.FileName(), router.init.sourceFile, router.init.call)
}

// unproven records a finding, reports it once and marks the router incomplete.
func (router *routerBuild) unproven(code, id, reason string, args ...string) {
	router.unprovenAt(router.site(), code, id, reason, args...)
}

func (router *routerBuild) unprovenAt(site diagnostics.Site, code, id, reason string, args ...string) {
	router.out.Complete = false
	router.out.Unproven = append(router.out.Unproven, ChainUnproven{Code: code, Id: id, Reason: reason})
	router.diags = append(router.diags, diagnostics.New(code, site, args...))
}

func (router *routerBuild) assemble() {
	carrier := apimeta.ChainParam(router.typeChecker, router.init.call)
	if carrier == nil {
		router.unproven(diagnostics.CodeChainRoutesUnreadable, "", "the call carries no chain types", "the call carries no chain types (an older @mionjs/router declared it)")
		return
	}
	router.readRouterOptions(carrier)
	placed := apimeta.PlaceGlobals(router.init.call, router.init.sourceFile, router.init.order, router.globals, router.closures, router.imports)
	for _, global := range placed.Unproven {
		router.listsUnproven = true
		site := textpos.NodeSite(global.SourceFile.FileName(), global.SourceFile, global.Call)
		router.unprovenAt(site, diagnostics.CodeChainGlobalMiddlewaresUnproven, global.Callee, global.Problem, global.Callee, global.Problem)
	}
	for _, opaque := range apimeta.OpaqueRouterImports(router.typeChecker, router.init.order, router.verbatim) {
		router.listsUnproven = true
		site := textpos.NodeSite(opaque.SourceFile.FileName(), opaque.SourceFile, opaque.Specifier)
		reason := "`" + opaque.Specifier.Text() + "` imports @mionjs/router from code the build does not read, so it may add start or end middlewares"
		router.unprovenAt(site, diagnostics.CodeChainGlobalMiddlewaresUnproven, opaque.Specifier.Text(), reason, opaque.Specifier.Text(), reason)
	}
	start, end := apimeta.Replay(apimeta.GlobalList{{Key: deserializeRequestId}}, apimeta.GlobalList{{Key: serializeResponseId}}, placed.Calls)
	router.addInternalMembers()
	for _, list := range []struct {
		members apimeta.GlobalList
		ids     *[]string
	}{{start, &router.out.Start}, {end, &router.out.End}} {
		for _, global := range list.members {
			*list.ids = append(*list.ids, global.Key)
			switch {
			case global.Member != nil:
				router.addMember(global.Member)
			case global.Key == deserializeRequestId || global.Key == serializeResponseId:
				// mion's own entry, unless a later call put a user middleware under its key
				router.out.Members[global.Key] = internalRaw(global.Key, true, 1, true)
			}
			router.middlewares[global.Key] = true
		}
	}
	router.addInternalRoutes()
	level, problem := apimeta.WalkChain(router.typeChecker, carrier.Routes)
	if problem != "" {
		router.unproven(diagnostics.CodeChainRoutesUnreadable, "", problem, problem)
		router.addNotFound()
		return
	}
	var routesArg *ast.Node
	if arguments := router.init.call.AsCallExpression().Arguments.Nodes; len(arguments) > 0 {
		routesArg = arguments[0]
	}
	if problem := router.walkLevel(level, routesArg, nil, nil, 0); problem != "" {
		router.unproven(diagnostics.CodeChainRoutesUnreadable, "", problem, problem)
		router.out.Routes = map[string]ChainRouteRow{}
	}
	router.addNotFound()
}

func (router *routerBuild) addInternalMembers() {
	router.out.Members[notFoundId] = internalRaw(notFoundId, false, 0, false)
	router.out.Members[batchNotFoundId] = internalRaw(batchNotFoundId, false, 0, false)
}

// addInternalRoutes registers mion's two routes first, as `initRouter` does, with the start and end lists.
func (router *routerBuild) addInternalRoutes() {
	sanitize := any(nil)
	if value, ok := router.routerLiteral("sanitizeParams"); ok {
		sanitize = value
	}
	for _, internal := range []struct {
		id           string
		returnsError bool
	}{{thrownErrorsId, false}, {platformErrorId, true}} {
		router.out.Members[internal.id] = internalRoute(internal.id, internal.returnsError, sanitize)
		router.routeNames[internal.id] = true
		methods := append(append(append([]string{}, router.out.Start...), internal.id), router.out.End...)
		if !router.chainUnproven(methods) {
			// mion's own routes take the platform's limit, never one derived from their types
			router.out.Routes[internal.id] = ChainRouteRow{Path: router.routePath([]string{internal.id}), RouteIndex: len(router.out.Start), Methods: methods}
		}
	}
}

// addNotFound writes the not-found chains; with an unproven start or end list it leaves them, and both lists, out.
func (router *routerBuild) addNotFound() {
	if router.listsUnproven {
		router.out.Start, router.out.End = []string{}, []string{}
		return
	}
	for _, id := range []string{notFoundId, batchNotFoundId} {
		router.out.NotFound[id] = append(append([]string{id}, router.out.Start...), router.out.End...)
	}
}

// ####### router options #######

// readRouterOptions reads the `router` half of the carrier as literals.
func (router *routerBuild) readRouterOptions(carrier *apimeta.ChainCarrier) {
	router.options = ChainRouterOptions{Widened: []string{}}
	routerType := carrier.Router
	literals, widened := map[string]any{}, []string{}
	if routerType != nil && checker.Type_flags(routerType)&checker.TypeFlagsObject != 0 {
		literals, widened = apimeta.ReadOptions(router.typeChecker, routerType)
		for _, name := range []string{"pathTransform", "sharedDataFactory"} {
			present := router.typeChecker.GetTypeOfPropertyOfType(routerType, name) != nil
			if name == "pathTransform" {
				router.options.PathTransform = present
			} else {
				router.options.SharedDataFactory = present
			}
		}
	}
	router.routerLiterals = literals
	isWidened := func(name string) bool { return containsPrefix(widened, name) }
	readString := func(name, fallback string) *string {
		if isWidened(name) {
			return nil
		}
		if value, ok := literals[name].(string); ok {
			return &value
		}
		return &fallback
	}
	readBool := func(name string, fallback bool) *bool {
		if isWidened(name) {
			return nil
		}
		if value, ok := literals[name].(bool); ok {
			return &value
		}
		return &fallback
	}
	router.options.BasePath = readString("basePath", defaultBasePath)
	router.options.Suffix = readString("suffix", defaultSuffix)
	router.options.AlwaysAwait = readBool("alwaysAwait", defaultAlwaysAwait)
	router.options.ReleaseRawBody = readBool("releaseRawBody", defaultReleaseRawBody)
	if !isWidened("maxBodySizeFactor") {
		factor := defaultMaxBodySizeFactor
		if value, ok := literals["maxBodySizeFactor"].(float64); ok {
			factor = value
		}
		router.options.MaxBodySizeFactor = &factor
	}
	for _, name := range []string{"basePath", "suffix", "alwaysAwait", "maxBodySizeFactor", "releaseRawBody", "sanitizeParams", "parser"} {
		if isWidened(name) {
			router.options.Widened = append(router.options.Widened, name)
		}
	}
	for _, name := range router.options.Widened {
		router.diags = append(router.diags, diagnostics.New(diagnostics.CodeChainOptionWidened, router.site(), name, "router"))
		// a widened path or body factor only blanks its value; the rest changes how members run
		if name == "basePath" || name == "suffix" || name == "maxBodySizeFactor" {
			continue
		}
		router.out.Complete = false
		router.out.Unproven = append(router.out.Unproven, ChainUnproven{Code: diagnostics.CodeChainOptionWidened, Id: "router", Reason: "router option `" + name + "` is not a literal"})
	}
	router.options.SharedLoose = apimeta.SharedLoose(router.typeChecker, carrier.Shared)
}

// containsPrefix reports whether a widened list names an option or one of its nested keys.
func containsPrefix(widened []string, name string) bool {
	for _, entry := range widened {
		if entry == name || strings.HasPrefix(entry, name+".") {
			return true
		}
	}
	return false
}

func (router *routerBuild) routerLiteral(name string) (any, bool) {
	value, ok := router.routerLiterals[name]
	return value, ok
}

// routePath mirrors core's getRoutePath; null when the path depends on what the type cannot hold.
func (router *routerBuild) routePath(pointer []string) *string {
	if router.options.BasePath == nil || router.options.Suffix == nil || router.options.PathTransform {
		return nil
	}
	basePath := *router.options.BasePath
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	id := strings.Join(pointer, "/")
	routePath := basePath + "/" + id
	if strings.HasSuffix(basePath, "/") {
		routePath = basePath + id
	}
	routePath += *router.options.Suffix
	return &routePath
}

// ####### members #######

func (router *routerBuild) addMember(member *apimeta.ChainMember) {
	if _, seen := router.out.Members[member.Id]; seen {
		return
	}
	row := ChainMemberRow{Type: member.Type, Pointer: member.Pointer, NestLevel: member.NestLevel, IsAsync: member.IsAsync,
		OnDemand: member.OnDemand, HandlerParams: member.HandlerParams, ReturnsError: member.ReturnsError, Loose: member.Loose,
		Options: member.Options, WidenedOptions: append([]string{}, member.WidenedOptions...)}
	if member.Type == apimeta.TypeRawMiddleware {
		row.ChainRawFacts = &ChainRawFacts{RawRequestType: member.RawRequestType, RawResponseType: member.RawResponseType}
	} else {
		row.ChainTypedFacts = router.typedFacts(member)
	}
	row.IsPublic = isPublicRow(row)
	router.out.Members[member.Id] = row
	for _, option := range member.WidenedOptions {
		router.diags = append(router.diags, diagnostics.New(diagnostics.CodeChainOptionWidened, router.site(), option, member.Id))
		if option == "description" {
			continue
		}
		router.unprovenIds[member.Id] = true
		router.out.Complete = false
		router.out.Unproven = append(router.out.Unproven, ChainUnproven{Code: diagnostics.CodeChainOptionWidened, Id: member.Id, Reason: "option `" + option + "` is not a literal"})
	}
}

// isPublicRow mirrors isPublicExecutable.
func isPublicRow(row ChainMemberRow) bool {
	switch {
	case row.Type == apimeta.TypeRawMiddleware:
		return false
	case row.Type == apimeta.TypeRoute:
		return true
	}
	return row.ParamsCount > 0 || len(row.HeaderNames) > 0 || row.HasReturnData
}

// typedFacts assigns the type ids under the session checker, the ids the marker sites already got, and reads the
// reflection rows the runtime reads.
func (router *routerBuild) typedFacts(member *apimeta.ChainMember) *ChainTypedFacts {
	sess := router.sess
	nodes := sess.cache.NodesView()
	paramsId := sess.cache.AssignIDUnder(router.typeChecker, member.Params)
	returnId := sess.cache.AssignIDUnder(router.typeChecker, member.Return)
	facts := &ChainTypedFacts{ParamsId: &paramsId, ReturnId: &returnId, HeaderNames: []string{}, ReturnHeaderNames: []string{}}
	params := apimeta.ReadParamsFacts(sess.cache.NodeByID(paramsId), nodes)
	facts.ParamsCount, facts.ParamsRequired, facts.ParamNames, facts.ParamsRest = params.Count, params.Required, params.Names, params.Rest
	returnNode := sess.cache.NodeByID(returnId)
	facts.HasReturnData = apimeta.HasReturnData(returnNode, nodes)
	if names := apimeta.HeaderNames(returnNode, nodes); names != nil {
		facts.ReturnHeaderNames = names
	}
	if member.Headers != nil {
		headersId := sess.cache.AssignIDUnder(router.typeChecker, member.Headers)
		facts.HeadersId = &headersId
		if names := apimeta.HeaderNames(sess.cache.NodeByID(headersId), nodes); names != nil {
			facts.HeaderNames = names
		}
	}
	if sess.opts.JSONMaxBytes {
		if result := jsonsize.MaxBytes(sess.cache.NodeByID(paramsId), nodes); result.Bounded {
			bytes := result.Bytes
			facts.ParamsJsonMaxBytes = &bytes
		}
	}
	return facts
}

// ####### routes #######

// walkLevel mirrors recursiveFlatRoutes + recursiveCreateExecutionChain over one level; a returned problem is a
// router the runtime refuses at start.
func (router *routerBuild) walkLevel(level *apimeta.ChainLevel, expression *ast.Node, pre, post []string, nestLevel int) string {
	name := strings.Join(level.Pointer, "/")
	if nestLevel > maxRouteNesting {
		return "routes nest more than " + strconv.Itoa(maxRouteNesting) + " levels"
	}
	if len(level.Entries) == 0 {
		if name == "" {
			name = "*"
		}
		return "`" + name + "` declares no routes"
	}
	byKey := map[string]apimeta.ChainEntry{}
	hasMiddleware := false
	for _, entry := range level.Entries {
		byKey[entry.Key] = entry
		hasMiddleware = hasMiddleware || (entry.Member != nil && entry.Member.Type != apimeta.TypeRoute)
	}
	keys, values, orderProblem := router.levelOrder(level, expression, byKey)
	proven := orderProblem == ""
	if !proven && hasMiddleware {
		levelName := name
		if levelName == "" {
			levelName = "*"
		}
		router.unproven(diagnostics.CodeChainOrderUnproven, levelName, orderProblem, levelName, orderProblem)
	}
	entries := make([]apimeta.ChainEntry, 0, len(keys))
	for index, key := range keys {
		entry := byKey[key]
		entries = append(entries, entry)
		pointer := append(append([]string(nil), level.Pointer...), key)
		if problem := refusedKey(key, pointer); problem != "" {
			return problem
		}
		if entry.Member == nil {
			continue
		}
		id := entry.Member.Id
		if entry.Member.Type == apimeta.TypeRoute {
			if router.routeNames[id] {
				return "`" + id + "` duplicates a route"
			}
			router.routeNames[id] = true
		} else {
			if nestLevel == 0 && (slices.Contains(router.out.Start, key) || slices.Contains(router.out.End, key)) {
				return "`" + id + "` is a reserved mion middleware name"
			}
			if entry.Member.OnDemand && values != nil && apimeta.IsFreshObject(router.typeChecker, values[key]) {
				// a copy: the runtime marks the object markOnDemand saw, not this one
				entry.Member.OnDemand = false
			}
			if entry.Member.OnDemand && (nestLevel != 0 || hasRouteOrGroupBefore(keys[:index], byKey)) {
				return "`" + id + "` runs on demand and must sit at the root before any route or group"
			}
			if router.middlewares[id] {
				return "`" + id + "` duplicates a middleware"
			}
			router.middlewares[id] = true
		}
		router.addMember(entry.Member)
	}
	for index, entry := range entries {
		preLevel := levelMiddlewares(entries[:index])
		postLevel := levelMiddlewares(entries[index+1:])
		if entry.Member != nil {
			if entry.Member.Type == apimeta.TypeRoute && (proven || !hasMiddleware) {
				router.addRoute(entry.Member, pre, preLevel, postLevel, post)
			}
			continue
		}
		var groupExpression *ast.Node
		if values != nil {
			groupExpression = values[entry.Key]
		}
		subPre := append(append([]string(nil), pre...), preLevel...)
		subPost := append(append([]string(nil), postLevel...), post...)
		if !proven && hasMiddleware {
			// the order of this level decides every chain below it
			router.markGroupUnproven(entry.Group)
		}
		if problem := router.walkLevel(entry.Group, groupExpression, subPre, subPost, nestLevel+1); problem != "" {
			return problem
		}
	}
	return ""
}

// levelOrder reads the key order from source, falling back to the type's order when it cannot.
func (router *routerBuild) levelOrder(level *apimeta.ChainLevel, expression *ast.Node, byKey map[string]apimeta.ChainEntry) ([]string, map[string]*ast.Node, string) {
	typeKeys := make([]string, 0, len(level.Entries))
	for _, entry := range level.Entries {
		typeKeys = append(typeKeys, entry.Key)
	}
	if expression == nil {
		return typeKeys, nil, "the level is not written where the build can follow it"
	}
	order, problem := apimeta.ReadOrder(router.typeChecker, expression)
	if problem != "" {
		return typeKeys, nil, problem
	}
	if !sameKeySet(order.Keys, byKey) {
		return typeKeys, nil, "the keys read from source differ from the keys of the routes type"
	}
	return order.Keys, order.Values, ""
}

func sameKeySet(keys []string, byKey map[string]apimeta.ChainEntry) bool {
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

func hasRouteOrGroupBefore(keys []string, byKey map[string]apimeta.ChainEntry) bool {
	for _, key := range keys {
		if entry := byKey[key]; entry.Member == nil || entry.Member.Type == apimeta.TypeRoute {
			return true
		}
	}
	return false
}

func levelMiddlewares(entries []apimeta.ChainEntry) []string {
	var ids []string
	for _, entry := range entries {
		if entry.Member != nil && entry.Member.Type != apimeta.TypeRoute {
			ids = append(ids, entry.Member.Id)
		}
	}
	return ids
}

// markGroupUnproven leaves every route below a level whose order is unknown out of routes.
func (router *routerBuild) markGroupUnproven(group *apimeta.ChainLevel) {
	for _, entry := range group.Entries {
		if entry.Member != nil {
			router.unprovenIds[entry.Member.Id] = true
			continue
		}
		router.markGroupUnproven(entry.Group)
	}
}

// refusedKey mirrors the key checks of recursiveFlatRoutes.
func refusedKey(key string, pointer []string) string {
	id := strings.Join(pointer, "/")
	switch {
	case isJsNumeric(key):
		return "`" + id + "`: numeric route names are not allowed"
	case strings.Contains(key, ","):
		return "`" + id + "`: route names cannot contain commas"
	case strings.Contains(key, "#"):
		return "`" + id + "`: route names cannot contain '#'"
	case key == "__proto__" || key == "prototype" || key == "constructor":
		return "`" + id + "`: '" + key + "' is not a valid route name"
	case key == batchRouteKey || key == "then":
		return "`" + id + "`: '" + key + "' is a reserved mion route name"
	}
	return ""
}

// isJsNumeric mirrors `!isNaN(key)` on a string key: Number() of it is not NaN.
func isJsNumeric(key string) bool {
	trimmed := strings.TrimFunc(key, isJsWhiteSpace)
	if trimmed == "" {
		return true
	}
	unsigned := strings.TrimPrefix(strings.TrimPrefix(trimmed, "+"), "-")
	if len(trimmed)-len(unsigned) > 1 {
		return false
	}
	if unsigned == "Infinity" {
		return true
	}
	lower := strings.ToLower(trimmed)
	for prefix, base := range map[string]int{"0x": 16, "0o": 8, "0b": 2} {
		if strings.HasPrefix(lower, prefix) {
			_, err := strconv.ParseUint(lower[2:], base, 64)
			// a value past 64 bits is still a number
			return len(lower) > 2 && (err == nil || errors.Is(err, strconv.ErrRange))
		}
	}
	if strings.ContainsAny(lower, "_x") || strings.Contains(lower, "inf") || strings.Contains(lower, "nan") {
		return false
	}
	// a value past float64 is Infinity in JS, still a number
	_, err := strconv.ParseFloat(trimmed, 64)
	return err == nil || errors.Is(err, strconv.ErrRange)
}

// isJsWhiteSpace is what Number() trims: WhiteSpace and LineTerminator of ECMA-262.
func isJsWhiteSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return r >= '\u2000' && r <= '\u200a'
}

// addRoute builds `[...start, ...pre, ...preLevel, route, ...postLevel, ...post, ...end]`.
func (router *routerBuild) addRoute(route *apimeta.ChainMember, pre, preLevel, postLevel, post []string) {
	methods := append([]string{}, router.out.Start...)
	methods = append(append(append(methods, pre...), preLevel...), route.Id)
	methods = append(append(append(methods, postLevel...), post...), router.out.End...)
	if router.chainUnproven(methods) {
		return
	}
	router.out.Routes[route.Id] = ChainRouteRow{
		Path:             router.routePath(route.Pointer),
		RouteIndex:       len(router.out.Start) + len(pre) + len(preLevel),
		Methods:          methods,
		DeclaredBodySize: router.declaredBodySize(route, methods),
	}
}

// chainUnproven: a chain whose lists or members are not proven is left out of routes.
func (router *routerBuild) chainUnproven(methods []string) bool {
	return router.listsUnproven || slices.ContainsFunc(methods, func(id string) bool { return router.unprovenIds[id] })
}

// declaredBodySize mirrors resolveChainMaxBodySize (lib/bodyLimit.ts).
func (router *routerBuild) declaredBodySize(route *apimeta.ChainMember, methods []string) *int {
	if declared, ok := route.Options["maxBodySize"].(float64); ok {
		size := int(declared)
		return &size
	}
	if router.options.MaxBodySizeFactor == nil {
		return nil
	}
	total, slots := 2, 0
	for _, id := range methods {
		row := router.out.Members[id]
		if row.Type == apimeta.TypeRawMiddleware {
			continue
		}
		bytes := 0
		if declared, ok := row.Options["maxBodySize"].(float64); ok {
			bytes = int(declared)
		} else if row.ParamsCount == 0 {
			continue
		} else if row.ParamsJsonMaxBytes == nil {
			return nil
		} else {
			bytes = *row.ParamsJsonMaxBytes
		}
		total += jsQuotedLength(id) + 1 + bytes
		slots++
	}
	if slots > 1 {
		total += slots - 1
	}
	size := int(math.Ceil(float64(total) * *router.options.MaxBodySizeFactor))
	size = max(size, minChainBodySize)
	return &size
}

// jsQuotedLength is `JSON.stringify(text).length`: UTF-16 units, quotes and JSON escapes included.
func jsQuotedLength(text string) int {
	length := 2
	for _, r := range text {
		switch {
		case r == '"' || r == '\\' || r == '\b' || r == '\f' || r == '\n' || r == '\r' || r == '\t':
			length += 2
		case r < 0x20:
			length += 6
		case r >= 0x10000:
			length += 2
		default:
			length++
		}
	}
	return length
}

// writeChainFile writes chain.json under apiDir, or removes a stale one when the program has no router.
func writeChainFile(apiDir string, file *ChainFile) error {
	filePath := filepath.Join(apiDir, constants.ApiChainFile)
	if file == nil {
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			return unwritableOutDirError(apiDir, err)
		}
		return nil
	}
	if err := writeIfChanged(filePath, file.Render()); err != nil {
		return unwritableOutDirError(apiDir, err)
	}
	return nil
}

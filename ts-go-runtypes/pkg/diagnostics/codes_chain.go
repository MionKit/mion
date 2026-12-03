package diagnostics

// Execution chain codes (static-chain-*), from the pass that writes `<genDir>/api/chain.json`: the build could not
// prove a router's chain from its source. Every build writes the finding into the chain file; only a static build
// reports it, since a Node build's router builds its own chain at start. LevelWarning with the Completeness bit:
// the chain file is unfinished, and the static router build fails on that bit.
// A loose type (`any` / `unknown`) only fills the file's `loose` lists: the static router work owns its error.
const (
	// CodeStaticChainRoutesUnreadable: the routes of an `initRoutes` call cannot be read, or the runtime refuses them at start.
	// Args: [0] the reason.
	CodeStaticChainRoutesUnreadable = "static-chain-routes-unreadable"
	// CodeStaticChainOrderUnproven: a level holds a middleware and its key order cannot be read from source.
	// Args: [0] the level path, [1] the reason.
	CodeStaticChainOrderUnproven = "static-chain-order-unproven"
	// CodeStaticChainGlobalMiddlewaresUnproven: an `addStartMiddlewares` / `addEndMiddlewares` call the build cannot place or read.
	// Args: [0] the callee, [1] the reason.
	CodeStaticChainGlobalMiddlewaresUnproven = "static-chain-global-middlewares-unproven"
	// CodeStaticChainOptionWidened: an option the chain file carries is not a literal. Args: [0] the option, [1] the member id or `router`.
	CodeStaticChainOptionWidened = "static-chain-option-widened"
)

func init() {
	for _, definition := range []Definition{
		{Code: CodeStaticChainRoutesUnreadable, Family: FamilyStatic, Level: LevelWarning, Completeness: true, Scope: ScopeNotSource, Raised: RaisedWholeProgram, Title: "The routes of an `initRoutes` call cannot be read at build time",
			Headline: "The routes of this `initRoutes` call cannot be read at build time ({reason}); the chain file leaves this router incomplete.",
			Summary:  "The build writes every route's execution chain to `api/chain.json`, read from the type of the routes object passed to `initRoutes`. A routes type that is `any`, a widened `Routes`, an unresolved type parameter, an entry that is not a route, middleware or group, or a routes object the router refuses at start cannot be read. Only a static build reports it: a Node build's router builds its own chain at start, a static build needs the chain and stops.",
			Fix: `const routes = {users: {getById: mion.route((ctx, id: number) => id)}} satisfies Routes;
mion.initRoutes(routes);`,
		},
		{Code: CodeStaticChainOrderUnproven, Family: FamilyStatic, Level: LevelWarning, Completeness: true, Scope: ScopeNotSource, Raised: RaisedWholeProgram, Title: "The order of a routes level with a middleware cannot be read from source",
			Headline: "Level `{level}` holds a middleware, but its key order cannot be read from source ({reason}); the chain file leaves its routes out.",
			Summary:  "Middlewares run in the order their keys sit in the routes object, and types lose that order once spreads are used. So the build reads it from the source: object literals, spreads of `const` objects, `as const` and `satisfies`. A routes object returned by a call, held in a `let`, picked by a condition or read from a property cannot be read. Only a static build reports it: it needs the order and stops.",
			Fix: `const shared = {auth: mion.middleware(checkAuth)};
mion.initRoutes({...shared, users: usersRoutes});`,
		},
		{Code: CodeStaticChainGlobalMiddlewaresUnproven, Family: FamilyStatic, Level: LevelWarning, Completeness: true, Scope: ScopeNotSource, Raised: RaisedWholeProgram, Title: "An `addStartMiddlewares` / `addEndMiddlewares` call cannot be placed or read at build time",
			Headline: "`{callee}` cannot be placed or read at build time ({reason}); write the list as an object literal, at the top of the module that calls `initRoutes` or of one it imports.",
			Summary:  "Start and end middlewares join every chain, so the build replays each `addStartMiddlewares` / `addEndMiddlewares` call. It can only do that for a call at the top level of the module that calls `initRoutes`, or of a module it imports, written before `initRoutes` runs, with an object literal (or a `const` one) and a `true` / `false` flag. A call inside a function or a branch, after a dynamic `import()`, with a list built at runtime or a computed flag cannot be replayed, nor can one inside a package the build only reads as types (`.d.ts`) that imports `@mionjs/router`. Only a static build reports it: it needs the lists and stops.",
			Fix: `addStartMiddlewares({rateLimit});
mion.initRoutes(routes);`,
		},
		{Code: CodeStaticChainOptionWidened, Family: FamilyStatic, Level: LevelWarning, Completeness: true, Scope: ScopeNotSource, Raised: RaisedWholeProgram, Title: "An option the chain file carries is not a literal",
			Headline: "Option `{option}` of `{member}` is not a literal, so the chain file cannot carry it.",
			Summary:  "The chain file copies each member's options (`alwaysRun`, `parser`, `maxBodySize`) and the router options from their types, which hold only literal values. A value computed at runtime, like a variable or a call, cannot be copied. Only a static build reports it: it needs the value and stops.",
			Fix:      "mion.middleware(handler, {alwaysRun: true})",
		},
	} {
		Register(definition)
	}
}

// Package constants is the single source of truth for the values shared across the Go internal packages: any
// cross-cutting constant (emit module settings, reserved identifiers, wire markers, …) lives here, and
// `cmd/gen-ts-constants` regenerates the ones the JS workspace needs so the two halves cannot drift.
package constants

// CacheModuleSettings configures one emitted JS cache module.
type CacheModuleSettings struct {
	Name      string // function/export identifier (e.g. "runTypesModule")
	VarPrefix string // identifier prefix for emitted `export const <prefix><hash>`
	Tag       string // short family tag: emitted inner-fn name and the demand's FamilyTag (e.g. "verr" → inner "verr_<hash>")
}

// CacheModuleGroup maps each named cache module to its settings, so a future emit module is an entry here rather
// than a change to the renderer.
type CacheModuleGroup map[string]CacheModuleSettings

// CacheModules is the registry of every emitted cache-module shape.
//
// `VarPrefix` is retained for the TS mirror only: the renderer names factories `g_<fnHash>_<id>` and no cache is
// keyed by the prefix — every cache is `{ [rawId]: value }`, keyed by the canonical hash id directly.
var CacheModules = CacheModuleGroup{
	"runTypes": {
		Name:      "runTypesModule",
		VarPrefix: "t_",
		Tag:       "t",
	},
	"validate": {
		Name:      "validateModule",
		VarPrefix: "g_val_",
		Tag:       "val",
	},
	"validationErrors": {
		Name:      "validationErrorsModule",
		VarPrefix: "g_verr_",
		Tag:       "verr",
	},
	// The fused validators behind `{checkUnknowns: true}` — same bodies as
	// validate / validationErrors plus the unknown-key check at every object-ish
	// node. Own families (not variants) so they render their own transitive
	// subtree and disk-cache under their own tag.
	"validateStrict": {
		Name:      "validateStrictModule",
		VarPrefix: "g_vst_",
		Tag:       "vst",
	},
	"validationErrorsStrict": {
		Name:      "validationErrorsStrictModule",
		VarPrefix: "g_vest_",
		Tag:       "vest",
	},
	// The union-scoped validators behind `{checkUnionUnknowns: true}`: a key check on UNION MEMBER arms and nowhere else.
	"validateUnionKeys": {
		Name:      "validateUnionKeysModule",
		VarPrefix: "g_vuk_",
		Tag:       "vuk",
	},
	"validationErrorsUnionKeys": {
		Name:      "validationErrorsUnionKeysModule",
		VarPrefix: "g_veuk_",
		Tag:       "veuk",
	},
	"prepareForJsonMutate": {
		Name:      "prepareForJsonMutateModule",
		VarPrefix: "g_pj_",
		Tag:       "pj",
	},
	"restoreFromJsonMutate": {
		Name:      "restoreFromJsonMutateModule",
		VarPrefix: "g_rj_",
		Tag:       "rj",
	},
	"prepareForJsonClone": {
		Name:      "prepareForJsonCloneModule",
		VarPrefix: "g_pjs_",
		Tag:       "pjs",
	},
	"compactForJson": {
		Name:      "compactForJsonModule",
		VarPrefix: "g_cj_",
		Tag:       "cj",
	},
	"compactFromJson": {
		Name:      "compactFromJsonModule",
		VarPrefix: "g_cjr_",
		Tag:       "cjr",
	},
	"restoreFromJsonClone": {
		Name:      "restoreFromJsonCloneModule",
		VarPrefix: "g_rjs_",
		Tag:       "rjs",
	},
	"removeUnknownKeys": {
		Name:      "removeUnknownKeysModule",
		VarPrefix: "g_ruk_",
		Tag:       "ruk",
	},
	// removeUnknownKeys under `sharedValues: 'share' | 'refuse'`, as families so nested entries follow the option.
	"removeUnknownKeysShared": {
		Name:      "removeUnknownKeysSharedModule",
		VarPrefix: "g_ruks_",
		Tag:       "ruks",
	},
	"removeUnknownKeysRefuse": {
		Name:      "removeUnknownKeysRefuseModule",
		VarPrefix: "g_rukr_",
		Tag:       "rukr",
	},
	"formatTransform": {
		Name:      "formatTransformModule",
		VarPrefix: "g_fmt_",
		Tag:       "fmt",
	},
	"jsonSchema": {
		Name:      "jsonSchemaModule",
		VarPrefix: "g_jsc_",
		Tag:       "jsc",
	},
	"classSerializerReg": {
		Name:      "classSerializerRegModule",
		VarPrefix: "g_csr_",
		Tag:       "csr",
	},
	"parseClone": {
		Name:      "parseCloneModule",
		VarPrefix: "g_prs_",
		Tag:       "prs",
	},
	"parseCloneStrict": {
		Name:      "parseCloneStrictModule",
		VarPrefix: "g_prst_",
		Tag:       "prst",
	},
	"parseCloneUnionKeys": {
		Name:      "parseCloneUnionKeysModule",
		VarPrefix: "g_pruk_",
		Tag:       "pruk",
	},
	"parseMutate": {
		Name:      "parseMutateModule",
		VarPrefix: "g_prm_",
		Tag:       "prm",
	},
	"parseMutateStrict": {
		Name:      "parseMutateStrictModule",
		VarPrefix: "g_prmt_",
		Tag:       "prmt",
	},
	"parseMutateUnionKeys": {
		Name:      "parseMutateUnionKeysModule",
		VarPrefix: "g_prmk_",
		Tag:       "prmk",
	},
	"parseCompact": {
		Name:      "parseCompactModule",
		VarPrefix: "g_prc_",
		Tag:       "prc",
	},
	"parseCompactUnionKeys": {
		Name:      "parseCompactUnionKeysModule",
		VarPrefix: "g_prck_",
		Tag:       "prck",
	},
	"pureFns": {
		Name:      "pureFnsModule",
		VarPrefix: "",
		Tag:       "",
	},
}

// JSON composite family tags — one per (jsonEncoder|jsonDecoder, strategy).
//
// A composite entry wraps the primitives JsonStrategyFamilies lists with native JSON and is keyed by the
// strategy's composite fnHash. It gets NO CacheModules entry: composites emit no type-walking factory and ride
// the prepareForJson / restoreFromJsonMutate module bodies, so there is no virtual module or VarPrefix to mirror.
// Each strategy still needs its own short tag so the on-disk cache basename (`<typehash>/<tag>.json`) stays
// distinct: two strategies of one type must not collide on a single `je.json`.
//
// jsonCompositeTags maps "op|strategy" → tag; JsonCompositeByTag reverses it so the composite emitter recovers
// (operation, strategy) from a demand's tag.
var jsonCompositeTags = map[string]string{
	"jsonEncoder|clone":          "jeCL",
	"jsonEncoder|mutate":         "jeMU",
	"jsonEncoder|compact":        "jeCO",
	"jsonDecoder|clone":          "jdCL",
	"jsonDecoder|mutate":         "jdMU",
	"jsonDecoder|compact":        "jdCO",
	"jsonParseClone|":            "jpCL",
	"jsonParseCloneStrict|":      "jpCLS",
	"jsonParseCloneUnionKeys|":   "jpCLU",
	"jsonParseMutate|":           "jpMU",
	"jsonParseMutateStrict|":     "jpMUS",
	"jsonParseMutateUnionKeys|":  "jpMUU",
	"jsonParseCompact|":          "jpCO",
	"jsonParseCompactUnionKeys|": "jpCOU",
}

// JsonComposite identifies one JSON composite family: the operation name (jsonEncoder / jsonDecoder) and its
// strategy, recovered from a family Tag so the composite emitter knows which fixed body to emit.
type JsonComposite struct {
	OpName   string
	Strategy string
}

var jsonCompositeByTag = func() map[string]JsonComposite {
	out := make(map[string]JsonComposite, len(jsonCompositeTags))
	for key, tag := range jsonCompositeTags {
		parts := splitPipe(key)
		out[tag] = JsonComposite{OpName: parts[0], Strategy: parts[1]}
	}
	return out
}()

// splitPipe splits "op|strategy" into its two halves; local, to keep a strings import out of this file's var initialiser.
func splitPipe(key string) [2]string {
	for i := 0; i < len(key); i++ {
		if key[i] == '|' {
			return [2]string{key[:i], key[i+1:]}
		}
	}
	return [2]string{key, ""}
}

// JsonCompositeTag returns the per-strategy family Tag for a JSON composite operation + strategy, which is also
// the on-disk cache basename and the demand's FamilyTag.
func JsonCompositeTag(opName, strategy string) (string, bool) {
	tag, ok := jsonCompositeTags[opName+"|"+strategy]
	return tag, ok
}

// JsonCompositeByTag returns the (operation, strategy) a composite family Tag
// represents, or ok=false when the tag is not a JSON composite.
func JsonCompositeByTag(tag string) (JsonComposite, bool) {
	composite, ok := jsonCompositeByTag[tag]
	return composite, ok
}

// ValidateOption is one entry of the `ValidateOptions` bag: the call-site options that parameterise the generated
// validate / validationErrors validator without affecting the structural type id. Each pairs the option's JS-side
// property name with the single letter that builds the variant suffix of the canonical key the fnHash is derived
// from. One table drives both the scanner's option extraction and the emitter's variant fan-out.
type ValidateOption struct {
	Name   string // JS property name, e.g. "numberTypeof"
	Letter string // single uppercase letter appended to the variant suffix, e.g. "T"
	Group  string // entries sharing a non-empty Group are values of one option, so a call site sets at most one
}

// numberMode (the `ValidateOptions.numberMode` string enum) selects the emitted base `number` check so validators
// can align with other libraries' number semantics. Its value is not a boolean, so it cannot be a plain registry
// entry: the two non-default values ride as INTERNAL canonical option names appended to the registry below, and
// the default isFinite adds no variant name at all, keeping existing keys byte-stable.
const (
	NumberModeOption   = "numberMode" // the JS property name on ValidateOptions
	NumberModeIsFinite = "isFinite"   // default — Number.isFinite(v)
	NumberModeTypeof   = "typeof"     // typeof v === 'number' (accepts NaN / Infinity)
	NumberModeNotNaN   = "notNaN"     // typeof v === 'number' && !Number.isNaN(v)
)

// Internal canonical variant names for the two non-default numberMode values.
// These are NOT user-facing properties (the public property is the string
// `numberMode`); they exist so the enum rides the boolean ValidateOptions
// name-set / letter machinery unchanged.
const (
	numberModeTypeofName = "numberTypeof"
	numberModeNotNaNName = "numberNotNaN"
	// TypedInputOption selects typed-input validators (`(v: T) => ...`) for metadata-only checks.
	TypedInputOption = "typedInput"
)

// ValidateOptions is the ordered registry of supported `ValidateOptions` keys. Order is load-bearing: the variant
// suffix concatenates letters in this order (declaration order, not alphabetic), so existing variant keys stay
// stable as new options append to the tail.
//
// To add a new boolean option:
//  1. Append an entry here — the scanner's extraction is table-driven off this registry.
//  2. Add the field to `ValidateOptions` in packages/run-types/src/createRTFunctions.ts.
//  3. Teach the emitters to honour it, plus any per-option scanner semantics.
//
// A string-enum option (see numberMode above) instead maps each non-default value to a canonical name here and is
// read by a dedicated scanner arm.
var ValidateOptions = []ValidateOption{
	{Name: numberModeTypeofName, Letter: "T", Group: NumberModeOption},
	{Name: numberModeNotNaNName, Letter: "M", Group: NumberModeOption},
	{Name: TypedInputOption, Letter: "I"},
}

// OptionSubsets returns the power set of table's names, minus any subset holding two entries of one Group.
func OptionSubsets(table []ValidateOption) [][]string {
	subsets := make([][]string, 0, 1<<len(table))
	for mask := 0; mask < (1 << len(table)); mask++ {
		var subset []string
		groups := map[string]bool{}
		possible := true
		for i, opt := range table {
			if mask&(1<<i) == 0 {
				continue
			}
			if opt.Group != "" {
				if groups[opt.Group] {
					possible = false
					break
				}
				groups[opt.Group] = true
			}
			subset = append(subset, opt.Name)
		}
		if possible {
			subsets = append(subsets, subset)
		}
	}
	return subsets
}

// NumberModeOptionName maps a numberMode value to its canonical variant option name (a ValidateOptions member),
// or "" for the default isFinite and for any unset / unrecognized value, which fall back to the default check.
func NumberModeOptionName(mode string) string {
	switch mode {
	case NumberModeTypeof:
		return numberModeTypeofName
	case NumberModeNotNaN:
		return numberModeNotNaNName
	default:
		return ""
	}
}

// NumberModeFromOptions returns the numberMode implied by an enabled option-name set (queried through has), the
// inverse of NumberModeOptionName; isFinite when neither variant name is present.
func NumberModeFromOptions(has func(string) bool) string {
	switch {
	case has(numberModeTypeofName):
		return NumberModeTypeof
	case has(numberModeNotNaNName):
		return NumberModeNotNaN
	default:
		return NumberModeIsFinite
	}
}

// ValidateVariantSuffix returns `N` plus the option letters in `ValidateOptions` declaration order (`["numberTypeof"]` → `"NT"`).
// Unknown names are silently skipped, so the scanner / emitter must validate ahead of time.
func ValidateVariantSuffix(names []string) string {
	if len(names) == 0 {
		return ""
	}
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = true
	}
	suffix := "N"
	hit := false
	for _, opt := range ValidateOptions {
		if present[opt.Name] {
			suffix += opt.Letter
			hit = true
		}
	}
	if !hit {
		return ""
	}
	return suffix
}

// JsonStrategyFamilies maps a JSON "op|strategy" key to the cache family tags it composes. Op-qualified rather
// than keyed by the bare strategy token because encoder and decoder share strategy NAMES: `compact` is both, and
// composes different primitives (cj vs cjr). Shared by the scanner (emit) and the emitter (demand), both of which
// hold the operation. Go-only, not mirrored to TS.
var JsonStrategyFamilies = map[string][]string{
	// `clone` is shape-derived (prepareForJsonClone builds a new value from the declared shape), so it strips
	// undeclared keys by construction: no separate strip pass or strip variant is needed.
	"jsonEncoder|clone":  {"pjs"},
	"jsonEncoder|mutate": {"pj"},
	// `compact` emits declared object props as a positional array (no key names);
	// cj is the encode walk, cjr the decode walk.
	"jsonEncoder|compact":        {"cj"},
	"jsonDecoder|clone":          {"rjs"},
	"jsonDecoder|mutate":         {"rj"},
	"jsonDecoder|compact":        {"cjr"},
	"jsonParseClone|":            {"prs"},
	"jsonParseCloneStrict|":      {"prst"},
	"jsonParseCloneUnionKeys|":   {"pruk"},
	"jsonParseMutate|":           {"prm"},
	"jsonParseMutateStrict|":     {"prmt"},
	"jsonParseMutateUnionKeys|":  {"prmk"},
	"jsonParseCompact|":          {"prc"},
	"jsonParseCompactUnionKeys|": {"prck"},
}

// Per-entry virtual module settings (mirrored to TS via gen-ts-constants). Every cache entry — runtype node,
// type-fn factory, JSON composite, pure fn — is served as its own ES module
// `<EntryModulePrefix><basename><EntryModuleSuffix>` exporting one tuple under its binding name
// (entrymod.ExportName, `<EntryBindingPrefix><identifier-escaped basename>`). The SAME name binds the entry
// everywhere: the export, every import clause, and the call-site binding the rewrite injects.
// See pkg/compiler/entrymodules.
const (
	// EntryModulePrefix is the INTERNAL render-time specifier scheme every entry module is named under
	// (`rtmod:/<basename>.js`). It never reaches a bundler or disk: the resolver relativizes every occurrence to
	// a real relative path (post-render for inter-module imports, post-Apply for imports injected into user
	// files). A scheme rather than a path keeps rendered module text location-independent and the corpus stable.
	EntryModulePrefix = "rtmod:/"
	// EntryModuleSuffix terminates every entry-module specifier; the .js extension keeps downstream tooling (and
	// import-analysis fast paths) treating the virtual id as plain JS.
	EntryModuleSuffix = ".js"
	// TypeSourcePrefix + an absolute path names a project file a signature imports; on disk it becomes module-relative.
	TypeSourcePrefix = "rtsrc:/"
	// EntryBindingPrefix prefixes every entry's binding name, the module's export AND the import binding the
	// rewrite injects into user files; the leading double-underscore keeps collisions with user identifiers
	// implausible.
	EntryBindingPrefix = "__rt_"
	// TypeRefPrefix names a type module's export, `T_<typeId>` (emitMode ts).
	TypeRefPrefix = "T_"
	// TypeModuleDir is the subdirectory of the type modules, one per type id (emitMode ts).
	TypeModuleDir = "t"
	// WireTypeRefPrefix names a JSON wire type module's export, `W_<typeId>` (emitMode ts).
	WireTypeRefPrefix = "W_"
	// WireTypeModuleDir is the subdirectory of the JSON wire type modules, one per type id (emitMode ts).
	WireTypeModuleDir = "w"
	// CompactTypeRefPrefix names a compact JSON wire type module's export, `C_<typeId>` (emitMode ts).
	CompactTypeRefPrefix = "C_"
	// CompactTypeModuleDir is the subdirectory of the compact JSON wire type modules, one per type id (emitMode ts).
	CompactTypeModuleDir = "c"
	// ClassDataRefPrefix names a registered class's data type module export, `D_<typeId>` (target scriptc).
	ClassDataRefPrefix = "D_"
	// ClassDataModuleDir is the subdirectory of the registered classes' data type modules (target scriptc).
	ClassDataModuleDir = "d"
	// ClassHandlerRefPrefix names a registered class's typed handler, `__rtcs_<typeId>` (target scriptc).
	ClassHandlerRefPrefix = "__rtcs_"
	// ClassRegisterRefPrefix names the typed register function a registration call is rewritten to (target scriptc).
	ClassRegisterRefPrefix = "__rtcsReg_"
	// ClassHandlerModuleDir is the subdirectory of the registered classes' handler modules (target scriptc).
	ClassHandlerModuleDir = "h"
	// PureFnModuleDir is the basename directory prefix for pure-fn entry modules (`pf/<ns>/<fn>`), keeping them
	// distinct from the hash-keyed runtype / type-fn modules.
	PureFnModuleDir = "pf"
	// PureFnHashPrefix joins a pure-fn id's owning package to its body hash: `@acme/text:9Zt1bRm4cV`.
	// One spelling on both sides: the build writes it into every id, a consumer's compiler splits ids on it.
	// No package name, body hash or other entry key holds a `:`, so it both splits an id and tells one apart.
	PureFnHashPrefix = ":"
	// PureFnArtifactDir is what every mion build writes into its output dir: its own `pf/` cache modules
	// (`<package>/<hash>.js`, as generate wrote them) plus the index below. A consumer's compiler serves an
	// installed package's pure fns from here alone, never its bundle, and `files: ["dist"]` ships it.
	PureFnArtifactDir = "mion-pure-fns"
	// PureFnArtifactIndexFile lists every shipped id with its binding name and source file: a `.d.ts` import
	// carries a name, never an id, and is resolved through it.
	PureFnArtifactIndexFile = "index.json"
	// RpcModuleDir holds the batch transport under the output root: `rpc/batches.generated.js` (the batch table
	// the server registers) plus `rpc/pf/<ns>/<fn>.js` (the inline inputFrom mappers it imports). Generated by
	// the SERVER build from its own program, so the server owns every file it loads.
	RpcModuleDir = "rpc"
	// BatchKeyRouteSeparator / BatchKeyMappedArgMark build the `batch()` lookup key `users/getById,orders/list#0`.
	// The router refuses both in a route name; gen-ts-constants mirrors them.
	BatchKeyRouteSeparator = ","
	BatchKeyMappedArgMark  = "#"
	// ApiModuleDir holds what a CLIENT build bundles under `client.routes: 'bundle'`: `api/m/<id>.js` per called route
	// or middleware (importing compiled fns from `api/types/`), `api/s/<id>.js` per dispatch-site shape (route plus
	// middleware chain, or a batch's union) and the id tables `mion api-check` compares.
	ApiModuleDir = "api"
	// ApiManifestFile is the server's id manifest under ApiModuleDir, from the program's initRoutes calls.
	ApiManifestFile = "manifest.json"
	// ApiClientManifestFile is the client's id manifest under ApiModuleDir, from the routes it bundled. A program
	// holding both writes both, so `mion api-check` can compare a client build against any server build.
	ApiClientManifestFile = "client-manifest.json"
	// ApiTypesMarkerFile is the marker `mion api-types` writes at a types-only package's root; the package.json
	// `mion.apiTypes` field names it, and a client refuses a types-only package without both (rpc-client-types-not-built-by-mion).
	ApiTypesMarkerFile = "mion-api.json"
	// ApiTypesManifestDir is the gen dir copy inside a types-only package, so `mion api-check` reads its manifest.
	ApiTypesManifestDir = ".mion"
	// ApiLaneFile is the BASENAME of the module a CLIENT build writes under ApiModuleDir to call `setApiBundled`.
	// Bundling is a build option, so every `initClient` file side-effect imports it, the way batches reach a server.
	ApiLaneFile = "lane"
	// ApiModulePrefix is the render-time specifier scheme for a bundled API module (`rtapi:/s/<id>.js`), the
	// sibling of EntryModulePrefix: the transform imports it at a dispatch site, and the relativizers that turn
	// `rtmod:/` into a path under <outDir>/types turn this one into a path under <outDir>/api.
	ApiModulePrefix = "rtapi:/"
	// BatchesModuleFile is the batch table module's name under RpcModuleDir.
	BatchesModuleFile = "batches.generated.js"
	// RpcModulePrefix is the render-time specifier scheme for the batch transport module
	// (`rtrpc:/batches.generated.js`): the transform appends `import 'rtrpc:/…'` to every module that creates the
	// router, and the relativizers that turn `rtmod:/` into a path under <outDir>/types turn this one into a path
	// under <outDir>/rpc.
	RpcModulePrefix = "rtrpc:/"
	// RunTypesBundleBasename names the data module of allSingle and of file-less sites (bundled client routes, tests).
	// It cannot collide with hash-keyed basenames (hash ids are short) or pure-fn ones (always under PureFnModuleDir).
	RunTypesBundleBasename = "runtypes"
	// RunTypesFileModuleDir holds a module per source file (`rt/<path hash>`), so a bundle carries only imported files' types.
	RunTypesFileModuleDir = "rt"
	// FnsBundleDir is the basename directory prefix for per-family fn-entry bundle modules in allSingle mode
	// (`fns/<familyTag>`): every entry of a family rides the family's bundle as a NAMED export
	// (`export const <BindingName(key)>=[…]`) instead of its own module.
	FnsBundleDir = "fns"
)

// ModuleMode selects how cache entries are grouped into virtual modules. Mirrored to TS so the plugin option
// validates against the same set.
const (
	// ModuleModeDefault — one runtype data module per source file (`rt/<hash>`, facades as named exports), rows several
	// files reach in a shared module (`rt/shared/<hash>`), all else per-entry.
	ModuleModeDefault = "default"
	// ModuleModeAllSingle — bundle EVERYTHING: one bundle module per family tag (`fns/<tag>`), one `pf` bundle
	// for pure fns, and the reflection facades folded into the runtypes bundle as named exports. Fewest modules;
	// family bundles are mutable, so they invalidate on the Added* flags.
	ModuleModeAllSingle = "allSingle"
	// ModuleModeAllModules — split EVERYTHING: fn entries per-entry as in default, AND runtype nodes as
	// individual per-node modules. Escape hatch; measured slower on dense reflection graphs.
	ModuleModeAllModules = "allModules"
)

// ClientRoutesMode is the client's `clientRoutes` option, one spelling for the CLI flag, the tsconfig key and devtools.
type ClientRoutesMode string

const (
	// ClientRoutesUnset is the zero value: the CLI resolves it to ClientRoutesBundle, a session left at it bundles nothing.
	ClientRoutesUnset ClientRoutesMode = ""
	// ClientRoutesFetch bundles nothing: the client fetches its metadata from the server, through `useFetchMetadata`.
	ClientRoutesFetch ClientRoutesMode = "fetch"
	// ClientRoutesBundle (the default) bundles every called route; an unbundled one fails unless `useFetchMetadata` is set up.
	ClientRoutesBundle ClientRoutesMode = "bundle"
)

func (mode ClientRoutesMode) Valid() bool {
	return mode == ClientRoutesUnset || mode == ClientRoutesFetch || mode == ClientRoutesBundle
}

// EmitMode selects what each compiled fn entry ships in its code/factory slots; the --emit-mode CLI flag and the
// plugin's `emitMode` option validate against this set. NOT mirrored to TS (the plugin hard-codes the string
// literals on its option type); the runtime reads only what the slots carry, never the mode itself.
type EmitMode string

const (
	// EmitCode (the default) ships only the body `code` string; the createRTFn slot is the `u` placeholder and
	// the runtime rebuilds the factory via `new Function('utl', code)` on first lookup.
	EmitCode EmitMode = "code"
	// EmitFunctions ships only the live `function g_<hash>(utl){…}` factory, with an `undefined` code slot: the
	// runtime uses the factory directly and derives the code string from `createRTFn.toString()` only if a
	// consumer reads it. Smallest factory-bearing output, since the body never ships twice.
	EmitFunctions EmitMode = "functions"
	// EmitBoth ships the code string AND the live factory (the body twice), for runtimes that disallow
	// `new Function` (CSP) yet still read `.code`.
	EmitBoth EmitMode = "both"
	// EmitTS ships what EmitBoth ships, written as `.ts` modules: the factory carries type annotations and a
	// type module per type id, while the code string stays byte-identical to EmitBoth's.
	EmitTS EmitMode = "ts"
)

// EmitsCode reports whether the code-string slot is populated; the zero value ("") behaves as EmitCode, so a
// RenderOpts{} default emits the code string.
func (mode EmitMode) EmitsCode() bool {
	return mode == EmitCode || mode == EmitBoth || mode == EmitTS || mode == ""
}

// EmitsFactory reports whether the live createRTFn factory slot is populated.
func (mode EmitMode) EmitsFactory() bool {
	return mode == EmitFunctions || mode == EmitBoth || mode == EmitTS
}

// EmitsTypes reports whether modules are written as typed `.ts` source.
func (mode EmitMode) EmitsTypes() bool {
	return mode == EmitTS
}

// Valid reports whether mode is one of the known values, for the --emit-mode flag.
func (mode EmitMode) Valid() bool {
	return mode == EmitCode || mode == EmitFunctions || mode == EmitBoth || mode == EmitTS
}

// Target selects the compile preset: js (default) or scriptc (emitMode ts, fixedTuples, native guardrails).
type Target string

const (
	TargetJS      Target = "js"
	TargetScriptc Target = "scriptc"
)

// Valid accepts known targets; empty means TargetJS.
func (target Target) Valid() bool {
	return target == "" || target == TargetJS || target == TargetScriptc
}

func (target Target) IsScriptc() bool { return target == TargetScriptc }

// InlineMode selects the child-inlining policy DefaultIsRTInlined applies to compound nodes; exposed as the
// --inline-mode flag and the plugin's inlineMode option, validated Go-side and NOT mirrored to TS.
type InlineMode string

const (
	// InlineModeDefault — the name rule: UNNAMED compounds (arrays, tuples, object literals, unions, classes)
	// inline into their parents, with statement bodies hoisted to context fns at expression slots, while NAMED
	// types (alias or interface) and circular types stay external as dedupe-worthy shared entries. Date/Temporal
	// builtins always inline (atomic single-expression emits). The zero value behaves identically.
	InlineModeDefault InlineMode = "default"
	// InlineModeAllInternal — EVERYTHING except circular types inlines, names ignored: one function per
	// call-site type per family.
	InlineModeAllInternal InlineMode = "allInternal"
)

// AllInternal reports whether the name-blind everything-inlines mode is on.
func (mode InlineMode) AllInternal() bool { return mode == InlineModeAllInternal }

// Valid reports whether mode is a recognised value; "" counts as default, so a zero-valued RenderOpts behaves
// like production.
func (mode InlineMode) Valid() bool {
	return mode == InlineModeDefault || mode == InlineModeAllInternal || mode == ""
}

// Defaults for the JS engine's build-time mockSamples generation on a format pattern that declares none.
// The pool re-rolls each build unless a literal mock.seed pins it.
// Both knobs take a CLI flag / plugin option override and fold into the disk fingerprint.
const (
	// DefaultPatternSampleCount is how many samples generation aims for per pattern (0 disables it entirely).
	DefaultPatternSampleCount = 100
	// DefaultPatternSampleRetries is the per-sample draw multiplier: the budget is count × retries draws, and
	// only a budget yielding zero surviving values fails the build.
	DefaultPatternSampleRetries = 10
)

// DefaultMaxUnknownKeys caps the `never` errors a strict errors fn lists per object; past it one `tooManyUnknownKeys`
// entry stands for the rest, so a body full of extra keys stays a small report. Internal `maxUnknownKeys` knob.
const DefaultMaxUnknownKeys = 10

// Tuple slot-0 kind discriminators for entry-module tuples. Type-fn entries carry their QUOTED family tag in
// slot 0 instead of a number, so the runtime discriminates with `typeof t[0] === 'string'`.
const (
	TupleKindRunType       = 0
	TupleKindPureFn        = 2
	TupleKindMissing       = 3
	TupleKindRunTypeBundle = 4
	TupleKindRunTypeFacade = 5
)

// JsonCompositeHostTags maps each JSON-composite family tag to the family whose runtime entry metadata (fnID /
// args / defaultParamValues) the composite borrows: encoder strategies borrow prepareForJson, decoder strategies
// restoreFromJsonMutate. The TS-side familyMeta table (entryTuple.ts) mirrors this mapping by hand.
var JsonCompositeHostTags = func() map[string]string {
	out := make(map[string]string, len(jsonCompositeTags))
	for key, tag := range jsonCompositeTags {
		parts := splitPipe(key)
		if parts[0] == "jsonEncoder" {
			out[tag] = "pj"
		} else {
			out[tag] = "rj"
		}
	}
	return out
}()

// Version is the binary version, injected at build time via
//
//	-ldflags "-X github.com/mionkit/mion/ts-go-runtypes/pkg/constants.Version=<v>"
//
// It is embedded into the typeID hashing input (pkg/cachegen/runtype.assignID), so the same structural type
// hashes differently across binary versions and any on-disk cache keyed by typeID is version-isolated without a
// per-version directory. Defaults to "dev" locally; the publish script overrides it from the root package.json.
var Version = "dev"

// TsgoVersion records the pinned tsgolint / typescript-go revision the binary was built against, injected at
// build time via
//
//	-ldflags "-X github.com/mionkit/mion/ts-go-runtypes/pkg/constants.TsgoVersion=<rev>"
//
// Unlike Version it is PURE METADATA, never folded into the typeID hash: the bundled checker revision must not
// perturb cache keys. Reported by the binary's --version flag and recorded in the launcher package.json's "tsgo"
// field, so the TypeScript baseline stays discoverable without entering the semver contract. "dev" locally.
var TsgoVersion = "dev"

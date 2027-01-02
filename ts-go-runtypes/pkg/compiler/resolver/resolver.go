// Package resolver is the session orchestrator: it owns a tsgo Program + checker pool and
// dispatches incoming protocol ops across the cache generators under pkg/cachegen/
// (runtype, typefunctions, purefunctions + purefnindex, operations, diskcache, hashid).
package resolver

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnindex"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/apimeta"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/requestbatch"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/routerinit"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// Options is the resolver session's spawn-time configuration.
type Options struct {
	HashLength int
	// Marker selects the id-injection sentinel alias; zero values default to `InjectRunTypeId` from `mion`.
	Marker marker.Options
	// Cwd is where SetSources builds an inferred Program; ignored when New() gets a Program, unset falls back to its cwd.
	Cwd string
	// TsconfigPath: every inferred Program adopts its FULL parsed options, so daemon rebuilds type-check like the build.
	// Already resolved by main (relative to Cwd, or absolute); empty means no config exists anywhere.
	TsconfigPath string
	// TsconfigGenDir is the tsconfig `genDir` (absolute, empty when unset), preferred over the inferred <srcDir>/.mion.
	// An explicit per-request outDir still wins.
	TsconfigGenDir string
	// ClientRoutes `bundle` turns the apimeta lane on: called routes go under <outDir>/api/, injected at the dispatch
	// sites, the mode literal at initClient. The zero value skips the lane.
	ClientRoutes constants.ClientRoutesMode
	// GenDir overrides TsconfigGenDir (go-daemon --gen-dir); session config, never a wire field, read via resolveOutDir.
	GenDir string
	// SourceTreeOut / SourceTreeSrc map a source file to its tsconfig outDir copy, which generated class imports use.
	// Empty imports the source. Session config, never a wire field.
	SourceTreeOut string
	SourceTreeSrc string
	// TransformRelative spells the imports a transform adds relative to the source file, which the bundler loads
	// the rewrite in place of (the files-mode lane); false keeps the virtual spelling for a host that resolves it.
	TransformRelative bool
	// WrittenAt maps a source file to where its rewrite is written ("" keeps the virtual spelling); the imports a
	// transform adds are spelled relative to it. Set in-process by `mion compile`, never a wire field.
	WrittenAt func(absPath string) string
	// OmitSourcesContent drops the original source from each 'go'-mode TransformResult.Map.sourcesContent,
	// the heaviest wire item.
	// Spawn config (it mirrors the immutable plugin option) and a pure wire trim: no artifact changes, not a fingerprint input.
	OmitSourcesContent bool
	// TsconfigDowngradeErrors is echoed on Response.DowngradeErrors so a dependency-free host can honor a
	// tsconfig-only setting. The resolver never acts on it: downgrading is halt policy.
	// `@mion-expect-error` IS applied here, being a fact about the source rather than a policy.
	TsconfigDowngradeErrors []string
	// TsconfigLevels is echoed on Response.Levels the same way; hiding Info is print policy too.
	TsconfigLevels string
	// TsconfigLogStyle is echoed on Response.LogStyle the same way; grouping is print policy too.
	TsconfigLogStyle string
	// SingleThreaded mirrors program.Options.SingleThreaded, and also forces the serial scan path.
	SingleThreaded bool
	// DisableParallelScan forces the serial marker scan; the zero value is parallel-on (same idiom as SingleThreaded).
	// Parallel runs the checker-bound analysis across pool checker groups and commits serially in request order;
	// single-group requests, single files and file-resolve errors fall back to serial.
	DisableParallelScan bool
	// DisableParallelRender forces the sequential family-render loop; the zero value renders non-validate families
	// concurrently against sharded per-dispatch memos merged at the join. validate always renders last and serially,
	// and SingleThreaded implies serial here too.
	DisableParallelRender bool
	// CacheDir is the EXPLICIT cache-location override (MION_CACHE_DIR), used whatever the project's incremental setting.
	// Build options fingerprint into a subdirectory so distinct configurations never share entries (the binary version
	// folds into the typeID hash instead); empty follows CacheFollowsIncremental.
	CacheDir string
	// CacheFollowsIncremental ties the RT disk cache to tsc's own incremental/composite switch, at
	// <Cwd>/node_modules/.cache/mion. The normal plugin flow; false means no cache. Ignored when CacheDir is set.
	CacheFollowsIncremental bool
	// EmitMode selects what a typefns module ships in its code/factory slots; EmitBoth is for runtimes that ban
	// dynamic-code construction yet read `.code` (WorkerD, sandboxed iframes, CSP without `unsafe-eval`).
	// The vitest configs set EmitBoth so the suite covers the inline-factory and the new-Function path on every case.
	EmitMode constants.EmitMode
	// InlineMode is --inline-mode; the policies are on constants.InlineMode.
	InlineMode constants.InlineMode
	// ModuleMode selects how cache entries group into virtual modules; validated at the CLI boundary, unknown values
	// behave as default.
	ModuleMode string
	// JSEngine runs the format-pattern checks (the sidecar under node/bun, the host itself under WASM) and is the
	// validation authority for pattern mockSamples; nil or failing fails closed with format-no-js-runtime.
	// Not a disk-fingerprint input: it changes which diagnostics surface, never the emitted artifacts.
	JSEngine jsengine.Engine
	// PatternSampleCount / PatternSampleRetries drive mockSample generation for patterns that declare none: count
	// samples per pattern, retried up to retries times each (0 count disables generation, such patterns then fail format-sample-generation-failed).
	// Post-intern, so typeIDs never depend on them; the emitted annotation does, so BOTH are disk-fingerprint inputs.
	PatternSampleCount   int
	PatternSampleRetries int
	// MaxUnknownKeys caps the unknown-key errors a strict errors fn lists per object; it changes emitted bodies, so it is
	// a disk-fingerprint input. 0 means constants.DefaultMaxUnknownKeys.
	MaxUnknownKeys int
	// JSONMaxBytes emits, on every fully bounded reflection ROOT row, the largest compact-JSON byte size a valid value
	// can have (row slot 21), which is what a framework derives per-route limits from. On by default; off means the slot
	// is never computed. A disk-fingerprint input: it changes the emitted root rows.
	JSONMaxBytes bool
	// FixedTuples emits the full-length tuple wire; it salts every type id, so the two modes never share an id or entry.
	FixedTuples bool
	// OnlyDataTypes reports every type-function site whose type holds non-data, and makes a type with no value an error.
	// Diagnostics only, so never a typeID, fnHash or disk-fingerprint input.
	OnlyDataTypes bool
	// RecordGeneratedModules keeps GeneratedModules, which `mion compile` reads to place a scriptc finding at its calls.
	// Session config, not a fingerprint input.
	RecordGeneratedModules bool
	// StripMetadata drops format brands and type metadata from the transformed sources, for scriptc. Batch compile only.
	StripMetadata bool
	// Target selects the compile preset (js default | scriptc).
	Target constants.Target
	// PureFnReportWire populates Response.PureFnSites / BatchSites (whole program on generate, the rescanned files'
	// delta on scan); off by default, so the normal rewrite pipeline pays nothing.
	// Report-only, not a disk-fingerprint input; batch-id injection is NOT gated by it.
	PureFnReportWire bool
	// PureFnReportFile also WRITES the reports during OpGenerate, to `<outDir>/types/pure-fns-report.json` and
	// `<outDir>/types/batches-report.json`: hardcoded like every path under the output root, and DATA only, never part
	// of the module manifest nor resolvable as an rtmod:/ specifier.
	PureFnReportFile bool
	// ValidateDefaults seeds the per-call-site ValidateOptions bag, merged per field with the site value winning.
	// NOT a disk-fingerprint input: it forks each entry's fnHash like a per-site option, so distinct defaults key
	// distinct cache entries on their own.
	ValidateDefaults ValidateDefaults
	// Ext is per-extension session config, keyed by extension name and filled by its SessionFlags.
	// Never a typeID, fnHash or disk-fingerprint input: an extension must never change a public answer.
	Ext map[string]any
}

// ValidateDefaults is the project-wide subset of ValidateOptions a build may set through the `validate`
// plugin / tsconfig object; an empty field means unset, so the call site's value or the built-in default applies.
type ValidateDefaults struct {
	// NumberMode defaults ValidateOptions.numberMode ("" = unset → isFinite).
	NumberMode string
}

// Session owns a Program and answers type queries against it; one shared serializer cache, which survives a
// Program swap, is what keeps dedup ids stable. A Program-less session (NewServer) is valid: setSources
// installs one, and later calls swap it in place.
type Session struct {
	Program      *program.Program
	cache        *runtype.Cache
	checker      *checker.Checker
	releaseLease func()
	sites        []protocol.Site
	marker       marker.Options
	opts         Options
	// profile is what emitters read, never opts.Target.
	profile target.Profile
	// inferredConfig is the project tsconfig parsed ONCE per session; nil with the done flag set means none was named.
	// A FAILED parse leaves the done flag unset: the op errors (strict like tsc, config-tsconfig-not-loaded) and the next setSources
	// re-parses, so a fixed config heals without a respawn. Session-lifetime, not reset on a Program swap.
	inferredConfig     *program.InferredConfig
	inferredConfigDone bool
	// configDeclarationRoots is the config's `.d.ts` subset, unioned into every setSources-built Program's roots so
	// ambient declarations nothing imports resolve as in the build lane instead of silently checking as `any`.
	configDeclarationRoots []string
	// pureFnKeys is every pure-fn id seen so far; an id hashes the body that ships, so an edited body arrives as a
	// NEW id and a set is all the change signal needs to be. dispatchScanFiles emits the delta as `AddedPureFns`,
	// which the Vite plugin reads in handleHotUpdate to decide whether the pureFns cache module needs invalidating.
	pureFnKeys map[string]bool
	// scannedFiles lets scanAllProgramFiles skip a file already scanned, which would duplicate entries on sess.sites.
	// Cleared alongside the cache + sites on Rebind / Clear.
	scannedFiles map[string]struct{}
	// pureFnFileCache memoizes per-file pure-fn extraction for the current Program, whose files are immutable, so
	// only never-seen files pay the AST walk on a dump. Dropped on SetProgram / Reset with the Program.
	pureFnFileCache *purefunctions.FileCache
	// pureFnIndex reads the pure fns installed packages ship (built files, or sources for the marker package), for the
	// dep walker and the serve step. Session-lived, rebound per Program: a swap must not re-extract it.
	pureFnIndex *purefnindex.Store
	// Only a package's OWN build may produce its built-in pure-fn bodies, so this is what decides
	// whether collectProgramPureFns applies its built-in filter. Memoised with the Program.
	ownPackageName string
	ownPackageRoot string
	ownPackageDone bool
	// generatedModules is the last generate's module → entries table under target scriptc (GeneratedModules).
	generatedModules map[string][]GeneratedEntry
	// batchFileCache is the `batch([...])` twin of pureFnFileCache, memoised for the current Program and dropped with it.
	batchFileCache *requestbatch.FileCache
	// routerInitFileCache memoises per-file `createMionRouter` detection: the modules the batch import is appended to.
	routerInitFileCache *routerinit.FileCache
	// apiFileCache memoises per-file dispatch-site extraction (the bundled-routes lane), dropped with the Program.
	apiFileCache *apimeta.FileCache
	// apiInitFileCache memoises which files call `initClient`, the modules the lane import is appended to.
	apiInitFileCache *apimeta.InitFileCache
	// apiMiddlewareReadsCache memoises which client middlewares each file reads, for rpc-client-middleware-not-set-up / rpc-client-optional-middleware-not-set-up.
	apiMiddlewareReadsCache *apimeta.MiddlewareReadsCache
	// apiFetch memoises the program-wide facts the metadata-fetching checks read (rpc-client-route-id-widened*, rpc-client-no-metadata-route, rpc-client-fetch-not-set-up).
	apiFetch *apiFetchMemo
	// hasBatchesMemo is the transform's switch for appending the batch import; reset with the Program.
	// importsRouterMemo caches whether any own source file names `@mionjs/router` (see rpcgen.go); reset with the Program.
	hasBatchesMemo    *bool
	importsRouterMemo *bool
	// verdictsByChecker memoizes marker.DetectAny, a pure function of (checker, type, opts), by parameter type pointer;
	// the scanner runs it for every parameter of every resolved signature and the same param types repeat constantly.
	// Keyed per pool checker: upstream contract, types from different checkers must never mix. Dies with the Program.
	verdictsByChecker map[*checker.Checker]map[*checker.Type]markerVerdict
	// These three back scriptc_stringify.go's cast; reset with the Program.
	stringifyCastMemos  map[*checker.Checker]*stringifyCastMemo
	scriptcEncodedRoots map[string][]encodedRoot
	plainStringifyIDs   map[string]bool
	// rtStore is the on-disk RT artifact cache shared by every renderXxxModule call; nil means no cache wired, which
	// is what a resolver built without a CacheDir gets.
	rtStore *diskcache.Store
	// patternSeedBasis records, per (nodeID and param path, pattern source), the mock.seed basis its generated mockSamples pool was
	// built under, so a basis change mid-session regenerates OUR pool and never touches declared samples.
	patternSeedBasis map[string]string

	// idOrigins maps a cache id to the FIRST call site that resolved it (the site whose declared mockSamples pool the
	// shared entry kept, and the site that took the short id), read when a later site disagrees to name both ends of
	// the conflict in format-sample-conflict and marker-type-id-collision.
	idOrigins map[string]diagnostics.Site
	// patternGenFailures: per `source \x00 flags`, why the pattern-sample pass could not generate a pool.
	// Read at emit time by the format-sample-generation-failed lane, which has the call sites to anchor it.
	patternGenFailures map[string]formats.PatternGenFailure
	// formatProblems: what the format check says of each type, by id, so a type used at many calls is checked once.
	formatProblems map[string][]diskcache.CachedDiagnostic
	// undecidedValues: the checks of a fixed value that ran out of time, by code, as the engine only remembers answers.
	undecidedValues map[string]bool
	// patchedBuiltins has the data members the project adds to built-ins (patchedBuiltinDiagnostics), nil until asked.
	patchedBuiltins map[string][]string
	// overridesBuilt guards the one-time whole-program `overrideX<T>(pureFn)` pass (ensureOverrides), which must run
	// before any AssignID so every id folds the override suffix; reset on SetProgram / Reset.
	overridesBuilt bool
	// overrideEntries holds the cfn pure-fn entries the override pass extracted, one per distinct override body,
	// merged into the pure-fn module emission so the type-fn redirects resolve their dep.
	overrideEntries []purefunctions.Entry
	// overrideMap is structural key → family → override fn id, installed packages' rows included; it feeds the artifact.
	overrideMap map[string]map[string]string
	// overrideDiagnostics holds the override pass's override-* diagnostics,
	// surfaced on every scan response for the current Program.
	overrideDiagnostics []diagnostics.Diagnostic
	// overrideArgSpansByFile records the byte spans of each override call's inline pure-fn argument, which the
	// transform rewrites to `null` because the body lives only in the cfn module; emitted as per-file Replacements.
	overrideArgSpansByFile map[string][]overrideArgSpan
	// unresolvedSpecifiersByFile memoizes, per source file, the module specifiers whose import bindings fail alias
	// resolution. Computed LAZILY, only when a marker site's type argument resolved to `any` (marker-any-from-unresolved-import).
	// Mutex-guarded: the parallel scan path can hit it from several checker groups. Dies with the Program.
	unresolvedSpecifiersByFile map[string][]string
	unresolvedSpecifiersMutex  sync.Mutex
	// scanDiagnosticsByFile lets OpGenerate/OpDump report files a per-file scanFiles reached first; a rescan replaces
	// its entry. Dies with the Program.
	scanDiagnosticsByFile map[string][]diagnostics.Diagnostic
}

// markerVerdict is one memoized marker.DetectAny result; typeArg is the brand's first type argument, nil when unmatched.
type markerVerdict struct {
	kind    marker.Kind
	typeArg *checker.Type
	matched bool
}

// verdictsFor returns the marker-verdict memo for scanChecker, creating it on first use; callers resolve it once
// per scan pass, not per call. NOT safe for concurrent use: a parallel scan pre-creates every group's memo on the
// dispatch goroutine before fanning out.
func (sess *Session) verdictsFor(scanChecker *checker.Checker) map[*checker.Type]markerVerdict {
	if sess.verdictsByChecker == nil {
		sess.verdictsByChecker = map[*checker.Checker]map[*checker.Type]markerVerdict{}
	}
	verdicts, ok := sess.verdictsByChecker[scanChecker]
	if !ok {
		verdicts = map[*checker.Type]markerVerdict{}
		sess.verdictsByChecker[scanChecker] = verdicts
	}
	return verdicts
}

// cacheLocation resolves the RT disk-cache base directory for opts; an empty result means caching is disabled.
func cacheLocation(opts Options, incremental bool) string {
	if opts.CacheDir != "" {
		return opts.CacheDir
	}
	if opts.CacheFollowsIncremental && incremental {
		return filepath.Join(opts.Cwd, "node_modules", ".cache", "mion")
	}
	return ""
}

// newRTStore builds the on-disk store for opts, nil when caching is disabled; centralised so New and NewServer
// fingerprint identically. incremental is the loaded Program's IsIncremental(), false in server mode.
func newRTStore(opts Options, profile target.Profile, incremental bool) *diskcache.Store {
	baseDir := cacheLocation(opts, incremental)
	if baseDir == "" {
		return nil
	}
	fp := diskcache.Fingerprint(diskcache.FingerprintInputs{
		BinaryVersion:        constants.Version,
		BinaryStamp:          binaryStamp(),
		HashLength:           opts.HashLength,
		EmitMode:             string(opts.EmitMode),
		InlineMode:           string(opts.InlineMode),
		PatternSampleCount:   opts.PatternSampleCount,
		PatternSampleRetries: opts.PatternSampleRetries,
		MaxUnknownKeys:       opts.MaxUnknownKeys,
		JSONMaxBytes:         opts.JSONMaxBytes,
		FixedTuples:          opts.FixedTuples,
		Profile:              profile.Key(),
	})
	return diskcache.New(baseDir, fp)
}

// binaryStamp identifies THIS build of the resolver executable (mtime + size), so a rebuilt dev binary of the same
// constants.Version moves the disk-cache fingerprint instead of serving the previous build's function bodies.
// `go build` leaves an unchanged binary untouched, so no-op rebuilds keep the cache; empty when unresolvable (WASM).
func binaryStamp() string {
	executablePath, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(executablePath)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(info.ModTime().UnixNano(), 10) + "-" + strconv.FormatInt(info.Size(), 10)
}

// New builds a Session against prog, defaulting to hashid's own length when HashLength is zero.
func New(prog *program.Program, opts Options) (*Session, error) {
	if prog == nil || prog.TS == nil {
		return nil, errors.New("resolver.New: program is nil")
	}
	typeChecker, releaseLease := prog.TS.GetTypeChecker(context.Background())
	if typeChecker == nil {
		releaseLease()
		return nil, errors.New("resolver.New: no checker available")
	}
	profile, err := target.New(opts.Target, opts.EmitMode, opts.FixedTuples)
	if err != nil {
		releaseLease()
		return nil, err
	}
	markerOpts := marker.WithDefaults(opts.Marker)
	// The marker module-of-origin gate must read package.json through the program's (possibly virtual)
	// filesystem, never os.ReadFile — see marker.Options.FS.
	markerOpts.FS = prog.FS
	markerOpts.Cwd = prog.Cwd
	pureFnIndex := purefnindex.NewStore(prog.FS)
	markerOpts.PureFnBindings = pureFnIndex
	cache := runtype.NewCache(typeChecker, runtype.Options{
		HashLength:  opts.HashLength,
		FixedTuples: opts.FixedTuples,
	})
	cache.SetMarkerOptions(markerOpts)
	cache.SetEnvironment(prog.EnvironmentFile)
	sess := &Session{
		Program:                 prog,
		cache:                   cache,
		checker:                 typeChecker,
		releaseLease:            releaseLease,
		marker:                  markerOpts,
		opts:                    opts,
		pureFnKeys:              map[string]bool{},
		scannedFiles:            map[string]struct{}{},
		pureFnFileCache:         purefunctions.NewFileCache(opts.EmitMode.EmitsTypes()),
		pureFnIndex:             pureFnIndex,
		batchFileCache:          requestbatch.NewFileCache(),
		apiFileCache:            apimeta.NewFileCache(),
		apiInitFileCache:        apimeta.NewInitFileCache(),
		apiMiddlewareReadsCache: apimeta.NewMiddlewareReadsCache(),
		routerInitFileCache:     routerinit.NewFileCache(),
		verdictsByChecker:       map[*checker.Checker]map[*checker.Type]markerVerdict{},
		profile:                 profile,
		rtStore:                 newRTStore(opts, profile, prog.IsIncremental()),
	}
	sess.bindPureFnIndex()
	return sess, nil
}

// NewServer builds a Program-less Session for `go-daemon --sources ops`; the nil-checker cache rebinds on SetProgram.
// Its options come validated (validateTargetConfig), so an option mix the target cannot build panics.
func NewServer(opts Options) *Session {
	profile := target.MustNew(opts.Target, opts.EmitMode, opts.FixedTuples)
	return &Session{
		cache: runtype.NewCache(nil, runtype.Options{
			HashLength:  opts.HashLength,
			FixedTuples: opts.FixedTuples,
		}),
		marker:                  marker.WithDefaults(opts.Marker),
		opts:                    opts,
		pureFnKeys:              map[string]bool{},
		scannedFiles:            map[string]struct{}{},
		pureFnFileCache:         purefunctions.NewFileCache(opts.EmitMode.EmitsTypes()),
		batchFileCache:          requestbatch.NewFileCache(),
		apiFileCache:            apimeta.NewFileCache(),
		apiInitFileCache:        apimeta.NewInitFileCache(),
		apiMiddlewareReadsCache: apimeta.NewMiddlewareReadsCache(),
		routerInitFileCache:     routerinit.NewFileCache(),
		verdictsByChecker:       map[*checker.Checker]map[*checker.Type]markerVerdict{},
		// No Program yet, and setSources always builds an inferred non-incremental one, so caching is override-only.
		profile: profile,
		rtStore: newRTStore(opts, profile, false),
	}
}

// SetProgram swaps the underlying Program and drops the sites, whose positions are tied to the old source text.
// The cache's structural dedup table survives the swap, so equivalent types reuse their ids.
func (sess *Session) SetProgram(prog *program.Program) error {
	if prog == nil || prog.TS == nil {
		return errors.New("resolver.SetProgram: program is nil")
	}
	typeChecker, releaseLease := prog.TS.GetTypeChecker(context.Background())
	if typeChecker == nil {
		releaseLease()
		return errors.New("resolver.SetProgram: no checker available")
	}
	if sess.releaseLease != nil {
		sess.releaseLease()
	}
	sess.Program = prog
	// setSources installs a fresh program + FS each call, so the marker's package.json reads must follow it.
	sess.marker.FS = prog.FS
	sess.marker.Cwd = prog.Cwd
	if sess.pureFnIndex == nil {
		sess.pureFnIndex = purefnindex.NewStore(prog.FS)
	}
	sess.marker.PureFnBindings = sess.pureFnIndex
	sess.checker = typeChecker
	sess.releaseLease = releaseLease
	sess.cache.Rebind(typeChecker)
	sess.cache.SetMarkerOptions(sess.marker)
	sess.cache.SetEnvironment(prog.EnvironmentFile)
	sess.sites = sess.sites[:0]
	sess.resetProgramMemos()
	// After the reset: the index extracts through the new Program's memo, not the one just dropped.
	sess.bindPureFnIndex()
	sess.unresolvedSpecifiersMutex.Lock()
	sess.unresolvedSpecifiersByFile = nil
	sess.unresolvedSpecifiersMutex.Unlock()
	sess.scanDiagnosticsByFile = nil
	return nil
}

// bindPureFnIndex hands the index the session's own program and memo, so a package whose sources the program
// already holds (the marker package under the `source` condition) is extracted once: ids that cannot disagree.
func (sess *Session) bindPureFnIndex() {
	sess.pureFnIndex.Bind(sess.Program.FS, purefnindex.Host{
		Program:        sess.Program,
		Checker:        sess.checker,
		MarkerOpts:     sess.marker,
		Cache:          sess.pureFnFileCache,
		SingleThreaded: sess.opts.SingleThreaded,
	})
}

// ownPackage is the package the program's cwd belongs to and its root, both empty for a nameless root.
// Memoised: a build asks per extraction and the cwd cannot move under one Program.
func (sess *Session) ownPackage() (string, string) {
	if sess.ownPackageDone || sess.Program == nil {
		return sess.ownPackageName, sess.ownPackageRoot
	}
	sess.ownPackageName, sess.ownPackageRoot = marker.PackageOfFile(tspath.CombinePaths(sess.Program.Cwd, "package.json"), sess.Program.FS)
	sess.ownPackageDone = true
	return sess.ownPackageName, sess.ownPackageRoot
}

// Reset wipes ALL user-supplied state (interned types, sites, Program, checker lease, and the in-memory source map
// that lives inside the Program): a fresh NewServer without closing the goroutine / connection, and scanFiles needs
// a new setSources afterwards. Lib files stay byte-cached behind cachedvfs and are NOT re-read on the next setSources.
func (sess *Session) Reset() {
	if sess.releaseLease != nil {
		sess.releaseLease()
		sess.releaseLease = nil
	}
	sess.Program = nil
	sess.checker = nil
	sess.pureFnIndex = nil
	sess.marker.PureFnBindings = nil
	sess.cache.Clear()
	sess.cache.Rebind(nil)
	sess.sites = sess.sites[:0]
	sess.pureFnKeys = map[string]bool{}
	sess.resetProgramMemos()
}

// resetProgramMemos drops every memo tied to the Program, the one list both SetProgram and Reset clear.
func (sess *Session) resetProgramMemos() {
	sess.scannedFiles = map[string]struct{}{}
	sess.pureFnFileCache = purefunctions.NewFileCache(sess.opts.EmitMode.EmitsTypes())
	sess.batchFileCache = requestbatch.NewFileCache()
	sess.routerInitFileCache = routerinit.NewFileCache()
	sess.apiFileCache = apimeta.NewFileCache()
	sess.apiInitFileCache = apimeta.NewInitFileCache()
	sess.apiMiddlewareReadsCache = apimeta.NewMiddlewareReadsCache()
	sess.apiFetch = nil
	sess.hasBatchesMemo = nil
	sess.importsRouterMemo = nil
	sess.ownPackageName, sess.ownPackageRoot, sess.ownPackageDone = "", "", false
	sess.verdictsByChecker = map[*checker.Checker]map[*checker.Type]markerVerdict{}
	sess.stringifyCastMemos = nil
	sess.formatProblems = nil
	sess.patchedBuiltins = nil
	sess.scriptcEncodedRoots = nil
	sess.plainStringifyIDs = nil
	sess.overridesBuilt = false
	sess.overrideEntries = nil
	sess.overrideMap = nil
	sess.overrideDiagnostics = nil
	sess.overrideArgSpansByFile = nil
}

func (sess *Session) Close() {
	if sess.releaseLease != nil {
		sess.releaseLease()
		sess.releaseLease = nil
	}
}

func (sess *Session) Cache() *runtype.Cache { return sess.cache }

// Checker returns the bound type checker for out-of-band CLI verbs; the hot scan/render path uses the field directly.
func (sess *Session) Checker() *checker.Checker { return sess.checker }

// MarkerOptions returns the session's marker detection options (the accepted marker package set plus the program's
// filesystem), so the out-of-band CLI verbs gate on the SAME configured packages the in-session scan does.
func (sess *Session) MarkerOptions() marker.Options { return sess.marker }

// Sites returns the resolved call-site ids; the CLI and plugin read them at end-of-build to write the manifest.
func (sess *Session) Sites() []protocol.Site {
	return append([]protocol.Site(nil), sess.sites...)
}

// programSourceFiles skips declaration files, as scanAllProgramFiles does: the largest ASTs, and nothing a pass reads.
func (sess *Session) programSourceFiles() []string {
	if sess.Program == nil || sess.Program.TS == nil {
		return nil
	}
	sourceFiles := sess.Program.TS.SourceFiles()
	files := make([]string, 0, len(sourceFiles))
	for _, sourceFile := range sourceFiles {
		if sourceFile == nil || sourceFile.IsDeclarationFile {
			continue
		}
		if name := sourceFile.FileName(); name != "" {
			files = append(files, name)
		}
	}
	return files
}

// ensureInferredConfig lazily parses and caches the session's tsconfig, so every lane resolves
// rootDir / genDir exactly as the build does; (nil, nil) means no config was named and the fixed inferred
// defaults apply. Also freezes configDeclarationRoots, the `.d.ts` subset every setSources-built Program
// unions into its roots.
func (sess *Session) ensureInferredConfig(cwd string) (*program.InferredConfig, error) {
	if !sess.inferredConfigDone {
		inferredConfig, err := program.ParseInferredConfig(cwd, sess.opts.TsconfigPath)
		if err != nil {
			return nil, err
		}
		sess.inferredConfig = inferredConfig
		sess.inferredConfigDone = true
		sess.configDeclarationRoots = inferredConfig.DeclarationFileNames()
	}
	return sess.inferredConfig, nil
}

package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The JSON codecs are the only families COMPOSED from primitives by a compile-time `strategy`; one entry per (typeId,
// strategy) keeps the TS side on the same `resolveTupleEntry` lookup as every other family.
// Keyed by the composite fnHash, it finds primitives by THEIR fnHash; Deps name exactly those so imports pull them in.
// Composites do NOT walk types and emit no cross-family edges.
type jsonCompositeFamily struct {
	// opName is the composite operation ("jsonEncoder" / "jsonDecoder").
	opName string
	// tags is the set of per-strategy composite family tags to collect demand for and render.
	tags []string
}

var (
	jsonEncoderFamily = jsonCompositeFamily{
		opName: "jsonEncoder",
		tags:   []string{"jeCL", "jeMU", "jeCO"},
	}
	jsonDecoderFamily = jsonCompositeFamily{
		opName: "jsonDecoder",
		tags:   []string{"jdCL", "jdMU", "jdCO"},
	}
	jsonParseFamily = jsonCompositeFamily{
		opName: "jsonParse",
		tags:   []string{"jpCL", "jpCLS", "jpCLU", "jpMU", "jpMUS", "jpMUU", "jpCO", "jpCOU"},
	}
)

// CollectJsonCompositeEntries collects demanded composite entries, eliding primitives rendered as noop.
// Reading rendered.IsNoop keeps elision in lockstep with each family; a nil graph binds everything (unit tests).
func CollectJsonCompositeEntries(dump protocol.Dump, opts RenderOpts, rendered entrymodules.Graph) entrymodules.Graph {
	graph := entrymodules.Graph{}
	refTable := opts.RefTable
	if refTable == nil {
		refTable = make(map[string]*reflection.RunType, len(dump.RunTypes))
		for _, runType := range dump.RunTypes {
			if runType == nil || runType.ID == "" {
				continue
			}
			refTable[runType.ID] = runType
		}
	}
	for _, family := range []jsonCompositeFamily{jsonEncoderFamily, jsonDecoderFamily, jsonParseFamily} {
		for _, tag := range family.tags {
			composite, ok := constants.JsonCompositeByTag(tag)
			if !ok {
				continue
			}
			demand := collectFamilyDemand(dump.Sites, tag)
			ids := make([]string, 0, len(demand))
			for id := range demand {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				runType := refTable[id]
				if runType == nil {
					continue
				}
				// Plain renders before armed/variant entries for the same id.
				variants := demand[id]
				sort.Slice(variants, func(i, j int) bool {
					if variants[i].VariantSuffix != variants[j].VariantSuffix {
						return variants[i].VariantSuffix < variants[j].VariantSuffix
					}
					return !variants[i].RejectCircular && variants[j].RejectCircular
				})
				for _, demanded := range variants {
					if entry := collectJsonCompositeEntry(runType, tag, composite, opts, rendered, refTable, demanded.Options, demanded.RejectCircular); entry != nil {
						graph.Add(entry)
					}
				}
			}
		}
	}
	return graph
}

// primitiveIsLive skips rendered noop entries; missing ones stay live for AssertCompositeSoftDeps.
func primitiveIsLive(rendered entrymodules.Graph, primOp string, optionNames []string, id string) bool {
	if rendered == nil {
		return true
	}
	entry, ok := rendered[operations.VariantHash(primOp, optionNames)+"_"+id]
	if !ok || entry == nil {
		return true
	}
	return !entry.IsNoop
}

// Noop depends only on (id, family), so recomputed SoftDeps always match a disk-cached composite body.
func collectJsonCompositeEntry(runType *reflection.RunType, tag string, composite constants.JsonComposite, opts RenderOpts, rendered entrymodules.Graph, refTable map[string]*reflection.RunType, optionNames []string, rejectCircular bool) *entrymodules.Entry {
	op, ok := operations.ByName(composite.OpName)
	if !ok {
		return nil
	}
	entryKey := operations.FnHashFor(op, optionNames, composite.Strategy, rejectCircular) + "_" + runType.ID
	// Acyclic types get a nil skeleton; decoders and jsonParse are not CircularGuarded so rejectCircular is false.
	var circularSkeleton *CircularSkeleton
	if rejectCircular {
		circularSkeleton = BuildCircularSkeleton(runType, refTable)
	}
	// Node id folds the override hash; armed/option variants skip redirect so their guard or options still run.
	if cfnID := runType.Overrides[op.Name]; cfnID != "" && !rejectCircular && len(optionNames) == 0 {
		return buildRedirectEntry(entryKey, tag, runType, cfnID, opts)
	}
	isLive := func(primOp string) bool { return primitiveIsLive(rendered, primOp, optionNames, runType.ID) }

	typed := opts.EmitMode.EmitsTypes()
	isVoid := runType != nil && runType.Kind == reflection.KindVoid
	hasWire := runType != nil && !isVoid && runType.Kind != reflection.KindUndefined &&
		!primitiveThrows(rendered, "prepareForJsonClone", optionNames, runType.ID) &&
		!primitiveThrows(rendered, "restoreFromJsonClone", optionNames, runType.ID)
	if hasWire && composite.OpName == "jsonEncoder" && opts.Profile.LooseTemplateKeyedRecords() && hasReachableTemplateKeyedIndexSig(runType, refTable) {
		hasWire = false
	}
	// A root whose primitive always throws (a non-data root) types its lookup `=> never`, not a wire it never writes.
	throwRoot := false
	if tags := constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy]; len(tags) > 0 {
		if primitive, ok := operations.ByFamilyTag(tags[0]); ok {
			throwRoot = primitiveThrows(rendered, primitive.Name, optionNames, runType.ID)
		}
	}
	if strings.HasPrefix(composite.OpName, "jsonParse") {
		hasWire = strings.HasPrefix(composite.OpName, "jsonParseClone") && runType != nil && !isVoid &&
			runType.Kind != reflection.KindUndefined && runType.Overrides["parseClone"] == "" && !throwRoot
	}
	if hasWire && composite.OpName != "jsonEncoder" && untypedSpreadWire(opts.Profile, opts.FixedTuples, runType, refTable) {
		hasWire = false
	}

	// SoftDeps because demand renders every primitive and getRT materializes; verified by AssertCompositeSoftDeps.
	deps := jsonCompositeDeps(composite, runType.ID, optionNames, isLive, hasWire)
	wrapRoot := rootNeedsDataOnlyWrap(runType) && composite.OpName == "jsonEncoder"
	guarded := circularSkeleton != nil

	// No live deps, no [v] envelope, and no cycle guard means native JSON noop (entryTuple.ts); too trivial to disk-cache.
	if len(deps) == 0 && !wrapRoot && !guarded {
		args := holeifyArgs([]string{
			quoteJS(entryKey),
			quoteJS(rtTypeName(runType)),
			"undefined", // code — holed (runtime uses the composite's native-JSON noop)
			"true",      // isNoop — kept: the signal that selects the noop fn
		})
		return &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Args: args, IsNoop: true}
	}

	// Armed or option-variant entries share the plain entry's (id, tag) cache path, so only plain entries disk-cache.
	// A program's class registrations reshape bodies the (id, tag) key cannot tell apart, so they bypass the disk cache.
	castStringify := opts.Profile.CastsStringify() && composite.OpName == "jsonEncoder" && !opts.PlainStringifyIDs[runType.ID]
	// The (id, tag) cache key cannot tell a cast body from a plain one, so only plain ones disk-cache.
	cacheable := !guarded && len(optionNames) == 0 && len(opts.ClassRegistrations) == 0 && !castStringify
	if cacheable {
		if cachedArgs, ok := tryReadCachedCompositeEntry(runType, tag, opts); ok {
			return &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Args: holeifyArgs(cachedArgs), SoftDeps: deps}
		}
	}

	skeletonJS := ""
	pureFnDepsArg := "[]"
	softDeps := deps
	if guarded {
		skeletonJS = circularSkeleton.JSLiteral()
		pureFnDepsArg = "[" + quoteJS(purefnids.FindCycle) + "]"
		softDeps = append(append([]string(nil), deps...), purefnids.FindCycle)
	}

	refs := placeholderRefs(runType, &EmitContext{walker: &Walker{FixedTuples: opts.FixedTuples, RefTable: refTable}})
	contextLines, innerFn := jsonCompositeBody(composite, refs, entryKey, optionNames, isLive, wrapRoot, skeletonJS, tag, typed, hasWire, throwRoot, isVoid, castStringify)
	factoryDecl, factoryBody := WrapClosure("g_"+entryKey, entryKey, innerFn, contextLines, closureTypesFor(typed, tag, refs, false))
	codeArg, createRTFnArg := fnSlots(opts.EmitMode, factoryBody, factoryDecl)
	args := []string{
		quoteJS(entryKey),
		quoteJS(rtTypeName(runType)),
		codeArg,
		"false",       // isNoop — this path always has a real body (a live primitive, the wrapRoot envelope, or the guard)
		"[]",          // rtDependencies — primitive refs are resolved by fnHash, not same-family deps
		pureFnDepsArg, // pureFnDependencies — findCycle for the armed guard, else empty
		createRTFnArg,
	}
	if cacheable {
		writeCachedCompositeEntry(runType, tag, args, opts)
	}
	return &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Args: holeifyArgs(args),
		SoftDeps: softDeps}
}

func primitiveThrows(rendered entrymodules.Graph, primOp string, optionNames []string, id string) bool {
	entry := rendered[operations.VariantHash(primOp, optionNames)+"_"+id]
	return entry != nil && entry.Throw != nil
}

// circularGuardFnAlias is the local the armed guard binds findCycle to inside an emitted body.
const circularGuardFnAlias = "fc"

func typedWireOptions(optionNames []string) []string {
	out := make([]string, len(optionNames)+1)
	copy(out, optionNames)
	out[len(optionNames)] = constants.TypedInputOption
	return out
}

// jsonCompositeDeps returns the live primitive keys imported by the composite module; elided noops leave no edge.
func jsonCompositeDeps(composite constants.JsonComposite, id string, optionNames []string, isLive func(primOp string) bool, hasWire bool) []string {
	tags := constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy]
	deps := make([]string, 0, len(tags)*2)
	for _, tag := range tags {
		primitive, ok := operations.ByFamilyTag(tag)
		if !ok {
			continue
		}
		if !isLive(primitive.Name) {
			continue
		}
		// With a wire the body reads only the typed-input variant (typedParseBody), so the plain one is no edge.
		if hasWire && primitive.SupportsTypedWire() {
			deps = append(deps, operations.VariantHash(primitive.Name, typedWireOptions(optionNames))+"_"+id)
			continue
		}
		deps = append(deps, operations.VariantHash(primitive.Name, optionNames)+"_"+id)
	}
	return deps
}

// rootNeedsDataOnlyWrap reports whether a root is DataOnly-valid with no top-level JSON form, so the encoder must wrap
// it in an envelope (jsonCompositeBody's arrayWrap). That is exactly `undefined` and `void`: DataOnly keeps both, yet
// `JSON.stringify(undefined)` returns the JS value `undefined`, not a document, so decode(encode(v)) throws on parse.
// Every other DataOnly-valid root either serializes natively or is uninhabitable and already alwaysThrows.
func rootNeedsDataOnlyWrap(runType *reflection.RunType) bool {
	if runType == nil {
		return false
	}
	switch runType.Kind {
	case reflection.KindUndefined, reflection.KindVoid:
		return true
	}
	return false
}

// untypedSpreadWire: spread-tuple-parse-unchecked, typed `JSON.parse` never checks a spread tuple wire, so it reads untyped.
func untypedSpreadWire(profile target.Profile, fixedTuples bool, root *reflection.RunType, refTable map[string]*reflection.RunType) bool {
	return profile.UntypedSpreadTupleDecode() && !fixedTuples && reachesSpreadTuple(root, refTable)
}

// reachesSpreadTuple reports a tuple with a rest member anywhere in root's graph: its JSON is spread, not fixed.
func reachesSpreadTuple(root *reflection.RunType, refTable map[string]*reflection.RunType) bool {
	found := false
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if isRestTupleMember(node) {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// hasReachableTemplateKeyedIndexSig: such a record's encoder stays loose, so its lookup is too.
func hasReachableTemplateKeyedIndexSig(root *reflection.RunType, refTable map[string]*reflection.RunType) bool {
	resolve := func(rt *reflection.RunType) *reflection.RunType {
		if rt != nil && rt.Kind == reflection.KindRef {
			return refTable[rt.ID]
		}
		return rt
	}
	found := false
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if hasTemplateKeyedIndexSig(node, resolve) {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// jsonCompositeBody names the inner fn after entryKey for stack traces and elides identity primitives.
func jsonCompositeBody(composite constants.JsonComposite, refs typeRefs, entryKey string, optionNames []string, isLive func(primOp string) bool, wrapRoot bool, circularSkeletonJS string, tag string, typed bool, hasWire bool, throwRoot bool, voidRoot bool, castStringify bool) (contextLines string, innerFn string) {
	// Direct .fn read never needs a fallback: getRT materializes and noops pre-set their fn in entryTuple.ts.
	id := refs.id
	var ctx []string
	sig, _ := signatureFor(tag)
	typedThrow := throwRoot && !sig.loose
	decodeResult := innerResult(tag, id)
	if typedThrow {
		decodeResult = "never"
	}
	resolveWith := func(name, primOp string, opts []string) {
		key := operations.VariantHash(primOp, opts) + "_" + id
		lookupType := keyLookupTypeOf(key, refs)
		if typedThrow {
			lookupType = lookupType[:strings.LastIndex(lookupType, " => ")] + " => never"
		} else if voidRoot {
			// scriptc refuses to read a void-typed call's result; a void root's primitives return undefined.
			lookupType = lookupType[:strings.LastIndex(lookupType, " => ")] + " => undefined"
		} else if !hasWire && primOp == "prepareForJsonClone" && !wrapRoot {
			lookupType = "(v: any, ...rest: any[]) => unknown"
		}
		ctx = append(ctx, "const "+name+" = utl.getRT"+tsAnnIf(typed, "<"+lookupType+">")+"("+quoteJS(key)+")"+tsAnnIf(typed, "!")+".fn")
	}
	resolve := func(name, primOp string) {
		resolveWith(name, primOp, optionNames)
	}
	wrap := func(name, primOp, expr string) string {
		if !isLive(primOp) {
			return expr
		}
		resolve(name, primOp)
		return name + "(" + expr + ")"
	}
	// Wraps undefined/void roots as "[null]" so encode emits valid JSON; restore returns undefined for any input.
	arrayWrap := func(expr string) string {
		if wrapRoot {
			return "[" + expr + "]"
		}
		return expr
	}

	// Under scriptc a loose root's cast to T_<id> checks the shape and throws a TypeError; atPath makes it the parse error.
	looseRead := func(name, primOp string) string {
		if !isLive(primOp) {
			return "return JSON.parse(s);"
		}
		return "try{return " + wrap(name, primOp, "JSON.parse(s)") + ";}catch(e){throw utl.atPath(e,'$');}"
	}
	// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
	typedParseBody := func(typedVar, untypedVar, primOp string) string {
		if !hasWire {
			return looseRead(untypedVar, primOp)
		}
		wireType := WireTypeRef(id)
		parsed := "let w" + tsAnnIf(typed, ": "+wireType) + ";try{w = JSON.parse(s)" + tsAnnIf(typed, " as "+wireType) + ";}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}"
		// A noop primitive leaves no deps, so the composite is already the native-JSON noop and never gets here.
		resolveWith(typedVar, primOp, typedWireOptions(optionNames))
		return parsed + "return " + typedVar + "(w);"
	}

	// The `unknown` cast dodges SC3001: scriptc won't stringify a type an optional function field was upcast into.
	// A wrapped void root holds no data type.
	stringify := "JSON.stringify("
	if castStringify && !wrapRoot {
		stringify = tsAnnIf(true, "(") + "JSON.stringify" + tsAnnIf(true, " as (x: unknown) => string)") + "("
	}
	var body string
	switch composite.OpName {
	case "jsonEncoder":
		switch composite.Strategy {
		case "clone":
			// prepareForJsonClone builds a NEW value from the declared shape, so undeclared keys are dropped with no strip pass.
			body = "return " + stringify + arrayWrap(wrap("pjsFn", "prepareForJsonClone", "v")) + ");"
		case "mutate":
			body = "return " + stringify + arrayWrap(wrap("pjFn", "prepareForJsonMutate", "v")) + ");"
		case "compact":
			// compactForJson emits declared props by position with no key names, so it strips undeclared keys like `clone`.
			body = "return " + stringify + arrayWrap(wrap("cjFn", "compactForJson", "v")) + ");"
		}
		if circularSkeletonJS != "" {
			ctx = append(ctx,
				"const "+circularGuardFnAlias+" = "+pureFnFetch(typed, purefnids.FindCycle)+tsAnnIf(typed, "!"),
				"const "+circularGuardContextKey+" = "+circularSkeletonJS)
			body = "const cyR=" + circularGuardFnAlias + "(v," + circularGuardContextKey + ");if(cyR)throw utl.circularError(cyR);" + body
		}
		paramType := innerArgType(tag, refs, false, 0)
		// Loose root: a typed root is copied, breaking the identity cycle guard (guard: serialization/CircularGuard).
		if circularSkeletonJS != "" || (!hasWire && !wrapRoot && !typedThrow) {
			paramType = "any"
		}
		innerFn = "function " + entryKey + "(v" + tsAnnIf(typed, ": "+paramType) + ")" + tsAnnIf(typed, ": "+innerResult(tag, id)) + "{" + body + "}"
	case "jsonDecoder":
		switch composite.Strategy {
		case "clone":
			// No strip pass: restoreFromJsonClone drops undeclared keys.
			body = typedParseBody("rjsTypedFn", "rjsFn", "restoreFromJsonClone")
		case "mutate":
			body = looseRead("rjFn", "restoreFromJsonMutate")
		case "compact":
			// Inverse of compactForJson: rebuild the keyed object from the positional array JSON.parse produced.
			body = looseRead("cjrFn", "compactFromJson")
		}
		innerFn = "function " + entryKey + "(s" + tsAnnIf(typed, ": string") + ")" + tsAnnIf(typed, ": "+decodeResult) + "{" + body + "}"
	default:
		if strings.HasPrefix(composite.OpName, "jsonParse") {
			tags := constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy]
			if len(tags) > 0 {
				if primitive, ok := operations.ByFamilyTag(tags[0]); ok {
					if strings.HasPrefix(composite.OpName, "jsonParseClone") {
						body = typedParseBody("pTypedFn", "pFn", primitive.Name)
					} else {
						body = looseRead("pFn", primitive.Name)
					}
				}
			}
			innerFn = "function " + entryKey + "(s" + tsAnnIf(typed, ": string") + ")" + tsAnnIf(typed, ": "+decodeResult) + "{" + body + "}"
		}
	}
	return strings.Join(ctx, ";\n"), innerFn
}

// tryReadCachedCompositeEntry loads a previously written composite tuple tail from the disk store. The composite
// references only entries sharing runType.ID, so the structural-id check alone proves the baked fnHashes still valid.
func tryReadCachedCompositeEntry(runType *reflection.RunType, tag string, opts RenderOpts) ([]string, bool) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return nil, false
	}
	expectedStructural := opts.Lookup.StructuralForHash(runType.ID)
	if expectedStructural == "" {
		return nil, false
	}
	entry, ok, err := opts.Store.ReadRT(runType.ID, tag)
	if err != nil || !ok || entry == nil || len(entry.Args) == 0 {
		return nil, false
	}
	if string(entry.StructuralID) != expectedStructural {
		return nil, false
	}
	return entry.Args, true
}

// writeCachedCompositeEntry persists a composite tuple tail under its per-strategy tag so repeat builds skip re-rendering.
// Best-effort: failures are swallowed, writeCachedEntry already logs FS misconfigurations on the primitive path.
func writeCachedCompositeEntry(runType *reflection.RunType, tag string, args []string, opts RenderOpts) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return
	}
	structural := opts.Lookup.StructuralForHash(runType.ID)
	if structural == "" {
		return
	}
	entry := diskcache.RTEntry{
		Format:       diskcache.FormatVersion,
		StructuralID: diskcache.StructuralText(structural),
		Args:         args,
	}
	_ = opts.Store.WriteRT(runType.ID, tag, entry)
}

// AssertCompositeSoftDeps verifies the invariant the composite prologues rely on: every primitive bound via
// `utl.getRT(key).fn` has a rendered (non-stub) entry. A miss is an internal bug whose unguarded `.fn` read would crash
// at runtime, so it is reported as a diagnostic at collect time instead. Sorted keys keep the order deterministic.
// provenance (RenderOpts.ProvenanceSites) maps a type id to the call sites that demanded it, and a breach fans out one
// diagnostic per site so it is reproducible from the user's source instead of opaque cache keys. With no known site a
// single file-less diagnostic is still emitted, so the tripwire never goes silent.
func AssertCompositeSoftDeps(graph entrymodules.Graph, provenance map[string][]diagnostics.Site, diagSink *[]diagnostics.Diagnostic) {
	if diagSink == nil {
		return
	}
	keys := make([]string, 0, len(graph))
	for key := range graph {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entry := graph[key]
		if entry == nil || entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		if _, ok := constants.JsonCompositeByTag(entry.FamilyTag); !ok {
			continue
		}
		for _, dep := range entry.SoftDeps {
			// A built-in pure-fn edge binds via `utl.getPureFn`, and serveBuiltinPureFns delivers it AFTER this assertion
			// runs, with its own purefn-not-registered tripwire for a missing body.
			if purefnids.Has(dep) {
				continue
			}
			if target, ok := graph[dep]; ok && target != nil && target.Kind != entrymodules.KindMissing {
				continue
			}
			typeID := entryTypeID(entry)
			sites := provenance[ProvenanceKey(typeID, entry.FamilyTag)]
			if len(sites) == 0 {
				*diagSink = append(*diagSink, diagnostics.New(diagnostics.CodeCompositeMissingPrimitive, diagnostics.Site{}, entry.Key, dep, typeID))
				continue
			}
			for _, site := range sites {
				*diagSink = append(*diagSink, diagnostics.New(diagnostics.CodeCompositeMissingPrimitive, site, entry.Key, dep, typeID))
			}
		}
	}
}

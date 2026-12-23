package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
	encodeOp, decodeOp := "prepareForJsonClone", "restoreFromJsonClone"
	if composite.Strategy == "compact" {
		encodeOp, decodeOp = "compactForJson", "compactFromJson"
	}
	hasWire := runType != nil && !isVoid && runType.Kind != reflection.KindUndefined &&
		!primitiveThrows(rendered, encodeOp, optionNames, runType.ID) &&
		!primitiveThrows(rendered, decodeOp, optionNames, runType.ID)
	// A root whose primitive always throws (a non-data root) types its lookup `=> never`, not a wire it never writes.
	throwRoot, typedPrimitive := false, false
	if tags := constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy]; len(tags) > 0 {
		if primitive, ok := operations.ByFamilyTag(tags[0]); ok {
			throwRoot = primitiveThrows(rendered, primitive.Name, optionNames, runType.ID)
			typedPrimitive = primitive.SupportsTypedWire()
		}
	}
	if strings.HasPrefix(composite.OpName, "jsonParse") {
		hasWire = typedPrimitive && runType != nil && !isVoid &&
			runType.Kind != reflection.KindUndefined && runType.Overrides["parseClone"] == "" && !throwRoot
	}
	if hasWire && composite.OpName != "jsonEncoder" && untypedSpreadWire(opts.Profile, opts.FixedTuples, runType, refTable) {
		hasWire = false
	}

	// SoftDeps because demand renders every primitive and getRT materializes; verified by AssertCompositeSoftDeps.
	deps := jsonCompositeDeps(composite, runType.ID, optionNames, isLive, hasWire)
	wrapRoot := wireRootWrapped(runType) && composite.OpName == "jsonEncoder"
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
		if cached, ok := tryReadCachedCompositeEntry(runType, tag, refTable, opts); ok {
			return &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Args: holeifyArgs(cached.args), SoftDeps: deps,
				TypeNames: cached.typeNames}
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

	refs := placeholderRefs(runType, &EmitContext{walker: &Walker{FixedTuples: typed && opts.FixedTuples, RefTable: refTable}})
	utl := newUtl()
	lines, innerFn := jsonCompositeBody(utl, composite, refs, entryKey, optionNames, isLive, wrapRoot, skeletonJS, tag, typed, hasWire, throwRoot, isVoid, castStringify)
	closure := newFactory(entryKey, utl, lines, innerFn.Node, closureTypes(typed, tag, refs, false))
	codeArg, createRTFnArg, typeNames := closure.slots(opts.EmitMode)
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
		writeCachedCompositeEntry(runType, tag, args, typeNames, opts)
	}
	return &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Args: holeifyArgs(args),
		SoftDeps: softDeps, TypeNames: typeNames}
}

func primitiveThrows(rendered entrymodules.Graph, primOp string, optionNames []string, id string) bool {
	entry := rendered[operations.VariantHash(primOp, optionNames)+"_"+id]
	return entry != nil && entry.Throw != nil
}

var typeStringify = codenode.FunctionType(typeString, codenode.TSItem{Name: "x", Type: typeUnknown})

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

// untypedSpreadWire: typed `JSON.parse` never checks a spread tuple wire (spread-tuple-parse-unchecked).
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

// jsonCompositeBody names the inner fn after entryKey for stack traces.
func jsonCompositeBody(utl *codenode.Accessor, composite constants.JsonComposite, refs typeRefs, entryKey string, optionNames []string, isLive func(primOp string) bool, wrapRoot bool, circularSkeletonJS string, tag string, typed bool, hasWire bool, throwRoot bool, voidRoot bool, castStringify bool) (lines []*codenode.Node, innerFn RTCode) {
	// Direct .fn read never needs a fallback: getRT materializes and noops pre-set their fn in entryTuple.ts.
	id := refs.id
	declareLine := func(line *codenode.Declaration) *codenode.Node {
		lines = append(lines, line.Node())
		return line.Reference()
	}
	declare := func(name string, value *codenode.Node) *codenode.Node {
		return declareLine(codenode.Const(name, value))
	}
	sig, _ := signatureFor(tag)
	typedThrow := throwRoot && !sig.loose
	decodeResult := sig.innerResult()
	if typedThrow {
		decodeResult = rowNever
	}
	resolve := func(name, primOp string, opts []string) *codenode.Node {
		key := operations.VariantHash(primOp, opts) + "_" + id
		lookup, _ := lookupSignature(key)
		if typedThrow {
			lookup.result = rowNever
		} else if voidRoot {
			// scriptc refuses to read a void-typed call's result; a void root's primitives return undefined.
			lookup.result = rowUndefined
		} else if !hasWire && (primOp == "prepareForJsonClone" || primOp == "compactForJson") && !wrapRoot {
			lookup.input, lookup.more, lookup.result = rowAny, anyRest, rowUnknown
		}
		return declare(name, codenode.Wrap("", rtLookup(utl, typed, lookup, refs, key), ".fn"))
	}
	v, s := codenode.Argument("v"), codenode.Argument("s")
	parsed := codenode.Code("JSON.parse(", s, ")")
	wrap := func(name, primOp string, expr RTCode) RTCode {
		if !isLive(primOp) {
			return expr
		}
		var call codeBuilder
		call.node(resolve(name, primOp, optionNames))
		call.text("(")
		call.code(expr)
		call.text(")")
		return call.done(CodeE)
	}
	// Wraps undefined/void roots as "[null]" so encode emits valid JSON; restore returns undefined for any input.
	arrayWrap := func(expr RTCode) RTCode {
		if wrapRoot {
			return wrapped("[", expr, "]", CodeE)
		}
		return expr
	}

	// Under scriptc a loose root's cast to T_<id> checks the shape and throws a TypeError; atPath makes it the parse error.
	looseRead := func(name, primOp string) RTCode {
		if !isLive(primOp) {
			return RTCode{Node: codenode.Code("return ", parsed, ";"), Type: CodeRB}
		}
		return RTCode{Node: codenode.Code("try{return ", wrap(name, primOp, expr(parsed)).Node, ";}catch(e){throw ", utl, ".atPath(e,'$');}"), Type: CodeRB}
	}
	// Only the conversion sits in the try: a TypeError the typed body raises itself (`new URL`) stays its own error.
	typedParseBody := func(typedVar, untypedVar, primOp string) RTCode {
		if !hasWire {
			return looseRead(untypedVar, primOp)
		}
		wire := tsOnly(typed).name(familyWireName(tag, id))
		// A noop primitive never gets here: with no deps left, the composite is the native-JSON noop.
		return RTCode{Node: codenode.Code("let w", codenode.Annotation(wire, false), ";try{w = ", codenode.Cast(parsed, wire, 0),
			";}catch(e){if(!(e instanceof TypeError))throw e;throw ", utl, ".invalidShape(e);}return ",
			resolve(typedVar, primOp, typedWireOptions(optionNames)), "(w);"), Type: CodeRB}
	}

	// The `unknown` cast dodges SC3001: scriptc won't stringify a type an optional function field was upcast into.
	// A wrapped void root holds no data type.
	stringify := textNode("JSON.stringify")
	if typed && castStringify && !wrapRoot {
		stringify = codenode.Cast(stringify, typeStringify, codenode.InParens)
	}
	encode := func(name, primOp string) RTCode {
		var ret codeBuilder
		ret.add("return ", stringify, "(")
		ret.code(arrayWrap(wrap(name, primOp, identityExpr(v))))
		ret.text(");")
		return ret.done(CodeRB)
	}
	var body RTCode
	typedFn := func(param *codenode.Accessor, input, result rowType) RTCode {
		function := codenode.FunctionCode{Name: entryKey, Params: []codenode.Param{{Local: param}}, Body: body.Node}
		if typed {
			function.Params[0].Type, function.Result = refs.typeOf(input), refs.typeOf(result)
		}
		return RTCode{Node: codenode.Function(function), Type: CodeS}
	}
	switch composite.OpName {
	case "jsonEncoder":
		switch composite.Strategy {
		case "clone":
			// Builds from the declared shape, so undeclared keys need no strip pass.
			body = encode("pjsFn", "prepareForJsonClone")
		case "mutate":
			body = encode("pjFn", "prepareForJsonMutate")
		case "compact":
			// Emits declared props by position, so it drops undeclared keys like `clone`.
			body = encode("cjFn", "compactForJson")
		}
		if circularSkeletonJS != "" {
			var guarded codeBuilder
			findCycle := declare(circularGuardFnAlias, pureFnFetch(utl, typed, purefnids.FindCycle))
			skeleton := declareLine(circularSkeletonLine(tsOnly(typed), circularSkeletonJS))
			guarded.add("const cyR=", findCycle, "(", v, ",", skeleton, ");if(cyR)throw ", utl, ".circularError(cyR);")
			guarded.code(body)
			body = guarded.done(CodeRB)
		}
		paramType, _ := sig.innerArg(0)
		// Loose root: a typed root is copied, breaking the identity cycle guard (guard: serialization/CircularGuard).
		if circularSkeletonJS != "" || (!hasWire && !wrapRoot && !typedThrow) {
			paramType = rowAny
		}
		innerFn = typedFn(v, paramType, sig.innerResult())
	case "jsonDecoder":
		switch composite.Strategy {
		case "clone":
			// No strip pass: restoreFromJsonClone drops undeclared keys.
			body = typedParseBody("rjsTypedFn", "rjsFn", "restoreFromJsonClone")
		case "mutate":
			body = looseRead("rjFn", "restoreFromJsonMutate")
		case "compact":
			// Inverse of compactForJson: the parsed array is positional.
			body = typedParseBody("cjrTypedFn", "cjrFn", "compactFromJson")
		}
		innerFn = typedFn(s, rowString, decodeResult)
	default:
		if strings.HasPrefix(composite.OpName, "jsonParse") {
			tags := constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy]
			if len(tags) > 0 {
				if primitive, ok := operations.ByFamilyTag(tags[0]); ok {
					if primitive.SupportsTypedWire() {
						body = typedParseBody("pTypedFn", "pFn", primitive.Name)
					} else {
						body = looseRead("pFn", primitive.Name)
					}
				}
			}
			innerFn = typedFn(s, rowString, decodeResult)
		}
	}
	return lines, innerFn
}

// tryReadCachedCompositeEntry: the composite references only entries sharing runType.ID, so the root's NodeRef alone
// proves the baked names and typeName still valid.
func tryReadCachedCompositeEntry(runType *reflection.RunType, tag string, refTable map[string]*reflection.RunType, opts RenderOpts) (entryRender, bool) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return entryRender{}, false
	}
	expectedStructural := opts.Lookup.StructuralForHash(runType.ID)
	if expectedStructural == "" {
		return entryRender{}, false
	}
	entry, ok, err := opts.Store.ReadRT(runType.ID, tag)
	if err != nil || !ok || entry == nil || len(entry.Args) == 0 {
		return entryRender{}, false
	}
	if string(entry.StructuralID) != expectedStructural || !nodeRefsLive(entry.NodeRefs, refTable, opts) {
		return entryRender{}, false
	}
	typeNames, ok := liveTypeNames(entry.TypeNames, entry.NodeRefs)
	if !ok {
		return entryRender{}, false
	}
	return entryRender{args: entry.Args, typeNames: typeNames}, true
}

// writeCachedCompositeEntry persists a composite tuple tail under its per-strategy tag so repeat builds skip re-rendering.
// Best-effort: failures are swallowed, writeCachedEntry already logs FS misconfigurations on the primitive path.
func writeCachedCompositeEntry(runType *reflection.RunType, tag string, args []string, typeNames []codenode.TypeName, opts RenderOpts) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return
	}
	structural := opts.Lookup.StructuralForHash(runType.ID)
	if structural == "" {
		return
	}
	nodeRefs, ok := cachedNodeRefs([]*reflection.RunType{runType}, opts)
	if !ok {
		return
	}
	typeNameRefs, ok := cachedTypeNames(typeNames, nodeRefs)
	if !ok {
		return
	}
	entry := diskcache.RTEntry{
		Format:       diskcache.FormatVersion,
		StructuralID: diskcache.StructuralText(structural),
		Args:         args,
		NodeRefs:     nodeRefs,
		TypeNames:    typeNameRefs,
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

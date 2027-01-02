package typefunctions

import (
	"slices"
	"sort"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// overrideOpKeyForTag maps a simple family tag to the op NAME RunType.Overrides is keyed by ("val" → "validate").
// The name, not the marker token, is the hash identity, so marker renames never move an overridden type.
// "" means an internal primitive and skips the check; composite JSON tags resolve in json_composite.go.
func overrideOpKeyForTag(tag string) string {
	op, ok := operations.ByFamilyTag(tag)
	if !ok || !op.Public {
		return ""
	}
	if base, aliased := overrideBaseOperation[op.Name]; aliased {
		return base
	}
	return op.Name
}

// overrideBaseOperation: an option-selected family runs its factory's one plain overrideX<T>() registration too.
var overrideBaseOperation = map[string]string{
	"validateStrict":            "validate",
	"validateUnionKeys":         "validate",
	"validationErrorsStrict":    "validationErrors",
	"validationErrorsUnionKeys": "validationErrors",
	"removeUnknownKeysShared":   "removeUnknownKeys",
	"removeUnknownKeysRefuse":   "removeUnknownKeys",
	"parseCloneStrict":          "parseClone",
	"parseCloneUnionKeys":       "parseClone",
	"parseMutate":               "parseClone",
	"parseMutateStrict":         "parseClone",
	"parseMutateUnionKeys":      "parseClone",
	"parseCompact":              "parseClone",
	"parseCompactUnionKeys":     "parseClone",
}

// composedByOverride reports whether a primitive demand exists only for a JSON composite this type overrides.
func composedByOverride(runType *reflection.RunType, composedBy string) bool {
	return composedBy != "" && runType != nil && runType.Overrides[composedBy] != ""
}

// overrideHashForTag returns the cfn body hash an override registered for this (family tag, type).
func overrideHashForTag(runType *reflection.RunType, tag string) string {
	if runType == nil || len(runType.Overrides) == 0 {
		return ""
	}
	opKey := overrideOpKeyForTag(tag)
	if opKey == "" {
		return ""
	}
	return runType.Overrides[opKey]
}

// WritesJSON reports a demand for a JSON encoder, decoder, parse or schema, or for one half of an encoder or decoder.
func WritesJSON(tag, composedBy string) bool {
	if composedBy != "" {
		return true
	}
	op, _ := operations.ByFamilyTag(tag)
	return slices.Contains([]string{"createPrepareForJsonFn", "createRestoreFromJsonFn", "createJsonSchemaFn"}, op.Factory)
}

// RunsOverride: the user's function replaces this entry; for a JSON encoder or decoder, only at the root.
func RunsOverride(runType *reflection.RunType, tag string, composedBy string, isRoot bool) bool {
	return overrideHashForTag(runType, tag) != "" || isRoot && composedByOverride(runType, composedBy)
}

// reachesParseOverride: a type at or under root is parsed or checked by the user's function, which a typed read would skip.
func reachesParseOverride(root *reflection.RunType, refTable map[string]*reflection.RunType) bool {
	return reachesNode(root, refTable, func(node *reflection.RunType) bool {
		return node.Overrides["parseClone"] != "" || node.Overrides["validate"] != ""
	})
}

// TransformsByOverride: the mock of a type with a format runs a user's transform on the whole value.
// The type's own, or one of a part with no format: a part with a format has run its own already.
func TransformsByOverride(runType *reflection.RunType, resolve func(ref *reflection.RunType) *reflection.RunType) bool {
	return runType.FormatAnnotation != nil && reflection.MockReaches(runType, resolve, func(node *reflection.RunType) bool {
		return overrideHashForTag(node, "fmt") != "" && (node.ID == runType.ID || node.FormatAnnotation == nil)
	})
}

// buildRedirectEntry mirrors collectJsonCompositeEntry's arg assembly.
// SoftDeps makes initFromTuple register the custom function's module before the redirect materializes.
// usePureFn, not getPureFn, throws on a missing module, so an emitter bug never degrades to the family identity.
// A skeleton puts the cycle check in front of the call.
// Never disk-cached: trivial to re-derive under a content-addressed cfn key.
func buildRedirectEntry(entryKey string, tag string, runType *reflection.RunType, cfnKey string, skeleton *CircularSkeleton, opts RenderOpts) *entrymodules.Entry {
	typed := opts.EmitMode.EmitsTypes()
	// Fixed-arity wrapper avoids scriptc variadic cast errors while keeping `both` and `ts` JS code identical.
	sig, _ := signatureFor(tag)
	params, args := make([]codenode.Param, len(sig.innerArgs)), codenode.List{Separator: ","}
	untyped := tsOnly(typed).only(typeAny)
	for index, name := range []string{"v", "pth", "er"}[:len(sig.innerArgs)] {
		// Callers leave the path and the list out: this arrow is the public function, with no `pth=[]` to fill them.
		params[index] = codenode.Param{Local: codenode.Argument(name), Type: untyped, Optional: index > 0}
		args.Add(params[index].Local)
	}
	utl := newUtl()
	fetch := codenode.Const("f", codenode.Code(utl, ".usePureFn(", pureFnId(typed, cfnKey), ")"))
	call, pureFns := codenode.Code(fetch.Reference(), "(", args.Done(), ")"), []string{cfnKey}
	var body codenode.Builder
	body.Node(fetch.Node())
	if skeleton != nil {
		findCycle := codenode.Const(circularGuardFnAlias, pureFnFetch(utl, typed, purefnids.FindCycle))
		shape := circularSkeletonLine(tsOnly(typed), skeleton.JSLiteral())
		body.Add(";", findCycle.Node(), ";", shape.Node())
		call = codenode.Code(throwOnCycle(params[0].Local, utl, findCycle.Reference(), shape.Reference()), "return ", call)
		pureFns = append(pureFns, purefnids.FindCycle)
	}
	body.Add(";return", codenode.Function(codenode.FunctionCode{
		Form: codenode.ArrowForm, Params: params, Result: untyped, Body: call, Returns: skeleton == nil,
	}))
	redirect := factory{key: entryKey, utl: utl, body: body.Done()}
	codeArg, createRTFnArg, typeNames := redirect.slots(opts.EmitMode)
	entryArgs := holeifyArgs([]string{
		quoteJS(entryKey),
		quoteJS(rtTypeName(runType)),
		codeArg,
		"false",                // isNoop — an override is never the family identity
		"[]",                   // rtDependencies — the redirect has no same-family children
		stringSliceJS(pureFns), // pureFnDependencies — the cfn this entry redirects to, and findCycle when armed
		createRTFnArg,
	})
	return &entrymodules.Entry{
		Key:       entryKey,
		Kind:      entrymodules.KindTypeFn,
		FamilyTag: tag,
		Args:      entryArgs,
		SoftDeps:  pureFns,
		IsNoop:    false,
		TypeNames: typeNames,
	}
}

// AssertOverrideCfn verifies the invariant every cfn redirect relies on: the override module it forwards to
// via `utl.usePureFn` actually rendered. A miss is an emitter bug (the unguarded usePureFn would throw at
// runtime), so it surfaces as an override-function-not-built Error at collect time, in sorted-key order. Mirrors
// AssertCompositeSoftDeps. An override's id looks like any other pure fn's, so membership in overrideIDs is
// the only thing telling the two apart; there is no prefix to scan for.
func AssertOverrideCfn(graph entrymodules.Graph, overrideIDs map[string]bool, diagSink *[]diagnostics.Diagnostic) {
	if diagSink == nil || len(overrideIDs) == 0 {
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
		for _, dep := range entry.SoftDeps {
			if !overrideIDs[dep] {
				continue
			}
			if target, ok := graph[dep]; ok && target != nil && target.Kind != entrymodules.KindMissing {
				continue
			}
			*diagSink = append(*diagSink, diagnostics.New(diagnostics.CodeOverrideMissingCfn, diagnostics.Site{}, entry.Key, dep))
		}
	}
}

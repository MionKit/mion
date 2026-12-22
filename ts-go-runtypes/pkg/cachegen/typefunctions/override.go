package typefunctions

import (
	"sort"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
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

// buildRedirectEntry renders the cfn-redirect entry for an overridden (family, type): a KindTypeFn entry
// whose factory returns the user's custom pure function instead of the Go-emitted structural body. That
// module rides SoftDeps so initFromTuple registers it before the redirect materializes, and usePureFn (not
// getPureFn) throws on a missing module, so an emitter bug fails loudly instead of degrading to the family
// identity. Mirrors collectJsonCompositeEntry's arg assembly; the redirect is never disk-cached, being
// trivial to re-derive under a content-addressed cfn key.
func buildRedirectEntry(entryKey string, tag string, runType *reflection.RunType, cfnKey string, opts RenderOpts) *entrymodules.Entry {
	typed := opts.EmitMode.EmitsTypes()
	// Fixed-arity wrapper avoids scriptc variadic cast errors while keeping `both` and `ts` JS code identical.
	sig, known := signatureFor(tag)
	refs := refsOf(runType.ID)
	params, args := "(v"+tsAnnIf(typed, ": any")+")"+tsAnnIf(typed, ": any"), "(v)"
	if len(sig.innerArgs) == 3 {
		params = "(v" + tsAnnIf(typed, ": any") + ", pth" + tsAnnIf(typed, "?: any") + ", er" + tsAnnIf(typed, "?: any") + ")" + tsAnnIf(typed, ": any")
		args = "(v, pth, er)"
	}
	var fnType *codenode.TSType
	if typed && known {
		fnType = sig.fnType(refs)
	}
	fetch := codenode.Const("f", codenode.Code("utl.usePureFn(", pureFnId(typed, cfnKey), ")"))
	var body codenode.Builder
	body.Node(fetch.Node())
	call := codenode.Code("("+params+" => ", fetch.Reference(), args+")")
	body.Add(";return ", codenode.Cast(call, fnType, codenode.ThroughUnknown))
	redirect := factory{key: entryKey, body: body.Done(), types: closureTypes(typed, tag, refs, false)}
	codeArg, createRTFnArg, typeNames := redirect.slots(opts.EmitMode)
	entryArgs := holeifyArgs([]string{
		quoteJS(entryKey),
		quoteJS(rtTypeName(runType)),
		codeArg,
		"false",                     // isNoop — an override is never the family identity
		"[]",                        // rtDependencies — the redirect has no same-family children
		"[" + quoteJS(cfnKey) + "]", // pureFnDependencies — the cfn this entry redirects to
		createRTFnArg,
	})
	return &entrymodules.Entry{
		Key:       entryKey,
		Kind:      entrymodules.KindTypeFn,
		FamilyTag: tag,
		Args:      entryArgs,
		SoftDeps:  []string{cfnKey},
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

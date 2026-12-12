package resolver_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// prune_test.go pins the emission-side completion of noop elision
// (pruneUnreachableTypeFnEntries): the demand machinery renders a short-form
// entry for every primitive a composite site demands, but once the composite
// elides its binding the orphan must not be EMITTED either — only modules the
// plugin can actually reach (rewrite-injected bindings + their transitive
// import closure) leave the resolver.

// TestPrune_ElidedPrimitivesNotEmitted: the default clone decoder composes only the typed-input rjs, live over a plain
// DTO, so it and jdCL stay emitted and the undemanded rj and plain rjs never appear.
func TestPrune_ElidedPrimitivesNotEmitted(t *testing.T) {
	resp := scopeScan(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
type PlainDTO = {a: string; b?: number};
export const dec = createJsonDecoderFn<PlainDTO>();
`)
	if hasFamilyEntry(resp, "restoreFromJsonMutate") {
		t.Errorf("the clone decoder never demands rj, got %v", familyEntryKeys(resp, "restoreFromJsonMutate"))
	}
	// rjs does real work for an object DTO: the jdCL composite reads its typed-input variant, which must survive.
	typedRjs := operations.VariantHash("restoreFromJsonClone", []string{constants.TypedInputOption}) + "_"
	if !strings.Contains(strings.Join(sortedEntryNames(resp.EntryModules), ","), typedRjs) {
		t.Errorf("the typed-input rjs %s* must survive the prune, got %v", typedRjs, sortedEntryNames(resp.EntryModules))
	}
	if !hasFamilyEntry(resp, "jsonDecoder") {
		t.Error("the jdCL composite is the injected binding — it must always be emitted")
	}
	all := allEntrySources(resp)
	if strings.Contains(all, "rjFn") || !strings.Contains(all, "rjsTypedFn") {
		t.Errorf("the jdCL composite must bind rjsTypedFn and nothing may bind rjFn:\n%s", all)
	}
	// The typed body reads only the typed-input rjs, so the plain rjs is no dep and is pruned.
	if plain := operations.PlainHash("restoreFromJsonClone") + "_"; strings.Contains(all, "rtmod:/"+plain) {
		t.Errorf("the jdCL composite must not import the plain rjs %s*:\n%s", plain, all)
	}
}

// compositeEntryKeys returns the sorted EntryModules basenames keyed under a
// JSON composite op's STRATEGY-qualified fnHash prefix (composites are keyed
// by FnHashFor(op, nil, strategy), not the default-variant PlainHash that
// familyEntryKeys derives).
func compositeEntryKeys(t *testing.T, resp protocol.Response, opName, strategy string) []string {
	t.Helper()
	op, ok := operations.ByName(opName)
	if !ok {
		t.Fatalf("unknown operation %q", opName)
	}
	prefix := operations.FnHashFor(op, nil, strategy, false) + "_"
	var keys []string
	for basename := range resp.EntryModules {
		if strings.HasPrefix(basename, prefix) {
			keys = append(keys, basename)
		}
	}
	sort.Strings(keys)
	return keys
}

// TestPrune_CollapsedCompositeShortFormEmitted: when every primitive elides, the mutate encoder / decoder of a plain
// DTO ship the noop short-form tuple (no factory, no imports) and the orphaned pj / rj primitives are pruned.
func TestPrune_CollapsedCompositeShortFormEmitted(t *testing.T) {
	resp := scopeScan(t, `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
type PlainDTO = {a: string; b?: number};
export const enc = createJsonEncoderFn<PlainDTO>(undefined, {strategy: 'mutate'});
export const dec = createJsonDecoderFn<PlainDTO>(undefined, {strategy: 'mutate'});
`)
	if hasFamilyEntry(resp, "prepareForJsonMutate") {
		t.Errorf("noop pj entry must be pruned once the composite collapses, got %v", familyEntryKeys(resp, "prepareForJsonMutate"))
	}
	if hasFamilyEntry(resp, "restoreFromJsonMutate") {
		t.Errorf("noop rj entry must be pruned once the composite collapses, got %v", familyEntryKeys(resp, "restoreFromJsonMutate"))
	}
	for opName, strategy := range map[string]string{"jsonEncoder": "mutate", "jsonDecoder": "mutate"} {
		keys := compositeEntryKeys(t, resp, opName, strategy)
		if len(keys) != 1 {
			t.Fatalf("expected exactly one %s/%s composite entry, got %v", opName, strategy, keys)
		}
		module := entryModule(resp, keys[0])
		if !strings.Contains(module, "'PlainDTO',,true]") {
			t.Errorf("the collapsed %s composite must be the noop short-form:\n%s", opName, module)
		}
		if strings.Contains(module, "import ") {
			t.Errorf("the collapsed %s composite must carry no imports:\n%s", opName, module)
		}
	}
	if all := allEntrySources(resp); strings.Contains(all, "JSON.stringify") || strings.Contains(all, "JSON.parse") {
		t.Errorf("no emitted module may still carry a native-JSON body — that moved into the runtime noop:\n%s", all)
	}
}

// TestPrune_LivePrimitivesStayEmitted is the control: a Date-bearing DTO
// keeps its rj entry (real `new Date(v)` rebuild) referenced by the composite
// and therefore emitted.
func TestPrune_LivePrimitivesStayEmitted(t *testing.T) {
	resp := scopeScan(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
type Stamped = {a: string; at: Date};
export const dec = createJsonDecoderFn<Stamped>(undefined, {strategy: 'mutate'});
`)
	if !hasFamilyEntry(resp, "restoreFromJsonMutate") {
		t.Error("rj must stay emitted when the decoder needs the Date rebuild")
	}
	if all := allEntrySources(resp); !strings.Contains(all, "rjFn") {
		t.Error("the jdMU composite must keep its rjFn binding for a Date-bearing DTO")
	}
}

// TestPrune_KeepsDirectlyDemandedNoopRoots — a rewrite-injected binding must
// always resolve, even when its entry is the noop short-form: createValidateFn
// over `any` collapses to identity, but the site imports `__rt_<val>_<id>`
// directly, so the module must survive the prune.
func TestPrune_KeepsDirectlyDemandedNoopRoots(t *testing.T) {
	resp := scopeScan(t, `import {createValidateFn} from '@mionjs/run-types';
export const isAnything = createValidateFn<any>();
`)
	keys := familyEntryKeys(resp, "validate")
	if len(keys) != 1 {
		t.Fatalf("expected exactly the demanded val entry to survive, got %v", keys)
	}
	if module := entryModule(resp, keys[0]); !strings.Contains(module, ",true]") {
		t.Errorf("the surviving val entry for `any` must be the noop short-form:\n%s", module)
	}
	if resp.Sites[0].FnId+"_"+resp.Sites[0].ID != keys[0] {
		t.Errorf("surviving key %q must be the site's own injected binding %q", keys[0], resp.Sites[0].FnId+"_"+resp.Sites[0].ID)
	}
}

// TestPrune_ReflectionAndPureFnModulesUntouched — non-typefn kinds are
// unconditional roots: a reflection-only file keeps its facade + runtype
// bundle payload.
func TestPrune_ReflectionAndPureFnModulesUntouched(t *testing.T) {
	resp := scopeScan(t, `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{a: string}>();
`)
	if !hasRunTypeData(resp) {
		t.Error("the runtype data bundle must never be pruned")
	}
	if resp.Sites[0].ID == "" || reflectionModule(resp, resp.Sites[0].ID) == "" {
		t.Error("the reflection facade for the demanded root must never be pruned")
	}
}

// TestPrune_AlwaysThrowPrimitiveSurvives — an unsupported root (symbol) makes
// rj an alwaysThrow entry, which is live, not noop: the composite keeps its
// binding and the module must stay emitted so createJsonDecoderFn<symbol>()
// throws with the json-restore-* code at factory-creation time instead of silently
// decoding garbage.
func TestPrune_AlwaysThrowPrimitiveSurvives(t *testing.T) {
	resp := scopeScan(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
export const dec = createJsonDecoderFn<symbol>(undefined, {strategy: 'mutate'});
`)
	if !hasFamilyEntry(resp, "restoreFromJsonMutate") {
		t.Error("the alwaysThrow rj entry must survive the prune — it is live, not noop")
	}
	if all := allEntrySources(resp); !strings.Contains(all, "rjFn") {
		t.Error("the jdMU composite must keep its rjFn binding to the alwaysThrow entry")
	}
}

// TestPrune_MixedSitesDoNotCrossContaminate — two decoder sites in one file,
// one over a plain DTO (rj noop → elided) and one over a Date-bearing DTO
// (rj live): exactly the live rj survives, keyed to the Date-bearing type,
// proving liveness is per-entry rather than per-family.
func TestPrune_MixedSitesDoNotCrossContaminate(t *testing.T) {
	resp := scopeScan(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
type PlainDTO = {a: string; b?: number};
type Stamped = {a: string; at: Date};
export const decPlain = createJsonDecoderFn<PlainDTO>(undefined, {strategy: 'mutate'});
export const decStamped = createJsonDecoderFn<Stamped>(undefined, {strategy: 'mutate'});
`)
	keys := familyEntryKeys(resp, "restoreFromJsonMutate")
	if len(keys) != 1 {
		t.Fatalf("expected exactly the Date-bearing rj entry to survive, got %v", keys)
	}
	var stampedID string
	for _, runType := range resp.RunTypes {
		if runType != nil && runType.TypeName == "Stamped" {
			stampedID = runType.ID
		}
	}
	if stampedID == "" {
		t.Fatal("Stamped runtype missing from the response")
	}
	if want := operations.PlainHash("restoreFromJsonMutate") + "_" + stampedID; keys[0] != want {
		t.Errorf("surviving rj key %q must belong to the Date-bearing type (%q)", keys[0], want)
	}
}

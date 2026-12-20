package typefunctions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// sortedCopy returns a sorted copy of s — cross-family deps are collected in
// map-iteration order, so equality assertions must compare order-independently.
func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// seedConflictPropUnionLookup registers structural ids for every member of the
// conflict-prop union fixture so both the write path (StructuralForHash on the
// bare member hash) and the read path (HashForStructural) can resolve the
// cross-family `val_big` / `val_dat` edges. Structural ids are arbitrary but must
// be stable across the two renders for the round-trip to hit.
func seedConflictPropUnionLookup(lookup *fakeLookup) {
	lookup.set("uni", "u:union")
	lookup.set("big", "b:bigint")
	lookup.set("dat", "d:date")
	lookup.set("ob1", "o1:obj")
	lookup.set("ob2", "o2:obj")
	lookup.set("pab", "pa:prop")
	lookup.set("pad", "pd:prop")
	lookup.setEach("ipn", "ips", "bin", "str")
}

// TestRenderFnModule_DiskCache_CrossFamilyRoundTrip: a disk hit keeps the walk's crossFamilyDeps for the conflict-prop union.
// Without CrossFamilyRefs the hit returns none, and demand collection silently drops the `val_<member>` roots.
func TestRenderFnModule_DiskCache_CrossFamilyRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	seedConflictPropUnionLookup(lookup)

	runTypes, rootID := buildConflictPropUnionFixture()
	refTable := buildRefTable(runTypes)
	settings := constants.CacheModules["prepareForJsonMutate"]
	prefix := innerPrefix(settings)
	opts := RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}

	// First render: walker runs, writes the entry (with CrossFamilyRefs).
	first := renderEntryWithDeps(refTable[rootID], settings, PrepareForJsonEmitter{}, prefix, refTable, opts, "", nil, false)
	if first.args == nil {
		t.Fatal("first render produced empty args for the conflict-prop union")
	}
	wantCross := sortedCopy(first.crossFamilyDeps)
	if len(wantCross) == 0 {
		t.Fatalf("fixture precondition: expected the fresh walk to capture cross-family edges, got none")
	}
	for _, want := range []string{valKey("big"), valKey("dat")} {
		if !containsStr(first.crossFamilyDeps, want) {
			t.Fatalf("fresh render missing cross-family edge %q (got %v)", want, first.crossFamilyDeps)
		}
	}

	// The on-disk entry must persist the cross-family edges as CrossFamilyRefs.
	cachePath := filepath.Join(root, "fp1", rootID, settings.Tag+".json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected cache file at %s: %v", cachePath, err)
	}
	var entry diskcache.RTEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatalf("cache file is not valid JSON: %v", err)
	}
	if entry.Format != diskcache.FormatVersion {
		t.Errorf("cache Format: got %d want %d", entry.Format, diskcache.FormatVersion)
	}
	if len(entry.CrossFamilyRefs) != len(wantCross) {
		t.Fatalf("persisted CrossFamilyRefs count: got %d (%+v) want %d", len(entry.CrossFamilyRefs), entry.CrossFamilyRefs, len(wantCross))
	}
	wantPrefix := operations.PlainHash("validate") + "_"
	gotRefDeps := make([]string, 0, len(entry.CrossFamilyRefs))
	for _, ref := range entry.CrossFamilyRefs {
		if ref.Prefix != wantPrefix {
			t.Errorf("CrossFamilyRef prefix: got %q want %q", ref.Prefix, wantPrefix)
		}
		// StructuralID must match the lookup's structural id for the bare hash
		// (the drift anchor); the reader revalidates against it.
		if string(ref.StructuralID) != lookup.StructuralForHash(ref.Hash) {
			t.Errorf("CrossFamilyRef sid for %q: got %q want %q", ref.Hash, ref.StructuralID, lookup.StructuralForHash(ref.Hash))
		}
		gotRefDeps = append(gotRefDeps, ref.Prefix+ref.Hash)
	}
	if got := sortedCopy(gotRefDeps); !equalStrSlices(got, wantCross) {
		t.Errorf("reconstructed deps from CrossFamilyRefs: got %v want %v", got, wantCross)
	}

	// The second render must hit the disk cache and keep crossFamilyDeps; the Args sentinel proves the walker did not re-run.
	entry.Args = []string{"'pj_uni'", "'CACHE_SENTINEL'", "undefined", "true"}
	mutated, _ := json.Marshal(entry)
	if err := os.WriteFile(cachePath, mutated, 0o644); err != nil {
		t.Fatal(err)
	}
	second := renderEntryWithDeps(refTable[rootID], settings, PrepareForJsonEmitter{}, prefix, refTable, opts, "", nil, false)
	if renderFnArgs(second.args) != renderFnArgs(entry.Args) {
		t.Fatalf("second render did not hit the disk cache (args=%q, want the mutated sentinel)", renderFnArgs(second.args))
	}
	if got := sortedCopy(second.crossFamilyDeps); !equalStrSlices(got, wantCross) {
		t.Errorf("cache hit lost cross-family edges: got %v want %v", got, wantCross)
	}
}

// TestCrossFamilyDeps_DiskCacheHit_PreservesModuleDeps: a warm collect keeps the union's cross-family SoftDeps.
// The resolver's cross-family fixpoint reads them, so a hit must not drop union discrimination edges.
func TestCrossFamilyDeps_DiskCacheHit_PreservesModuleDeps(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	seedConflictPropUnionLookup(lookup)

	runTypes, rootID := buildConflictPropUnionFixture()
	refTable := buildRefTable(runTypes)
	// `pj` is the "mutate" JSON strategy's prepareForJson.
	dump := protocol.Dump{
		RunTypes: runTypes,
		Sites:    []protocol.Site{{ID: "uni", Demand: []protocol.SiteDemand{{FamilyTag: "pj"}}}},
	}
	opts := RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}

	rootKey := operations.PlainHash("prepareForJsonMutate") + "_" + rootID
	cold := FamilyByKey("prepareForJsonMutate").Collect(dump, opts, nil)
	coldEntry := cold[rootKey]
	if coldEntry == nil {
		t.Fatalf("cold collect missing the union root entry %q", rootKey)
	}
	for _, want := range []string{valKey("big"), valKey("dat")} {
		if !containsStr(coldEntry.SoftDeps, want) {
			t.Fatalf("cold SoftDeps missing cross-family edge %q (got %v)", want, coldEntry.SoftDeps)
		}
	}

	// Now disk-cached: the persisted CrossFamilyRefs must reproduce identical SoftDeps.
	warm := FamilyByKey("prepareForJsonMutate").Collect(dump, opts, nil)
	warmEntry := warm[rootKey]
	if warmEntry == nil {
		t.Fatalf("warm collect missing the union root entry %q", rootKey)
	}
	if !equalStrSlices(sortedCopy(coldEntry.SoftDeps), sortedCopy(warmEntry.SoftDeps)) {
		t.Errorf("warm (disk-cache-hit) SoftDeps differ from cold SoftDeps:\ncold: %v\nwarm: %v", coldEntry.SoftDeps, warmEntry.SoftDeps)
	}
	// Emitted bytes never depend on cache temperature, after the post-pass too.
	if warmEntry.ArgsText() != coldEntry.ArgsText() {
		t.Errorf("warm ArgsText differs from cold:\ncold: %s\nwarm: %s", coldEntry.ArgsText(), warmEntry.ArgsText())
	}
	for _, graph := range []entrymodules.Graph{cold, warm} {
		graph.Add(&entrymodules.Entry{Key: valKey("big"), Kind: entrymodules.KindTypeFn, FamilyTag: "val", Args: []string{quoteJS(valKey("big"))}})
		graph.Add(&entrymodules.Entry{Key: valKey("dat"), Kind: entrymodules.KindMissing})
		DropUnrenderedLookups(graph)
	}
	if warmEntry.ArgsText() != coldEntry.ArgsText() {
		t.Errorf("after the post-pass, warm ArgsText differs from cold:\ncold: %s\nwarm: %s", coldEntry.ArgsText(), warmEntry.ArgsText())
	}
	if slot := warmEntry.FnArgs[fnArgRTDependencies]; !strings.Contains(slot, quoteJS(valKey("big"))) || strings.Contains(slot, quoteJS(valKey("dat"))) {
		t.Errorf("rtDependencies slot = %s, want the rendered %q and not the stub %q", slot, valKey("big"), valKey("dat"))
	}
}

// TestRenderFnModule_DiskCache_CrossFamilyHashDriftMiss: a re-hashed cross-family member misses, as ChildRefs drift does.
func TestRenderFnModule_DiskCache_CrossFamilyHashDriftMiss(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("uni", "u:union")

	// The ref claims `b:bigint` hashed to "staleBig"; the current lookup says "freshBig".
	lookup.set("freshBig", "b:bigint")
	cachePath := filepath.Join(root, "fp1", "uni", "pj.json")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := diskcache.RTEntry{
		Format:       diskcache.FormatVersion,
		StructuralID: "u:union",
		Args:         []string{"'pj_uni'", "'STALE_CROSS_MARKER'", "undefined", "true"},
		CrossFamilyRefs: []diskcache.CrossFamilyRef{
			{Prefix: "val_", StructuralID: "b:bigint", Hash: "staleBig"},
		},
	}
	raw, _ := json.Marshal(stale)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// The cross-family ref drift ("freshBig" != baked "staleBig") must reject the cache.
	runTypes, rootID := buildConflictPropUnionFixture()
	refTable := buildRefTable(runTypes)
	// The remaining members let the post-miss walk and its rewrite resolve.
	lookup.set("dat", "d:date")
	lookup.set("ob1", "o1:obj")
	lookup.set("ob2", "o2:obj")
	lookup.set("pab", "pa:prop")
	lookup.set("pad", "pd:prop")

	settings := constants.CacheModules["prepareForJsonMutate"]
	rendered := renderEntryWithDeps(refTable[rootID], settings, PrepareForJsonEmitter{}, innerPrefix(settings), refTable, RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}, "", nil, false)
	if rendered.args == nil {
		t.Fatal("post-miss render produced empty args")
	}
	if renderFnArgs(rendered.args) == renderFnArgs(stale.Args) {
		t.Errorf("cross-family hash drift should miss, but stale args were returned: %q", renderFnArgs(rendered.args))
	}
	// The fresh walk re-derives the real edges (with the current member hashes).
	for _, want := range []string{valKey("dat")} {
		if !containsStr(rendered.crossFamilyDeps, want) {
			t.Errorf("post-miss render missing fresh cross-family edge %q (got %v)", want, rendered.crossFamilyDeps)
		}
	}
}

// TestRenderFnModule_DiskCache_FormatV1IsMiss: a v1 file (no CrossFamilyRefs) misses, or unions silently break.
func TestRenderFnModule_DiskCache_FormatV1IsMiss(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("abc123", "1:atomic")

	cachePath := filepath.Join(root, "fp1", "abc123", "val.json")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	// Hand-write a v1-shaped file: Format=1, no crossFamilyRefs key.
	v1 := map[string]any{
		"version":      1,
		"structuralID": "1:atomic",
		"argsText":     "'val_abc123','V1_STALE_MARKER',undefined,true",
		"childRefs":    []any{},
	}
	raw, _ := json.Marshal(v1)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	dump := protocol.Dump{RunTypes: []*reflection.RunType{{ID: "abc123", Kind: reflection.KindString}}}
	rendered := renderEntryWithDeps(dump.RunTypes[0], constants.CacheModules["validate"], ValidateEmitter{}, "val_", buildRefTable(dump.RunTypes), RenderOpts{Store: store, Lookup: lookup}, "", nil, false)
	if renderFnArgs(rendered.args) == v1["argsText"] {
		t.Errorf("v1 file should be a miss under FormatVersion %d, but the stale v1 args were returned", diskcache.FormatVersion)
	}

	// After the miss the renderer rewrites a file the current build accepts.
	rewritten, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	var fresh diskcache.RTEntry
	if err := json.Unmarshal(rewritten, &fresh); err != nil {
		t.Fatal(err)
	}
	if fresh.Format != diskcache.FormatVersion {
		t.Errorf("rewritten file Format: got %d want %d", fresh.Format, diskcache.FormatVersion)
	}
}

// equalStrSlices reports element-wise equality of two string slices.
func equalStrSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

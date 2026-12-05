package typefunctions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// buildStringPropObjectFixture builds `{a: string}` — a validationErrors body
// over it reaches @mionjs/run-types/src/runtypes/pure-fns-utils#newRunTypeErr (the only pure-fn edge), with no same-family
// child deps (the string prop inlines), so PureFnRefs is the sole persisted edge.
func buildStringPropObjectFixture() ([]*reflection.RunType, string) {
	stringRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	propA := &reflection.RunType{ID: "pA", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: &reflection.RunType{ID: "str", Kind: reflection.KindRef}}
	obj := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{ID: "pA", Kind: reflection.KindRef}}}
	return []*reflection.RunType{obj, propA, stringRT}, "obj1"
}

// TestRenderFnModule_DiskCache_PureFnRefsRoundTrip — the pure-fn twin of the
// cross-family round-trip. A validationErrors entry reaches purefnids.NewRunTypeErr;
// rendering once with a wired Store persists it as PureFnRefs, and a second
// render must HIT the disk cache (walker never runs) yet return the SAME
// pureFnDeps. Without the persistence a warm entry rebuilds empty SoftDeps and
// drops its built-in pure-fn import (a runtime getPureFn(...) === undefined).
func TestRenderFnModule_DiskCache_PureFnRefsRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("obj1", "o:obj")

	runTypes, rootID := buildStringPropObjectFixture()
	refTable := buildRefTable(runTypes)
	settings := constants.CacheModules["validationErrors"]
	prefix := innerPrefix(settings)
	opts := RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}

	first := renderEntryWithDeps(refTable[rootID], settings, ValidationErrorsEmitter{}, prefix, refTable, opts, "", nil, false)
	if first.args == nil {
		t.Fatal("first render produced empty args")
	}
	if !containsStr(first.pureFnDeps, purefnids.NewRunTypeErr) {
		t.Fatalf("fresh render missing pure-fn edge "+purefnids.NewRunTypeErr+" (got %v)", first.pureFnDeps)
	}

	// The on-disk entry must persist the pure-fn edges as PureFnRefs, under v15.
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
	if !equalStrSlices(entry.PureFnRefs, []string{purefnids.NewRunTypeErr}) {
		t.Fatalf("persisted PureFnRefs: got %v want ["+purefnids.NewRunTypeErr+"]", entry.PureFnRefs)
	}

	// Second render: must HIT the disk cache and return the SAME pureFnDeps.
	// Mutate Args to a sentinel to prove the walker did not re-run.
	entry.Args = []string{"'ve_obj1'", "'CACHE_SENTINEL'", "undefined", "true"}
	mutated, _ := json.Marshal(entry)
	if err := os.WriteFile(cachePath, mutated, 0o644); err != nil {
		t.Fatal(err)
	}
	second := renderEntryWithDeps(refTable[rootID], settings, ValidationErrorsEmitter{}, prefix, refTable, opts, "", nil, false)
	if renderFnArgs(second.args) != renderFnArgs(entry.Args) {
		t.Fatalf("second render did not hit the disk cache (args=%q)", renderFnArgs(second.args))
	}
	if !equalStrSlices(second.pureFnDeps, []string{purefnids.NewRunTypeErr}) {
		t.Errorf("cache hit lost pure-fn edges: got %v want ["+purefnids.NewRunTypeErr+"]", second.pureFnDeps)
	}
}

// TestRenderFnModule_DiskCache_PureFnRefsSurfaceOnSoftDeps — the warm collect
// must reproduce the same SoftDeps pure-fn edge as a cold collect, so a
// disk-cache hit still imports the built-in module.
func TestRenderFnModule_DiskCache_PureFnRefsSurfaceOnSoftDeps(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("obj1", "o:obj")

	runTypes, rootID := buildStringPropObjectFixture()
	refTable := buildRefTable(runTypes)
	dump := protocol.Dump{
		RunTypes: runTypes,
		Sites:    []protocol.Site{{ID: rootID, Demand: []protocol.SiteDemand{{FamilyTag: "verr"}}}},
	}
	opts := RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}
	rootKey := valErrKey(rootID)

	cold := FamilyByKey("validationErrors").Collect(dump, opts, nil)
	coldEntry := cold[rootKey]
	if coldEntry == nil {
		t.Fatalf("cold collect missing the root entry %q", rootKey)
	}
	if !containsStr(coldEntry.SoftDeps, purefnids.NewRunTypeErr) {
		t.Fatalf("cold SoftDeps missing pure-fn edge (got %v)", coldEntry.SoftDeps)
	}

	warm := FamilyByKey("validationErrors").Collect(dump, opts, nil)
	warmEntry := warm[rootKey]
	if warmEntry == nil {
		t.Fatalf("warm collect missing the root entry %q", rootKey)
	}
	if !equalStrSlices(sortedCopy(coldEntry.SoftDeps), sortedCopy(warmEntry.SoftDeps)) {
		t.Errorf("warm SoftDeps differ from cold:\ncold: %v\nwarm: %v", coldEntry.SoftDeps, warmEntry.SoftDeps)
	}
}

func valErrKey(id string) string {
	return innerPrefix(constants.CacheModules["validationErrors"]) + id
}

// TestRenderFnModule_DiskCache_PureFnRefsDriftMisses — a pure fn's id is the
// hash of its body, so an id the binary no longer knows means that body was
// edited since this entry was written. Nothing else catches it: the TYPE did not
// change, so the entry's structural id and every ChildRef still agree, and the
// hit would hand back an ArgsText baking `utl.getPureFn('<retired id>')`.
// Delivery then finds no such built-in, AddMissingStubs inserts a KindMissing
// stub, and the validator silently degrades — on every build, until someone
// wipes node_modules/.cache by hand.
func TestRenderFnModule_DiskCache_PureFnRefsDriftMisses(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("obj1", "o:obj")

	runTypes, rootID := buildStringPropObjectFixture()
	refTable := buildRefTable(runTypes)
	settings := constants.CacheModules["validationErrors"]
	prefix := innerPrefix(settings)
	opts := RenderOpts{Store: store, Lookup: lookup, RefTable: refTable}

	first := renderEntryWithDeps(refTable[rootID], settings, ValidationErrorsEmitter{}, prefix, refTable, opts, "", nil, false)
	if first.args == nil {
		t.Fatal("first render produced empty args")
	}

	cachePath := filepath.Join(root, "fp1", rootID, settings.Tag+".json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected cache file at %s: %v", cachePath, err)
	}
	var entry diskcache.RTEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatalf("cache file is not valid JSON: %v", err)
	}

	// Stand in for newRunTypeErr's body being edited: same package, a hash this
	// binary was never compiled against. The sentinel proves whether the reader
	// served the file or re-walked.
	staleID := purefnids.IDPrefix + "0000000000000f"
	if purefnids.Has(staleID) {
		t.Fatalf("fixture id %q is a real built-in, pick another", staleID)
	}
	entry.PureFnRefs = []string{staleID}
	entry.Args = []string{"'ve_obj1'", "'CACHE_SENTINEL'", "undefined", "true"}
	mutated, _ := json.Marshal(entry)
	if err := os.WriteFile(cachePath, mutated, 0o644); err != nil {
		t.Fatal(err)
	}

	second := renderEntryWithDeps(refTable[rootID], settings, ValidationErrorsEmitter{}, prefix, refTable, opts, "", nil, false)
	if renderFnArgs(second.args) == renderFnArgs(entry.Args) {
		t.Fatal("entry with a retired pure-fn id was served from disk; it must miss")
	}
	if !containsStr(second.pureFnDeps, purefnids.NewRunTypeErr) {
		t.Errorf("re-walk lost the live pure-fn edge: got %v", second.pureFnDeps)
	}
	if containsStr(second.pureFnDeps, staleID) {
		t.Errorf("re-walk carried the retired id %q forward", staleID)
	}
}

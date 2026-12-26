package typefunctions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// fakeLookup satisfies diskcache.HashLookup with two in-memory maps. Used by
// disk-cache integration tests so they can run without a real
// runtype.Cache (which would require a tsgo checker to populate).
type fakeLookup struct {
	structuralByHash map[string]string
	hashByStructural map[string]string
	placeholders     map[string]bool
}

func newFakeLookup() *fakeLookup {
	return &fakeLookup{
		structuralByHash: map[string]string{},
		hashByStructural: map[string]string{},
	}
}

func (f *fakeLookup) set(hash, structural string) {
	f.structuralByHash[hash] = structural
	f.hashByStructural[structural] = hash
}

// setEach interns ids under a made-up structural id each: a walk writes its entry only when every node it read has one.
func (f *fakeLookup) setEach(ids ...string) {
	for _, id := range ids {
		f.set(id, "sid:"+id)
	}
}

func (f *fakeLookup) StructuralForHash(hash string) string {
	return f.structuralByHash[hash]
}

func (f *fakeLookup) HashForStructural(structural string) string {
	return f.hashByStructural[structural]
}

func (f *fakeLookup) IsPlaceholder(hash string) bool {
	return f.placeholders[hash]
}

// TestRenderFnModule_DiskCache_RoundTrip: output survives the cache layer unchanged, and later renders read the file.
func TestRenderFnModule_DiskCache_RoundTrip(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("abc123", "1:atomic")

	dump := protocol.Dump{
		RunTypes: []*reflection.RunType{
			{ID: "abc123", Kind: reflection.KindString},
		},
	}
	opts := RenderOpts{Store: store, Lookup: lookup}

	first := joinEntries(t, FamilyByKey("validate").Collect(dump, opts, nil))

	cachePath := filepath.Join(root, "fp1", "abc123", "val.json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected cache file at %s, got %v", cachePath, err)
	}
	var entry diskcache.RTEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatalf("cache file is not valid JSON: %v", err)
	}
	if entry.Format != diskcache.FormatVersion {
		t.Errorf("cache file Format: got %d want %d", entry.Format, diskcache.FormatVersion)
	}
	if entry.StructuralID != "1:atomic" {
		t.Errorf("cache StructuralID: got %q want %q", entry.StructuralID, "1:atomic")
	}
	if !strings.Contains(renderFnArgs(entry.Args), valKey("abc123")) {
		t.Errorf("cache Args missing innerName %q: %q", valKey("abc123"), entry.Args)
	}

	second := joinEntries(t, FamilyByKey("validate").Collect(dump, opts, nil))
	if first != second {
		t.Errorf("cache round-trip changed output:\nfirst:\n%s\nsecond:\n%s", first, second)
	}

	// A mutated cached Args must leak into the output, proving the read path is consulted.
	entry.Args = []string{"'val_abc123'", "'CACHE_MARKER_SENTINEL'", "undefined", "true"}
	mutated, _ := json.Marshal(entry)
	if err := os.WriteFile(cachePath, mutated, 0o644); err != nil {
		t.Fatal(err)
	}
	third := joinEntries(t, FamilyByKey("validate").Collect(dump, opts, nil))
	if !strings.Contains(third, "CACHE_MARKER_SENTINEL") {
		t.Errorf("cache read path not exercised — sentinel missing from third render:\n%s", third)
	}
}

// TestRenderFnModule_DiskCache_ChildHashDriftMiss: a child ref with a stale hash misses and recompiles fresh.
func TestRenderFnModule_DiskCache_ChildHashDriftMiss(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	lookup.set("abc123", "1:atomic")
	lookup.set("childHash", "2:atomic")

	// A ChildRefs hash the current lookup lacks simulates cross-build drift.
	cachePath := filepath.Join(root, "fp1", "abc123", "val.json")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := diskcache.RTEntry{
		Format:       diskcache.FormatVersion,
		StructuralID: "1:atomic",
		Args:         []string{"'val_abc123'", "'STALE_MARKER'", "undefined", "true"},
		ChildRefs: []diskcache.ChildRef{
			// Unregistered, so HashForStructural returns "" and the read misses.
			{StructuralID: "ghostStructural", Hash: "ghostHash"},
		},
	}
	raw, _ := json.Marshal(stale)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	dump := protocol.Dump{
		RunTypes: []*reflection.RunType{
			{ID: "abc123", Kind: reflection.KindString},
		},
	}
	out := joinEntries(t, FamilyByKey("validate").Collect(dump, RenderOpts{Store: store, Lookup: lookup}, nil))
	if strings.Contains(out, "STALE_MARKER") {
		t.Errorf("stale cache should have been rejected, but STALE_MARKER appears in:\n%s", out)
	}

	// After the miss the cache file is rewritten without the ghost child.
	rewritten, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	var fresh diskcache.RTEntry
	if err := json.Unmarshal(rewritten, &fresh); err != nil {
		t.Fatal(err)
	}
	if len(fresh.ChildRefs) != 0 {
		t.Errorf("rewritten entry should have no child refs, got %+v", fresh.ChildRefs)
	}
	if strings.Contains(renderFnArgs(fresh.Args), "STALE_MARKER") {
		t.Errorf("rewritten entry still has stale marker: %q", fresh.Args)
	}
}

// TestRenderFnModule_DiskCache_HeaderStructuralMismatch: a typeID now on another structural id (collision drift) misses.
func TestRenderFnModule_DiskCache_HeaderStructuralMismatch(t *testing.T) {
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	lookup := newFakeLookup()
	// The build maps abc123 → "1:atomic"; the file claims "9:something-else".
	lookup.set("abc123", "1:atomic")

	cachePath := filepath.Join(root, "fp1", "abc123", "val.json")
	_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
	stale := diskcache.RTEntry{
		Format:       diskcache.FormatVersion,
		StructuralID: "9:something-else",
		Args:         []string{"'val_abc123'", "'STALE_MARKER'", "undefined", "true"},
	}
	raw, _ := json.Marshal(stale)
	_ = os.WriteFile(cachePath, raw, 0o644)

	dump := protocol.Dump{
		RunTypes: []*reflection.RunType{{ID: "abc123", Kind: reflection.KindString}},
	}
	out := joinEntries(t, FamilyByKey("validate").Collect(dump, RenderOpts{Store: store, Lookup: lookup}, nil))
	if strings.Contains(out, "STALE_MARKER") {
		t.Errorf("header structural-id mismatch should miss, got:\n%s", out)
	}
}

// nodeRefLookup interns every node of strictDump, whose `a: string` member inlines into the validator.
func nodeRefLookup() *fakeLookup {
	lookup := newFakeLookup()
	lookup.setEach("obj1", "pa1", "pb1", "str1", "num1")
	return lookup
}

// staleValidator writes obj1's validator, then plants a marker in it so a hit shows in the next render.
func staleValidator(t *testing.T, root string) {
	t.Helper()
	opts := RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: nodeRefLookup()}
	joinEntries(t, FamilyByKey("validate").Collect(strictDump(), opts, nil))
	cachePath := filepath.Join(root, "fp1", "obj1", "val.json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected a cache file: %v", err)
	}
	var entry diskcache.RTEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(entry.NodeRefs, func(ref diskcache.NodeRef) bool { return ref.Hash == "str1" }) {
		t.Fatalf("the inlined string node is not among the NodeRefs: %+v", entry.NodeRefs)
	}
	entry.Args[1] = "'STALE_MARKER'"
	raw, _ = json.Marshal(entry)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if hit := joinEntries(t, FamilyByKey("validate").Collect(strictDump(), opts, nil)); !strings.Contains(hit, "STALE_MARKER") {
		t.Fatalf("control failed: an unchanged build should hit the planted entry:\n%s", hit)
	}
}

// An inlined node that no ChildRef covers still misses when its hash moved: the typed text spells the old one.
func TestRenderFnModule_DiskCache_NodeRefHashDriftMisses(t *testing.T) {
	root := t.TempDir()
	staleValidator(t, root)
	lookup := nodeRefLookup()
	lookup.set("str2", "sid:str1")
	dump := strictDump()
	dump.RunTypes[0].ID = "str2"
	dump.RunTypes[2].Child.ID = "str2"
	out := joinEntries(t, FamilyByKey("validate").Collect(dump, RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: lookup}, nil))
	if strings.Contains(out, "STALE_MARKER") {
		t.Errorf("a moved inlined node must miss, got:\n%s", out)
	}
}

// A node's TypeName stays out of its structural id yet decides inlining and the typeName slot, so a change misses.
func TestRenderFnModule_DiskCache_NodeRefTypeNameDriftMisses(t *testing.T) {
	root := t.TempDir()
	staleValidator(t, root)
	dump := strictDump()
	dump.RunTypes[0].TypeName = "Renamed"
	out := joinEntries(t, FamilyByKey("validate").Collect(dump, RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: nodeRefLookup()}, nil))
	if strings.Contains(out, "STALE_MARKER") {
		t.Errorf("a renamed inlined node must miss, got:\n%s", out)
	}
}

// A union's member order stays out of its structural id yet decides each member's wire index, so a swap misses.
func TestRenderFnModule_DiskCache_NodeRefUnionOrderDriftMisses(t *testing.T) {
	str := &reflection.RunType{ID: "str1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num1", Kind: reflection.KindNumber}
	render := func(store *diskcache.Store, members ...string) string {
		union := &reflection.RunType{ID: "obj1", Kind: reflection.KindUnion}
		for _, id := range members {
			union.Children = append(union.Children, &reflection.RunType{Kind: reflection.KindRef, ID: id})
		}
		union.SafeUnionChildren = union.Children
		dump := protocol.Dump{RunTypes: []*reflection.RunType{str, num, union}}
		return joinEntries(t, FamilyByKey("validate").Collect(dump, RenderOpts{Store: store, Lookup: nodeRefLookup()}, nil))
	}
	root := t.TempDir()
	store := diskcache.New(root, "fp1")
	first, cold := render(store, "str1", "num1"), render(nil, "num1", "str1")
	if first == cold {
		t.Fatalf("control failed: the order must change the text:\n%s", first)
	}
	if _, err := os.Stat(filepath.Join(root, "fp1", "obj1", "val.json")); err != nil {
		t.Fatalf("control failed: the first render persisted no entry: %v", err)
	}
	if warm := render(store, "num1", "str1"); warm != cold {
		t.Errorf("a swapped union must miss\ncold:\n%s\nwarm:\n%s", cold, warm)
	}
}

// A walk that read a collision placeholder writes nothing: that build fails, and its ids mean nothing to the next one.
func TestRenderFnModule_DiskCache_PlaceholderNeverWritten(t *testing.T) {
	root := t.TempDir()
	lookup := nodeRefLookup()
	lookup.placeholders = map[string]bool{"str1": true}
	joinEntries(t, FamilyByKey("validate").Collect(strictDump(), RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: lookup}, nil))
	if _, err := os.Stat(filepath.Join(root, "fp1", "obj1", "val.json")); err == nil {
		t.Errorf("an entry that read a placeholder id was persisted")
	}
}

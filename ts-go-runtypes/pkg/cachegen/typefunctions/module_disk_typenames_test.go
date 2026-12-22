package typefunctions

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// restoreEntry renders obj1's decoder, which names its value type when typed.
func restoreEntry(root string, mode constants.EmitMode) ([]codenode.TypeName, string) {
	for _, entry := range FamilyByKey("restoreFromJsonClone").Collect(strictDump(), RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: nodeRefLookup(), EmitMode: mode}, nil) {
		if KeyTypeID(entry.Key) == "obj1" {
			return entry.TypeNames, entry.ArgsText()
		}
	}
	return nil, ""
}

func TestDiskCache_TypeNamesReplayAsWritten(t *testing.T) {
	want := []codenode.TypeName{codenode.RTUtils, {Module: codenode.ValueType, ID: "obj1"}}
	root := t.TempDir()
	for _, pass := range []string{"cold", "warm"} {
		names, _ := restoreEntry(root, constants.EmitTS)
		if !slices.Equal(names, want) {
			t.Errorf("%s: the decoder names %v, want %v", pass, names, want)
		}
	}
	if names, _ := restoreEntry(t.TempDir(), constants.EmitCode); len(names) != 0 {
		t.Errorf("untyped code names %v, want no type", names)
	}
}

func TestDiskCache_EveryEntryNamesTheSameTypesWarm(t *testing.T) {
	tags := []string{"val", "verr", "jsc", "pjs", "rjs", "jeCL", "jdCL", "jpCL"}
	var demand []protocol.SiteDemand
	for _, tag := range tags {
		demand = append(demand, protocol.SiteDemand{FamilyTag: tag})
	}
	root := t.TempDir()
	tagOf := map[string]string{}
	pass := func() map[string][]codenode.TypeName {
		opts := RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: nodeRefLookup(), EmitMode: constants.EmitTS}
		dump := strictDump()
		dump.Sites = []protocol.Site{{File: "a.ts", ID: "obj1", Demand: demand}}
		names := map[string][]codenode.TypeName{}
		rendered := entrymodules.Graph{}
		for _, family := range []string{"validate", "validationErrors", "jsonSchema", "prepareForJsonClone", "restoreFromJsonClone"} {
			for key, entry := range FamilyByKey(family).Collect(dump, opts, nil) {
				names[key], tagOf[key] = entry.TypeNames, entry.FamilyTag
				rendered[key] = entry
			}
		}
		for key, entry := range CollectJsonCompositeEntries(dump, opts, rendered) {
			names[key], tagOf[key] = entry.TypeNames, entry.FamilyTag
		}
		return names
	}
	cold := pass()
	for _, tag := range tags {
		if _, err := os.Stat(filepath.Join(root, "fp1", "obj1", tag+".json")); err != nil {
			t.Errorf("%s is not cached, so its warm read proves nothing: %v", tag, err)
		}
	}
	warm := pass()
	if !maps.EqualFunc(cold, warm, slices.Equal) {
		t.Errorf("cold names %v, warm %v", cold, warm)
	}
	named := map[string]bool{}
	for key, names := range cold {
		if slices.Contains(names, codenode.RTUtils) {
			named[tagOf[key]] = true
		}
	}
	for _, tag := range tags {
		if !named[tag] {
			t.Errorf("no %s entry names RTUtils: %v", tag, cold)
		}
	}
}

// TestDiskCache_TypeNameRecordEdited: an untrusted record is a miss, so no name ever points at another type.
func TestDiskCache_TypeNameRecordEdited(t *testing.T) {
	const marker = "/* planted */"
	for name, row := range map[string]struct {
		edit func(entry *diskcache.RTEntry)
		hits bool
	}{
		"unchanged":            {func(*diskcache.RTEntry) {}, true},
		"node refs reordered":  {func(entry *diskcache.RTEntry) { slices.Reverse(entry.NodeRefs) }, true},
		"a prefix of no kind":  {func(entry *diskcache.RTEntry) { entry.TypeNames[1].Prefix = "X_" }, false},
		"a class data prefix":  {func(entry *diskcache.RTEntry) { entry.TypeNames[1].Prefix = constants.ClassDataRefPrefix }, false},
		"a class handler":      {func(entry *diskcache.RTEntry) { entry.TypeNames[1].Prefix = constants.ClassHandlerRefPrefix }, false},
		"a hash never read":    {func(entry *diskcache.RTEntry) { entry.TypeNames[1].ID = "other" }, false},
		"an empty hash":        {func(entry *diskcache.RTEntry) { entry.TypeNames[1].ID = "" }, false},
		"no run-types name":    {func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "RTUtil" }, false},
		"an empty name":        {func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "" }, false},
		"a hash as a name":     {func(entry *diskcache.RTEntry) { entry.TypeNames[1].Prefix = "" }, false},
		"its node ref dropped": {func(entry *diskcache.RTEntry) { entry.NodeRefs = nil }, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			cold, text := restoreEntry(root, constants.EmitTS)
			cachePath := filepath.Join(root, "fp1", "obj1", FamilyByKey("restoreFromJsonClone").Settings.Tag+".json")
			raw, err := os.ReadFile(cachePath)
			if err != nil {
				t.Fatal(err)
			}
			var entry diskcache.RTEntry
			if err := json.Unmarshal(raw, &entry); err != nil {
				t.Fatal(err)
			}
			row.edit(&entry)
			entry.Args[len(entry.Args)-1] += marker
			raw, _ = json.Marshal(entry)
			if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			names, warmText := restoreEntry(root, constants.EmitTS)
			if !slices.Equal(names, cold) {
				t.Errorf("names %v, want the cold build's %v", names, cold)
			}
			if hit := warmText == text+marker; hit != row.hits || !hit && warmText != text {
				t.Errorf("read the entry back = %v, want %v:\n%s", hit, row.hits, warmText)
			}
		})
	}
}

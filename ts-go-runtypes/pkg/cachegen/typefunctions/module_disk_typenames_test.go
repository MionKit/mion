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

// diskEntry renders obj1's entry of a family: a typed decoder names its value type, a typed errors fn run-types' names.
func diskEntry(root, familyKey string, mode constants.EmitMode) ([]codenode.TypeName, string) {
	for _, entry := range FamilyByKey(familyKey).Collect(strictDump(), RenderOpts{Store: diskcache.New(root, "fp1"), Lookup: nodeRefLookup(), EmitMode: mode}, nil) {
		if KeyTypeID(entry.Key) == "obj1" {
			return entry.TypeNames, entry.ArgsText()
		}
	}
	return nil, ""
}

func TestDiskCache_TypeNamesReplayAsWritten(t *testing.T) {
	want := []codenode.TypeName{{Module: codenode.ValueType, ID: "obj1"}}
	root := t.TempDir()
	for _, pass := range []string{"cold", "warm"} {
		names, _ := diskEntry(root, "restoreFromJsonClone", constants.EmitTS)
		if !slices.Equal(names, want) {
			t.Errorf("%s: the decoder names %v, want %v", pass, names, want)
		}
	}
	if names, _ := diskEntry(t.TempDir(), "restoreFromJsonClone", constants.EmitCode); len(names) != 0 {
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
		if len(names) > 0 {
			named[tagOf[key]] = true
		}
	}
	for _, tag := range tags {
		// A schema builder returns `any`.
		if named[tag] == (tag == "jsc") {
			t.Errorf("a %s entry names types = %v: %v", tag, named[tag], cold)
		}
	}
}

// TestDiskCache_TypeNameRecordEdited: an untrusted record is a miss, so no name ever points at another type.
func TestDiskCache_TypeNameRecordEdited(t *testing.T) {
	const marker = "/* planted */"
	const decoder, errorsFn = "restoreFromJsonClone", "validationErrors"
	for name, row := range map[string]struct {
		familyKey string
		edit      func(entry *diskcache.RTEntry)
		hits      bool
	}{
		"unchanged":            {decoder, func(*diskcache.RTEntry) {}, true},
		"node refs reordered":  {decoder, func(entry *diskcache.RTEntry) { slices.Reverse(entry.NodeRefs) }, true},
		"a prefix of no kind":  {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].Prefix = "X_" }, false},
		"a class data prefix":  {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].Prefix = constants.ClassDataRefPrefix }, false},
		"a class handler":      {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].Prefix = constants.ClassHandlerRefPrefix }, false},
		"a class check":        {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].Prefix = constants.ClassCheckRefPrefix }, false},
		"a hash never read":    {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "other" }, false},
		"an empty hash":        {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "" }, false},
		"no run-types name":    {errorsFn, func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "RTUtil" }, false},
		"an empty name":        {errorsFn, func(entry *diskcache.RTEntry) { entry.TypeNames[0].ID = "" }, false},
		"a hash as a name":     {decoder, func(entry *diskcache.RTEntry) { entry.TypeNames[0].Prefix = "" }, false},
		"its node ref dropped": {decoder, func(entry *diskcache.RTEntry) { entry.NodeRefs = nil }, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			cold, text := diskEntry(root, row.familyKey, constants.EmitTS)
			cachePath := filepath.Join(root, "fp1", "obj1", FamilyByKey(row.familyKey).Settings.Tag+".json")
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
			names, warmText := diskEntry(root, row.familyKey, constants.EmitTS)
			if !slices.Equal(names, cold) {
				t.Errorf("names %v, want the cold build's %v", names, cold)
			}
			if hit := warmText == text+marker; hit != row.hits || !hit && warmText != text {
				t.Errorf("read the entry back = %v, want %v:\n%s", hit, row.hits, warmText)
			}
		})
	}
}

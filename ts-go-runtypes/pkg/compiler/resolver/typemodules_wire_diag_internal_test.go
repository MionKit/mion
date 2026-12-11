package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestReportUnprintableWire: the warning lands on the entry's first call site and names the type.
func TestReportUnprintableWire(t *testing.T) {
	entry := &entrymodules.Entry{Key: "Ky89_abc", FamilyTag: "rjs"}
	site := diagnostics.Site{FilePath: "a.ts", StartLine: 3}
	var sink []diagnostics.Diagnostic
	opts := typeModuleOpts{
		provenance: map[string][]diagnostics.Site{typefunctions.ProvenanceKey(typefunctions.KeyTypeID(entry.Key), entry.FamilyTag): {site}},
		diagSink:   &sink,
	}
	reportUnprintableWire(entry, "abc", &reflection.RunType{TypeName: "Odd"}, opts)
	reportUnprintableWire(&entrymodules.Entry{Key: "Ky89_xyz", FamilyTag: "rjs"}, "xyz", &reflection.RunType{}, opts)
	if len(sink) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", sink)
	}
	if sink[0].Code != diagnostics.CodeWireTypeUnprintable || sink[0].Site != site || sink[0].Args[0] != "Odd" {
		t.Errorf("first diag should sit on the call site and name Odd: %+v", sink[0])
	}
	if sink[1].Site != (diagnostics.Site{}) || sink[1].Args[0] != "xyz" {
		t.Errorf("a type with no call site and no name falls back to an empty site and its id: %+v", sink[1])
	}
}

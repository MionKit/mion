package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestReportUnprintable: the error names the type, or its id when it has no name.
func TestReportUnprintable(t *testing.T) {
	var sink []diagnostics.Diagnostic
	reportUnprintable(diagnostics.CodeWireTypeUnprintable, "abc", &reflection.RunType{TypeName: "Odd"}, &sink)
	reportUnprintable(diagnostics.CodeValueTypeUnprintable, "xyz", &reflection.RunType{}, &sink)
	reportUnprintable(diagnostics.CodeWireTypeUnprintable, "abc", &reflection.RunType{}, nil)
	if len(sink) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", sink)
	}
	if sink[0].Code != diagnostics.CodeWireTypeUnprintable || sink[0].Args[0] != "Odd" {
		t.Errorf("the wire error should name Odd: %+v", sink[0])
	}
	if sink[1].Code != diagnostics.CodeValueTypeUnprintable || sink[1].Args[0] != "xyz" {
		t.Errorf("the value error should fall back to the id xyz: %+v", sink[1])
	}
}

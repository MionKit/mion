package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestReportUnprintableWire: the warning names the type, or its id when it has no name.
func TestReportUnprintableWire(t *testing.T) {
	var sink []diagnostics.Diagnostic
	reportUnprintableWire("abc", &reflection.RunType{TypeName: "Odd"}, &sink)
	reportUnprintableWire("xyz", &reflection.RunType{}, &sink)
	reportUnprintableWire("abc", &reflection.RunType{}, nil)
	if len(sink) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", sink)
	}
	if sink[0].Code != diagnostics.CodeWireTypeUnprintable || sink[0].Args[0] != "Odd" || sink[1].Args[0] != "xyz" {
		t.Errorf("the warnings should name Odd, then fall back to the id xyz: %+v", sink)
	}
}

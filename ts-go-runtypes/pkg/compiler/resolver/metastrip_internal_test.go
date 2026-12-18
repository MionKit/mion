package resolver

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

func TestUncoveredStrips(t *testing.T) {
	strips := []protocol.Replacement{{Start: 10, End: 20}, {Start: 30, End: 40}, {Start: 50, End: 60}}
	rewrites := []protocol.Replacement{{Start: 5, End: 25}, {Start: 40, End: 40}, {Start: 60, End: 70}}
	kept, err := uncoveredStrips("a.ts", strips, rewrites)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 2 || kept[0].Start != 30 || kept[1].Start != 50 {
		t.Errorf("kept = %+v, want the two strips no rewrite covers", kept)
	}
	_, err = uncoveredStrips("a.ts", strips, []protocol.Replacement{{Start: 15, End: 35}})
	if err == nil || !strings.Contains(err.Error(), "a.ts: the metadata strip at 10-20 overlaps a rewrite at 15-35") {
		t.Errorf("err = %v, want the partial-overlap refusal", err)
	}
}

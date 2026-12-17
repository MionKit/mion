package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Regression: a raw ref (Map/Set inner types) walked unresolved answered false, memoized under its target's id.
// That poisoned the target for every later caller: a merged-prop union then wrongly sub-wrapped prop `a`.
func TestIsJsonCompatible_RawRefDoesNotPoison(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	ctx := jsonCompatCtx(t, []*reflection.RunType{str})
	ctx.walker.facts = NewFactsTable()

	ref := &reflection.RunType{Kind: reflection.KindRef, ID: "str"}
	if !isJsonCompatible(ref, ctx) {
		t.Fatalf("isJsonCompatible(ref->string) = false, want true — a raw ref must resolve, not fall through")
	}
	// The cache for the string id must hold the CORRECT verdict (true), not the
	// poisoned false a fall-through ref would have stored.
	if verdict, known := ctx.walker.factsLookup(factJsonCompat, "str"); !known || !verdict {
		t.Fatalf("factJsonCompat[str] = (%v, known=%v), want (true, true) — ref poisoned the cache", verdict, known)
	}
	// A later direct check of the string reads the (correct) cached verdict.
	if !isJsonCompatible(str, ctx) {
		t.Fatalf("isJsonCompatible(string) = false after the ref check — poisoned")
	}
}

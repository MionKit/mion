package resolver_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The `?` bit already says "undefined permitted", so typeid.memberID strips the checker's `| undefined` before computing
// the child id, as the serializer does (stripUndefined). Without it a recursive optional reference closes on a union, and
// the id disagrees with the projected node. Only the raw structural text shows that: the projected node strips on its
// own, and both authoring paths hash alike. An optional member reads `?32:<name>:<child>`.

// structuralByID returns the raw structural id (pre-hash) the typeid Computer
// produced for the wire id, via the resolver's cache.
func structuralByID(t *testing.T, r *resolver.Session, id string) string {
	t.Helper()
	structural := r.Cache().StructuralForHash(id)
	if structural == "" {
		t.Fatalf("StructuralForHash(%q) returned empty — id not interned", id)
	}
	return structural
}

// scanSiteIDs scans test.ts and returns the wire ids of every call site, in
// source order.
func scanSiteIDs(t *testing.T, r *resolver.Session) []string {
	t.Helper()
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"test.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	ids := make([]string, len(resp.Sites))
	for i, site := range resp.Sites {
		ids[i] = site.ID
	}
	return ids
}

func unionWrap() string { return strconv.Itoa(int(reflection.KindUnion)) + "{" }

// TestOptionalPropertyID_ChildClosesOnBareType — an optional child is the bare inner id, not an `| undefined` union.
func TestOptionalPropertyID_ChildClosesOnBareType(t *testing.T) {
	r := setupInline(t, map[string]string{"test.ts": `import {getRunTypeId} from '@mionjs/run-types';
type Inner = {v: number};
type Holder = {a?: Inner};
getRunTypeId<Inner>();
getRunTypeId<Holder>();
`})
	ids := scanSiteIDs(t, r)
	if len(ids) != 2 {
		t.Fatalf("expected 2 call sites (Inner, Holder), got %d", len(ids))
	}
	innerStructural := structuralByID(t, r, ids[0])
	holderStructural := structuralByID(t, r, ids[1])

	want := `?32:"a":` + innerStructural
	if !strings.Contains(holderStructural, want) {
		t.Fatalf("optional child must close on the bare inner type, not a `Inner | undefined` union.\n  holder structural: %q\n  inner structural:  %q\n  expected substring: %q", holderStructural, innerStructural, want)
	}
	if strings.Contains(holderStructural, `?32:"a":`+unionWrap()) {
		t.Fatalf("optional child is union-wrapped (stripUndefined regressed): %q", holderStructural)
	}
}

// TestOptionalPropertyID_RequiredUnionKeepsWrapper — control: the strip keys on the optional bit, not any `| undefined`.
func TestOptionalPropertyID_RequiredUnionKeepsWrapper(t *testing.T) {
	r := setupInline(t, map[string]string{"test.ts": `import {getRunTypeId} from '@mionjs/run-types';
type Inner = {v: number};
type Req = {a: Inner | undefined};
getRunTypeId<Req>();
`})
	ids := scanSiteIDs(t, r)
	reqStructural := structuralByID(t, r, ids[0])

	if strings.Contains(reqStructural, `?32:"a":`) {
		t.Fatalf("required property must not carry the optional bit: %q", reqStructural)
	}
	if !strings.Contains(reqStructural, `:"a":`+unionWrap()) {
		t.Fatalf("required `a: Inner | undefined` must keep its union child: %q", reqStructural)
	}
}

// TestOptionalPropertyID_RecursiveSelfRefNotUnionWrapped — the motivating case; cycle back-edge tokens start with `$`.
func TestOptionalPropertyID_RecursiveSelfRefNotUnionWrapped(t *testing.T) {
	r := setupInline(t, map[string]string{"test.ts": `import {getRunTypeId} from '@mionjs/run-types';
type Node = {next?: Node};
getRunTypeId<Node>();
`})
	ids := scanSiteIDs(t, r)
	nodeStructural := structuralByID(t, r, ids[0])

	if !strings.Contains(nodeStructural, `?32:"next":$`) {
		t.Fatalf("recursive optional self-ref must be a bare cycle token (`?32:\"next\":$…`), got: %q", nodeStructural)
	}
	if strings.Contains(nodeStructural, `?32:"next":`+unionWrap()) {
		t.Fatalf("recursive optional self-ref is union-wrapped (stripUndefined regressed): %q", nodeStructural)
	}
}

// TestOptionalPropertyID_CrossReferencedCirculars: the type computed first expands the other inline,
// so the back-edge can land on either side.
func TestOptionalPropertyID_CrossReferencedCirculars(t *testing.T) {
	r := setupInline(t, map[string]string{"test.ts": `import {getRunTypeId} from '@mionjs/run-types';
type A = {id: number; b?: B};
type B = {id: number; a?: A};
getRunTypeId<A>();
getRunTypeId<B>();
`})
	ids := scanSiteIDs(t, r)
	if len(ids) != 2 {
		t.Fatalf("expected 2 call sites (A, B), got %d", len(ids))
	}
	for i, alias := range []string{"A", "B"} {
		structural := structuralByID(t, r, ids[i])
		if strings.Contains(structural, `?32:"a":`+unionWrap()) || strings.Contains(structural, `?32:"b":`+unionWrap()) {
			t.Fatalf("cross-ref %q has a union-wrapped optional child (stripUndefined regressed): %q", alias, structural)
		}
		if !strings.Contains(structural, `?32:"a":$`) && !strings.Contains(structural, `?32:"b":$`) {
			t.Fatalf("cross-ref %q must carry a bare optional back-edge: %q", alias, structural)
		}
	}
}

package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// mockUnionScan gives the code of T's mock, "" for none.
func mockUnionScan(t *testing.T, types string) string {
	t.Helper()
	var sources []string
	for shape, site := range mockCallShapes {
		resp := scopeScan(t, mockCircularHeader+types+"\n"+site)
		if len(resp.Sites) != 2 || resp.Sites[0].ID != resp.Sites[1].ID || len(resp.Diagnostics) > 0 {
			t.Fatalf("%s, %s: want one id and no diagnostic: %+v, %+v", types, shape, resp.Sites, resp.Diagnostics)
		}
		key := keyPrefixFor("mock") + resp.Sites[0].ID
		if !slices.Contains(mockFunctionKeys(resp), key) {
			sources = append(sources, "")
			continue
		}
		entry := moduleConsts(resp.EntryModules[key])[constants.EntryBindingPrefix+key].AsArrayLiteralExpression().Elements.Nodes
		// The type's label, entry[4], differs: only the static form names it.
		sources = append(sources, strings.ReplaceAll(entry[5].Text(), entry[3].Text(), "mock"))
	}
	if sources[0] != sources[1] {
		t.Errorf("%s: the call shapes differ:\n%s\n%s", types, sources[0], sources[1])
	}
	return sources[0]
}

// mockPickCounts are the number of arms of each pick in the code of a mock: `unionArm(c.r,c.o.unionIndex,n)` for one
// arm, `unionStart(c,n,soonest)` for more.
func mockPickCounts(code string) (counts []string) {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsCallExpression(node) {
			args := node.AsCallExpression().Arguments.Nodes
			if len(args) == 3 && ast.IsPropertyAccessExpression(args[1]) && args[1].Name().Text() == "unionIndex" {
				counts = append(counts, args[2].Text())
			} else if len(args) == 3 && ast.IsPrefixUnaryExpression(args[2]) {
				counts = append(counts, args[1].Text())
			}
		}
		return node.ForEachChild(visit)
	}
	visit(moduleConsts("const code=function(utl){" + code + "}")["code"])
	return counts
}

func TestMockUnion_Arms(t *testing.T) {
	for _, row := range []struct{ types, count string }{
		{`type T = string | boolean;`, "3"},
		{`type T = 'b' | 'a' | 3 | null;`, "4"},
		{`enum E {A, B} type T = E | string;`, "3"},
		{`enum E {A, B} type T = E & {__brand: 'x'};`, "2"},
		{`type T = string | symbol;`, "1"},
		{`type T = {a: {b: never}} | string;`, "1"},
		{`type T = {a: never} | {b: never};`, "2"},
		{`type T = {a: string} & ({b: 1} | {c: 2});`, "2"},
		{`type T = (string | number) & {__brand: 'x'};`, "2"},
	} {
		if source := mockUnionScan(t, row.types); !slices.Equal(mockPickCounts(source), []string{row.count}) {
			t.Errorf("%s: want a pick among %s arms: %s", row.types, row.count, source)
		}
	}
	// The JSON families reorder these two.
	want := "try{switch(at0.arm){case 0:return ({a:null});default:return ({a:null,b:true})}}catch(e)"
	if source := mockUnionScan(t, `type T = {a: null} | {a: null; b: true};`); !strings.Contains(source, want) {
		t.Errorf("the arms follow the checker's order:\n got %s\nwant %s", source, want)
	}
}

// TypeScript output may be built natively, where a value must fit `T_<id>`: the walker mocks the union.
func TestMockUnion_ArmTheTypeLacks(t *testing.T) {
	for _, types := range []string{
		`type T = {a: symbol} | string;`,
		`type T = {f(): void} | string;`,
		`type T = symbol | (() => void);`,
		`type T = {p?: {a: symbol} | string};`,
	} {
		if mockUnionScan(t, types) == "" {
			t.Errorf("%s: no mock function in JavaScript", types)
		}
		for shape, site := range mockCallShapes {
			modules, _ := driftScan(t, mockCircularHeader+types+"\n"+site, "", constants.EmitTS, 0)
			key := keyPrefixFor("mock") + scopeScan(t, mockCircularHeader+types+"\n"+site).Sites[0].ID
			entry := moduleConsts(modules[key])[constants.EntryBindingPrefix+key].AsObjectLiteralExpression()
			if first := entry.Properties.Nodes[0].Name().Text(); first != "entryKind" {
				t.Errorf("%s, %s: a typed mock function, starting with %s", types, shape, first)
			}
		}
	}
}

// expectMockFollowsArmOrder: two spellings share one id, so a cached mock must be made again.
func expectMockFollowsArmOrder(t *testing.T, uses string) {
	t.Helper()
	source := func(union string) string { return mockCircularHeader + "type T = " + union + ";\n" + uses }
	first, second := source("{a: string}[] | {b: number}[]"), source("{b: number}[] | {a: string}[]")
	mocks := func(src string) string {
		modules, _ := driftScan(t, src, "", constants.EmitTS, 0)
		return modules[keyPrefixFor("mock")+scopeScan(t, src).Sites[0].ID]
	}
	if before, after := mocks(first), mocks(second); before == "" || before == after {
		t.Fatalf("the swap must change the mock: %q", before)
	}
	expectSwappedUnionMisses(t, first, second)
}

func TestMockUnion_CachedArmOrder_Static(t *testing.T) {
	expectMockFollowsArmOrder(t, mockCallShapes["static"])
}

func TestMockUnion_CachedArmOrder_Value(t *testing.T) {
	expectMockFollowsArmOrder(t, mockCallShapes["value"])
}

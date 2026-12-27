package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// mockUnionScan gives the code of T's mock, "" for none, and checks that both call shapes share one.
func mockUnionScan(t *testing.T, types string) string {
	t.Helper()
	var sources []string
	for shape, site := range map[string]string{
		"static": `createMockDataFn<T>(); getRunTypeId<T>();`,
		"value":  `declare const value: T; createMockDataFn(value); getRunTypeId(value);`,
	} {
		resp := scopeScan(t, mockCircularHeader+types+"\n"+site)
		if len(resp.Sites) != 2 || resp.Sites[0].ID != resp.Sites[1].ID || len(resp.Diagnostics) > 0 {
			t.Errorf("%s, %s: want one id and no diagnostic: %+v, %+v", types, shape, resp.Sites, resp.Diagnostics)
			continue
		}
		key := keyPrefixFor("mock") + resp.Sites[0].ID
		if !slices.Contains(mockFunctionKeys(resp), key) {
			sources = append(sources, "")
			continue
		}
		// The type's label before the code differs: only the static form names it.
		_, code, _ := strings.Cut(resp.EntryModules[key], ",'const ")
		sources = append(sources, code)
	}
	if len(sources) == 2 && sources[0] != sources[1] {
		t.Errorf("%s: the call shapes differ:\n%s\n%s", types, sources[0], sources[1])
	}
	return sources[0]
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
		if source := mockUnionScan(t, row.types); !strings.Contains(source, ".o.unionIndex,"+row.count+")") {
			t.Errorf("%s: want a pick among %s arms: %s", row.types, row.count, source)
		}
	}
	// The JSON families reorder these two.
	source := mockUnionScan(t, `type T = {a: string} | {a: string; b: number};`)
	first, last, ok := strings.Cut(source, "default:return ")
	if !ok || strings.Contains(first, "b:") || !strings.Contains(last, "b:") {
		t.Errorf("the arms follow the checker's order: %s", source)
	}
}

func TestMockUnion_StaysOnTheWalker(t *testing.T) {
	for _, types := range []string{
		`type T = {a: symbol} | string;`,
		`type T = {f(): void} | string;`,
		`type T = symbol | (() => void);`,
		`type T = {p?: {a: symbol} | string};`,
		`type T = Date | string;`,
		`type T = (Date | string)[];`,
	} {
		if source := mockUnionScan(t, types); source != "" {
			t.Errorf("%s: %s", types, source)
		}
	}
}

// expectMockFollowsArmOrder: two spellings share one id, so a cached mock must be made again.
func expectMockFollowsArmOrder(t *testing.T, uses string) {
	t.Helper()
	source := func(union string) string { return mockCircularHeader + "type T = " + union + ";\n" + uses }
	first, second := source("{a: string}[] | {b: number}[]"), source("{b: number}[] | {a: string}[]")
	mocks := func(src string) (text string) {
		modules, _ := driftScan(t, src, "", constants.EmitTS, 0)
		for key, module := range modules {
			if strings.HasPrefix(key, keyPrefixFor("mock")) && strings.Contains(module, ".o.unionIndex,2)") {
				text = module
			}
		}
		return text
	}
	if before, after := mocks(first), mocks(second); before == "" || before == after {
		t.Fatalf("the swap must change the mock: %q", before)
	}
	for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
		expectWarmEqualsCold(t, first, second, mode, 0)
	}
}

func TestMockUnion_CachedArmOrder_Static(t *testing.T) {
	expectMockFollowsArmOrder(t, `createMockDataFn<T>(); getRunTypeId<T>();`)
}

func TestMockUnion_CachedArmOrder_Value(t *testing.T) {
	expectMockFollowsArmOrder(t, `declare const value: T; createMockDataFn(value); getRunTypeId(value);`)
}

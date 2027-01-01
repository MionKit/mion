package resolver_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// orderCallShapes are getRunTypeId's two call shapes.
var orderCallShapes = map[string]func(typeName string) string{
	"static":  func(typeName string) string { return "getRunTypeId<" + typeName + ">();\n" },
	"reflect": func(typeName string) string { return "getRunTypeId(null as unknown as " + typeName + ");\n" },
}

const orderImport = "import {getRunTypeId} from '@mionjs/run-types';\n"

// unionOrders spells every order a union node carries, by union id.
func unionOrders(t *testing.T, session *resolver.Session, files ...string) map[string]string {
	t.Helper()
	if response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: files}); response.Error != "" {
		t.Fatal(response.Error)
	}
	orders := map[string]string{}
	for _, node := range dump(session) {
		if node.Kind != reflection.KindUnion {
			continue
		}
		idsOf := func(refs []*reflection.RunType) string {
			ids := make([]string, 0, len(refs))
			for _, ref := range refs {
				if ref == nil {
					ids = append(ids, "-")
					continue
				}
				ids = append(ids, ref.ID+ref.Name)
			}
			return strings.Join(ids, " ")
		}
		orders[node.ID] = "numbers " + strings.Join(session.Cache().NodeByID(node.ID).FixedOrder, " ") +
			", tried " + idsOf(node.SafeUnionChildren) + ", discriminators " + idsOf(node.UnionDiscriminators)
	}
	return orders
}

// numbersOnly drops what does not show in the JSON.
func numbersOnly(orders map[string]string) map[string]string {
	numbers := map[string]string{}
	for id, spelled := range orders {
		numbers[id], _, _ = strings.Cut(spelled, ", tried")
	}
	return numbers
}

// A union inside its own members is finished only with the outermost type, so the type projected first decides nothing.
func TestUnionOrder_SameFromEveryEntry(t *testing.T) {
	for name, program := range map[string]struct {
		declarations string
		types        []string
	}{
		"a union of its own members": {
			"interface A {next?: U; a: Date}\ninterface B {next?: U; a: string; z: Date}\ntype U = A | B;\n",
			[]string{"U", "A", "B", "U[]"},
		},
		"two unions that hold each other": {
			"interface A {v?: V; a: Date}\ninterface B {v?: V; a: string; z: Date}\ntype U = A | B;\n" +
				"interface C {u?: U; c: bigint}\ninterface D {u?: U; c: string; y: bigint}\ntype V = C | D;\n",
			[]string{"U", "V", "A", "B", "C", "D"},
		},
		"a discriminated union of its own members": {
			"interface A {kind: 'a'; next?: U}\ninterface B {kind: 'b'; next: U[]}\ntype U = A | B;\n",
			[]string{"U", "A", "B"},
		},
	} {
		for shape, call := range orderCallShapes {
			t.Run(name+"/"+shape, func(t *testing.T) {
				var want map[string]string
				for i, first := range program.types {
					code := orderImport + program.declarations + call(first)
					for _, other := range program.types {
						code += call(other)
					}
					got := unionOrders(t, setupInline(t, map[string]string{"test.ts": code}), "test.ts")
					if i == 0 {
						want = got
						continue
					}
					if !maps.Equal(got, want) {
						t.Errorf("first %s:\n got %v\nwant %v", first, got, want)
					}
				}
				if len(want) == 0 {
					t.Fatal("no union was projected")
				}
			})
		}
	}
}

// The dev server keeps the cache while files change: a union first reached there orders as in a fresh build.
func TestUnionOrder_SameAfterAnEdit(t *testing.T) {
	const shared = "export interface A {next?: U; a: Date}\nexport interface B {next?: U; a: string; z: Date}\nexport type U = A | B;\n"
	for shape, call := range orderCallShapes {
		t.Run(shape, func(t *testing.T) {
			twoFile := orderImport + "import type {U} from './shared';\n" + call("U")
			fresh := unionOrders(t, setupInline(t, map[string]string{"shared.ts": shared, "two.ts": twoFile}), "two.ts")

			// A dump projects every file, so the second one joins only after the edit.
			files := map[string]string{"shared.ts": shared, "one.ts": orderImport + call("string")}
			session := setupInline(t, files)
			unionOrders(t, session, "one.ts")
			maps.Copy(files, realMarkerOverlay(t))
			files["one.ts"] = orderImport + "import type {B} from './shared';\n" + call("B")
			files["two.ts"] = twoFile
			if response := session.Dispatch(protocol.Request{Op: protocol.OpSetSources, Sources: files}); response.Error != "" {
				t.Fatal(response.Error)
			}
			if len(unionOrders(t, session, "one.ts")) == 0 {
				t.Fatal("the edited file does not reach the union")
			}
			if got := unionOrders(t, session, "two.ts"); len(fresh) == 0 || !maps.Equal(got, fresh) {
				t.Errorf("after the edit %v\nfresh build %v", got, fresh)
			}
		})
	}
}

// Two types with one name are told apart by content, never by the order the program loads their files.
func TestUnionOrder_SameForEveryLoadOrder(t *testing.T) {
	for _, second := range []string{"qty: bigint", "at: string"} {
		for shape, call := range orderCallShapes {
			t.Run(second+"/"+shape, func(t *testing.T) {
				var orders []map[string]string
				for _, before := range []string{"", "import type {Item} from './b';\nexport type Kept = Item;\n"} {
					orders = append(orders, unionOrders(t, setupInline(t, map[string]string{
						"z/a.ts":      "export interface Item {at: Date}\n",
						"z/b.ts":      "export interface Item {" + second + "}\n",
						"z/shared.ts": "import type {Item as A} from './a';\nimport type {Item as B} from './b';\nexport type L = A[] | B[];\nexport type U = A | B;\n",
						"main.ts":     strings.ReplaceAll(before, "./b", "./z/b") + orderImport + "import type {L, U} from './z/shared';\n" + call("L") + call("U"),
					}), "main.ts"))
				}
				if len(orders[0]) != 2 || !maps.Equal(numbersOnly(orders[0]), numbersOnly(orders[1])) {
					t.Errorf("one load order %v\nthe other %v", orders[0], orders[1])
				}
			})
		}
	}
}

// pinnedOrders: a union as written, its members in the order the JSON numbers them.
var pinnedOrders = []struct {
	union string
	want  []string
}{
	{"Date | null | undefined | string | bigint | number", []string{"5", "6", "9", "10", "11", "2001"}},
	{"{a: 1}[] | {a: 10}[] | {a: 2}[]", []string{`25:0:30{32:"a":13:1}`, `25:0:30{32:"a":13:2}`, `25:0:30{32:"a":13:10}`}},
	{"10 | 'b' | 2 | 'a' | -1 | 1.5", []string{`13:"a"`, `13:"b"`, "13:-1", "13:1.5", "13:2", "13:10"}},
	{"'v10' | 'v9' | 'V9' | 'é'", []string{`13:"V9"`, `13:"v9"`, `13:"v10"`, `13:"é"`}},
	{"Date[] | boolean[] | string[]", []string{"25:0:5", "25:0:7", "25:0:2001"}},
	{"{b: string} | {a: string} | string[] | Date", []string{"25:0:5", `30{32:"a":5}`, `30{32:"b":5}`, "2001"}},
	// An optional member comes last in its type's text, so adding one does not pass `{b: string}`.
	{"{b: string} | {c: string; a?: string}", []string{`30{32:"b":5}`, `30{32:"c":5,?32:"a":5}`}},
	// `?` sorts after every kind number, whatever the name is.
	{"{zoo: string; aa?: string; 'a-b'?: string; 7?: string} | {é: string}", []string{`30{32:"zoo":5,?32:"7":5,?32:"a-b":5,?32:"aa":5}`, `30{32:"é":5}`}},
	{"{run?(): void; z: string} | {run(): void; z: string}", []string{`30{32:"z":5,33"run"{->3}}`, `30{32:"z":5,?32:"run":17{->3}}`}},
	{"{[Symbol.iterator]?: string; z: string} | {[Symbol.iterator]: string; z: string}", []string{`30{32:"\xfe@Symbol.iterator":5,32:"z":5}`, `30{32:"z":5,?32:"\xfe@Symbol.iterator":5}`}},
	{"9007199254740993n | 10n | -2n | 1e21", []string{"13:-2n", "13:1e+21", "13:10n", "13:9007199254740993n"}},
	{"Level.High | Level.Low | Status", []string{`13:"closed"`, `13:"open"`, "13:2", "13:10"}},
	{"{k: Level.High} | {k: Level.Low}", []string{`30{32:"k":13:2}`, `30{32:"k":13:10}`}},
	{"Shop | Map<string, Date> | Set<string> | RegExp", []string{"12", `20{15:"name":5,15:"opened":2001}#Shop`, "2002{1801:5,1802:2001}", "2003{1803:5}"}},
	{"Tree[] | {tree: Tree} | [Date, string?]", []string{
		`25:0:30{32:"leaf":5,?32:"next":23{$25_3,$30_2}}`, "26[2001,5?]", `30{32:"tree":30{32:"leaf":5,?32:"next":23{$30_2,25:0:$30_3}}}`,
	}},
	{"{[key: string]: number} | {b(): void; z: number}", []string{"30{31:5:6}", `30{32:"z":6,33"b"{->3}}`}},
}

const pinnedTypes = "enum Level {High = 10, Low = 2}\nenum Status {Open = 'open', Closed = 'closed'}\n" +
	"class Shop {name = ''; opened = new Date()}\ninterface Tree {leaf: string; next?: Tree | Tree[]}\n"

func TestUnionOrder_Pinned(t *testing.T) {
	for _, row := range pinnedOrders {
		for shape, call := range orderCallShapes {
			t.Run(row.union+"/"+shape, func(t *testing.T) {
				session := setupInline(t, map[string]string{"test.ts": orderImport + pinnedTypes + "type T = {held: " + row.union + "};\n" + call("T")})
				unionOrders(t, session, "test.ts")
				holder := session.Cache().NodeByID(session.Sites()[0].ID)
				union := session.Cache().NodeByID(session.Cache().NodeByID(holder.Children[0].ID).Child.ID)
				var got []string
				for _, id := range union.FixedOrder {
					got = append(got, session.Cache().StructuralForHash(id))
				}
				if !slices.Equal(got, row.want) {
					t.Errorf("this order is the JSON format: a change renumbers stored JSON and breaks older clients.\n got %q\nwant %q", got, row.want)
				}
			})
		}
	}
}

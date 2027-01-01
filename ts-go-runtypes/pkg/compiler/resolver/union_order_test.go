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
		orders[node.ID] = "members " + idsOf(node.Children) + ", tried " + idsOf(node.SafeUnionChildren) + ", discriminators " + idsOf(node.UnionDiscriminators)
	}
	return orders
}

// A union inside its own members is finished with the outermost type, so which type comes first decides nothing.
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
		"members with a base interface and alias arguments that hold the union": {
			"interface Base<X> {up?: X; at?: U}\ninterface Empty<X> extends Base<X> {}\ntype Names<X> = {names: keyof X; v?: U};\n" +
				"interface A extends Empty<B[]> {next?: U; a: Date}\ninterface B extends Base<Names<A>> {next?: U; a: string; z: Date}\ntype U = A | B | Names<A>;\n",
			[]string{"U", "A", "B", "Names<A>", "Names<B>", "Empty<U>", "Base<Names<A>>"},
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
					code := enumImport + program.declarations + call(first)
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
			twoFile := enumImport + "import type {U} from './shared';\n" + call("U")
			fresh := unionOrders(t, setupInline(t, map[string]string{"shared.ts": shared, "two.ts": twoFile}), "two.ts")

			// A dump projects every file, so the second one joins only after the edit.
			files := map[string]string{"shared.ts": shared, "one.ts": enumImport + call("string")}
			session := setupInline(t, files)
			unionOrders(t, session, "one.ts")
			maps.Copy(files, realMarkerOverlay(t))
			files["one.ts"] = enumImport + "import type {B} from './shared';\n" + call("B")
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
	{"TF.UUIDv4 | TF.String<{maxLength: 5}> | `v${number}` | boolean", []string{`5|fmt:stringFormat:{"maxLength":5}`, `5|fmt:uuid:{"version":"4"}`, "13:false", "13:true", `14:tl:"v"|""#6`}},
	// Two spellings of one type stay two entries of the list; the JSON numbers them as one.
	{"{a: string; b: Date}[] | {b: Date; a: string}[] | Date[]", []string{`25:0:30{32:"a":5,32:"b":2001}`, `25:0:30{32:"a":5,32:"b":2001}`, "25:0:2001"}},
	{"{[key: string]: number} | {b(): void; z: number}", []string{"30{31:5:6}", `30{32:"z":6,33"b"{->3}}`}},
}

// Both call shapes reach one union node, members in the same order.
func TestUnionOrder_BothCallShapesGiveOneID(t *testing.T) {
	code := enumImport + "type U = {b: string} | {a: Date} | null;\n" + orderCallShapes["static"]("U") + orderCallShapes["reflect"]("U")
	session, _ := resolveInline(t, code)
	if sites := session.Sites(); len(sites) != 2 || sites[0].ID != sites[1].ID {
		t.Errorf("the call shapes differ: %v", sites)
	}
}

const pinnedImport = "import type * as TF from '@mionjs/run-types/formats';\n"

const pinnedTypes = "enum Level {High = 10, Low = 2}\nenum Status {Open = 'open', Closed = 'closed'}\n" +
	"class Shop {name = ''; opened = new Date()}\ninterface Tree {leaf: string; next?: Tree | Tree[]}\n"

func TestUnionOrder_Pinned(t *testing.T) {
	for _, row := range pinnedOrders {
		for shape, call := range orderCallShapes {
			t.Run(row.union+"/"+shape, func(t *testing.T) {
				session, holder := resolveInline(t, pinnedImport+enumImport+pinnedTypes+"type T = {held: "+row.union+"};\n"+call("T"))
				union := session.Cache().NodeByID(session.Cache().NodeByID(holder.Children[0].ID).Child.ID)
				var got []string
				for _, member := range union.Children {
					got = append(got, session.Cache().StructuralForHash(member.ID))
				}
				if !slices.Equal(got, row.want) {
					t.Errorf("this order is the JSON format: a change renumbers stored JSON and breaks older clients.\n got %q\nwant %q", got, row.want)
				}
			})
		}
	}
}

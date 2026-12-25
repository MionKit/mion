package typeid_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const idImport = "import {getRunTypeId} from '@mionjs/run-types';\n"

// longIDCallShapes are getRunTypeId's two call shapes, each calling once per type name.
var longIDCallShapes = map[string]func(typeName string) string{
	"static":     func(typeName string) string { return "getRunTypeId<" + typeName + ">();\n" },
	"reflection": func(typeName string) string { return "getRunTypeId(null as unknown as " + typeName + ");\n" },
}

// siteIDs resolves one id per type name, each in its own program, so no walk warms another's cache.
func siteIDs(t *testing.T, declarations string, call func(string) string, typeNames ...string) []string {
	t.Helper()
	ids := make([]string, 0, len(typeNames))
	for _, typeName := range typeNames {
		_, response := scanUnderLib(t, "es2023", idImport+declarations+call(typeName))
		if len(response.Sites) != 1 {
			t.Fatalf("%s: got %d sites, diagnostics %v", typeName, len(response.Sites), diagnosticCodes(response))
		}
		ids = append(ids, response.Sites[0].ID)
	}
	return ids
}

// modelMesh is size models that each refer to every other one; reversed turns the order of everything in it around.
func modelMesh(prefix string, size int, lastField string, reversed bool) string {
	order := make([]int, size)
	for i := range size {
		order[i] = i
		if reversed {
			order[i] = size - 1 - i
		}
	}
	var source strings.Builder
	for _, model := range order {
		var members []string
		for _, other := range order {
			if other != model {
				members = append(members, fmt.Sprintf("m%d: %s%d", other, prefix, other))
			}
		}
		field := "string"
		if model == size-1 {
			field = lastField
		}
		members = append(members, fmt.Sprintf("own%d: %s", model, field))
		fmt.Fprintf(&source, "interface %s%d {%s}\n", prefix, model, strings.Join(members, "; "))
	}
	return source.String()
}

// levelChain is depth types that each hold the next one three times and never come back; reversed turns the members around.
func levelChain(prefix string, depth int, lastField string, reversed bool) string {
	var source strings.Builder
	for level := range depth {
		next := fmt.Sprintf("%s%d", prefix, level+1)
		members := []string{"a: " + next, "b?: " + next, "c: " + next + "[]"}
		if reversed {
			slices.Reverse(members)
		}
		fmt.Fprintf(&source, "interface %s%d {%s}\n", prefix, level, strings.Join(members, "; "))
	}
	fmt.Fprintf(&source, "interface %s%d {end: %s}\n", prefix, depth, lastField)
	return source.String()
}

// TestLongID_AMeshOfModelsWalksEachTypeOnce: walking every path of 8 models takes 14000 steps, once each takes 9.
func TestLongID_AMeshOfModelsWalksEachTypeOnce(t *testing.T) {
	defer typeid.SetMaxWalkOpsForTest(100)()
	for shape, call := range longIDCallShapes {
		t.Run(shape, func(t *testing.T) { siteIDs(t, modelMesh("M", 8, "string", false), call, "M0") })
	}
}

func TestLongID_BigGraphsKeepOneIDPerShape(t *testing.T) {
	graphs := []struct{ name, source, first, twin, other, changed string }{
		{"mesh", modelMesh("A", 14, "string", false) + modelMesh("B", 14, "string", true) + modelMesh("C", 14, "number", false), "A0", "B0", "A1", "C0"},
		{"mesh behind an array", modelMesh("A", 14, "string", false) + modelMesh("B", 14, "string", true) + modelMesh("C", 14, "number", false),
			"Record<string, A3[]>", "{[k: string]: B3[]}", "Record<string, A4[]>", "Record<string, C3[]>"},
		{"chain", levelChain("A", 24, "string", false) + levelChain("B", 24, "string", true) + levelChain("C", 24, "number", false), "A0", "B0", "A1", "C0"},
	}
	for _, graph := range graphs {
		for shape, call := range longIDCallShapes {
			t.Run(graph.name+" "+shape, func(t *testing.T) {
				ids := siteIDs(t, graph.source, call, graph.first, graph.twin, graph.other, graph.changed)
				if ids[0] != ids[1] {
					t.Errorf("the same shape got two ids, %s and %s", ids[0], ids[1])
				}
				if ids[0] == ids[2] || ids[0] == ids[3] || ids[2] == ids[3] {
					t.Errorf("different shapes share an id: %v", ids)
				}
			})
		}
	}
}

// TestLongID_OneProgramDedupsTheTwins enters the cluster at every model of both twins in one session.
func TestLongID_OneProgramDedupsTheTwins(t *testing.T) {
	const size = 9
	source := idImport + modelMesh("A", size, "string", false) + modelMesh("B", size, "string", true)
	for shape, call := range longIDCallShapes {
		t.Run(shape, func(t *testing.T) {
			code := source
			for model := range size {
				code += call(fmt.Sprintf("A%d", model)) + call(fmt.Sprintf("B%d", size-1-model))
			}
			_, response := scanUnderLib(t, "es2023", code)
			if len(response.Sites) != 2*size {
				t.Fatalf("got %d sites, diagnostics %v", len(response.Sites), diagnosticCodes(response))
			}
			seen := map[string]bool{}
			for _, site := range response.Sites {
				seen[site.ID] = true
			}
			if len(seen) != size {
				t.Errorf("%d models and their twins must share %d ids, got %d", size, size, len(seen))
			}
		})
	}
}

// plainChain is depth types that each hold only the next one.
func plainChain(prefix string, depth int) string {
	var source strings.Builder
	for level := range depth {
		fmt.Fprintf(&source, "interface %s%d {n: %s%d}\n", prefix, level, prefix, level+1)
	}
	fmt.Fprintf(&source, "interface %s%d {end: string}\n", prefix, depth)
	return source.String()
}

// TestLongID_ARefusedWalkLeavesNothingBehind: TA and TB are first reached inside a walk the depth cap stops.
func TestLongID_ARefusedWalkLeavesNothingBehind(t *testing.T) {
	source := idImport + `interface TA {own: string; x: XA}
interface XA {t: TA; z: A0}
interface TB {own: number; x: XB}
interface XB {t: TB; z: B0}
type Wrap<T> = {a: {b: {c: {d: {e: {f: {g: T}}}}}}};
` + plainChain("A", 58) + plainChain("B", 58)
	for shape, call := range longIDCallShapes {
		t.Run(shape, func(t *testing.T) {
			_, response := scanUnderLib(t, "es2023", source+call("Wrap<XA>")+call("TA")+call("Wrap<XB>")+call("TB"))
			if len(response.Sites) != 2 {
				t.Fatalf("want ids for TA and TB only, got %d sites, diagnostics %v", len(response.Sites), diagnosticCodes(response))
			}
			alone := siteIDs(t, strings.TrimPrefix(source, idImport), call, "TA", "TB")
			if response.Sites[0].ID != alone[0] || response.Sites[1].ID != alone[1] || alone[0] == alone[1] {
				t.Errorf("after a refused walk got %s and %s, alone %v", response.Sites[0].ID, response.Sites[1].ID, alone)
			}
		})
	}
}

// longTwins are pairs of one type written two ways, where only one of the two is walked as a type of its own.
var longTwins = []struct{ name, source, left, right string }{
	{"optional union keeping null", wideObject("P", 90) + wideObject("Q", 90),
		"{x?: P | Q | null; y: P | Q | null}", "{y: Q | P | null; x?: null | Q | P}"},
	{"object merge", wideObject("P", 90) + wideObject("Q", 90) + "type Both = {[K in keyof P | keyof Q]: string};\n",
		"P & Q", "Both"},
	{"tuple merge", wideObject("P", 90), "[P, unknown] & [unknown, P]", "[P, P]"},
	{"folded tuple slot", longLiterals("L", 200) +
		"type Least<N extends number> = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: N}};\n",
		"[L | Least<3>] & [L | Least<5>]", "[L | Least<5>]"},
	{"duplicated members of a cycle", `interface Self {own: string; left: Left; right: Right}
interface Left {pad: Self[]; back?: Self | null}
interface Right {pad: Self[]; back?: Self | null}
interface Twin {right: Side; left: Side; own: string}
interface Side {back?: Twin | null; pad: Twin[]}
`, "Self", "Twin"},
	{"first turn of a cycle written out", wideObject("P", 90) + "interface Node extends P {next: Node; other?: Node | null}\n",
		"Node", "P & {next: Node; other?: Node | null}"},
	{"signature", wideObject("P", 90), "{run(a: P, b: P): P}", "{run: (a: P, b: P) => P}"},
	{"Map", wideObject("P", 90), "Map<P, P[]>", "Map<P, Array<P>>"},
}

func wideObject(name string, size int) string {
	var source strings.Builder
	fmt.Fprintf(&source, "interface %s {", name)
	for i := range size {
		fmt.Fprintf(&source, "%sprop%d: string; ", name, i)
	}
	return source.String() + "}\n"
}

func longLiterals(name string, size int) string {
	literals := make([]string, size)
	for i := range literals {
		literals[i] = fmt.Sprintf("'%s literal number %d'", strings.Repeat("long", 5), i)
	}
	return "type " + name + " = " + strings.Join(literals, " | ") + ";\n"
}

// scanNodes returns the site ids and every projected node, by id.
func scanNodes(t *testing.T, code string) ([]string, map[string]*reflection.RunType) {
	t.Helper()
	session, response := scanUnderLib(t, "es2023", idImport+code)
	var ids []string
	for _, site := range response.Sites {
		ids = append(ids, site.ID)
	}
	nodes := map[string]*reflection.RunType{}
	for _, node := range session.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
		nodes[node.ID] = node
	}
	return ids, nodes
}

// TestLongID_TwinsAgreeAtEveryLimit moves the limit so each text falls just under, on and just over it.
// The lowest is the length of a digest: below it a digest would be digested again.
func TestLongID_TwinsAgreeAtEveryLimit(t *testing.T) {
	for _, twin := range longTwins {
		for shape, call := range longIDCallShapes {
			t.Run(twin.name+" "+shape, func(t *testing.T) {
				for _, limit := range []int{65, 66, 70, 75, 80, 120, 200, 400, 1000, 4096, 1 << 30} {
					restore := typeid.SetMaxIDLengthForTest(limit)
					left, alone := scanNodes(t, twin.source+call(twin.left))
					right, _ := scanNodes(t, twin.source+call(twin.right))
					_, together := scanNodes(t, twin.source+call(twin.left)+call(twin.right))
					restore()
					if len(left) != 1 || len(right) != 1 || alone[left[0]].Kind == reflection.KindNever {
						t.Fatalf("limit %d: %s and %s do not resolve: %v %v", limit, twin.left, twin.right, left, right)
					}
					if left[0] != right[0] {
						t.Errorf("limit %d: %s and %s got ids %s and %s", limit, twin.left, twin.right, left[0], right[0])
					}
					if len(together) != len(alone) {
						t.Errorf("limit %d: %s has %d nodes, with %s beside it %d", limit, twin.left, len(alone), twin.right, len(together))
					}
				}
			})
		}
	}
}

// TestLongID_AnOptionalUnionIsTheSameNode: `y` walks the checker's union, `x` one the walk builds after dropping undefined.
func TestLongID_AnOptionalUnionIsTheSameNode(t *testing.T) {
	source := wideObject("P", 90) + wideObject("Q", 90) + "type U = P | Q | null;\n"
	for shape, call := range longIDCallShapes {
		t.Run(shape, func(t *testing.T) {
			_, nodes := scanNodes(t, source+call("{x?: U; y: U}"))
			unions := 0
			for _, node := range nodes {
				if node.Kind == reflection.KindUnion {
					unions++
				}
			}
			if unions != 1 {
				t.Errorf("one union got %d nodes", unions)
			}
		})
	}
}

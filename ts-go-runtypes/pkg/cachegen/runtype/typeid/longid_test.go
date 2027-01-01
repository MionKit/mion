package typeid_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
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

// modelMesh is size models that each refer to every other one; reversed flips every order in it.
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

// levelChain is depth types that each hold the next one three times and never come back; reversed flips the members.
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

const leastNumber = "type Least<N extends number> = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: N}};\n" +
	"type Most<N extends number> = number & {__rtFormatName?: 'number'; __rtFormatParams?: {max: N}};\n" +
	"type Between = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: 3; max: 5}};\n"

// C and D are one type: both merges are never, as E and F differ.
const differing = `interface E {k: string}
interface F {k: number}
interface C {m?: [E] & [F]}
interface D {m?: [F] & [E]}
`

// longTwins are pairs of one type written two ways.
var longTwins = []struct{ name, source, left, right string }{
	{"optional union keeping null", wideObject("P", 90) + wideObject("Q", 90),
		"{x?: P | Q | null; y: P | Q | null}", "{y: Q | P | null; x?: null | Q | P}"},
	{"object merge", wideObject("P", 90) + wideObject("Q", 90) + "type Both = {[K in keyof P | keyof Q]: string};\n",
		"P & Q", "Both"},
	{"tuple merge", wideObject("P", 90), "[P, unknown] & [unknown, P]", "[P, P]"},
	{"folded tuple slot", longLiterals("L", 200) +
		leastNumber,
		"[L | Least<3>] & [L | Most<5>]", "[L | Between]"},
	{"duplicated members of a cycle", `interface Self {own: string; left: Left; right: Right}
interface Left {pad: Self[]; back?: Self | null}
interface Right {pad: Self[]; back?: Self | null}
interface Twin {right: Side; left: Side; own: string}
interface Side {back?: Twin | null; pad: Twin[]}
`, "Self", "Twin"},
	{"first turn of a cycle written out", wideObject("P", 90) + "interface Node extends P {next: Node; other?: Node | null}\n",
		"Node", "P & {next: Node; other?: Node | null}"},
	{"intersection inside a cycle", cycleOfThree("N", "{x: N} & {y: string}") + cycleOfThree("M", "{x: M; y: string}"), "N", "M"},
	{"tuple merge inside a cycle", cycleOfThree("N", "[readonly N[]] & [N[]]") + cycleOfThree("M", "[M[]]"), "N", "M"},
	{"merge to never inside a cycle", cycleOfThree("N", "[N] & [string]") + cycleOfThree("M", "never"), "N", "M"},
	{"intersection that closes a cycle", "interface A {x: string; y: A}\ntype B = {x: string} & {y: B};\n", "A", "B"},
	{"intersection and object in one cycle", "interface A {a: A; b: B}\ntype B = {a: A} & {b: B};\ninterface C {b: C; a: C}\n", "B", "C"},
	{"merge of two equal types of a cycle", `interface A {t: T; v: string}
interface B {t: T; v: string}
type T = [A] & [B];
interface C {t: [C]; v: string}
`, "T", "[C]"},
	{"merge with a type that closes its own cycle", `interface A {t: [A] & [B]; v: string}
interface B {t: [B]; v: string}
interface C {t: [C]; v: string}
`, "A", "C"},
	{"merge that is never on one side only", `interface X {m: never}
interface Y {m: [R] & [string]}
interface R {t: [X] & [Y]}
interface S {t: [{m: never}]}
`, "R", "S"},
	{"types that are one because two others differ", differing, "[C] & [D]", "[C]"},
	{"the same types inside another merge", differing + leastNumber + `interface A {t: [C | Least<3> | E] & [D | Most<5> | F]}
interface B {t: [C | Least<3> | E] & [C | Most<5> | F]}
`, "[A] & [B]", "[B]"},
	{"slot three tuples fold", leastNumber, "[Least<3>] & [Most<5>] & [Least<3>]", "[Between]"},
	{"whole boolean and a formatted one", "type Flag = boolean & {__rtFormatName?: 'flag'; __rtFormatParams?: {}};\n", "[boolean] & [Flag]", "[Flag]"},
	{"folded slot that closes a cycle", leastNumber + "interface A {t: [A | Least<3>] & [A | Most<5>]}\ninterface B {t: [B | Between]}\n", "A", "B"},
	{"optional slot that closes a cycle", "interface C {t: [unknown?] & (C | null)[]}\ninterface D {t: [(D | null)?]}\n", "C", "D"},
	{"optional slot reaching a cycle from outside", "interface E {x: E | null}\n", "[unknown?] & (E | null)[]", "[(E | null)?]"},
	{"merge of two optional slots keeping null", "", "[(string | null)?] & [(string | null)?, ...unknown[]]", "[(string | null)?]"},
	{"required slot from an optional one keeping null", "", "[(string | null)?] & [unknown]", "[string | null]"},
	{"folded slot with a whole boolean", leastNumber, "[boolean | Least<3> | null] & [(boolean | Most<5> | null)?]", "[boolean | Between | null]"},
	{"array class in a cycle", "interface L extends Array<L> {x: string}\ninterface M extends Array<M> {x: string}\n", "L", "M"},
	{"branded list in a cycle", "interface A {t: A[] & {__x: 1}}\ninterface B {t: B[] & {__x: 1}}\n", "A", "B"},
	{"branded Map in a cycle", "interface A {t: Map<string, A> & {__x: 1}}\ninterface B {t: Map<string, B> & {__x: 1}}\n", "A", "B"},
	{"copy that refers to the original", "interface A {n: A; m: A}\ninterface B {n: B; m: A}\n", "A", "B"},
	{"merge with a copy", "interface A {n: A; m: A}\ninterface B {n: B; m: A}\n", "[A] & [B]", "[A]"},
	{"original that merges itself with its copy", "interface A {t: [A] & [B]; u: A}\ninterface B {t: [B]; u: B}\n", "A", "B"},
	{"original that merges its copy with itself", "interface A {t: [B] & [A]; u: A}\ninterface B {t: [B]; u: B}\n", "A", "B"},
	{"copy of a copy", "interface A {l: A; m: A; n: A}\ninterface B {l: B; m: A; n: A}\ninterface C {l: C; m: A; n: B}\n", "A", "C"},
	{"copy of two types", `interface A {next: A2; s: string}
interface A2 {next: A; self: A2}
interface B {next: B2; s: string}
interface B2 {next: B; self: A2}
`, "A", "B"},
	{"copy that refers to the original inside an object", "interface A {n: A; m: {x: A}}\ninterface B {n: B; m: {x: A}}\n", "{a: A}", "{a: B}"},
	{"first turn of the original written out in a copy", "interface A {n: A; m: {x: A}}\ninterface B {n: {n: B; m: {x: B}}; m: {x: A}}\n", "A", "B"},
	{"copy past the length limit", cycleOfThree("N", "N") + "interface M extends NOwn {a: M; b: NB & {n: M}; c: NC & {n: N}}\n", "N", "M"},
	{"folded slot of a copy", leastNumber + `interface A {t: [A | Least<3>] & [A | Most<5>]}
interface B {t: [B | Least<3>] & [A | Most<5>]}
`, "A", "B"},
	{"copy that refers to two loops", `interface D {d: D}
interface A {d: D; m: A; n: A}
interface B {d: D; m: A; n: B}
`, "A", "B"},
	{"merge over a tuple with a property", `type P = [string];
interface Pair extends P {x: string}
interface Both extends P {x: string}
`, "[Pair] & [Both]", "[Pair]"},
	{"merge over a tuple with a contains check", "type Two = [string, number] & {__rtContains?: {rt$child: string; rt$min: 1}};\n",
		"[Two] & [[string, unknown] & [unknown, number] & {__rtContains?: {rt$child: string; rt$min: 1}}]", "[Two]"},
	{"merge over an open tail of never", `interface P1 {t: [string, ...[A][]] & [string, ...never[]]}
interface P2 {t: never}
interface A {m: [P1] & [P2]}
interface S {m: [{t: never}]}
`, "A", "S"},
	{"signature", wideObject("P", 90), "{run(a: P, b: P): P}", "{run: (a: P, b: P) => P}"},
	{"rest tuple with an optional element", wideObject("P", 90), "(...args: [a: P, b?: P | null]) => void", "(a: P, b?: P | null) => void"},
	{"Map", wideObject("P", 90), "Map<P, P[]>", "Map<P, Array<P>>"},
}

func wideObject(name string, size int) string { return wideObjectOf(name, name, size) }

func wideObjectOf(name, prefix string, size int) string {
	var source strings.Builder
	fmt.Fprintf(&source, "interface %s {", name)
	for i := range size {
		fmt.Fprintf(&source, "%sprop%d: string; ", prefix, i)
	}
	return source.String() + "}\n"
}

// cycleOfThree is a type and two it holds, each referring back to it; past the limit its digest covers all three.
func cycleOfThree(name string, member string) string {
	return wideObjectOf(name+"Own", "own", 140) + wideObjectOf(name+"B", "second", 140) + wideObjectOf(name+"C", "third", 140) +
		fmt.Sprintf("interface %[1]s extends %[1]sOwn {a: %[2]s; b: %[1]sB & {n: %[1]s}; c: %[1]sC & {n: %[1]s}}\n", name, member)
}

// TestLongID_ANearCopyKeepsItsOwnID: B points into the loop of A and differs from it in one place.
func TestLongID_ANearCopyKeepsItsOwnID(t *testing.T) {
	const original = "interface A {n: A; m: A2}\ninterface A2 {n: A2; m: A}\n"
	for name, source := range map[string]string{
		"other property name":          original + "interface B {n: B; o: A2}\n",
		"other property type":          original + "interface B {n: B; m: A2; o: string}\n",
		"optional property":            original + "interface B {n?: B; m: A2}\n",
		"same shape, other type below": "interface A {n: A; m: A2}\ninterface A2 {n: A; m: A2; s: string}\ninterface B {n: B; m: A}\n",
	} {
		for shape, call := range longIDCallShapes {
			t.Run(name+" "+shape, func(t *testing.T) {
				if ids := siteIDs(t, source, call, "A", "A2", "B"); slices.Contains(ids[:2], ids[2]) {
					t.Errorf("B shares an id with A or A2: %v", ids)
				}
			})
		}
	}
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

// shortestIDLimit is the length of a digest: below it a digest would be digested again.
const shortestIDLimit = 65

// TestLongID_TwinsAgreeAtEveryLimit moves the limit so each text falls just under, on and just over it.
func TestLongID_TwinsAgreeAtEveryLimit(t *testing.T) {
	for _, twin := range longTwins {
		for shape, call := range longIDCallShapes {
			t.Run(twin.name+" "+shape, func(t *testing.T) {
				for _, limit := range []int{shortestIDLimit, 66, 70, 75, 80, 120, 200, 400, 1000, 4096, 1 << 30} {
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

// TestLongID_AnOptionalUnionIsTheSameNode: TypeScript adds `undefined` to the optional spelling, which must not show.
func TestLongID_AnOptionalUnionIsTheSameNode(t *testing.T) {
	for _, testCase := range []struct{ name, source, typeName string }{
		{"past the length limit", wideObject("P", 90) + wideObject("Q", 90) + "type U = P | Q | null;\n", "{x?: U; y: U}"},
		{"boolean and null", "", "{x?: boolean | null; y: boolean | null}"},
		{"property of a cycle", "interface N {next?: N | null; other: N | null}\n", "N"},
		{"slot of a cycle", "interface N {next: [(N | null)?]; other: N | null}\n", "N"},
		{"parameter of a cycle", "interface N {next(a?: N | null): void; other: N | null}\n", "N"},
		{"types around a cycle", "interface E {x: E | null}\ninterface T {y?: E | null; z: E | null}\n", "T"},
	} {
		for shape, call := range longIDCallShapes {
			t.Run(testCase.name+" "+shape, func(t *testing.T) {
				_, nodes := scanNodes(t, testCase.source+call(testCase.typeName))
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
}

func optionalParameters(t *testing.T, calls ...string) {
	t.Helper()
	for _, code := range []string{calls[0] + calls[1], calls[1] + calls[0]} {
		ids, nodes := scanNodes(t, code)
		if len(ids) != 2 || ids[0] == ids[1] {
			t.Fatalf("want two ids, got %v", ids)
		}
		first, second := nodes[nodes[ids[0]].Parameters[0].ID], nodes[nodes[ids[1]].Parameters[0].ID]
		if first.Optional == second.Optional {
			t.Errorf("one of the two parameters is optional, got %v twice for\n%s", first.Optional, code)
		}
	}
}

// With one id for both, the function read first decided what the other shows.
func TestLongID_AnOptionalParameterIsPartOfTheID(t *testing.T) {
	optionalParameters(t, "getRunTypeId<(a?: string) => void>();\n", "getRunTypeId<(a: string | undefined) => void>();\n")
}

func TestLongID_AnOptionalParameterIsPartOfTheID_Reflection(t *testing.T) {
	optionalParameters(t, "getRunTypeId(null as unknown as (a?: string) => void);\n", "getRunTypeId(null as unknown as (a: string | undefined) => void);\n")
}

func requireOptionalParameter(t *testing.T, name, code string) {
	t.Helper()
	_, nodes := scanNodes(t, code)
	found := 0
	for _, node := range nodes {
		if node.Kind == reflection.KindUndefined {
			t.Errorf("the optional bit already says undefined: %+v", node)
		}
		if node.Kind == reflection.KindParameter && node.Name == name {
			found++
			if !node.Optional {
				t.Errorf("%s is not optional: %+v", name, node)
			}
		}
	}
	if found != 1 {
		t.Errorf("want one parameter %s, got %d", name, found)
	}
}

func TestLongID_AnOptionalRestElementIsAnOptionalParameter(t *testing.T) {
	requireOptionalParameter(t, "b", "getRunTypeId<(...args: [a: string, b?: string | null]) => void>();\n")
}

func TestLongID_AnOptionalRestElementIsAnOptionalParameter_Reflection(t *testing.T) {
	requireOptionalParameter(t, "b", "getRunTypeId(null as unknown as (...args: [a: string, b?: string | null]) => void);\n")
}

// The checker builds the parameter of a union of functions itself: no declaration holds its `?`.
func TestLongID_AnOptionalParameterOfAFunctionUnion(t *testing.T) {
	requireOptionalParameter(t, "a", "getRunTypeId<{f: ((a?: {x: string}) => void) | ((a?: {y: number}) => void)}>();\n")
}

func TestLongID_AnOptionalParameterOfAFunctionUnion_Reflection(t *testing.T) {
	requireOptionalParameter(t, "a", "getRunTypeId(null as unknown as {f: ((a?: {x: string}) => void) | ((a?: {y: number}) => void)});\n")
}

// entryCases are cycles whose merges compare two equal types, so what a walk sees depends on where it starts.
var entryCases = []struct {
	name, source string
	types        []string
}{
	{"a slot after the compared one", `interface A {t: T; v: string}
interface B {t: T; v: string}
type T = [A, W] & [B, unknown];
interface S {w: W}
interface W {s: S; a: A}
interface A2 {v: string; t: T2}
type T2 = [A2, W2];
interface S2 {w: W2}
interface W2 {a: A2; s: S2}
`, []string{"A", "B", "T", "S", "W", "A2", "T2", "S2", "W2"}},
	{"a branded number that owns the cycle", `interface A {t: T; v: string}
interface B {t: T; v: string}
type I = number & {__owner: A};
type T = [A, I] & [B, unknown];
`, []string{"A", "B", "I", "T"}},
	{"a merge inside a merge", `interface P1 {k: number}
interface P2 {k: number}
interface A {t: T; q: P1}
interface B {t: T; q: P1}
interface X {a: A; p: P1}
interface Y {a: A; p: P2}
type U = [X] & [Y];
type T = [A, U] & [B, unknown];
`, []string{"A", "B", "X", "Y", "U", "T"}},
	{"copies that refer to the original", `interface A {l: A; m: A2; n: A}
interface A2 {t: [A] & [B]; u: A2}
interface B {l: B; m: B2; n: A}
interface B2 {t: [B] & [A]; u: A2}
interface C {l: B; m: B2; n: C}
`, []string{"A", "A2", "B", "B2", "C"}},
	// Any answer will do, as long as it is the same one everywhere.
	{"two types that are equal only if they differ", `interface P {m: [P] & [Q]}
interface Q {m: [P] & [string]}
interface O {p: P}
`, []string{"P", "Q", "O"}},
}

// checkNodes fails when `never`'s id holds a node of another kind: the id side and the projection merged differently.
func checkNodes(t *testing.T, nodes map[string]*reflection.RunType, neverID, source string) {
	t.Helper()
	if nodes[neverID].Kind != reflection.KindNever {
		t.Fatalf("the id of never holds kind %d\n%s", nodes[neverID].Kind, source)
	}
}

const askNever = "getRunTypeId<never>();\n"

func TestLongID_TheFirstTypeWalkedDoesNotMatter(t *testing.T) {
	for _, entry := range entryCases {
		for shape, call := range longIDCallShapes {
			t.Run(entry.name+" "+shape, func(t *testing.T) {
				for _, limit := range []int{shortestIDLimit, 80, 4096} {
					restore := typeid.SetMaxIDLengthForTest(limit)
					alone := make([]string, len(entry.types))
					for i, name := range entry.types {
						ids, nodes := scanNodes(t, entry.source+call(name)+askNever)
						alone[i] = ids[0]
						checkNodes(t, nodes, ids[1], entry.source)
					}
					for first := range entry.types {
						code := entry.source
						for i := range entry.types {
							code += call(entry.types[(first+i)%len(entry.types)])
						}
						ids, nodes := scanNodes(t, code+askNever)
						checkNodes(t, nodes, ids[len(ids)-1], entry.source)
						for i := range entry.types {
							if at := (first + i) % len(entry.types); ids[i] != alone[at] {
								t.Errorf("limit %d: %s has id %s alone and %s after %s", limit, entry.types[at], alone[at], ids[i], entry.types[first])
							}
						}
					}
					restore()
				}
			})
		}
	}
}

// randomCycle spells a random graph of types that all reach each other, each written `copies` times; a reference picks any.
// shuffled reorders what has no order; written spells each merge's result, not the merge; changed gives one property
// another type; oneWay lets a copy refer only to itself and earlier copies.
type randomCycle struct {
	shape, spelling   *rand.Rand
	size, copies      int
	name              string
	shuffled, written bool
	oneWay            bool
	changed           int
	// copied is the copy being spelled.
	copied int
}

func (cycle *randomCycle) source() string {
	var out strings.Builder
	seeds := make([]int64, cycle.size)
	for i := range seeds {
		seeds[i] = cycle.shape.Int63()
	}
	for copied := range cycle.copies {
		for i, seed := range seeds {
			cycle.shape = rand.New(rand.NewSource(seed))
			leaf := "string"
			if i == cycle.changed {
				leaf = "bigint"
			}
			cycle.copied = copied
			// One ring through all the copies, or one ring each.
			next := (copied*cycle.size + i + 1) % (cycle.copies * cycle.size)
			if cycle.oneWay {
				next = copied*cycle.size + (i+1)%cycle.size
			}
			fields := []string{fmt.Sprintf("leaf%d: %s", i, leaf), fmt.Sprintf("next: %s%d_%d", cycle.name, next%cycle.size, next/cycle.size)}
			for field := range cycle.shape.Intn(4) {
				fields = append(fields, fmt.Sprintf("f%d%s: %s", field, []string{"", "?"}[cycle.shape.Intn(2)], cycle.expression(2)))
			}
			fmt.Fprintf(&out, "type %s%d_%d = %s;\n", cycle.name, i, copied, cycle.object(fields))
		}
	}
	return out.String()
}

func (cycle *randomCycle) ref(node int) string {
	reachable := cycle.copies
	if cycle.oneWay {
		reachable = cycle.copied + 1
	}
	return fmt.Sprintf("%s%d_%d", cycle.name, node, cycle.spelling.Intn(reachable))
}

func (cycle *randomCycle) object(fields []string) string {
	if !cycle.shuffled {
		return "{" + strings.Join(fields, "; ") + "}"
	}
	cycle.spelling.Shuffle(len(fields), func(i, j int) { fields[i], fields[j] = fields[j], fields[i] })
	cut := cycle.spelling.Intn(len(fields))
	if cut == 0 {
		return "{" + strings.Join(fields, "; ") + "}"
	}
	return "{" + strings.Join(fields[:cut], "; ") + "} & {" + strings.Join(fields[cut:], "; ") + "}"
}

func (cycle *randomCycle) expression(depth int) string {
	node, other := cycle.shape.Intn(cycle.size), cycle.shape.Intn(cycle.size)
	kind := cycle.shape.Intn(11)
	if depth == 0 {
		kind = 0
	}
	switch kind {
	case 0, 1:
		return cycle.ref(node)
	case 2:
		return "(" + cycle.expression(depth-1) + ")[]"
	case 3:
		arms := []string{cycle.ref(node), "null", "number"}
		if cycle.shuffled {
			cycle.spelling.Shuffle(len(arms), func(i, j int) { arms[i], arms[j] = arms[j], arms[i] })
		}
		return "(" + strings.Join(arms, " | ") + ")"
	case 4:
		return "[" + cycle.expression(depth-1) + ", " + cycle.expression(depth-1) + "]"
	case 5:
		// The leaves keep any two nodes apart, so the first slot conflicts whenever the nodes are not the same.
		second := cycle.expression(depth - 1)
		if cycle.written && node != other {
			// Not a plain never: TypeScript turns `f?: never` into undefined.
			return "([string] & [{apart: number}])"
		}
		if cycle.written {
			return "[" + cycle.ref(node) + ", " + second + "]"
		}
		return "([" + cycle.ref(node) + ", " + second + "] & [" + cycle.ref(other) + ", unknown])"
	case 6:
		if cycle.written {
			return "[" + cycle.ref(node) + "[], " + cycle.ref(other) + "]"
		}
		return "([" + cycle.ref(node) + "[], unknown] & [readonly " + cycle.ref(node) + "[], " + cycle.ref(other) + "])"
	case 7:
		return "Map<string, " + cycle.expression(depth-1) + ">"
	case 8:
		if cycle.written {
			return "[" + cycle.ref(node) + " | Between]"
		}
		return "([" + cycle.ref(node) + " | Least<3>] & [" + cycle.ref(node) + " | Most<5>])"
	case 9:
		if cycle.written {
			return "[(" + cycle.ref(node) + " | null)?]"
		}
		return "([(" + cycle.ref(node) + " | null)?] & (" + cycle.ref(node) + " | null)[])"
	default:
		return cycle.object([]string{"x: " + cycle.expression(depth-1), "y: " + cycle.expression(depth-1)})
	}
}

// TestLongID_RandomCycles: a type has one id however it is spelled and whichever type the walk starts from.
func TestLongID_RandomCycles(t *testing.T) {
	for seed := range int64(randomCycleSeeds) {
		// One subtest per seed, so its programs are freed before the next.
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			for i, limit := range []int{shortestIDLimit, 80, 300, 4096} {
				shape := []string{"static", "reflection"}[(int(seed)+i)%2]
				checkRandomCycle(t, seed, limit, longIDCallShapes[shape])
			}
		})
	}
}

const randomCycleSeeds = 12

func checkRandomCycle(t *testing.T, seed int64, limit int, call func(string) string) {
	defer typeid.SetMaxIDLengthForTest(limit)()
	size := 1 + int(seed%5)
	spell := func(cycle randomCycle) string {
		cycle.shape, cycle.spelling = rand.New(rand.NewSource(seed)), rand.New(rand.NewSource(seed+1))
		cycle.size = size
		return cycle.source()
	}
	source := leastNumber + spell(randomCycle{name: "A", copies: 1, changed: -1}) +
		spell(randomCycle{name: "B", copies: 2, changed: -1, shuffled: true, written: true}) +
		spell(randomCycle{name: "C", copies: 2, changed: -1, shuffled: true}) +
		spell(randomCycle{name: "D", copies: 1, changed: int(seed) % size}) +
		spell(randomCycle{name: "E", copies: 3, changed: -1, shuffled: true, oneWay: true})
	ids := func(name string, copied, first int) []string {
		code := source
		for i := range size {
			code += call(fmt.Sprintf("%s%d_%d", name, (first+i)%size, copied))
		}
		found, nodes := scanNodes(t, code+askNever)
		if len(found) != size+1 {
			t.Fatalf("limit %d: %d ids for %d types\n%s", limit, len(found), size, source)
		}
		checkNodes(t, nodes, found[size], source)
		out := make([]string, size)
		for i := range size {
			out[(first+i)%size] = found[i]
		}
		return out
	}
	plain := ids("A", 0, 0)
	for _, name := range []string{"A", "B", "C"} {
		for _, first := range []int{int(seed) % size, size - 1} {
			if same := ids(name, 0, first); !slices.Equal(plain, same) {
				t.Fatalf("limit %d: A from the first type %v, %s from type %d %v\n%s", limit, plain, name, first, same, source)
			}
		}
	}
	for _, copied := range []int{2, 1} {
		if same := ids("E", copied, 0); !slices.Equal(plain, same) {
			t.Fatalf("limit %d: A %v, copy %d of E %v\n%s", limit, plain, copied, same, source)
		}
	}
	for i, changed := range ids("D", 0, 0) {
		if plain[i] == changed {
			t.Fatalf("limit %d: type %d kept its id %s after a change\n%s", limit, i, changed, source)
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}

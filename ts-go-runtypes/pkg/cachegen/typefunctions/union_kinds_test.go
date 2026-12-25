package typefunctions

import (
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// stepCtx counts every ref the layout follows, the cost of a walk without a clock.
func stepCtx(nodes map[string]*reflection.RunType, steps *int) *EmitContext {
	return &EmitContext{walker: &Walker{facts: NewFactsTable(), derefFn: func(ref *reflection.RunType) *reflection.RunType {
		*steps++
		return nodes[ref.ID]
	}}}
}

func unionLeaves() map[string]*reflection.RunType {
	nodes := map[string]*reflection.RunType{}
	for _, node := range []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "bool", Kind: reflection.KindBoolean},
		{ID: "null", Kind: reflection.KindNull},
		{ID: "any", Kind: reflection.KindAny},
		{ID: "bigint", Kind: reflection.KindBigInt},
		{ID: "object", Kind: reflection.KindObject},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "strings", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "dates", Kind: reflection.KindArray, Child: makeRef("date")},
		{ID: "record", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")}}},
		{ID: "class", Kind: reflection.KindClass, TypeName: "Tick", Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "x", IsSafeName: true, Child: makeRef("str")}}},
	} {
		nodes[node.ID] = node
	}
	return nodes
}

// linkedModels: `interface M0 {id: string; r1: M1 | null; r2: M2 | null}`, every model linked to all the others.
func linkedModels(count int) (nodes map[string]*reflection.RunType, unions []string) {
	nodes = unionLeaves()
	for i := range count {
		model, union := "M"+strconv.Itoa(i), "U"+strconv.Itoa(i)
		props := []*reflection.RunType{lifetimeProperty("", "id", "str", false)}
		for j := range count {
			if j != i {
				props = append(props, lifetimeProperty("", "r"+strconv.Itoa(j), "U"+strconv.Itoa(j), false))
			}
		}
		nodes[model] = &reflection.RunType{ID: model, Kind: reflection.KindObjectLiteral, Children: props}
		nodes[union] = &reflection.RunType{ID: union, Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef(model), makeRef("null")}}
		unions = append(unions, union)
	}
	return nodes, unions
}

// linkedByOneProp: `type U0 = {v?: U0} | {v?: U1} | {v?: any} | number | boolean | null`, where the kinds of every
// union decide the kinds of all the others.
func linkedByOneProp(count int) (nodes map[string]*reflection.RunType, unions []string) {
	nodes = unionLeaves()
	children := []*reflection.RunType{}
	for i := range count {
		object, union := "O"+strconv.Itoa(i), "U"+strconv.Itoa(i)
		nodes[object] = &reflection.RunType{ID: object, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{lifetimeProperty("", "v", union, true)}}
		children = append(children, makeRef(object))
		unions = append(unions, union)
	}
	nodes["last"] = &reflection.RunType{ID: "last", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{lifetimeProperty("", "v", "any", true)}}
	children = append(children, makeRef("last"), makeRef("num"), makeRef("bool"), makeRef("null"))
	for _, union := range unions {
		nodes[union] = &reflection.RunType{ID: union, Kind: reflection.KindUnion, Children: children}
	}
	return nodes, unions
}

// TestUnionLayout_LinkedUnionsSteps: laying out every union of a group that links to itself grows with its links, not
// with the paths through it. The limits are about a quarter over today's counts.
func TestUnionLayout_LinkedUnionsSteps(t *testing.T) {
	for name, tc := range map[string]struct {
		group    func(count int) (map[string]*reflection.RunType, []string)
		maxSteps map[int]int
	}{
		"models":        {linkedModels, map[int]int{2: 300, 5: 5_000, 10: 60_000, 20: 800_000}},
		"one prop each": {linkedByOneProp, map[int]int{2: 4_500, 5: 100_000, 10: 1_300_000}},
	} {
		for count, maxSteps := range tc.maxSteps {
			nodes, unions := tc.group(count)
			steps := 0
			ctx := stepCtx(nodes, &steps)
			for _, union := range unions {
				buildFlatLayoutForm(nodes[union], ctx, wireKeyed, false)
				buildFlatLayoutForm(nodes[union], ctx, wireCompact, false)
			}
			if steps > maxSteps {
				t.Errorf("%s, %d linked: %d steps, want at most %d", name, count, steps, maxSteps)
			}
		}
	}
}

// TestLayoutProbes_LinkedModelsSteps: each question has a walker of its own, which shares the memo of the one asking.
func TestLayoutProbes_LinkedModelsSteps(t *testing.T) {
	for name, ask := range map[string]func(walker *Walker, union *reflection.RunType){
		"compactObjectUnion":       func(walker *Walker, union *reflection.RunType) { walker.compactObjectUnion(union) },
		"typedUnionArmsRoot":       func(walker *Walker, _ *reflection.RunType) { walker.typedUnionArmsRoot() },
		"typedUnionArmsDecodeRoot": func(walker *Walker, _ *reflection.RunType) { walker.typedUnionArmsDecodeRoot() },
	} {
		nodes, unions := linkedModels(12)
		steps := 0
		walker := stepCtx(nodes, &steps).walker
		walker.FamilyTag, walker.Profile = "cj", scriptcProfile()
		for range 2 {
			steps = 0
			for _, union := range unions {
				walker.RootType = nodes[union]
				ask(walker, nodes[union])
			}
		}
		if steps == 0 || steps > 120_000 {
			t.Errorf("%s: asking again takes %d steps, want 1 to 120000", name, steps)
		}
	}
}

// TestWireTypePrinters_LinkedModelsSteps: a type printer asks for the layouts of the encoder it describes, and keeps the
// answers for one text.
func TestWireTypePrinters_LinkedModelsSteps(t *testing.T) {
	nodes, unions := linkedModels(12)
	steps := 0
	resolve := func(id string) *reflection.RunType {
		steps++
		return nodes[id]
	}
	for _, union := range unions {
		for _, id := range []string{union, nodes[union].Children[0].ID} {
			for _, printer := range []interface {
				Text(node *reflection.RunType) (string, []string, error)
			}{NewCloneWireTypePrinter(resolve, RenderOpts{}, ""), NewCompactWireTypePrinter(resolve, RenderOpts{}, "")} {
				if _, _, err := printer.Text(nodes[id]); err != nil {
					t.Fatalf("%s: %v", id, err)
				}
			}
		}
	}
	if steps == 0 || steps > 320_000 {
		t.Errorf("printing every type takes %d steps, want 1 to 320000", steps)
	}
}

// randomLinkedUnions links up to 4 unions of small objects at random. Most props are optional and most unions hold
// number, boolean and null, so no absent marker is free and the kinds of one union decide those of another.
func randomLinkedUnions(random *rand.Rand) (nodes map[string]*reflection.RunType, unions []string) {
	nodes = unionLeaves()
	leaves := []string{"str", "num", "bool", "null", "any", "bigint", "object", "date", "strings", "dates", "record", "class"}
	for i := range 1 + random.Intn(4) {
		unions = append(unions, "U"+strconv.Itoa(i))
	}
	objects := 0
	object := func() *reflection.RunType {
		node := &reflection.RunType{ID: "O" + strconv.Itoa(objects), Kind: reflection.KindObjectLiteral}
		objects++
		for _, name := range []string{"a", "b"}[:1+random.Intn(2)] {
			child := leaves[random.Intn(len(leaves))]
			if random.Intn(2) == 0 {
				child = unions[random.Intn(len(unions))]
			}
			node.Children = append(node.Children, lifetimeProperty("", name, child, random.Intn(5) > 0))
		}
		nodes[node.ID] = node
		return makeRef(node.ID)
	}
	for _, id := range unions {
		union := &reflection.RunType{ID: id, Kind: reflection.KindUnion, IsCircular: true}
		for range 1 + random.Intn(3) {
			union.Children = append(union.Children, object())
		}
		if random.Intn(10) < 7 {
			union.Children = append(union.Children, makeRef("num"), makeRef("bool"), makeRef("null"))
		} else {
			union.Children = append(union.Children, makeRef(leaves[random.Intn(len(leaves))]))
		}
		nodes[id] = union
	}
	return nodes, unions
}

// orders lists every order of items.
func orders(items []string) [][]string {
	if len(items) == 0 {
		return [][]string{nil}
	}
	var out [][]string
	for i, first := range items {
		for _, rest := range orders(slices.Concat(items[:i], items[i+1:])) {
			out = append(out, append([]string{first}, rest...))
		}
	}
	return out
}

// TestUnionLayout_RandomGroups: whichever union of a group is laid out first, every layout is the same, and a merged
// prop written bare can be told apart by the kinds its candidates really write.
func TestUnionLayout_RandomGroups(t *testing.T) {
	for seed := range int64(500) {
		random := rand.New(rand.NewSource(seed))
		nodes, unions := randomLinkedUnions(random)
		for _, form := range []wireForm{wireKeyed, wireCompact} {
			layouts := map[string]FlatLayout{}
			for _, union := range unions {
				layouts[union] = buildFlatLayoutForm(nodes[union], &EmitContext{walker: &Walker{RefTable: nodes}}, form, false)
			}
			for _, order := range orders(unions) {
				shared := &EmitContext{walker: &Walker{RefTable: nodes}}
				for _, union := range order {
					if got := buildFlatLayoutForm(nodes[union], shared, form, false); !reflect.DeepEqual(got, layouts[union]) {
						t.Fatalf("seed %d, form %d, asked in order %v: %s = %+v, alone %+v", seed, form, order, union, got, layouts[union])
					}
				}
			}
			for _, union := range unions {
				if prop := ambiguousProp(layouts[union], layouts); prop != "" {
					t.Fatalf("seed %d, form %d: %s writes %q bare, but two of its types share a JSON kind", seed, form, union, prop)
				}
			}
		}
	}
}

// ambiguousProp names a merged prop written bare whose candidates, by the kinds they really write, needed the pair.
func ambiguousProp(layout FlatLayout, layouts map[string]FlatLayout) string {
	for _, mp := range layout.MergedProps {
		if mp.NeedsDiscriminator || layout.HasDiscriminant {
			continue
		}
		arms := make([]unionArm, len(mp.Candidates))
		for i, cand := range mp.Candidates {
			arms[i] = cand.Arm
			if union, linked := layouts[cand.ChildRef.ID]; linked {
				arms[i].kinds = union.WireKinds
			}
		}
		if needsDiscriminator(arms) {
			return mp.Name
		}
	}
	return ""
}

// TestAtomicExtraProof_SharedTuplesSteps: `type T1 = [T0, T0]; type T2 = [T1, T1]`, 40 deep, reads each tuple once.
func TestAtomicExtraProof_SharedTuplesSteps(t *testing.T) {
	const depth = 40
	nodes := unionLeaves()
	nodes["T0"] = &reflection.RunType{ID: "T0", Kind: reflection.KindArray, Child: makeRef("str")}
	for level := 1; level <= depth; level++ {
		slot := func() *reflection.RunType {
			return &reflection.RunType{Kind: reflection.KindTupleMember, Child: makeRef("T" + strconv.Itoa(level-1))}
		}
		id := "T" + strconv.Itoa(level)
		nodes[id] = &reflection.RunType{ID: id, Kind: reflection.KindTuple, Children: []*reflection.RunType{slot(), slot()}}
	}
	steps := 0
	if !atomicMemberExtraProof(nodes["T"+strconv.Itoa(depth)], stepCtx(nodes, &steps)) {
		t.Error("nested string tuples hold nothing undeclared")
	}
	if maxSteps := 5 * depth; steps > maxSteps {
		t.Errorf("%d steps, want at most %d", steps, maxSteps)
	}
}

// Every kind has a row: whether a member of that kind, holding only a string, can hide no undeclared key.
func TestAtomicExtraProof_EveryKindHasARow(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	rows := map[reflection.ReflectionKind]bool{
		reflection.KindNever: false, reflection.KindAny: true, reflection.KindUnknown: true, reflection.KindVoid: false,
		reflection.KindObject: true, reflection.KindString: true, reflection.KindNumber: true, reflection.KindBoolean: true,
		reflection.KindSymbol: false, reflection.KindBigInt: false, reflection.KindNull: true, reflection.KindUndefined: false,
		reflection.KindRegexp: false, reflection.KindLiteral: true, reflection.KindTemplateLiteral: true,
		reflection.KindProperty: false, reflection.KindMethod: false, reflection.KindFunction: false,
		reflection.KindParameter: false, reflection.KindPromise: false, reflection.KindClass: false,
		reflection.KindTypeParameter: false, reflection.KindEnum: true, reflection.KindUnion: true,
		reflection.KindIntersection: false, reflection.KindArray: true, reflection.KindTuple: true,
		reflection.KindTupleMember: true, reflection.KindEnumMember: false, reflection.KindRest: false,
		reflection.KindObjectLiteral: false, reflection.KindIndexSignature: false, reflection.KindPropertySignature: false,
		reflection.KindMethodSignature: false, reflection.KindInfer: false, reflection.KindCallSignature: false,
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row: say whether it can hide an undeclared key", kind)
		}
		node := &reflection.RunType{ID: "n", Kind: kind, Child: str, TypeName: "User"}
		ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"str": str, "n": node}, facts: NewFactsTable()}}
		if got := atomicMemberExtraProof(node, ctx); got != want {
			t.Errorf("kind %d: extra proof %v, want %v", kind, got, want)
		}
	}
}

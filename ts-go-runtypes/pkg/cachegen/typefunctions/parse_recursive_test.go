package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseWalker(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter, innerPrefix, fnName string, rejectCircular bool) (*Walker, string, bool, bool) {
	t.Helper()
	walker := NewWalker(root, fnName, emitter)
	walker.RefTable = types
	walker.InnerPrefix = innerPrefix
	if rejectCircular {
		walker.RejectCircular = true
		walker.CircularSkeleton = BuildWireCircularSkeleton(root, types)
	}
	code, noop, unsupported := walker.Compile()
	return walker, code, noop, unsupported
}

func TestParseEmitter_DirectDependencyCall_SelfRecursive(t *testing.T) {
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	pVal := makeProp("pVal", "value", "num", false)
	pNext := makeProp("pNext", "next", "node", true)
	nodeRT := &reflection.RunType{
		ID:         "node",
		Kind:       reflection.KindObjectLiteral,
		Name:       "LinkedNode",
		IsCircular: true,
		Children:   []*reflection.RunType{makeRef("pVal"), makeRef("pNext")},
	}
	types := map[string]*reflection.RunType{
		"num":   numRT,
		"pVal":  pVal,
		"pNext": pNext,
		"node":  nodeRT,
	}

	walker, code, noop, unsupported := compileParseWalker(t, nodeRT, types, ParseEmitter{}, "prs_", "prs_node", false)
	if unsupported || noop {
		t.Fatalf("expected live self-recursive body, got noop=%v unsupported=%v", noop, unsupported)
	}
	if !strings.Contains(code, "= prs_node(") {
		t.Errorf("expected direct self-call `= prs_node(...)`, got:\n%s", code)
	}
	for _, forbidden := range []string{"try", "catch", "pth", "er.push", "er["} {
		if strings.Contains(code, forbidden) {
			t.Errorf("self-recursive parse body must not contain %q:\n%s", forbidden, code)
		}
	}
	if !slices.Contains(walker.RTDependencies, "prs_node") {
		t.Errorf("expected prs_node in RTDependencies, got %v", walker.RTDependencies)
	}
}

func TestParseEmitter_DirectDependencyCall_MutualRecursion(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	pLabel := makeProp("pLabel", "label", "str", false)
	pB := makeProp("pB", "b", "nodeB", true)
	pCount := makeProp("pCount", "count", "num", false)
	pA := makeProp("pA", "a", "nodeA", true)

	nodeA := &reflection.RunType{
		ID:         "nodeA",
		Kind:       reflection.KindObjectLiteral,
		Name:       "NodeA",
		IsCircular: true,
		Children:   []*reflection.RunType{makeRef("pLabel"), makeRef("pB")},
	}
	nodeB := &reflection.RunType{
		ID:         "nodeB",
		Kind:       reflection.KindObjectLiteral,
		Name:       "NodeB",
		IsCircular: true,
		Children:   []*reflection.RunType{makeRef("pCount"), makeRef("pA")},
	}
	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT,
		"pLabel": pLabel, "pB": pB, "pCount": pCount, "pA": pA,
		"nodeA": nodeA, "nodeB": nodeB,
	}

	walkerA, codeA, noopA, unsupA := compileParseWalker(t, nodeA, types, ParseEmitter{}, "prs_", "prs_nodeA", false)
	if unsupA || noopA {
		t.Fatalf("expected live NodeA body, got noop=%v unsupported=%v", noopA, unsupA)
	}
	if !strings.Contains(codeA, "= prs_nodeB.fn(") {
		t.Errorf("expected direct dep call `= prs_nodeB.fn(...)` in NodeA, got:\n%s", codeA)
	}
	if !strings.Contains(walkerA.ContextLines(), "const prs_nodeB = utl.getRT('prs_nodeB')") {
		t.Errorf("expected getRT lookup for prs_nodeB in NodeA context, got:\n%s", walkerA.ContextLines())
	}
	if !slices.Contains(walkerA.RTDependencies, "prs_nodeB") {
		t.Errorf("expected prs_nodeB in NodeA RTDependencies, got %v", walkerA.RTDependencies)
	}
	for _, forbidden := range []string{"try", "catch", "pth", "er.push", "er["} {
		if strings.Contains(codeA, forbidden) {
			t.Errorf("NodeA parse body must not contain %q:\n%s", forbidden, codeA)
		}
	}

	walkerB, codeB, noopB, unsupB := compileParseWalker(t, nodeB, types, ParseEmitter{}, "prs_", "prs_nodeB", false)
	if unsupB || noopB {
		t.Fatalf("expected live NodeB body, got noop=%v unsupported=%v", noopB, unsupB)
	}
	if !strings.Contains(codeB, "= prs_nodeA.fn(") {
		t.Errorf("expected direct dep call `= prs_nodeA.fn(...)` in NodeB, got:\n%s", codeB)
	}
	if !slices.Contains(walkerB.RTDependencies, "prs_nodeA") {
		t.Errorf("expected prs_nodeA in NodeB RTDependencies, got %v", walkerB.RTDependencies)
	}
}

func TestParseEmitter_RecursiveArrayAndJsonValue(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	boolRT := &reflection.RunType{ID: "bool", Kind: reflection.KindBoolean}
	nullRT := &reflection.RunType{ID: "null", Kind: reflection.KindNull}

	t.Run("recursive tree with children array", func(t *testing.T) {
		arrTree := &reflection.RunType{ID: "arrTree", Kind: reflection.KindArray, Child: makeRef("tree")}
		pName := makeProp("pName", "name", "str", false)
		pChildren := makeProp("pChildren", "children", "arrTree", false)
		treeRT := &reflection.RunType{
			ID:         "tree",
			Kind:       reflection.KindObjectLiteral,
			Name:       "TreeNode",
			IsCircular: true,
			Children:   []*reflection.RunType{makeRef("pName"), makeRef("pChildren")},
		}
		types := map[string]*reflection.RunType{
			"str": strRT, "arrTree": arrTree, "pName": pName, "pChildren": pChildren, "tree": treeRT,
		}
		walker, code, noop, unsupported := compileParseWalker(t, treeRT, types, ParseEmitter{}, "prs_", "prs_tree", false)
		if unsupported || noop {
			t.Fatalf("expected live TreeNode body, got noop=%v unsupported=%v", noop, unsupported)
		}
		if !strings.Contains(code, "= prs_tree(") {
			t.Errorf("expected direct self-call `= prs_tree(...)` inside array loop, got:\n%s", code)
		}
		if !slices.Contains(walker.RTDependencies, "prs_tree") {
			t.Errorf("expected prs_tree in RTDependencies, got %v", walker.RTDependencies)
		}
	})

	t.Run("recursive JsonValue union", func(t *testing.T) {
		arrJson := &reflection.RunType{ID: "arrJson", Kind: reflection.KindArray, Child: makeRef("jsonVal")}
		idxSig := &reflection.RunType{ID: "idxSig", Kind: reflection.KindIndexSignature, Child: makeRef("jsonVal")}
		objJson := &reflection.RunType{
			ID:       "objJson",
			Kind:     reflection.KindObjectLiteral,
			Children: []*reflection.RunType{makeRef("idxSig")},
		}
		jsonVal := &reflection.RunType{
			ID:         "jsonVal",
			Kind:       reflection.KindUnion,
			Name:       "JsonValue",
			IsCircular: true,
			Children: []*reflection.RunType{
				makeRef("str"), makeRef("num"), makeRef("bool"), makeRef("null"),
				makeRef("arrJson"), makeRef("objJson"),
			},
		}
		types := map[string]*reflection.RunType{
			"str": strRT, "num": numRT, "bool": boolRT, "null": nullRT,
			"arrJson": arrJson, "idxSig": idxSig, "objJson": objJson, "jsonVal": jsonVal,
		}
		walker, code, noop, unsupported := compileParseWalker(t, jsonVal, types, ParseEmitter{}, "prs_", "prs_jsonVal", false)
		if unsupported || noop {
			t.Fatalf("expected live JsonValue body, got noop=%v unsupported=%v", noop, unsupported)
		}
		if !strings.Contains(code, "= prs_jsonVal(") {
			t.Errorf("expected direct self-call `= prs_jsonVal(...)` in JsonValue, got:\n%s", code)
		}
		if !slices.Contains(walker.RTDependencies, "prs_jsonVal") {
			t.Errorf("expected prs_jsonVal in RTDependencies, got %v", walker.RTDependencies)
		}
	})
}

func TestParseEmitter_EmitCircularGuard(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pName := makeProp("pName", "name", "str", false)
	pNext := makeProp("pNext", "next", "node", true)
	nodeRT := &reflection.RunType{
		ID:         "node",
		Kind:       reflection.KindObjectLiteral,
		Name:       "Node",
		IsCircular: true,
		Children:   []*reflection.RunType{makeRef("pName"), makeRef("pNext")},
	}
	types := map[string]*reflection.RunType{"str": strRT, "pName": pName, "pNext": pNext, "node": nodeRT}

	emitters := []struct {
		name    string
		emitter Emitter
	}{
		{"plain", ParseEmitter{}},
		{"strict", ParseStrictEmitter{}},
		{"unionKeys", ParseUnionKeysEmitter{}},
	}
	for _, tc := range emitters {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := tc.emitter.(WireCircularGuardReactor); !ok {
				t.Fatalf("%s emitter must implement WireCircularGuardReactor", tc.name)
			}
			walker, code, noop, unsupported := compileParseWalker(t, nodeRT, types, tc.emitter, "prs_", "prsC_node", true)
			if unsupported || noop {
				t.Fatalf("expected live armed body, got noop=%v unsupported=%v", noop, unsupported)
			}
			if !strings.Contains(code, "const cyR=fc(v,cyP);if(cyR)throw utl.circularError(cyR);") {
				t.Errorf("armed body missing circular guard prologue:\n%s", code)
			}
			ctxLines := walker.ContextLines()
			for _, want := range []string{"fc = utl.getPureFn('" + purefnids.FindCycle + "')", "const cyP = {c:[1],e:[[{p:[['k','next']],t:0}]]}"} {
				if !strings.Contains(ctxLines, want) {
					t.Errorf("armed context missing %q:\n%s", want, ctxLines)
				}
			}
			if !slices.Contains(pureFnDepKeys(walker.PureFnDependencies), purefnids.FindCycle) {
				t.Errorf("expected FindCycle in PureFnDependencies, got %v", walker.PureFnDependencies)
			}
			// Armed root calls plain child entry so recursive calls do not re-run findCycle.
			if !strings.Contains(code, "= prs_node.fn(") {
				t.Errorf("armed root should delegate child calls to plain prs_node.fn, got:\n%s", code)
			}
		})
	}
}

func TestBuildWireCircularSkeleton_SetAndMap(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	nodeParam := &reflection.RunType{ID: "nodeParam", Kind: reflection.KindParameter, Child: makeRef("node")}
	strParam := &reflection.RunType{ID: "strParam", Kind: reflection.KindParameter, Child: makeRef("str")}

	setRT := &reflection.RunType{
		ID:        "setNode",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindSet,
		Arguments: []*reflection.RunType{makeRef("nodeParam")},
	}
	mapRT := &reflection.RunType{
		ID:        "mapNode",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindMap,
		Arguments: []*reflection.RunType{makeRef("strParam"), makeRef("nodeParam")},
	}
	mapKeyRT := &reflection.RunType{
		ID:        "mapKeyNode",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindMap,
		Arguments: []*reflection.RunType{makeRef("nodeParam"), makeRef("strParam")},
	}
	pSet := makeProp("pSet", "kids", "setNode", false)
	pMap := makeProp("pMap", "byKey", "mapNode", false)
	pMapKey := makeProp("pMapKey", "byNode", "mapKeyNode", false)
	nodeRT := &reflection.RunType{
		ID:         "node",
		Kind:       reflection.KindObjectLiteral,
		IsCircular: true,
		Children:   []*reflection.RunType{makeRef("pSet"), makeRef("pMap"), makeRef("pMapKey")},
	}
	types := map[string]*reflection.RunType{
		"str": strRT, "nodeParam": nodeParam, "strParam": strParam,
		"setNode": setRT, "mapNode": mapRT, "mapKeyNode": mapKeyRT,
		"pSet": pSet, "pMap": pMap, "pMapKey": pMapKey, "node": nodeRT,
	}

	wireSkel := BuildWireCircularSkeleton(nodeRT, types)
	if wireSkel == nil {
		t.Fatal("expected non-nil wire skeleton")
	}
	gotWire := wireSkel.JSLiteral()
	wantWire := `{c:[1],e:[[{p:[['k','kids'],['a']],t:0},{p:[['k','byKey'],['a'],['k',1]],t:0},{p:[['k','byNode'],['a'],['k',0]],t:0}]]}`
	if gotWire != wantWire {
		t.Errorf("wire skeleton mismatch:\n got: %s\nwant: %s", gotWire, wantWire)
	}

	liveSkel := BuildCircularSkeleton(nodeRT, types)
	gotLive := liveSkel.JSLiteral()
	wantLive := `{c:[1],e:[[{p:[['k','kids'],['s']],t:0},{p:[['k','byKey'],['mv']],t:0},{p:[['k','byNode'],['mk']],t:0}]]}`
	if gotLive != wantLive {
		t.Errorf("live skeleton mismatch:\n got: %s\nwant: %s", gotLive, wantLive)
	}
}

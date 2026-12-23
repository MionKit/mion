package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseWalker(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter, innerPrefix, fnName string, rejectCircular bool) (*Walker, compiledText) {
	t.Helper()
	walker := NewWalker(root, fnName, emitter)
	walker.RefTable = types
	walker.InnerPrefix = innerPrefix
	if rejectCircular {
		walker.RejectCircular = true
		walker.CircularSkeleton = buildCircularSkeleton(root, types, true, false)
	}
	return walker, compileText(walker)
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

	walker, compiled := compileParseWalker(t, nodeRT, types, ParseEmitter{}, "prs_", "prs_node", false)
	if compiled.unsupported || compiled.noop {
		t.Fatalf("expected live self-recursive body, got noop=%v unsupported=%v", compiled.noop, compiled.unsupported)
	}
	if !strings.Contains(compiled.inner.js, "= prs_node(") {
		t.Errorf("expected direct self-call `= prs_node(...)`, got:\n%s", compiled.inner)
	}
	if !strings.Contains(compiled.inner.js, "utl.atPath(") || !strings.Contains(compiled.inner.js, "'$.next'") {
		t.Errorf("expected the self-call to prefix its error with `$.next` through utl.atPath, got:\n%s", compiled.inner)
	}
	for _, forbidden := range []string{"pth", "er.push", "er["} {
		if strings.Contains(compiled.inner.js, forbidden) {
			t.Errorf("self-recursive parse body must not contain %q:\n%s", forbidden, compiled.inner)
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

	walkerA, compiledA := compileParseWalker(t, nodeA, types, ParseEmitter{}, "prs_", "prs_nodeA", false)
	if compiledA.unsupported || compiledA.noop {
		t.Fatalf("expected live NodeA body, got noop=%v unsupported=%v", compiledA.noop, compiledA.unsupported)
	}
	if !strings.Contains(compiledA.inner.js, "= prs_nodeB.fn(") {
		t.Errorf("expected direct dep call `= prs_nodeB.fn(...)` in NodeA, got:\n%s", compiledA.inner)
	}
	if !strings.Contains(compiledA.lines.js, "const prs_nodeB = utl.getRT('prs_nodeB')") {
		t.Errorf("expected getRT lookup for prs_nodeB in NodeA context, got:\n%s", compiledA.lines)
	}
	if !slices.Contains(walkerA.RTDependencies, "prs_nodeB") {
		t.Errorf("expected prs_nodeB in NodeA RTDependencies, got %v", walkerA.RTDependencies)
	}
	for _, forbidden := range []string{"pth", "er.push", "er["} {
		if strings.Contains(compiledA.inner.js, forbidden) {
			t.Errorf("NodeA parse body must not contain %q:\n%s", forbidden, compiledA.inner)
		}
	}

	walkerB, compiledB := compileParseWalker(t, nodeB, types, ParseEmitter{}, "prs_", "prs_nodeB", false)
	if compiledB.unsupported || compiledB.noop {
		t.Fatalf("expected live NodeB body, got noop=%v unsupported=%v", compiledB.noop, compiledB.unsupported)
	}
	if !strings.Contains(compiledB.inner.js, "= prs_nodeA.fn(") {
		t.Errorf("expected direct dep call `= prs_nodeA.fn(...)` in NodeB, got:\n%s", compiledB.inner)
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
		walker, compiled := compileParseWalker(t, treeRT, types, ParseEmitter{}, "prs_", "prs_tree", false)
		if compiled.unsupported || compiled.noop {
			t.Fatalf("expected live TreeNode body, got noop=%v unsupported=%v", compiled.noop, compiled.unsupported)
		}
		if !strings.Contains(compiled.inner.js, "= prs_tree(") {
			t.Errorf("expected direct self-call `= prs_tree(...)` inside array loop, got:\n%s", compiled.inner)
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
		walker, compiled := compileParseWalker(t, jsonVal, types, ParseEmitter{}, "prs_", "prs_jsonVal", false)
		if compiled.unsupported || compiled.noop {
			t.Fatalf("expected live JsonValue body, got noop=%v unsupported=%v", compiled.noop, compiled.unsupported)
		}
		if !strings.Contains(compiled.inner.js, "= prs_jsonVal(") {
			t.Errorf("expected direct self-call `= prs_jsonVal(...)` in JsonValue, got:\n%s", compiled.inner)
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
		{"strict", ParseEmitter{keyCheck: keyCheckAll}},
		{"unionKeys", ParseEmitter{keyCheck: keyCheckUnionMembers}},
	}
	for _, tc := range emitters {
		t.Run(tc.name, func(t *testing.T) {
			walker, compiled := compileParseWalker(t, nodeRT, types, tc.emitter, "prs_", "prsC_node", true)
			if compiled.unsupported || compiled.noop {
				t.Fatalf("expected live armed body, got noop=%v unsupported=%v", compiled.noop, compiled.unsupported)
			}
			if !strings.Contains(compiled.inner.js, "const cyR=fc(v,cyP);if(cyR)throw utl.circularError(cyR);") {
				t.Errorf("armed body missing circular guard prologue:\n%s", compiled.inner)
			}
			for _, want := range []string{"fc = utl.getPureFn('" + purefnids.FindCycle + "')", "const cyP = {c:[1],e:[[{p:[['k','next']],t:0}]]}"} {
				if !strings.Contains(compiled.lines.js, want) {
					t.Errorf("armed context missing %q:\n%s", want, compiled.lines)
				}
			}
			if !slices.Contains(pureFnDepKeys(walker.PureFnDependencies), purefnids.FindCycle) {
				t.Errorf("expected FindCycle in PureFnDependencies, got %v", walker.PureFnDependencies)
			}
			// Armed root calls plain child entry so recursive calls do not re-run findCycle.
			if !strings.Contains(compiled.inner.js, "= prs_node.fn(") {
				t.Errorf("armed root should delegate child calls to plain prs_node.fn, got:\n%s", compiled.inner)
			}
		})
	}
}

func TestBuildWireCircularSkeleton_SetMapUnionAndRestTuple(t *testing.T) {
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

	wireSkel := buildCircularSkeleton(nodeRT, types, true, false)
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

	t.Run("enveloped union wire edge", func(t *testing.T) {
		dateRT := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
		pNext := makeProp("pNext", "next", "envUnion", true)
		armObj := &reflection.RunType{ID: "armObj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNext")}}
		envUnion := &reflection.RunType{
			ID:         "envUnion",
			Kind:       reflection.KindUnion,
			IsCircular: true,
			Children:   []*reflection.RunType{makeRef("armObj"), makeRef("date")},
		}
		uTypes := map[string]*reflection.RunType{"date": dateRT, "pNext": pNext, "armObj": armObj, "envUnion": envUnion}
		got := buildCircularSkeleton(envUnion, uTypes, true, false).JSLiteral()
		want := `{c:[1],e:[[{p:[['k','next']],t:0},{p:[['k',1],['k','next']],t:0}]]}`
		if got != want {
			t.Errorf("enveloped union wire skeleton mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("rest tuple wire edge", func(t *testing.T) {
		headMember := &reflection.RunType{ID: "head", Kind: reflection.KindTupleMember, Child: makeRef("str")}
		restMember := &reflection.RunType{ID: "rest", Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: makeRef("recTuple")}
		recTuple := &reflection.RunType{
			ID:         "recTuple",
			Kind:       reflection.KindTuple,
			IsCircular: true,
			Children:   []*reflection.RunType{makeRef("head"), makeRef("rest")},
		}
		tTypes := map[string]*reflection.RunType{"str": strRT, "head": headMember, "rest": restMember, "recTuple": recTuple}
		got := buildCircularSkeleton(recTuple, tTypes, true, false).JSLiteral()
		want := `{c:[1],e:[[{p:[['k',1],['a']],t:0},{p:[['a']],t:0}]]}`
		if got != want {
			t.Errorf("rest tuple wire skeleton mismatch:\n got: %s\nwant: %s", got, want)
		}
	})
}

func TestCircularSkeleton_EveryKindHasARow(t *testing.T) {
	handled := map[reflection.ReflectionKind]string{
		reflection.KindObject:            "navigable",
		reflection.KindObjectLiteral:     "navigable",
		reflection.KindIntersection:      "navigable",
		reflection.KindClass:             "navigable",
		reflection.KindArray:             "navigable",
		reflection.KindTuple:             "navigable",
		reflection.KindUnion:             "navigable",
		reflection.KindProperty:          "wrapper",
		reflection.KindPropertySignature: "wrapper",
		reflection.KindParameter:         "wrapper",
		reflection.KindTupleMember:       "wrapper",
		reflection.KindRest:              "wrapper",
		reflection.KindIndexSignature:    "leaf-via-object",
		reflection.KindNever:             "leaf",
		reflection.KindAny:               "leaf",
		reflection.KindUnknown:           "leaf",
		reflection.KindVoid:              "leaf",
		reflection.KindNull:              "leaf",
		reflection.KindUndefined:         "leaf",
		reflection.KindString:            "leaf",
		reflection.KindNumber:            "leaf",
		reflection.KindBoolean:           "leaf",
		reflection.KindBigInt:            "leaf",
		reflection.KindSymbol:            "leaf",
		reflection.KindRegexp:            "leaf",
		reflection.KindLiteral:           "leaf",
		reflection.KindEnum:              "leaf",
		reflection.KindEnumMember:        "leaf",
		reflection.KindTemplateLiteral:   "leaf",
		reflection.KindFunction:          "leaf",
		reflection.KindMethod:            "leaf",
		reflection.KindMethodSignature:   "leaf",
		reflection.KindCallSignature:     "leaf",
		reflection.KindPromise:           "leaf",
		reflection.KindRef:               "resolved-before-walk",
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		if reflection.FamilyOf(kind) == reflection.FamilyUnknown {
			continue
		}
		if _, ok := handled[kind]; !ok {
			t.Errorf("kind %d has no row in TestCircularSkeleton_EveryKindHasARow: classify it for live and wire circular skeletons", kind)
		}
	}
	target := &reflection.RunType{ID: "target", Kind: reflection.KindObjectLiteral, IsCircular: true}
	prop := makeProp("prop", "x", "target", false)
	param := &reflection.RunType{ID: "param", Kind: reflection.KindParameter, Child: makeRef("target")}
	refTable := map[string]*reflection.RunType{"target": target, "prop": prop, "param": param}
	sampleNodes := map[reflection.ReflectionKind]*reflection.RunType{
		reflection.KindObject:            {ID: "n", Kind: reflection.KindObject, Children: []*reflection.RunType{makeRef("prop")}},
		reflection.KindObjectLiteral:     {ID: "n", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("prop")}},
		reflection.KindIntersection:      {ID: "n", Kind: reflection.KindIntersection, Children: []*reflection.RunType{makeRef("prop")}},
		reflection.KindClass:             {ID: "n", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("param")}},
		reflection.KindArray:             {ID: "n", Kind: reflection.KindArray, Child: makeRef("target")},
		reflection.KindTuple:             {ID: "n", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("target")}},
		reflection.KindUnion:             {ID: "n", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("target")}},
		reflection.KindProperty:          {ID: "n", Kind: reflection.KindProperty, Child: makeRef("target")},
		reflection.KindPropertySignature: {ID: "n", Kind: reflection.KindPropertySignature, Child: makeRef("target")},
		reflection.KindParameter:         {ID: "n", Kind: reflection.KindParameter, Child: makeRef("target")},
		reflection.KindTupleMember:       {ID: "n", Kind: reflection.KindTupleMember, Child: makeRef("target")},
		reflection.KindRest:              {ID: "n", Kind: reflection.KindRest, Child: makeRef("target")},
	}
	for _, wireMode := range []bool{false, true} {
		builder := &circSkeletonBuilder{refTable: refTable, wireMode: wireMode}
		for kind, node := range sampleNodes {
			visited := 0
			builder.childPositionVisitor(node, func(_ []circSeg, _ *reflection.RunType) { visited++ })
			if visited == 0 {
				t.Errorf("kind %d (wireMode=%v) yielded 0 child positions", kind, wireMode)
			}
		}
	}
}

// An ID-less array under an ID-less union is still walked: the path guard skips ID-less nodes, as CheckWalk does.
func TestCircularSkeleton_IDLessNodesAreNeverGuarded(t *testing.T) {
	selfRef := &reflection.RunType{ID: "node", Kind: reflection.KindRef}
	union := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{
		selfRef,
		{Kind: reflection.KindArray, Child: selfRef},
	}}
	root := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "x", Child: union},
	}}
	skeleton := buildCircularSkeleton(root, map[string]*reflection.RunType{"node": root}, false, false)
	if skeleton == nil || len(skeleton.edges[0]) != 2 {
		t.Fatalf("want 2 edges from the root (x, x[]), got %+v", skeleton)
	}
	if got := skeleton.edges[0][1].path; len(got) != 2 || got[0].keyName != "x" || got[1].kind != "a" {
		t.Errorf("second edge path = %+v, want x then an array item", got)
	}
}

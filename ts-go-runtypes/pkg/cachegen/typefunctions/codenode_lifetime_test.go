package typefunctions

import (
	"runtime"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var validateFamilyKeys = []string{"validate", "validateStrict", "validateUnionKeys"}

// lifetimeVariants are the variant options a validate walk reads while it builds nodes.
var lifetimeVariants = []struct {
	name           string
	options        []string
	rejectCircular bool
}{
	{name: "plain"},
	{name: "numberMode", options: []string{"numberTypeof"}},
	{name: "typedInput", options: []string{constants.TypedInputOption}},
	{name: "rejectCircularRefs", rejectCircular: true},
}

// deepValidateDump is `root`, one object holding every validate arm that glues a child, and `partial`, an object whose
// last member cannot be validated, so its walk stops after its siblings built their nodes.
func deepValidateDump() protocol.Dump {
	position0, position1 := 0, 1
	property := func(id, name, child string, optional bool) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional,
			Child: makeRef(child)}
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "nul", Kind: reflection.KindNull},
		{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"maxLength": 5.0}}},
		property("pName", "name", "short", false),
		property("pAge", "age", "num", true),
		{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName"), makeRef("pAge")}},
		// A format on a statement-shaped base hoists the array body into a context fn.
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner"),
			FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"minItems": 1.0}},
			SchemaChecks:     reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: makeRef("inner"), Min: 1, Max: -1}}}},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("short")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("inner")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("short")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmRest")}},
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("inner"), makeRef("nul")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("inner")},
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")},
			SchemaChecks: reflection.SchemaChecks{
				PatternProps: []*reflection.PatternPropCheck{{Source: "^x_", Key: makeRef("str"), Value: makeRef("inner")}},
				PropNames:    []*reflection.RunType{makeRef("short")},
			}},
		{ID: "treeArr", Kind: reflection.KindArray, Child: makeRef("tree")},
		property("pKids", "kids", "treeArr", true),
		{ID: "tree", Kind: reflection.KindObjectLiteral, TypeName: "Tree", IsCircular: true, Children: []*reflection.RunType{makeRef("pName"),
			makeRef("pKids")}},
		property("pObj", "obj", "inner", false),
		property("pArr", "arr", "arr", false),
		property("pMap", "map", "map", false),
		property("pSet", "set", "set", false),
		property("pTup", "tup", "tup", false),
		property("pUni", "uni", "uni", true),
		property("pRec", "rec", "rec", false),
		property("pTree", "tree", "tree", false),
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj"), makeRef("pArr"), makeRef("pMap"),
			makeRef("pSet"), makeRef("pTup"), makeRef("pUni"), makeRef("pRec"), makeRef("pTree")}},
		// An intersection left unresolved is a kind validate refuses: the walk latches unsupported there.
		{ID: "odd", Kind: reflection.KindIntersection},
		property("pOdd", "odd", "odd", false),
		{ID: "partial", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj"), makeRef("pArr"), makeRef("pOdd")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// TestCodeNodes_FreedAfterPrint_WalkerKeptAlive: the walker itself, kept alive after Compile, holds no node.
// Each tree is inlined whole (allInternal), so it is as deep as the type.
func TestCodeNodes_FreedAfterPrint_WalkerKeptAlive(t *testing.T) {
	dump := deepValidateDump()
	refTable := map[string]*reflection.RunType{}
	for _, node := range dump.RunTypes {
		refTable[node.ID] = node
	}
	watch := startLifetimeWatch(t)
	var walkers []*Walker
	for _, variant := range lifetimeVariants {
		for _, familyKey := range validateFamilyKeys {
			for _, id := range []string{"root", "partial"} {
				walker := NewWalker(refTable[id], familyKey+"_"+variant.name+"_"+id, FamilyByKey(familyKey).Emitter)
				walker.RefTable = refTable
				walker.inlineCtx.InlineAllInternal = true
				walker.Typed = true
				walker.VariantOptions = map[string]bool{}
				for _, option := range variant.options {
					walker.VariantOptions[option] = true
				}
				if variant.rejectCircular {
					walker.RejectCircular = true
					walker.CircularSkeleton = buildCircularSkeleton(refTable[id], refTable, walker.options.wireSkeleton,
						walker.options.compactWireSkeleton)
				}
				_, _, unsupported := walker.Compile()
				if unsupported != (id == "partial") {
					t.Fatalf("%s: unsupported = %v", walker.FnName, unsupported)
				}
				walkers = append(walkers, walker)
			}
		}
	}
	watch.expectFreed(t, 6)
	runtime.KeepAlive(walkers)
}

// TestCodeNodes_FreedAfterPrint_GraphKeptAlive: the collected entries of every validate family, demanded in every
// variant, hold no node once the collect returns.
func TestCodeNodes_FreedAfterPrint_GraphKeptAlive(t *testing.T) {
	dump := deepValidateDump()
	watch := startLifetimeWatch(t)
	var graphs []any
	for _, familyKey := range validateFamilyKeys {
		spec := FamilyByKey(familyKey)
		var demand []protocol.SiteDemand
		for _, variant := range lifetimeVariants {
			demand = append(demand, protocol.SiteDemand{FamilyTag: spec.Settings.Tag, VariantSuffix: constants.ValidateVariantSuffix(variant.options),
				Options: variant.options, RejectCircular: variant.rejectCircular})
		}
		dump.Sites = []protocol.Site{{File: "call.ts", Pos: 10, ID: "root", Demand: demand}, {File: "call.ts", Pos: 20, ID: "partial", Demand: demand}}
		graphs = append(graphs, spec.Collect(dump, RenderOpts{EmitMode: constants.EmitBoth}, nil))
	}
	watch.expectFreed(t, 5)
	runtime.KeepAlive(graphs)
}

func startLifetimeWatch(t *testing.T) *treeWatch {
	t.Helper()
	lifetimeWatch = &treeWatch{}
	t.Cleanup(func() { lifetimeWatch = nil })
	return lifetimeWatch
}

// expectFreed fails on any watched node still reachable after two collections, naming the shallowest live one.
// minDepth proves the watched trees are deep, so an empty watch cannot pass.
func (watch *treeWatch) expectFreed(t *testing.T, minDepth int) {
	t.Helper()
	runtime.GC()
	runtime.GC()
	deepest := 0
	for _, tree := range watch.trees {
		live, shallowest := 0, -1
		for i, pointer := range tree.nodes {
			deepest = max(deepest, tree.depths[i])
			if pointer.Value() == nil {
				continue
			}
			live++
			if shallowest < 0 || tree.depths[i] < tree.depths[shallowest] {
				shallowest = i
			}
		}
		if live > 0 {
			t.Errorf("%d of %d nodes of %s still reachable after print, shallowest %q", live, len(tree.nodes), tree.fnKey,
				preview(tree.nodes[shallowest].Value().text))
		}
	}
	if deepest < minDepth {
		t.Fatalf("watched %d trees, deepest node at depth %d, want at least %d", len(watch.trees), deepest, minDepth)
	}
}

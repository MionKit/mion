package typefunctions

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var (
	compositeEncoderTags = []string{"jeCL", "jeMU", "jeCO"}
	compositeDecoderTags = []string{"jdCL", "jdMU", "jdCO"}
	compositeParseTags   = []string{"jpCL", "jpCLS", "jpCLU", "jpMU", "jpMUS", "jpMUU", "jpCO", "jpCOU"}
	compositeTags        = append(append(append([]string{}, compositeEncoderTags...), compositeDecoderTags...), compositeParseTags...)
)

// compositePrimitiveGraph renders every primitive a composite of these tags reads for id, each edited by mark.
func compositePrimitiveGraph(id string, tags []string, mark func(entry *entrymodules.Entry)) entrymodules.Graph {
	graph := entrymodules.Graph{}
	for _, tag := range tags {
		composite, _ := constants.JsonCompositeByTag(tag)
		for _, familyTag := range constants.JsonStrategyFamilies[composite.OpName+"|"+composite.Strategy] {
			primitive, _ := operations.ByFamilyTag(familyTag)
			entry := &entrymodules.Entry{Key: operations.PlainHash(primitive.Name) + "_" + id, Kind: entrymodules.KindTypeFn}
			mark(entry)
			graph.Add(entry)
		}
	}
	return graph
}

// TestJsonCompositeTree_EveryHelperListsItsChildren: every composite body is a node tree the tree check passes.
func TestJsonCompositeTree_EveryHelperListsItsChildren(t *testing.T) {
	roots := map[string]*codenode.Node{}
	var typed bool
	treeCheck := factoryTreeHook
	// No composite helper prints while building, so a printed node the tree does not reach was pasted as text.
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		nodes, _ := walkTree(root)
		for printed := range treeTrace.printedBy {
			if !slices.Contains(nodes, printed) {
				t.Errorf("%s: a node printed while building is not in the tree: %q", fnKey, printed.Kept())
			}
		}
		// A composite has no walker, so the tree check cannot tell it writes its types as nodes.
		if typed {
			for _, problem := range typeProblems(root) {
				t.Errorf("%s: %s", fnKey, problem)
			}
		}
		roots[fnKey] = root
		treeCheck(fnKey, root)
	}
	t.Cleanup(func() { factoryTreeHook = treeCheck })
	// Every composite body helper: each live or passed through, each envelope and guard.
	obj := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	undefinedRoot := &reflection.RunType{ID: "und1", Kind: reflection.KindUndefined}
	voidRoot := &reflection.RunType{ID: "vd1", Kind: reflection.KindVoid}
	thrown := &reflection.RunType{ID: "th1", Kind: reflection.KindObjectLiteral}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pNext := &reflection.RunType{ID: "pNext", Kind: reflection.KindProperty, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")}
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{makeRef("pNext")}}
	typedThrowTags := []string{"jeCL", "jeCO", "jdCL", "jdCO", "jpCL", "jpCLS", "jpCLU", "jpCO", "jpCOU"}
	position0 := 0
	tmRest := &reflection.RunType{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position0, Flags: []string{"rest"}, Child: makeRef("str")}
	spread := &reflection.RunType{ID: "sp1", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tmRest")}}
	for _, shape := range []struct {
		name           string
		tags           []string
		root           *reflection.RunType
		refTable       map[string]*reflection.RunType
		rendered       entrymodules.Graph
		options        []string
		rejectCircular bool
		scriptc        bool
		// want is a text each body holds in emit mode ts, proving the shape's path ran.
		want string
	}{
		{name: "plainObject", tags: compositeTags, root: obj, want: "utl.getRT<"},
		{name: "undefinedRootEnvelope", tags: compositeEncoderTags, root: undefinedRoot, want: "Fn(v)]);"},
		{name: "noopPrimitivePassesThrough", tags: compositeEncoderTags, root: undefinedRoot, want: "JSON.stringify([v]);",
			rendered: compositePrimitiveGraph("und1", compositeEncoderTags, func(entry *entrymodules.Entry) { entry.IsNoop = true })},
		{name: "voidRootDecoder", tags: compositeDecoderTags, root: voidRoot, want: ") => undefined>(",
			rendered: compositePrimitiveGraph("vd1", compositeDecoderTags, func(*entrymodules.Entry) {})},
		// The mutate strategies keep a loose signature, so only the typed ones answer `never`.
		{name: "throwingRoot", tags: typedThrowTags, root: thrown, want: "=> never>(",
			rendered: compositePrimitiveGraph("th1", typedThrowTags, func(entry *entrymodules.Entry) { entry.Throw = &diskcache.CachedDiagnostic{} })},
		{name: "armedGuard", tags: compositeEncoderTags, root: node, refTable: refTableOf(pNext, node), rejectCircular: true,
			want: "const cyR=fc(v,cyP);"},
		{name: "optionVariant", tags: compositeParseTags, root: obj, options: []string{"numberTypeof"}, want: "utl.getRT<"},
		// No encoder or decoder takes an option, so their primitives have no signature to look up by.
		{name: "optionVariantNoLookupType", tags: append(append([]string{}, compositeEncoderTags...), compositeDecoderTags...), root: obj,
			options: []string{"numberTypeof"}, want: "utl.getRT('"},
		{name: "scriptcStringifyCast", tags: compositeEncoderTags, root: obj, scriptc: true, want: "as (x: unknown) => string)("},
		{name: "spreadTupleNoWire", tags: append(append([]string{}, compositeDecoderTags...), compositeParseTags...), root: spread,
			refTable: refTableOf(str, tmRest, spread), scriptc: true, want: "try{return "},
	} {
		for _, mode := range []constants.EmitMode{constants.EmitBoth, constants.EmitTS} {
			if shape.scriptc && mode != constants.EmitTS {
				continue
			}
			typed = mode == constants.EmitTS
			opts := RenderOpts{EmitMode: mode, Profile: typedProfile(shape.scriptc)}
			for _, tag := range shape.tags {
				composite, _ := constants.JsonCompositeByTag(tag)
				entry := collectJsonCompositeEntry(shape.root, tag, composite, opts, shape.rendered, shape.refTable, shape.options, shape.rejectCircular)
				if entry == nil || entry.IsNoop {
					t.Fatalf("%s %s %s: want a rendered body, got %+v", shape.name, tag, mode, entry)
				}
				root := roots[entry.Key]
				if root == nil {
					t.Fatalf("%s %s %s: the tree hook never ran", shape.name, tag, mode)
				}
				if mode == constants.EmitTS && !strings.Contains(entry.ArgsText(), shape.want) {
					t.Errorf("%s %s: want %q in:\n%s", shape.name, tag, shape.want, entry.ArgsText())
				}
				if mode == constants.EmitBoth && strings.Contains(root.Kept(), tsMark) {
					t.Errorf("%s %s: untyped output holds a mark", shape.name, tag)
				}
				delete(roots, entry.Key)
			}
		}
	}
}

func typeProblems(root *codenode.Node) (problems []string) {
	nodes, _ := walkTree(root)
	checkTypesAreNodes(root, nodes, func(node *codenode.Node, problem string) {
		problems = append(problems, problem+" "+preview(node.Kept()))
	})
	return problems
}

func TestJsonCompositeTree_TypeProblemsFindsAWrongType(t *testing.T) {
	wire := codenode.NameType(familyWireName("jpCL", "obj1"))
	parsed := textNode("JSON.parse(s)")
	for _, row := range []struct {
		body *codenode.Node
		want string
	}{
		{codenode.Code("let w", codenode.Annotation(wire, false), ";w = ", codenode.Cast(parsed, wire, 0), ";return w;"), ""},
		{codenode.Code("let w", codenode.Annotation(wire, false), ";w = ", parsed, tsAnnIf(true, " as W_obj1"), ";return w;"), "a text holds a mark"},
		{codenode.Code("let w", codenode.Annotation(codenode.CodeType(textNode("W_obj1")), false), ";w = ", parsed, ";return w;"), "a type is written as code"},
		{codenode.Code("let w;w = ", codenode.Cast(parsed, wire, 0), ";return w;"), "leaves a binding for tsannotate to type"},
		{codenode.Code("let w", codenode.Annotation(wire, false), " = = ", parsed, ";return w;"), "a body does not parse"},
	} {
		function := codenode.Function(codenode.FunctionCode{Name: "composite", Params: []codenode.Param{{Name: "s", Type: typeString}}, Body: row.body})
		root := newFactory("composite", nil, function, ClosureTypes{}).declaration()
		root.Src()
		problems := typeProblems(root)
		if row.want == "" {
			if len(problems) > 0 {
				t.Errorf("a right body gives %q", problems)
			}
			continue
		}
		if !slices.ContainsFunc(problems, func(problem string) bool { return strings.Contains(problem, row.want) }) {
			t.Errorf("problems %q, want one naming %q", problems, row.want)
		}
	}
}

// TestJsonCompositeTree_FreedAfterPrint: no composite node outlives its print, with the rendered graph kept alive.
func TestJsonCompositeTree_FreedAfterPrint(t *testing.T) {
	pNext := &reflection.RunType{ID: "pNext", Kind: reflection.KindProperty, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")}
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{makeRef("pNext")}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{pNext, node}}
	for _, tag := range compositeTags {
		demand := []protocol.SiteDemand{{FamilyTag: tag}}
		if strings.HasPrefix(tag, "je") {
			demand = append(demand, protocol.SiteDemand{FamilyTag: tag, RejectCircular: true})
		}
		dump.Sites = append(dump.Sites, protocol.Site{File: "call.ts", Pos: len(dump.Sites) + 1, ID: "node", Demand: demand})
	}
	watch := startLifetimeWatch(t)
	var graphs []entrymodules.Graph
	for _, opts := range []RenderOpts{{EmitMode: constants.EmitBoth}, {EmitMode: constants.EmitTS, Profile: scriptcProfile()}} {
		graph := CollectJsonCompositeEntries(dump, opts, nil)
		if len(graph) != len(compositeTags)+len(compositeEncoderTags) {
			t.Fatalf("rendered %d composites, want %d", len(graph), len(compositeTags)+len(compositeEncoderTags))
		}
		graphs = append(graphs, graph)
	}
	watch.expectFreed(t, 6)
	runtime.KeepAlive(graphs)
}

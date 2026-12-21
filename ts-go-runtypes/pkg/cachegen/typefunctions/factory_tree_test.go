package typefunctions

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// renderedFactory runs render and returns the factory tree it printed, with its key.
func renderedFactory(t *testing.T, render func()) (key string, root *codenode.Node) {
	t.Helper()
	treeCheck := factoryTreeHook
	defer func() { factoryTreeHook = treeCheck }()
	factoryTreeHook = func(fnKey string, tree *codenode.Node) {
		if root != nil {
			t.Fatalf("a second factory %s after %s", fnKey, key)
		}
		key, root = fnKey, tree
		treeCheck(fnKey, tree)
	}
	render()
	if root == nil {
		t.Fatal("no factory was printed")
	}
	return key, root
}

// referencesIn is every hoisted name root's nodes use through a reference, each name once.
func referencesIn(root *codenode.Node) []string {
	var names []string
	nodes, _ := walkTree(root)
	for _, node := range nodes {
		if node.Declaration() != nil && len(node.Children()) == 0 && !slices.Contains(names, node.Src()) {
			names = append(names, node.Src())
		}
	}
	return names
}

func TestFactory_PrintsEveryShape(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	delegate := func(mode constants.EmitMode) func() {
		return func() {
			opts := RenderOpts{EmitMode: mode, Profile: typedProfile(false)}
			renderTypedDelegate(str, FamilyByKey("restoreFromJsonMutate").Settings, opts, "rj_s1", "rjT_s1")
		}
	}
	redirect := func(tag string, mode constants.EmitMode) func() {
		return func() { buildRedirectEntry(tag+"_s1", tag, str, "app:cfn1", RenderOpts{EmitMode: mode}) }
	}
	built := func(lines []*codenode.Node, inner *codenode.Node, types ClosureTypes) func() {
		return func() { newFactory("k1", lines, inner, types).slots(constants.EmitBoth) }
	}
	line := func(name, value string) *codenode.Node { return codenode.Const(name, textNode(value)).Node() }
	errorsFn := ": (v: unknown, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[]"
	armedComposite := func() {
		next := &reflection.RunType{ID: "pNext", Kind: reflection.KindProperty, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")}
		node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{makeRef("pNext")}}
		composite, _ := constants.JsonCompositeByTag("jeMU")
		collectJsonCompositeEntry(node, "jeMU", composite, RenderOpts{EmitMode: constants.EmitBoth}, nil, refTableOf(next, node), nil, true)
	}
	for _, shape := range []struct {
		name   string
		render func()
		want   string
	}{
		{"no hoisted line", built(nil, textNode("function k1(v){return v}"), ClosureTypes{}),
			"function g_k1(utl){function k1(v){return v}return k1}"},
		{"hoisted lines and types", built([]*codenode.Node{line("a", "1"), line("b", "2")}, textNode("function k1(v){return v}"),
			ClosureTypes{Utl: ": U", Result: ": R", ReturnCast: " as R"}),
			"function g_k1(utl: U): R{const a = 1;\nconst b = 2;function k1(v){return v}return k1 as R}"},
		{"delegate", delegate(constants.EmitBoth),
			"function g_rj_s1(utl){const tf = utl.getRT('rjT_s1').fn;function rj_s1(v){let w;try{w = v;}" +
				"catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return tf(w);}return rj_s1}"},
		{"redirect, one argument", redirect("val", constants.EmitBoth),
			"function g_val_s1(utl){const f = utl.usePureFn('app:cfn1');return ((v) => f(v))}"},
		{"redirect, three arguments", redirect("verr", constants.EmitTS),
			"function g_verr_s1(utl: RTUtils)" + errorsFn + "{const f = utl.usePureFn('app:cfn1' as PureFnId);" +
				"return ((v: any, pth?: any, er?: any): any => f(v, pth, er)) as unknown as " + strings.TrimPrefix(errorsFn, ": ") + "}"},
		{"armed composite", armedComposite,
			"function g_E23P_node(utl){const pjFn = utl.getRT('AwYs_node').fn;\nconst fc = utl.getPureFn('_rt:lnd0vugawp');\n" +
				"const cyP = {c:[1],e:[[{p:[['k','next']],t:0}]]};function E23P_node(v){const cyR=fc(v,cyP);" +
				"if(cyR)throw utl.circularError(cyR);return JSON.stringify(pjFn(v));}return E23P_node}"},
	} {
		t.Run(shape.name, func(t *testing.T) {
			_, root := renderedFactory(t, shape.render)
			if got := TsText(root.Kept()); got != shape.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, shape.want)
			}
		})
	}
}

func lifetimeWalker(dump protocol.Dump, familyKey, id string) *Walker {
	refTable := map[string]*reflection.RunType{}
	for _, node := range dump.RunTypes {
		refTable[node.ID] = node
	}
	walker := NewWalker(refTable[id], familyKey+"_"+id, FamilyByKey(familyKey).Emitter)
	walker.RefTable = refTable
	walker.inlineCtx.InlineAllInternal = true
	return walker
}

// A factory reaches its inner fn and every hoisted line as the very nodes the walk built;
// only a piece the parse path pass rewrote is a text leaf.
func TestFactory_ReachesEveryPart(t *testing.T) {
	for _, row := range []struct {
		familyKey, id  string
		rejectCircular bool
		// typedInput writes throw paths.
		typedInput bool
	}{
		{familyKey: "validate", id: "root"},
		{familyKey: "validate", id: "tree", rejectCircular: true},
		{familyKey: "parseClone", id: "root", typedInput: true},
	} {
		t.Run(row.familyKey+"_"+row.id, func(t *testing.T) {
			walker := lifetimeWalker(parseDump(), row.familyKey, row.id)
			walker.VariantOptions = map[string]bool{constants.TypedInputOption: row.typedInput}
			if row.rejectCircular {
				walker.RejectCircular = true
				walker.CircularSkeleton = buildCircularSkeleton(walker.RootType, walker.RefTable, false, false)
			}
			var built []*codenode.Declaration
			var rewritten []*codenode.Node
			pathHook := parsePathHook
			parsePathHook = func(hooked *Walker, piece *codenode.Node) {
				built = hooked.declarations.ordered
				rewritten = append(rewritten, piece)
				pathHook(hooked, piece)
			}
			defer func() { parsePathHook = pathHook }()
			compiled := walker.Compile()
			root := newFactory(walker.FnName, compiled.declarations, compiled.inner, walker.ClosureTypes()).declaration()
			root.Src()
			nodes, _ := walkTree(root)
			for _, part := range append(slices.Clone(compiled.declarations), compiled.inner) {
				if !slices.Contains(nodes, part) {
					t.Errorf("the factory does not reach %q", preview(part.Src()))
				}
			}
			originals, leaves := 0, 0
			for _, line := range compiled.declarations {
				if line.Declaration() != nil {
					originals++
				} else if leaves++; len(line.Children()) > 0 {
					t.Errorf("a rewritten line is a tree: %q", preview(line.Src()))
				}
			}
			for _, declaration := range built {
				if node := declaration.Node(); slices.Contains(rewritten, node) && slices.Contains(nodes, node) {
					t.Errorf("the factory reaches a line the path pass replaced: %q", preview(node.Kept()))
				}
			}
			if originals == 0 || (leaves > 0) != row.typedInput {
				t.Errorf("%d lines are the nodes built, %d are text; want some built, text only for a throw path", originals, leaves)
			}
			if row.rejectCircular && !slices.Contains(referencesIn(compiled.inner), circularSkeletonConst) {
				t.Errorf("the circular guard is not in the inner fn's tree: %v", referencesIn(compiled.inner))
			}
			checkFactoryTree(walker.FnName, root)
		})
	}
}

// A line only dropped code named goes, even when a string the user wrote spells its name.
func TestCompile_DropsALineOnlyAUserStringNames(t *testing.T) {
	walker := NewWalker(&reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: "re0"}, "val_lit", ValidateEmitter{})
	context := &EmitContext{walker: walker}
	if name := context.hoistRegex("re", `"^a"`).Src(); name != "re0" {
		t.Fatalf("the unused line is %q, want re0, the text the literal spells", name)
	}
	compiled := compileText(walker)
	if !strings.Contains(compiled.inner, "'re0'") || compiled.lines != "" {
		t.Errorf("want the literal 're0' and no hoisted line, got lines %q, inner %q", compiled.lines, compiled.inner)
	}
}

// A dependency call names its lookup by reference; a call to the function itself uses none.
func TestCompile_DependencyCallReferencesItsLookup(t *testing.T) {
	refTable := refTableOf(
		&reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{makeRef("pNext"), makeRef("pBig")}},
		&reflection.RunType{ID: "big", Kind: reflection.KindBigInt},
		lifetimeProperty("pNext", "next", "node", true),
		lifetimeProperty("pBig", "big", "big", false),
		lifetimeProperty("pNode", "a", "node", false),
		&reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pNode")}})
	for _, row := range []struct {
		familyKey      string
		typedInput     bool
		want, selfWant string
	}{
		{familyKey: "validate", want: "node.fn(v.a)", selfWant: "self(v.next)"},
		{familyKey: "prepareForJsonMutate", want: "v.a = node.fn(v.a)", selfWant: "v.next = self(v.next)"},
		{familyKey: "validationErrors", want: "(pth.push('a'),node.fn(v.a,pth,er),pth.pop())", selfWant: "(pth.push('next'),self(v.next,pth,er),pth.pop())"},
		{familyKey: "parseMutate", want: "try{el0 = node.fn(el0);}catch(", selfWant: "try{el0 = self(el0);}catch("},
		{familyKey: "parseMutate", typedInput: true, want: "try{return node.fn(v.a);}catch(", selfWant: "try{return self(el0);}catch("},
	} {
		compile := func(id, fnName string) (text string, references []string) {
			walker := NewWalker(refTable[id], fnName, FamilyByKey(row.familyKey).Emitter)
			walker.RTFnHash = "node"
			if id == "root" {
				walker.RTFnHash = "root"
			}
			walker.RefTable = refTable
			walker.VariantOptions = map[string]bool{constants.TypedInputOption: row.typedInput}
			// A piece the path pass turned into text shows its references only as the tree it was.
			pathHook := parsePathHook
			defer func() { parsePathHook = pathHook }()
			parsePathHook = func(_ *Walker, piece *codenode.Node) { references = append(references, referencesIn(piece)...) }
			compiled := walker.Compile()
			root := newFactory(fnName, compiled.declarations, compiled.inner, ClosureTypes{}).declaration()
			return JsText(root.Src()), append(references, referencesIn(root)...)
		}
		text, references := compile("root", "parent")
		if !strings.Contains(text, row.want) || !slices.Contains(references, "node") {
			t.Errorf("%s: names %v, want a reference to node and %q in:\n%s", row.familyKey, references, row.want, text)
		}
		text, references = compile("node", "self")
		if !strings.Contains(text, row.selfWant) || slices.Contains(references, "node") || slices.Contains(references, "self") {
			t.Errorf("%s: names %v, want no lookup and %q in:\n%s", row.familyKey, references, row.selfWant, text)
		}
	}
}

// No node outlives the entry render of a factory built outside a walker.
func TestFactory_FreedAfterPrint(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}
	for name, render := range map[string]func() any{
		"delegate": func() any {
			return renderTypedDelegate(str, FamilyByKey("restoreFromJsonMutate").Settings, opts, "rj_s1", "rjT_s1")
		},
		"redirect": func() any { return buildRedirectEntry("val_s1", "val", str, "app:cfn1", opts) },
	} {
		t.Run(name, func(t *testing.T) {
			watch := startLifetimeWatch(t)
			entry := render()
			watch.expectFreed(t, 3)
			runtime.KeepAlive(entry)
		})
	}
}

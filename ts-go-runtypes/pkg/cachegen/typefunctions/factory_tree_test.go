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

// referencesIn is every hoisted name root's nodes use through a reference.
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
		return func() { newFactory("k1", newUtl(), lines, inner, types).slots(constants.EmitBoth) }
	}
	line := func(name, value string) *codenode.Node { return codenode.Const(name, textNode(value)).Node() }
	v := codenode.Argument("v")
	typedInner := codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("k1"), Params: []codenode.Param{{Local: v, Type: typeAny}}, Body: codenode.Return(v.Node(), v)})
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
		typed  bool
	}{
		{"no hoisted line", built(nil, codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("k1"), Params: []codenode.Param{{Local: v}}, Body: codenode.Return(v.Node(), v)}), ClosureTypes{}),
			"function g_k1(utl){function k1(v){return v}return k1}", false},
		{"hoisted lines and types", built([]*codenode.Node{line("a", "1"), line("b", "2")}, typedInner,
			ClosureTypes{Utl: codenode.WordType("U"), Result: codenode.WordType("R"), ReturnCast: codenode.WordType("C")}),
			"function g_k1(_utl: U): R{const a = 1;const b = 2;function k1(v: any){return v}return k1 as unknown as C}", true},
		{"delegate", delegate(constants.EmitBoth),
			"function g_rj_s1(utl){const tf = utl.getRT('rjT_s1').fn;function rj_s1(v){let w;try{w = v;}" +
				"catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return tf(w);}return rj_s1}", false},
		{"redirect, one argument", redirect("val", constants.EmitBoth),
			"function g_val_s1(utl){const f = utl.usePureFn('app:cfn1');return ((v) => f(v))}", false},
		{"redirect, three arguments", redirect("verr", constants.EmitTS),
			"function g_verr_s1(utl: RTUtils)" + errorsFn + "{const f = utl.usePureFn('app:cfn1' as PureFnId);" +
				"return ((v: any, pth?: any, er?: any): any => f(v, pth, er)) as unknown as " + strings.TrimPrefix(errorsFn, ": ") + "}", true},
		{"armed composite", armedComposite,
			"function g_E23P_node(utl){const pjFn = utl.getRT('AwYs_node').fn;const fc = utl.getPureFn('_rt:lnd0vugawp');" +
				"const cyP = {c:[1],e:[[{p:[['k','next']],t:0}]]};function E23P_node(v){const cyR=fc(v,cyP);" +
				"if(cyR)throw utl.circularError(cyR);return JSON.stringify(pjFn(v));}return E23P_node}", false},
	} {
		t.Run(shape.name, func(t *testing.T) {
			_, root := renderedFactory(t, shape.render)
			printed := printsOf(root)
			if printed.ts != shape.want {
				t.Errorf("got:\n%s\nwant:\n%s", printed.ts, shape.want)
			}
			if holdsTypes := printed.ts != printed.js; holdsTypes != shape.typed {
				t.Errorf("holds types = %v, want %v", holdsTypes, shape.typed)
			}
		})
	}
}

func TestHeaders_WriteTheirAnyAndUnderscore(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	never := &reflection.RunType{ID: "n1", Kind: reflection.KindNever}
	record := &reflection.RunType{ID: "r1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "x1", Kind: reflection.KindIndexSignature, Index: str, Child: str}}}
	list := &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: record}
	holder := &reflection.RunType{ID: "h1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "p1", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: list}}}
	for _, row := range []struct {
		familyKey string
		root      *reflection.RunType
		want      []string
	}{
		{"validate", str, []string{"function g_validate(_utl: RTUtils)", "function validate(v: any): v is T_s1{"}},
		{"validate", never, []string{"function validate(_v: any): _v is T_n1{return false}"}},
		{"parseClone", str, []string{"function g_parseClone(utl: RTUtils)", "function parseClone(v: any): any{"}},
		{"validationErrors", str, []string{"function validationErrors(v: any,pth: RTValidationErrorPathSegment[]=[],er: RTValidationError[]=[])"}},
		{"removeUnknownKeys", holder, []string{"const ctxFn0 = function(e0: any): any{"}},
	} {
		walker := NewWalker(row.root, row.familyKey, FamilyByKey(row.familyKey).Emitter)
		walker.Typed, walker.FamilyTag = true, FamilyByKey(row.familyKey).Settings.Tag
		_, root := renderedFactory(t, func() { compileText(walker) })
		typed, _ := codenode.PrintAs(root, codenode.TS)
		for _, want := range row.want {
			if !strings.Contains(typed, want) {
				t.Errorf("%s of %s: no %q in:\n%s", row.familyKey, row.root.ID, want, typed)
			}
		}
	}
}

func TestHoistedLines_WriteTheirAny(t *testing.T) {
	fixture := refTableOf(classRebuildFixture()...)
	tree := lifetimeWalker(parseDump(), "validate", "tree").RefTable
	composite, _ := constants.JsonCompositeByTag("jeMU")
	for _, row := range []struct {
		name, want string
		render     func()
	}{
		{"class slot", "let cs_cls: any, cs_cls_ep = -1;", func() {
			walker := NewWalker(fixture["cls"], "restoreFromJsonClone", FamilyByKey("restoreFromJsonClone").Emitter)
			walker.Typed, walker.FamilyTag, walker.RefTable = true, "rjs", fixture
			compileText(walker)
		}},
		{"walked skeleton", "const cyP: any = {c:[", func() {
			walker := lifetimeWalker(parseDump(), "validate", "tree")
			walker.Typed, walker.RejectCircular = true, true
			walker.CircularSkeleton = buildCircularSkeleton(walker.RootType, walker.RefTable, false, false)
			compileText(walker)
		}},
		{"composite skeleton", "const cyP: any = {c:[", func() {
			collectJsonCompositeEntry(tree["tree"], "jeMU", composite, RenderOpts{EmitMode: constants.EmitTS}, nil, tree, nil, true)
		}},
	} {
		_, root := renderedFactory(t, row.render)
		if typed, _ := codenode.PrintAs(root, codenode.TS); !strings.Contains(typed, row.want) {
			t.Errorf("%s: no %q in:\n%s", row.name, row.want, typed)
		}
	}
}

func lifetimeWalker(dump protocol.Dump, familyKey, id string) *Walker {
	refTable := map[string]*reflection.RunType{}
	for _, node := range dump.RunTypes {
		refTable[node.ID] = node
	}
	walker := NewWalker(refTable[id], familyKey+"_"+id, FamilyByKey(familyKey).Emitter)
	walker.RefTable, walker.FamilyTag = refTable, FamilyByKey(familyKey).Settings.Tag
	walker.inlineCtx.InlineAllInternal = true
	return walker
}

// A factory reaches the very nodes the walk built.
func TestFactory_ReachesEveryPart(t *testing.T) {
	for _, row := range []struct {
		familyKey, id  string
		rejectCircular bool
		// typedInput writes throw paths, some in hoisted functions.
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
			compiled := walker.Compile()
			root := newFactory(walker.FnName, compiled.utl, compiled.declarations, compiled.inner, walker.ClosureTypes()).declaration()
			root.Src()
			nodes, _ := walkTree(root)
			for _, part := range append(slices.Clone(compiled.declarations), compiled.inner) {
				if !slices.Contains(nodes, part) {
					t.Errorf("the factory does not reach %q", preview(part.Src()))
				}
			}
			if len(compiled.declarations) == 0 {
				t.Error("no hoisted line")
			}
			for _, line := range compiled.declarations {
				if line.Declaration() == nil {
					t.Errorf("a line is no declaration: %q", preview(line.Src()))
				}
			}
			if paths := slices.ContainsFunc(nodes, func(node *codenode.Node) bool { return node.PathOf() != nil }); paths != row.typedInput {
				t.Errorf("the factory's tree holds a path: %v, want %v", paths, row.typedInput)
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
	allowLeftOutLines(t)
	walker := NewWalker(&reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: "re0"}, "val_lit", ValidateEmitter{})
	context := &EmitContext{walker: walker}
	if name := context.hoistRegex("^a").Src(); name != "re0" {
		t.Fatalf("the unused line is %q, want re0, the text the literal spells", name)
	}
	compiled := compileText(walker)
	if !strings.Contains(compiled.inner.js, "'re0'") || compiled.lines.js != "" {
		t.Errorf("want the literal 're0' and no hoisted line, got lines %q, inner %q", compiled.lines, compiled.inner)
	}
}

// A dependency call names its lookup by reference; a call to the function itself uses its own name node.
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
		{familyKey: "validationErrors", want: "{pth.push('a'),node.fn(v.a,pth,er),pth.pop()}", selfWant: "{pth.push('next'),self(v.next,pth,er),pth.pop()}"},
		{familyKey: "parseMutate", want: "try{el0 = node.fn(el0);}catch(", selfWant: "try{el0 = self(el0);}catch("},
		{familyKey: "parseMutate", typedInput: true, want: "try{return node.fn(v.a);}catch(", selfWant: "try{return self(el0);}catch("},
	} {
		compile := func(id, fnName string) (text string, references []string, nameNodes int) {
			walker := NewWalker(refTable[id], fnName, FamilyByKey(row.familyKey).Emitter)
			walker.RTFnHash = "node"
			if id == "root" {
				walker.RTFnHash = "root"
			}
			walker.RefTable = refTable
			walker.VariantOptions = map[string]bool{constants.TypedInputOption: row.typedInput}
			compiled := walker.Compile()
			root := newFactory(fnName, compiled.utl, compiled.declarations, compiled.inner, ClosureTypes{}).declaration()
			nodes, _ := walkTree(root)
			for _, node := range nodes {
				if node.Src() == fnName {
					nameNodes++
				}
			}
			return printsOf(root).js, referencesIn(root), nameNodes
		}
		text, references, _ := compile("root", "parent")
		if !strings.Contains(text, row.want) || !slices.Contains(references, "node") {
			t.Errorf("%s: names %v, want a reference to node and %q in:\n%s", row.familyKey, references, row.want, text)
		}
		text, references, nameNodes := compile("node", "self")
		if !strings.Contains(text, row.selfWant) || slices.Contains(references, "node") || slices.Contains(references, "self") {
			t.Errorf("%s: names %v, want no lookup and %q in:\n%s", row.familyKey, references, row.selfWant, text)
		}
		if nameNodes != 1 {
			t.Errorf("%s: %d nodes spell the function's own name, want one the return and the call share", row.familyKey, nameNodes)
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

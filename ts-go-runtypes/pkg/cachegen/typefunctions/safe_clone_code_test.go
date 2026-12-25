package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// childCode is a clone expression as a glued node, so a node form that pastes its text instead of listing it fails.
func childCode(expr string) RTCode {
	return RTCode{Node: codenode.Wrap("", textNode(expr), ""), Type: CodeE}
}

// expectListsEvery fails unless node lists each code's node as a direct child.
func expectListsEvery(t *testing.T, node *codenode.Node, codes ...RTCode) {
	t.Helper()
	for _, code := range codes {
		if !slices.Contains(node.Children(), code.Node) {
			t.Fatalf("node %q does not list child %q", node.Src(), code.Node.Src())
		}
	}
}

func propCodes(props []safePropEmit, keep func(safePropEmit) bool) []RTCode {
	var codes []RTCode
	for _, prop := range props {
		if keep(prop) {
			codes = append(codes, prop.code)
		}
	}
	return codes
}

func safeCloneProps() []safePropEmit {
	v := codenode.Argument("v")
	return []safePropEmit{
		{name: "id", isSafeName: true, accessor: v.Member("id", true), code: childCode("new Date(v.id.getTime())")},
		{name: "first name", accessor: v.Member("first name", false), code: childCode("v['first name']")},
		{name: "stack", isSafeName: true, optional: true, accessor: v.Member("stack", true), code: childCode("v.stack.slice()"),
			ownGuard: propertyIsEnumerableGuard(v, "stack")},
		{name: "tag", isSafeName: true, optional: true, accessor: v.Member("tag", true), code: childCode("new URL(v.tag.href)"), presenceGuard: textNode("v.k === 'a'")},
		{name: "raw", isSafeName: true, accessor: v.Member("raw", true), code: childCode("v.raw"), dropUndefined: true},
	}
}

func everyProp(safePropEmit) bool { return true }

func TestSafeCloneWriters_ListTheirChildren(t *testing.T) {
	required := func(prop safePropEmit) bool { return !prop.optional }
	optional := func(prop safePropEmit) bool { return prop.optional }

	props := safeCloneProps()
	var code codeBuilder
	writeRequiredPropLiteralEntriesCode(&code, props)
	entries := code.done(CodeS)
	if want := "id:new Date(v.id.getTime()),'first name':v['first name'],raw:v.raw"; entries.Node.Src() != want {
		t.Fatalf("required entries: %q, want %q", entries.Node.Src(), want)
	}
	entryNodes := entries.Node.Children()
	for i, code := range propCodes(props, required) {
		expectListsEvery(t, entryNodes[i], code)
	}

	optionalWrites := "if (Object.prototype.propertyIsEnumerable.call(v, 'stack') && v.stack !== undefined) _r.stack = v.stack.slice();" +
		"if (v.tag !== undefined && (v.k === 'a')) _r.tag = new URL(v.tag.href);"
	wantWrites := map[bool]string{
		true:  optionalWrites,
		false: "_r.id = new Date(v.id.getTime());_r['first name'] = v['first name'];" + optionalWrites + "_r.raw = v.raw;",
	}
	for optionalOnly, want := range wantWrites {
		props := safeCloneProps()
		var code codeBuilder
		writePropAssignmentsCode(&code, codenode.Element("_r", nil), props, optionalOnly)
		assignments := code.done(CodeS)
		if assignments.Node.Src() != want {
			t.Fatalf("assignments (optionalOnly %v): %q, want %q", optionalOnly, assignments.Node.Src(), want)
		}
		if optionalOnly {
			expectListsEvery(t, assignments.Node, propCodes(props, optional)...)
		} else {
			expectListsEvery(t, assignments.Node, propCodes(props, everyProp)...)
		}
	}

	arms := []struct {
		arm indexArm
		// want has code after the arm, wantLast none.
		want, wantLast string
	}{
		{indexArm{keyGuard: textNode("k0.startsWith('x_')"), key: codenode.Key("k0", nil), value: childCode("new Date(v[k0].getTime())")},
			"if (k0.startsWith('x_')) {_r[k0] = new Date(v[k0].getTime());continue;}rest;",
			"if (k0.startsWith('x_')) {_r[k0] = new Date(v[k0].getTime());}"},
		{indexArm{keyGuard: textNode("!isNaN(k0)"), absent: true}, "if (!isNaN(k0)) continue;rest;", ""},
	}
	for _, tc := range arms {
		for rest, want := range map[*codenode.Node]string{textNode("rest;"): tc.want, nil: tc.wantLast} {
			written := indexArmsCode(codenode.Element("_r", nil), []indexArm{tc.arm}, rest)
			if written.Src() != want {
				t.Fatalf("guarded arm: %q, want %q", written.Src(), want)
			}
			if !tc.arm.absent {
				expectListsEvery(t, tc.arm.assigned(codenode.Element("_r", nil)), tc.arm.value)
			}
		}
	}
}

func TestBuildSafeObjectCloneCode_ListsEveryProp(t *testing.T) {
	object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral}
	optionalWrites := "if (Object.prototype.propertyIsEnumerable.call(v, 'stack') && v.stack !== undefined) _r.stack=v.stack.slice();" +
		"if (v.tag !== undefined && (v.k === 'a')) _r.tag=new URL(v.tag.href);"
	cases := []struct {
		name     string
		pick     []int
		codeType CodeType
		// want spells the typed accumulator as `<ann>`, "" untyped and `: T_obj` typed.
		want string
	}{
		{"all required", []int{0, 1}, CodeE, "{id:new Date(v.id.getTime()),'first name':v['first name']}"},
		{"optional", []int{0, 1, 2, 3}, CodeRB, "const _r<ann>={id:new Date(v.id.getTime()),'first name':v['first name']};" + optionalWrites + "return _r;"},
		{"dropUndefined", []int{0, 4}, CodeRB, "const _r<ann>={id:new Date(v.id.getTime()),raw:v.raw};if (_r.raw === undefined) delete _r.raw;return _r;"},
	}
	for _, tc := range cases {
		for typed, ann := range map[bool]string{false: "", true: ": T_obj"} {
			all := safeCloneProps()
			props := make([]safePropEmit, len(tc.pick))
			for i, pick := range tc.pick {
				props[i] = all[pick]
			}
			walker := NewWalker(object, "ruk_obj", RemoveUnknownKeysEmitter{})
			walker.Typed = typed
			ctx := walker.getEmitContext(codenode.Argument("v"))
			clone := buildSafeObjectCloneCode(object, props, ctx)
			want := strings.ReplaceAll(tc.want, "<ann>", ann)
			if got := printsOf(clone.Node).ts; got != want || clone.Type != tc.codeType {
				t.Fatalf("%s (typed %v): %s %q, want %s %q", tc.name, typed, clone.Type, got, tc.codeType, want)
			}
			// The required ones are under the object literal, which a cast may hold.
			nodes, _ := walkTree(clone.Node)
			for _, prop := range props {
				if !slices.Contains(nodes, prop.code.Node) {
					t.Errorf("%s (typed %v): the tree does not reach %q", tc.name, typed, prop.code.Node.Src())
				}
			}
		}
	}
}

func TestAsTypeOfCodeAndClassDeserializeExpr_ListTheirChild(t *testing.T) {
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple}
	class := &reflection.RunType{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc"}
	for _, typed := range []bool{false, true} {
		walker := NewWalker(tuple, "ruk_tup", RemoveUnknownKeysEmitter{})
		walker.Typed = typed
		ctx := walker.getEmitContext(codenode.Argument("v"))
		for _, rt := range []*reflection.RunType{tuple, {Kind: reflection.KindTuple}} {
			expr := childCode("[v[0]]")
			cast := asTypeOfCode(rt, expr, ctx)
			want := "[v[0]]"
			if typed && rt.ID != "" {
				want += " as T_tup"
			}
			if got := printsOf(cast.Node); got != (printedText{js: "[v[0]]", ts: want}) {
				t.Fatalf("asTypeOfCode (typed %v, id %q): %q and %q, want %q in TypeScript", typed, rt.ID, got.js, got.ts, want)
			}
			if cast.Node != expr.Node {
				expectListsEvery(t, cast.Node, expr)
			}
		}
	}
	call := childCode("ctxFn0(v)")
	des := classDeserializeExpr(class, call)
	if want := ClassHandlerRef(class.ID) + ".des(ctxFn0(v))"; des.Node.Src() != want || des.Type != CodeE {
		t.Fatalf("classDeserialize: %s %q, want %q", des.Type, des.Node.Src(), want)
	}
	expectListsEvery(t, des.Node, call)
}

func safeChildDump() map[string]*reflection.RunType {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		lifetimeProperty("pX", "x", "num", false),
		lifetimeProperty("pY", "y", "dat", true),
		// An optional prop makes the copy a self-returning block, hoisted to fit an expression slot.
		{ID: "block", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pX"), makeRef("pY")}},
		lifetimeProperty("pBlock", "b", "block", false),
		{ID: "objUnion", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("block")}},
	}
	table := map[string]*reflection.RunType{}
	for _, node := range nodes {
		table[node.ID] = node
	}
	return table
}

// safeChildCodeIn compiles child at `v.a` in a fresh walker; it also returns the child's popped frame.
func safeChildCodeIn(childID string) (RTCode, bool, *codenode.Node) {
	parent := &reflection.RunType{ID: "parent", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pBlock")}}
	walker := NewWalker(parent, "fn_parent", FamilyByKey("removeUnknownKeys").Emitter)
	walker.RefTable = safeChildDump()
	walker.pushStack(parent)
	var popped *codenode.Node
	recordFrame := framePopHook
	framePopHook = func(walker *Walker, frame *codenode.Node) {
		popped = frame
		if recordFrame != nil {
			recordFrame(walker, frame)
		}
	}
	defer func() { framePopHook = recordFrame }()
	code, ok := safeChildCode(makeRef(childID), codenode.Argument("v").Member("a", true), walker.getEmitContext(codenode.Argument("v")))
	return code, ok, popped
}

func TestSafeChildCode_ListsTheChildsOwnNode(t *testing.T) {
	code, _, _ := safeChildCodeIn("str")
	if code.Node.Src() != "v.a" || code.Node == nil {
		t.Fatalf("empty child: %q, node %v, want the accessor as a node", code.Node.Src(), code.Node)
	}
	code, _, popped := safeChildCodeIn("dat")
	if code.Node == nil || code.Node != popped {
		t.Fatalf("expression child: %q is not the child's own node", code.Node.Src())
	}
	code, _, _ = safeChildCodeIn("block")
	if !strings.HasPrefix(code.Node.Src(), "ctxFn0(") || code.Type != CodeE {
		t.Fatalf("block child: %s %q, want a hoisted call", code.Type, code.Node.Src())
	}
	if code, ok, _ := safeChildCodeIn("objUnion"); ok || code.Type != CodeNS || !code.IsEmpty() {
		t.Fatalf("unsupported child: ok %v, %s %q", ok, code.Type, code.Node.Src())
	}
}

func TestSafeMemberCode_ListsTheChildsOwnNode(t *testing.T) {
	cases := []struct {
		childID  string
		optional bool
		want     string
	}{
		{"dat", false, "v.a.toISOString()"},
		// The clone is the narrowed accessor, so the member reads the plain one.
		{"str", true, "v.a"},
		{"dat", true, "v.a!.toISOString()"},
	}
	parent := &reflection.RunType{ID: "parent", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pBlock")}}
	recordFrame := framePopHook
	defer func() { framePopHook = recordFrame }()
	for _, tc := range cases {
		walker := NewWalker(parent, "pjs_parent", PrepareForJsonCloneEmitter{})
		walker.RefTable = safeChildDump()
		walker.Typed = true
		walker.pushStack(parent)
		var popped *codenode.Node
		framePopHook = func(walker *Walker, frame *codenode.Node) {
			popped = frame
			if recordFrame != nil {
				recordFrame(walker, frame)
			}
		}
		code, ok := safeMemberCode(makeRef(tc.childID), codenode.Argument("v").Member("a", true), tc.optional, walker.getEmitContext(codenode.Argument("v")))
		got := printsOf(code.Node).ts
		if !ok || got != tc.want || code.Node == nil {
			t.Fatalf("%s (optional %v): %q (%v), node %v, want %q", tc.childID, tc.optional, got, ok, code.Node, tc.want)
		}
		if tc.childID == "dat" && code.Node != popped {
			t.Fatalf("%s (optional %v): %q is not the child's own node", tc.childID, tc.optional, got)
		}
		if tc.childID == "str" && !code.Node.Spells(codenode.Argument("v").Member("a", true)) {
			t.Fatalf("%s (optional %v): %q is not an identity of the plain accessor", tc.childID, tc.optional, got)
		}
	}
}

// The registry branch glues the structural clone as a listed child.
func TestClassSafeCloneCode_ListsTheStructuralClone(t *testing.T) {
	class := &reflection.RunType{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc"}
	lookup := "if (cs_acc_ep !== utl.csEpoch()) {cs_acc = utl.getClassSerializer('acc', 'Acc');cs_acc_ep = utl.csEpoch()}" +
		"if (cs_acc && cs_acc.serialize) return cs_acc.serialize(v); "
	block := "const _r={a:v.a};if (v.b !== undefined) _r.b=v.b;return _r;"
	cases := []struct {
		name           string
		structural     string
		structuralType CodeType
		scriptc        bool
		registration   *ClassRegistration
		want           string
		gluesChild     bool
		passesThrough  bool
	}{
		{name: "registry block", structural: block, structuralType: CodeRB, want: lookup + block, gluesChild: true},
		{name: "registry expression", structural: "{a:v.a}", structuralType: CodeE, want: lookup + "return {a:v.a}", gluesChild: true},
		{name: "registry empty", structuralType: CodeS, want: lookup + "return v"},
		{name: "scriptc serialize", structural: "{a:v.a}", structuralType: CodeE, scriptc: true, registration: &ClassRegistration{HasSerialize: true},
			want: "return " + ClassHandlerRef("acc") + ".ser(v)"},
		{name: "scriptc no serialize", structural: "{a:v.a}", structuralType: CodeE, scriptc: true, registration: &ClassRegistration{},
			want: "{a:v.a}", passesThrough: true},
		{name: "not supported", structuralType: CodeNS, passesThrough: true},
	}
	for _, tc := range cases {
		structural := RTCode{Type: tc.structuralType}
		if tc.structural != "" {
			structural.Node = childCode(tc.structural).Node
		}
		walker := NewWalker(class, "fn_acc", FamilyByKey("removeUnknownKeys").Emitter)
		if tc.scriptc {
			walker.Profile = scriptcProfile()
		}
		if tc.registration != nil {
			walker.ClassRegistrations = map[string]ClassRegistration{"acc": *tc.registration}
		}
		got := classSafeCloneCode(class, walker.getEmitContext(codenode.Argument("v")), codenode.Argument("v"), structural)
		if got.Node.Src() != tc.want || (tc.passesThrough && got.Type != structural.Type) {
			t.Fatalf("%s: %s %q, want %q", tc.name, got.Type, got.Node.Src(), tc.want)
		}
		if got.IsEmpty() {
			continue
		}
		if got.Node == nil {
			t.Fatalf("%s: no node", tc.name)
		}
		if tc.gluesChild {
			expectListsEvery(t, got.Node, structural)
		}
	}
}

// A class member's clone is built once and listed in both its arms: the exact constructor arm and the structural one.
func TestUnionPrepareForJsonCloneCode_ClassMemberListedInBothArms(t *testing.T) {
	refTable := refTableOf(
		&reflection.RunType{ID: "big", Kind: reflection.KindBigInt},
		&reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		lifetimeProperty("pBig", "big", "big", false),
		&reflection.RunType{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pBig")}},
		&reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("acc")},
			SafeUnionChildren: []*reflection.RunType{makeRef("dat"), makeRef("acc")}},
	)
	union := refTable["uni"]
	walker := NewWalker(union, "pjs_uni", FamilyByKey("prepareForJsonClone").Emitter)
	walker.RefTable = refTable
	walker.inlineCtx.InlineAllInternal = true
	walker.pushStack(union)
	ctx := walker.getEmitContext(codenode.Argument("v"))
	code := unionPrepareForJsonCloneCode(union, ctx, ctx.Accessor(), wireUnionOf(union, ctx, wireKeyed))
	if code.Type != CodeRB || code.Node == nil {
		t.Fatalf("union body: %s %q, want a block node", code.Type, code.Node.Src())
	}
	// The body lists the joined clauses; each clause lists its member's return.
	listed := map[*codenode.Node]int{}
	for _, clauses := range code.Node.Children() {
		for _, clause := range clauses.Children() {
			for _, ret := range clause.Children() {
				listed[ret]++
			}
		}
	}
	for ret, count := range listed {
		if count == 2 && ret.Src() == "return [1,ctxFn0(v)];" {
			return
		}
	}
	t.Fatalf("want the class clone listed in both arms of:\n%s", code.Node.Src())
}

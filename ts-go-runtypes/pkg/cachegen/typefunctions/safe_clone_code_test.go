package typefunctions

import (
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
		if !listsChild(node, code.Node) {
			t.Fatalf("node %q does not list child %q", node.Src(), code.Src())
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

// safeCloneProps are fresh each call: a node keeps its first print.
func safeCloneProps() []safePropEmit {
	return []safePropEmit{
		{name: "id", isSafeName: true, accessor: "v.id", code: childCode("new Date(v.id.getTime())")},
		{name: "first name", accessor: "v['first name']", code: childCode("v['first name']")},
		{name: "stack", isSafeName: true, optional: true, accessor: "v.stack", code: childCode("v.stack.slice()"),
			ownGuard: "Object.prototype.propertyIsEnumerable.call(v, 'stack')"},
		{name: "tag", isSafeName: true, optional: true, accessor: "v.tag", code: childCode("new URL(v.tag.href)"), presenceGuard: "v.k === 'a'"},
		{name: "raw", isSafeName: true, accessor: "v.raw", code: childCode("v.raw"), dropUndefined: true},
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
	if want := "id:new Date(v.id.getTime()),'first name':v['first name'],raw:v.raw"; entries.Src() != want {
		t.Fatalf("required entries: %q, want %q", entries.Src(), want)
	}
	expectListsEvery(t, entries.Node, propCodes(props, required)...)

	optionalWrites := "if (Object.prototype.propertyIsEnumerable.call(v, 'stack') && v.stack !== undefined) _r['stack'] = v.stack.slice();" +
		"if (v.tag !== undefined && (v.k === 'a')) _r['tag'] = new URL(v.tag.href);"
	wantWrites := map[bool]string{
		true:  optionalWrites,
		false: "_r['id'] = new Date(v.id.getTime());_r['first name'] = v['first name'];" + optionalWrites + "_r['raw'] = v.raw;",
	}
	for optionalOnly, want := range wantWrites {
		props := safeCloneProps()
		var code codeBuilder
		writePropAssignmentsCode(&code, props, optionalOnly)
		assignments := code.done(CodeS)
		if assignments.Src() != want {
			t.Fatalf("assignments (optionalOnly %v): %q, want %q", optionalOnly, assignments.Src(), want)
		}
		if optionalOnly {
			expectListsEvery(t, assignments.Node, propCodes(props, optional)...)
		} else {
			expectListsEvery(t, assignments.Node, propCodes(props, everyProp)...)
		}
	}

	arms := []struct {
		arm  indexArm
		want string
	}{
		{indexArm{keyGuard: "k0.startsWith('x_')", key: "k0", value: childCode("new Date(v[k0].getTime())")},
			"if (k0.startsWith('x_')) { _r[k0] = new Date(v[k0].getTime()); continue; }"},
		{indexArm{keyGuard: "!isNaN(k0)", absent: true}, "if (!isNaN(k0)) continue;"},
	}
	for _, tc := range arms {
		var code codeBuilder
		writeGuardedArmCode(&code, tc.arm)
		written := code.done(CodeS)
		if written.Src() != tc.want {
			t.Fatalf("guarded arm: %q, want %q", written.Src(), tc.want)
		}
		if !tc.arm.absent {
			expectListsEvery(t, written.Node, tc.arm.value)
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
			clone := buildSafeObjectCloneCode(object, props, walker.getEmitContext("v"))
			want := strings.ReplaceAll(tc.want, "<ann>", ann)
			if TsText(clone.Src()) != want || clone.Type != tc.codeType {
				t.Fatalf("%s (typed %v): %s %q, want %s %q", tc.name, typed, clone.Type, TsText(clone.Src()), tc.codeType, want)
			}
			expectListsEvery(t, clone.Node, propCodes(props, everyProp)...)
		}
	}
}

func TestAsTypeOfAndClassDeserialize_NodeFormsPrintTheStringForms(t *testing.T) {
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple}
	class := &reflection.RunType{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc"}
	for _, typed := range []bool{false, true} {
		walker := NewWalker(tuple, "ruk_tup", RemoveUnknownKeysEmitter{})
		walker.Typed = typed
		ctx := walker.getEmitContext("v")
		for _, rt := range []*reflection.RunType{tuple, {Kind: reflection.KindTuple}} {
			expr := childCode("[v[0]]")
			cast := asTypeOfCode(rt, expr, ctx)
			if want := asTypeOf(rt, "[v[0]]", ctx); cast.Src() != want {
				t.Fatalf("asTypeOf (typed %v, id %q): node %q, string %q", typed, rt.ID, cast.Src(), want)
			}
			if cast.Node != expr.Node {
				expectListsEvery(t, cast.Node, expr)
			}
		}
	}
	call := childCode("ctxFn0(v)")
	des := classDeserializeCode(class, call)
	if want := classDeserializeExpr(class, "ctxFn0(v)"); des.Src() != want || des.Type != CodeE {
		t.Fatalf("classDeserialize: node %s %q, string %q", des.Type, des.Src(), want)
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

// safeChildCodeIn compiles child at `v.a` through both forms, each in its own fresh walker, and fails if they differ.
func safeChildCodeIn(t *testing.T, emitter Emitter, childID string) (RTCode, string, bool, *codenode.Node) {
	t.Helper()
	table := safeChildDump()
	parent := &reflection.RunType{ID: "parent", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pBlock")}}
	var walkers [2]*Walker
	for i := range walkers {
		walkers[i] = NewWalker(parent, "fn_parent", emitter)
		walkers[i].RefTable = table
		walkers[i].pushStack(parent)
	}
	var popped *codenode.Node
	recordFrame := framePopHook
	framePopHook = func(walker *Walker, frame *codenode.Node) {
		popped = frame
		if recordFrame != nil {
			recordFrame(walker, frame)
		}
	}
	defer func() { framePopHook = recordFrame }()
	code, ok := safeChildCode(makeRef(childID), "v.a", walkers[0].getEmitContext("v"))
	frame := popped
	text, textOK := safeChildExpr(makeRef(childID), "v.a", walkers[1].getEmitContext("v"))
	if ok != textOK || (ok && code.Src() != text) {
		t.Fatalf("%s: node form %q (%v), string form %q (%v)", childID, code.Src(), ok, text, textOK)
	}
	return code, text, ok, frame
}

func TestSafeChildCode_NodeFormPrintsTheStringForm(t *testing.T) {
	emitter := FamilyByKey("removeUnknownKeys").Emitter
	code, _, _, _ := safeChildCodeIn(t, emitter, "str")
	if code.Src() != "v.a" || code.Node == nil {
		t.Fatalf("empty child: %q, node %v, want the accessor as a node", code.Src(), code.Node)
	}
	code, _, _, popped := safeChildCodeIn(t, emitter, "dat")
	if code.Node == nil || code.Node != popped {
		t.Fatalf("expression child: %q is not the child's own node", code.Src())
	}
	code, _, _, _ = safeChildCodeIn(t, emitter, "block")
	if !strings.HasPrefix(code.Src(), "ctxFn0(") || code.Type != CodeE {
		t.Fatalf("block child: %s %q, want a hoisted call", code.Type, code.Src())
	}
	if code, _, ok, _ := safeChildCodeIn(t, emitter, "objUnion"); ok || code.Type != CodeNS || !code.IsEmpty() {
		t.Fatalf("unsupported child: ok %v, %s %q", ok, code.Type, code.Src())
	}
	// A text-mode family gets text back, never a node.
	if code, _, _, _ := safeChildCodeIn(t, FamilyByKey("compactForJson").Emitter, "dat"); code.Node != nil || code.Code == "" {
		t.Fatalf("text-mode child: node %v, code %q", code.Node, code.Code)
	}
}

func TestSafeMemberCode_NodeFormPrintsTheStringForm(t *testing.T) {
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
	for _, tc := range cases {
		var walkers [2]*Walker
		for i := range walkers {
			walkers[i] = NewWalker(parent, "pjs_parent", PrepareForJsonCloneEmitter{})
			walkers[i].RefTable = safeChildDump()
			walkers[i].Typed = true
			walkers[i].pushStack(parent)
		}
		code, ok := safeMemberCode(makeRef(tc.childID), "v.a", tc.optional, walkers[0].getEmitContext("v"))
		text, textOK := safeMemberExpr(makeRef(tc.childID), "v.a", tc.optional, walkers[1].getEmitContext("v"))
		if !ok || !textOK || code.Src() != text || TsText(text) != tc.want {
			t.Fatalf("%s (optional %v): node form %q (%v), string form %q (%v), want %q", tc.childID, tc.optional,
				TsText(code.Src()), ok, TsText(text), textOK, tc.want)
		}
	}
}

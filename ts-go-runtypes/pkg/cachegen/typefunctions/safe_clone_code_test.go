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

func codedProps(props []safePropEmit) []safePropEmit {
	coded := make([]safePropEmit, len(props))
	for i, prop := range props {
		prop.code = childCode(prop.expr)
		coded[i] = prop
	}
	return coded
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

var safeCloneProps = []safePropEmit{
	{name: "id", isSafeName: true, accessor: "v.id", expr: "new Date(v.id.getTime())"},
	{name: "first name", accessor: "v['first name']", expr: "v['first name']"},
	{name: "stack", isSafeName: true, optional: true, accessor: "v.stack", expr: "v.stack.slice()",
		ownGuard: "Object.prototype.propertyIsEnumerable.call(v, 'stack')"},
	{name: "tag", isSafeName: true, optional: true, accessor: "v.tag", expr: "new URL(v.tag.href)", presenceGuard: "v.k === 'a'"},
	{name: "raw", isSafeName: true, accessor: "v.raw", expr: "v.raw", dropUndefined: true},
}

func TestSafeCloneWriters_NodeFormPrintsTheStringForm(t *testing.T) {
	coded := codedProps(safeCloneProps)
	required := func(prop safePropEmit) bool { return !prop.optional }
	optional := func(prop safePropEmit) bool { return prop.optional }

	var text strings.Builder
	writeRequiredPropLiteralEntries(&text, safeCloneProps)
	var code codeBuilder
	writeRequiredPropLiteralEntriesCode(&code, coded)
	entries := code.done(CodeS)
	if entries.Src() != text.String() {
		t.Fatalf("required entries: node %q, string %q", entries.Src(), text.String())
	}
	expectListsEvery(t, entries.Node, propCodes(coded, required)...)

	for _, optionalOnly := range []bool{false, true} {
		text.Reset()
		writePropAssignments(&text, safeCloneProps, optionalOnly)
		var code codeBuilder
		writePropAssignmentsCode(&code, coded, optionalOnly)
		assignments := code.done(CodeS)
		if assignments.Src() != text.String() {
			t.Fatalf("assignments (optionalOnly %v): node %q, string %q", optionalOnly, assignments.Src(), text.String())
		}
		if optionalOnly {
			expectListsEvery(t, assignments.Node, propCodes(coded, optional)...)
		} else {
			expectListsEvery(t, assignments.Node, propCodes(coded, func(safePropEmit) bool { return true })...)
		}
	}

	arms := []indexArm{
		{keyGuard: "k0.startsWith('x_')", key: "k0", valueExpr: "new Date(v[k0].getTime())"},
		{keyGuard: "!isNaN(k0)", absent: true},
	}
	for _, arm := range arms {
		text.Reset()
		writeGuardedArm(&text, arm)
		if !arm.absent {
			arm.value = childCode(arm.valueExpr)
		}
		var code codeBuilder
		writeGuardedArmCode(&code, arm)
		written := code.done(CodeS)
		if written.Src() != text.String() {
			t.Fatalf("guarded arm: node %q, string %q", written.Src(), text.String())
		}
		if !arm.absent {
			expectListsEvery(t, written.Node, arm.value)
		}
	}
}

func TestBuildSafeObjectClone_NodeFormPrintsTheStringForm(t *testing.T) {
	object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral}
	cases := map[string][]safePropEmit{
		"all required":  {safeCloneProps[0], safeCloneProps[1]},
		"optional":      safeCloneProps[:4],
		"dropUndefined": {safeCloneProps[0], safeCloneProps[4]},
	}
	for name, props := range cases {
		for _, typed := range []bool{false, true} {
			walker := NewWalker(object, "ruk_obj", RemoveUnknownKeysEmitter{})
			walker.Typed = typed
			ctx := walker.getEmitContext("v")
			text := buildSafeObjectClone(object, props, ctx)
			coded := codedProps(props)
			node := buildSafeObjectCloneCode(object, coded, ctx)
			if text.Node != nil || node.Src() != text.Code || node.Type != text.Type {
				t.Fatalf("%s (typed %v): node %s %q, string %s %q", name, typed, node.Type, node.Src(), text.Type, text.Code)
			}
			expectListsEvery(t, node.Node, propCodes(coded, func(prop safePropEmit) bool { return !prop.optional })...)
			optional := propCodes(coded, func(prop safePropEmit) bool { return prop.optional })
			if len(optional) > 0 {
				expectListsEvery(t, node.Node, optional...)
			}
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
	if code, _, _, _ := safeChildCodeIn(t, FamilyByKey("prepareForJsonClone").Emitter, "dat"); code.Node != nil || code.Code == "" {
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

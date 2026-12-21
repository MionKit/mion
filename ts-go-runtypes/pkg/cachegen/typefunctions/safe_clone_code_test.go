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
		"all required": {safeCloneProps[0], safeCloneProps[1]},
		"optional":     safeCloneProps[:4],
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

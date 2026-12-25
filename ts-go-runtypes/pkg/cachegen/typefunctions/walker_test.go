package typefunctions

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func newTestWalker() *Walker {
	rt := &reflection.RunType{Kind: reflection.KindString, ID: "root"}
	return NewWalker(rt, "val_root", ValidateEmitter{})
}

func TestNewWalker_DepsSlicesNonNilEmpty(t *testing.T) {
	w := newTestWalker()
	if w.RTDependencies == nil {
		t.Fatal("RTDependencies must be initialized as non-nil empty slice (rendered as `[]`, not `null`)")
	}
	if len(w.RTDependencies) != 0 {
		t.Fatalf("expected RTDependencies len 0, got %d", len(w.RTDependencies))
	}
	if w.PureFnDependencies == nil {
		t.Fatal("PureFnDependencies must be initialized as non-nil empty slice")
	}
	if len(w.PureFnDependencies) != 0 {
		t.Fatalf("expected PureFnDependencies len 0, got %d", len(w.PureFnDependencies))
	}
}

func TestUpdateDependencies_AppendsOnce(t *testing.T) {
	w := newTestWalker()
	w.UpdateDependencies("childA", false)
	w.UpdateDependencies("childB", false)
	if len(w.RTDependencies) != 2 {
		t.Fatalf("expected 2 deps, got %d (%v)", len(w.RTDependencies), w.RTDependencies)
	}
	if w.RTDependencies[0] != "childA" || w.RTDependencies[1] != "childB" {
		t.Fatalf("expected [childA childB], got %v", w.RTDependencies)
	}
}

func TestUpdateDependencies_DedupesRepeats(t *testing.T) {
	w := newTestWalker()
	w.UpdateDependencies("childA", false)
	w.UpdateDependencies("childA", false)
	w.UpdateDependencies("childA", false)
	if len(w.RTDependencies) != 1 {
		t.Fatalf("expected 1 dep after repeated adds, got %d (%v)", len(w.RTDependencies), w.RTDependencies)
	}
}

func TestUpdateDependencies_SkipsNoopChildren(t *testing.T) {
	w := newTestWalker()
	w.UpdateDependencies("childNoop", true)
	w.UpdateDependencies("childReal", false)
	if len(w.RTDependencies) != 1 {
		t.Fatalf("expected only the non-noop child, got %v", w.RTDependencies)
	}
	if w.RTDependencies[0] != "childReal" {
		t.Fatalf("expected [childReal], got %v", w.RTDependencies)
	}
}

// AddPureFnDependency is record-only: it appends the id and dedupes. The
// dependency is checked against the registrations the build found later, by the
// resolver's own pass.

func TestAddPureFnDependency_RecordsID(t *testing.T) {
	w := newTestWalker()
	w.AddPureFnDependency("@acme/app/src/pure:asJSONString")
	if len(w.PureFnDependencies) != 1 {
		t.Fatalf("expected 1 dep, got %d (%v)", len(w.PureFnDependencies), w.PureFnDependencies)
	}
	if got := w.PureFnDependencies[0]; got.ID != "@acme/app/src/pure:asJSONString" {
		t.Fatalf("id mismatch: got %+v", got)
	}
}

func TestAddPureFnDependency_NoValidationAtCallSite(t *testing.T) {
	// The whole point of the optimization: appending is O(1) and does NOT touch
	// the filesystem, so an id nothing registers still records cleanly.
	w := newTestWalker()
	w.AddPureFnDependency("@acme/app/src/pure:asJSONString")
	if len(w.PureFnDependencies) != 1 {
		t.Fatalf("expected the id to be recorded without any lookup, got %v", w.PureFnDependencies)
	}
}

func TestAddPureFnDependency_DedupesRepeatedID(t *testing.T) {
	w := newTestWalker()
	for i := 0; i < 3; i++ {
		w.AddPureFnDependency("@acme/app/src/pure:asJSONString")
	}
	if len(w.PureFnDependencies) != 1 {
		t.Fatalf("expected 1 dep after 3 identical appends, got %d (%v)", len(w.PureFnDependencies), w.PureFnDependencies)
	}
}

func TestAddPureFnDependency_DifferentIDsAreDistinctEntries(t *testing.T) {
	// Two pure fns with the same NAME in different files are two ids, so both
	// are recorded: the file half is what tells them apart.
	w := newTestWalker()
	w.AddPureFnDependency("@acme/app/src/pure:asJSONString")
	w.AddPureFnDependency("@acme/app/src/helpers:asJSONString")
	if len(w.PureFnDependencies) != 2 {
		t.Fatalf("expected 2 distinct entries, got %d (%v)", len(w.PureFnDependencies), w.PureFnDependencies)
	}
}

// ---------------------------------------------------------------------------
// createFnInContext / wrapAsCtxFn — the context-function mechanism that
// replaces per-call IIFEs. A block lands in the factory prologue as
// `const ctxFn<N> = function(<params>){…}` (created once per
// materialization) and the expression slot receives `ctxFn<N>(<args>)`.
// ---------------------------------------------------------------------------

func TestCreateFnInContext_CodeSPrependsReturn(t *testing.T) {
	w := newTestWalker()
	call := w.createFnInContext(statements("doThing(v)"), paramList("v"), argumentList("v"))
	if call.Src() != "ctxFn0(v)" {
		t.Fatalf("call expression mismatch: %q", call.Src())
	}
	want := "const ctxFn0 = function(v){return doThing(v)}"
	if got := declaredLines(w); !strings.Contains(got.js, want) {
		t.Fatalf("hoisted line mismatch:\n got: %q\nwant substring: %q", got, want)
	}
}

func TestCreateFnInContext_CodeRBVerbatim(t *testing.T) {
	w := newTestWalker()
	body := "if (x) return 1; return 2;"
	call := w.createFnInContext(textBlock(body), paramList("v"), argumentList("v"))
	if call.Src() != "ctxFn0(v)" {
		t.Fatalf("call expression mismatch: %q", call.Src())
	}
	want := "const ctxFn0 = function(v){" + body + "}"
	got := declaredLines(w)
	if !strings.Contains(got.js, want) {
		t.Fatalf("CodeRB body must move verbatim (no return prefix):\n got: %q\nwant substring: %q", got, want)
	}
	if strings.Contains(got.js, "{return if") {
		t.Fatalf("CodeRB must not get a return prefix: %q", got)
	}
}

func TestCreateFnInContext_NamesIncrementAndDeclareInOrder(t *testing.T) {
	w := newTestWalker()
	first := w.createFnInContext(statements("inner(v)"), paramList("v"), argumentList("v"))
	second := w.createFnInContext(around("if (ok(v)) return ", first, "; return false;", CodeRB), paramList("v"), argumentList("v"))
	if first.Src() != "ctxFn0(v)" || second.Src() != "ctxFn1(v)" {
		t.Fatalf("expected ctxFn0/ctxFn1, got %q / %q", first.Src(), second.Src())
	}
	lines := declaredLines(w)
	inner := strings.Index(lines.js, "const ctxFn0 = ")
	outer := strings.Index(lines.js, "const ctxFn1 = ")
	if inner < 0 || outer < 0 || inner > outer {
		t.Fatalf("nested ctxFns must declare in allocation order (inner first):\n%s", lines)
	}
}

// An untyped function prints no parameter type, so building one resolves no type for it.
func TestCreateFnInContext_WorksOutTypesForTypedOutputOnly(t *testing.T) {
	for _, typed := range []bool{true, false} {
		w := newTestWalker()
		w.RefTable = map[string]*reflection.RunType{w.RootType.ID: w.RootType}
		w.Typed, w.FamilyTag = typed, "val"
		w.VariantOptions = map[string]bool{constants.TypedInputOption: true}
		w.createFnInContext(statements("inner(v)"), paramList("v"), argumentList("v"))
		if resolved := len(w.readNodes) > 0; resolved != typed {
			t.Errorf("typed %v: types worked out = %v, want %v", typed, resolved, typed)
		}
	}
}

// A hoisted function takes what its body reads from outside, each value once, in the order the accessor names them.
func TestWrapAsCtxFn_TakesWhatItsBodyReads(t *testing.T) {
	for _, row := range []struct {
		name, familyKey string
		// at is where the walk stands; body is compiled there.
		at   func(walker *Walker) *codenode.Accessor
		body func(walker *Walker) *codenode.Node
		call string
		want string
	}{
		{"the input and a counter", "validate", itemMember, func(walker *Walker) *codenode.Node {
			return codenode.Code("return !!", walker.accessor, ";")
		}, "ctxFn0(v,i0)", "function(v,i0){return !!v[i0].name;}"},
		{"nothing", "validate", itemMember, func(*Walker) *codenode.Node { return textNode("return true;") }, "ctxFn0()", "function(){return true;}"},
		{"a member that has a counter's name", "validate", func(walker *Walker) *codenode.Accessor {
			walker.nextLocalVar("i")
			return walker.argument(0).Member("i0", true)
		}, func(walker *Walker) *codenode.Node { return codenode.Code("return !!", walker.accessor, ";") }, "ctxFn0(v)", "function(v){return !!v.i0;}"},
		{"a quoted key that ends in a counter's name", "validate", func(walker *Walker) *codenode.Accessor {
			walker.nextLocalVar("i")
			return walker.argument(0).Member("q-i0", false)
		}, func(walker *Walker) *codenode.Node { return codenode.Code("return !!", walker.accessor, ";") }, "ctxFn0(v)", "function(v){return !!v['q-i0'];}"},
		{"a counter of its own", "validate", itemMember, func(walker *Walker) *codenode.Node {
			own := codenode.Counter(walker.nextLocalVar("i"), 0)
			return codenode.Code("for (let ", own, " = 0;;) f(", walker.accessor.Index(own), ");")
		}, "ctxFn0(v,i0)", "function(v,i0){for (let i1 = 0;;) f(v[i0].name[i1]);}"},
		{"an item, and its index for the error path alone", "restoreFromJsonClone", namedItem, func(walker *Walker) *codenode.Node {
			return codenode.Code("throw bad(", codenode.Path(walker.accessor), ",", walker.accessor, ");")
		}, "ctxFn0(el0,i0)", "function(el0,i0){throw bad('$['+i0+']',el0);}"},
		{"an index one of its own calls passes on", "restoreFromJsonClone", namedItem, func(walker *Walker) *codenode.Node {
			inner := walker.wrapAsCtxFn(RTCode{Node: codenode.Code("throw bad(", codenode.Path(walker.accessor), ");"), Type: CodeRB})
			return codenode.Code("return ", inner.Node, ";")
		}, "ctxFn1(i0)", "function(i0){return ctxFn0(i0);}"},
		{"an error path family's path and list, always", "validationErrors", itemMember, func(walker *Walker) *codenode.Node {
			return textNode("er.push(pth);")
		}, "ctxFn0(pth,er)", "function(pth,er){er.push(pth);}"},
		{"a value, then the path and list, then a counter", "validationErrors", itemMember, func(walker *Walker) *codenode.Node {
			return codenode.Code("if (", walker.accessor, ") er.push(pth);")
		}, "ctxFn0(v,pth,er,i0)", "function(v,pth,er,i0){if (v[i0].name) er.push(pth);}"},
	} {
		t.Run(row.name, func(t *testing.T) {
			spec := FamilyByKey(row.familyKey)
			walker := NewWalker(&reflection.RunType{ID: "root", Kind: reflection.KindString}, "root", spec.Emitter)
			walker.FamilyTag = spec.Settings.Tag
			walker.accessor = row.at(walker)
			out := walker.wrapAsCtxFn(RTCode{Node: row.body(walker), Type: CodeRB})
			if out.Type != CodeE || out.Node.Src() != row.call {
				t.Errorf("the call is %q (%s), want %q", out.Node.Src(), out.Type, row.call)
			}
			if lines := declaredLines(walker).js; !strings.Contains(lines, row.want) {
				t.Errorf("no %q in:\n%s", row.want, lines)
			}
		})
	}
}

// itemMember is `v[i0].name`.
func itemMember(walker *Walker) *codenode.Accessor {
	return walker.argument(0).Index(codenode.Counter(walker.nextLocalVar("i"), 0)).Member("name", true)
}

// namedItem is `el0`, which holds `v[i0]`.
func namedItem(walker *Walker) *codenode.Accessor {
	index := codenode.Counter(walker.nextLocalVar("i"), 0)
	return codenode.Element(walker.nextLocalVar("el"), walker.argument(0).Index(index))
}

func TestWrapAsCtxFn_EmptyBodyStaysEmpty(t *testing.T) {
	w := newTestWalker()
	out := w.wrapAsCtxFn(statements(""))
	if !out.IsEmpty() || out.Type != CodeE {
		t.Fatalf("empty block must produce no call and no hoisted line: %+v", out)
	}
	if lines := declaredLines(w).js; lines != "" {
		t.Fatalf("no ctxFn may be registered for an empty block: %q", lines)
	}
}

func TestWalker_LooseFrameTurnsTypedInputOffInsideEmit(t *testing.T) {
	w := newTestWalker()
	w.VariantOptions = map[string]bool{constants.TypedInputOption: true}
	w.looseFrame(codenode.Element("u1", nil), func() RTCode {
		if w.TypedInput() {
			t.Error("typed input still on inside looseFrame's emit")
		}
		return RTCode{}
	})
	if !w.TypedInput() {
		t.Error("typed input not restored after looseFrame")
	}
}

// TestJoinStatementCodes_NoSecondSemicolon: mion's own output never holds `;;`.
func TestJoinStatementCodes_NoSecondSemicolon(t *testing.T) {
	cases := []struct {
		parts []string
		want  string
	}{
		{nil, ""},
		{[]string{"a", "b"}, "a;b"},
		{[]string{"a;", "b"}, "a;b"},
		{[]string{"a}", "b"}, "a};b"},
		{[]string{"", "a", "", "b", ""}, "a;b"},
		{[]string{"a;", "b;"}, "a;b;"},
	}
	for _, row := range cases {
		if got := joinStatementCodes(textCodes(row.parts)...).Node.Src(); got != row.want {
			t.Errorf("joinStatementCodes(%q) = %q, want %q", row.parts, got, row.want)
		}
	}
	for code, want := range map[string]string{"": ";", "a": "a;", "a;": "a;", "a}": "a};"} {
		if got := endStatementCode(RTCode{Node: textNode(code)}).Node.Src(); got != want {
			t.Errorf("endStatementCode(%q) = %q, want %q", code, got, want)
		}
	}
}

// quotedKeyNodes holds shapes that open loops or hoist into a ctx fn, for the quoted-key test's two properties.
func quotedKeyNodes() []*reflection.RunType {
	position0, position1 := 0, 1
	return []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "arrS", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "arrB", Kind: reflection.KindArray, Child: makeRef("big")},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("big")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("big")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("big")},
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")}},
		{ID: "ox", Kind: reflection.KindPropertySignature, Name: "x", IsSafeName: true, Child: makeRef("big")},
		{ID: "oy", Kind: reflection.KindPropertySignature, Name: "y", IsSafeName: true, Optional: true, Child: makeRef("date")},
		{ID: "o", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("ox"), makeRef("oy")}},
		{ID: "arrO", Kind: reflection.KindArray, Child: makeRef("o")},
		{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("o"), makeRef("arrB")}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("big")},
		{ID: "tm1", Kind: reflection.KindTupleMember, Position: &position1, Child: makeRef("arrO")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
	}
}

// compileQuotedKeyObject compiles `{a: <first>, '<key>': <second>}` plus its hoisted lines.
func compileQuotedKeyObject(spec FamilySpec, first, second, key string, typed bool) string {
	nodes := quotedKeyNodes()
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef(first)}
	propQ := &reflection.RunType{ID: "pq", Kind: reflection.KindPropertySignature, Name: key, Child: makeRef(second)}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa"), makeRef("pq")}}
	walker := NewWalker(obj, "x_obj", spec.Emitter)
	walker.InnerPrefix = "x_"
	walker.FamilyTag = spec.Settings.Tag
	walker.Typed = typed
	walker.RefTable = refTableOf(append(nodes, propA, propQ, obj)...)
	return compileText(walker).lineList().ts
}

// sameCodeButKey reports whether only string literals differ, and only by the key.
func sameCodeButKey(got, want, key, neutral string) bool {
	gotTokens, wantTokens := scanner.NewScanner(), scanner.NewScanner()
	gotTokens.SetText(got)
	wantTokens.SetText(want)
	for {
		gotKind, wantKind := gotTokens.Scan(), wantTokens.Scan()
		if gotKind != wantKind {
			return false
		}
		if gotKind == ast.KindEndOfFile {
			return true
		}
		gotValue, wantValue := gotTokens.TokenText(), wantTokens.TokenText()
		if gotValue == wantValue {
			continue
		}
		if gotKind != ast.KindStringLiteral || strings.ReplaceAll(wantValue, neutral, key) != gotValue {
			return false
		}
	}
}

// A quoted key spelling a loop variable (`'q-i0'`) must change only the key text, never add a ctx fn param.
func TestCtxFnParams_QuotedKeyIsNeverALocal(t *testing.T) {
	firsts := []string{"arrS", "arrO", "map", "rec", "tup"}
	seconds := []string{"map", "set", "rec", "o", "arrO", "un", "tup"}
	locals := []string{"i0", "i1", "e0", "k0", "a0", "s0", "r0", "res0", "val0", "entry0"}
	for _, spec := range Families {
		t.Run(spec.Key, func(t *testing.T) {
			for _, typed := range []bool{false, true} {
				for _, first := range firsts {
					for _, second := range seconds {
						wants := map[string]string{}
						for _, local := range locals {
							key, neutral := "q-"+local, "q-"+strings.Repeat("z", len(local))
							if _, compiled := wants[neutral]; !compiled {
								wants[neutral] = compileQuotedKeyObject(spec, first, second, neutral, typed)
							}
							got, want := compileQuotedKeyObject(spec, first, second, key, typed), wants[neutral]
							if !sameCodeButKey(got, want, key, neutral) {
								t.Fatalf("typed=%v {a: %s, '%s': %s}: the key changed the code\nwant %s\ngot  %s",
									typed, first, key, second, want, got)
							}
						}
					}
				}
			}
		})
	}
}

// textBlock is a return block written whole, with no child.
func textBlock(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeRB}
}

func argumentList(name string) []*codenode.Accessor {
	return []*codenode.Accessor{codenode.Argument(name)}
}

func paramList(name string) []codenode.Param {
	return []codenode.Param{{Local: codenode.Argument(name)}}
}

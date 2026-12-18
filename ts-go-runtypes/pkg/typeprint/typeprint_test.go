package typeprint

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// kindNames reads the kind names from reflection's iota block, in value order, without the NumKinds sentinel.
func kindNames(t *testing.T) []string {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(filepath.Dir(self), "..", "reflection", "runtype.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		block, ok := decl.(*ast.GenDecl)
		if !ok || block.Tok != token.CONST || block.Specs[0].(*ast.ValueSpec).Names[0].Name != "KindNever" {
			continue
		}
		var names []string
		for _, spec := range block.Specs {
			name := spec.(*ast.ValueSpec).Names[0].Name
			if name != "NumKinds" {
				names = append(names, strings.TrimPrefix(name, "Kind"))
			}
		}
		return names
	}
	t.Fatal("no KindNever block in reflection/runtype.go")
	return nil
}

var refusedKinds = map[reflection.ReflectionKind]bool{
	reflection.KindTypeParameter: true, reflection.KindIntersection: true, reflection.KindEnumMember: true,
	reflection.KindRest: true, reflection.KindInfer: true,
}

// The compiler pins the table's length; this pins its order: each kind reaches the method named after it.
func TestDispatch_EveryKindReachesItsNamedMethod(t *testing.T) {
	names := kindNames(t)
	if len(names) != int(reflection.NumKinds) {
		t.Fatalf("runtype.go declares %d kinds, NumKinds is %d", len(names), reflection.NumKinds)
	}
	w := NewWalk(namingGen{}, nil, "")
	for kind, name := range names {
		text, err := dispatch(w, &reflection.RunType{Kind: reflection.ReflectionKind(kind)})
		var refusal *Refusal
		switch {
		case refusedKinds[reflection.ReflectionKind(kind)]:
			if !errors.As(err, &refusal) {
				t.Errorf("kind %s should refuse, printed %q (err %v)", name, text, err)
			}
		case err != nil || text != name:
			t.Errorf("kind %s dispatched to %q (err %v)", name, text, err)
		}
	}
}

func TestPrint_ReferenceBackEdgeFormatMeta(t *testing.T) {
	node := &reflection.RunType{ID: "a", Kind: reflection.KindArray}
	node.Child = node
	w := NewWalk(namingGen{}, nil, "a")
	text, err := Print(w, node)
	if err != nil || text != "meta(Array)" {
		t.Fatalf("Print = %q, %v", text, err)
	}
	if _, entered := w.Enter(node); !entered {
		t.Fatal("Print left the root on the path")
	}
	if text, _ := Print(w, node); text != "backEdge" || !w.InnerCycle {
		t.Errorf("a node on the path printed %q, innerCycle %v", text, w.InnerCycle)
	}
	if text, _ := Print(NewWalk(namingGen{}, nil, ""), &reflection.RunType{ID: "ref", Kind: reflection.KindString}); text != "ref" {
		t.Errorf("Reference not consulted first: %q", text)
	}
	if text, _ := Print(NewWalk(namingGen{}, nil, ""), &reflection.RunType{ID: "fmt", Kind: reflection.KindString}); text != "meta(format)" {
		t.Errorf("Format not consulted before the kind: %q", text)
	}
	if _, err := Print(NewWalk(namingGen{}, func(string) *reflection.RunType { return nil }, ""), &reflection.RunType{ID: "x", Kind: reflection.KindRef}); err == nil {
		t.Error("a dangling ref printed")
	}
}

func TestPrintMember_NamesContainerAndIndex(t *testing.T) {
	outer := &reflection.RunType{ID: "outer", Kind: reflection.KindObjectLiteral}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral}
	w := NewWalk(namingGen{}, nil, "")
	var seen []string
	gen := memberGen{seen: &seen}
	w.Printer = gen
	if _, err := PrintMember(w, outer, 2, &reflection.RunType{Kind: reflection.KindProperty, Name: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := PrintMember(w, inner, 0, &reflection.RunType{Kind: reflection.KindProperty, Name: "nested"}); err != nil {
		t.Fatal(err)
	}
	if w.Container() != nil {
		t.Error("PrintMember left its container set")
	}
	if got := strings.Join(seen, ","); got != "outer/2/first,inner/0/nested" {
		t.Errorf("members saw %s", got)
	}
}

func TestPrint_TypeIsNoMember(t *testing.T) {
	var seen []string
	w := NewWalk(memberGen{seen: &seen}, nil, "")
	typed := &reflection.RunType{ID: "typed", Kind: reflection.KindProperty, Name: "typed"}
	member := &reflection.RunType{Kind: reflection.KindProperty, Name: "member", Child: typed}
	if _, err := PrintMember(w, &reflection.RunType{ID: "outer"}, 1, member); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, ","); got != "outer/1/member,-/typed" {
		t.Errorf("members saw %s", got)
	}
	if w.Container() != nil {
		t.Error("Print left a container set")
	}
}

func TestDeclRefs_RoundTrip(t *testing.T) {
	text := "{a: " + DeclRef(TypeModuleKey("x1")) + "; b: " + DeclRef(WireModuleKey("y2")) + "; c: " + DeclRef(TypeModuleKey("x1")) + "}"
	if keys := strings.Join(DeclRefKeys(text), ","); keys != "t:x1,w:y2" {
		t.Errorf("keys = %s", keys)
	}
	spelled := ReplaceDeclRefs(text, func(key string) string {
		if id, ok := TypeModuleID(key); ok {
			return "T_" + id
		}
		id, _ := WireModuleID(key)
		return "W_" + id
	})
	if spelled != "{a: T_x1; b: W_y2; c: T_x1}" {
		t.Errorf("spelled = %s", spelled)
	}
}

func TestWrapForSuffix(t *testing.T) {
	union := &reflection.RunType{Kind: reflection.KindUnion}
	for _, probe := range []struct {
		node       *reflection.RunType
		text, want string
	}{
		{union, "a | b", "(a | b)"},
		{union, "Named", "Named"},
		{&reflection.RunType{Kind: reflection.KindArray, Readonly: true}, "readonly string[]", "(readonly string[])"},
		{&reflection.RunType{Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{}}}, "string & {}", "(string & {})"},
		{&reflection.RunType{Kind: reflection.KindString}, "string", "string"},
	} {
		if got := WrapForSuffix(probe.node, probe.text); got != probe.want {
			t.Errorf("WrapForSuffix(%q) = %q, want %q", probe.text, got, probe.want)
		}
	}
}

func TestTemplateLiteralText(t *testing.T) {
	node := &reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts":        []any{"a`", "-", "\r"},
		"placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}, map[string]any{"kind": float64(reflection.KindLiteral), "literal": true}},
	}}}
	text, ok := templateLiteralText(node)
	if !ok || text != "`a\\`${string}-${true}\\r`" {
		t.Errorf("templateLiteralText = %q, %v", text, ok)
	}
	if _, ok := templateLiteralText(&reflection.RunType{Kind: reflection.KindTemplateLiteral}); ok {
		t.Error("a payload-less template literal printed")
	}
}

func TestTupleMembers(t *testing.T) {
	slot := func(name string, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Name: name, Optional: optional, Flags: flags, Child: &reflection.RunType{Kind: reflection.KindString}}
	}
	w := NewWalk(namingGen{}, nil, "")
	shape, ok := TupleMembers(w, &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot("a", false), slot("b", true), slot("c", false, "rest")}})
	if !ok || len(shape.Required) != 1 || len(shape.Optional) != 1 || shape.Rest == nil || !shape.Labeled || shape.RestLabel != "c" {
		t.Errorf("TupleMembers = %+v, %v", shape, ok)
	}
	for name, children := range map[string][]*reflection.RunType{
		"interleaved optional": {slot("", true), slot("", false)},
		"partially labeled":    {slot("a", false), slot("", false)},
		"two rests":            {slot("", false, "rest"), slot("", false, "rest")},
	} {
		if _, ok := TupleMembers(w, &reflection.RunType{Kind: reflection.KindTuple, Children: children}); ok {
			t.Errorf("%s: printable", name)
		}
	}
}

func TestTupleSpellable_FollowsTheTSGrammar(t *testing.T) {
	slot := func(name string, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Name: name, Optional: optional, Flags: flags, Child: &reflection.RunType{Kind: reflection.KindString}}
	}
	w := NewWalk(namingGen{}, nil, "")
	for name, tc := range map[string]struct {
		children []*reflection.RunType
		want     bool
	}{
		"required, optional, rest": {[]*reflection.RunType{slot("", false), slot("", true), slot("", false, "rest")}, true},
		"middle rest":              {[]*reflection.RunType{slot("", false), slot("", false, "rest"), slot("", false)}, true},
		"leading rest":             {[]*reflection.RunType{slot("", false, "rest"), slot("", false)}, true},
		"required after optional":  {[]*reflection.RunType{slot("", true), slot("", false)}, false},
		"optional after rest":      {[]*reflection.RunType{slot("", false, "rest"), slot("", true)}, false},
		"two rests":                {[]*reflection.RunType{slot("", false, "rest"), slot("", false, "rest")}, false},
		"partially labeled":        {[]*reflection.RunType{slot("a", false), slot("", false)}, false},
	} {
		if got := tupleSpellable(w, &reflection.RunType{Kind: reflection.KindTuple, Children: tc.children}); got != tc.want {
			t.Errorf("%s: spellable %v, want %v", name, got, tc.want)
		}
	}
}

func TestCollectShape_DropsStatics(t *testing.T) {
	w := NewWalk(namingGen{}, nil, "")
	shape, err := CollectShape(w, &reflection.RunType{Kind: reflection.KindClass, Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "kept", IsSafeName: true, Child: &reflection.RunType{Kind: reflection.KindString}}, {Kind: reflection.KindMethod, Name: "dropped", IsStatic: true}}}, nil, false, MemberKey)
	if err != nil || len(shape.Members) != 1 || shape.Members[0].Name != "kept" {
		t.Errorf("CollectShape = %+v, %v", shape.Members, err)
	}
	dangling := NewWalk(namingGen{}, func(string) *reflection.RunType { return nil }, "")
	if _, err := CollectShape(dangling, &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{Kind: reflection.KindRef, ID: "gone"}}}, nil, false, MemberKey); err == nil {
		t.Error("a dangling member was kept")
	}
}

// namingGen answers every kind with its method's name, so a test sees which method the table reached.
type namingGen struct{}

func (namingGen) Reference(_ *Walk, n *reflection.RunType) (string, bool, error) {
	return "ref", n.ID == "ref", nil
}

func (namingGen) BackEdge(_ *Walk, _ *reflection.RunType) (string, error) { return "backEdge", nil }

func (namingGen) Format(_ *Walk, n *reflection.RunType) (string, bool, error) {
	return "format", n.ID == "fmt", nil
}

func (namingGen) Meta(_ *Walk, _ *reflection.RunType, base string) (string, error) {
	return "meta(" + base + ")", nil
}

func (namingGen) Never(_ *Walk, _ *reflection.RunType) (string, error) { return "Never", nil }

func (namingGen) Any(_ *Walk, _ *reflection.RunType) (string, error) { return "Any", nil }

func (namingGen) Unknown(_ *Walk, _ *reflection.RunType) (string, error) { return "Unknown", nil }

func (namingGen) Void(_ *Walk, _ *reflection.RunType) (string, error) { return "Void", nil }

func (namingGen) Object(_ *Walk, _ *reflection.RunType) (string, error) { return "Object", nil }

func (namingGen) String(_ *Walk, _ *reflection.RunType) (string, error) { return "String", nil }

func (namingGen) Number(_ *Walk, _ *reflection.RunType) (string, error) { return "Number", nil }

func (namingGen) Boolean(_ *Walk, _ *reflection.RunType) (string, error) { return "Boolean", nil }

func (namingGen) Symbol(_ *Walk, _ *reflection.RunType) (string, error) { return "Symbol", nil }

func (namingGen) BigInt(_ *Walk, _ *reflection.RunType) (string, error) { return "BigInt", nil }

func (namingGen) Null(_ *Walk, _ *reflection.RunType) (string, error) { return "Null", nil }

func (namingGen) Undefined(_ *Walk, _ *reflection.RunType) (string, error) { return "Undefined", nil }

func (namingGen) Regexp(_ *Walk, _ *reflection.RunType) (string, error) { return "Regexp", nil }

func (namingGen) Literal(_ *Walk, _ *reflection.RunType) (string, error) { return "Literal", nil }

func (namingGen) TemplateLiteral(_ *Walk, _ *reflection.RunType) (string, error) {
	return "TemplateLiteral", nil
}

func (namingGen) Property(_ *Walk, _ *reflection.RunType) (string, error) { return "Property", nil }

func (namingGen) Method(_ *Walk, _ *reflection.RunType) (string, error) { return "Method", nil }

func (namingGen) Function(_ *Walk, _ *reflection.RunType) (string, error) { return "Function", nil }

func (namingGen) Parameter(_ *Walk, _ *reflection.RunType) (string, error) { return "Parameter", nil }

func (namingGen) Promise(_ *Walk, _ *reflection.RunType) (string, error) { return "Promise", nil }

func (namingGen) Class(_ *Walk, _ *reflection.RunType) (string, error) { return "Class", nil }

func (namingGen) Enum(_ *Walk, _ *reflection.RunType) (string, error) { return "Enum", nil }

func (namingGen) Union(_ *Walk, _ *reflection.RunType) (string, error) { return "Union", nil }

func (namingGen) Array(_ *Walk, _ *reflection.RunType) (string, error) { return "Array", nil }

func (namingGen) Tuple(_ *Walk, _ *reflection.RunType) (string, error) { return "Tuple", nil }

func (namingGen) TupleMember(_ *Walk, _ *reflection.RunType) (string, error) {
	return "TupleMember", nil
}

func (namingGen) ObjectLiteral(_ *Walk, _ *reflection.RunType) (string, error) {
	return "ObjectLiteral", nil
}

func (namingGen) IndexSignature(_ *Walk, _ *reflection.RunType) (string, error) {
	return "IndexSignature", nil
}

func (namingGen) PropertySignature(_ *Walk, _ *reflection.RunType) (string, error) {
	return "PropertySignature", nil
}

func (namingGen) MethodSignature(_ *Walk, _ *reflection.RunType) (string, error) {
	return "MethodSignature", nil
}

func (namingGen) CallSignature(_ *Walk, _ *reflection.RunType) (string, error) {
	return "CallSignature", nil
}

// memberGen records the container and index each property sees.
type memberGen struct {
	namingGen
	seen *[]string
}

func (gen memberGen) Property(w *Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		*gen.seen = append(*gen.seen, "-/"+n.Name)
		return "", nil
	}
	*gen.seen = append(*gen.seen, w.Container().ID+"/"+string(rune('0'+w.MemberIndex()))+"/"+n.Name)
	if n.Child != nil {
		return Print(w, n.Child)
	}
	return "", nil
}

func TestModuleRef_NestedModuleWorthyNodesOnly(t *testing.T) {
	w := NewWalk(namingGen{}, nil, "")
	object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral}
	if _, isRef, _ := ModuleRef(w, object, TypeModuleKey); isRef {
		t.Error("the root prints in place")
	}
	leave, _ := w.Enter(&reflection.RunType{ID: "outer", Kind: reflection.KindArray})
	defer leave()
	if text, isRef, err := ModuleRef(w, object, WireModuleKey); !isRef || err != nil || text != DeclRef("w:obj") {
		t.Errorf("a nested object = %q, %v, %v; want its own module", text, isRef, err)
	}
	if _, isRef, _ := ModuleRef(w, &reflection.RunType{ID: "str", Kind: reflection.KindString}, TypeModuleKey); isRef {
		t.Error("an atom prints inline")
	}
}

// PrintVisitor spells n's kind: one switch over every kind.
func (g namingGen) PrintVisitor(w *Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return g.Never(w, n)
	case reflection.KindAny:
		return g.Any(w, n)
	case reflection.KindUnknown:
		return g.Unknown(w, n)
	case reflection.KindVoid:
		return g.Void(w, n)
	case reflection.KindObject:
		return g.Object(w, n)
	case reflection.KindString:
		return g.String(w, n)
	case reflection.KindNumber:
		return g.Number(w, n)
	case reflection.KindBoolean:
		return g.Boolean(w, n)
	case reflection.KindSymbol:
		return g.Symbol(w, n)
	case reflection.KindBigInt:
		return g.BigInt(w, n)
	case reflection.KindNull:
		return g.Null(w, n)
	case reflection.KindUndefined:
		return g.Undefined(w, n)
	case reflection.KindRegexp:
		return g.Regexp(w, n)
	case reflection.KindLiteral:
		return g.Literal(w, n)
	case reflection.KindTemplateLiteral:
		return g.TemplateLiteral(w, n)
	case reflection.KindProperty:
		return g.Property(w, n)
	case reflection.KindMethod:
		return g.Method(w, n)
	case reflection.KindFunction:
		return g.Function(w, n)
	case reflection.KindParameter:
		return g.Parameter(w, n)
	case reflection.KindPromise:
		return g.Promise(w, n)
	case reflection.KindClass:
		return g.Class(w, n)
	case reflection.KindEnum:
		return g.Enum(w, n)
	case reflection.KindUnion:
		return g.Union(w, n)
	case reflection.KindArray:
		return g.Array(w, n)
	case reflection.KindTuple:
		return g.Tuple(w, n)
	case reflection.KindTupleMember:
		return g.TupleMember(w, n)
	case reflection.KindObjectLiteral:
		return g.ObjectLiteral(w, n)
	case reflection.KindIndexSignature:
		return g.IndexSignature(w, n)
	case reflection.KindPropertySignature:
		return g.PropertySignature(w, n)
	case reflection.KindMethodSignature:
		return g.MethodSignature(w, n)
	case reflection.KindCallSignature:
		return g.CallSignature(w, n)
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", Unsupported(n)
	}
	panic("unreachable")
}

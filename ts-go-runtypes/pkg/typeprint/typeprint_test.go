package typeprint

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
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

// Each kind reaches its own case in the printer's visitor; an unresolved ref or an out-of-range kind refuses.
func TestDispatch_EveryKindReachesThePrinter(t *testing.T) {
	names := kindNames(t)
	if len(names) != int(reflection.NumKinds) {
		t.Fatalf("runtype.go declares %d kinds, NumKinds is %d", len(names), reflection.NumKinds)
	}
	w := NewWalk(namingPrinter{}, nil, "")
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
	for _, kind := range []reflection.ReflectionKind{reflection.KindRef, reflection.NumKinds} {
		var refusal *Refusal
		if text, err := dispatch(w, &reflection.RunType{Kind: kind}); !errors.As(err, &refusal) {
			t.Errorf("kind %d should refuse, printed %q (err %v)", kind, text, err)
		}
	}
}

func TestPrint_ReferenceBackEdgeFormatMeta(t *testing.T) {
	node := &reflection.RunType{ID: "a", Kind: reflection.KindArray}
	node.Child = node
	w := NewWalk(namingPrinter{}, nil, "a")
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
	if text, _ := Print(NewWalk(namingPrinter{}, nil, ""), &reflection.RunType{ID: "ref", Kind: reflection.KindString}); text != "ref" {
		t.Errorf("Reference not consulted first: %q", text)
	}
	if text, _ := Print(NewWalk(namingPrinter{}, nil, ""), &reflection.RunType{ID: "fmt", Kind: reflection.KindString}); text != "meta(format)" {
		t.Errorf("Format not consulted before the kind: %q", text)
	}
	if _, err := Print(NewWalk(namingPrinter{}, func(string) *reflection.RunType { return nil }, ""), &reflection.RunType{ID: "x", Kind: reflection.KindRef}); err == nil {
		t.Error("a dangling ref printed")
	}
}

func TestPrintMember_NamesContainerAndIndex(t *testing.T) {
	outer := &reflection.RunType{ID: "outer", Kind: reflection.KindObjectLiteral}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral}
	var seen []string
	w := NewWalk(namingPrinter{onProperty: recordMembers(&seen)}, nil, "")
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
	w := NewWalk(namingPrinter{onProperty: recordMembers(&seen)}, nil, "")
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
	w := NewWalk(namingPrinter{}, nil, "")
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
	w := NewWalk(namingPrinter{}, nil, "")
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
	w := NewWalk(namingPrinter{}, nil, "")
	shape, err := CollectShape(w, &reflection.RunType{Kind: reflection.KindClass, Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "kept", IsSafeName: true, Child: &reflection.RunType{Kind: reflection.KindString}}, {Kind: reflection.KindMethod, Name: "dropped", IsStatic: true}}}, nil, false, MemberKey)
	if err != nil || len(shape.Members) != 1 || shape.Members[0].Name != "kept" {
		t.Errorf("CollectShape = %+v, %v", shape.Members, err)
	}
	dangling := NewWalk(namingPrinter{}, func(string) *reflection.RunType { return nil }, "")
	if _, err := CollectShape(dangling, &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{Kind: reflection.KindRef, ID: "gone"}}}, nil, false, MemberKey); err == nil {
		t.Error("a dangling member was kept")
	}
}

// namingPrinter answers every kind with its name, so a test sees which case dispatch reached.
type namingPrinter struct {
	// onProperty, when set, answers KindProperty instead of its name.
	onProperty func(w *Walk, n *reflection.RunType) (string, error)
}

func (namingPrinter) Reference(_ *Walk, n *reflection.RunType) (string, bool, error) {
	return "ref", n.ID == "ref", nil
}

func (namingPrinter) BackEdge(_ *Walk, _ *reflection.RunType) (string, error) { return "backEdge", nil }

func (namingPrinter) Format(_ *Walk, n *reflection.RunType) (string, bool, error) {
	return "format", n.ID == "fmt", nil
}

func (namingPrinter) Meta(_ *Walk, _ *reflection.RunType, base string) (string, error) {
	return "meta(" + base + ")", nil
}

//mion:visitor TestDispatch_EveryKindReachesThePrinter
func (printer namingPrinter) PrintVisitor(w *Walk, n *reflection.RunType) (string, error) {
	switch n.Kind {
	case reflection.KindNever:
		return "Never", nil
	case reflection.KindAny:
		return "Any", nil
	case reflection.KindUnknown:
		return "Unknown", nil
	case reflection.KindVoid:
		return "Void", nil
	case reflection.KindObject:
		return "Object", nil
	case reflection.KindString:
		return "String", nil
	case reflection.KindNumber:
		return "Number", nil
	case reflection.KindBoolean:
		return "Boolean", nil
	case reflection.KindSymbol:
		return "Symbol", nil
	case reflection.KindBigInt:
		return "BigInt", nil
	case reflection.KindNull:
		return "Null", nil
	case reflection.KindUndefined:
		return "Undefined", nil
	case reflection.KindRegexp:
		return "Regexp", nil
	case reflection.KindLiteral:
		return "Literal", nil
	case reflection.KindTemplateLiteral:
		return "TemplateLiteral", nil
	case reflection.KindProperty:
		if printer.onProperty != nil {
			return printer.onProperty(w, n)
		}
		return "Property", nil
	case reflection.KindMethod:
		return "Method", nil
	case reflection.KindFunction:
		return "Function", nil
	case reflection.KindParameter:
		return "Parameter", nil
	case reflection.KindPromise:
		return "Promise", nil
	case reflection.KindClass:
		return "Class", nil
	case reflection.KindEnum:
		return "Enum", nil
	case reflection.KindUnion:
		return "Union", nil
	case reflection.KindArray:
		return "Array", nil
	case reflection.KindTuple:
		return "Tuple", nil
	case reflection.KindTupleMember:
		return "TupleMember", nil
	case reflection.KindObjectLiteral:
		return "ObjectLiteral", nil
	case reflection.KindIndexSignature:
		return "IndexSignature", nil
	case reflection.KindPropertySignature:
		return "PropertySignature", nil
	case reflection.KindMethodSignature:
		return "MethodSignature", nil
	case reflection.KindCallSignature:
		return "CallSignature", nil
	case reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer:
		// The serializer collapses these before a printer sees them.
		return "", Unsupported(n)
	}
	panic("unreachable")
}

// recordMembers answers a property by recording the container and index it sees.
func recordMembers(seen *[]string) func(w *Walk, n *reflection.RunType) (string, error) {
	return func(w *Walk, n *reflection.RunType) (string, error) {
		if w.Container() == nil {
			*seen = append(*seen, "-/"+n.Name)
			return "", nil
		}
		*seen = append(*seen, w.Container().ID+"/"+string(rune('0'+w.MemberIndex()))+"/"+n.Name)
		if n.Child != nil {
			return Print(w, n.Child)
		}
		return "", nil
	}
}

func TestModuleRef_NamesAndRecordsNestedModuleWorthyNodesOnly(t *testing.T) {
	w := NewWalk(namingPrinter{}, nil, "")
	object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion}
	if _, isRef, _ := ModuleRef(w, object, "T_"); isRef {
		t.Error("the root prints in place")
	}
	leave, _ := w.Enter(&reflection.RunType{ID: "outer", Kind: reflection.KindArray})
	defer leave()
	for _, want := range []struct {
		node *reflection.RunType
		text string
	}{{union, "W_uni"}, {object, "W_obj"}, {union, "W_uni"}} {
		if text, isRef, err := ModuleRef(w, want.node, "W_"); !isRef || err != nil || text != want.text {
			t.Errorf("a nested %s = %q, %v, %v; want %s", want.node.ID, text, isRef, err, want.text)
		}
	}
	if _, isRef, _ := ModuleRef(w, &reflection.RunType{ID: "str", Kind: reflection.KindString}, "T_"); isRef {
		t.Error("an atom prints inline")
	}
	if got := strings.Join(w.Modules(), ","); got != "uni,obj" {
		t.Errorf("recorded modules = %s; want each named module once, in first-use order", got)
	}
}

// An ID-less node is never guarded: a second ID-less arm still reaches the root through its index value.
func TestRecordAliasWouldCycle_IDLessNodesAreNeverGuarded(t *testing.T) {
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral}
	record := func(value *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: &reflection.RunType{Kind: reflection.KindString}, Child: value}}}
	}
	value := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{
		record(&reflection.RunType{Kind: reflection.KindNumber}), record(root)}}
	w := NewWalk(namingPrinter{}, nil, root.ID)
	shapeOf := func(n *reflection.RunType) (Shape, error) { return CollectShape(w, n, nil, false, MemberKey) }
	if !recordAliasWouldCycle(w, value, shapeOf) {
		t.Error("the second ID-less arm reaches the root, yet the walk stopped at it")
	}
}

// Only a union arm or a plain string index value stays eager; every other kind defers.
func TestRecordAliasCycleVisitor_EveryKindHasARow(t *testing.T) {
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral}
	w := NewWalk(namingPrinter{}, nil, root.ID)
	shapeOf := func(n *reflection.RunType) (Shape, error) { return CollectShape(w, n, nil, false, MemberKey) }
	eager := map[reflection.ReflectionKind]bool{reflection.KindUnion: true, reflection.KindObjectLiteral: true}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		node := &reflection.RunType{Kind: kind, Child: root, Children: []*reflection.RunType{root}}
		if kind == reflection.KindObjectLiteral {
			node.Children = []*reflection.RunType{
				{Kind: reflection.KindIndexSignature, Index: &reflection.RunType{Kind: reflection.KindString}, Child: root}}
		}
		if got := recordAliasWouldCycle(w, node, shapeOf); got != eager[kind] {
			t.Errorf("kind %d reaches the root = %v, want %v", kind, got, eager[kind])
		}
	}
}

// A kind outside the enum hits the panic after each one-switch helper.
func TestOutOfEnumKind_Panics(t *testing.T) {
	outOfEnum := &reflection.RunType{Kind: reflection.NumKinds}
	w := NewWalk(namingPrinter{}, nil, "root")
	cases := map[string]func(){
		"recordAliasCycleVisitor": func() { recordAliasWouldCycle(w, outOfEnum, nil) },
		"admitMember": func() {
			_, _ = CollectShape(w, &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{outOfEnum}}, nil, false, MemberKey)
		},
	}
	for name, run := range cases {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s answered a kind outside the enum instead of panicking", name)
				}
			}()
			run()
		}()
	}
}

// Only signatures, methods and a property with a resolvable type are kept; every other kind is refused.
func TestAdmitMember_EveryKindHasARow(t *testing.T) {
	kept := map[reflection.ReflectionKind]bool{reflection.KindCallSignature: true, reflection.KindMethodSignature: true,
		reflection.KindMethod: true, reflection.KindPropertySignature: true, reflection.KindProperty: true}
	refused := []reflection.ReflectionKind{
		reflection.KindRef, reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid,
		reflection.KindObject, reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindInfer,
	}
	walk := NewWalk(namingPrinter{}, nil, "")
	owner := &reflection.RunType{Kind: reflection.KindObjectLiteral}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		member := &reflection.RunType{Kind: kind, Name: "m", Child: &reflection.RunType{Kind: reflection.KindString}}
		err := admitMember(walk, owner, member, false, false)
		var refusal *Refusal
		switch {
		case !kept[kind] && !slices.Contains(refused, kind):
			t.Errorf("kind %d has no row", kind)
		case kept[kind] && err != nil:
			t.Errorf("kind %d should be kept, refused: %v", kind, err)
		case !kept[kind] && !errors.As(err, &refusal):
			t.Errorf("kind %d should refuse, got %v", kind, err)
		}
	}
}

// A template span spells only the atomic kinds a template literal can hold, and a literal; every other kind refuses.
func TestTemplateSpanText_EveryKindHasARow(t *testing.T) {
	spelled := map[reflection.ReflectionKind]string{reflection.KindString: "string", reflection.KindNumber: "number",
		reflection.KindBigInt: "bigint", reflection.KindAny: "any", reflection.KindUnknown: "unknown",
		reflection.KindLiteral: "'a'"}
	refused := []reflection.ReflectionKind{
		reflection.KindRef, reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindBoolean,
		reflection.KindSymbol, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature,
	}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		text, ok := templateSpanText(map[string]any{"kind": float64(kind), "literal": "a"})
		want, spells := spelled[kind]
		if !spells && !slices.Contains(refused, kind) {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		if ok != spells || text != want {
			t.Errorf("kind %d spelled %q (ok %v), want %q (ok %v)", kind, text, ok, want, spells)
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}

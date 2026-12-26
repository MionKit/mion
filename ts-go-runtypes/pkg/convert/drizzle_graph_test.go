package convert

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestSpecFromGraph_MissingReferencesActionsRefuses: an actions slot that resolves to nothing refuses, never panics.
func TestSpecFromGraph_MissingReferencesActionsRefuses(t *testing.T) {
	prop := func(name string, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, Child: child}
	}
	object := func(props ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: props}
	}
	literal := func(value string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindLiteral, Literal: value}
	}
	target := &reflection.RunType{Kind: reflection.KindTupleMember, Child: object(prop("table", literal("users")), prop("column", literal("id")))}
	references := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{target, {Kind: reflection.KindRef, ID: "missing"}}}
	spec := object(prop("fn", literal("integer")), prop("config", object(prop("references", references))))
	root := object(prop(sentinelTable, literal("users")), prop("name", literal("users")),
		prop("columns", object(prop("id", object(prop(sentinelColSpec, spec))))))
	resolved := &resolvedDecl{Node: root, Resolve: func(string) *reflection.RunType { return nil }}
	_, diag := specFromGraph(resolved, &declaration{Name: "UsersTable"}, nil, "pgTable", &drizzleFileInfo{}, drizzleDeps{})
	if diag == nil || !strings.Contains(diag.Message, "malformed references prop") {
		t.Fatalf("want the malformed references refusal, got %v", diag)
	}
}

// A literal, null, undefined (the arg left out), a tuple and an object of literals spell as values; any other kind refuses.
func TestLiteralValueVisitor_EveryKindHasARow(t *testing.T) {
	literal := &reflection.RunType{Kind: reflection.KindLiteral, Literal: "a"}
	spelled := map[reflection.ReflectionKind]string{reflection.KindLiteral: "'a'", reflection.KindNull: "null",
		reflection.KindUndefined: "", reflection.KindTuple: "['a']", reflection.KindObjectLiteral: "{value: 'a'}"}
	refused := []reflection.ReflectionKind{
		reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindRegexp, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion,
		reflection.KindIntersection, reflection.KindArray, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature,
	}
	graph := &drizzleGraph{resolve: func(string) *reflection.RunType { return nil }, decl: &declaration{Name: "T"}, onPath: map[string]bool{}}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		node := &reflection.RunType{Kind: kind, Literal: "a", Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: "value", Child: literal}}}
		if kind == reflection.KindTuple {
			node.Children = []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: literal}}
		}
		text, diag := graph.literalValueVisitor(node, "col")
		want, spells := spelled[kind]
		switch {
		case !spells && !slices.Contains(refused, kind):
			t.Errorf("kind %d has no row", kind)
		case spells && (diag != nil || text != want):
			t.Errorf("kind %d spelled %q (diag %v), want %q", kind, text, diag, want)
		case !spells && (diag == nil || !strings.Contains(diag.Message, "not a literal type")):
			t.Errorf("kind %d should refuse as not a literal, spelled %q (diag %v)", kind, text, diag)
		}
	}
}

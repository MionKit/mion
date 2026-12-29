package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The table of whole types is packages/run-types/test/features/mockImpossible.test.ts; these are the edges.
func TestMockImpossibleIDs(t *testing.T) {
	holds := func(child string, min float64) mockRules {
		return mockRules{contains: []*reflection.ContainsCheck{mockHolds(child, min, -1)}}
	}
	keys := func(source, value string) mockRules {
		return mockRules{patterns: []*reflection.PatternPropCheck{mockKeysLike(source, value)}}
	}
	named := func(name string) mockRules { return mockRules{names: []*reflection.RunType{makeRef(name)}} }
	format := func(node *reflection.RunType, name string, params map[string]any) *reflection.RunType {
		node.FormatAnnotation = &reflection.FormatAnnotation{Name: name, Params: params}
		return node
	}
	object := func(member mockMember) []*reflection.RunType { return mockObjectOf("root", member) }
	overridden := mockArrayOf("root", "str")
	overridden.Overrides = map[string]string{"validate": "own"}
	judged := object(mockMember{name: "a", item: "nvr"})
	judged[0].Overrides = map[string]string{"validate": "own"}
	atLeastOne := func(member mockMember) []*reflection.RunType {
		nodes := object(member)
		format(nodes[0], "formattedObject", map[string]any{"minProperties": 1.0})
		return nodes
	}
	optionalSlot := func() []*reflection.RunType {
		nodes := mockTupleOf("root", "str")
		nodes[1].Optional = true
		return nodes
	}
	more := []*reflection.RunType{
		{ID: "maybe", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("und")}},
		{ID: "either", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("num")}},
		{ID: "nvr", Kind: reflection.KindNever},
		{ID: "und", Kind: reflection.KindUndefined},
		{ID: "k", Kind: reflection.KindLiteral, Literal: "k"},
		{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 1.0}}},
	}
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		want  bool
	}{
		{"string[] with a number", mockRuled(holds("num", 1), mockArrayOf("root", "str")), true},
		{"string[] with a number, not needed", mockRuled(holds("num", 0), mockArrayOf("root", "str")), false},
		{"any[] with a number", mockRuled(holds("num", 1), mockArrayOf("root", "any")), false},
		{"(string | number)[] with a number", mockRuled(holds("num", 1), mockArrayOf("root", "either")), false},
		{"string[] with a number, a validator of its own", mockRuled(holds("num", 1), overridden), false},
		{"string[] with never", mockRuled(holds("nvr", 1), mockArrayOf("root", "str")), true},
		{"[string, any] with two numbers", mockRuled(holds("num", 2), mockTupleOf("root", "str", "any")...), true},
		{"[string, any] with a number", mockRuled(holds("num", 1), mockTupleOf("root", "str", "any")...), false},
		{"{a: string}, '^a$' a number", mockRuled(keys("^a$", "num"), object(mockMember{name: "a", item: "str"})...), true},
		{"{a: string}, '^b$' a number", mockRuled(keys("^b$", "num"), object(mockMember{name: "a", item: "str"})...), false},
		{"{a?: string}, '^a$' a number", mockRuled(keys("^a$", "num"), object(mockMember{name: "a?", item: "str"})...), false},
		{"{a: string | undefined}, '^a$' a number", mockRuled(keys("^a$", "num"), object(mockMember{name: "a", item: "maybe"})...), false},
		{"{a: string}, a pattern Go reads otherwise", mockRuled(keys("^(?=a)a$", "num"), object(mockMember{name: "a", item: "str"})...), false},
		{"{ab: string}, names of one character", mockRuled(named("short"), object(mockMember{name: "ab", item: "str"})...), true},
		{"{a: string}, names of one character", mockRuled(named("short"), object(mockMember{name: "a", item: "str"})...), false},
		{"{a: string}, the name k", mockRuled(named("k"), object(mockMember{name: "a", item: "str"})...), true},
		{"boolean[], 3 different", mockRuled(mockRules{}, format(mockArrayOf("root", "boo"), "formattedArray", map[string]any{"minItems": 3.0, "uniqueItems": true})), true},
		{"boolean[], 2 different", mockRuled(mockRules{}, format(mockArrayOf("root", "boo"), "formattedArray", map[string]any{"minItems": 2.0, "uniqueItems": true})), false},
		{"boolean[], 3 items", mockRuled(mockRules{}, format(mockArrayOf("root", "boo"), "formattedArray", map[string]any{"minItems": 3.0})), false},
		{"string[], 3 different", mockRuled(mockRules{}, format(mockArrayOf("root", "str"), "formattedArray", map[string]any{"minItems": 3.0, "uniqueItems": true})), false},
		{"never[], 1 item", mockRuled(mockRules{}, format(mockArrayOf("root", "nvr"), "formattedArray", map[string]any{"minItems": 1.0})), true},
		{"{[key: string]: never}, 1 property", mockRuled(mockRules{}, atLeastOne(mockMember{name: "", item: "nvr", change: mockIndexed("str")})...), true},
		{"{[key: string]: never}, 1 property, '^a$' a string", mockRuled(keys("^a$", "str"), atLeastOne(mockMember{name: "", item: "nvr", change: mockIndexed("str")})...), false},
		{"{[key: symbol]: never}, 1 property", mockRuled(mockRules{}, atLeastOne(mockMember{name: "", item: "nvr", change: mockIndexed("sym")})...), false},
		{"[string?] with undefined", mockRuled(holds("und", 1), optionalSlot()...), false},
		{"[string?] with a number", mockRuled(holds("num", 1), optionalSlot()...), true},
		{"[string] with undefined", mockRuled(holds("und", 1), mockTupleOf("root", "str")...), true},
		{"{a: never}", object(mockMember{name: "a", item: "nvr"}), true},
		{"{a: never}, a validator of its own", judged, false},
		{"string[], at least 3 and at most 2", mockRuled(mockRules{}, format(mockArrayOf("root", "str"), "formattedArray", map[string]any{"minItems": 3.0, "maxItems": 2.0})), true},
	} {
		nodes := map[string]*reflection.RunType{}
		for _, node := range append(row.nodes, more...) {
			nodes[node.ID] = node
		}
		if got := MockImpossibleIDs(nodes)["root"]; got != row.want {
			t.Errorf("%s: impossible = %v, want %v", row.name, got, row.want)
		}
	}
}

func TestSurelyMatches(t *testing.T) {
	for _, row := range []struct {
		source, name string
		want         bool
	}{
		{"^a", "ab", true}, {"^a$", "ab", false}, {`^\d+$`, "12", true}, {"^[a-c]x?$", "bx", true}, {"^(a|b)$", "b", true},
		// Go and JavaScript may read these otherwise, so nothing is sure.
		{"^[]a]$", "a", false}, {"^[^]$", "a", false}, {"^a{1}$", "a", false}, {"(?:a)", "a", false}, {`\Aa`, "a", false},
		{"[[:alpha:]]", "a", false}, {"é", "é", false}, {"^.$", "é", false},
	} {
		if got := surelyMatches(row.source, row.name); got != row.want {
			t.Errorf("%s on %q: %v, want %v", row.source, row.name, got, row.want)
		}
	}
}

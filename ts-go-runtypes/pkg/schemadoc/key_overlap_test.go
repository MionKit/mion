package schemadoc

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func keyOf(format string, params map[string]any) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: format, Params: params}}
}

func templateKey(start, end string) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts": []any{start, end}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}}}}}
}

func TestKeysOverlap(t *testing.T) {
	text, number := &reflection.RunType{Kind: reflection.KindString}, &reflection.RunType{Kind: reflection.KindNumber}
	symbol := &reflection.RunType{Kind: reflection.KindSymbol}
	middle := templateKey("", "")
	middle.Literal = map[string]any{"templateLiteral": map[string]any{"texts": []any{"", "x", ""}, "placeholders": []any{map[string]any{}, map[string]any{}}}}
	email := keyOf("email", map[string]any{"pattern": map[string]any{"source": presetFormats["email"][0]}})
	ownEmail := keyOf("email", map[string]any{"pattern": map[string]any{"source": ".+"}})
	uuid, short := keyOf("uuid", nil), keyOf("stringFormat", map[string]any{"maxLength": 5.0})
	overridden := keyOf("uuid", nil)
	overridden.Overrides = map[string]string{"val": "x"}
	rows := []struct {
		name          string
		first, second *reflection.RunType
		want          bool
	}{
		{"text, number", text, number, true},
		{"text, symbol", text, symbol, false},
		{"symbol, symbol", symbol, symbol, true},
		{"id-, a-", templateKey("id-", ""), templateKey("a-", ""), false},
		{"id-, i", templateKey("id-", ""), templateKey("i", ""), true},
		{"-1, -2", templateKey("", "-1"), templateKey("", "-2"), false},
		{"id-, -1", templateKey("id-", ""), templateKey("", "-1"), true},
		{"id-, text", templateKey("id-", ""), text, true},
		{"id-, number", templateKey("id-", ""), number, false},
		{"-, number", templateKey("-", ""), number, true},
		{"1, number", templateKey("1", "0"), number, true},
		{"%, number", templateKey("", "%"), number, false},
		{"x in the middle, number", middle, number, false},
		{"email, uuid", email, uuid, false},
		{"email, number", email, number, false},
		{"own email, uuid", ownEmail, uuid, true},
		{"overridden uuid, email", overridden, email, true},
		{"short, uuid", short, uuid, true},
		{"uuid, uuid", uuid, uuid, true},
		{"short, number", short, number, true},
		{"uuid, text", uuid, text, true},
	}
	for _, row := range rows {
		if KeysOverlap(row.first, row.second) != row.want || KeysOverlap(row.second, row.first) != row.want {
			t.Errorf("%s: want %v both ways", row.name, row.want)
		}
	}
}

func TestOrderKeyRules(t *testing.T) {
	// fits says which rules the value of each one fits.
	rules := func(fits ...[]bool) []*reflection.RunType {
		var out []*reflection.RunType
		for at, row := range fits {
			out = append(out, &reflection.RunType{Index: &reflection.RunType{Kind: reflection.KindString}, WrittenRule: &reflection.WrittenRule{At: at, Fits: row}})
		}
		return out
	}
	resolve := func(rule *reflection.RunType) *reflection.RunType { return rule }
	rows := []struct {
		name     string
		rules    []*reflection.RunType
		want     []int
		inCircle int
	}{
		{"no narrower value", rules([]bool{true, true}, []bool{true, true}), []int{0, 1}, 0},
		{"the last is the narrowest", rules([]bool{true, false, false}, []bool{true, true, false}, []bool{true, true, true}), []int{2, 1, 0}, 0},
		{"a circle", rules([]bool{true, true, false}, []bool{false, true, true}, []bool{true, false, true}), []int{0, 1, 2}, 3},
	}
	for _, row := range rows {
		ordered, circle := OrderKeyRules(row.rules, resolve)
		for i, at := range row.want {
			if ordered[i].WrittenRule.At != at {
				t.Errorf("%s: want %v, rule %d is %d", row.name, row.want, i, ordered[i].WrittenRule.At)
			}
		}
		if len(circle) != row.inCircle {
			t.Errorf("%s: want %d rules in the circle, got %d", row.name, row.inCircle, len(circle))
		}
	}
}

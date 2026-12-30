package reflection

import "testing"

// mockStepsRows is one node per kind over a child that never ends, with its answer.
func mockStepsRows() map[ReflectionKind]noValueRow {
	never := &RunType{Kind: KindNever}
	member := &RunType{Kind: KindPropertySignature, Name: "a", Child: never}
	rows := map[ReflectionKind]noValueRow{
		KindUnion:         {&RunType{Kind: KindUnion, Children: []*RunType{never, member}}, true},
		KindTuple:         {&RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: never}}}, true},
		KindObjectLiteral: {&RunType{Kind: KindObjectLiteral, Children: []*RunType{member}}, true},
		KindIntersection:  {&RunType{Kind: KindIntersection, Children: []*RunType{member}}, true},
		KindClass:         {&RunType{Kind: KindClass, Children: []*RunType{member}}, true},
	}
	for _, kind := range []ReflectionKind{KindNever, KindProperty, KindPropertySignature, KindTupleMember, KindParameter} {
		rows[kind] = noValueRow{&RunType{Kind: kind, Child: never}, true}
	}
	for _, kind := range []ReflectionKind{KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean,
		KindSymbol, KindBigInt, KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindMethod, KindFunction,
		KindTypeParameter, KindEnum, KindArray, KindEnumMember, KindRest, KindIndexSignature, KindMethodSignature, KindInfer,
		KindCallSignature, KindPromise} {
		rows[kind] = noValueRow{&RunType{Kind: kind, Child: never}, false}
	}
	return rows
}

func TestMockSteps_EveryKindHasARow(t *testing.T) {
	rows := mockStepsRows()
	for kind := KindNever; kind < NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row in mockStepsRows", kind)
			continue
		}
		var got int
		if panicked(func() { got = MockSteps(map[string]*RunType{"root": row.node})["root"] }) {
			t.Errorf("kind %d has no case in mockStepsVisitor: say how soon a value of it ends", kind)
			continue
		}
		if (got == MockNeverEnds) != row.want {
			t.Errorf("kind %d: %d steps, never ends: want %v", kind, got, row.want)
		}
	}
}

func TestMockSteps(t *testing.T) {
	str := &RunType{Kind: KindString}
	self := NewRef("root")
	object := func(child *RunType) *RunType {
		return &RunType{Kind: KindObjectLiteral, Children: []*RunType{{Kind: KindPropertySignature, Name: "a", Child: child}}}
	}
	union := func(arms ...*RunType) *RunType { return &RunType{Kind: KindUnion, Children: arms} }
	list := func(change func(node *RunType)) *RunType {
		node := &RunType{Kind: KindArray, Child: self}
		change(node)
		return node
	}
	optional, rest, static := object(self), &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: self, Flags: []string{"rest"}}}}, object(self)
	optional.Children[0].Optional, static.Children[0].IsStatic = true, true
	promises := list(func(node *RunType) {
		node.Child, node.Contains = &RunType{Kind: KindPromise, Child: self}, []*ContainsCheck{{Child: self, Min: 1}}
	})
	for name, row := range map[string]struct {
		root *RunType
		want int
	}{
		"{a: string}":               {object(str), 1},
		"{a: {a: string}}":          {object(object(str)), 2},
		"{a: T}":                    {object(self), MockNeverEnds},
		"{a: T | string}":           {object(union(self, str)), 1},
		"{a: T} | {a: {a: string}}": {union(object(self), object(object(str))), 2},
		"{a?: T}":                   {optional, 1},
		"[...T[]]":                  {rest, 1},
		"a static member":           {static, 1},
		"T[]":                       {list(func(*RunType) {}), 1},
		"T[] of at least one": {list(func(node *RunType) {
			node.FormatAnnotation = &FormatAnnotation{Name: "formattedArray", Params: map[string]any{"minItems": 1.0}}
		}), MockNeverEnds},
		"T[] that contains a T":        {list(func(node *RunType) { node.Contains = []*ContainsCheck{{Child: self, Min: 1}} }), MockNeverEnds},
		"T[] that may contain a T":     {list(func(node *RunType) { node.Contains = []*ContainsCheck{{Child: self}} }), 1},
		"a union arm that is not data": {union(&RunType{Kind: KindFunction, NotSupported: true}, object(str)), 1},
		"a union arm of non-data":      {object(union(object(self), &RunType{Kind: KindFunction})), MockNeverEnds},
		"a member that is not data":    {&RunType{Kind: KindObjectLiteral, Children: []*RunType{object(str).Children[0], {Kind: KindProperty, Name: "b", Child: promises}}}, 1},
	} {
		row.root.ID = "root"
		if got := MockSteps(map[string]*RunType{"root": row.root})["root"]; got != row.want {
			t.Errorf("%s: %d steps, want %d", name, got, row.want)
		}
	}
}

func TestMockDrops_EveryKindHasARow(t *testing.T) {
	drops := map[ReflectionKind]bool{KindFunction: true, KindMethod: true, KindMethodSignature: true, KindCallSignature: true}
	resolve := func(ref *RunType) *RunType { return ref }
	for kind := KindNever; kind < NumKinds; kind++ {
		var got bool
		member := &RunType{Kind: kind, Name: "a", Index: &RunType{Kind: KindString}, Child: &RunType{Kind: KindString}}
		if panicked(func() { got = MockDrops(member, resolve) }) {
			t.Errorf("kind %d has no case in mockDropsVisitor: say if a mock has a key for such a member", kind)
			continue
		}
		if got != drops[kind] {
			t.Errorf("kind %d: drops = %v, want %v", kind, got, drops[kind])
		}
	}
	str, symbol, never := &RunType{Kind: KindString}, &RunType{Kind: KindSymbol}, &RunType{Kind: KindNever}
	for name, row := range map[string]struct {
		member *RunType
		want   bool
	}{
		"static a: string":        {&RunType{Kind: KindProperty, Name: "a", IsStatic: true, Child: str}, true},
		"a: symbol":               {&RunType{Kind: KindProperty, Name: "a", Child: symbol}, true},
		"a?: symbol[]":            {&RunType{Kind: KindProperty, Name: "a", Optional: true, Child: &RunType{Kind: KindArray, Child: symbol}}, true},
		"a: never":                {&RunType{Kind: KindProperty, Name: "a", Child: never}, false},
		"a: never[]":              {&RunType{Kind: KindProperty, Name: "a", Child: &RunType{Kind: KindArray, Child: never}}, false},
		"[Symbol.iterator]: text": {&RunType{Kind: KindProperty, Name: "@@iterator", Child: str}, true},
		"__proto__: string":       {&RunType{Kind: KindProperty, Name: "__proto__", Child: str}, true},
		"[key: symbol]: string":   {&RunType{Kind: KindIndexSignature, Index: symbol, Child: str}, true},
		"[key: string]: symbol":   {&RunType{Kind: KindIndexSignature, Index: str, Child: symbol}, true},
		"[key: string]: never":    {&RunType{Kind: KindIndexSignature, Index: str, Child: never}, false},
	} {
		if got := MockDrops(row.member, resolve); got != row.want {
			t.Errorf("%s: drops = %v, want %v", name, got, row.want)
		}
	}
}

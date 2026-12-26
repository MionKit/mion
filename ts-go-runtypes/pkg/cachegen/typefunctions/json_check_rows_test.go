package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// jsonCheckColumns: the three yes/no walks the JSON families share, asked from a walker's context.
var jsonCheckColumns = []struct {
	name string
	ask  func(*reflection.RunType, *EmitContext) bool
}{
	{"isJsonCompatible", isJsonCompatible},
	{"isExtraProof", isExtraProof},
	{"acceptsNull", acceptsNull},
}

// jsonCheckAnswers asks every column over a kindRoot fixture whose busy object is swapped for a plain string, so a
// container's row shows its own arm, not the busy object's Date.
func jsonCheckAnswers(t *testing.T, nodes []*reflection.RunType) []bool {
	for i, node := range nodes {
		if node.ID == "busy" {
			nodes[i] = &reflection.RunType{ID: "busy", Kind: reflection.KindString}
		}
	}
	root, ctx := nodes[len(nodes)-1], jsonCompatCtx(t, nodes)
	var answers []bool
	for _, column := range jsonCheckColumns {
		answers = append(answers, column.ask(root, ctx))
	}
	return answers
}

// jsonCheckRows: one row per kind, the answers of isJsonCompatible, isExtraProof and acceptsNull, in that order.
var jsonCheckRows = map[reflection.ReflectionKind][]bool{
	reflection.KindNever:   {false, false, false},
	reflection.KindAny:     {true, false, true},
	reflection.KindUnknown: {true, false, true},
	// undefined: JSON drops it, so it does not read back.
	reflection.KindVoid: {false, false, false},
	// An object can carry extra keys a share would leak: never extra-proof.
	reflection.KindObject:            {true, false, false},
	reflection.KindString:            {true, true, false},
	reflection.KindNumber:            {true, true, false},
	reflection.KindBoolean:           {true, true, false},
	reflection.KindSymbol:            {false, false, false},
	reflection.KindBigInt:            {false, false, false},
	reflection.KindNull:              {true, true, true},
	reflection.KindUndefined:         {false, false, false},
	reflection.KindRegexp:            {false, false, false},
	reflection.KindLiteral:           {true, true, false},
	reflection.KindTemplateLiteral:   {true, true, false},
	reflection.KindProperty:          {true, false, false},
	reflection.KindMethod:            {false, false, false},
	reflection.KindFunction:          {false, false, false},
	reflection.KindParameter:         {false, false, false},
	reflection.KindPromise:           {false, false, false},
	reflection.KindClass:             {true, false, false},
	reflection.KindTypeParameter:     {false, false, false}, // never built
	reflection.KindEnum:              {true, true, false},
	reflection.KindUnion:             {true, true, true},
	reflection.KindIntersection:      {true, false, false}, // never built
	reflection.KindArray:             {true, true, false},
	reflection.KindTuple:             {true, true, false},
	reflection.KindTupleMember:       {true, true, false},
	reflection.KindEnumMember:        {false, false, false}, // never built
	reflection.KindRest:              {false, false, false}, // never built
	reflection.KindObjectLiteral:     {true, false, false},
	reflection.KindIndexSignature:    {true, false, false},
	reflection.KindPropertySignature: {true, false, false},
	reflection.KindMethodSignature:   {false, false, false},
	reflection.KindInfer:             {false, false, false}, // never built
	reflection.KindCallSignature:     {false, false, false},
}

// TestJsonChecks_EveryKindHasARow pins the shared JSON checks for every kind.
func TestJsonChecks_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := jsonCheckRows[kind]
		if !ok || kindRoot[kind] == nil || len(want) != len(jsonCheckColumns) {
			t.Errorf("kind %d has no row of %d answers in jsonCheckRows or no root in kindRoot", kind, len(jsonCheckColumns))
			continue
		}
		answers := jsonCheckAnswers(t, kindRoot[kind]())
		for i, column := range jsonCheckColumns {
			if answers[i] != want[i] {
				t.Errorf("kind %d [%s]: %v, want %v", kind, column.name, answers[i], want[i])
			}
		}
	}
}

// jsonStringifyLeaks decides which dropped keys the mutate encoder deletes: one row per non-data class, and unions.
func TestJsonStringifyLeaks_EachNonDataClass(t *testing.T) {
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	sym := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	re := &reflection.RunType{ID: "re", Kind: reflection.KindRegexp}
	refTable := map[string]*reflection.RunType{"fn": fn, "sym": sym, "re": re}
	resolve := func(ref *reflection.RunType) *reflection.RunType { return refTable[ref.ID] }
	union := func(members ...string) *reflection.RunType {
		node := &reflection.RunType{ID: "u", Kind: reflection.KindUnion}
		for _, member := range members {
			node.Children = append(node.Children, makeRef(member))
		}
		return node
	}
	rows := []struct {
		name  string
		value *reflection.RunType
		leaks bool
	}{
		{"function: JSON.stringify omits it", fn, false},
		{"symbol: omitted", sym, false},
		{"never: no value to write", &reflection.RunType{ID: "nv", Kind: reflection.KindNever}, false},
		{"opaque (RegExp): written as {}", re, true},
		{"union of omitted members", union("fn", "sym"), false},
		{"union with one written member", union("fn", "re"), true},
		{"nil", nil, false},
	}
	for _, row := range rows {
		if got := jsonStringifyLeaks(row.value, resolve); got != row.leaks {
			t.Errorf("%s: leaks %v, want %v", row.name, got, row.leaks)
		}
	}
}

package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var uniqueAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"uniqueItems": true}}

func uniqueItemDump(collection *reflection.RunType, nodes ...*reflection.RunType) protocol.Dump {
	return protocol.Dump{RunTypes: append(nodes, collection)}
}

func itemObjectNodes() []*reflection.RunType {
	return []*reflection.RunType{
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "str", Kind: reflection.KindString},
		{ID: "pid", Kind: reflection.KindPropertySignature, Name: "id", IsSafeName: true, Child: makeRef("num")},
		{ID: "pnote", Kind: reflection.KindPropertySignature, Name: "note", IsSafeName: true, Optional: true, Child: makeRef("str")},
		{ID: "item", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pid"), makeRef("pnote")}},
	}
}

func renderUnique(t *testing.T, family string, scriptc bool, dump protocol.Dump) string {
	t.Helper()
	opts := RenderOpts{EmitMode: constants.EmitTS, Scriptc: scriptc}
	return joinEntries(t, FamilyByKey(family).Collect(dump, opts, []ExtraRoot{{ID: "root"}}))
}

// TestTypedUniqueItems_ArrayOfObjects: under scriptc the check keys each item by its declared fields, typed.
func TestTypedUniqueItems_ArrayOfObjects(t *testing.T) {
	dump := uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}, itemObjectNodes()...)
	for _, family := range []string{"validate", "validationErrors"} {
		rendered := renderUnique(t, family, true, dump)
		want := "new Set(v.map((uk0: T_item) => '{' + String(uk0.id) + ',' + (uk0.note === undefined ? '' : '+' + JSON.stringify(uk0.note)) + '}')).size === v.length"
		if !strings.Contains(rendered, want) {
			t.Errorf("%s: want the typed key check %q in:\n%s", family, want, rendered)
		}
		if strings.Contains(rendered, purefnids.UniqueArrayItems) {
			t.Errorf("%s: the typed check needs no unique pure fn:\n%s", family, rendered)
		}
	}
}

// TestTypedUniqueItems_NodeKeepsThePureFn: off scriptc the output is unchanged.
func TestTypedUniqueItems_NodeKeepsThePureFn(t *testing.T) {
	dump := uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}, itemObjectNodes()...)
	rendered := renderUnique(t, "validate", false, dump)
	if strings.Contains(rendered, "new Set(") || !strings.Contains(rendered, purefnids.UniqueArrayItems) {
		t.Errorf("off scriptc uniqueItems must call the pure fn:\n%s", rendered)
	}
}

// TestTypedUniqueItems_AtomicItems: primitives key a Set directly; a Set or Map of primitives is unique by construction.
func TestTypedUniqueItems_AtomicItems(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	setAnnotation := &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}}
	mapAnnotation := &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"uniqueItems": true}}
	for _, tc := range []struct {
		name string
		dump protocol.Dump
		want string
	}{
		{"array", uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("str"), FormatAnnotation: uniqueAnnotation}, str),
			"(new Set(v).size === v.length)"},
		{"set", uniqueItemDump(setOf("str", setAnnotation), str), "(true)"},
		{"map", uniqueItemDump(mapOf("str", "str", mapAnnotation), str), "(true)"},
	} {
		if rendered := renderUnique(t, "validate", true, tc.dump); !strings.Contains(rendered, tc.want) {
			t.Errorf("%s: want %q in:\n%s", tc.name, tc.want, rendered)
		}
	}
}

// TestTypedUniqueItems_SetAndMapOfObjects: object members and object-keyed pairs are keyed through Array.from, typed.
func TestTypedUniqueItems_SetAndMapOfObjects(t *testing.T) {
	setAnnotation := &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}}
	mapAnnotation := &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"uniqueItems": true}}
	set := renderUnique(t, "validate", true, uniqueItemDump(setOf("item", setAnnotation), itemObjectNodes()...))
	if want := "new Set(Array.from(v, (uk0: T_item) => '{' + String(uk0.id)"; !strings.Contains(set, want) || !strings.Contains(set, ".size === v.size") {
		t.Errorf("set: want %q in:\n%s", want, set)
	}
	pairs := renderUnique(t, "validate", true, uniqueItemDump(mapOf("item", "num", mapAnnotation), itemObjectNodes()...))
	if want := "new Set(Array.from(v, ([uk0, uv0]: [T_item, T_num]) => '{' + String(uk0.id)"; !strings.Contains(pairs, want) || !strings.Contains(pairs, "+ '|' + String(uv0)") {
		t.Errorf("map: want %q in:\n%s", want, pairs)
	}
}

// TestTypedUniqueItems_UnkeyableItemKeepsThePureFn: an item the key walk refuses runs the shared pure fn.
func TestTypedUniqueItems_UnkeyableItemKeepsThePureFn(t *testing.T) {
	unknownItem := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
	rendered := renderUnique(t, "validate", true, uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("unk"), FormatAnnotation: uniqueAnnotation}, unknownItem))
	if strings.Contains(rendered, "new Set(") || !strings.Contains(rendered, purefnids.UniqueArrayItems) {
		t.Errorf("an unknown item must keep the pure fn:\n%s", rendered)
	}
}

func setOf(memberID string, annotation *reflection.FormatAnnotation) *reflection.RunType {
	return &reflection.RunType{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, FormatAnnotation: annotation,
		Arguments: []*reflection.RunType{{ID: "setItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: makeRef(memberID)}}}
}

func mapOf(keyID, valueID string, annotation *reflection.FormatAnnotation) *reflection.RunType {
	return &reflection.RunType{ID: "root", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, FormatAnnotation: annotation,
		Arguments: []*reflection.RunType{
			{ID: "mapKey", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: makeRef(keyID)},
			{ID: "mapValue", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: makeRef(valueID)}}}
}

// TestUniqueKeyGen_KeysOrRefusesEachKind: every kind either keys, keys as a constant, or keeps the pure fn.
func TestUniqueKeyGen_KeysOrRefusesEachKind(t *testing.T) {
	str := func() *reflection.RunType { return &reflection.RunType{ID: "str", Kind: reflection.KindString} }
	object := func(memberKind reflection.ReflectionKind) func() *reflection.RunType {
		return func() *reflection.RunType {
			member := &reflection.RunType{ID: "member", Kind: memberKind, Name: "value", IsSafeName: true, Child: str()}
			return &reflection.RunType{ID: "object", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{member}}
		}
	}
	const keys, constant, refused = "keys", "constant", "refused"
	rows := map[reflection.ReflectionKind]struct {
		want  string
		build func() *reflection.RunType
	}{
		reflection.KindString: {keys, nil}, reflection.KindNumber: {keys, nil}, reflection.KindBoolean: {keys, nil},
		reflection.KindBigInt:          {keys, nil},
		reflection.KindTemplateLiteral: {keys, nil},
		reflection.KindLiteral:         {constant, nil}, reflection.KindNull: {constant, nil}, reflection.KindUndefined: {constant, nil},
		reflection.KindVoid: {constant, nil},
		reflection.KindEnum: {keys, nil},
		reflection.KindUnion: {keys, func() *reflection.RunType {
			return &reflection.RunType{ID: "union", Kind: reflection.KindUnion, Children: []*reflection.RunType{str(), {ID: "num", Kind: reflection.KindNumber}}}
		}},
		reflection.KindArray: {keys, func() *reflection.RunType {
			return &reflection.RunType{ID: "array", Kind: reflection.KindArray, Child: str()}
		}},
		reflection.KindTuple: {keys, func() *reflection.RunType {
			return &reflection.RunType{ID: "tuple", Kind: reflection.KindTuple, Children: []*reflection.RunType{{ID: "slot", Kind: reflection.KindTupleMember, Child: str()}}}
		}},
		reflection.KindTupleMember:       {keys, nil},
		reflection.KindObjectLiteral:     {keys, object(reflection.KindPropertySignature)},
		reflection.KindProperty:          {keys, object(reflection.KindProperty)},
		reflection.KindPropertySignature: {keys, object(reflection.KindPropertySignature)},
		reflection.KindMethod:            {constant, object(reflection.KindMethod)},
		reflection.KindMethodSignature:   {constant, object(reflection.KindMethodSignature)},
		reflection.KindCallSignature:     {constant, object(reflection.KindCallSignature)},
		reflection.KindFunction:          {constant, object(reflection.KindFunction)},
		reflection.KindIndexSignature: {refused, func() *reflection.RunType {
			return &reflection.RunType{ID: "indexed", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
				{ID: "index", Kind: reflection.KindIndexSignature, Index: str(), Child: str()}}}
		}},
		reflection.KindClass: {keys, func() *reflection.RunType {
			return &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
		}},
		reflection.KindNever: {refused, nil}, reflection.KindAny: {refused, nil}, reflection.KindUnknown: {refused, nil},
		reflection.KindObject: {refused, nil}, reflection.KindSymbol: {refused, nil}, reflection.KindRegexp: {refused, nil},
		reflection.KindParameter: {refused, nil}, reflection.KindPromise: {refused, nil}, reflection.KindTypeParameter: {refused, nil},
		reflection.KindIntersection: {refused, nil}, reflection.KindEnumMember: {refused, nil}, reflection.KindRest: {refused, nil},
		reflection.KindInfer: {refused, nil},
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row: say whether the unique key keys it, keys it as a constant, or keeps the pure fn", kind)
			continue
		}
		if kind == reflection.KindTupleMember {
			row.build = rows[reflection.KindTuple].build
		}
		build := row.build
		if build == nil {
			build = func() *reflection.RunType { return &reflection.RunType{ID: "bare", Kind: kind} }
		}
		walker := &Walker{RefTable: map[string]*reflection.RunType{}, localVarCounters: map[string]int{}}
		key, ok := newUniqueKeyGen(&EmitContext{walker: walker}).key(build(), "x")
		got := keys
		switch {
		case !ok:
			got = refused
		case key == "":
			got = constant
		}
		if got != row.want {
			t.Errorf("kind %d: want %s, got %s (%q)", kind, row.want, got, key)
		}
	}
}

// TestTypedInput_DateInArrayAssertsTheElement: scriptc 0.5.1 cannot lower `v[i].getTime()` on a Date[] element (SC2020),
// while `v[i]!.getTime()` compiles, so typed validators assert the indexed element.
func TestTypedInput_DateInArrayAssertsTheElement(t *testing.T) {
	options := []string{constants.TypedInputOption}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "root", Kind: reflection.KindArray, Child: makeRef("date")},
	}}
	for _, family := range []string{"validate", "validationErrors"} {
		root := ExtraRoot{ID: "root", VariantSuffix: constants.ValidateVariantSuffix(options), Options: options}
		rendered := joinEntries(t, FamilyByKey(family).Collect(dump, RenderOpts{EmitMode: constants.EmitTS, Scriptc: true}, []ExtraRoot{root}))
		if !strings.Contains(rendered, "isNaN(v[i0]!.getTime())") {
			t.Errorf("%s: want the asserted element `v[i0]!.getTime()` in:\n%s", family, rendered)
		}
	}
}

// TestUniqueKeyGen_SetAndMapKeyTheirEntries: a Set or Map inside an item keys its entries in order, as its JSON does.
func TestUniqueKeyGen_SetAndMapKeyTheirEntries(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	tags := setOf("str", nil)
	tags.ID = "tags"
	counts := mapOf("str", "num", nil)
	counts.ID = "counts"
	walker := &Walker{RefTable: map[string]*reflection.RunType{"str": str, "num": num}, localVarCounters: map[string]int{}, Typed: true}
	gen := newUniqueKeyGen(&EmitContext{walker: walker})
	for _, tc := range []struct {
		rt   *reflection.RunType
		want string
	}{
		{tags, "'[' + Array.from(x, (uk0: T_str) => JSON.stringify(uk0)).join(',') + ']'"},
		{counts, "'[' + Array.from(x, ([uk1, uv0]: [T_str, T_num]) => '[' + JSON.stringify(uk1) + ',' + String(uv0) + ']').join(',') + ']'"},
	} {
		key, ok := gen.key(tc.rt, "x")
		if !ok || TsText(key) != tc.want {
			t.Errorf("%s: want %q, got %q (ok %v)", tc.rt.ID, tc.want, TsText(key), ok)
		}
	}
}

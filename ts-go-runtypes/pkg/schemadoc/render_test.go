package schemadoc

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The renderer-ONLY behaviors: everything the convert printer refuses but the
// document renderer must degrade or spell on its own ($defs cycles, structural
// classes, enum value lists, method drops, warnings). The shared-subset
// spellings are pinned against the printer by the parity tests in
// pkg/convert (corpus + seeded fuzz leg), not here.

func derefOver(nodes map[string]*reflection.RunType) func(*reflection.RunType) *reflection.RunType {
	return func(node *reflection.RunType) *reflection.RunType {
		if resolved, ok := nodes[node.ID]; ok {
			return resolved
		}
		return nil
	}
}

func property(name string, optional bool, child *reflection.RunType) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindProperty, Name: name, IsSafeName: true, Optional: optional, Child: child}
}

func TestRender_RootCycleClosesWithRootRef(t *testing.T) {
	root := &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: "rootA"}
	root.Children = []*reflection.RunType{
		property("value", false, &reflection.RunType{Kind: reflection.KindString}),
		property("next", true, &reflection.RunType{Kind: reflection.KindRef, ID: "rootA"}),
	}
	doc := renderDoc(root, derefOver(map[string]*reflection.RunType{"rootA": root}))
	expected := "{type:'object',properties:{value:{type:'string'},next:{$ref:'#'}},required:['value']}"
	if doc.Source != expected {
		t.Errorf("root cycle document mismatch:\n--- got ---\n%s\n--- want ---\n%s", doc.Source, expected)
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", doc.Warnings)
	}
}

func TestRender_NestedCycleRidesDefs(t *testing.T) {
	nested := &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: "nodeB"}
	nested.Children = []*reflection.RunType{
		property("back", true, &reflection.RunType{Kind: reflection.KindRef, ID: "nodeB"}),
	}
	root := &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: "rootA", Children: []*reflection.RunType{
		property("child", false, &reflection.RunType{Kind: reflection.KindRef, ID: "nodeB"}),
	}}
	doc := renderDoc(root, derefOver(map[string]*reflection.RunType{"rootA": root, "nodeB": nested}))
	expected := "{type:'object',properties:{child:{type:'object',properties:{back:{$ref:'#/$defs/nodeB'}}}}," +
		"required:['child'],$defs:{'nodeB':{type:'object',properties:{back:{$ref:'#/$defs/nodeB'}}}}}"
	if doc.Source != expected {
		t.Errorf("nested cycle document mismatch:\n--- got ---\n%s\n--- want ---\n%s", doc.Source, expected)
	}
}

// chainedNodes is <depth> objects that each hold the one below twice, over a leaf with the given number of properties.
func chainedNodes(depth int, leafProperties int) (*reflection.RunType, map[string]*reflection.RunType) {
	leaf := &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: "node0"}
	for index := range leafProperties {
		leaf.Children = append(leaf.Children, property(fmt.Sprintf("field%d", index), false, &reflection.RunType{Kind: reflection.KindString}))
	}
	nodes := map[string]*reflection.RunType{leaf.ID: leaf}
	last := leaf
	for level := 1; level <= depth; level++ {
		below := &reflection.RunType{Kind: reflection.KindRef, ID: last.ID}
		last = &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: fmt.Sprintf("node%d", level), Children: []*reflection.RunType{
			property("a", false, below), property("b", false, below),
		}}
		nodes[last.ID] = last
	}
	return last, nodes
}

// An object is 1 node and each leaf field 1 more, so 32 fields are the first size over the limit of 32.
func TestRender_LargeRepeatedTypeRidesDefs(t *testing.T) {
	root, nodes := chainedNodes(1, 32)
	doc := renderDoc(root, derefOver(nodes))
	if want := "{type:'object',properties:{a:{$ref:'#/$defs/node0'},b:{$ref:'#/$defs/node0'}},required:['a','b'],$defs:{'node0':{"; !strings.HasPrefix(doc.Source, want) {
		t.Errorf("every use of a large repeated type must be a $ref, got:\n%s", doc.Source)
	}
	if count := strings.Count(doc.Source, "field31:"); count != 1 {
		t.Errorf("the large type must be written once, got %d", count)
	}
}

func TestRender_SmallRepeatedTypeAndLargeSingleTypeStayInPlace(t *testing.T) {
	small, smallNodes := chainedNodes(1, 31)
	large, largeNodes := chainedNodes(1, 40)
	large.Children = large.Children[:1]
	for _, doc := range []Document{renderDoc(small, derefOver(smallNodes)), renderDoc(large, derefOver(largeNodes))} {
		if strings.Contains(doc.Source, "$ref") || strings.Contains(doc.Source, "$defs") {
			t.Errorf("want no $ref, got:\n%s", doc.Source)
		}
	}
}

// One leaf cannot double, however long its text.
func TestRender_LongRepeatedLeafStaysInPlace(t *testing.T) {
	leaf := &reflection.RunType{Kind: reflection.KindEnum, ID: "leaf"}
	for index := range 500 {
		leaf.Values = append(leaf.Values, float64(index))
	}
	root := &reflection.RunType{Kind: reflection.KindObjectLiteral, ID: "root", Children: []*reflection.RunType{
		property("a", false, leaf), property("b", false, leaf),
	}}
	if doc := renderDoc(root, derefOver(nil)); strings.Contains(doc.Source, "$ref") {
		t.Errorf("want no $ref, got:\n%s", doc.Source)
	}
}

func TestRender_RepeatedTypeAtEveryLevelStaysSmall(t *testing.T) {
	root, nodes := chainedNodes(40, 2)
	if size := len(renderDoc(root, derefOver(nodes)).Source); size > 20_000 {
		t.Errorf("40 levels of 2 uses each must not double per level, got %d characters", size)
	}
}

func TestRender_UserClassRendersStructurally(t *testing.T) {
	class := &reflection.RunType{Kind: reflection.KindClass, ID: "classC", TypeName: "Invoice"}
	class.Children = []*reflection.RunType{
		property("id", false, &reflection.RunType{Kind: reflection.KindString}),
		{Kind: reflection.KindMethod, Name: "total", IsSafeName: true}, // not data — drops
	}
	doc := renderDoc(class, derefOver(map[string]*reflection.RunType{"classC": class}))
	expected := "{type:'object',properties:{id:{type:'string'}},required:['id']}"
	if doc.Source != expected {
		t.Errorf("class document mismatch:\n--- got ---\n%s\n--- want ---\n%s", doc.Source, expected)
	}
}

func TestRender_EnumSpellsItsValueList(t *testing.T) {
	enum := &reflection.RunType{Kind: reflection.KindEnum, Values: []any{int64(2), float64(1.5), "green"}}
	doc := renderDoc(enum, nil)
	expected := "{enum:['green',1.5,2]}"
	if doc.Source != expected {
		t.Errorf("enum document mismatch:\n--- got ---\n%s\n--- want ---\n%s", doc.Source, expected)
	}
}

func TestRender_UnknownFormatKeepsItsBaseType(t *testing.T) {
	node := &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "mysteryFormat"}}
	doc := renderDoc(node, nil)
	if doc.Source != "{type:'string'}" {
		t.Errorf("expected the base type, got %s", doc.Source)
	}
	if len(doc.Warnings) != 1 || !strings.Contains(doc.Warnings[0].Rule, "mysteryFormat") {
		t.Errorf("expected one warning naming the format, got %v", doc.Warnings)
	}
}

func TestRender_SymbolKeyedMembersDrop(t *testing.T) {
	root := &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		property("kept", false, &reflection.RunType{Kind: reflection.KindBoolean}),
		property("@@secret", false, &reflection.RunType{Kind: reflection.KindString}),
	}}
	doc := renderDoc(root, nil)
	expected := "{type:'object',properties:{kept:{type:'boolean'}},required:['kept']}"
	if doc.Source != expected {
		t.Errorf("symbol-key document mismatch:\n--- got ---\n%s\n--- want ---\n%s", doc.Source, expected)
	}
}

// TestRender_BoundedCollectionsCarryTheCollectionKeywords — a formattedSet /
// formattedMap brand lands on the OUTER array under the standard names; a
// Set's own `uniqueItems: true` is printed once, while a Map's rides its params
// (its pairs are what must not repeat) and `contains` prints its child schema.
func TestRender_BoundedCollectionsCarryTheCollectionKeywords(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	setItem := &reflection.RunType{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: str}
	set := &reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set",
		Arguments:        []*reflection.RunType{setItem},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"maxItems": 3.0, "uniqueItems": true}}}
	doc := renderDoc(set, derefOver(map[string]*reflection.RunType{"set": set, "si": setItem}))
	if !strings.Contains(doc.Source, "{type:'array',items:{type:'string'},uniqueItems:true,jsType:'Set',maxItems:3}") {
		t.Errorf("bounded Set: expected the bound after jsType, once, got:\n%s", doc.Source)
	}

	mapKey := &reflection.RunType{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: str}
	mapValue := &reflection.RunType{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: num}
	mapNode := &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map",
		Arguments:        []*reflection.RunType{mapKey, mapValue},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"minItems": 1.0, "maxItems": 2.0}}}
	doc = renderDoc(mapNode, derefOver(map[string]*reflection.RunType{"map": mapNode, "mk": mapKey, "mv": mapValue}))
	if !strings.Contains(doc.Source, "jsType:'Map',maxItems:2,minItems:1}") {
		t.Errorf("bounded Map: expected both bounds after jsType, got:\n%s", doc.Source)
	}

	// The whole collection bag on a Map: `uniqueItems` over its pairs plus a
	// `contains` tuple child, both on the outer array.
	anySlot := &reflection.RunType{ID: "m0", Kind: reflection.KindTupleMember,
		Child: &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}}
	numSlot := &reflection.RunType{ID: "m1", Kind: reflection.KindTupleMember, Child: num}
	pair := &reflection.RunType{ID: "pair", Kind: reflection.KindTuple,
		Children: []*reflection.RunType{anySlot, numSlot}}
	richMap := &reflection.RunType{ID: "rmap", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map",
		Arguments:        []*reflection.RunType{mapKey, mapValue},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"uniqueItems": true}},
		SchemaChecks:     reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: pair, Min: 1, Max: -1}}}}
	doc = renderDoc(richMap, derefOver(map[string]*reflection.RunType{"rmap": richMap, "mk": mapKey, "mv": mapValue, "pair": pair, "m0": anySlot, "m1": numSlot, "num": num}))
	if !strings.Contains(doc.Source, "jsType:'Map',uniqueItems:true,contains:{type:'array',prefixItems:[{},{type:'number'}]") {
		t.Errorf("Map with the whole bag: expected uniqueItems and the contains pair, got:\n%s", doc.Source)
	}
}

// fixedTuples: every slot in prefixItems; tsTuple keeps what a reader needs to rebuild the TypeScript tuple.
func TestRender_TupleIsItsFixedLengthWire(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber}
	str := &reflection.RunType{Kind: reflection.KindString}
	date := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	slot := func(name string, child *reflection.RunType, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Name: name, Child: child, Optional: optional, Flags: flags}
	}
	markers := WireHooks{FixedTuples: true, AbsentMarker: func(child *reflection.RunType) string {
		if child.Kind == reflection.KindNumber {
			return "null"
		}
		return "0"
	}}
	cases := []struct {
		name    string
		members []*reflection.RunType
		want    string
	}{
		{"labeled optional then rest", []*reflection.RunType{slot("a", num, false), slot("b", str, true), slot("c", date, false, "rest")},
			"{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'string'},{const:0}]},{type:'array',items:{type:'string',format:'date-time',jsType:'Date'}}],minItems:3,items:false,tsLabels:['a','b','c'],tsTuple:{optional:[1],rest:2}}"},
		{"number slot marker", []*reflection.RunType{slot("", str, false), slot("", num, true)},
			"{type:'array',prefixItems:[{type:'string'},{anyOf:[{type:'number'},{const:null}]}],minItems:2,items:false,tsTuple:{optional:[1]}}"},
	}
	for _, tc := range cases {
		doc := RenderDocumentWire(&reflection.RunType{Kind: reflection.KindTuple, Children: tc.members}, derefOver(nil), markers)
		if doc.Source != tc.want {
			t.Errorf("%s:\n--- got ---\n%s\n--- want ---\n%s", tc.name, doc.Source, tc.want)
		}
	}
}

// fixedTuples: optional and rest params render like a tuple; only a defaulted param degrades.
func TestRender_FunctionParamsAreATuple(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber}
	str := &reflection.RunType{Kind: reflection.KindString}
	// a rest parameter's child is the whole array, unlike a rest tuple member's
	fn := &reflection.RunType{Kind: reflection.KindFunction, Return: num, Parameters: []*reflection.RunType{
		{Kind: reflection.KindParameter, Name: "id", Child: num},
		{Kind: reflection.KindParameter, Name: "note", Child: str, Optional: true},
		{Kind: reflection.KindParameter, Name: "tags", Child: &reflection.RunType{Kind: reflection.KindArray, Child: str}, Flags: []string{"rest"}},
	}}
	doc := RenderDocumentWire(fn, derefOver(nil), WireHooks{FixedTuples: true, AbsentMarker: func(*reflection.RunType) string { return "0" }})
	want := "{tsFunction:{params:{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'string'},{const:0}]},{type:'array',items:{type:'string'}}],minItems:3,items:false,tsLabels:['id','note','tags'],tsTuple:{optional:[1],rest:2}},return:{type:'number'}}}"
	if doc.Source != want {
		t.Errorf("--- got ---\n%s\n--- want ---\n%s", doc.Source, want)
	}
	if len(doc.Warnings) != 1 {
		t.Errorf("unexpected warnings: %v", doc.Warnings)
	}
}

// Without fixedTuples the rest item is `items`, and a function with an optional or rest param has no spelling.
func TestRender_ShortTuple(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber}
	str := &reflection.RunType{Kind: reflection.KindString}
	slot := func(name string, child *reflection.RunType, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Name: name, Child: child, Optional: optional, Flags: flags}
	}
	tuple := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot("a", num, false), slot("b", str, true), slot("c", num, false, "rest")}}
	want := "{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'string'},{const:null}]}],minItems:1,items:{type:'number'},tsLabels:['a','b','c']}"
	if doc := renderDoc(tuple, derefOver(nil)); doc.Source != want {
		t.Errorf("--- got ---\n%s\n--- want ---\n%s", doc.Source, want)
	}
	fn := &reflection.RunType{Kind: reflection.KindFunction, Return: num, Parameters: []*reflection.RunType{
		{Kind: reflection.KindParameter, Name: "note", Child: str, Optional: true},
	}}
	if doc := renderDoc(fn, derefOver(nil)); doc.Source != "{}" || len(doc.Warnings) != 1 {
		t.Errorf("an optional param degrades with a warning, got %s %v", doc.Source, doc.Warnings)
	}
}

// renderDoc renders with natural unions and the short tuple.
func renderDoc(root *reflection.RunType, deref func(*reflection.RunType) *reflection.RunType) Document {
	return RenderDocumentWire(root, deref, WireHooks{})
}

func TestRender_ObjectAndTupleKeepTheirParams(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber}
	str := &reflection.RunType{Kind: reflection.KindString}
	slot := func(child *reflection.RunType, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Child: child, Optional: optional}
	}
	params := func(name string, values map[string]any) *reflection.FormatAnnotation {
		return &reflection.FormatAnnotation{Name: name, Params: values}
	}
	bareObject := &reflection.RunType{Kind: reflection.KindObject, FormatAnnotation: params("formattedObject", map[string]any{"minProperties": float64(2)})}
	bareObject.PropNames = []*reflection.RunType{str}
	pair := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot(num, false), slot(num, false)},
		FormatAnnotation: params("formattedArray", map[string]any{"uniqueItems": true, "minItems": float64(1)})}
	loose := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot(num, false), slot(num, true)},
		FormatAnnotation: params("formattedArray", map[string]any{"uniqueItems": true, "minItems": float64(2)})}
	looseKeys := &reflection.RunType{Kind: reflection.KindTuple, Children: loose.Children,
		FormatAnnotation: params("formattedObject", map[string]any{"minProperties": float64(2)})}
	for _, tc := range []struct {
		name        string
		node        *reflection.RunType
		fixedTuples bool
		want        string
		warnings    int
	}{
		{"bare object", bareObject, true, "{type:['object','array'],jsType:'object',minItems:2,minProperties:2,propertyNames:{type:'string'}}", 1},
		{"fixed tuple", pair, true, "{type:'array',prefixItems:[{type:'number'},{type:'number'}],minItems:2,items:false,uniqueItems:true}", 0},
		{"padded tuple", loose, true, "{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'number'},{const:null}]}],minItems:2,items:false,tsTuple:{optional:[1]}}", 2},
		{"padded tuple with a key count", looseKeys, true, "{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'number'},{const:null}]}],minItems:2,items:false,tsTuple:{optional:[1]}}", 1},
		{"short tuple", loose, false, "{type:'array',prefixItems:[{type:'number'},{anyOf:[{type:'number'},{const:null}]}],minItems:2,items:false,uniqueItems:true}", 0},
	} {
		doc := RenderDocumentWire(tc.node, derefOver(nil), WireHooks{FixedTuples: tc.fixedTuples, AbsentMarker: func(*reflection.RunType) string { return "null" }})
		if doc.Source != tc.want || len(doc.Warnings) != tc.warnings {
			t.Errorf("%s:\n--- got ---\n%s\n--- want ---\n%s\nwarnings: %v", tc.name, doc.Source, tc.want, doc.Warnings)
		}
	}
}

type docCase struct {
	name string
	node *reflection.RunType
	want string
}

// expectQuietDocs also fails on any warning.
func expectQuietDocs(t *testing.T, cases []docCase) {
	t.Helper()
	for _, tc := range cases {
		if doc := renderDoc(tc.node, nil); doc.Source != tc.want || len(doc.Warnings) != 0 {
			t.Errorf("%s:\n--- got ---\n%s\n--- want ---\n%s\nwarnings: %v", tc.name, doc.Source, tc.want, doc.Warnings)
		}
	}
}

// objectNode is an object literal with a formattedObject bag, nil for none.
func objectNode(params map[string]any, members ...*reflection.RunType) *reflection.RunType {
	node := &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: members}
	if params != nil {
		node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject", Params: params}
	}
	return node
}

func indexSignature(key, value *reflection.RunType) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: value}
}

func templateNode(kind reflection.ReflectionKind, texts ...any) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts": texts, "placeholders": []any{map[string]any{"kind": int(kind)}},
	}}}
}

func TestRender_AFormatKeepsTheTemplateOrLiteralItIsJoinedTo(t *testing.T) {
	joined := func(node reflection.RunType, format string, params map[string]any) *reflection.RunType {
		node.FormatAnnotation = &reflection.FormatAnnotation{Name: format, Params: params}
		return &node
	}
	short, num := map[string]any{"maxLength": 6.0}, &reflection.RunType{Kind: reflection.KindNumber}
	const template = `pattern:'^id-[\\s\\S]*$',tsTemplate:{texts:['id-',''],placeholders:[{type:'string'}]}`
	const shortText = "{type:'string',maxLength:6,rtFormat:'stringFormat',rtFormatParams:{maxLength:6}"
	id := templateNode(reflection.KindString, "id-", "")
	expectQuietDocs(t, []docCase{
		{"template", joined(*id, "stringFormat", short), shortText + "," + template + "}"},
		{"template beside a pattern", joined(*id, "stringFormat", map[string]any{"pattern": map[string]any{"source": "a$", "flags": ""}}),
			"{type:'string',pattern:'a$',rtFormat:'stringFormat',rtFormatParams:{pattern:{flags:'',source:'a$'}},allOf:[{" + template + "}]}"},
		{"string literal", joined(reflection.RunType{Kind: reflection.KindLiteral, Literal: "abc"}, "stringFormat", short), shortText + ",const:'abc'}"},
		{"bigint literal", joined(reflection.RunType{Kind: reflection.KindLiteral, Literal: "5n", Flags: []string{"bigint"}}, "bigintFormat", nil), "{type:'string',pattern:'^-?[0-9]+$',rtFormat:'bigintFormat',const:'5'}"},
	})
	record := RenderDocumentWire(objectNode(nil, indexSignature(joined(*id, "stringFormat", short), num)), nil, WireHooks{}).Source
	if want := "{key:" + shortText + "},value:{type:'number'}}"; !strings.Contains(record, want) {
		t.Errorf("a record key keeps only its format, want %s in %s", want, record)
	}
}

func TestRender_IndexKeysCloseTheObject(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber, ID: "num"}
	str := &reflection.RunType{Kind: reflection.KindString, ID: "str"}
	flag := &reflection.RunType{Kind: reflection.KindBoolean, ID: "bool"}
	symbol := &reflection.RunType{Kind: reflection.KindSymbol}
	route := templateNode(reflection.KindString, "a", "")
	number := QuoteSingle(numberKeyPattern)
	email := &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "email", Params: map[string]any{"maxLength": 9.0}}}
	emailText := "{type:'string',maxLength:9,rtFormat:'email',rtFormatParams:{maxLength:9}}"
	emails := "tsIndexes:[{key:" + emailText + ",value:{type:'number'}}]"
	patterned := objectNode(nil, indexSignature(route, num))
	patterned.PatternProps = []*reflection.PatternPropCheck{{Source: "b$", Value: flag}}
	expectQuietDocs(t, []docCase{
		{"string key", objectNode(nil, indexSignature(str, num)), "{type:'object',additionalProperties:{type:'number'}}"},
		{"number key", objectNode(nil, indexSignature(num, str)),
			"{type:'object',additionalProperties:false,tsIndexes:[{key:{type:'number'},value:{type:'string'}}],patternProperties:{" + number + ":{type:'string'}}}"},
		{"template key beside a prop", objectNode(nil, property("id", false, str), indexSignature(route, num)),
			"{type:'object',properties:{id:{type:'string'}},required:['id'],additionalProperties:false,tsIndexes:[{key:{type:'string',pattern:'^a[\\\\s\\\\S]*$',tsTemplate:{texts:['a',''],placeholders:[{type:'string'}]}},value:{type:'number'}}],patternProperties:{'^a[\\\\s\\\\S]*$':{type:'number'}}}"},
		{"number and string keys", objectNode(nil, indexSignature(num, num), indexSignature(str, flag)),
			"{type:'object',additionalProperties:{type:'boolean'},tsIndexes:[{key:{type:'number'},value:{type:'number'}},{key:{type:'string'},value:{type:'boolean'}}],patternProperties:{" + number + ":{type:'number'}}}"},
		{"number key of the string key's value", objectNode(nil, indexSignature(num, num), indexSignature(str, num)),
			"{type:'object',additionalProperties:{type:'number'},tsIndexes:[{key:{type:'number'},value:{type:'number'}},{key:{type:'string'},value:{type:'number'}}]}"},
		{"a pattern key is no index key", patterned,
			"{type:'object',additionalProperties:false,tsIndexes:[{key:{type:'string',pattern:'^a[\\\\s\\\\S]*$',tsTemplate:{texts:['a',''],placeholders:[{type:'string'}]}},value:{type:'number'}}],patternProperties:{'b$':{type:'boolean'},'(?![\\\\s\\\\S]*(?:b$))^a[\\\\s\\\\S]*$':{type:'number'}}}"},
		{"declared names a key pattern matches", objectNode(nil, property("7", false, flag), property("length", false, num), indexSignature(num, str)),
			"{type:'object',properties:{7:{type:'boolean'},length:{type:'number'}},required:['7','length'],additionalProperties:false,tsIndexes:[{key:{type:'number'},value:{type:'string'}}],patternProperties:{" + QuoteSingle("(?!(?:7)$)"+numberKeyPattern) + ":{type:'string'}}}"},
		{"the first of two signatures of one pattern", objectNode(nil, indexSignature(route, num), indexSignature(templateNode(reflection.KindNumber, "a", ""), str)),
			"{type:'object',additionalProperties:false,tsIndexes:[{key:{type:'string',pattern:'^a[\\\\s\\\\S]*$',tsTemplate:{texts:['a',''],placeholders:[{type:'string'}]}},value:{type:'number'}},{key:{type:'string',pattern:'^a[\\\\s\\\\S]*$',tsTemplate:{texts:['a',''],placeholders:[{type:'number'}]}},value:{type:'string'}}],patternProperties:{'^a[\\\\s\\\\S]*$':{type:'number'}}}"},
		{"a format on the key", objectNode(nil, indexSignature(email, num)), "{type:'object',additionalProperties:{type:'number'}," + emails + ",propertyNames:" + emailText + "}"},
		{"a format on the key beside a prop", objectNode(nil, property("id", false, num), indexSignature(email, num)),
			"{type:'object',properties:{id:{type:'number'}},required:['id'],additionalProperties:{type:'number'}," + emails + ",propertyNames:{anyOf:[" + emailText + ",{enum:['id']}]}}"},
		{"a format beside a string key of its value", objectNode(nil, indexSignature(email, num), indexSignature(str, num)),
			"{type:'object',additionalProperties:{type:'number'},tsIndexes:[{key:" + emailText + ",value:{type:'number'}},{key:{type:'string'},value:{type:'number'}}]}"},
		{"a format mion does not know", objectNode(nil, indexSignature(&reflection.RunType{Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "myKey"}}, num)), "{type:'object',additionalProperties:{type:'number'}}"},
		{"symbol key and non-data value", objectNode(nil, indexSignature(symbol, num), indexSignature(str, symbol)), "{type:'object'}"},
	})
}

func TestRender_ClosedKeysAndStackedChecks(t *testing.T) {
	num := &reflection.RunType{Kind: reflection.KindNumber}
	str := &reflection.RunType{Kind: reflection.KindString}
	patterned := func(params map[string]any) *reflection.RunType {
		node := objectNode(params, property("id", false, str))
		node.PatternProps = []*reflection.PatternPropCheck{{Source: "^x-", Value: num}}
		return node
	}
	stacked := &reflection.RunType{Kind: reflection.KindArray, Child: num, SchemaChecks: reflection.SchemaChecks{
		Contains: []*reflection.ContainsCheck{{Child: num, Min: 1, Max: -1}, {Child: str, Min: 0, Max: 2}}}}
	names := objectNode(nil)
	names.PropNames = []*reflection.RunType{str, {Kind: reflection.KindLiteral, Literal: "a"}}
	stackedPatterns := objectNode(nil)
	stackedPatterns.PatternProps = []*reflection.PatternPropCheck{{Source: "^x", Value: num}, {Source: "^y", Value: num}, {Source: "^x", Value: str}}
	const id = "{type:'object',properties:{id:{type:'string'}},required:['id']"
	expectQuietDocs(t, []docCase{
		{"declared keys", objectNode(map[string]any{"closed": []any{"id"}}, property("id", false, str)), id + ",additionalProperties:false}"},
		{"declared keys and patterns", patterned(map[string]any{"closed": []any{"id"}, "closedPatterns": []any{"^x-"}}),
			id + ",patternProperties:{'^x-':{type:'number'}},additionalProperties:false}"},
		{"other keys", objectNode(map[string]any{"closed": []any{"id", "extra"}}, property("id", false, str)), id + ",propertyNames:{enum:['id','extra']}}"},
		{"other patterns", patterned(map[string]any{"closed": []any{"id"}, "closedPatterns": []any{"^y-"}}),
			id + ",patternProperties:{'^x-':{type:'number'}},propertyNames:{anyOf:[{enum:['id']},{pattern:'^y-'}]}}"},
		{"no key at all", objectNode(map[string]any{"closed": []any{}}, property("id", true, str)), "{type:'object',properties:{id:{type:'string'}},propertyNames:false}"},
		{"closed record", objectNode(map[string]any{"closed": []any{"a"}}, indexSignature(str, num)),
			"{type:'object',additionalProperties:{type:'number'},propertyNames:{enum:['a']}}"},
		{"stacked contains", stacked, "{type:'array',items:{type:'number'},contains:{type:'number'},allOf:[{contains:{type:'string'},minContains:0,maxContains:2}]}"},
		{"stacked key patterns", stackedPatterns, "{type:'object',patternProperties:{'^x':{allOf:[{type:'number'},{type:'string'}]},'^y':{type:'number'}}}"},
		{"stacked propertyNames", names, "{type:'object',propertyNames:{allOf:[{type:'string'},{const:'a'}]}}"},
	})
}

// What the validator skips and no encoder writes checks nothing.
func TestRender_NonDataLeavesTheDocument(t *testing.T) {
	str := &reflection.RunType{Kind: reflection.KindString}
	symbol := &reflection.RunType{Kind: reflection.KindSymbol}
	regexp := &reflection.RunType{Kind: reflection.KindRegexp}
	unsafe := property("__proto__", false, str)
	static := property("count", false, str)
	static.IsStatic = true
	members := objectNode(nil, property("a", false, str), property("tag", false, symbol), property("re", false, regexp),
		property("tags", false, &reflection.RunType{Kind: reflection.KindArray, Child: symbol}),
		property("none", false, &reflection.RunType{Kind: reflection.KindNever}), unsafe, static)
	union := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{str, symbol, regexp}}
	expectQuietDocs(t, []docCase{
		{"members", members, "{type:'object',properties:{a:{type:'string'},tag:{jsType:'symbol'},re:{},tags:{},none:{not:{}}},required:['a','none']}"},
		{"union arms", union, "{type:'string'}"},
		{"never values", objectNode(nil, &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: &reflection.RunType{Kind: reflection.KindNever}}),
			"{type:'object',additionalProperties:{not:{}}}"},
	})
}

func TestRender_MetadataKeepsTheBaseKeywords(t *testing.T) {
	brand := objectNode(nil, property("brand", false, &reflection.RunType{Kind: reflection.KindLiteral, Literal: "Id"}))
	node := &reflection.RunType{Kind: reflection.KindString, TypeMeta: []*reflection.RunType{brand}}
	want := "{type:'string',tsMeta:[{type:'object',properties:{brand:{const:'Id'}},required:['brand']}]}"
	if doc := renderDoc(node, nil); doc.Source != want {
		t.Errorf("--- got ---\n%s\n--- want ---\n%s", doc.Source, want)
	}
}

func TestStandardFormatName_OnlyExactMeanings(t *testing.T) {
	pattern := func(source string) map[string]any {
		return map[string]any{"pattern": map[string]any{"source": source}}
	}
	domainParts := func(names string) map[string]any {
		return map[string]any{"names": pattern(names), "tld": pattern(presetDomainParts[1])}
	}
	cases := []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"date", nil, "date"},
		{"date", map[string]any{"format": "YYYY-MM-DD"}, "date"},
		{"date", map[string]any{"format": "MM-DD"}, ""},
		{"time", map[string]any{"format": "HH:mm:ss[.mmm]TZ"}, "time"},
		{"time", map[string]any{"format": "HH:mm:ss"}, ""},
		{"dateTime", map[string]any{"date": map[string]any{"format": "ISO"}, "splitChar": "T"}, "date-time"},
		{"dateTime", map[string]any{"time": map[string]any{"format": "HH:mm"}}, ""},
		{"dateTime", map[string]any{"splitChar": " "}, ""},
		{"url", pattern(presetFormats["uri"][0]), "uri"},
		{"url", pattern("^https:"), ""},
		{"url", nil, ""},
		{"domain", pattern(presetFormats["hostname"][0]), "hostname"},
		{"domain", pattern("^[a-z]+$"), ""},
		{"domain", domainParts("^[a-z_]+$"), ""},
		{"domain", domainParts(presetDomainParts[0]), "hostname"},
		{"domain", map[string]any{"idna": "ascii"}, "hostname"},
		{"domain", map[string]any{"idna": "unicode"}, "idn-hostname"},
		{"email", map[string]any{"emailRfc": "ascii"}, "email"},
		{"email", pattern(presetFormats["email"][0]), "email"},
		{"email", pattern("@"), ""},
		{"email", map[string]any{"domain": domainParts(presetDomainParts[0])}, "email"},
		{"email", map[string]any{"emailRfc": "unicode"}, "idn-email"},
		{"ip", map[string]any{"version": 4.0, "allowLocalHost": false}, "ipv4"},
		{"ip", map[string]any{"version": 6.0}, "ipv6"},
		{"ip", map[string]any{"version": "any"}, ""},
		{"ip", map[string]any{"version": 4.0, "allowPort": true}, ""},
		{"ip", map[string]any{"version": 4.0, "allowLocalHost": true}, ""},
		{"stringFormat", map[string]any{"isRegex": true}, "regex"},
		{"stringFormat", nil, ""},
	}
	for _, testCase := range cases {
		annotation := &reflection.FormatAnnotation{Name: testCase.name, Params: testCase.params}
		if got := standardFormatName(annotation); got != testCase.want {
			t.Errorf("%s %v: got %q, want %q", testCase.name, testCase.params, got, testCase.want)
		}
	}
}

func TestRender_NothingFitsNever(t *testing.T) {
	never := &reflection.RunType{ID: "never", Kind: reflection.KindNever}
	emptyEnum := &reflection.RunType{ID: "enum", Kind: reflection.KindEnum}
	for _, node := range []*reflection.RunType{never, emptyEnum} {
		if got := renderDoc(node, nil).Source; got != "{not:{}}" {
			t.Errorf("kind %v: got %s", node.Kind, got)
		}
	}
	if got := renderDoc(&reflection.RunType{ID: "tuple", Kind: reflection.KindTuple}, nil).Source; got != "{type:'array',items:false}" {
		t.Errorf("empty tuple: got %s", got)
	}
}

func withParams(node *reflection.RunType, brand string, params map[string]any) *reflection.RunType {
	node.FormatAnnotation = &reflection.FormatAnnotation{Name: brand, Params: params}
	return node
}

func closedList() *reflection.RunType {
	list := &reflection.RunType{Kind: reflection.KindArray, Child: &reflection.RunType{Kind: reflection.KindString}}
	return withParams(list, "formattedObject", map[string]any{"closed": []any{"0"}})
}

func TestRender_WarnsAboutEachRuleItLeavesOut(t *testing.T) {
	text := &reflection.RunType{ID: "text", Kind: reflection.KindString}
	symbol := &reflection.RunType{ID: "symbol", Kind: reflection.KindSymbol}
	array := func(child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindArray, Child: child}
	}
	member := func(child *reflection.RunType, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Child: child, Flags: flags}
	}
	flag := &reflection.RunType{ID: "flag", Kind: reflection.KindBoolean}
	short := withParams(&reflection.RunType{Kind: reflection.KindString}, "stringFormat", map[string]any{"maxLength": 3.0})
	lower := withParams(&reflection.RunType{Kind: reflection.KindString}, "stringFormat", map[string]any{"transform": map[string]any{"lowercase": true}})
	shortText := "{type:'string',maxLength:3,rtFormat:'stringFormat',rtFormatParams:{maxLength:3}}"
	lowerText := "{type:'string',rtFormat:'stringFormat',rtFormatParams:{transform:{lowercase:true}}}"
	namesCheck := []*reflection.RunType{text}
	closedArray := withParams(array(text), "formattedObject", map[string]any{"closed": []any{"a"}, "closedPatterns": []any{"^x"}})
	closedArray.PropNames = namesCheck
	grouped := objectNode(nil, indexSignature(&reflection.RunType{Kind: reflection.KindNumber}, text))
	grouped.PatternProps = []*reflection.PatternPropCheck{{Source: `(a)\1`, Value: text}}
	groupedFormat := objectNode(nil, indexSignature(short, flag))
	groupedFormat.PatternProps = []*reflection.PatternPropCheck{{Source: "^(?<a>x)", Value: text}}
	cases := []struct {
		name     string
		node     *reflection.RunType
		source   string
		warnings []Warning
	}{
		{"a refused format", &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: reflection.RefusedFormat("email", "reason")}, "{type:'string'}",
			[]Warning{{"the type", "the `email` format"}}},
		{"object rules on an array", closedArray, "{type:'array',items:{type:'string'}}",
			[]Warning{{"the type", "`closed` on an array"}, {"the type", "`propertyNames` on an array"}}},
		{"collection rules on an array", withParams(array(text), "formattedArray", map[string]any{"minItems": 1.0}), "{type:'array',items:{type:'string'},minItems:1}", nil},
		{"key counts on an array", withParams(array(text), "formattedObject", map[string]any{"minProperties": 1.0, "maxProperties": 3.0}),
			"{type:'array',items:{type:'string'},maxItems:3,minItems:1}", nil},
		{"the stricter of a key count and an item count", withParams(array(text), "formattedArray", map[string]any{"minProperties": 1.0, "minItems": 2.0, "maxProperties": 3.0, "maxItems": 4.0}),
			"{type:'array',items:{type:'string'},maxItems:3,minItems:2}", nil},
		{"a key count on a tuple", withParams(&reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(text), member(text, "rest")}}, "formattedObject", map[string]any{"minProperties": 2.0}),
			"{type:'array',prefixItems:[{type:'string'}],minItems:2,items:{type:'string'}}", nil},
		{"a key rule on a tuple", withParams(&reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(text)}}, "formattedObject", map[string]any{"closed": []any{"0"}}),
			"{type:'array',prefixItems:[{type:'string'}],minItems:1,items:false}", []Warning{{"the type", "`closed` on a tuple"}}},
		{"key rules on the object keyword", &reflection.RunType{Kind: reflection.KindObject, SchemaChecks: reflection.SchemaChecks{PropNames: namesCheck}},
			"{type:['object','array'],jsType:'object',propertyNames:{type:'string'}}", []Warning{{"the type", "`propertyNames` on an array value"}}},
		{"the nearest property is named", objectNode(nil, property("list", false, objectNode(nil, property("tags", true, closedArray)))),
			"{type:'object',properties:{list:{type:'object',properties:{tags:{type:'array',items:{type:'string'}}}}},required:['list']}",
			[]Warning{{"property `tags`", "`closed` on an array"}, {"property `tags`", "`propertyNames` on an array"}}},
		{"a number format on the key", objectNode(nil, indexSignature(withParams(&reflection.RunType{Kind: reflection.KindNumber}, "numberFormat", map[string]any{"max": 9.0}), text)),
			"{type:'object',additionalProperties:false,tsIndexes:[{key:{type:'number',maximum:9,rtFormat:'numberFormat',rtFormatParams:{max:9}},value:{type:'string'}}],patternProperties:{" + QuoteSingle(numberKeyPattern) + ":{type:'string'}}}",
			[]Warning{{"the type", "the format of its number keys"}}},
		{"key formats with a value each", objectNode(nil, indexSignature(short, text), indexSignature(lower, flag)),
			"{type:'object',additionalProperties:{anyOf:[{type:'string'},{type:'boolean'}]},tsIndexes:[{key:" + shortText + ",value:{type:'string'}},{key:" + lowerText + ",value:{type:'boolean'}}],propertyNames:{anyOf:[" + shortText + "," + lowerText + "]}}",
			[]Warning{{"the type", "the `transform` of its keys"}, {"the type", "which value the format of a key asks for"}}},
		{"a format on the key beside a grouped pattern", groupedFormat, "{type:'object',additionalProperties:{type:'boolean'},tsIndexes:[{key:" + shortText + ",value:{type:'boolean'}}],patternProperties:{'^(?<a>x)':{type:'string'}},propertyNames:{anyOf:[" + shortText + ",{pattern:'^(?<a>x)'}]}}", nil},
		{"a format on the key beside a number key", objectNode(nil, indexSignature(short, flag), indexSignature(&reflection.RunType{Kind: reflection.KindNumber}, text)),
			"{type:'object',additionalProperties:{type:'boolean'},tsIndexes:[{key:" + shortText + ",value:{type:'boolean'}},{key:{type:'number'},value:{type:'string'}}],patternProperties:{" + QuoteSingle(numberKeyPattern) +
				":{anyOf:[{type:'string'},{type:'boolean'}]}},propertyNames:{anyOf:[" + shortText + ",{pattern:" + QuoteSingle(numberKeyPattern) + "}]}}", []Warning{{"the type", "which value the format of a key asks for"}}},
		{"a symbol in a tuple", &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(text), member(symbol)}},
			"{type:'array',prefixItems:[{type:'string'},{jsType:'symbol'}],minItems:2,items:false}", []Warning{{"the type", "a symbol is never valid JSON"}}},
		{"a symbol property is dropped in silence", objectNode(nil, property("tag", false, symbol)), "{type:'object',properties:{tag:{jsType:'symbol'}}}", nil},
		{"items after a rest item", &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(text), member(text, "rest"), member(text)}},
			"{type:'array',prefixItems:[{type:'string'}],minItems:2}", []Warning{{"the type", "the types of the tuple items from the rest item on"}}},
		{"two items after a leading rest item", &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(text, "rest"), member(text), member(text)}},
			"{type:'array',minItems:2}", []Warning{{"the type", "the types of the tuple items from the rest item on"}}},
		{"number keys beside a pattern with a back-reference", grouped, "{type:'object',patternProperties:{'(a)\\\\1':{type:'string'}}}",
			[]Warning{{"the type", "the types of its number and template keys, beside a key pattern with a named group or a back-reference"}}},
		{"nothing inside a function signature", &reflection.RunType{Kind: reflection.KindFunction, Return: symbol},
			"{tsFunction:{params:{type:'array',items:false},return:{jsType:'symbol'}}}", []Warning{{"the type", "a function is never valid JSON"}}},
	}
	for _, testCase := range cases {
		doc := renderDoc(testCase.node, nil)
		if doc.Source != testCase.source {
			t.Errorf("%s:\n got %s\nwant %s", testCase.name, doc.Source, testCase.source)
		}
		if !slices.Equal(doc.Warnings, testCase.warnings) {
			t.Errorf("%s: got warnings %v, want %v", testCase.name, doc.Warnings, testCase.warnings)
		}
	}
}

func TestRender_AdditionalOwnChecksTheOtherNames(t *testing.T) {
	text := &reflection.RunType{ID: "text", Kind: reflection.KindString}
	node := objectNode(map[string]any{"additionalOwn": []any{"a"}}, property("a", false, text), property("b", false, text), indexSignature(text, text))
	want := "{type:'object',properties:{a:{type:'string'},b:{allOf:[{type:'string'},{type:'string'}]}},required:['a','b'],additionalProperties:{type:'string'}}"
	if doc := renderDoc(node, nil); doc.Source != want {
		t.Errorf("got %s\nwant %s", doc.Source, want)
	}
}

func TestRender_DefBodyNamesItsFirstProperty(t *testing.T) {
	list := closedList()
	loop := &reflection.RunType{ID: "loop", Kind: reflection.KindTuple}
	loop.Children = []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: loop}, {Kind: reflection.KindTupleMember, Child: list}}
	doc := renderDoc(objectNode(nil, property("deep", true, loop)), nil)
	want := []Warning{{"property `deep`", "`closed` on an array"}}
	if !slices.Equal(doc.Warnings, want) {
		t.Errorf("got %v, want %v\n%s", doc.Warnings, want, doc.Source)
	}
}

func TestRender_WholeNumbersAndExactLengths(t *testing.T) {
	number := withParams(&reflection.RunType{Kind: reflection.KindNumber}, "numberFormat", map[string]any{"integer": true, "min": 0.0})
	text := withParams(&reflection.RunType{Kind: reflection.KindString}, "stringFormat", map[string]any{"length": 3.0})
	for node, want := range map[*reflection.RunType]string{
		number: "{type:'integer',minimum:0,rtFormat:'numberFormat',rtFormatParams:{integer:true,min:0}}",
		text:   "{type:'string',maxLength:3,minLength:3,rtFormat:'stringFormat',rtFormatParams:{length:3}}",
	} {
		if got := renderDoc(node, nil).Source; got != want {
			t.Errorf("got %s\nwant %s", got, want)
		}
	}
}

// A def a function signature meets first still warns when a property holds it too.
func TestRender_DefMetInAQuietPartWarnsOnceRead(t *testing.T) {
	list := closedList()
	loop := objectNode(nil)
	loop.ID = "loop"
	loop.Children = []*reflection.RunType{property("next", true, loop), property("list", false, list)}
	quiet := property("run", false, &reflection.RunType{Kind: reflection.KindFunction, Return: loop})
	want := []Warning{{"property `list`", "`closed` on an array"}}
	if doc := renderDoc(objectNode(nil, quiet, property("read", false, loop)), nil); !slices.Equal(doc.Warnings, want) {
		t.Errorf("got %v, want %v\n%s", doc.Warnings, want, doc.Source)
	}
	if doc := renderDoc(objectNode(nil, quiet), nil); len(doc.Warnings) != 0 {
		t.Errorf("a def only a signature holds must not warn, got %v", doc.Warnings)
	}
}

// A type big enough to move to `$defs` renders the document twice, and warns once.
func TestRender_LargeRepeatedTypeWarnsOnce(t *testing.T) {
	root, nodes := chainedNodes(1, 32)
	nodes["node0"].Children = append(nodes["node0"].Children, property("list", true, closedList()))
	want := []Warning{{"property `list`", "`closed` on an array"}}
	if doc := renderDoc(root, derefOver(nodes)); !slices.Equal(doc.Warnings, want) || !strings.Contains(doc.Source, "$defs") {
		t.Errorf("got %v, want %v\n%s", doc.Warnings, want, doc.Source)
	}
}

// Two equal objects are two items of a `Set`, so its document cannot ask for unique ones.
func TestRender_SetIsUniqueOverPrimitivesOnly(t *testing.T) {
	text := &reflection.RunType{Kind: reflection.KindString}
	object := objectNode(nil, property("a", false, text))
	set := func(item *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{{Kind: reflection.KindParameter, Child: item}}}
	}
	either := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{text, object}}
	expectQuietDocs(t, []docCase{
		{"primitives", set(text), "{type:'array',items:{type:'string'},uniqueItems:true,jsType:'Set'}"},
		{"objects", set(object), "{type:'array',items:{type:'object',properties:{a:{type:'string'}},required:['a']},jsType:'Set'}"},
		{"both", set(either), "{type:'array',items:{anyOf:[{type:'object',properties:{a:{type:'string'}},required:['a']},{type:'string'}]},jsType:'Set'}"},
		{"objects whose brand asks", withParams(set(object), "formattedSet", map[string]any{"uniqueItems": true}),
			"{type:'array',items:{type:'object',properties:{a:{type:'string'}},required:['a']},jsType:'Set',uniqueItems:true}"},
	})
}

// A check of another type than the item's reads another `[index, value]` pair, so it cannot be printed.
func TestRender_ChecksOverPairsLeaveTheDocument(t *testing.T) {
	text := &reflection.RunType{ID: "text", Kind: reflection.KindString}
	number := &reflection.RunType{ID: "number", Kind: reflection.KindNumber}
	paired := &reflection.RunType{ID: "paired", Kind: reflection.KindUnion, Children: []*reflection.RunType{text, number}}
	hooks := WireHooks{UnionLayout: func(*reflection.RunType) *UnionWireLayout {
		return &UnionWireLayout{NeedsDiscriminator: true, Atomics: []UnionWireAtomic{{Node: text, Index: 0}, {Node: number, Index: 1}}}
	}}
	array := func(contains *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindArray, Child: paired, SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: contains, Min: 1, Max: -1}}}}
	}
	object := func(checks ...*reflection.PatternPropCheck) *reflection.RunType {
		node := objectNode(nil, property("ab", false, paired))
		node.PatternProps = checks
		return node
	}
	const pairText = "{anyOf:[{type:'array',prefixItems:[{const:0},{type:'string'}],minItems:2,items:false},{type:'array',prefixItems:[{const:1},{type:'number'}],minItems:2,items:false}],jsType:'union'}"
	const objectText = "{type:'object',properties:{ab:" + pairText + "},required:['ab'],patternProperties:"
	for _, tc := range []struct {
		name     string
		node     *reflection.RunType
		want     string
		warnings int
	}{
		{"contains one arm", array(text), "{type:'array',items:" + pairText + "}", 1},
		{"contains the item type", array(paired), "{type:'array',items:" + pairText + ",contains:" + pairText + "}", 0},
		{"pattern over a declared pair", object(&reflection.PatternPropCheck{Source: "^a", Value: text}), objectText + "{'^a':{}}}", 1},
		{"pattern of the same type", object(&reflection.PatternPropCheck{Source: "^a", Value: paired}), objectText + "{'^a':" + pairText + "}}", 0},
		{"pattern no declared name matches", object(&reflection.PatternPropCheck{Source: "^x", Value: text}), objectText + "{'^x':{type:'string'}}}", 0},
		{"pattern after a pair one", object(&reflection.PatternPropCheck{Source: "^x", Value: paired}, &reflection.PatternPropCheck{Source: "y$", Value: text}),
			objectText + "{'^x':" + pairText + ",'y$':{}}}", 1},
	} {
		if doc := RenderDocumentWire(tc.node, derefOver(nil), hooks); doc.Source != tc.want || len(doc.Warnings) != tc.warnings {
			t.Errorf("%s:\n got %s\nwant %s\nwarnings: %v", tc.name, doc.Source, tc.want, doc.Warnings)
		}
	}
}

// `Infinity` is no literal type, but a number past the largest one is.
func TestParamValueText_NumbersAreLiterals(t *testing.T) {
	for value, want := range map[float64]string{1.5: "1.5", 1e21: "1e+21", math.Inf(1): "1e999", math.Inf(-1): "-1e999"} {
		if got, ok := ParamValueText(value, false, ""); !ok || got != want {
			t.Errorf("ParamValueText(%v) = %q, %v, want %q", value, got, ok, want)
		}
	}
	if got, ok := ParamValueText(math.NaN(), false, ""); ok {
		t.Errorf("NaN has no literal, got %q", got)
	}
}

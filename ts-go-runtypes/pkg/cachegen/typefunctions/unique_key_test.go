package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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

// renderUnique renders the `{typedInput: true}` variant, the only one the typed check serves.
func renderUnique(t *testing.T, family string, scriptc bool, dump protocol.Dump) string {
	t.Helper()
	return renderUniqueWith(t, family, scriptc, dump, []string{constants.TypedInputOption})
}

func renderUniqueWith(t *testing.T, family string, scriptc bool, dump protocol.Dump, options []string) string {
	t.Helper()
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(scriptc)}
	root := ExtraRoot{ID: "root", VariantSuffix: constants.ValidateVariantSuffix(options), Options: options}
	return joinEntries(t, FamilyByKey(family).Collect(dump, opts, []ExtraRoot{root}))
}

// TestTypedUniqueItems_UntypedInputKeepsThePureFn: an untyped input can hold invalid items or undeclared keys,
// which the typed key would throw on or ignore, so a plain validator keeps the pure fn under scriptc too.
func TestTypedUniqueItems_UntypedInputKeepsThePureFn(t *testing.T) {
	dump := uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}, itemObjectNodes()...)
	for _, family := range []string{"validate", "validationErrors"} {
		rendered := renderUniqueWith(t, family, true, dump, nil)
		if strings.Contains(rendered, "new Set(") || !strings.Contains(rendered, purefnids.UniqueArrayItems) {
			t.Errorf("%s: an untyped input must call the pure fn:\n%s", family, rendered)
		}
	}
}

// TestTypedUniqueItems_ConstantKeyReadsNoItem: the tree check fails if the emitter leaves the `_` to the parser.
func TestTypedUniqueItems_ConstantKeyReadsNoItem(t *testing.T) {
	item := func() []*reflection.RunType {
		return []*reflection.RunType{
			{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"},
			{ID: "pk", Kind: reflection.KindPropertySignature, Name: "k", IsSafeName: true, Child: makeRef("lit")},
			{ID: "item", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pk")}},
		}
	}
	array := &reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}
	for want, dump := range map[string]protocol.Dump{
		".map((_uk0:T_item)=>'')":         uniqueItemDump(array, item()...),
		"Array.from(v,(_uk0:T_item)=>'')": uniqueItemDump(setOf("item", &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}}), item()...),
	} {
		if rendered := renderUnique(t, "validate", true, dump); !strings.Contains(rendered, want) {
			t.Errorf("want %q in:\n%s", want, rendered)
		}
	}
}

// TestTypedUniqueItems_ArrayOfObjects: under scriptc the check keys each item by its declared fields, typed.
func TestTypedUniqueItems_ArrayOfObjects(t *testing.T) {
	dump := uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}, itemObjectNodes()...)
	for _, family := range []string{"validate", "validationErrors"} {
		rendered := renderUnique(t, family, true, dump)
		want := "new Set(v.map((uk0:T_item)=>'{'+String(uk0.id)+','+(uk0.note===undefined?'':'+'+JSON.stringify(uk0.note))+'}')).size===v.length"
		if !strings.Contains(rendered, want) {
			t.Errorf("%s: want the typed key check %q in:\n%s", family, want, rendered)
		}
		if strings.Contains(rendered, purefnids.UniqueArrayItems) {
			t.Errorf("%s: the typed check needs no unique pure fn:\n%s", family, rendered)
		}
	}
}

func TestTypedUniqueItems_OptionalInheritedNameTestsTheOwnKey(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "pInherited", Kind: reflection.KindPropertySignature, Name: "toString", IsSafeName: true, Optional: true, Child: makeRef("str")},
		{ID: "item", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pInherited")}},
	}
	dump := uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"), FormatAnnotation: uniqueAnnotation}, nodes...)
	want := "(!Object.prototype.propertyIsEnumerable.call(uk0,'toString')||uk0.toString===undefined?'':'+'+JSON.stringify(uk0.toString))"
	// own-key-test-on-element: the item needs its `!`.
	for _, family := range []string{"validate", "validationErrors"} {
		rendered := renderUnique(t, family, true, dump)
		for _, text := range []string{want, "Object.prototype.propertyIsEnumerable.call(v[i0]!,'toString')"} {
			if !strings.Contains(rendered, text) {
				t.Errorf("%s: want %q in:\n%s", family, text, rendered)
			}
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
			"(new Set(v).size===v.length)"},
		{"set", uniqueItemDump(setOf("str", setAnnotation), str), "&&true}"},
		{"map", uniqueItemDump(mapOf("str", "str", mapAnnotation), str), "&&true}"},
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
	if want := "new Set(Array.from(v,(uk0:T_item)=>'{'+String(uk0.id)"; !strings.Contains(set, want) || !strings.Contains(set, ".size===v.size") {
		t.Errorf("set: want %q in:\n%s", want, set)
	}
	pairs := renderUnique(t, "validate", true, uniqueItemDump(mapOf("item", "num", mapAnnotation), itemObjectNodes()...))
	if want := "new Set(Array.from(v,([uk0,uv0]:[T_item,T_num])=>'{'+String(uk0.id)"; !strings.Contains(pairs, want) || !strings.Contains(pairs, "+'|'+String(uv0)") {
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

// TestTypedUniqueItems_UnkeyableSetAndMapCopyForThePureFn: a Set or Map the key walk refuses reaches the pure fn as an
// `unknown` copy, since scriptc refuses a typed Set or Map where `ReadonlySet<unknown>` is expected (SC1090).
func TestTypedUniqueItems_UnkeyableSetAndMapCopyForThePureFn(t *testing.T) {
	unknownItem := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
	setAnnotation := &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}}
	mapAnnotation := &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"uniqueItems": true}}
	for _, tc := range []struct {
		name, pureFn, want string
		dump               protocol.Dump
	}{
		{"set", purefnids.UniqueSetMembers, "=function(src:T_root){const copy=new Set<unknown>();for(const member of src)copy.add(member);return copy}",
			uniqueItemDump(setOf("unk", setAnnotation), unknownItem)},
		{"map", purefnids.UniqueMapEntries, "=function(src:T_root){const copy=new Map<unknown,unknown>();for(const[key,value]of src)copy.set(key,value);return copy}",
			uniqueItemDump(mapOf("unk", "unk", mapAnnotation), unknownItem)},
	} {
		if rendered := renderUnique(t, "validate", true, tc.dump); !strings.Contains(rendered, tc.want) || !strings.Contains(rendered, "(asUnknown0(v))") || !strings.Contains(rendered, tc.pureFn) {
			t.Errorf("%s: want the pure fn called with %q in:\n%s", tc.name, tc.want, rendered)
		}
		if rendered := renderUnique(t, "validate", false, tc.dump); strings.Contains(rendered, "const copy") {
			t.Errorf("%s: off scriptc the pure fn takes the collection itself:\n%s", tc.name, rendered)
		}
	}
}

// Two places of one collection type copy it with one function.
func TestTypedUniqueItems_OneCopyPerCollectionType(t *testing.T) {
	set := setOf("unk", &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}})
	set.ID = "set"
	root := objectOf("root", makeProp("pa", "a", "set", false), makeProp("pb", "b", "set", false))
	rendered := renderUnique(t, "validate", true, uniqueItemDump(root, set, &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}))
	if strings.Count(rendered, "function(src:T_set)") != 1 || !strings.Contains(rendered, "asUnknown0(v.a)") || !strings.Contains(rendered, "asUnknown0(v.b)") {
		t.Errorf("want one copy called for both properties in:\n%s", rendered)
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
	const atomic = true
	rows := map[reflection.ReflectionKind]struct {
		want   string
		atomic bool
		build  func() *reflection.RunType
	}{
		reflection.KindString: {keys, atomic, nil}, reflection.KindNumber: {keys, atomic, nil}, reflection.KindBoolean: {keys, atomic, nil},
		reflection.KindBigInt:          {keys, atomic, nil},
		reflection.KindTemplateLiteral: {keys, atomic, nil},
		reflection.KindLiteral:         {constant, atomic, nil}, reflection.KindNull: {constant, atomic, nil},
		reflection.KindUndefined: {constant, atomic, nil}, reflection.KindVoid: {constant, atomic, nil},
		reflection.KindEnum: {keys, atomic, nil},
		reflection.KindUnion: {keys, atomic, func() *reflection.RunType {
			return &reflection.RunType{ID: "union", Kind: reflection.KindUnion, Children: []*reflection.RunType{str(), {ID: "num", Kind: reflection.KindNumber}}}
		}},
		reflection.KindArray: {keys, false, func() *reflection.RunType {
			return &reflection.RunType{ID: "array", Kind: reflection.KindArray, Child: str()}
		}},
		reflection.KindTuple: {keys, false, func() *reflection.RunType {
			return &reflection.RunType{ID: "tuple", Kind: reflection.KindTuple, Children: []*reflection.RunType{{ID: "slot", Kind: reflection.KindTupleMember, Child: str()}}}
		}},
		reflection.KindTupleMember:       {keys, false, nil},
		reflection.KindObjectLiteral:     {keys, false, object(reflection.KindPropertySignature)},
		reflection.KindProperty:          {keys, false, object(reflection.KindProperty)},
		reflection.KindPropertySignature: {keys, false, object(reflection.KindPropertySignature)},
		reflection.KindMethod:            {constant, false, object(reflection.KindMethod)},
		reflection.KindMethodSignature:   {constant, false, object(reflection.KindMethodSignature)},
		reflection.KindCallSignature:     {constant, false, object(reflection.KindCallSignature)},
		reflection.KindFunction:          {constant, false, object(reflection.KindFunction)},
		reflection.KindIndexSignature: {refused, false, func() *reflection.RunType {
			return &reflection.RunType{ID: "indexed", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
				{ID: "index", Kind: reflection.KindIndexSignature, Index: str(), Child: str()}}}
		}},
		reflection.KindClass: {keys, false, func() *reflection.RunType {
			return &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
		}},
		reflection.KindNever: {refused, false, nil}, reflection.KindAny: {refused, false, nil}, reflection.KindUnknown: {refused, false, nil},
		reflection.KindObject: {refused, false, nil}, reflection.KindSymbol: {refused, false, nil}, reflection.KindRegexp: {refused, false, nil},
		reflection.KindParameter: {refused, false, nil}, reflection.KindPromise: {refused, false, nil}, reflection.KindTypeParameter: {refused, false, nil},
		reflection.KindIntersection: {refused, false, nil}, reflection.KindEnumMember: {refused, false, nil}, reflection.KindRest: {refused, false, nil},
		reflection.KindInfer: {refused, false, nil},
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
		key, ok := newUniqueKeyGen(&EmitContext{walker: walker}).key(build(), codenode.Argument("x"))
		got := keys
		switch {
		case !ok:
			got = refused
		case key.expr == nil:
			got = constant
		}
		if got != row.want || (ok && key.atomic != row.atomic) {
			t.Errorf("kind %d: want %s (atomic %v), got %s (atomic %v, %q)", kind, row.want, row.atomic, got, key.atomic, key.expr.Src())
		}
	}
}

// TestTypedInput_DateMethodReadsACastValue: scriptc finds no Date method on `v[i]` (bug 8) or a record's `v[key]!` (bug 40).
func TestTypedInput_DateMethodReadsACastValue(t *testing.T) {
	options := []string{constants.TypedInputOption}
	date := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	bounded := &reflection.RunType{ID: "bounded", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, FormatAnnotation: &reflection.FormatAnnotation{
		Name: "nativeDate", Params: map[string]any{"min": "2020-01-01T00:00:00Z"}}}
	for want, root := range map[string]*reflection.RunType{
		"isNaN((v[i0] as Date).getTime())": {ID: "root", Kind: reflection.KindArray, Child: makeRef("date")},
		"isNaN((v[k0] as Date).getTime())": {ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Child: makeRef("date"), Index: &reflection.RunType{Kind: reflection.KindString}}}},
		"(v[i0] as Date).getTime()": {ID: "root", Kind: reflection.KindArray, Child: makeRef("bounded")},
		"(v[k0] as Date).getTime()": {ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Child: makeRef("bounded"), Index: &reflection.RunType{Kind: reflection.KindString}}}},
	} {
		dump := protocol.Dump{RunTypes: []*reflection.RunType{date, bounded, root}}
		for _, family := range []string{"validate", "validationErrors"} {
			extra := ExtraRoot{ID: "root", VariantSuffix: constants.ValidateVariantSuffix(options), Options: options}
			rendered := joinEntries(t, FamilyByKey(family).Collect(dump, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}, []ExtraRoot{extra}))
			if !strings.Contains(rendered, want) {
				t.Errorf("%s: want %q in:\n%s", family, want, rendered)
			}
			_, typedCode, _ := strings.Cut(rendered, "(v:T_root")
			for _, uncast := range []string{"].getTime()", "]!.getTime()"} {
				if strings.Contains(typedCode, uncast) {
					t.Errorf("%s: %q calls a method on an uncast item in:\n%s", family, uncast, typedCode)
				}
			}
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
		{tags, "'['+Array.from(x,(uk0:T_str)=>JSON.stringify(uk0)).join(',')+']'"},
		{counts, "'['+Array.from(x,([uk1,uv0]:[T_str,T_num])=>'['+JSON.stringify(uk1)+','+String(uv0)+']').join(',')+']'"},
	} {
		key, ok := gen.key(tc.rt, codenode.Argument("x"))
		if got := printsOf(key.expr).ts; !ok || got != tc.want {
			t.Errorf("%s: want %q, got %q (ok %v)", tc.rt.ID, tc.want, got, ok)
		}
	}
}

// TestUniqueKeyGen_RestTupleKeepsThePureFn: declared slots alone would key `['a', 'b']` and `['a', 'c']` the same.
func TestUniqueKeyGen_RestTupleKeepsThePureFn(t *testing.T) {
	str := func() *reflection.RunType { return &reflection.RunType{ID: "str", Kind: reflection.KindString} }
	tuple := &reflection.RunType{ID: "tuple", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "head", Kind: reflection.KindTupleMember, Child: str()},
		{ID: "rest", Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: str()},
	}}
	walker := &Walker{RefTable: map[string]*reflection.RunType{}, localVarCounters: map[string]int{}}
	if key, ok := newUniqueKeyGen(&EmitContext{walker: walker}).key(tuple, codenode.Argument("x")); ok {
		t.Errorf("a rest tuple must keep the pure fn, got key %q", key.expr.Src())
	}
}

// TestTypedUniqueItems_KeyNodesInTheValidateTree: the tree check passes a key glued as text.
func TestTypedUniqueItems_KeyNodesInTheValidateTree(t *testing.T) {
	var roots []*codenode.Node
	treeCheck := factoryTreeHook
	factoryTreeHook = func(fnKey string, root *codenode.Node) {
		roots = append(roots, root)
		treeCheck(fnKey, root)
	}
	t.Cleanup(func() { factoryTreeHook = treeCheck })
	renderUnique(t, "validate", true, uniqueItemDump(&reflection.RunType{ID: "root", Kind: reflection.KindArray, Child: makeRef("item"),
		FormatAnnotation: uniqueAnnotation}, itemObjectNodes()...))
	check := findTreeNode(roots, "new Set(v.map(")
	if check == nil {
		t.Fatal("no node of validate's tree prints the typed unique check")
	}
	objectKey := findTreeNode([]*codenode.Node{check}, "'{'+")
	if objectKey == nil {
		t.Fatalf("the object key is not a node below the check %q", check.Src())
	}
	fields := objectKey.Children()
	if len(fields) != 2 || fields[0].Src() != "String(uk0.id)" || !strings.HasPrefix(fields[1].Src(), "(uk0.note===undefined") {
		t.Fatalf("the object key %q must list the id and note keys, got %d children", objectKey.Src(), len(fields))
	}
}

func findTreeNode(roots []*codenode.Node, prefix string) *codenode.Node {
	for _, root := range roots {
		nodes, _ := walkTree(root)
		for _, node := range nodes {
			if strings.HasPrefix(node.Src(), prefix) {
				return node
			}
		}
	}
	return nil
}

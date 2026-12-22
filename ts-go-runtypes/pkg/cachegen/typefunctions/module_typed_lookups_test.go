package typefunctions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nestedContainersDump is `{obj: Inner; arr: Inner[]; map: Map<string, Inner>; set: Set<Inner>; tup: [string, ...Lowercase[]]}`
// with `Inner = {name: Lowercase}`.
func nestedContainersDump() protocol.Dump {
	position0, position1 := 0, 1
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"transform": map[string]any{"lowercase": true}}}},
		{ID: "pName", Kind: reflection.KindPropertySignature, Name: "name", IsSafeName: true, Child: makeRef("lower")},
		{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName")}},
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner")},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "pObj", Kind: reflection.KindPropertySignature, Name: "obj", IsSafeName: true, Child: makeRef("inner")},
		{ID: "pArr", Kind: reflection.KindPropertySignature, Name: "arr", IsSafeName: true, Child: makeRef("arr")},
		{ID: "pMap", Kind: reflection.KindPropertySignature, Name: "map", IsSafeName: true, Child: makeRef("map")},
		{ID: "pSet", Kind: reflection.KindPropertySignature, Name: "set", IsSafeName: true, Child: makeRef("set")},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("lower")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmRest")}},
		{ID: "pTup", Kind: reflection.KindPropertySignature, Name: "tup", IsSafeName: true, Child: makeRef("tup")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj"), makeRef("pArr"), makeRef("pMap"), makeRef("pSet"),
			makeRef("pTup")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

var depLookupType = regexp.MustCompile(`utl\.getRT<(.*?)>\('`)
var typedErrorLookup = regexp.MustCompile(`^\(v: T_\w+, \.\.\.rest: any\[\]\) => RTValidationError\[\]$`)
var untypedWord = regexp.MustCompile(`\b(any|unknown)\b`)

// TestRenderTypedDepLookups_NestedContainers: under scriptc every nested dep lookup names a T_<id>, never any / unknown.
func TestRenderTypedDepLookups_NestedContainers(t *testing.T) {
	typedInput := []string{constants.TypedInputOption}
	for _, tc := range []struct {
		family  string
		options []string
	}{
		{"prepareForJsonClone", nil},
		{"restoreFromJsonClone", typedInput},
		{"parseClone", typedInput},
		{"removeUnknownKeys", nil},
		{"validate", typedInput},
		{"validationErrors", typedInput},
	} {
		t.Run(tc.family, func(t *testing.T) {
			root := ExtraRoot{ID: "root"}
			if tc.options != nil {
				root = ExtraRoot{ID: "root", VariantSuffix: constants.ValidateVariantSuffix(tc.options), Options: tc.options}
			}
			opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
			rendered := joinEntries(t, FamilyByKey(tc.family).Collect(nestedContainersDump(), opts, []ExtraRoot{root}))
			assertTypedLookups(t, tc.family, rendered)
		})
	}
	for _, tag := range []string{"jeCL", "jdCL"} {
		composite, _ := constants.JsonCompositeByTag(tag)
		dump := nestedContainersDump()
		var rootRT *reflection.RunType
		for _, node := range dump.RunTypes {
			if node.ID == "root" {
				rootRT = node
			}
		}
		refTable := refTableOf(dump.RunTypes...)
		entry := collectJsonCompositeEntry(rootRT, tag, composite, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile(), FixedTuples: true}, entrymodules.Graph{}, refTable, nil, false)
		assertTypedLookups(t, tag, entry.ArgsText())
	}
}

// TestRenderFormatTransform_CastsBrandedWrites: a typed format body casts each transformed string to its branded type.
func TestRenderFormatTransform_CastsBrandedWrites(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	rendered := joinEntries(t, FamilyByKey("formatTransform").Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "inner"}}))
	rendered += joinEntries(t, FamilyByKey("formatTransform").Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "root"}}))
	if !strings.Contains(rendered, "v.name = ((v.name as string).toLowerCase()) as T_lower") || !strings.Contains(rendered, "v.arr[i0]!.name = ((v.arr[i0]!.name as string).toLowerCase()) as T_lower") ||
		!strings.Contains(rendered, "v.tup[i1]! = ((v.tup[i1]! as string).toLowerCase()) as T_lower") {
		t.Errorf("format write-back must cast to T_lower:\n%s", rendered)
	}
	if strings.Contains(rendered, "as unknown as") || strings.Contains(rendered, "v: any") {
		t.Errorf("format body must be typed:\n%s", rendered)
	}
}

// TestRenderFormatTransform_ReadonlyStaysLoose: TS refuses a write to a readonly member or array, so that body keeps `v: any`.
func TestRenderFormatTransform_ReadonlyStaysLoose(t *testing.T) {
	lower := &reflection.RunType{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
		Params: map[string]any{"transform": map[string]any{"lowercase": true}}}}
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	for _, tc := range []struct {
		name  string
		nodes []*reflection.RunType
	}{
		{"readonly property", []*reflection.RunType{lower,
			{ID: "p", Kind: reflection.KindPropertySignature, Name: "name", IsSafeName: true, Readonly: true, Child: makeRef("lower")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("p")}}}},
		{"readonly array", []*reflection.RunType{lower,
			{ID: "arr", Kind: reflection.KindArray, Readonly: true, Child: makeRef("lower")},
			{ID: "p", Kind: reflection.KindPropertySignature, Name: "tags", IsSafeName: true, Child: makeRef("arr")},
			{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("p")}}}},
	} {
		rendered := joinEntries(t, FamilyByKey("formatTransform").Collect(protocol.Dump{RunTypes: tc.nodes}, opts, []ExtraRoot{{ID: "root"}}))
		if !strings.Contains(rendered, "(v: any): any") || !strings.Contains(rendered, " as unknown as (v: T_root) => T_root") {
			t.Errorf("%s: format body must stay loose:\n%s", tc.name, rendered)
		}
	}
}

func assertTypedLookups(t *testing.T, family, rendered string) {
	t.Helper()
	lookups := depLookupType.FindAllStringSubmatch(rendered, -1)
	if len(lookups) == 0 {
		t.Fatalf("%s rendered no typed dep lookup:\n%s", family, rendered)
	}
	for _, lookup := range lookups {
		// An error collector passes the caller's error arrays untyped (see errorCollectorTags).
		if family == "validationErrors" && typedErrorLookup.MatchString(lookup[1]) {
			continue
		}
		if untypedWord.MatchString(lookup[1]) || !strings.Contains(lookup[1], "T_") {
			t.Errorf("%s dep lookup is not typed: %s", family, lookup[0])
		}
	}
}

var plainWireLookup = regexp.MustCompile(`utl\.getRT<\(v: unknown\) => T_\w+>\('`)
var typedWireLookup = regexp.MustCompile(`utl\.getRT<\(v: W_(\w+)\) => T_(\w+)>\('`)

// TestRenderPlainWireReader_UndefinedRootRestoreSkipsDelegate: the decoder hands a root undefined restore `[null]`,
// so its plain entry keeps its own body instead of a `v as W_<id>` cast that would throw; parse keeps the delegate.
func TestRenderPlainWireReader_UndefinedRootRestoreSkipsDelegate(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	for _, kind := range []reflection.ReflectionKind{reflection.KindUndefined, reflection.KindVoid} {
		dump := protocol.Dump{RunTypes: []*reflection.RunType{{ID: "root", Kind: kind}}}
		restore := joinEntries(t, FamilyByKey("restoreFromJsonClone").Collect(dump, opts, []ExtraRoot{{ID: "root"}}))
		if strings.Contains(restore, "as W_root") || strings.Contains(restore, "getRT") {
			t.Errorf("kind %v: restore must not delegate through W_root:\n%s", kind, restore)
		}
		parse := joinEntries(t, FamilyByKey("parseClone").Collect(dump, opts, []ExtraRoot{{ID: "root"}}))
		if !strings.Contains(parse, "w = v as W_root;") {
			t.Errorf("kind %v: parse must keep the typed delegate:\n%s", kind, parse)
		}
	}
}

// TestRenderPlainWireReader_DelegatesToTypedSibling: under scriptc a plain rjs / prs entry over nested containers
// keeps `(v: unknown)`, casts once into its I sibling, and every nested lookup names an I child `(v: W_<id>) => T_<id>`.
func TestRenderPlainWireReader_DelegatesToTypedSibling(t *testing.T) {
	for _, family := range []string{"restoreFromJsonClone", "parseClone"} {
		t.Run(family, func(t *testing.T) {
			opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile(), FixedTuples: true}
			rendered := joinEntries(t, FamilyByKey(family).Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "root"}}))
			if !strings.Contains(rendered, "(v: unknown): T_root{let w: W_root;try{w = v as W_root;}") {
				t.Errorf("plain entry must keep (v: unknown) and cast once into W_root:\n%s", rendered)
			}
			plainStart := strings.Index(rendered, "(v: unknown) => T_root{")
			if plainStart < 0 || strings.Contains(rendered[plainStart:], "as unknown as") {
				t.Errorf("the plain entry needs no return cast:\n%s", rendered)
			}
			if plainWireLookup.MatchString(rendered) {
				t.Errorf("no lookup may name a plain (v: unknown) child:\n%s", rendered)
			}
			lookups := typedWireLookup.FindAllStringSubmatch(rendered, -1)
			children := map[string]bool{}
			for _, lookup := range lookups {
				if lookup[1] != lookup[2] {
					t.Errorf("lookup pairs W_%s with T_%s", lookup[1], lookup[2])
				}
				children[lookup[1]] = true
			}
			for _, want := range []string{"root", "map", "set"} {
				if !children[want] {
					t.Errorf("missing a typed lookup of %s (got %v):\n%s", want, children, rendered)
				}
			}
		})
	}
}

// TestRenderSpreadTuple_SkipsTypedWire: scriptc 0.5.1 never checks a spread tuple, so its wire reads untyped.
// With fixed tuples the rest is one array slot scriptc checks, so the typed read stays (tests above).
func TestRenderSpreadTuple_SkipsTypedWire(t *testing.T) {
	dump := nestedContainersDump()
	var rootRT *reflection.RunType
	for _, node := range dump.RunTypes {
		if node.ID == "root" {
			rootRT = node
		}
	}
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	composite, _ := constants.JsonCompositeByTag("jdCL")
	decoder := collectJsonCompositeEntry(rootRT, "jdCL", composite, opts, entrymodules.Graph{}, refTableOf(dump.RunTypes...), nil, false).ArgsText()
	if strings.Contains(decoder, "as W_root") {
		t.Errorf("a spread tuple wire must skip the typed JSON.parse:\n%s", decoder)
	}
	if !strings.Contains(decoder, "catch(e){throw utl.atPath(e,\\'$\\');}") {
		t.Errorf("the untyped read still turns a shape TypeError into the parse error:\n%s", decoder)
	}
	for _, family := range []string{"restoreFromJsonClone", "parseClone"} {
		rendered := joinEntries(t, FamilyByKey(family).Collect(dump, opts, []ExtraRoot{{ID: "root"}}))
		if strings.Contains(rendered, "v as W_root") {
			t.Errorf("%s must not delegate a spread tuple wire to its typed sibling:\n%s", family, rendered)
		}
		if strings.Contains(rendered, ": T_root = {") {
			t.Errorf("%s must build a spread tuple wire's object untyped:\n%s", family, rendered)
		}
	}
}

func TestRenderPlainWireReader_KeepsBodyOffScriptc(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}
	rendered := joinEntries(t, FamilyByKey("parseClone").Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "root"}}))
	if strings.Contains(rendered, "as W_root") || typedWireLookup.MatchString(rendered) {
		t.Errorf("a Node build must not delegate to the typed sibling:\n%s", rendered)
	}
}

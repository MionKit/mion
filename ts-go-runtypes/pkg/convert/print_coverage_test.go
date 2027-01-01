package convert_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

// The printers' slot-coverage contract — the print-side twin of
// TestCanonicalCoversRunType, and the tripwire the unevaluated* silent drop
// showed was missing: the C6
// projection forced every RunType field to be COMPARED or excluded, but
// nothing forced the printers to CONSUME or refuse what the comparison
// protects. A populated slot no printer read (the since-removed Unevaluated)
// vanished from every target, invisible to the roundtrip fuzz lane because
// the printers never emitted it either.
//
// Every field of reflection.RunType (and of the embedded SchemaChecks) must
// declare how the three printers treat it, `<channel>: <how>`:
//
//   - `printed:`     the printers spell it (or refuse its unprintable
//     configurations with a convert-* diagnostic — e.g. stacked checks);
//   - `refused:`     no printed spelling exists; every printer reports a convert-*
//     diagnostic when the slot carries anything;
//   - `byReference:` the slot only occurs on types printed as a LIVE NAME
//     (classes, enums), so the referenced declaration carries it verbatim;
//   - `recomputed:`  re-derived identically after conversion (from structure
//     or from the preserved id), so printing it would be redundant;
//   - `inert:`       the projection never populates it today; the entry must
//     flip to printed/refused the day it does — C6 compares it, so the fuzz
//     lane backs this up once a printed form can carry one;
//   - `derived:`     a derived pass's output over fields already classified
//     (canonical.go excludes it too);
//   - `authoring:`   alias/heritage trail the names table supersedes
//     (canonical.go excludes it too).
//
// The consistency rule with teeth: a field the C6 canonical projection
// COMPARES is information conversion must preserve, so it can never sit in
// the derived/authoring buckets here — it must be printed, refused,
// referenced, recomputed or (temporarily) inert. A new RunType field fails
// BOTH tripwires until both files decide.

var printerChannels = map[string]bool{
	"printed": true, "refused": true, "byReference": true,
	"recomputed": true, "inert": true, "derived": true, "authoring": true,
}

// The channels legal for a canonical-COMPARED field.
var comparedChannels = map[string]bool{
	"printed": true, "refused": true, "byReference": true,
	"recomputed": true, "inert": true,
}

var printerDispositionByField = map[string]string{
	// Identity and structure.
	"ID":       "recomputed: the structural hash — same printed structure, same id; printers use it as walk/reference plumbing only",
	"Kind":     "printed: the kind switch of every core",
	"SubKind":  "printed: Date/Map/Set/Temporal/RegExp dispatch inside KindClass",
	"Name":     "printed: member keys, tuple slot labels, parameter names",
	"Optional": "printed: member `?` / RT.optional / propMod / the schema `required` inversion",
	"Readonly": "printed: the readonly modifier / propMod / tsReadonly",
	"Literal":  "printed: literalValueText behind const/enum/RT.literal and literal types",
	"Flags":    "printed: rest and bigint discriminate spellings; symbol-keyed names refuse (reflection.IsSymbolKeyedName)",

	// Recursed slots.
	"Child":        "printed: array element / promise payload / member value, recursed",
	"Index":        "printed: index-signature keys via typeprint.CollectShape (record/tsIndexes spellings)",
	"IndexT":       "printed: index-signature values via typeprint.CollectShape",
	"Return":       "printed: function return, recursed",
	"Parameters":   "printed: parameter list, recursed (parameterListText / funcSlotForm / functionSchemaText)",
	"Children":     "printed: members / tuple slots / union arms, recursed",
	"Arguments":    "printed: Map/Set/Promise type arguments via typeprint.NativeArguments",
	"TypeMeta":     "printed: the `base & {…}` intersection (type target), tsMeta (schema), type-argument escape (builders)",
	"SchemaChecks": "printed: classified per check field below",

	// Format machinery.
	"FormatAnnotation": "printed: leafFormat → TF brands / TypeFormat / TFT / rtFormat + rtFormatParams wire",

	// Refusals — no printed spelling exists, so carrying nodes report convert-unsupported-kind.
	"NonEnumerable": "refused: typeprint.CollectShape — @nonEnumerable has no conversion spelling yet",
	"DefaultVal":    "refused: parameterListText — a parameter default has no conversion spelling yet (escapes re-enter it and refuse too)",

	// Carried by the live name a reference prints.
	"Visibility": "byReference: class members never print; the referenced class carries them",
	"IsAbstract": "byReference: same — the live class name is the spelling",
	"IsStatic":   "byReference: same — the live class name is the spelling",
	"EnumVal":    "byReference: enums print their live name (enumSpelling); member names/values ride the referenced declaration",
	"Values":     "byReference: same enum node — the value list rides the referenced declaration",
	"ClassRef":   "byReference: classSpelling/liveSymbolName print the referenced constructor name; imports are managed",

	// Recomputed after conversion.
	"Overrides": "recomputed: registered at runtime keyed by the type id; conversion preserves the id, so the next resolve reattaches them",

	// Not populated by the projection today.
	"Description": "inert: reserved (v2) and never populated yet; populating it must come with printer carriage in the same change",

	// Derived passes' output (canonical.go excludes these too).
	"IsCircular":          "derived: cycle plumbing (the printers track cycles via the walk path); recomputed by the next resolve",
	"WrittenRule":         "derived: two key texts for an error message; the key and value nodes hold the type",
	"NotSupported":        "derived: recomputed by the next resolve",
	"Family":              "derived: recomputed by the next resolve",
	"IsSafeName":          "derived: a function of Name, which is printed",
	"Position":            "derived: the parent slice order carries it",
	"SafeUnionChildren":   "derived: serialize-time derivation of Children",
	"FixedOrder":          "derived: serialize-time derivation of Children",
	"UnionDiscriminators": "derived: serialize-time derivation of Children",
	"RefusedEnum":         "derived: names the enum in its build error; recomputed by the next resolve",

	// Authoring trail the names table supersedes.
	"TypeName":         "authoring: declaration names print from the run's names table, never from the node",
	"TypeArguments":    "authoring: the alias trail's arguments; structure already expanded into the compared slots",
	"Extends":          "authoring: heritage — the checker already merged members into Children",
	"ExtendsArguments": "authoring: same",
	"Implements":       "authoring: same",
}

// declarationDispositionByField overrides the base table for the declaration printer, checked against the type id.
// `notInID:` marks a field it leaves out because the id does (assertDeclIDs, the api-types Check).
var declarationDispositionByField = map[string]string{
	"NonEnumerable": "printed: the `/** @nonEnumerable */` tag (declTypePrinter)",
	"Visibility":    "printed: classModifiers spells private / protected; a typeless private member prints `private x`",
	"IsAbstract":    "printed: classModifiers and the `abstract class` head",
	"IsStatic":      "notInID: typeprint.CollectShape leaves static members out, as the class id does",
	"EnumVal":       "printed: expandEnumDecl prints every member and its value",
	"Values":        "printed: the same values expandEnumDecl prints from EnumVal",
	"ClassRef":      "printed: expandClassDecl's class name; a platform class spells through builtinRef",
	"TypeName":      "printed: the class, enum and recursive alias names, which a class or enum id includes",
	"IsCircular":    "derived: read by isRecursiveShape to print a recursive shape once, as a named alias",
}

var printerDispositionByCheck = map[string]string{
	"Contains":     "printed: contains/minContains/maxContains parts (structuralParts); stacked checks refuse",
	"PatternProps": "printed: the patternProperties part (structuralParts)",
	"PropNames":    "printed: the propertyNames part (structuralParts); stacked checks refuse",
}

func TestPrintersCoverRunType(t *testing.T) {
	check := func(table string, structType reflect.Type, dispositions map[string]string, compared map[string]bool, channels, legalCompared map[string]bool) {
		seen := map[string]bool{}
		for index := 0; index < structType.NumField(); index++ {
			fieldName := structType.Field(index).Name
			seen[fieldName] = true
			disposition, classified := dispositions[fieldName]
			if !classified {
				t.Errorf("%s: %s field %q has no printer disposition (print_coverage_test.go) — decide printed/refused/… before shipping it", table, structType.Name(), fieldName)
				continue
			}
			channel, _, wellFormed := strings.Cut(disposition, ": ")
			if !wellFormed || !channels[channel] {
				t.Errorf("%s: %s field %q: disposition %q must open with a known channel", table, structType.Name(), fieldName, disposition)
				continue
			}
			if compared[fieldName] && !legalCompared[channel] {
				t.Errorf("%s: %s field %q is COMPARED by the C6 projection but the printers classify it %q — compared information cannot be silently ignored", table, structType.Name(), fieldName, channel)
			}
		}
		for fieldName := range dispositions {
			if !seen[fieldName] {
				t.Errorf("%s: printer disposition names %q, which is not a %s field", table, fieldName, structType.Name())
			}
		}
	}
	runType := reflect.TypeOf(reflection.RunType{})
	check("convert", runType, printerDispositionByField, canonicalCompared, printerChannels, comparedChannels)
	check("convert", reflect.TypeOf(reflection.SchemaChecks{}), printerDispositionByCheck, canonicalChecksCompared, printerChannels, comparedChannels)
	declaration := map[string]string{}
	for fieldName, disposition := range printerDispositionByField {
		declaration[fieldName] = disposition
	}
	for fieldName, disposition := range declarationDispositionByField {
		if declaration[fieldName] == disposition {
			t.Errorf("declaration disposition of %q repeats the base table; drop the override", fieldName)
		}
		declaration[fieldName] = disposition
	}
	withNotInID := map[string]bool{"notInID": true}
	for channel := range printerChannels {
		withNotInID[channel] = true
	}
	legalDeclared := map[string]bool{"notInID": true}
	for channel := range comparedChannels {
		legalDeclared[channel] = true
	}
	check("declaration", runType, declaration, canonicalCompared, withNotInID, legalDeclared)
}

// printerKinds holds each kind's smallest node (nil: a bare one) and why the printers refuse it, empty when they print.
var printerKinds = map[reflection.ReflectionKind]struct {
	refusal string
	build   func() *reflection.RunType
}{
	reflection.KindNever:     {"", nil},
	reflection.KindAny:       {"", nil},
	reflection.KindUnknown:   {"", nil},
	reflection.KindVoid:      {"", nil},
	reflection.KindObject:    {"", nil},
	reflection.KindString:    {"", nil},
	reflection.KindNumber:    {"", nil},
	reflection.KindBoolean:   {"", nil},
	reflection.KindSymbol:    {"", nil},
	reflection.KindBigInt:    {"", nil},
	reflection.KindNull:      {"", nil},
	reflection.KindUndefined: {"", nil},
	reflection.KindRegexp:    {"", nil},
	reflection.KindFunction:  {"", nil},
	reflection.KindLiteral: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"}
	}},
	reflection.KindTemplateLiteral: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral,
			Literal: map[string]any{"templateLiteral": map[string]any{"texts": []any{"a"}, "placeholders": []any{}}}}
	}},
	reflection.KindPromise: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "promise", Kind: reflection.KindPromise, Child: kindArmString()}
	}},
	reflection.KindClass: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "class", Kind: reflection.KindClass, TypeName: "Box", ClassRef: &reflection.ClassRef{Name: "Box"}}
	}},
	reflection.KindEnum: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "enum", Kind: reflection.KindEnum, TypeName: "Color", EnumVal: map[string]any{"Red": "red"}}
	}},
	reflection.KindUnion: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "union", Kind: reflection.KindUnion,
			Children: []*reflection.RunType{kindArmString(), {ID: "num", Kind: reflection.KindNumber}}}
	}},
	reflection.KindArray: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "array", Kind: reflection.KindArray, Child: kindArmString()}
	}},
	reflection.KindObjectLiteral: {"", func() *reflection.RunType { return kindArmObject(reflection.KindProperty) }},
	reflection.KindTuple:         {"", func() *reflection.RunType { return kindArmTuple() }},
	reflection.KindTupleMember:   {"", func() *reflection.RunType { return kindArmTuple() }},
	reflection.KindParameter: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "fn", Kind: reflection.KindFunction,
			Parameters: []*reflection.RunType{{ID: "param", Kind: reflection.KindParameter, Name: "value", Child: kindArmString()}}}
	}},
	reflection.KindProperty:          {"", func() *reflection.RunType { return kindArmObject(reflection.KindProperty) }},
	reflection.KindPropertySignature: {"", func() *reflection.RunType { return kindArmObject(reflection.KindPropertySignature) }},
	reflection.KindMethod:            {"", func() *reflection.RunType { return kindArmObject(reflection.KindMethod) }},
	reflection.KindMethodSignature:   {"", func() *reflection.RunType { return kindArmObject(reflection.KindMethodSignature) }},
	reflection.KindCallSignature:     {"", func() *reflection.RunType { return kindArmObject(reflection.KindCallSignature) }},
	reflection.KindIndexSignature: {"", func() *reflection.RunType {
		return &reflection.RunType{ID: "indexed", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{ID: "index", Kind: reflection.KindIndexSignature, Index: kindArmString(), Child: kindArmString()}}}
	}},
	// Refused: the serializer never hands these to a printer.
	reflection.KindIntersection:  {"the serializer collapses every intersection", nil},
	reflection.KindEnumMember:    {"a member reference is its literal value, or an enum node without values", nil},
	reflection.KindRest:          {"a rest element is a tuple member or parameter flagged rest", nil},
	reflection.KindTypeParameter: {"the serializer resolves a type parameter before a printer sees it", nil},
	reflection.KindInfer:         {"the serializer resolves an `infer` before a printer sees it", nil},
}

func kindArmString() *reflection.RunType {
	return &reflection.RunType{ID: "str", Kind: reflection.KindString}
}

func kindArmObject(memberKind reflection.ReflectionKind) *reflection.RunType {
	member := &reflection.RunType{ID: "member", Kind: memberKind, Name: "value", IsSafeName: true}
	if memberKind == reflection.KindProperty || memberKind == reflection.KindPropertySignature {
		member.Child = kindArmString()
	}
	return &reflection.RunType{ID: "object", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{member}}
}

func kindArmTuple() *reflection.RunType {
	return &reflection.RunType{ID: "tuple", Kind: reflection.KindTuple,
		Children: []*reflection.RunType{{ID: "slot", Kind: reflection.KindTupleMember, Child: kindArmString()}}}
}

// TestPrinters_PrintOrRefuseEachKind: all three printers print each kind, or all refuse it as unsupported.
func TestPrinters_PrintOrRefuseEachKind(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		row, ok := printerKinds[kind]
		if !ok {
			t.Errorf("kind %d has no row in printerKinds: build its smallest node, or say why the printers refuse it", kind)
			continue
		}
		refused := row.refusal != ""
		build := row.build
		if build == nil {
			build = func() *reflection.RunType { return &reflection.RunType{ID: "bare", Kind: kind} }
		}
		printer := convert.NewDeclPrinter(func(string) *reflection.RunType { return nil })
		printed, err := printer.Print(build(), nil)
		text := printed.Text
		moduleText, _, moduleErr := convert.NewTypeModulePrinter(func(string) *reflection.RunType { return nil }).TypeModuleText(build())
		sourceText, sourceErr := convert.SourceText(build(), convert.TargetType)
		switch {
		case refused && err == nil:
			t.Errorf("kind %d is marked refused but printed %q", kind, text)
		case refused && !strings.Contains(err.Error(), "is not convertible yet"):
			t.Errorf("kind %d is refused with %q, not the unsupported-kind diagnostic", kind, err)
		case !refused && err != nil:
			t.Errorf("kind %d does not print: %v", kind, err)
		case refused != (moduleErr != nil):
			t.Errorf("kind %d: the type-module printer disagrees, printed %q, err %v", kind, moduleText, moduleErr)
		case refused != (sourceErr != nil):
			t.Errorf("kind %d: the convert type printer disagrees, printed %q, err %v", kind, sourceText, sourceErr)
		}
	}
}

// structuralParamKinds are the kinds that print their structural params; a never prints alone, any other refuses.
var structuralParamKinds = map[reflection.ReflectionKind]bool{
	reflection.KindArray: true, reflection.KindTuple: true, reflection.KindObject: true, reflection.KindObjectLiteral: true,
	reflection.KindFunction: true, reflection.KindPromise: true, reflection.KindRegexp: true, reflection.KindClass: true,
}

// structuralWrapper is the wrapper node takes for brand's params, "" when only the raw brand says them.
func structuralWrapper(node *reflection.RunType, brand string) string {
	switch {
	case brand == "formattedObject":
		return "TF.FormattedObject<"
	case brand == "formattedMap" && node.SubKind == reflection.SubKindMap:
		return "TF.FormattedMap<"
	case brand == "formattedSet" && node.SubKind == reflection.SubKindSet:
		return "TF.FormattedSet<"
	case brand == "formattedArray" && (node.Kind == reflection.KindArray || node.Kind == reflection.KindTuple ||
		node.Kind == reflection.KindClass && node.SubKind == reflection.SubKindNone):
		return "TF.FormattedArray<"
	}
	return ""
}

// TestPrinters_NeverDropStructuralParams: a kind's params print in its own wrapper or as the raw brand, or are refused.
func TestPrinters_NeverDropStructuralParams(t *testing.T) {
	brands := map[string]map[string]any{
		"formattedObject": {"minProperties": 1.0},
		"formattedArray":  {"minItems": 1.0},
		"formattedSet":    {"minItems": 1.0},
		"formattedMap":    {"minItems": 1.0},
	}
	argument := func(id string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindParameter, Child: kindArmString()}
	}
	builds := map[string]func() *reflection.RunType{
		"map": func() *reflection.RunType {
			return &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap,
				Arguments: []*reflection.RunType{argument("key"), argument("value")}}
		},
		"set": func() *reflection.RunType {
			return &reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet,
				Arguments: []*reflection.RunType{argument("item")}}
		},
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		build := printerKinds[kind].build
		if build == nil || build().Kind != kind {
			// A member kind's row builds its container, which has its own row.
			build = func() *reflection.RunType { return &reflection.RunType{ID: "bare", Kind: kind} }
		}
		builds[fmt.Sprintf("kind %d", kind)] = build
	}
	for label, build := range builds {
		for brand, params := range brands {
			node := build()
			kind := node.Kind
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: brand, Params: params}
			wrapper := structuralWrapper(node, brand)
			printed, err := convert.NewDeclPrinter(func(string) *reflection.RunType { return nil }).Print(node, nil)
			sourceText, sourceErr := convert.SourceText(node, convert.TargetType)
			for _, result := range []struct {
				text string
				err  error
			}{{printed.Text, err}, {sourceText, sourceErr}} {
				switch {
				case kind == reflection.KindNever:
					if result.err != nil || result.text != "never" {
						t.Errorf("a never prints alone, got %q, %v", result.text, result.err)
					}
				case structuralParamKinds[kind]:
					suffix := ": 1}>"
					if wrapper == "" {
						suffix = " & TF.StructuralBrand<'" + brand + "', {minItems: 1}>"
					}
					if result.err != nil || !strings.HasPrefix(result.text, wrapper) || !strings.HasSuffix(result.text, suffix) {
						t.Errorf("%s must print its %s params as %s…%s, got %q, %v", label, brand, wrapper, suffix, result.text, result.err)
					}
				case result.err == nil || !strings.Contains(result.err.Error(), "convertible"):
					t.Errorf("%s must refuse its %s params, got %q, %v", label, brand, result.text, result.err)
				}
			}
		}
	}
}

// TestBuilderVisitor_EveryKindHasARow: "" means the kind is refused as unsupported.
// A function gets a return, which builders spell and the type printers may leave out.
func TestBuilderVisitor_EveryKindHasARow(t *testing.T) {
	const object, method = "RT.object({value: TF.string()})", "getRunType<{value(): void}>()"
	tuple := "RT.tuple({required: [TF.string()]})"
	rows := map[reflection.ReflectionKind]string{
		reflection.KindNever: "RT.never()", reflection.KindAny: "RT.any()", reflection.KindUnknown: "RT.unknown()",
		reflection.KindVoid: "RT.void()", reflection.KindObject: "getRunType<object>()", reflection.KindString: "TF.string()",
		reflection.KindNumber: "TF.number()", reflection.KindBoolean: "RT.boolean()", reflection.KindSymbol: "RT.symbol()",
		reflection.KindBigInt: "TF.bigInt()", reflection.KindNull: "RT.literal(null)",
		reflection.KindUndefined: "RT.literal(undefined)", reflection.KindRegexp: "RT.regexp()",
		reflection.KindLiteral: "RT.literal('a')", reflection.KindTemplateLiteral: "getRunType<`a`>()",
		reflection.KindFunction: "RT.func()", reflection.KindPromise: "RT.promise(TF.string())",
		reflection.KindParameter: "RT.func({params: [RT.slot('value', TF.string())], ret: RT.void()})",
		reflection.KindClass:     "RT.classType(Box)", reflection.KindEnum: "getRunType<Color>()",
		reflection.KindUnion: "RT.union([TF.number(), TF.string()])", reflection.KindArray: "RT.array(TF.string())",
		reflection.KindTuple: tuple, reflection.KindTupleMember: tuple, reflection.KindObjectLiteral: object,
		reflection.KindProperty: object, reflection.KindPropertySignature: object, reflection.KindMethod: method,
		reflection.KindMethodSignature: method, reflection.KindCallSignature: "getRunType<{(): void}>()",
		reflection.KindIndexSignature: "RT.record(TF.string())",
		reflection.KindIntersection:   "", reflection.KindEnumMember: "", reflection.KindRest: "",
		reflection.KindTypeParameter: "", reflection.KindInfer: "",
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		build := printerKinds[kind].build
		if build == nil {
			build = func() *reflection.RunType { return &reflection.RunType{ID: "bare", Kind: kind} }
		}
		node := build()
		if node.Kind == reflection.KindFunction {
			node.Return = &reflection.RunType{Kind: reflection.KindVoid}
		}
		text, err := convert.SourceText(node, convert.TargetBuilders)
		switch {
		case want == "" && (err == nil || !strings.Contains(err.Error(), "is not convertible yet")):
			t.Errorf("kind %d should refuse as unsupported, printed %q (err %v)", kind, text, err)
		case want != "" && (err != nil || text != want):
			t.Errorf("kind %d printed %q (err %v), want %q", kind, text, err, want)
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}

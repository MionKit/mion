package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"regexp"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// typedOutput reads the typed-scope workarounds the static signature tables apply: they are the same in every typed build.
var typedOutput = target.MustNew(constants.TargetJS, constants.EmitTS, false)

// tsMark brackets a TS-only fragment in emitted text: JsText drops the whole span, TsText keeps its content.
// jsquote escapes every C0 control, so a quoted user literal never carries the raw byte.
const tsMark = "\x02"

// tsAnn marks text as TS-only; empty unless the walker renders typed output, so untyped output never holds a mark.
func (w *Walker) tsAnn(text string) string {
	return tsAnnIf(w != nil && w.Typed, text)
}

// tsAnnIf marks text when typed, for renderers with no walker.
func tsAnnIf(typed bool, text string) string {
	if !typed || text == "" {
		return ""
	}
	return tsMark + text + tsMark
}

// JsText drops every marked span, giving back the plain JS the code slot ships.
func JsText(text string) string {
	if !strings.Contains(text, tsMark) {
		return text
	}
	var out strings.Builder
	parts := strings.Split(text, tsMark)
	for i, part := range parts {
		if i%2 == 0 {
			out.WriteString(part)
		}
	}
	return out.String()
}

// TsText keeps the marked spans' content, giving the typed factory text.
func TsText(text string) string {
	return strings.ReplaceAll(text, tsMark, "")
}

// TypeRef is the name a typed module gives the printed type of runtype id.
func TypeRef(typeID string) string {
	return constants.TypeRefPrefix + typeID
}

// WireTypeRef is the name a typed module gives the JSON wire type of runtype id.
func WireTypeRef(typeID string) string {
	return constants.WireTypeRefPrefix + typeID
}

// TypeRefsIn lists the type ids a typed entry's text names: its own, its deps', and any inlined T_<id> locals.
func TypeRefsIn(key string, deps []string, text string) []string {
	ids := prefixedRefsIn(text, constants.TypeRefPrefix)
	for _, candidate := range append([]string{key}, deps...) {
		typeID := KeyTypeID(candidate)
		if typeID != "" && !slices.Contains(ids, typeID) && spellsIdentifier(text, TypeRef(typeID)) {
			ids = append(ids, typeID)
		}
	}
	return ids
}

// WireTypeRefsIn lists the type ids whose JSON wire type `W_<id>` text names as a standalone identifier.
func WireTypeRefsIn(text string) []string {
	return prefixedRefsIn(text, constants.WireTypeRefPrefix)
}

// innerParamAnn matches text ending in an inner or ctx fn's parameter list: `function f(v: `, `function(v: X, e0?: `.
var innerParamAnn = regexp.MustCompile(`function\s*[\w$]*\((?:[\w$]+\??:\s*[^():,]+,\s*)*[\w$]+\??:\s*$`)

// StripWireTypeRef degrades standalone `W_<id>` refs to `unknown` (`any` on object-literal accumulators and inner
// function parameters) and drops ` as W_<id>` casts; under scriptc only an unprintable-wire bug reaches it.
func StripWireTypeRef(text, typeID string) string {
	wireName := WireTypeRef(typeID)
	if !strings.Contains(text, wireName) {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], wireName)
		if index < 0 {
			out.WriteString(text[offset:])
			break
		}
		start := offset + index
		end := start + len(wireName)
		standalone := (start == 0 || !isIdentPart(text[start-1])) && (end == len(text) || !isIdentPart(text[end]))
		if !standalone {
			out.WriteString(text[offset:end])
			offset = end
			continue
		}
		rest := strings.TrimLeft(text[end:], " ")
		if start-offset >= len(" as ") && text[start-len(" as "):start] == " as " {
			out.WriteString(text[offset : start-len(" as ")])
		} else if (strings.HasPrefix(rest, "=") && (strings.HasPrefix(strings.TrimLeft(rest[1:], " "), "{") || strings.HasPrefix(strings.TrimLeft(rest[1:], " "), "["))) ||
			innerParamAnn.MatchString(lastBytes(lastBytes(out.String(), 200)+lastBytes(text[offset:start], 200), 200)) {
			// Accumulators take keyed writes or `.push`, inner bodies read keys past an `object` guard: both fail on `unknown`.
			out.WriteString(text[offset:start])
			out.WriteString("any")
		} else {
			out.WriteString(text[offset:start])
			out.WriteString("unknown")
		}
		offset = end
	}
	return out.String()
}

// lastBytes is text's last n bytes: StripWireTypeRef reads back past an earlier rewrite in the same parameter list.
func lastBytes(text string, n int) string {
	return text[max(0, len(text)-n):]
}

func prefixedRefsIn(text, prefix string) []string {
	var ids []string
	for offset := 0; ; {
		index := strings.Index(text[offset:], prefix)
		if index < 0 {
			return ids
		}
		start := offset + index
		if start > 0 && isIdentPart(text[start-1]) {
			offset = start + len(prefix)
			continue
		}
		end := start + len(prefix)
		for end < len(text) && isIdentPart(text[end]) {
			end++
		}
		id := text[start+len(prefix) : end]
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
		offset = end
	}
}

// spellsIdentifier reports name standing alone in text, not as part of a longer identifier on either side.
func spellsIdentifier(text, name string) bool {
	for offset := 0; ; {
		index := strings.Index(text[offset:], name)
		if index < 0 {
			return false
		}
		start := offset + index
		end := start + len(name)
		if (start == 0 || !isIdentPart(text[start-1])) && (end == len(text) || !isIdentPart(text[end])) {
			return true
		}
		offset = end
	}
}

// tsSignature is one family's typed fn shape; `%T` stands for the root's TypeRef, `%W` for WireTypeRef, and an encoder's
// `%I` / `%O` for its input and wire (typeRefs).
type tsSignature struct {
	// params is the outer parameter list, as callers see the fn.
	params string
	// innerArgs types the inner declaration's parameters by position, matching the emitter's Args.
	innerArgs []string
	// result is the outer fn type's return type.
	result string
	// loose marks a transform family: its any-typed body cannot meet a precise result (a `never` one rejects even
	// `any`), so the inner declaration returns `any` and the factory casts it to the outer fn type.
	loose bool
}

var (
	sigValidate      = tsSignature{params: "(v: unknown)", innerArgs: []string{"any"}, result: "v is %T"}
	sigValidateTyped = tsSignature{params: "(v: %T)", innerArgs: []string{"%T"}, result: "boolean"}
	sigErrors        = tsSignature{
		params:    "(v: unknown, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[])",
		innerArgs: []string{"any", "RTValidationErrorPathSegment[]", "RTValidationError[]"},
		result:    "RTValidationError[]",
	}
	sigErrorsTyped = tsSignature{
		params:    "(v: %T, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[])",
		innerArgs: []string{"%T", "RTValidationErrorPathSegment[]", "RTValidationError[]"},
		result:    "RTValidationError[]",
	}
	sigSameType     = tsSignature{params: "(v: %T)", innerArgs: []string{"%T"}, result: "%T"}
	sigToJson       = tsSignature{params: "(v: %I)", innerArgs: []string{"any"}, result: "unknown"}
	sigToJsonClone  = tsSignature{params: "(v: %I)", innerArgs: []string{"%I"}, result: "%O"}
	sigFromJson     = tsSignature{params: "(v: unknown)", innerArgs: []string{"any"}, result: "%T", loose: true}
	sigFromWire     = tsSignature{params: "(v: %W)", innerArgs: []string{"%W"}, result: "%T"}
	sigEncoder      = tsSignature{params: "(v: %I)", innerArgs: []string{"%I"}, result: "string | undefined"}
	sigEncoderLoose = tsSignature{params: "(v: %I)", innerArgs: []string{"any"}, result: "string | undefined", loose: true}
	sigDecoder      = tsSignature{params: "(s: string)", innerArgs: []string{"string"}, result: "%T"}
	sigDecoderLoose = tsSignature{params: "(s: string)", innerArgs: []string{"string"}, result: "%T", loose: true}
	// The schema fn ignores its walker arg slot: an optional `undefined` keeps it off scriptc's dynamic tier.
	// recursive-json-union-literal keeps it loose.
	sigJsonSchema = tsSignature{params: "()", innerArgs: []string{"?undefined"}, result: "JsonSchemaDoc", loose: typedOutput.LooseJsonSchemaBuilder()}
	sigClassName  = tsSignature{params: "(v: %T)", innerArgs: []string{"%T"}, result: "string | null"}
)

// familySignatures maps every emitted family tag to its signature; TestTsSignature_EveryFamilyHasARow pins the coverage.
var familySignatures = map[string]tsSignature{
	"val": sigValidate, "vst": sigValidate, "vuk": sigValidate,
	"verr": sigErrors, "vest": sigErrors, "veuk": sigErrors,
	"ruk": sigSameType, "ruks": sigSameType, "rukr": sigSameType, "fmt": sigSameType,
	"pj": sigToJson, "pjs": sigToJsonClone, "cj": sigToJson,
	"rj": sigFromJson, "rjs": sigFromJson, "cjr": sigFromJson,
	"jeCL": sigEncoder, "jeMU": sigEncoderLoose, "jeCO": sigEncoderLoose,
	"jdCL": sigDecoder, "jdMU": sigDecoderLoose, "jdCO": sigDecoderLoose,
	"jsc": sigJsonSchema,
	"csr": sigClassName,
	"prs": sigFromJson, "prst": sigFromJson, "pruk": sigFromJson,
	"prm": sigFromJson, "prmt": sigFromJson, "prmk": sigFromJson,
	"prc": sigFromJson, "prck": sigFromJson,
	"jpCL": sigDecoder, "jpCLS": sigDecoder, "jpCLU": sigDecoder,
	"jpMU": sigDecoderLoose, "jpMUS": sigDecoderLoose, "jpMUU": sigDecoderLoose,
	"jpCO": sigDecoderLoose, "jpCOU": sigDecoderLoose,
}

func signatureFor(tag string) (tsSignature, bool) {
	sig, ok := familySignatures[tag]
	return sig, ok
}

func signatureForVariant(tag string, typedInput bool) (tsSignature, bool) {
	if typedInput {
		switch tag {
		case "val", "vst", "vuk":
			return sigValidateTyped, true
		case "verr", "vest", "veuk":
			return sigErrorsTyped, true
		case "rjs", "prs", "prst", "pruk":
			return sigFromWire, true
		}
	}
	return signatureFor(tag)
}

// typeRefs fills a signature's placeholders: an encoder's input and wire differ from T_<id> / W_<id> only under
// fixedTuples, where a root tuple slot takes a batch `null` placeholder (placeholderRefs).
type typeRefs struct {
	id    string
	input string
	wire  string
}

func refsOf(typeID string) typeRefs {
	return typeRefs{id: typeID, input: TypeRef(typeID), wire: WireTypeRef(typeID)}
}

func withType(text, typeID string) string {
	return withRefs(text, refsOf(typeID))
}

func withRefs(text string, refs typeRefs) string {
	text = strings.ReplaceAll(text, "%T", TypeRef(refs.id))
	text = strings.ReplaceAll(text, "%W", WireTypeRef(refs.id))
	text = strings.ReplaceAll(text, "%I", refs.input)
	return strings.ReplaceAll(text, "%O", refs.wire)
}

// FnType is the outer fn type of family tag over typeID, empty for an unknown tag.
func FnType(tag, typeID string) string {
	return FnTypeFor(tag, typeID, false)
}

// FnTypeFor is FnType parameterized by whether the validator uses typedInput.
func FnTypeFor(tag, typeID string, typedInput bool) string {
	return fnTypeOf(tag, refsOf(typeID), typedInput)
}

func fnTypeOf(tag string, refs typeRefs, typedInput bool) string {
	sig, ok := signatureForVariant(tag, typedInput)
	if !ok {
		return ""
	}
	return withRefs(sig.params+" => "+sig.result, refs)
}

// innerArgType types the inner declaration's argument at index, empty past the signature's list.
func innerArgType(tag string, refs typeRefs, typedInput bool, index int) string {
	sig, ok := signatureForVariant(tag, typedInput)
	if !ok || index >= len(sig.innerArgs) {
		return ""
	}
	return withRefs(sig.innerArgs[index], refs)
}

// paramAnnotation turns a `?` prefix on argType into an optional parameter.
func paramAnnotation(argType string) string {
	if optional, ok := strings.CutPrefix(argType, "?"); ok {
		return "?: " + optional
	}
	return ": " + argType
}

// innerResult is the inner declaration's return type over typeID, empty for an unknown tag.
func innerResult(tag, typeID string) string {
	return innerResultFor(tag, refsOf(typeID), false)
}

func innerResultFor(tag string, refs typeRefs, typedInput bool) string {
	sig, ok := signatureForVariant(tag, typedInput)
	if !ok {
		return ""
	}
	if sig.loose {
		return "any"
	}
	return withRefs(sig.result, refs)
}

// closureTypes is the factory's typed `utl` parameter, return type and inner-fn cast for family tag over typeID.
func closureTypes(typed bool, tag, typeID string) ClosureTypes {
	return closureTypesFor(typed, tag, refsOf(typeID), false)
}

func closureTypesFor(typed bool, tag string, refs typeRefs, typedInput bool) ClosureTypes {
	types := ClosureTypes{Utl: tsAnnIf(typed, ": RTUtils")}
	if fnType := fnTypeOf(tag, refs, typedInput); fnType != "" {
		types.Result = tsAnnIf(typed, ": "+fnType)
		types.ReturnCast = tsAnnIf(typed, returnCast(tag, refs, typedInput))
	}
	return types
}

// returnCast is the TS-only cast a loose family's factory applies to the inner fn it returns, empty otherwise.
func returnCast(tag string, refs typeRefs, typedInput bool) string {
	if sig, ok := signatureForVariant(tag, typedInput); ok && sig.loose {
		return " as unknown as " + fnTypeOf(tag, refs, typedInput)
	}
	return ""
}

// keyFamily decodes a `<fnHash>_<typeId>` cache key, empty for any other key.
func keyFamily(key string) (tag, typeID string, typedInput bool) {
	if len(key) <= operations.FnHashLen+1 || key[operations.FnHashLen] != '_' {
		return "", "", false
	}
	variant, ok := operations.VariantForFnHash(key[:operations.FnHashLen])
	if !ok {
		return "", "", false
	}
	tag = variant.Op.FamilyTag
	if tag == "" {
		tag, _ = constants.JsonCompositeTag(variant.Op.Name, variant.Strategy)
	}
	if _, known := signatureFor(tag); !known {
		return "", "", false
	}
	return tag, key[operations.FnHashLen+1:], slices.Contains(variant.Options, constants.TypedInputOption)
}

// looseLookupTags are the mutate and compact families, whose dep lookups stay untyped until their own wire work lands.
var looseLookupTags = map[string]bool{
	"pj": true, "cj": true, "jeMU": true, "jeCO": true, "jdMU": true, "jdCO": true,
	"jpMU": true, "jpMUS": true, "jpMUU": true, "jpCO": true, "jpCOU": true,
}

// Untyped `pth` / `er` (typed-array-copied-into-untyped-call; guards: overrides, validationErrorPaths, nested_order bench).
var errorCollectorTags = map[string]bool{"verr": true, "vest": true, "veuk": true}

// KeyLookupType types a dep lookup with the child's own signature so scriptc keeps nested deps on its static tier.
func KeyLookupType(key string) string {
	_, typeID, _ := keyFamily(key)
	return keyLookupTypeOf(key, refsOf(typeID))
}

// keyLookupTypeOf is KeyLookupType with the encoder input and wire of the key's own type.
func keyLookupTypeOf(key string, refs typeRefs) string {
	tag, _, typedInput := keyFamily(key)
	sig, ok := signatureForVariant(tag, typedInput)
	if !ok {
		return ""
	}
	if looseLookupTags[tag] {
		return "(v: any, ...rest: any[]) => " + withRefs(sig.result, refs)
	}
	if typedOutput.UntypedErrorCollectors() && errorCollectorTags[tag] {
		input := "unknown"
		if typedInput {
			input = "%T"
		}
		return withRefs("(v: "+input+", ...rest: any[]) => "+sig.result, refs)
	}
	return withRefs(sig.params+" => "+sig.result, refs)
}

// KeyTypeID is the runtype id a `<fnHash>_<typeId>` cache key names, empty for any other key.
func KeyTypeID(key string) string {
	_, typeID, _ := keyFamily(key)
	return typeID
}

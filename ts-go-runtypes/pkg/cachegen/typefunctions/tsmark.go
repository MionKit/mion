package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// typedOutput: the static signature tables read typed-scope workarounds, the same in every typed build.
var typedOutput = target.TypedOutput()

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

// tsSpan is tsAnn for a span that spells a type name: parts are codenode.Code's, untyped output gets no node.
func (w *Walker) tsSpan(parts ...any) *codenode.Node {
	return tsSpanIf(w != nil && w.Typed, parts...)
}

func tsSpanIf(typed bool, parts ...any) *codenode.Node {
	if !typed {
		return nil
	}
	var span codenode.Builder
	span.Text(tsMark)
	span.Add(parts...)
	span.Text(tsMark)
	return span.Done()
}

// named is name's leaf, for a tsSpan; nil outside typed output, which spells none.
func (w *Walker) named(name codenode.TypeName) *codenode.Node {
	if w == nil || !w.Typed {
		return nil
	}
	return codenode.Named(name)
}

// valueRef is typeID's T_<id> leaf, as named.
func (w *Walker) valueRef(typeID string) *codenode.Node {
	return w.named(valueName(typeID))
}

func valueName(typeID string) codenode.TypeName {
	return codenode.TypeName{Module: codenode.ValueType, ID: typeID}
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

// CompactTypeRefsIn lists the type ids whose compact JSON wire type `C_<id>` text names as a standalone identifier.
func CompactTypeRefsIn(text string) []string {
	return prefixedRefsIn(text, constants.CompactTypeRefPrefix)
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

// typeSlot is the name a signature row leaves for the root to fill (typeRefs).
type typeSlot uint8

const (
	noSlot typeSlot = iota
	rootValue
	rootWire
	rootCompact
	// The encoder slots differ from the root's own names only under fixedTuples (placeholderRefs).
	encoderInput
	encoderWire
	encoderCompact
)

// rowType is one type of a signature row: its text, then its slot's name.
type rowType struct {
	text string
	slot typeSlot
}

var (
	rowAny       = rowType{text: "any"}
	rowUnknown   = rowType{text: "unknown"}
	rowNever     = rowType{text: "never"}
	rowUndefined = rowType{text: "undefined"}
	rowString    = rowType{text: "string"}
	rowErrorPath = rowType{text: "RTValidationErrorPathSegment[]"}
	rowErrorList = rowType{text: "RTValidationError[]"}
	rowValue     = rowType{slot: rootValue}
	rowWire      = rowType{slot: rootWire}
	rowCompact   = rowType{slot: rootCompact}
	rowInput     = rowType{slot: encoderInput}
)

// anyRest are the further parameters of a lookup that types only the first.
const anyRest = ", ...rest: any[]"

// tsSignature is one family's typed fn shape.
type tsSignature struct {
	// param and input are the outer fn's first parameter, as callers see it; param is "" for a fn that takes none.
	param string
	input rowType
	// more is its further parameters, comma first.
	more string
	// innerArgs types the inner declaration's parameters by position, matching the emitter's Args.
	innerArgs []rowType
	// optionalArgs makes the inner declaration's parameters optional.
	optionalArgs bool
	// result is the outer fn type's return type.
	result rowType
	// loose marks a transform family: its any-typed body cannot meet a precise result (a `never` one rejects even
	// `any`), so the inner declaration returns `any` and the factory casts it to the outer fn type.
	loose bool
	// ctxFnAnn is a hoisted ctxFn's return annotation, "" for none.
	ctxFnAnn string
}

const errorParams = ", pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]"

var (
	sigValidate      = tsSignature{param: "v", input: rowUnknown, innerArgs: []rowType{rowAny}, result: rowType{text: "v is ", slot: rootValue}}
	sigValidateTyped = tsSignature{param: "v", input: rowValue, innerArgs: []rowType{rowValue}, result: rowType{text: "boolean"}, ctxFnAnn: ": boolean"}
	sigErrors        = tsSignature{param: "v", input: rowUnknown, more: errorParams,
		innerArgs: []rowType{rowAny, rowErrorPath, rowErrorList}, result: rowErrorList}
	sigErrorsTyped = tsSignature{param: "v", input: rowValue, more: errorParams,
		innerArgs: []rowType{rowValue, rowErrorPath, rowErrorList}, result: rowErrorList, ctxFnAnn: ": any"}
	sigSameType      = tsSignature{param: "v", input: rowValue, innerArgs: []rowType{rowValue}, result: rowValue}
	sigToJson        = tsSignature{param: "v", input: rowInput, innerArgs: []rowType{rowAny}, result: rowUnknown}
	sigToJsonClone   = tsSignature{param: "v", input: rowInput, innerArgs: []rowType{rowInput}, result: rowType{slot: encoderWire}}
	sigToJsonCompact = tsSignature{param: "v", input: rowInput, innerArgs: []rowType{rowInput}, result: rowType{slot: encoderCompact}}
	sigFromJson      = tsSignature{param: "v", input: rowUnknown, innerArgs: []rowType{rowAny}, result: rowValue, loose: true}
	sigFromWire      = tsSignature{param: "v", input: rowWire, innerArgs: []rowType{rowWire}, result: rowValue}
	sigFromCompact   = tsSignature{param: "v", input: rowCompact, innerArgs: []rowType{rowCompact}, result: rowValue}
	sigEncoder       = tsSignature{param: "v", input: rowInput, innerArgs: []rowType{rowInput}, result: rowType{text: "string | undefined"}}
	sigEncoderLoose  = tsSignature{param: "v", input: rowInput, innerArgs: []rowType{rowAny}, result: rowType{text: "string | undefined"}, loose: true}
	sigDecoder       = tsSignature{param: "s", input: rowString, innerArgs: []rowType{rowString}, result: rowValue}
	sigDecoderLoose  = tsSignature{param: "s", input: rowString, innerArgs: []rowType{rowString}, result: rowValue, loose: true}
	// The schema fn ignores its walker arg slot: an optional `undefined` keeps it off scriptc's dynamic tier.
	// recursive-json-union-literal keeps it loose.
	sigJsonSchema = tsSignature{innerArgs: []rowType{{text: "undefined"}}, optionalArgs: true, result: rowType{text: "JsonSchemaDoc"},
		loose: typedOutput.LooseJsonSchemaBuilder()}
	sigClassName = tsSignature{param: "v", input: rowValue, innerArgs: []rowType{rowValue}, result: rowType{text: "string | null"}}
)

// familySignatures maps every emitted family tag to its signature; TestTsSignature_EveryFamilyHasARow pins the coverage.
var familySignatures = map[string]tsSignature{
	"val": sigValidate, "vst": sigValidate, "vuk": sigValidate,
	"verr": sigErrors, "vest": sigErrors, "veuk": sigErrors,
	"ruk": sigSameType, "ruks": sigSameType, "rukr": sigSameType, "fmt": sigSameType,
	"pj": sigToJson, "pjs": sigToJsonClone, "cj": sigToJsonCompact,
	"rj": sigFromJson, "rjs": sigFromJson, "cjr": sigFromJson,
	"jeCL": sigEncoder, "jeMU": sigEncoderLoose, "jeCO": sigEncoder,
	"jdCL": sigDecoder, "jdMU": sigDecoderLoose, "jdCO": sigDecoder,
	"jsc": sigJsonSchema,
	"csr": sigClassName,
	"prs": sigFromJson, "prst": sigFromJson, "pruk": sigFromJson,
	"prm": sigFromJson, "prmt": sigFromJson, "prmk": sigFromJson,
	"prc": sigFromJson, "prck": sigFromJson,
	"jpCL": sigDecoder, "jpCLS": sigDecoder, "jpCLU": sigDecoder,
	"jpMU": sigDecoderLoose, "jpMUS": sigDecoderLoose, "jpMUU": sigDecoderLoose,
	"jpCO": sigDecoder, "jpCOU": sigDecoder,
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
		case "cjr", "prc", "prck":
			return sigFromCompact, true
		}
	}
	return signatureFor(tag)
}

// typeRefs fills a signature's slots: an encoder's input and wires differ from T_<id> / W_<id> / C_<id> only
// under fixedTuples, where a root tuple slot takes a batch `null` placeholder (placeholderRefs); nil is no difference.
type typeRefs struct {
	id      string
	input   *codenode.Node
	wire    *codenode.Node
	compact *codenode.Node
}

func refsOf(typeID string) typeRefs {
	return typeRefs{id: typeID}
}

func (refs typeRefs) typeOf(row rowType) *codenode.Node {
	var code codenode.Builder
	refs.addType(&code, row)
	return code.Done()
}

func (refs typeRefs) addType(code *codenode.Builder, row rowType) {
	code.Text(row.text)
	code.Node(refs.nameIn(row.slot))
}

func (refs typeRefs) nameIn(slot typeSlot) *codenode.Node {
	switch slot {
	case noSlot:
		return nil
	case rootValue:
		return codenode.Named(valueName(refs.id))
	case rootWire:
		return codenode.Named(codenode.TypeName{Module: codenode.WireType, ID: refs.id})
	case rootCompact:
		return codenode.Named(codenode.TypeName{Module: codenode.CompactType, ID: refs.id})
	case encoderInput:
		if refs.input == nil {
			return refs.nameIn(rootValue)
		}
		return refs.input
	case encoderWire:
		if refs.wire == nil {
			return refs.nameIn(rootWire)
		}
		return refs.wire
	case encoderCompact:
		if refs.compact == nil {
			return refs.nameIn(rootCompact)
		}
		return refs.compact
	}
	panic("unreachable")
}

// fnType is a typed span of the outer fn type, `(v: T_<id>) => W_<id>`, between before and after.
func (sig tsSignature) fnType(before string, refs typeRefs, after string) *codenode.Node {
	var code codenode.Builder
	code.Text(tsMark, before, "(")
	if sig.param != "" {
		code.Text(sig.param, ": ")
		refs.addType(&code, sig.input)
		code.Text(sig.more)
	}
	code.Text(") => ")
	refs.addType(&code, sig.result)
	code.Text(after, tsMark)
	return code.Done()
}

// TakesUnknown reports the fn of family tag reads an untyped value.
func TakesUnknown(tag string, typedInput bool) bool {
	sig, ok := signatureForVariant(tag, typedInput)
	return ok && sig.input == rowUnknown
}

// innerArg is the inner declaration's argument type at index, false past the signature's list.
func (sig tsSignature) innerArg(index int) (rowType, bool) {
	if index >= len(sig.innerArgs) {
		return rowType{}, false
	}
	return sig.innerArgs[index], true
}

// innerResult is the inner declaration's return type.
func (sig tsSignature) innerResult() rowType {
	if sig.loose {
		return rowAny
	}
	return sig.result
}

// closureTypes are the factory's typed `utl` parameter, return type and inner-fn cast; an unknown family types `utl` alone.
func closureTypes(typed bool, tag string, refs typeRefs, typedInput bool) ClosureTypes {
	if !typed {
		return ClosureTypes{}
	}
	types := ClosureTypes{Utl: textNode(tsAnnIf(true, ": RTUtils"))}
	if sig, ok := signatureForVariant(tag, typedInput); ok {
		types.Result = sig.fnType(": ", refs, "")
		if sig.loose {
			types.ReturnCast = sig.fnType(" as unknown as ", refs, "")
		}
	}
	return types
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

// looseLookupTags are the mutate families: their in-place wire has no type to look a dep up by.
var looseLookupTags = map[string]bool{
	"pj": true, "jeMU": true, "jdMU": true, "jpMU": true, "jpMUS": true, "jpMUU": true,
}

// Untyped `pth` / `er` (typed-array-copied-into-untyped-call; guards: overrides, validationErrorPaths, nested_order bench).
var errorCollectorTags = map[string]bool{"verr": true, "vest": true, "veuk": true}

// lookupSignature types a dep lookup with the child's own signature so scriptc keeps nested deps on its static tier.
func lookupSignature(key string) (tsSignature, bool) {
	tag, _, typedInput := keyFamily(key)
	sig, ok := signatureForVariant(tag, typedInput)
	if looseLookupTags[tag] {
		sig.param, sig.input, sig.more = "v", rowAny, anyRest
	} else if typedOutput.UntypedErrorCollectors() && errorCollectorTags[tag] {
		sig.more = anyRest
	}
	return sig, ok
}

// neverWire is the lookup of a child no value is ever written to (wireIsNever): its wire input becomes unknown, which
// takes whatever the caller read, and scriptc keeps the caller on its static tier, where `any` would not.
func (sig tsSignature) neverWire() tsSignature {
	if sig.input == rowWire || sig.input == rowCompact {
		sig.input = rowUnknown
	}
	return sig
}

// compactWireTags are the families that read or write the compact wire, so their wire type is C_<id>.
var compactWireTags = map[string]bool{
	"cj": true, "cjr": true, "prc": true, "prck": true, "jeCO": true, "jdCO": true, "jpCO": true, "jpCOU": true,
}

// familyWireForm is the wire family tag reads or writes.
func familyWireForm(tag string) wireForm {
	if compactWireTags[tag] {
		return wireCompact
	}
	return wireKeyed
}

// familyWireName names typeID's wire type in tag's wire form: W_<id> or C_<id>.
func familyWireName(tag, typeID string) codenode.TypeName {
	if familyWireForm(tag) == wireCompact {
		return codenode.TypeName{Module: codenode.CompactType, ID: typeID}
	}
	return codenode.TypeName{Module: codenode.WireType, ID: typeID}
}

// KeyTypeID is the runtype id a `<fnHash>_<typeId>` cache key names, empty for any other key.
func KeyTypeID(key string) string {
	_, typeID, _ := keyFamily(key)
	return typeID
}

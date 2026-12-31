// Package schemadoc is the shared leaf for RunTypes' JSON-Schema spellings: the format-family roster
// and the pure keyword-rendering helpers both the convert printer (pkg/convert, `--to json-schema`)
// and the runtime document renderer (render.go, the `jsc` cache family) read, so the mapping can never
// drift between them. Rendering emits JS object-literal source with single-quoted strings (the authoring
// form's spelling, byte-compatible with oxfmt), which both consumers embed verbatim.
package schemadoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// FormatFamily describes one format family: the reflected annotation name, its `TF` value-first builder
// and type-first brand alias.
type FormatFamily struct {
	BuilderFn string
	TypeAlias string
	// BigintParams marks a family whose param VALUES are bigints: they print as `485n` literals and can
	// never ride `rtFormat` (JSON cannot carry a bigint), so the schema target embeds the brand instead.
	BigintParams bool
	// Exact marks a preset family whose builder/alias merge NON-EMPTY defaults: the pretty spelling cannot
	// be proven identical to the annotation, so type/builder targets use the exact TypeFormat constructor.
	Exact bool
	// Base is the exact constructor's base-type spelling.
	Base string
	// Temporal marks the FormatTemporalX families: they live on the `@mionjs/run-types/formats/temporal`
	// subpath (`TFT`), and the schema target embeds the brand (the door keeps Temporal out of rtFormat).
	Temporal bool
}

// FormatFamilies is the full leaf-family roster (typeFormats.generated.ts is the pinned name source).
// Named presets over-specify on purpose: the call carries the annotation's FULL params, which merge onto
// the preset's defaults to the identical brand, so there is no defaults table to drift.
var FormatFamilies = map[string]FormatFamily{
	"stringFormat": {BuilderFn: "string", TypeAlias: "String", Base: "string"},
	"numberFormat": {BuilderFn: "number", TypeAlias: "Number", Base: "number"},
	"bigintFormat": {BuilderFn: "bigInt", TypeAlias: "BigInt", BigintParams: true, Base: "bigint"},
	"email":        {TypeAlias: "Email", Exact: true, Base: "string"},
	"ip":           {TypeAlias: "IP", Exact: true, Base: "string"},
	"creditCard":   {TypeAlias: "CreditCard", Exact: true, Base: "string"},
	"domain":       {TypeAlias: "Domain", Exact: true, Base: "string"},
	"url":          {TypeAlias: "StringUrl", Exact: true, Base: "string"},
	"date":         {TypeAlias: "StringDate", Exact: true, Base: "string"},
	"time":         {TypeAlias: "StringTime", Exact: true, Base: "string"},
	"dateTime":     {TypeAlias: "StringDateTime", Exact: true, Base: "string"},
	"nativeDate":   {BuilderFn: "date", TypeAlias: "Date", Base: "Date"},
	"nativeUrl":    {BuilderFn: "url", TypeAlias: "Url", Base: "URL"},
	// Orderable Temporal types only (pkg/reflection/temporal.go): PlainMonthDay / Duration take no params, so no brand.
	"temporalInstant":        {BuilderFn: "instant", TypeAlias: "Instant", Temporal: true},
	"temporalZonedDateTime":  {BuilderFn: "zonedDateTime", TypeAlias: "ZonedDateTime", Temporal: true},
	"temporalPlainDate":      {BuilderFn: "plainDate", TypeAlias: "PlainDate", Temporal: true},
	"temporalPlainTime":      {BuilderFn: "plainTime", TypeAlias: "PlainTime", Temporal: true},
	"temporalPlainDateTime":  {BuilderFn: "plainDateTime", TypeAlias: "PlainDateTime", Temporal: true},
	"temporalPlainYearMonth": {BuilderFn: "plainYearMonth", TypeAlias: "PlainYearMonth", Temporal: true},
}

// UUIDSpellings maps the uuid version param onto its preset builders / aliases; the family has no generic type.
var UUIDSpellings = map[string]FormatFamily{
	"any": {BuilderFn: "uuid", TypeAlias: "UUID"},
	"4":   {BuilderFn: "uuidv4", TypeAlias: "UUIDv4"},
	"7":   {BuilderFn: "uuidv7", TypeAlias: "UUIDv7"},
}

// FormatTypeName is the type a message names a format by; a format mion does not ship keeps its own name.
func FormatTypeName(annotation *reflection.FormatAnnotation) string {
	family, known := FormatFamilies[annotation.Name]
	if annotation.Name == "uuid" {
		version, _ := annotation.Params["version"].(string)
		family, known = UUIDSpellings[version]
	}
	switch {
	case annotation.IsStructural():
		return "TF." + strings.ToUpper(annotation.Name[:1]) + annotation.Name[1:]
	case !known:
		return annotation.Name
	case family.Temporal:
		return "TFT." + family.TypeAlias
	}
	return "TF." + family.TypeAlias
}

// ShipsFormat tells mion's own formats from a user's.
func ShipsFormat(annotation *reflection.FormatAnnotation) bool {
	_, known := FormatFamilies[annotation.Name]
	return known || annotation.Name == "uuid" || annotation.IsStructural()
}

// GenericParamKeys lists each generic family's PUBLIC params surface (StringParamsValueFirst /
// NumberParams / BigIntParams). An annotation carrying any OTHER key, a preset-internal engine flag like
// the regex family's `isRegex`, cannot be spelled through the generic builder or alias: `TF.string({isRegex:
// …})` is an ExactParams type error resolving a DIFFERENT brand, so those take the exact
// TypeFormat-constructor escape. A key added without a row here only DEMOTES to that exact spelling.
var GenericParamKeys = map[string]map[string]bool{
	"stringFormat": setOf("maxLength", "minLength", "length", "pattern", "allowedChars", "disallowedChars",
		"allowedValues", "disallowedValues", "mockSamples", "generator", "contentEncoding", "contentMediaType",
		"transform"),
	"numberFormat": setOf("integer", "float", "min", "max", "lt", "gt", "multipleOf", "multipleOfTolerance",
		"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "isCurrency"),
	"bigintFormat": setOf("min", "max", "lt", "gt", "multipleOf",
		"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum"),
}

func setOf(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, key := range keys {
		out[key] = true
	}
	return out
}

// LeafFormat resolves a node's annotation to a printable leaf family; false when the annotation is
// structural (handled at the kind branches) or unknown. uuid resolves through its version param, which
// the preset alias already carries, so the printed params drop the key. A generic family whose params
// include a key outside its public surface resolves as `Exact` (see GenericParamKeys).
func LeafFormat(annotation *reflection.FormatAnnotation) (FormatFamily, map[string]any, bool) {
	if annotation.Name == "uuid" {
		version, _ := annotation.Params["version"].(string)
		family, known := UUIDSpellings[version]
		if !known {
			return FormatFamily{}, nil, false
		}
		return family, map[string]any{}, true
	}
	family, known := FormatFamilies[annotation.Name]
	if !known {
		return FormatFamily{}, nil, false
	}
	if spellable := GenericParamKeys[annotation.Name]; spellable != nil {
		for key := range annotation.Params {
			if !spellable[key] {
				return FormatFamily{Exact: true, Base: family.Base, BigintParams: family.BigintParams}, annotation.Params, true
			}
		}
	}
	return family, annotation.Params, true
}

// StructuralAnnotationParams returns a node's structural-brand params, empty without one.
func StructuralAnnotationParams(node *reflection.RunType) map[string]any {
	if node.FormatAnnotation != nil && node.FormatAnnotation.IsStructural() {
		return node.FormatAnnotation.Params
	}
	return map[string]any{}
}

// HasStructuralPayload reports whether the node carries anything the structural helpers must print.
func HasStructuralPayload(node *reflection.RunType) bool {
	if node.FormatAnnotation != nil && node.FormatAnnotation.IsStructural() {
		return true
	}
	return len(node.Contains) > 0 || len(node.PatternProps) > 0 || len(node.PropNames) > 0
}

// StructuralParamsPubliclySpellable reports whether the public wrapper node's brand names takes node and its params.
// Others (`uniqueItems: false`, a map brand on a set) need the raw brand: a wrapper fails to compile or moves the id.
func StructuralParamsPubliclySpellable(node *reflection.RunType) bool {
	annotation := node.FormatAnnotation
	if annotation == nil || !annotation.IsStructural() {
		return true
	}
	if len(annotation.Params) == 0 || !brandFitsNode(annotation.Name, node) {
		return false
	}
	isNumber := func(value any) bool { _, ok := value.(float64); return ok }
	isTrue := func(value any) bool { flag, ok := value.(bool); return ok && flag }
	isStringList := func(value any) bool {
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	}
	var allowed map[string]func(any) bool
	switch annotation.Name {
	case "formattedArray", "formattedSet", "formattedMap":
		// One bag fits all three: an array counts items, a Set members, a Map `[key, value]` pairs.
		allowed = map[string]func(any) bool{
			"minItems":    isNumber,
			"maxItems":    isNumber,
			"uniqueItems": isTrue,
		}
	case "formattedObject":
		allowed = map[string]func(any) bool{
			"minProperties":  isNumber,
			"maxProperties":  isNumber,
			"closed":         isStringList,
			"closedPatterns": isStringList,
			"additionalOwn":  isStringList,
		}
	}
	for key, value := range annotation.Params {
		check, known := allowed[key]
		if !known || !check(value) {
			return false
		}
	}
	return true
}

// brandFitsNode: a node takes the wrapper its own class has; a user class may extend Array, so it takes the array one.
func brandFitsNode(brand string, node *reflection.RunType) bool {
	switch brand {
	case "formattedMap":
		return node.SubKind == reflection.SubKindMap
	case "formattedSet":
		return node.SubKind == reflection.SubKindSet
	case "formattedArray":
		return node.Kind == reflection.KindArray || node.Kind == reflection.KindTuple ||
			node.Kind == reflection.KindClass && node.SubKind == reflection.SubKindNone
	}
	return true
}

// PrintFormatParams renders params as TS source, keys sorted for determinism; false for a value it cannot render.
// gap follows each `:` and `,`: a space in converted source, nothing in a generated document.
func PrintFormatParams(params map[string]any, bigintValues bool, gap string) (string, bool) {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var parts []string
	for _, key := range keys {
		valueText, ok := ParamValueText(params[key], bigintValues, gap)
		if !ok {
			return "", false
		}
		parts = append(parts, key+":"+gap+valueText)
	}
	return "{" + strings.Join(parts, ","+gap) + "}", true
}

// ParamValueText renders one params value, gap as in PrintFormatParams; false for a shape it cannot render.
func ParamValueText(value any, bigintValues bool, gap string) (string, bool) {
	switch typed := value.(type) {
	case string:
		// A bigint-family param arrives as its `485n` literal, the text the authoring surface requires.
		if bigintValues {
			if strings.HasSuffix(typed, "n") {
				return typed, true
			}
			return typed + "n", true
		}
		return QuoteSingle(typed), true
	case float64:
		return FormatNumberLiteral(typed)
	case int:
		return strconv.Itoa(typed), true
	case int64:
		return strconv.FormatInt(typed, 10), true
	case bool:
		return strconv.FormatBool(typed), true
	case nil:
		return "null", true
	case map[string]any:
		return PrintFormatParams(typed, bigintValues, gap)
	case []any:
		var parts []string
		for _, element := range typed {
			elementText, ok := ParamValueText(element, bigintValues, gap)
			if !ok {
				return "", false
			}
			parts = append(parts, elementText)
		}
		return "[" + strings.Join(parts, ","+gap) + "]", true
	}
	return "", false
}

// SortArms sorts a union's RENDERED arm texts into a path-independent order: the checker's union member
// order follows the source FORM, so printing Children order verbatim made `t0 | t1` flip to `t1 | t0`
// across conversion chains. Rendered text is a pure function of the node, and unlike an id sort it reads
// naturally (`'draft' | 'live'`).
func SortArms(arms []string) []string {
	sort.Strings(arms)
	return arms
}

// IsRegExpNode reports a RegExp node in either encoding: the dedicated kind or the builtin class reference.
func IsRegExpNode(node *reflection.RunType) bool {
	if node.Kind == reflection.KindRegexp {
		return true
	}
	return node.Kind == reflection.KindClass && node.ClassRef != nil && node.ClassRef.Builtin == "RegExp"
}

// LiteralValueText renders a literal node's VALUE as TS source; false for a payload the printers do
// not print (regexp / symbol literals).
func LiteralValueText(node *reflection.RunType) (string, bool) {
	if IsBigIntLiteral(node) {
		digits, ok := node.Literal.(string)
		return strings.TrimSuffix(digits, "n") + "n", ok
	}
	switch value := node.Literal.(type) {
	case string:
		return QuoteSingle(value), true
	case float64:
		return FormatNumberLiteral(value)
	case float32:
		return FormatNumberLiteral(float64(value))
	case int:
		return strconv.Itoa(value), true
	case int32:
		return strconv.FormatInt(int64(value), 10), true
	case int64:
		return strconv.FormatInt(value, 10), true
	case bool:
		return strconv.FormatBool(value), true
	case nil:
		return "null", true
	}
	return "", false
}

// FormatNumberLiteral renders a numeric literal as TS source. Infinity has no keyword spelling, but any
// overflowing literal (1e999) IS it, so that round-trips exactly; NaN has no spelling at all and refuses.
func FormatNumberLiteral(value float64) (string, bool) {
	switch {
	case math.IsNaN(value):
		return "", false
	case math.IsInf(value, 1):
		return "1e999", true
	case math.IsInf(value, -1):
		return "-1e999", true
	}
	return strconv.FormatFloat(value, 'g', -1, 64), true
}

// IsBigIntLiteral reports the bigint literal encoding: a string payload tagged with the "bigint" flag.
func IsBigIntLiteral(node *reflection.RunType) bool {
	return nodeHasFlag(node, "bigint")
}

func nodeHasFlag(node *reflection.RunType, flag string) bool {
	for _, candidate := range node.Flags {
		if candidate == flag {
			return true
		}
	}
	return false
}

// QuoteSingle quotes through the one helper, so a name never ends a line inside its own literal (U+2028
// and U+2029 are line terminators to a JS parser) and no control byte lands raw in a generated document.
func QuoteSingle(value string) string { return jsquote.Single(value) }

// KindLabel names a reflection kind for messages.
//
//mion:every-kind TestKindLabel_EveryKindHasARow
func KindLabel(kind reflection.ReflectionKind) string {
	switch kind {
	case reflection.KindNever:
		return "never"
	case reflection.KindAny:
		return "any"
	case reflection.KindUnknown:
		return "unknown"
	case reflection.KindVoid:
		return "void"
	case reflection.KindObject:
		return "object"
	case reflection.KindString:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindSymbol:
		return "symbol"
	case reflection.KindBigInt:
		return "bigint"
	case reflection.KindNull:
		return "null"
	case reflection.KindUndefined:
		return "undefined"
	case reflection.KindRegexp:
		return "regexp"
	case reflection.KindLiteral:
		return "a literal"
	case reflection.KindTemplateLiteral:
		return "a template literal"
	case reflection.KindPromise:
		return "Promise"
	case reflection.KindClass:
		return "a class"
	case reflection.KindEnum:
		return "an enum"
	case reflection.KindUnion:
		return "a union"
	case reflection.KindIntersection:
		return "an intersection"
	case reflection.KindArray:
		return "an array"
	case reflection.KindTuple:
		return "a tuple"
	case reflection.KindObjectLiteral:
		return "an object shape"
	case reflection.KindFunction:
		return "a function"
	case reflection.KindRef:
		return "a reference"
	case reflection.KindProperty, reflection.KindMethod, reflection.KindParameter, reflection.KindTypeParameter,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return fmt.Sprintf("kind %d", kind)
	}
	// An int outside the enum: typeprint's range guard refuses one through Unsupported, which calls here.
	return fmt.Sprintf("kind %d", kind)
}

// SpanKind reads a template-literal placeholder's reflection kind off its wire payload (a JSON number).
func SpanKind(raw any) (reflection.ReflectionKind, bool) {
	switch value := raw.(type) {
	case int:
		return reflection.ReflectionKind(value), true
	case float64:
		return reflection.ReflectionKind(value), true
	}
	return 0, false
}

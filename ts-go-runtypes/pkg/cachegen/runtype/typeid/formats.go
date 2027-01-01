package typeid

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// Sentinel property names that mark a brand-shaped object literal as a TypeFormat brand. The JS-side
// TypeFormat<Base, Name, Params, ...> alias resolves (after tsgo widens intersections) to
// `Base & {readonly __rtFormatName: Name; readonly __rtFormatParams: Params}`. Two property names rather
// than one keeps the detection unambiguous for arbitrary user brand objects.
const (
	formatNameProp   = "__rtFormatName"
	formatParamsProp = "__rtFormatParams"
	// formatBrandProp marks the OPTIONAL nominal-brand member of a TypeFormat (the `BrandName` convention):
	// `Base & {sentinels} & {__rtFormatBrand: B}`. It is a PURE TS-level discriminator — the scanner reads
	// only the two sentinels above — so a branded format and its unbranded twin must resolve ONE structural id.
	formatBrandProp = "__rtFormatBrand"
	// containsChildProp marks a contains sentinel member
	// (`Base & {readonly __rtContains?: {rt$child: C; rt$min: N; rt$max?: M}}`), the internal encoding of JSON
	// Schema contains / minContains / maxContains: the spec object pairs the TRANSLATED child type with its
	// literal occurrence bounds. Both collapse passes lift it (serialize → node.Contains, id → a `c{…}` fold).
	containsChildProp = "__rtContains"
	containsChildKey  = "rt$child"
	containsMinKey    = "rt$min"
	containsMaxKey    = "rt$max"
	// patternPropsProp marks a patternProperties sentinel member: the spec object's PROP NAMES are the key
	// regex sources and each prop type is a {rt$key: KeyBrand; rt$value: Value} pair. propNamesProp marks a
	// propertyNames sentinel carrying the key-validating child directly.
	patternPropsProp = "__rtPatternProps"
	patternKeyKey    = "rt$key"
	patternValueKey  = "rt$value"
	propNamesProp    = "__rtPropNames"
	// tupleLabelsProp marks the labeled-tuple sentinel member
	// (`[number, number] & {readonly __rtLabels?: readonly ['x', 'y']}`) — how the value-first object forms
	// (`tuple({x: …})` / `func({event: …})`) carry slot labels / parameter names, which TS cannot construct on
	// a tuple type directly. Both collapse passes lift it (serialize → the projected member/parameter names,
	// id → the per-element label fold the type-first labeled tuple already gets) and the property walks skip
	// it. The labels tuple covers EVERY element (TS labels all slots or none); a length mismatch means a
	// hand-rolled sentinel and is ignored whole.
	tupleLabelsProp = "__rtLabels"
)

// lateBoundNamePrefix is how tsgo spells a property whose key is a `unique symbol` instead of a string:
// InternalSymbolNamePrefix, '@', the symbol DECLARATION's name, '@', then a per-program symbol id (see
// checker.getESSymbolLikeTypeForNode). The trailing id is NOT stable across programs, so the match runs to
// the second '@' and no further. The prefix is taken from the upstream constant, so a change to it arrives
// as a compile-time change here instead of a silent mismatch; the '@' separators are still upstream's own
// convention, which is why TestSymbolKeyedSentinel_MatchesStringKeyed resolves a symbol-keyed brand through
// the REAL checker — a renamed scheme turns that test red instead of quietly degrading every branded type.
var lateBoundNamePrefix = ast.InternalSymbolNamePrefix + "@"

// LateBoundNamePrefixForTest exposes the prefix to the package's external test so its failure message can
// name the exact scheme that stopped matching.
func LateBoundNamePrefixForTest() string { return lateBoundNamePrefix }

// isSentinelProp: shipped types key `base` by unique symbol, out of string keys; fixtures and the fuzz oracle use a string.
// Both spellings fold to one id: memberIDs skips the name and the annotation supplies the id.
func isSentinelProp(name, base string) bool {
	return name == base || IsUniqueSymbolKey(name, base)
}

// IsUniqueSymbolKey reports whether a property name is a `unique symbol` key whose declaration is named base.
func IsUniqueSymbolKey(name, base string) bool {
	if !strings.HasPrefix(name, lateBoundNamePrefix) {
		return false
	}
	rest := name[len(lateBoundNamePrefix):]
	return len(rest) > len(base) && strings.HasPrefix(rest, base) && rest[len(base)] == '@'
}

// IsFormatBrandMember reports whether tsType is a pure TypeFormat nominal-brand member — an object whose
// ONLY property is `__rtFormatBrand`. tsgo keeps `Base & {sentinels} & {__rtFormatBrand}` as distinct
// object members, and this one carries no validation semantics, so both collapse passes (serialize side +
// structural-id side) must SKIP it: leaving it in would fold a brand id into the structural key, so a
// branded format would stop deduping with its unbranded twin and every predefined `Format*` whose alias
// carries a brand name would shift id.
func IsFormatBrandMember(typeChecker *checker.Checker, tsType *checker.Type) bool {
	if tsType == nil || typeChecker == nil {
		return false
	}
	properties := typeChecker.GetPropertiesOfType(tsType)
	if len(properties) != 1 {
		return false
	}
	return isSentinelProp(properties[0].Name, formatBrandProp)
}

// FormatAnnotationFromType is nil unless tsType has both format sentinels and a literal name.
func FormatAnnotationFromType(typeChecker *checker.Checker, tsType *checker.Type) *reflection.FormatAnnotation {
	if tsType == nil || typeChecker == nil {
		return nil
	}
	properties := typeChecker.GetPropertiesOfType(tsType)
	var nameSymbol, paramsSymbol *ast.Symbol
	// Returned last: a type read whole must give the reason its first brand gives.
	var ruleRefusal *reflection.FormatAnnotation
	for _, symbol := range properties {
		switch {
		case ruleRefusal == nil && (isSentinelProp(symbol.Name, containsChildProp) || isSentinelProp(symbol.Name, patternPropsProp)):
			ruleRefusal = refusedRule(typeChecker, symbol)
		case isSentinelProp(symbol.Name, formatNameProp):
			nameSymbol = symbol
		case isSentinelProp(symbol.Name, formatParamsProp):
			paramsSymbol = symbol
		}
	}
	if nameSymbol == nil || paramsSymbol == nil {
		return ruleRefusal
	}
	// The sentinels are optional, so a `string` stays assignable to an unbranded format: drop their `undefined`.
	nameType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(nameSymbol))
	if nameType == nil || nameType.Flags()&checker.TypeFlagsStringLiteral == 0 {
		return nil
	}
	name, ok := nameType.AsLiteralType().Value().(string)
	if !ok || name == "" {
		return nil
	}
	paramsType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(paramsSymbol))
	annotation := &reflection.FormatAnnotation{Name: name}
	known, isOurs := schemadoc.FormatParamsByName[name]
	wrong := FindWrongOptions(typeChecker, paramsType, known)
	options := collectionOptions{hasOwn: true}
	if annotation.IsStructural() {
		options = readCollectionOptions(typeChecker, paramsType)
		for _, name := range options.bySlot {
			wrong.paths[name] = true
		}
	}
	params, twice, wide := literalParamsFromType(typeChecker, paramsType, wrong)
	for _, name := range options.bySlot {
		delete(params, name)
	}
	wide = append(wide, options.wide...)
	slices.Sort(wide)
	annotation.Params = params
	mistakes := append(wrong.Reasons, options.mistakes...)
	// mion does not read the params of a user's own format.
	if len(wide) > 0 && isOurs {
		mistakes = append(mistakes, wide.reason())
	}
	if key := canonicalizeBoundAliases(params); key != "" && twice == "" {
		twice = "`" + key + "`"
	}
	if twice != "" {
		if len(mistakes) == 0 {
			return paramTwice(annotation, twice)
		}
		mistakes = append(mistakes, "two values for "+twice+". Write it once")
	}
	if len(mistakes) > 0 {
		return reflection.RefusedFormat(name, OptionMistakes(schemadoc.FormatTypeName(annotation), mistakes))
	}
	if ruleRefusal != nil {
		return ruleRefusal
	}
	if !options.hasOwn {
		return nil
	}
	return annotation
}

// boundAliasCanonical maps the JSON Schema bound keyword spellings to the
// engine's canonical short param keys.
var boundAliasCanonical = map[string]string{
	"minimum":          "min",
	"maximum":          "max",
	"exclusiveMinimum": "gt",
	"exclusiveMaximum": "lt",
}

// canonicalizeBoundAliases gives both spellings of a bound one id; the emitters read only the short keys.
// It returns the short key whose two spellings hold different values, empty when none do.
// An empty bound never builds and keeps its spelling, so the error names what the user wrote.
func canonicalizeBoundAliases(params map[string]any) (twice string) {
	// Sorted: the message, and so the id, must not change between runs.
	for _, alias := range slices.Sorted(maps.Keys(boundAliasCanonical)) {
		canonical := boundAliasCanonical[alias]
		value, hasAlias := params[alias]
		if !hasAlias || value == "" {
			continue
		}
		delete(params, alias)
		if existing, hasCanonical := params[canonical]; !hasCanonical {
			params[canonical] = value
		} else if existing != "" && !reflect.DeepEqual(existing, value) {
			twice = canonical
		}
	}
	return twice
}

// MergeFormatAnnotations merges the formats one value carries: joining two objects joins their members' formats.
// Two that do not merge give a format the build refuses.
func MergeFormatAnnotations(annotations []*reflection.FormatAnnotation) *reflection.FormatAnnotation {
	if len(annotations) == 0 {
		return nil
	}
	merged := &reflection.FormatAnnotation{Name: annotations[0].Name, Params: map[string]any{}}
	for _, annotation := range annotations {
		if annotation.Refused() != "" {
			return annotation
		}
		if first, second := schemadoc.FormatTypeName(annotations[0]), schemadoc.FormatTypeName(annotation); first != second {
			return reflection.RefusedFormat(merged.Name, "`"+first+"` and `"+second+
				"` are joined on one value. Write one format with all its params, for example `TF.Email<{maxLength: 20}>`")
		}
		for _, key := range slices.Sorted(maps.Keys(annotation.Params)) {
			value := annotation.Params[key]
			existing, exists := merged.Params[key]
			if exists && !reflect.DeepEqual(existing, value) {
				return paramTwice(annotation, "`"+key+"`"+valuesText(merged.Name, existing, value))
			}
			merged.Params[key] = value
		}
	}
	return merged
}

// valuesText shows both values, unless they are long, such as two patterns.
func valuesText(name string, first, second any) string {
	bigintValues := schemadoc.FormatFamilies[name].BigintParams
	left, leftOK := schemadoc.ParamValueText(first, bigintValues, " ")
	right, rightOK := schemadoc.ParamValueText(second, bigintValues, " ")
	if !leftOK || !rightOK || len(left)+len(right) > 80 {
		return ""
	}
	return ": " + left + " and " + right
}

func paramTwice(annotation *reflection.FormatAnnotation, param string) *reflection.FormatAnnotation {
	return reflection.RefusedFormat(annotation.Name, "`"+schemadoc.FormatTypeName(annotation)+"` has two values for "+param+". Write it once")
}

// wideParams says which params are not one exact value, and what each one is.
type wideParams []string

func (wide *wideParams) note(typeChecker *checker.Checker, param string, tsType *checker.Type) {
	// A type parameter gets its value where the generic is used.
	if _, free := marker.FindFreeTypeParameter(typeChecker, tsType); !free {
		*wide = append(*wide, param+" is `"+typeChecker.TypeToString(tsType)+"`")
	}
}

// noteWhole spells an alias out: a builder's bag goes through aliases the user never wrote.
func (wide *wideParams) noteWhole(typeChecker *checker.Checker, optionsType *checker.Type) {
	if _, free := marker.FindFreeTypeParameter(typeChecker, optionsType); !free {
		text := typeChecker.TypeToStringEx(optionsType, nil, checker.TypeFormatFlagsInTypeAlias, nil)
		*wide = append(*wide, "the params object is `"+text+"`")
	}
}

func (wide wideParams) reason() string {
	return strings.Join(wide, ", ") + ". Write one exact value or leave it out"
}

// CarriesFormat reports a format brand, also one whose options a slot all took: it gives no annotation.
func CarriesFormat(typeChecker *checker.Checker, tsType *checker.Type) bool {
	return sentinelValue(typeChecker, tsType, formatNameProp) != nil
}

// refusedRule refuses a `contains` count or a `patternProperties` key that is not one exact value, nil when all are.
func refusedRule(typeChecker *checker.Checker, sentinel *ast.Symbol) *reflection.FormatAnnotation {
	ruleType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(sentinel))
	var wide wideParams
	if isSentinelProp(sentinel.Name, patternPropsProp) {
		for _, info := range typeChecker.GetIndexInfosOfType(ruleType) {
			wide.note(typeChecker, "a key of `patternProperties`", info.KeyType())
		}
	} else {
		for _, count := range [][2]string{{containsMinKey, "`minContains`"}, {containsMaxKey, "`maxContains`"}} {
			countType := typeChecker.GetTypeOfPropertyOfType(ruleType, count[0])
			if countType != nil && countType.Flags()&(checker.TypeFlagsNumberLiteral|checker.TypeFlagsUndefined) == 0 {
				wide.note(typeChecker, count[1], countType)
			}
		}
	}
	if len(wide) == 0 {
		return nil
	}
	// Any structural name does: an array, a Set, a Map and an object share these rules, so the reason names no format.
	return reflection.RefusedFormat("formattedArray", wide.reason())
}

// sentinelProps lists every run-types metadata key. None carries user data, so one match marks metadata.
var sentinelProps = [...]string{
	// Format: name + params lift onto node.FormatAnnotation / the id's format key; the brand is TS-only.
	formatNameProp, formatParamsProp, formatBrandProp,
	// Checks: lifted onto the contains / patternProperties / propertyNames slots.
	containsChildProp, patternPropsProp, propNamesProp,
	// Tuple labels: lifted onto the tuple members / the id's per-element fold.
	tupleLabelsProp,
}

// IsSentinelPropName reports a run-types metadata key. The collapse lifts it, so it never surfaces as a member.
func IsSentinelPropName(name string) bool {
	for _, base := range sentinelProps {
		if isSentinelProp(name, base) {
			return true
		}
	}
	return false
}

// PatternPropSpec is one decoded patternProperties entry (see
// PatternPropsFromMember).
type PatternPropSpec struct {
	Source string
	Key    *checker.Type
	Value  *checker.Type
}

// PatternPropsFromMember returns a type's patternProperties entries sorted by source, ok=false without the sentinel.
func PatternPropsFromMember(typeChecker *checker.Checker, tsType *checker.Type) ([]PatternPropSpec, bool) {
	if tsType == nil || typeChecker == nil {
		return nil, false
	}
	specType := sentinelValue(typeChecker, tsType, patternPropsProp)
	if specType == nil {
		return nil, false
	}
	var specs []PatternPropSpec
	for _, entryProp := range typeChecker.GetPropertiesOfType(specType) {
		entryType := typeChecker.GetTypeOfSymbol(entryProp)
		spec := PatternPropSpec{Source: entryProp.Name}
		for _, pairProp := range typeChecker.GetPropertiesOfType(entryType) {
			switch pairProp.Name {
			case patternKeyKey:
				spec.Key = typeChecker.GetTypeOfSymbol(pairProp)
			case patternValueKey:
				spec.Value = typeChecker.GetTypeOfSymbol(pairProp)
			}
		}
		if spec.Value == nil {
			continue
		}
		specs = append(specs, spec)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Source < specs[j].Source })
	return specs, true
}

// PropNamesChildFromMember returns the propertyNames child that validates each key, nil without one.
func PropNamesChildFromMember(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	if tsType == nil || typeChecker == nil {
		return nil
	}
	child := sentinelValue(typeChecker, tsType, propNamesProp)
	// The slot holds the key type bare, so `{[K in keyof User]: boolean}` puts its own value type there: no rule on keys.
	if child == nil || !typeChecker.IsTypeAssignableTo(child, typeChecker.GetStringType()) {
		return nil
	}
	return child
}

// sentinelValue is what a type's sentinel property holds, whatever its other properties, nil without it.
func sentinelValue(typeChecker *checker.Checker, tsType *checker.Type, base string) *checker.Type {
	for _, property := range typeChecker.GetPropertiesOfType(tsType) {
		if !isSentinelProp(property.Name, base) {
			continue
		}
		valueType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(property))
		if valueType == nil || valueType.Flags()&checker.TypeFlagsUndefined != 0 {
			return nil
		}
		return valueType
	}
	return nil
}

// TupleLabelsFromMember inspects one intersection CONSTITUENT for the labeled-tuple sentinel shape — an
// object whose ONLY prop is the optional `__rtLabels` holding a tuple of string literals — and returns the
// label strings in slot order. ok=false when the member is something else.
func TupleLabelsFromMember(typeChecker *checker.Checker, tsType *checker.Type) ([]string, bool) {
	if tsType == nil || typeChecker == nil {
		return nil, false
	}
	properties := typeChecker.GetPropertiesOfType(tsType)
	if len(properties) != 1 || !isSentinelProp(properties[0].Name, tupleLabelsProp) {
		return nil, false
	}
	labelsType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(properties[0]))
	if labelsType == nil || !checker.IsTupleType(labelsType) {
		return nil, false
	}
	typeArguments := typeChecker.GetTypeArguments(labelsType)
	labels := make([]string, 0, len(typeArguments))
	for _, typeArgument := range typeArguments {
		if typeArgument.Flags()&checker.TypeFlagsStringLiteral == 0 {
			return nil, false
		}
		label, isString := typeArgument.AsLiteralType().Value().(string)
		if !isString {
			return nil, false
		}
		labels = append(labels, label)
	}
	return labels, true
}

// SplitLabeledTupleIntersection detects the labeled-tuple carrier on a PARAMETER type — an intersection of
// exactly one tuple member and one `__rtLabels` sentinel member (any/unknown identities tolerated) — and
// returns the tuple plus the lifted labels. The labels must cover every element (TS labels all slots or
// none); a mismatch returns ok=false and the caller treats the type as an ordinary intersection.
func SplitLabeledTupleIntersection(typeChecker *checker.Checker, tsType *checker.Type) (*checker.Type, []string, bool) {
	if tsType == nil || typeChecker == nil || tsType.Flags()&checker.TypeFlagsIntersection == 0 {
		return nil, nil, false
	}
	var tupleType *checker.Type
	var labels []string
	var haveLabels bool
	for _, member := range tsType.AsUnionOrIntersectionType().Types() {
		memberFlags := member.Flags()
		switch {
		case memberFlags&checker.TypeFlagsAny != 0, memberFlags&checker.TypeFlagsUnknown != 0:
			// identity under &
		case checker.IsTupleType(member):
			if tupleType != nil {
				return nil, nil, false
			}
			tupleType = member
		default:
			memberLabels, isLabels := TupleLabelsFromMember(typeChecker, member)
			if !isLabels || haveLabels {
				return nil, nil, false
			}
			labels, haveLabels = memberLabels, true
		}
	}
	if tupleType == nil || !haveLabels {
		return nil, nil, false
	}
	if len(labels) != len(typeChecker.GetTypeArguments(tupleType)) {
		return nil, nil, false
	}
	return tupleType, labels, true
}

// ContainsSpecFromMember returns a contains sentinel's child and bounds: min defaults to 1, max -1 is unbounded.
func ContainsSpecFromMember(typeChecker *checker.Checker, tsType *checker.Type) (child *checker.Type, minCount, maxCount float64, ok bool) {
	if tsType == nil || typeChecker == nil {
		return nil, 0, 0, false
	}
	specType := sentinelValue(typeChecker, tsType, containsChildProp)
	if specType == nil {
		return nil, 0, 0, false
	}
	minCount, maxCount = 1, reflection.UnboundedContains
	for _, specProp := range typeChecker.GetPropertiesOfType(specType) {
		switch specProp.Name {
		case containsChildKey:
			// Required, so read raw: GetNonNullableType turns an accept-all `unknown` (`contains: true`) into `{}`.
			child = typeChecker.GetTypeOfSymbol(specProp)
		case containsMinKey:
			if value, isNumber := literalNumberOf(typeChecker, specProp); isNumber {
				minCount = value
			}
		case containsMaxKey:
			if value, isNumber := literalNumberOf(typeChecker, specProp); isNumber {
				maxCount = value
				if value == reflection.UnboundedContains {
					// Kept apart from an absent one, so the build can refuse it.
					maxCount = reflection.UnboundedContains - 1
				}
			}
		}
	}
	if child == nil {
		return nil, 0, 0, false
	}
	return child, minCount, maxCount, true
}

// literalNumberOf reads a number-literal property's value, an enum member's included.
func literalNumberOf(typeChecker *checker.Checker, symbol *ast.Symbol) (float64, bool) {
	numberType := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(symbol))
	if numberType == nil || numberType.Flags()&checker.TypeFlagsNumberLiteral == 0 {
		return 0, false
	}
	value, err := strconv.ParseFloat(LiteralString(numberType, typeChecker), 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// literalParamsFromType keeps a non-literal value as its type string: params stay JSON-serialisable and tell ids apart.
// twice says what was written twice, empty when nothing: TypeScript turns that param, or all of them, into `never`.
func literalParamsFromType(typeChecker *checker.Checker, paramsType *checker.Type, wrong WrongOptions) (params map[string]any, twice string, wide wideParams) {
	// An intersection that reads as `never` keeps its own flags and has no property.
	// A named string format maps over its params: `never` gives index signatures only.
	if paramsType != nil && (paramsType.Flags()&checker.TypeFlagsNever != 0 || len(typeChecker.GetPropertiesOfType(paramsType)) == 0 &&
		(paramsType.Flags()&checker.TypeFlagsIntersection != 0 || len(typeChecker.GetIndexInfosOfType(paramsType)) > 0)) {
		return nil, "one param", nil
	}
	var writtenTwice []string
	options := formatTypeValueOptions(typeChecker, &wide)
	readProperty := options.PropertyOverride
	options.PropertyOverride = func(path string, symbol *ast.Symbol) (any, bool) {
		if wrong.paths[path] {
			return nil, true
		}
		if value, ok := readProperty(path, symbol); ok {
			return value, true
		}
		// Two objects or lists stay an intersection.
		if typeChecker.GetTypeOfSymbol(symbol).Flags()&(checker.TypeFlagsNever|checker.TypeFlagsIntersection) != 0 {
			writtenTwice = append(writtenTwice, "`"+symbol.Name+"`")
			return nil, true
		}
		return nil, false
	}
	params = comptimeargs.TypeLiteralObject(typeChecker, paramsType, options)
	if paramsType != nil && paramsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		wide = nil
		wide.noteWhole(typeChecker, paramsType)
	}
	// The message is part of the id, so it must not change with the order the params are written in.
	slices.Sort(writtenTwice)
	slices.Sort(wide)
	return params, strings.Join(writtenTwice, " and "), wide
}

func formatTypeValueOptions(typeChecker *checker.Checker, wide *wideParams) comptimeargs.TypeValueOptions {
	return comptimeargs.TypeValueOptions{
		PropertyOverride: func(path string, symbol *ast.Symbol) (any, bool) {
			// Type first: a pattern's literal types survive a published .d.ts, its declaring code does not.
			writtenType := typeChecker.GetTypeOfSymbol(symbol)
			patternType := typeChecker.GetNonNullableType(writtenType)
			// `pattern?: {…}` is a pattern or nothing, not one exact value.
			if symbol.Name == "pattern" && writtenType != nil && writtenType.Flags()&checker.TypeFlagsUnion != 0 {
				return nil, false
			}
			if pattern, ok := formatPatternFromType(typeChecker, patternType, path, wide); ok {
				return pattern, true
			}
			// AST fallback: a `/…/` regex, inline or registered, has its source only in the code, not in its type.
			if pattern, ok := formatPatternFromSymbol(typeChecker, symbol); ok {
				return pattern, true
			}
			// Marked, so the emitter reports format-pattern-unreadable instead of a validator that skips the check.
			if symbol.Name == "pattern" && patternType != nil && patternType.Flags()&checker.TypeFlagsObject != 0 {
				return map[string]any{"unrecovered": typeChecker.TypeToString(patternType)}, true
			}
			// A generator must be ONE literal name; a widened `string` or union would otherwise read as a custom name.
			if symbol.Name == "generator" && patternType != nil && patternType.Flags()&checker.TypeFlagsStringLiteral == 0 {
				return map[string]any{"unrecovered": typeChecker.TypeToString(patternType)}, true
			}
			return nil, false
		},
		NonLiteralFallback: func(path string, tsType *checker.Type) any {
			wide.note(typeChecker, "`"+path+"`", tsType)
			return typeChecker.TypeToString(tsType)
		},
	}
}

// formatPatternFromType builds the same map as the AST reader, and is false when `source` is not a string literal.
func formatPatternFromType(typeChecker *checker.Checker, patternType *checker.Type, path string, wide *wideParams) (map[string]any, bool) {
	if patternType == nil || patternType.Flags()&checker.TypeFlagsObject == 0 {
		return nil, false
	}
	source, ok := stringLiteralOf(nonNullablePropertyType(typeChecker, patternType, "source"))
	if !ok || source == "" {
		return nil, false
	}
	readField := func(name string, fieldType *checker.Type) any {
		// The brand types an unset `message` or `unsafePattern` as `undefined`, which is `never` once non-nullable.
		if fieldType == nil || fieldType.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNever) != 0 {
			return nil
		}
		return comptimeargs.TypeLiteralValue(typeChecker, fieldType, comptimeargs.TypeValueOptions{
			Path: path + "." + name,
			NonLiteralFallback: func(path string, tsType *checker.Type) any {
				wide.note(typeChecker, "`"+path+"`", tsType)
				return nil
			},
		})
	}
	// flags is always set, so `{source, flags: ''}` gets the same id as an inline `/re/`.
	flags, _ := readField("flags", typeChecker.GetTypeOfPropertyOfType(patternType, "flags")).(string)
	out := map[string]any{"source": source, "flags": flags}
	// Every registered pattern has `message` and `unsafePattern` as optional keys: `| undefined` is no second value.
	if message, ok := readField("message", nonNullablePropertyType(typeChecker, patternType, "message")).(string); ok {
		out["message"] = message
	}
	if samples, ok := readField("mockSamples", typeChecker.GetTypeOfPropertyOfType(patternType, "mockSamples")).([]any); ok && len(samples) > 0 {
		out["mockSamples"] = samples
	}
	// The backtracking-check opt-out, recorded only when asked for: a pattern without it keeps its id.
	if optOut, ok := readField("unsafePattern", nonNullablePropertyType(typeChecker, patternType, "unsafePattern")).(bool); ok && optOut {
		out["unsafePattern"] = true
	}
	return out, true
}

// nonNullablePropertyType is nil when the property is absent.
func nonNullablePropertyType(typeChecker *checker.Checker, objectType *checker.Type, name string) *checker.Type {
	if found := typeChecker.GetTypeOfPropertyOfType(objectType, name); found != nil {
		return typeChecker.GetNonNullableType(found)
	}
	return nil
}

// stringLiteralOf returns the value of a string-literal type, or ("", false).
func stringLiteralOf(tsType *checker.Type) (string, bool) {
	if tsType == nil || tsType.Flags()&checker.TypeFlagsStringLiteral == 0 {
		return "", false
	}
	value, ok := tsType.AsLiteralType().Value().(string)
	return value, ok
}

// formatPatternFromSymbol recovers a FormatPattern bundle from a param declared as `typeof someConst`,
// where someConst is initialised by a registerFormatPattern({regexp, mockSamples, message}) call. Returns
// the RESOLVED literal object {source, flags, mockSamples?, message?} — the AST is only the means of
// recovery, never stored. (nil, false) when the param isn't a typeof pointing at such a call.
func formatPatternFromSymbol(typeChecker *checker.Checker, symbol *ast.Symbol) (map[string]any, bool) {
	if symbol == nil {
		return nil, false
	}
	declarations := symbol.Declarations
	if symbol.ValueDeclaration != nil {
		declarations = append([]*ast.Node{symbol.ValueDeclaration}, declarations...)
	}
	for _, declaration := range declarations {
		if declaration == nil {
			continue
		}
		// (a) type-first: `pattern: typeof p` — a TypeQuery type node whose
		// referenced const is a registerFormatPattern({…}) call.
		if typeNode := declaration.Type(); typeNode != nil && typeNode.Kind == ast.KindTypeQuery {
			if typeQuery := typeNode.AsTypeQueryNode(); typeQuery != nil {
				initializer := constInitializerOf(typeChecker, typeQuery.ExprName)
				if initializer != nil && initializer.Kind == ast.KindCallExpression {
					if pattern, ok := formatPatternFromCall(typeChecker, initializer); ok {
						return pattern, true
					}
				}
			}
		}
		// (b) value-first: `pattern: /…/` | `{source,flags}` |
		// `registerFormatPattern({…})` | `slug` — a value initializer the
		// preserved property declaration still points at, even though the
		// property's TYPE has erased to `RegExp`.
		if initializer := propertyInitializer(declaration); initializer != nil {
			if pattern, ok := formatPatternFromInitializer(typeChecker, initializer, 0); ok {
				return pattern, true
			}
		}
	}
	return nil, false
}

// constInitializerOf resolves an identifier to the initializer of the `const` it names. nil for
// non-identifiers, non-const bindings, or initializer-less declarations (a `declare const` in a .d.ts).
func constInitializerOf(typeChecker *checker.Checker, node *ast.Node) *ast.Node {
	if node == nil || node.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := typeChecker.GetSymbolAtLocation(node)
	if symbol == nil {
		return nil
	}
	// `typeof importedConst` resolves to the import-alias symbol whose declaration is the import specifier,
	// not the const — follow the alias to the original (e.g. a pattern const in string-patterns.ts referenced
	// from stringFormats.ts), then run the shared const walk.
	symbol = comptimeargs.ResolveImportAlias(typeChecker, symbol)
	var initializer *ast.Node
	comptimeargs.EachConstVariableDeclaration(symbol, func(variableDeclaration *ast.VariableDeclaration) bool {
		initializer = variableDeclaration.Initializer
		return false
	})
	return initializer
}

// formatPatternFromCall extracts the resolved literal fields from a registerFormatPattern({regexp,
// mockSamples, message}) call's first object-literal argument. Requires at least a recoverable `regexp`
// source — otherwise it isn't a usable pattern.
func formatPatternFromCall(typeChecker *checker.Checker, call *ast.Node) (map[string]any, bool) {
	callExpression := call.AsCallExpression()
	if callExpression == nil || callExpression.Arguments == nil || len(callExpression.Arguments.Nodes) == 0 {
		return nil, false
	}
	argument := callExpression.Arguments.Nodes[0]
	if argument == nil || argument.Kind != ast.KindObjectLiteralExpression {
		return nil, false
	}
	return formatPatternFromObjectLiteral(typeChecker, argument)
}

// propertyInitializer returns the value expression a property declaration binds, or nil when it has none
// (e.g. a PropertySignature in a type). Lets the pattern recovery reach the value a value-first config
// wrote (`pattern: /…/`) through the symbol declaration a homomorphic Omit/Pick mapped type preserves.
func propertyInitializer(declaration *ast.Node) *ast.Node {
	switch declaration.Kind {
	case ast.KindPropertyAssignment:
		return declaration.AsPropertyAssignment().Initializer
	case ast.KindPropertyDeclaration:
		return declaration.AsPropertyDeclaration().Initializer
	}
	return nil
}

// formatPatternFromInitializer recovers a pattern bundle from a VALUE expression — the form a value-first
// config uses: a regex literal, a `{source, flags, …}` object, a registerFormatPattern({…}) call, or an
// identifier for one of those (resolved, then recursed). A regex's source can't ride the type channel (it
// erases to `RegExp`), but the pattern symbol's declaration is the original value AST node, so the literal
// is recoverable here even though the property's TYPE is `RegExp`.
func formatPatternFromInitializer(typeChecker *checker.Checker, initializer *ast.Node, depth int) (map[string]any, bool) {
	// comptimeargs' wrapper set (`as` / parens / `satisfies`) — recovery must
	// accept exactly what the CompTimeArgs validation accepted upstream.
	node := comptimeargs.UnwrapWrappers(initializer)
	if node == nil || depth > 16 {
		return nil, false
	}
	switch node.Kind {
	case ast.KindRegularExpressionLiteral:
		if source, flags, ok := comptimeargs.TraceRegexpLiteral(typeChecker, node); ok {
			return map[string]any{"source": source, "flags": flags}, true
		}
	case ast.KindObjectLiteralExpression:
		return formatPatternFromObjectLiteral(typeChecker, node)
	case ast.KindCallExpression:
		return formatPatternFromCall(typeChecker, node)
	case ast.KindIdentifier:
		if next := constInitializerOf(typeChecker, node); next != nil {
			return formatPatternFromInitializer(typeChecker, next, depth+1)
		}
	}
	return nil, false
}

// formatPatternFromObjectLiteral reads the {regexp|source, flags, mockSamples, message} fields of an
// object-literal node into a resolved pattern bundle. Shared by the registerFormatPattern call reader and
// the value-first inline `pattern: {source, flags}` form. Requires a recoverable `source`.
func formatPatternFromObjectLiteral(typeChecker *checker.Checker, argument *ast.Node) (map[string]any, bool) {
	if argument == nil || argument.Kind != ast.KindObjectLiteralExpression {
		return nil, false
	}
	objectLiteral := argument.AsObjectLiteralExpression()
	if objectLiteral == nil || objectLiteral.Properties == nil {
		return nil, false
	}
	out := map[string]any{}
	for _, property := range objectLiteral.Properties.Nodes {
		if property == nil || property.Kind != ast.KindPropertyAssignment {
			continue
		}
		assignment := property.AsPropertyAssignment()
		if assignment == nil || assignment.Name() == nil || assignment.Initializer == nil {
			continue
		}
		switch assignment.Name().Text() {
		case "regexp":
			if source, flags, ok := comptimeargs.TraceRegexpLiteral(typeChecker, assignment.Initializer); ok {
				out["source"] = source
				out["flags"] = flags
			}
		case "source":
			// The {source, flags} overload of registerFormatPattern — both
			// passed as string literals at the call site.
			if value, ok := comptimeargs.StringLiteralValue(assignment.Initializer); ok {
				out["source"] = value
			}
		case "flags":
			if value, ok := comptimeargs.StringLiteralValue(assignment.Initializer); ok {
				out["flags"] = value
			}
		case "mockSamples":
			if samples := comptimeargs.StringArrayLiteralValue(assignment.Initializer); len(samples) > 0 {
				out["mockSamples"] = samples
			}
		case "message":
			if message, ok := comptimeargs.StringLiteralValue(assignment.Initializer); ok {
				out["message"] = message
			}
		case "unsafePattern":
			if unwrapped := comptimeargs.UnwrapWrappers(assignment.Initializer); unwrapped != nil && unwrapped.Kind == ast.KindTrueKeyword {
				out["unsafePattern"] = true
			}
		}
	}
	if _, ok := out["source"]; !ok {
		return nil, false
	}
	return out, true
}

// FormatAnnotationStructuralKey returns a canonical, key-order-independent representation of a
// FormatAnnotation for inclusion in a parent type's structural id. Sorting keys at every nesting level is
// what makes `{a:1, b:2}` and `{b:2, a:1}` produce the same key — the idempotency contract documented on
// reflection.RunType's FormatAnnotation field.
func FormatAnnotationStructuralKey(annotation *reflection.FormatAnnotation) string {
	if annotation == nil {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("|fmt:")
	builder.WriteString(annotation.Name)
	if len(annotation.Params) > 0 {
		builder.WriteByte(':')
		builder.WriteString(canonicalLiteralMap(annotation.Params))
	}
	return builder.String()
}

// mockSamplesKey is the one format param that is NOT id-relevant; every other one is (`message` included). A mock
// `generator` stays IN: equal ids share one node, so `firstName` / `lastName` twins would share one generator.
// Samples are generation metadata read only by the mock-data emitter, not validation behaviour, so two
// formats identical but for their sample pools describe the SAME validator and MUST dedup onto one cache
// entry. `message` stays folded in because it changes the emitted validator's error `val`, and a pattern's
// `source`/`flags` stay because they ARE the check. Two sites that dedup onto one entry but declare
// DIFFERENT sample pools are a build ERROR (diagnostics.CodeFMTSampleConflict), never a guess
// hidden in the id.
const mockSamplesKey = "mockSamples"

// canonicalLiteralMap serialises a literal-value map with sorted keys at every nesting depth so equivalent
// maps hash to the same string. `mockSamples` is skipped at every depth (top-level params, a nested
// `pattern`, or a `disallowed*`/`allowed*` op object) so samples never enter the id.
func canonicalLiteralMap(values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key == mockSamplesKey {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return "{}"
	}
	sort.Strings(keys)
	var builder strings.Builder
	builder.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Quote(key))
		builder.WriteByte(':')
		builder.WriteString(canonicalLiteralValue(values[key]))
	}
	builder.WriteByte('}')
	return builder.String()
}

func canonicalLiteralValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		// json.Marshal canonicalises ints vs floats (`1` and `1.0` both → "1"), so it gives a stable numeric repr.
		bytes, err := json.Marshal(typed)
		if err == nil {
			return string(bytes)
		}
		return fmt.Sprintf("%v", typed)
	case map[string]any:
		return canonicalLiteralMap(typed)
	case []any:
		var builder strings.Builder
		builder.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				builder.WriteByte(',')
			}
			builder.WriteString(canonicalLiteralValue(item))
		}
		builder.WriteByte(']')
		return builder.String()
	default:
		return strconv.Quote(fmt.Sprintf("%v", value))
	}
}

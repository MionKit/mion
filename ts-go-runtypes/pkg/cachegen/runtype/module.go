// Package runtype is the runType cache generator: it serializes resolved
// tsgo types into reflection.RunType records and compiles the per-entry
// virtual-module tuples consumers import (see entries.go and the shared
// assembler in pkg/compiler/entrymodules).
package runtype

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// transformsByOverride: the transform of this formatted collection or object runs a user's override, its own or of a
// part. Only then does the mock run it on a drawn value: the walker alone misses the override of a type with no format.
func transformsByOverride(runType *reflection.RunType, nodes map[string]*reflection.RunType) bool {
	if runType.FormatAnnotation == nil || !runType.FormatAnnotation.IsStructural() {
		return false
	}
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, nodes) }
	return reflection.MockReaches(runType, resolve, func(node *reflection.RunType) bool {
		return node.Overrides["formatTransform"] != ""
	})
}

// renderFactoryArgs builds the positional-arg slice for one `rt(…)` call. An absent slot renders as "", so the
// comma-join leaves a JS array HOLE that reads back as undefined under the runtime's index-only access at zero
// bytes. Trailing holes are trimmed; the first two args (`id`, `kind`) are always present.
// Non-roots pass the zero rootFacts; marks is mockMarks' answer; fixedTuples adds the fixed-length tuple slots (22, 23).
func renderFactoryArgs(runType *reflection.RunType, root rootFacts, marks map[string]string, nodes map[string]*reflection.RunType, fixedTuples bool) []string {
	jsonMaxArg := ""
	if root.jsonMax > 0 {
		jsonMaxArg = strconv.Itoa(root.jsonMax)
	}
	flags := runType.Flags
	if root.encoderOnly {
		flags = append(slices.Clip(flags), "encoderOnly")
	}
	if mark := marks[runType.ID]; mark != "" {
		flags = append(slices.Clip(flags), mark)
	}
	if transformsByOverride(runType, nodes) {
		flags = append(slices.Clip(flags), "transformOverride")
	}
	args := []string{
		quoteJS(runType.ID),                    // 0: id
		strconv.Itoa(int(runType.Kind)),        // 1: kind
		subKindArg(runType.SubKind),            // 2: subKind
		stringArg(runType.TypeName),            // 3: typeName
		stringArg(runType.Name),                // 4: name
		literalArg(runType),                    // 5: literal
		boolArg(runType.Optional),              // 6: optional
		boolArg(runType.Readonly),              // 7: readonly
		boolArg(runType.IsAbstract),            // 8: isAbstract
		boolArg(runType.IsStatic),              // 9: isStatic
		intPtrArg(runType.Visibility),          // 10: visibility
		boolArg(runType.IsSafeName),            // 11: isSafeName
		intPtrArg(runType.Position),            // 12: position
		boolArg(runType.IsCircular),            // 13: isCircular
		flagsArg(flags),                        // 14: flags
		stringArg(runType.Description),         // 15: description
		jsonArg(runType.DefaultVal),            // 16: defaultVal
		enumArg(runType.EnumVal),               // 17: enumVal
		valuesArg(runType.Values),              // 18: values
		boolArg(runType.NotSupported),          // 19: notSupported
		boolArg(runType.NonEnumerable),         // 20: nonEnumerable
		jsonMaxArg,                             // 21: jsonMaxBytes (reflection roots only)
		absentArg(runType, nodes, fixedTuples), // 22: absent (fixedTuples, optional tuple members only)
		fixedWireArg(runType, fixedTuples),     // 23: fixedWire (fixedTuples, tuples only)
	}
	return trimTrailingUndefined(args)
}

// absentArg uses the JSON encoders' own helper, so a client writing params without an encoder agrees with them.
func absentArg(runType *reflection.RunType, nodes map[string]*reflection.RunType, fixedTuples bool) string {
	if !fixedTuples || runType.Kind != reflection.KindTupleMember || !runType.Optional || runType.Child == nil {
		return ""
	}
	return typefunctions.AbsentMarker(runType.Child, func(ref *reflection.RunType) *reflection.RunType { return nodes[ref.ID] })
}

// fixedWireArg marks a tuple written at full length, which a client must lay its params out for.
func fixedWireArg(runType *reflection.RunType, fixedTuples bool) string {
	if !fixedTuples || runType.Kind != reflection.KindTuple {
		return ""
	}
	return "1"
}

// subKindArg renders a SubKind value or a hole ("") when zero, zero being the "not applicable" sentinel.
func subKindArg(value reflection.ReflectionSubKind) string {
	if value == reflection.SubKindNone {
		return ""
	}
	return strconv.Itoa(int(value))
}

// stringArg returns a hole ("") for an empty string field, otherwise a single-quoted JS string literal (quoteJS).
func stringArg(value string) string {
	if value == "" {
		return ""
	}
	return quoteJS(value)
}

// boolArg returns `"!0"` (the 2-char form of `true`) or a hole (""). False counts as absent to keep the call
// site compact; the own-key still exists on the cache entry because the skeleton's factory pre-declares it.
func boolArg(value bool) string {
	if value {
		return "!0"
	}
	return ""
}

// intPtrArg renders a *int as decimal or a hole ("") when nil: `Position == 0` is meaningful and must
// round-trip as `"0"`, not as a hole.
func intPtrArg(value *int) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value)
}

// literalArg renders the `literal` slot; a footer-special literal (bigint, symbol) stays a hole ("") here and
// the footer assignment patches it in place.
func literalArg(runType *reflection.RunType) string {
	if runType.Literal == nil {
		return ""
	}
	if isFooterLiteral(runType) {
		return ""
	}
	return mustJSLiteral(runType.Literal)
}

// jsonArg returns a hole ("") for nil, otherwise the JS-literal encoding.
func jsonArg(value any) string {
	if value == nil {
		return ""
	}
	return mustJSLiteral(value)
}

// flagsArg renders a []string as a JS array literal or a hole ("") when empty.
func flagsArg(flags []string) string {
	if len(flags) == 0 {
		return ""
	}
	return mustJSLiteral(flags)
}

// enumArg renders an enum map or a hole ("") when empty/nil.
func enumArg(enum map[string]any) string {
	if len(enum) == 0 {
		return ""
	}
	return mustJSLiteral(enum)
}

// valuesArg renders a []any or a hole ("") when empty.
func valuesArg(values []any) string {
	if len(values) == 0 {
		return ""
	}
	return mustJSLiteral(values)
}

// trimTrailingUndefined drops trailing holes ("") so `rt(…)` calls stay compact; id and kind are always
// emitted, so the minimum length is 2.
func trimTrailingUndefined(args []string) []string {
	end := len(args)
	for end > 2 && args[end-1] == "" {
		end--
	}
	return args[:end]
}

// cacheRef turns a hash id into the generated lookup expression, e.g. `c('Lrjx')`: `c` is the skeleton's alias
// for `rtUtils.useRunType`, declared in its `initCache(rtUtils)` body and closed over by factory and footer alike.
func cacheRef(id string) string {
	return "c(" + quoteJS(id) + ")"
}

// isFooterLiteral reports whether runType.Literal needs footer construction (bigint / symbol) rather than inline JSON.
func isFooterLiteral(runType *reflection.RunType) bool {
	if runType.Literal == nil {
		return false
	}
	for _, flag := range runType.Flags {
		if flag == "bigint" || flag == "symbol" {
			return true
		}
	}
	return false
}

// writeFooter fills runType's reference-bearing fields and runtime-special values into the module-local `cache`
// table via `c('<id>')` registry lookups. Used ONLY by the allModules per-node layout (CollectEntriesPerNode):
// the default data bundle carries ref relations as row INDICES in its parallel `rels` array (relationSlots)
// and keeps just the expression-specials in a residual footer (writeBundleSpecials).
func writeFooter(buffer *strings.Builder, runType *reflection.RunType) {
	name := cacheRef(runType.ID)
	if runType.Child != nil {
		buffer.WriteString(fmt.Sprintf("%s.child = %s;\n", name, derefExpr(runType.Child)))
	}
	if runType.Index != nil {
		buffer.WriteString(fmt.Sprintf("%s.index = %s;\n", name, derefExpr(runType.Index)))
	}
	if runType.Return != nil {
		buffer.WriteString(fmt.Sprintf("%s.return = %s;\n", name, derefExpr(runType.Return)))
	}
	if runType.IndexT != nil {
		buffer.WriteString(fmt.Sprintf("%s.indexType = %s;\n", name, derefExpr(runType.IndexT)))
	}
	if len(runType.Parameters) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.parameters = [%s];\n", name, joinRefs(runType.Parameters)))
	}
	if len(runType.Children) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.children = [%s];\n", name, joinRefs(runType.Children)))
	}
	// safeUnionChildren: the same ref objects as Children, reordered so superset shapes precede their subsets.
	if len(runType.SafeUnionChildren) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.safeUnionChildren = [%s];\n", name, joinRefs(runType.SafeUnionChildren)))
	}
	// unionDiscriminators: parallel to safeUnionChildren, entry i refs the discriminator inside safeUnionChildren[i].
	if len(runType.UnionDiscriminators) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.unionDiscriminators = [%s];\n", name, joinRefs(runType.UnionDiscriminators)))
	}
	// The object-literal types surviving a collapsed `primitive & {brand}` intersection.
	if len(runType.TypeMeta) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.typeMeta = [%s];\n", name, joinRefs(runType.TypeMeta)))
	}
	if runType.FormatAnnotation != nil {
		writeFormatAnnotation(buffer, name, runType)
	}
	if len(runType.Contains) > 0 {
		writeContains(buffer, name, runType)
	}
	if len(runType.PatternProps) > 0 {
		writePatternProps(buffer, name, runType)
	}
	if len(runType.PropNames) > 0 {
		writePropNames(buffer, name, runType)
	}
	if len(runType.TypeArguments) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.typeArguments = [%s];\n", name, joinRefs(runType.TypeArguments)))
	}
	if len(runType.Arguments) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.arguments = [%s];\n", name, joinRefs(runType.Arguments)))
	}
	if len(runType.ExtendsArguments) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.extendsArguments = [%s];\n", name, joinRefs(runType.ExtendsArguments)))
	}
	if len(runType.Implements) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.implements = [%s];\n", name, joinRefs(runType.Implements)))
	}
	if len(runType.Extends) > 0 {
		buffer.WriteString(fmt.Sprintf("%s.extends = [%s];\n", name, joinRefs(runType.Extends)))
	}
	// Only the narrow half: the slot specials were written above, and the full call would emit them twice.
	writeExpressionSpecials(buffer, name, runType)
}

// relationSlots builds one bundle node's relation row (encoding: relRef); an empty row is a leaf, a bundle-level hole.
// Slot order MUST match RUN_TYPE_REL_KEYS and wireBundleRelations in packages/run-types/src/runtypes/entryTuple.ts.
// child/children lead as the most common, keeping the usual row one or two slots long.
// classType / formatAnnotation / footer literals are JS expressions the residual footer writes (writeBundleSpecials).
func relationSlots(runType *reflection.RunType, indexOf map[string]int) []string {
	slots := []string{
		relRef(runType.Child, indexOf),                // 0 child
		relRefs(runType.Children, indexOf),            // 1 children
		relRef(runType.Index, indexOf),                // 2 index
		relRef(runType.Return, indexOf),               // 3 return
		relRef(runType.IndexT, indexOf),               // 4 indexType
		relRefs(runType.Parameters, indexOf),          // 5 parameters
		relRefs(runType.SafeUnionChildren, indexOf),   // 6 safeUnionChildren
		relRefs(runType.UnionDiscriminators, indexOf), // 7 unionDiscriminators
		relRefs(runType.TypeMeta, indexOf),            // 8 typeMeta
		relRefs(runType.TypeArguments, indexOf),       // 9 typeArguments
		relRefs(runType.Arguments, indexOf),           // 10 arguments
		relRefs(runType.ExtendsArguments, indexOf),    // 11 extendsArguments
		relRefs(runType.Implements, indexOf),          // 12 implements
		relRefs(runType.Extends, indexOf),             // 13 extends
	}
	return trimTrailingHoles(slots)
}

// relRef renders one relation target: the row index of a bundle ref (a bare integer), the quoted id for a ref
// whose target is NOT a bundle row (the runtime resolves it via useRunType), an inline JS literal for a non-ref
// child, or "" (a hole) when nil.
func relRef(child *reflection.RunType, indexOf map[string]int) string {
	if child == nil {
		return ""
	}
	if child.Kind == reflection.KindRef {
		if index, ok := indexOf[child.ID]; ok {
			return strconv.Itoa(index)
		}
		return quoteJS(child.ID)
	}
	return inlineNode(child)
}

// inlineNode renders a non-ref child (an enum's index type) without `family`, which the TS `RunType` does not declare.
func inlineNode(runType *reflection.RunType) string {
	shipped := *runType
	shipped.Family = reflection.FamilyUnknown
	encoded, err := json.Marshal(&shipped)
	if err != nil {
		return fmt.Sprintf("/* json err: %v */ undefined", err)
	}
	var generic any
	if err := json.Unmarshal(encoded, &generic); err != nil {
		return fmt.Sprintf("/* json err: %v */ undefined", err)
	}
	return mustJSLiteral(generic)
}

// relRefs renders an array relation slot as `[<ref0>,<ref1>,…]`, or "" when empty; elements go through relRef,
// so row indices, inline literals and quoted ids can mix in one array.
func relRefs(children []*reflection.RunType, indexOf map[string]int) string {
	if len(children) == 0 {
		return ""
	}
	parts := make([]string, len(children))
	for i, child := range children {
		parts[i] = relRef(child, indexOf)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// trimTrailingHoles drops the trailing run of hole entries ("") from a slice.
func trimTrailingHoles(slots []string) []string {
	end := len(slots)
	for end > 0 && slots[end-1] == "" {
		end--
	}
	return slots[:end]
}

// hasBundleSpecials reports whether a node needs a residual footer line: a runtime-special value that is a JS
// EXPRESSION rather than index-able data.
func hasBundleSpecials(runType *reflection.RunType) bool {
	return runType.FormatAnnotation != nil ||
		(runType.ClassRef != nil && runType.ClassRef.Builtin != "") ||
		isFooterLiteral(runType) ||
		len(runType.Contains) > 0 ||
		len(runType.PatternProps) > 0 ||
		len(runType.PropNames) > 0
}

// writeBundleSpecials writes the residual footer lines for the runtime-special fields that can't ride the
// index-based `rels` array because they are JS EXPRESSIONS, not data: the builtin classType (possibly
// namespace-qualified, like Temporal.PlainDate), the footer-only bigint/symbol literal, and formatAnnotation.
// Only self lookups (`c('<id>')`), so the residual stays a hole for the common object/array/union node.
func writeBundleSpecials(buffer *strings.Builder, runType *reflection.RunType) {
	name := cacheRef(runType.ID)
	if runType.FormatAnnotation != nil {
		writeFormatAnnotation(buffer, name, runType)
	}
	// Structured entries, not bare refs, so they ride the residual footer in the bundle layout too. Their child
	// derefs go through the registry, which resolves bundle rows as well: rows register before this footer runs.
	if len(runType.Contains) > 0 {
		writeContains(buffer, name, runType)
	}
	if len(runType.PatternProps) > 0 {
		writePatternProps(buffer, name, runType)
	}
	if len(runType.PropNames) > 0 {
		writePropNames(buffer, name, runType)
	}
	writeExpressionSpecials(buffer, name, runType)
}

// writeExpressionSpecials writes the residual lines BOTH layouts need exactly once: the builtin classType and
// the footer-only bigint/symbol literal. writeFooter emits the slot specials itself and calls only this half.
func writeExpressionSpecials(buffer *strings.Builder, name string, runType *reflection.RunType) {
	// Built-in constructors are looked up on globalThis, so the generated module needs zero runtime imports.
	if runType.ClassRef != nil && runType.ClassRef.Builtin != "" {
		buffer.WriteString(fmt.Sprintf("%s.classType = globalThis.%s;\n", name, runType.ClassRef.Builtin))
	}
	if isFooterLiteral(runType) {
		buffer.WriteString(fmt.Sprintf("%s.literal = %s;\n", name, footerLiteralExpr(runType)))
	}
}

// writeContains emits the `<ref>.contains = [{child, min, max}, …];` line, read by the mock walker and by the
// negation matcher's occurrence counting.
func writeContains(buffer *strings.Builder, name string, runType *reflection.RunType) {
	entries := make([]string, 0, len(runType.Contains))
	for _, containsCheck := range runType.Contains {
		entries = append(entries, fmt.Sprintf("{child: %s, min: %s, max: %s}",
			derefExpr(containsCheck.Child),
			strconv.FormatFloat(containsCheck.Min, 'g', -1, 64),
			strconv.FormatFloat(containsCheck.Max, 'g', -1, 64)))
	}
	buffer.WriteString(fmt.Sprintf("%s.contains = [%s];\n", name, strings.Join(entries, ", ")))
}

// writePatternProps / writePropNames: the patternProperties / propertyNames runtime mirrors, used for key
// mocking and negation matching.
func writePatternProps(buffer *strings.Builder, name string, runType *reflection.RunType) {
	entries := make([]string, 0, len(runType.PatternProps))
	for _, patternProp := range runType.PatternProps {
		entries = append(entries, fmt.Sprintf("{source: %s, key: %s, value: %s}",
			quoteJS(patternProp.Source), derefExpr(patternProp.Key), derefExpr(patternProp.Value)))
	}
	buffer.WriteString(fmt.Sprintf("%s.patternProps = [%s];\n", name, strings.Join(entries, ", ")))
}

func writePropNames(buffer *strings.Builder, name string, runType *reflection.RunType) {
	entries := make([]string, 0, len(runType.PropNames))
	for _, propNames := range runType.PropNames {
		entries = append(entries, derefExpr(propNames))
	}
	buffer.WriteString(fmt.Sprintf("%s.propNames = [%s];\n", name, strings.Join(entries, ", ")))
}

// writeFormatAnnotation emits the `<ref>.formatAnnotation = {…};` line, a TypeFormat brand's name + params as a
// JSON object literal (valid JS), read by the runtime for mock generation and format-formatter lookup.
// Params is already JSON-serialisable (RegexpParam included, as {source,flags}).
func writeFormatAnnotation(buffer *strings.Builder, name string, runType *reflection.RunType) {
	if encoded, err := json.Marshal(runType.FormatAnnotation); err == nil {
		buffer.WriteString(fmt.Sprintf("%s.formatAnnotation = %s;\n", name, string(encoded)))
	}
}

// footerLiteralExpr renders a runtime-special literal as a JS expression.
func footerLiteralExpr(runType *reflection.RunType) string {
	for _, flag := range runType.Flags {
		if flag == "bigint" {
			literalString, _ := runType.Literal.(string)
			return "BigInt(" + quoteJS(literalString) + ")"
		}
		if flag == "symbol" {
			if literalMap, ok := runType.Literal.(map[string]any); ok {
				if name, ok := literalMap["symbol"].(string); ok {
					return "Symbol(" + quoteJS(name) + ")"
				}
			}
			return "Symbol()"
		}
	}
	return mustJSLiteral(runType.Literal)
}

// derefExpr renders one child slot for the per-node footer; the data bundle uses relationSlots / relRef instead.
func derefExpr(runType *reflection.RunType) string {
	if runType == nil {
		return "undefined"
	}
	if runType.Kind == reflection.KindRef {
		return cacheRef(runType.ID)
	}
	return inlineNode(runType)
}

func joinRefs(runTypes []*reflection.RunType) string {
	parts := make([]string, len(runTypes))
	for i, runType := range runTypes {
		parts[i] = derefExpr(runType)
	}
	return strings.Join(parts, ", ")
}

// quoteJS renders a Go string as a SINGLE-quoted JS string literal: the resolver protocol JSON-encodes the
// body, so every `"` would cost an extra escape byte on the wire.
func quoteJS(value string) string {
	quoted := jsquote.GoForm(value)
	inner := quoted[1 : len(quoted)-1]
	inner = strings.ReplaceAll(inner, `\"`, `"`)
	inner = strings.ReplaceAll(inner, `'`, `\'`)
	return "'" + inner + "'"
}

// mustJSLiteral renders an arbitrary value as a JS source-level literal, on quoteJS's wire-size motivation.
func mustJSLiteral(value any) string {
	var builder strings.Builder
	writeJSLiteral(&builder, value)
	return builder.String()
}

func writeJSLiteral(builder *strings.Builder, value any) {
	switch typed := value.(type) {
	case nil:
		builder.WriteString("null")
	case bool:
		if typed {
			builder.WriteString("!0")
		} else {
			builder.WriteString("!1")
		}
	case string:
		builder.WriteString(quoteJS(typed))
	case []any:
		builder.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				builder.WriteByte(',')
			}
			writeJSLiteral(builder, item)
		}
		builder.WriteByte(']')
	case []string:
		builder.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				builder.WriteByte(',')
			}
			builder.WriteString(quoteJS(item))
		}
		builder.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		builder.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				builder.WriteByte(',')
			}
			builder.WriteString(quoteJS(key))
			builder.WriteByte(':')
			writeJSLiteral(builder, typed[key])
		}
		builder.WriteByte('}')
	default:
		if number, ok := value.(float64); ok && math.IsInf(number, 0) {
			// JSON has no infinite number.
			text, _ := schemadoc.FormatNumberLiteral(number)
			builder.WriteString(text)
			return
		}
		encoded, err := json.Marshal(typed)
		if err != nil {
			fmt.Fprintf(builder, "/* json err: %v */ undefined", err)
			return
		}
		builder.Write(encoded)
	}
}

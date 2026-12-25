package schemadoc

// The runtime JSON-Schema document renderer: walks a reflection.RunType graph and renders ONE
// self-contained document as JS object-literal source, the body the `jsc` cache family emits, served
// through the StandardJSONSchemaV1 converter and pinned by the corpus golden in pkg/convert. The
// document is descriptive, one-way output, so an unspellable corner DEGRADES to its closest honest
// under-constraint (usually `{}`) with a Warning instead of failing the build. Notable spellings:
//
//   - references: no declaration table. A back-edge to the ROOT renders `{$ref: '#'}`, any other, and a
//     large type that repeats, renders `{$ref: '#/$defs/<id>'}` with its body appended to the root's `$defs`;
//   - user classes render STRUCTURALLY (nominal identity is a validator concern, not a document one);
//   - enums render as their value list;
//   - method / call-signature members DROP, the same projection DataOnly applies.

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Warning is one degradation notice a render emitted.
type Warning struct {
	Message string
}

// Document is a rendered schema document: JS object-literal source plus the warnings from the walk.
type Document struct {
	Source   string
	Warnings []Warning
}

// UnionWireLayout is the renderer's view of a union's WIRE layout, a projection of the JSON serializer's
// FlatLayout (cachegen/typefunctions, union_flat_layout.go) provided by the caller so the document
// describes the exact pairs the encoder writes. With no pair (hasDiscriminator) the natural spelling (enum / anyOf /
// oneOf) is the wire truth.
type UnionWireLayout struct {
	// NeedsDiscriminator: every member travels as `[index, value]`, the merged object as `[-1, object]`.
	NeedsDiscriminator bool
	// Atomics carries the per-member-dispatch members with their wire index.
	Atomics []UnionWireAtomic
	// Objects are the mergeable object members, written as one merged object.
	Objects []*reflection.RunType
	// MergedProps is the merged-object property list, first-appearance order.
	MergedProps []UnionWireProp
}

// UnionWireAtomic is one atomic-bucket member: its node and wire index.
type UnionWireAtomic struct {
	Node  *reflection.RunType
	Index int
}

// UnionWireProp is one merged-object property. Candidates keeps the serializer's sub-index positions:
// a stripped candidate stays nil so the surviving indices do not shift.
type UnionWireProp struct {
	Name       string
	IsSafeName bool
	// Required mirrors the layout: declared non-optionally by EVERY object member, so the key always travels.
	Required   bool
	Candidates []*reflection.RunType
	// NeedsDiscriminator: every candidate's value travels as `[subIndex, value]`.
	NeedsDiscriminator bool
}

// hasDiscriminator reports a member or a merged prop candidate written `[index, value]`.
func (wire *UnionWireLayout) hasDiscriminator() bool {
	if wire.NeedsDiscriminator {
		return true
	}
	for _, prop := range wire.MergedProps {
		if prop.NeedsDiscriminator {
			return true
		}
	}
	return false
}

// UnionLayoutFn supplies the wire layout for a union node.
type UnionLayoutFn func(union *reflection.RunType) *UnionWireLayout

// AbsentMarkerFn answers the marker (`0`, `null` or `false`) a missing optional tuple slot holding child is written as.
type AbsentMarkerFn func(child *reflection.RunType) string

// WireHooks hands the renderer the encoders' own wire decisions, so the document and the encoder cannot disagree.
type WireHooks struct {
	// UnionLayout nil spells every union in its natural form, correct for raw unions and the convert-parity path.
	UnionLayout UnionLayoutFn
	// FixedTuples renders tuples in the fixedTuples wire, each slot admitting AbsentMarker's marker; off, the short tuple.
	FixedTuples bool
	// AbsentMarker is read only with FixedTuples.
	AbsentMarker AbsentMarkerFn
	// TemplateKeyPattern is the validator's regex for a template literal index key; nil, the wildcard pattern.
	TemplateKeyPattern func(key *reflection.RunType) string
}

// RenderDocumentWire renders root's JSON-Schema; deref maps `{kind: ref, id}` sentinels to nodes (identity once wired).
// The jsc cache emitter passes the REAL FlatLayout and markers.
func RenderDocumentWire(root *reflection.RunType, deref func(*reflection.RunType) *reflection.RunType, hooks WireHooks) Document {
	document, repeated := renderDocument(root, deref, hooks, nil)
	if len(repeated) > 0 {
		document, _ = renderDocument(root, deref, hooks, repeated)
	}
	return document
}

func renderDocument(root *reflection.RunType, deref func(*reflection.RunType) *reflection.RunType, hooks WireHooks, shared map[string]bool) (Document, map[string]bool) {
	renderState := &docRenderer{repeats: reflection.NewRepeatTracker(shared), deref: deref, layoutFor: hooks.UnionLayout, fixedTuples: hooks.FixedTuples, markerFor: hooks.AbsentMarker, templateKeyPattern: hooks.TemplateKeyPattern, walking: map[string]bool{}, defs: map[string]*reflection.RunType{}}
	resolvedRoot := renderState.resolve(root)
	if resolvedRoot != nil {
		renderState.rootID = resolvedRoot.ID
	}
	body := renderState.expr(root)
	// A def body may register more defs; bounded because each renders once and the node set is finite.
	rendered := map[string]string{}
	for {
		pendingIDs := make([]string, 0, len(renderState.defs))
		for id := range renderState.defs {
			if _, done := rendered[id]; !done {
				pendingIDs = append(pendingIDs, id)
			}
		}
		if len(pendingIDs) == 0 {
			break
		}
		sort.Strings(pendingIDs)
		for _, id := range pendingIDs {
			rendered[id] = renderState.expr(renderState.defs[id])
		}
	}
	if len(rendered) > 0 {
		ids := make([]string, 0, len(rendered))
		for id := range rendered {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		defParts := make([]string, 0, len(ids))
		for _, id := range ids {
			defParts = append(defParts, fmt.Sprintf("%s: %s", QuoteSingle(id), rendered[id]))
		}
		defsClause := fmt.Sprintf("$defs: {%s}", strings.Join(defParts, ", "))
		if body == "{}" {
			body = "{" + defsClause + "}"
		} else if strings.HasSuffix(body, "}") {
			body = body[:len(body)-1] + ", " + defsClause + "}"
		}
	}
	return Document{Source: body, Warnings: renderState.warnings}, renderState.repeats.Repeated
}

type docRenderer struct {
	deref              func(*reflection.RunType) *reflection.RunType
	layoutFor          UnionLayoutFn
	fixedTuples        bool
	markerFor          AbsentMarkerFn
	templateKeyPattern func(*reflection.RunType) string
	rootID             string
	walking            map[string]bool
	defs               map[string]*reflection.RunType
	warnings           []Warning
	repeats            *reflection.RepeatTracker
}

func (r *docRenderer) resolve(node *reflection.RunType) *reflection.RunType {
	if node != nil && node.Kind == reflection.KindRef && r.deref != nil {
		return r.deref(node)
	}
	return node
}

func (r *docRenderer) warn(format string, args ...any) {
	r.warnings = append(r.warnings, Warning{Message: fmt.Sprintf(format, args...)})
}

// degrade records a warning and renders the honest under-constraint.
func (r *docRenderer) degrade(format string, args ...any) string {
	r.warn(format, args...)
	return "{}"
}

// expr renders one node. Total: every node renders something.
func (r *docRenderer) expr(node *reflection.RunType) string {
	node = r.resolve(node)
	if node == nil {
		return r.degrade("an unresolved reference rendered as {} (any value)")
	}
	mark := r.repeats.Open()
	if node.ID != "" {
		if node.ID == r.rootID && len(r.walking) > 0 {
			return "{$ref: '#'}"
		}
		if r.walking[node.ID] || (len(r.walking) > 0 && r.repeats.MustRefer(node.ID)) {
			r.defs[node.ID] = node
			return fmt.Sprintf("{$ref: '#/$defs/%s'}", node.ID)
		}
		r.walking[node.ID] = true
		defer delete(r.walking, node.ID)
	}
	text := ""
	if len(node.TypeMeta) > 0 {
		text = r.metaText(node)
	} else {
		text = r.docVisitor(node)
	}
	r.repeats.Close(node.ID, mark)
	return text
}

// metaText renders a metadata intersection: the base's own keywords, the metadata beside them under tsMeta.
func (r *docRenderer) metaText(node *reflection.RunType) string {
	baseNode := *node
	baseNode.TypeMeta = nil
	baseNode.ID = ""
	baseText := r.docVisitor(&baseNode)
	metaTexts := make([]string, 0, len(node.TypeMeta))
	for _, metaRef := range node.TypeMeta {
		if r.resolve(metaRef) == nil {
			return r.degrade("a metadata intersection with an unresolved member rendered as {}")
		}
		metaTexts = append(metaTexts, r.expr(metaRef))
	}
	metaKeyword := fmt.Sprintf("tsMeta: [%s]}", strings.Join(metaTexts, ", "))
	if baseText == "{}" {
		return "{" + metaKeyword
	}
	return strings.TrimSuffix(baseText, "}") + ", " + metaKeyword
}

func (r *docRenderer) docVisitor(node *reflection.RunType) string {
	if annotation := node.FormatAnnotation; annotation != nil && !IsStructuralAnnotation(annotation) {
		family, _, known := LeafFormat(annotation)
		if !known {
			return r.degrade("format family %q has no document spelling; rendered as {}", annotation.Name)
		}
		paramsText, paramsOK := PrintFormatParams(annotation.Params, family.BigintParams)
		if family.BigintParams {
			paramsText, paramsOK = PrintBigintParamsAsDigits(annotation.Params)
		}
		if !paramsOK {
			return r.degrade("format family %q carries unrenderable params; rendered as {}", annotation.Name)
		}
		parts := []string{FormatWireParts(family, annotation)}
		if mirrored := StandardParamKeywords(annotation.Params, family); mirrored != "" {
			parts = append(parts, mirrored)
		}
		parts = append(parts, fmt.Sprintf("rtFormat: %s", QuoteSingle(annotation.Name)))
		if len(annotation.Params) > 0 {
			parts = append(parts, fmt.Sprintf("rtFormatParams: %s", paramsText))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	switch node.Kind {
	case reflection.KindString:
		return "{type: 'string'}"
	case reflection.KindNumber:
		return "{type: 'number'}"
	case reflection.KindBoolean:
		return "{type: 'boolean'}"
	case reflection.KindNull:
		return "{type: 'null'}"
	case reflection.KindUnknown:
		return "{}"
	case reflection.KindNever:
		return "{not: {}}"
	case reflection.KindAny:
		return "{jsType: 'any'}"
	case reflection.KindUndefined:
		return "{type: 'null', jsType: 'undefined'}"
	case reflection.KindVoid:
		return "{type: 'null', jsType: 'void'}"
	case reflection.KindSymbol:
		return "{jsType: 'symbol'}"
	case reflection.KindBigInt:
		return "{type: 'string', pattern: '^-?[0-9]+$', jsType: 'bigint'}"
	case reflection.KindLiteral:
		if IsBigIntLiteral(node) {
			digits, ok := node.Literal.(string)
			if !ok {
				return r.degrade("a bigint literal with a non-string payload rendered as {}")
			}
			return fmt.Sprintf("{type: 'string', const: %s, jsType: 'bigint'}", QuoteSingle(strings.TrimSuffix(digits, "n")))
		}
		literalText, ok := LiteralValueText(node)
		if !ok {
			return r.degrade("%s has no document spelling; rendered as {}", KindLabel(node.Kind))
		}
		return fmt.Sprintf("{const: %s}", literalText)
	case reflection.KindArray:
		childText := r.expr(node.Child)
		defaulted := DefaultedStructuralParams(StructuralAnnotationParams(node))
		if HasStructuralPayload(node) {
			parts := r.structuralParts(node, StructuralAnnotationParams(node), keyRules{})
			return fmt.Sprintf("{type: 'array', items: %s, %s%s}", childText, strings.Join(parts, ", "), RTFormatParamsSuffix(defaulted))
		}
		return fmt.Sprintf("{type: 'array', items: %s%s}", childText, RTFormatParamsSuffix(defaulted))
	case reflection.KindPromise:
		childText := r.expr(node.Child)
		return fmt.Sprintf("{jsType: 'Promise', jsResolved: %s}", childText)
	case reflection.KindClass:
		return r.classText(node)
	case reflection.KindRegexp:
		return r.degrade("a RegExp rendered as {} (it never reaches the wire)")
	case reflection.KindEnum:
		return r.enumText(node)
	case reflection.KindUnion:
		return r.unionText(node)
	case reflection.KindObjectLiteral:
		return r.objectText(node)
	case reflection.KindTuple:
		return r.tupleText(node)
	case reflection.KindTemplateLiteral:
		return r.templateText(node)
	case reflection.KindFunction, reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature:
		return r.functionText(node)
	case reflection.KindObject:
		return r.objectKeywordText(node)
	case reflection.KindProperty, reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindInfer, reflection.KindRef:
		return r.degrade("%s has no document spelling; rendered as {}", KindLabel(node.Kind))
	}
	panic("unreachable")
}

// classText renders class kinds: natives keep their dialect spellings (printer parity), a user class structural.
func (r *docRenderer) classText(node *reflection.RunType) string {
	switch node.SubKind {
	case reflection.SubKindDate:
		return "{type: 'string', format: 'date-time', jsType: 'Date'}"
	case reflection.SubKindUrl:
		return "{type: 'string', format: 'uri', jsType: 'URL'}"
	case reflection.SubKindMap:
		arguments := r.nativeArguments(node)
		if len(arguments) != 2 {
			return r.degrade("a Map with an unreadable argument list rendered as {}")
		}
		return fmt.Sprintf(
			"{type: 'array', items: {type: 'array', prefixItems: [%s, %s], minItems: 2, items: false}, jsType: 'Map'%s}",
			r.expr(arguments[0]), r.expr(arguments[1]), r.collectionBag(node, ""))
	case reflection.SubKindSet:
		arguments := r.nativeArguments(node)
		if len(arguments) != 1 {
			return r.degrade("a Set with an unreadable argument list rendered as {}")
		}
		return fmt.Sprintf("{type: 'array', items: %s, uniqueItems: true, jsType: 'Set'%s}", r.expr(arguments[0]), r.collectionBag(node, "uniqueItems"))
	case reflection.SubKindNonSerializable:
		return r.degrade("a non-serializable class rendered as {} (it never reaches the wire)")
	}
	if IsRegExpNode(node) {
		return r.degrade("a RegExp rendered as {} (it never reaches the wire)")
	}
	if info, isTemporal := reflection.TemporalInfoBySubKind(node.SubKind); isTemporal {
		wire := ""
		if format := info.WireFormat(); format != "" {
			wire = fmt.Sprintf("format: %s, ", QuoteSingle(format))
		} else if pattern := info.WirePattern(); pattern != "" {
			wire = fmt.Sprintf("pattern: %s, ", QuoteSingle(pattern))
		}
		return fmt.Sprintf("{type: 'string', %sjsType: %s}", wire, QuoteSingle(info.DialectName()))
	}
	// A user class's WIRE shape is its structural member set; the class serializer rebuilds the instance.
	return r.objectText(node)
}

// enumText renders an enum as its value list.
func (r *docRenderer) enumText(node *reflection.RunType) string {
	if len(node.Values) == 0 {
		return "{not: {}}"
	}
	parts := make([]string, 0, len(node.Values))
	for _, value := range node.Values {
		valueText, ok := ParamValueText(value, false)
		if !ok {
			return r.degrade("an enum with an unrenderable value rendered as {}")
		}
		parts = append(parts, valueText)
	}
	return fmt.Sprintf("{enum: [%s]}", strings.Join(SortArms(parts), ", "))
}

// unionText spells the serializer's arms once anything travels as an `[index, value]` pair: what the decoder reads.
// A raw union and the layout-less convert-parity path keep oneOf (exclusive brand), a plain-literal enum, or anyOf.
func (r *docRenderer) unionText(node *reflection.RunType) string {
	if r.layoutFor != nil {
		if wire := r.layoutFor(node); wire != nil && wire.hasDiscriminator() {
			return r.unionEnvelopeText(wire)
		}
	}
	return r.unionNaturalText(node)
}

// unionEnvelopeText: every member is its `[index, value]` pair when the union needs the discriminator. Arm order is
// wire order, NOT text-sorted. The object members are one merged object once a prop's candidates are pairs.
func (r *docRenderer) unionEnvelopeText(wire *UnionWireLayout) string {
	envelope := func(indexText, payload string) string {
		return fmt.Sprintf("{type: 'array', prefixItems: [{const: %s}, %s], minItems: 2, items: false}", indexText, payload)
	}
	arms := make([]string, 0, len(wire.Atomics)+1)
	for _, atomic := range wire.Atomics {
		if wire.NeedsDiscriminator {
			arms = append(arms, envelope(strconv.Itoa(atomic.Index), r.expr(atomic.Node)))
		} else {
			arms = append(arms, r.expr(atomic.Node))
		}
	}
	mergedProps := false
	for _, prop := range wire.MergedProps {
		mergedProps = mergedProps || prop.NeedsDiscriminator
	}
	if len(wire.Objects) > 0 && !mergedProps {
		objects := make([]string, 0, len(wire.Objects))
		for _, object := range wire.Objects {
			objects = append(objects, r.expr(object))
		}
		if !wire.NeedsDiscriminator {
			arms = append(arms, objects...)
		} else if len(objects) == 1 {
			arms = append(arms, envelope("-1", objects[0]))
		} else {
			arms = append(arms, envelope("-1", fmt.Sprintf("{anyOf: [%s]}", strings.Join(objects, ", "))))
		}
	}
	if len(wire.Objects) > 0 && mergedProps {
		propertyParts := make([]string, 0, len(wire.MergedProps))
		requiredParts := make([]string, 0, len(wire.MergedProps))
		for _, prop := range wire.MergedProps {
			key := prop.Name
			if !prop.IsSafeName {
				key = QuoteSingle(prop.Name)
			}
			propertyParts = append(propertyParts, fmt.Sprintf("%s: %s", key, r.mergedPropText(prop, envelope)))
			if prop.Required && !slices.ContainsFunc(prop.Candidates, r.admitsUndefined) {
				requiredParts = append(requiredParts, QuoteSingle(prop.Name))
			}
		}
		merged := "{type: 'object'"
		if len(propertyParts) > 0 {
			merged += fmt.Sprintf(", properties: {%s}", strings.Join(propertyParts, ", "))
		}
		if len(requiredParts) > 0 {
			merged += fmt.Sprintf(", required: [%s]", strings.Join(requiredParts, ", "))
		}
		merged += "}"
		if wire.NeedsDiscriminator {
			merged = envelope("-1", merged)
		}
		arms = append(arms, merged)
	}
	return fmt.Sprintf("{anyOf: [%s], jsType: 'union'}", strings.Join(arms, ", "))
}

// mergedPropText renders one merged-object property's wire: one candidate, an anyOf across them, or the
// nested `[subIndex, value]` envelopes. Candidate slice positions ARE the sub-indexes, stripped ones nil.
func (r *docRenderer) mergedPropText(prop UnionWireProp, envelope func(string, string) string) string {
	var arms []string
	for subIndex, candidate := range prop.Candidates {
		if candidate == nil {
			continue // a DataOnly-stripped candidate — never on the wire
		}
		if prop.NeedsDiscriminator {
			arms = append(arms, envelope(strconv.Itoa(subIndex), r.expr(candidate)))
		} else {
			arms = append(arms, r.expr(candidate))
		}
	}
	if len(arms) == 0 {
		return "{}"
	}
	if len(arms) == 1 {
		return arms[0]
	}
	return fmt.Sprintf("{anyOf: [%s]}", strings.Join(arms, ", "))
}

// unionNaturalText is the raw-union / layout-less spelling.
func (r *docRenderer) unionNaturalText(node *reflection.RunType) string {
	armRefs := r.wireArms(node.Children)
	allPlainLiterals := true
	var literalParts []string
	for _, armRef := range armRefs {
		arm := r.resolve(armRef)
		if arm == nil || arm.FormatAnnotation != nil || IsBigIntLiteral(arm) {
			allPlainLiterals = false
			break
		}
		switch arm.Kind {
		case reflection.KindLiteral:
			literalText, ok := LiteralValueText(arm)
			if !ok {
				allPlainLiterals = false
			} else {
				literalParts = append(literalParts, literalText)
			}
		case reflection.KindNull:
			literalParts = append(literalParts, "null")
		default:
			allPlainLiterals = false
		}
		if !allPlainLiterals {
			break
		}
	}
	if allPlainLiterals {
		return fmt.Sprintf("{enum: [%s]}", strings.Join(SortArms(literalParts), ", "))
	}
	if len(armRefs) == 1 {
		return r.expr(armRefs[0])
	}
	arms := make([]string, 0, len(armRefs))
	for _, armRef := range armRefs {
		arms = append(arms, r.expr(armRef))
	}
	return fmt.Sprintf("{anyOf: [%s]}", strings.Join(SortArms(arms), ", "))
}

// wireArms drops the union arms no encoder writes and the validator skips; a union of only those keeps them all.
func (r *docRenderer) wireArms(armRefs []*reflection.RunType) []*reflection.RunType {
	kept := make([]*reflection.RunType, 0, len(armRefs))
	for _, armRef := range armRefs {
		if r.isData(armRef) {
			kept = append(kept, armRef)
		}
	}
	if len(kept) == 0 {
		return armRefs
	}
	return kept
}

func (r *docRenderer) isData(node *reflection.RunType) bool {
	return reflection.ValueNonData(node, r.resolve) == reflection.Data
}

// keepObjectMember says whether an object member is spelled, warning when a member is dropped as unspellable.
func (r *docRenderer) keepObjectMember(member *reflection.RunType) bool {
	switch member.Kind {
	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		return false // not data — never on the wire
	case reflection.KindPropertySignature, reflection.KindProperty:
		return true
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindInfer, reflection.KindRef:
		r.warn("object member %q (%s) has no document spelling and was dropped", member.Name, KindLabel(member.Kind))
		return false
	}
	panic("unreachable")
}

// objectText renders an object shape (or a user class's structural wire). A member no encoder writes is left out.
func (r *docRenderer) objectText(node *reflection.RunType) string {
	var indexes []indexPair
	var propertyParts, requiredParts, readonlyParts []string
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.degrade("an object with an unresolved member rendered as {}")
		}
		if member.IsStatic {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			indexKey := r.resolve(member.Index)
			indexValue := r.resolve(member.Child)
			if indexKey == nil || indexValue == nil {
				return r.degrade("an index signature with an unresolved side rendered as {}")
			}
			if indexKey.Kind != reflection.KindSymbol && r.isData(indexValue) {
				indexes = append(indexes, indexPair{key: indexKey, value: indexValue})
			}
			continue
		}
		if !r.keepObjectMember(member) || reflection.IsSymbolKeyedName(member.Name) || reflection.IsUnsafePropertyName(member.Name) {
			continue
		}
		child := r.resolve(member.Child)
		if child == nil {
			return r.degrade("an object member with an unresolved child rendered as {}")
		}
		written := r.isData(child)
		if !written && !isAnnotationOnly(child) {
			continue
		}
		key := member.Name
		if !member.IsSafeName {
			key = QuoteSingle(member.Name)
		}
		propertyParts = append(propertyParts, fmt.Sprintf("%s: %s", key, r.expr(member.Child)))
		if written && !member.Optional && !r.admitsUndefined(child) {
			requiredParts = append(requiredParts, QuoteSingle(member.Name))
		}
		if member.Readonly {
			readonlyParts = append(readonlyParts, QuoteSingle(member.Name))
		}
	}
	out := "{type: 'object'"
	if len(propertyParts) > 0 {
		out += fmt.Sprintf(", properties: {%s}", strings.Join(propertyParts, ", "))
	}
	if len(requiredParts) > 0 {
		out += fmt.Sprintf(", required: [%s]", strings.Join(requiredParts, ", "))
	}
	if len(readonlyParts) > 0 {
		out += fmt.Sprintf(", tsReadonly: [%s]", strings.Join(readonlyParts, ", "))
	}
	keys := r.indexKeyRules(node, indexes)
	if keys.additional != "" {
		out += ", additionalProperties: " + keys.additional
	}
	if keys.tsIndexes != "" {
		out += ", " + keys.tsIndexes
	}
	params := StructuralAnnotationParams(node)
	if parts := r.structuralParts(node, params, keys); len(parts) > 0 {
		out += ", " + strings.Join(parts, ", ")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(params)) + "}"
}

// admitsUndefined: an `undefined` property may be missing from the JSON.
func (r *docRenderer) admitsUndefined(node *reflection.RunType) bool {
	node = r.resolve(node)
	if node == nil {
		return false
	}
	switch node.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindUndefined, reflection.KindVoid:
		return true
	case reflection.KindUnion:
		return slices.ContainsFunc(node.Children, r.admitsUndefined)
	case reflection.KindNever, reflection.KindObject, reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

// isAnnotationOnly: a value no encoder writes whose schema constrains nothing, kept to record the type.
func isAnnotationOnly(node *reflection.RunType) bool {
	return node.Kind == reflection.KindSymbol || node.Kind == reflection.KindPromise || node.Kind == reflection.KindFunction
}

type indexPair struct{ key, value *reflection.RunType }

// keyRules is what an object's index signatures say about its undeclared keys.
type keyRules struct {
	// additional is the `additionalProperties` text, "" when the object is open.
	additional string
	// patterns are `patternProperties` entries.
	patterns  []string
	tsIndexes string
}

// indexKeyRules: a string signature takes every key the narrower ones leave; without one those keys are refused.
func (r *docRenderer) indexKeyRules(node *reflection.RunType, indexes []indexPair) keyRules {
	var rules keyRules
	if len(indexes) == 0 {
		return rules
	}
	var catchAll *reflection.RunType
	for _, index := range indexes {
		if index.key.Kind == reflection.KindString {
			catchAll = index.value
		}
	}
	rules.additional = "false"
	if catchAll != nil {
		rules.additional = r.expr(catchAll)
	}
	if len(indexes) == 1 && catchAll != nil {
		return rules
	}
	// A key `patternProperties` matches is not an index key, as in the validator.
	exempt := ""
	for _, check := range node.PatternProps {
		exempt += fmt.Sprintf(`(?![\s\S]*(?:%s))`, check.Source)
	}
	pairs := make([]string, 0, len(indexes))
	for _, index := range indexes {
		pairs = append(pairs, fmt.Sprintf("{key: %s, value: %s}", r.expr(index.key), r.expr(index.value)))
		if index.key.Kind == reflection.KindString || catchAll != nil && index.value.ID != "" && index.value.ID == catchAll.ID {
			continue
		}
		pattern := strings.TrimPrefix(r.keyPattern(index.key), "^")
		rules.patterns = append(rules.patterns, fmt.Sprintf("%s: %s", QuoteSingle("^"+exempt+pattern), r.expr(index.value)))
	}
	rules.tsIndexes = fmt.Sprintf("tsIndexes: [%s]", strings.Join(pairs, ", "))
	return rules
}

// keyPattern is the anchored regex of a number or template literal index key.
func (r *docRenderer) keyPattern(key *reflection.RunType) string {
	if key.Kind == reflection.KindNumber {
		return numberKeyPattern
	}
	if r.templateKeyPattern != nil {
		if pattern := r.templateKeyPattern(key); pattern != "" {
			return pattern
		}
	}
	texts, _, ok := TemplateParts(key)
	if !ok {
		return "^" // every key
	}
	return TemplateWirePattern(texts)
}

// objectKeywordText renders the bare `object`, whose count rules read keys on an object and items on an array.
func (r *docRenderer) objectKeywordText(node *reflection.RunType) string {
	params := map[string]any{}
	for key, value := range StructuralAnnotationParams(node) {
		params[key] = value
		switch key {
		case "minProperties":
			params["minItems"] = value
		case "maxProperties":
			params["maxItems"] = value
		}
	}
	out := "{type: ['object', 'array'], jsType: 'object'"
	if parts := r.structuralParts(node, params, keyRules{}); len(parts) > 0 {
		out += ", " + strings.Join(parts, ", ")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(StructuralAnnotationParams(node))) + "}"
}

// collectionBag is leading-comma text; printedKey is one the shape already prints (a Set's `uniqueItems`), "" for none.
func (r *docRenderer) collectionBag(node *reflection.RunType, printedKey string) string {
	if !HasStructuralPayload(node) {
		return ""
	}
	params := map[string]any{}
	for key, value := range StructuralAnnotationParams(node) {
		if key == printedKey {
			continue
		}
		params[key] = value
	}
	out := ""
	if parts := r.structuralParts(node, params, keyRules{}); len(parts) > 0 {
		out = ", " + strings.Join(parts, ", ")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(params))
}

// structuralParts renders the structural params and checks as their standard keywords, merged with the index key rules.
func (r *docRenderer) structuralParts(node *reflection.RunType, params map[string]any, keys keyRules) []string {
	var parts []string
	names := make([]string, 0, len(params))
	for name := range params {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "closed" || name == "closedPatterns" || name == "additionalOwn" {
			continue
		}
		valueText, ok := ParamValueText(params[name], false)
		if !ok {
			r.warn("structural param %q carries an unrenderable value and was dropped", name)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", name, valueText))
	}
	var stacked []string
	for i, check := range node.Contains {
		text := fmt.Sprintf("contains: %s", r.expr(check.Child))
		if check.Min != 1 {
			text += fmt.Sprintf(", minContains: %s", strconv.FormatFloat(check.Min, 'g', -1, 64))
		}
		if check.Max >= 0 {
			text += fmt.Sprintf(", maxContains: %s", strconv.FormatFloat(check.Max, 'g', -1, 64))
		}
		if i == 0 {
			parts = append(parts, text)
		} else {
			stacked = append(stacked, "{"+text+"}")
		}
	}
	if len(stacked) > 0 {
		parts = append(parts, fmt.Sprintf("allOf: [%s]", strings.Join(stacked, ", ")))
	}
	patterns := make([]string, 0, len(node.PatternProps)+len(keys.patterns))
	for _, check := range node.PatternProps {
		patterns = append(patterns, fmt.Sprintf("%s: %s", QuoteSingle(check.Source), r.expr(check.Value)))
	}
	if patterns = append(patterns, keys.patterns...); len(patterns) > 0 {
		parts = append(parts, fmt.Sprintf("patternProperties: {%s}", strings.Join(patterns, ", ")))
	}
	keyChecks := make([]string, 0, len(node.PropNames)+1)
	for _, propNames := range node.PropNames {
		keyChecks = append(keyChecks, r.expr(propNames))
	}
	closed, allowedNames := r.closedText(node, params, keys)
	if allowedNames != "" {
		keyChecks = append(keyChecks, allowedNames)
	}
	switch len(keyChecks) {
	case 0:
	case 1:
		parts = append(parts, "propertyNames: "+keyChecks[0])
	default:
		parts = append(parts, fmt.Sprintf("propertyNames: {allOf: [%s]}", strings.Join(keyChecks, ", ")))
	}
	if closed {
		parts = append(parts, "additionalProperties: false")
	}
	return parts
}

// closedText: a closed list naming exactly the declared keys and patterns closes the object, any other lists its names.
func (r *docRenderer) closedText(node *reflection.RunType, params map[string]any, keys keyRules) (closed bool, allowedNames string) {
	closedNames, isClosed := stringList(params["closed"])
	if !isClosed {
		return false, ""
	}
	closedPatterns, _ := stringList(params["closedPatterns"])
	declaredNames := make([]string, 0, len(node.Children))
	for _, memberRef := range node.Children {
		if member := r.resolve(memberRef); member != nil && member.Kind != reflection.KindIndexSignature {
			declaredNames = append(declaredNames, member.Name)
		}
	}
	declaredPatterns := make([]string, 0, len(node.PatternProps))
	for _, check := range node.PatternProps {
		declaredPatterns = append(declaredPatterns, check.Source)
	}
	if keys.additional == "" && sameNames(closedNames, declaredNames) && sameNames(closedPatterns, declaredPatterns) {
		return true, ""
	}
	allowed := make([]string, 0, len(closedPatterns)+1)
	if len(closedNames) > 0 {
		quoted := make([]string, 0, len(closedNames))
		for _, name := range closedNames {
			quoted = append(quoted, QuoteSingle(name))
		}
		allowed = append(allowed, fmt.Sprintf("{enum: [%s]}", strings.Join(quoted, ", ")))
	}
	for _, pattern := range closedPatterns {
		allowed = append(allowed, fmt.Sprintf("{pattern: %s}", QuoteSingle(pattern)))
	}
	switch len(allowed) {
	case 0:
		return false, "false"
	case 1:
		return false, allowed[0]
	}
	return false, fmt.Sprintf("{anyOf: [%s]}", strings.Join(allowed, ", "))
}

func stringList(value any) ([]string, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		if name, isString := item.(string); isString {
			names = append(names, name)
		}
	}
	return names, true
}

func sameNames(left, right []string) bool {
	left, right = slices.Clone(left), slices.Clone(right)
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(slices.Compact(left), slices.Compact(right))
}

// tupleText renders a tuple as its fixedTuples wire form (see tupleSlotsText), else as shortTupleText.
func (r *docRenderer) tupleText(node *reflection.RunType) string {
	if !r.fixedTuples {
		return r.shortTupleText(node)
	}
	members := make([]*reflection.RunType, 0, len(node.Children))
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.degrade("a tuple with an unresolved member rendered as {type: 'array'}")
		}
		members = append(members, member)
	}
	return r.tupleSlotsText(members, false, node)
}

// tupleBag: a minItems param can raise the count the required slots already print, never lower it.
func (r *docRenderer) tupleBag(node *reflection.RunType, required int) (minItems, bag string) {
	least := float64(required)
	if param, ok := StructuralAnnotationParams(node)["minItems"].(float64); ok {
		least = max(least, param)
	}
	if least > 0 {
		minItems = ", minItems: " + strconv.FormatFloat(least, 'g', -1, 64)
	}
	return minItems, r.collectionBag(node, "minItems")
}

// tupleSlotsText renders tuple members or function params as their fixed-length JSON array.
// tsTuple marks the optional and rest slots so a reader can rebuild the TypeScript tuple.
// restIsArray: a rest parameter's child is the whole array, a rest tuple member's the element.
// payload is the node whose structural params print, an empty one for none.
func (r *docRenderer) tupleSlotsText(members []*reflection.RunType, restIsArray bool, payload *reflection.RunType) string {
	prefixParts := make([]string, 0, len(members))
	labels := make([]string, 0, len(members))
	var optionalIndexes []string
	restIndex := -1
	seenOptional := false
	labeled := len(members) > 0
	for i, member := range members {
		if member.Name == "" {
			labeled = false
		}
		labels = append(labels, member.Name)
		switch {
		case nodeHasFlag(member, "rest"):
			restIndex = i
			if restIsArray {
				prefixParts = append(prefixParts, r.expr(member.Child))
			} else {
				prefixParts = append(prefixParts, fmt.Sprintf("{type: 'array', items: %s}", r.expr(member.Child)))
			}
		case member.Optional:
			seenOptional = true
			optionalIndexes = append(optionalIndexes, strconv.Itoa(i))
			prefixParts = append(prefixParts, fmt.Sprintf("{anyOf: [%s, {const: %s}]}", r.expr(member.Child), r.absentMarker(member.Child)))
		default:
			if seenOptional {
				r.warn("a tuple with interleaved optional slots rendered as {type: 'array'}")
				return "{type: 'array'}"
			}
			prefixParts = append(prefixParts, r.expr(member.Child))
		}
	}
	if HasStructuralPayload(payload) && (len(optionalIndexes) > 0 || restIndex >= 0) {
		// The wire pads optional slots and nests the rest, so a count or an item rule would check the wrong items.
		r.warn("collection params on a tuple with optional or rest slots have no document spelling; the document under-constrains")
		payload = &reflection.RunType{}
	}
	minItems, bag := r.tupleBag(payload, len(members))
	out := fmt.Sprintf("{type: 'array'%s%s, items: false%s", prefixItemsText(prefixParts), minItems, bag)
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		out += fmt.Sprintf(", tsLabels: [%s]", strings.Join(quoted, ", "))
	}
	if len(optionalIndexes) > 0 || restIndex >= 0 {
		shape := make([]string, 0, 2)
		if len(optionalIndexes) > 0 {
			shape = append(shape, fmt.Sprintf("optional: [%s]", strings.Join(optionalIndexes, ", ")))
		}
		if restIndex >= 0 {
			shape = append(shape, fmt.Sprintf("rest: %d", restIndex))
		}
		out += fmt.Sprintf(", tsTuple: {%s}", strings.Join(shape, ", "))
	}
	return out + "}"
}

// prefixItemsText is leading-comma text, "" for no slot: JSON Schema refuses an empty prefixItems.
func prefixItemsText(slots []string) string {
	if len(slots) == 0 {
		return ""
	}
	return fmt.Sprintf(", prefixItems: [%s]", strings.Join(slots, ", "))
}

func (r *docRenderer) absentMarker(child *reflection.RunType) string {
	return r.markerFor(child)
}

// shortTupleText renders a tuple as prefixItems / minItems / items, plus tsLabels when every slot is named.
func (r *docRenderer) shortTupleText(node *reflection.RunType) string {
	var required, optional []*reflection.RunType
	var rest *reflection.RunType
	var labels []string
	memberCount, labelCount := 0, 0
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.degrade("a tuple with an unresolved member rendered as {type: 'array'}")
		}
		inner := member.Child
		memberCount++
		if member.Name != "" {
			labelCount++
		}
		isRest := false
		for _, flag := range member.Flags {
			if flag == "rest" {
				isRest = true
			}
		}
		labels = append(labels, member.Name)
		switch {
		case isRest:
			if rest != nil {
				r.warn("a tuple with two rest slots rendered as {type: 'array'}")
				return "{type: 'array'}"
			}
			rest = inner
		case member.Optional:
			optional = append(optional, inner)
		default:
			if len(optional) > 0 || rest != nil {
				r.warn("a tuple with interleaved optional slots rendered as {type: 'array'}")
				return "{type: 'array'}"
			}
			required = append(required, inner)
		}
	}
	labeled := memberCount > 0 && labelCount == memberCount
	prefixParts := make([]string, 0, len(required)+len(optional))
	for _, member := range append(append([]*reflection.RunType{}, required...), optional...) {
		prefixParts = append(prefixParts, r.expr(member))
	}
	itemsText := "false"
	if rest != nil {
		itemsText = r.expr(rest)
	}
	minItems, bag := r.tupleBag(node, len(required))
	out := fmt.Sprintf("{type: 'array'%s%s, items: %s%s", prefixItemsText(prefixParts), minItems, itemsText, bag)
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		out += fmt.Sprintf(", tsLabels: [%s]", strings.Join(quoted, ", "))
	}
	return out + "}"
}

// templateText renders a template literal as pattern + tsTemplate, degrading to the anchored pattern
// alone when a placeholder has no schema spelling.
func (r *docRenderer) templateText(node *reflection.RunType) string {
	texts, placeholders, ok := TemplateParts(node)
	if !ok {
		return r.degrade("a template literal with an unreadable payload rendered as {}")
	}
	quotedTexts := make([]string, 0, len(texts))
	for _, text := range texts {
		quotedTexts = append(quotedTexts, QuoteSingle(text))
	}
	placeholderTexts := make([]string, 0, len(placeholders))
	for _, placeholder := range placeholders {
		placeholderText, placeholderOK := TemplateSpanSchemaText(placeholder)
		if !placeholderOK {
			// Only the exact recovery is lost, the pattern still checks the string.
			return fmt.Sprintf("{type: 'string', pattern: %s}", QuoteSingle(TemplateWirePattern(texts)))
		}
		placeholderTexts = append(placeholderTexts, placeholderText)
	}
	return fmt.Sprintf("{type: 'string', pattern: %s, tsTemplate: {texts: [%s], placeholders: [%s]}}",
		QuoteSingle(TemplateWirePattern(texts)), strings.Join(quotedTexts, ", "), strings.Join(placeholderTexts, ", "))
}

// functionText renders params as their fixedTuples wire tuple, so only a defaulted param degrades.
func (r *docRenderer) functionText(node *reflection.RunType) string {
	if !r.fixedTuples {
		return r.shortFunctionText(node)
	}
	params := make([]*reflection.RunType, 0, len(node.Parameters))
	for _, paramRef := range node.Parameters {
		param := r.resolve(paramRef)
		if param == nil || param.DefaultVal != nil || nodeHasFlag(param, "nonLiteralDefault") {
			return r.degrade("a signature with defaulted parameters has no document spelling; rendered as {}")
		}
		params = append(params, param)
	}
	returnText := "{jsType: 'void'}"
	if node.Return != nil {
		returnText = r.expr(node.Return)
	}
	return fmt.Sprintf("{tsFunction: {params: %s, return: %s}}", r.tupleSlotsText(params, true, &reflection.RunType{}), returnText)
}

// shortFunctionText renders a signature as the tsFunction dialect; defaulted / optional / rest params degrade.
func (r *docRenderer) shortFunctionText(node *reflection.RunType) string {
	var prefixParts []string
	var labels []string
	labeled := len(node.Parameters) > 0
	requiredCount := 0
	for _, paramRef := range node.Parameters {
		param := r.resolve(paramRef)
		if param == nil || param.DefaultVal != nil || nodeHasFlag(param, "nonLiteralDefault") ||
			param.Optional || nodeHasFlag(param, "rest") {
			return r.degrade("a signature with optional/rest/defaulted parameters has no document spelling; rendered as {}")
		}
		if param.Name == "" {
			labeled = false
		}
		labels = append(labels, param.Name)
		prefixParts = append(prefixParts, r.expr(param.Child))
		requiredCount++
	}
	returnText := "{jsType: 'void'}"
	if node.Return != nil {
		returnText = r.expr(node.Return)
	}
	paramsText := "{type: 'array'" + prefixItemsText(prefixParts)
	if requiredCount > 0 {
		paramsText += fmt.Sprintf(", minItems: %d", requiredCount)
	}
	paramsText += ", items: false"
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		paramsText += fmt.Sprintf(", tsLabels: [%s]", strings.Join(quoted, ", "))
	}
	paramsText += "}"
	return fmt.Sprintf("{tsFunction: {params: %s, return: %s}}", paramsText, returnText)
}

// nativeArguments derefs the KindParameter wrappers in a Map/Set node's Arguments slot, in order.
func (r *docRenderer) nativeArguments(node *reflection.RunType) []*reflection.RunType {
	var out []*reflection.RunType
	for _, argumentRef := range node.Arguments {
		argument := r.resolve(argumentRef)
		if argument == nil {
			return nil
		}
		child := argument.Child
		if child == nil {
			return nil
		}
		out = append(out, child)
	}
	return out
}

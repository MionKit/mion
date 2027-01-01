package schemadoc

// Renders a RunType graph as one self-contained JSON Schema document: JS object-literal source, the body of the `jsc`
// cache family, served through the StandardJSONSchemaV1 converter and pinned by the corpus golden in pkg/convert.
// A rule JSON Schema cannot say is left out with a Warning, never a build failure; a document stricter than the type
// is a bug, except the ones the guide lists. `$defs` holds each cycle not on the root and each large type that repeats.

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Warning is one rule the validator checks and the document leaves out.
type Warning struct {
	// Where names the nearest property, or the type.
	Where string
	Rule  string
}

// Document is a rendered schema document: JS object-literal source plus the warnings from the walk.
type Document struct {
	Source   string
	Warnings []Warning
}

// UnionWireLayout projects the JSON serializer's FlatLayout (cachegen/typefunctions, union_flat_layout.go), so the
// document describes the exact pairs the encoder writes. With no pair the natural spelling (enum / anyOf) is the wire.
type UnionWireLayout struct {
	// NeedsDiscriminator: every member travels as `[index, value]`, the merged object as `[-1, object]`.
	NeedsDiscriminator bool
	// Atomics carries the per-member-dispatch members with their wire index.
	Atomics []UnionWireAtomic
	// Objects are the mergeable object members, written as one merged object.
	Objects []*reflection.RunType
	// MergedProps is the merged-object property list, first-appearance order.
	MergedProps []UnionWireProp
	// LinkedProps: several merged properties depend on the member, so describing each on its own accepts a mix.
	LinkedProps bool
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
	renderState := &docRenderer{repeats: reflection.NewRepeatTracker(shared), deref: deref, layoutFor: hooks.UnionLayout, fixedTuples: hooks.FixedTuples, markerFor: hooks.AbsentMarker, templateKeyPattern: hooks.TemplateKeyPattern, walking: map[string]bool{}, defs: map[string]*reflection.RunType{}, defWhere: map[string]string{}, where: "the type"}
	resolvedRoot := renderState.resolve(root)
	if resolvedRoot != nil {
		renderState.rootID = resolvedRoot.ID
	}
	body := renderState.expr(root)
	// A def body may register more defs; the loop ends because each renders once.
	rendered := map[string]string{}
	// The defs a validator reads go first: only their bodies can show that a def met in a quiet part is read too.
	for _, quiet := range []int{0, 1} {
		renderState.quiet = quiet
		for {
			pendingIDs := make([]string, 0, len(renderState.defs))
			for id := range renderState.defs {
				_, isRead := renderState.defWhere[id]
				if _, done := rendered[id]; !done && (isRead || quiet > 0) {
					pendingIDs = append(pendingIDs, id)
				}
			}
			if len(pendingIDs) == 0 {
				break
			}
			sort.Strings(pendingIDs)
			for _, id := range pendingIDs {
				renderState.where = renderState.defWhere[id]
				rendered[id] = renderState.expr(renderState.defs[id])
			}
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
			defParts = append(defParts, fmt.Sprintf("%s:%s", QuoteSingle(id), rendered[id]))
		}
		body = withKeyword(body, fmt.Sprintf("$defs:{%s}", strings.Join(defParts, ",")))
	}
	return Document{Source: body, Warnings: renderState.warnings}, renderState.repeats.Repeated
}

func withKeyword(schema, keyword string) string {
	if schema == "{}" {
		return "{" + keyword + "}"
	}
	return strings.TrimSuffix(schema, "}") + "," + keyword + "}"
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
	// defWhere is where each def a validator reads was first met.
	defWhere map[string]string
	warnings []Warning
	// where is the Warning.Where of the node being rendered.
	where string
	// quiet counts the enclosing parts no validator reads, which never warn.
	quiet int
	// inKey is set while an index key renders.
	inKey   bool
	repeats *reflection.RepeatTracker
}

func (r *docRenderer) resolve(node *reflection.RunType) *reflection.RunType {
	if node != nil && node.Kind == reflection.KindRef && r.deref != nil {
		return r.deref(node)
	}
	return node
}

func (r *docRenderer) leaveOut(format string, args ...any) {
	warning := Warning{Where: r.where, Rule: fmt.Sprintf(format, args...)}
	if r.quiet == 0 && !slices.Contains(r.warnings, warning) {
		r.warnings = append(r.warnings, warning)
	}
}

// anyValue renders the schema every value fits.
func (r *docRenderer) anyValue(format string, args ...any) string {
	r.leaveOut(format, args...)
	return "{}"
}

func (r *docRenderer) unreadType() string {
	return r.anyValue("a type mion could not read")
}

func (r *docRenderer) quietly(node *reflection.RunType) string {
	r.quiet++
	defer func() { r.quiet-- }()
	return r.expr(node)
}

// propertyText names the property in the warnings of render.
func (r *docRenderer) propertyText(name string, render func() string) string {
	outer := r.where
	r.where = fmt.Sprintf("property `%s`", name)
	defer func() { r.where = outer }()
	return render()
}

// expr is total: every node renders something.
func (r *docRenderer) expr(node *reflection.RunType) string {
	node = r.resolve(node)
	if node == nil {
		return r.unreadType()
	}
	mark := r.repeats.Open()
	if node.ID != "" {
		if node.ID == r.rootID && len(r.walking) > 0 {
			return "{$ref:'#'}"
		}
		if r.walking[node.ID] || (len(r.walking) > 0 && r.repeats.MustRefer(node.ID)) {
			r.defs[node.ID] = node
			if _, met := r.defWhere[node.ID]; !met && r.quiet == 0 {
				r.defWhere[node.ID] = r.where
			}
			return fmt.Sprintf("{$ref:'#/$defs/%s'}", node.ID)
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

// metaText renders a metadata intersection as its base's keywords plus tsMeta.
func (r *docRenderer) metaText(node *reflection.RunType) string {
	baseNode := *node
	baseNode.TypeMeta = nil
	baseNode.ID = ""
	baseText := r.docVisitor(&baseNode)
	metaTexts := make([]string, 0, len(node.TypeMeta))
	for _, metaRef := range node.TypeMeta {
		if r.resolve(metaRef) == nil {
			return r.unreadType()
		}
		metaTexts = append(metaTexts, r.quietly(metaRef))
	}
	metaKeyword := fmt.Sprintf("tsMeta:[%s]", strings.Join(metaTexts, ","))
	return withKeyword(baseText, metaKeyword)
}

//mion:visitor TestDocVisitor_EveryKindHasARow
func (r *docRenderer) docVisitor(node *reflection.RunType) string {
	if annotation := node.FormatAnnotation; annotation != nil && !annotation.IsStructural() {
		return r.formatText(node, annotation)
	}
	switch node.Kind {
	case reflection.KindString:
		return "{type:'string'}"
	case reflection.KindNumber:
		return "{type:'number'}"
	case reflection.KindBoolean:
		return "{type:'boolean'}"
	case reflection.KindNull:
		return "{type:'null'}"
	case reflection.KindUnknown:
		return "{}"
	case reflection.KindNever:
		return "{not:{}}"
	case reflection.KindAny:
		return "{jsType:'any'}"
	case reflection.KindUndefined:
		return "{type:'null',jsType:'undefined'}"
	case reflection.KindVoid:
		return "{type:'null',jsType:'void'}"
	case reflection.KindSymbol:
		r.leaveOut("a symbol is never valid JSON")
		return "{jsType:'symbol'}"
	case reflection.KindBigInt:
		return "{type:'string',pattern:'^-?[0-9]+$',jsType:'bigint'}"
	case reflection.KindLiteral:
		literalText, ok := literalWireText(node)
		if IsBigIntLiteral(node) {
			if !ok {
				return r.unreadType()
			}
			return fmt.Sprintf("{type:'string',const:%s,jsType:'bigint'}", literalText)
		}
		if !ok {
			return r.anyValue("a literal JSON cannot hold")
		}
		return fmt.Sprintf("{const:%s}", literalText)
	case reflection.KindArray:
		childText := r.expr(node.Child)
		node = r.keepRules(node, itemRules, "an array")
		return fmt.Sprintf("{type:'array',items:%s%s}", childText, r.collectionBag(node, ""))
	case reflection.KindPromise:
		r.leaveOut("a Promise is never valid JSON")
		return fmt.Sprintf("{jsType:'Promise',jsResolved:%s}", r.quietly(node.Child))
	case reflection.KindClass:
		return r.classText(node)
	case reflection.KindRegexp:
		return r.anyValue("a RegExp is never valid JSON")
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
		return r.anyValue("%s", KindLabel(node.Kind))
	}
	panic("unreachable")
}

// formatText keeps the base type of a format the document cannot spell.
func (r *docRenderer) formatText(node *reflection.RunType, annotation *reflection.FormatAnnotation) string {
	baseText := func(rule string) string {
		r.leaveOut("%s", rule)
		base := *node
		base.FormatAnnotation = nil
		return r.docVisitor(&base)
	}
	family, _, known := LeafFormat(annotation)
	if !known || annotation.Refused() != "" {
		return baseText(fmt.Sprintf("the `%s` format", annotation.Name))
	}
	paramsText, paramsOK := PrintFormatParams(annotation.Params, family.BigintParams, "")
	if family.BigintParams {
		paramsText, paramsOK = PrintBigintParamsAsDigits(annotation.Params)
	}
	if !paramsOK {
		return baseText(fmt.Sprintf("the params of the `%s` format", annotation.Name))
	}
	parts := []string{FormatWireParts(family, annotation)}
	if mirrored := StandardParamKeywords(annotation.Params, family); mirrored != "" {
		parts = append(parts, mirrored)
	}
	parts = append(parts, fmt.Sprintf("rtFormat:%s", QuoteSingle(annotation.Name)))
	if len(annotation.Params) > 0 {
		parts = append(parts, fmt.Sprintf("rtFormatParams:%s", paramsText))
	}
	if joined := r.joinedKeywords(node); joined != "" {
		if _, taken := patternWireSource(annotation.Params["pattern"]); taken && node.Kind == reflection.KindTemplateLiteral {
			joined = "allOf:[{" + joined + "}]"
		}
		parts = append(parts, joined)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// joinedKeywords are the rules of the template or literal a format is joined to, "" for a plain base type.
//
//mion:kind-subset
func (r *docRenderer) joinedKeywords(node *reflection.RunType) string {
	switch node.Kind {
	case reflection.KindTemplateLiteral:
		// An index key's template is already in `patternProperties`.
		if r.inKey {
			return ""
		}
		keywords, _ := templateKeywords(node)
		return keywords
	case reflection.KindLiteral:
		if text, ok := literalWireText(node); ok {
			return "const:" + text
		}
	}
	return ""
}

// literalWireText is a literal as its JSON holds it: a bigint travels as its digits.
func literalWireText(node *reflection.RunType) (string, bool) {
	if !IsBigIntLiteral(node) {
		return LiteralValueText(node)
	}
	digits, ok := node.Literal.(string)
	return QuoteSingle(strings.TrimSuffix(digits, "n")), ok
}

// classText spells natives as the convert printer does; a user class's nominal identity is left to the validator.
func (r *docRenderer) classText(node *reflection.RunType) string {
	switch node.SubKind {
	case reflection.SubKindDate:
		return "{type:'string',format:'date-time',jsType:'Date'}"
	case reflection.SubKindUrl:
		return "{type:'string',format:'uri',jsType:'URL'}"
	case reflection.SubKindMap:
		arguments := r.nativeArguments(node)
		if len(arguments) != 2 {
			return r.unreadType()
		}
		return fmt.Sprintf(
			"{type:'array',items:{type:'array',prefixItems:[%s,%s],minItems:2,items:false},jsType:'Map'%s}",
			r.expr(arguments[0]), r.expr(arguments[1]), r.collectionBag(node, ""))
	case reflection.SubKindSet:
		arguments := r.nativeArguments(node)
		if len(arguments) != 1 {
			return r.unreadType()
		}
		// A `Set` compares objects by reference, so two of its items may be equal in the JSON.
		unique, printedKey := "", ""
		if HoldsOnlyPrimitives(arguments[0], r.resolve) {
			unique, printedKey = ",uniqueItems:true", "uniqueItems"
		}
		return fmt.Sprintf("{type:'array',items:%s%s,jsType:'Set'%s}", r.expr(arguments[0]), unique, r.collectionBag(node, printedKey))
	case reflection.SubKindNonSerializable:
		return r.anyValue("a class with no JSON form")
	}
	if IsRegExpNode(node) {
		return r.anyValue("a RegExp is never valid JSON")
	}
	if info, isTemporal := reflection.TemporalInfoBySubKind(node.SubKind); isTemporal {
		wire := ""
		if format := info.WireFormat(); format != "" {
			wire = fmt.Sprintf("format:%s,", QuoteSingle(format))
		} else if pattern := info.WirePattern(); pattern != "" {
			wire = fmt.Sprintf("pattern:%s,", QuoteSingle(pattern))
		}
		return fmt.Sprintf("{type:'string',%sjsType:%s}", wire, QuoteSingle(info.DialectName()))
	}
	// A user class's WIRE shape is its structural member set; the class serializer rebuilds the instance.
	return r.objectText(node)
}

func (r *docRenderer) enumText(node *reflection.RunType) string {
	if len(node.Values) == 0 {
		return "{not:{}}"
	}
	parts := make([]string, 0, len(node.Values))
	for _, value := range node.Values {
		valueText, ok := ParamValueText(value, false, "")
		if !ok {
			return r.unreadType()
		}
		parts = append(parts, valueText)
	}
	return fmt.Sprintf("{enum:[%s]}", strings.Join(SortArms(parts), ","))
}

// unionText spells the serializer's arms once anything travels as an `[index, value]` pair: what the decoder reads.
func (r *docRenderer) unionText(node *reflection.RunType) string {
	if r.layoutFor != nil {
		if wire := r.layoutFor(node); wire != nil && wire.hasDiscriminator() {
			return r.unionEnvelopeText(wire)
		}
	}
	return r.unionNaturalText(node)
}

// unionEnvelopeText keeps arms in wire order, NOT text-sorted; a prop written as pairs merges the objects into one.
func (r *docRenderer) unionEnvelopeText(wire *UnionWireLayout) string {
	envelope := func(indexText, payload string) string {
		return fmt.Sprintf("{type:'array',prefixItems:[{const:%s},%s],minItems:2,items:false}", indexText, payload)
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
			arms = append(arms, envelope("-1", fmt.Sprintf("{anyOf:[%s]}", strings.Join(objects, ","))))
		}
	}
	if len(wire.Objects) > 0 && mergedProps {
		if wire.LinkedProps {
			r.leaveOut("which properties go together in each member of the union")
		}
		for _, object := range wire.Objects {
			r.keepRules(object, nil, "a member of the union")
		}
		propertyParts := make([]string, 0, len(wire.MergedProps))
		requiredParts := make([]string, 0, len(wire.MergedProps))
		for _, prop := range wire.MergedProps {
			key := prop.Name
			if !prop.IsSafeName {
				key = QuoteSingle(prop.Name)
			}
			propertyParts = append(propertyParts, fmt.Sprintf("%s:%s", key, r.propertyText(prop.Name, func() string {
				return r.mergedPropText(prop, envelope)
			})))
			if prop.Required && !slices.ContainsFunc(prop.Candidates, r.admitsUndefined) {
				requiredParts = append(requiredParts, QuoteSingle(prop.Name))
			}
		}
		merged := "{type:'object'"
		if len(propertyParts) > 0 {
			merged += fmt.Sprintf(",properties:{%s}", strings.Join(propertyParts, ","))
		}
		if len(requiredParts) > 0 {
			merged += fmt.Sprintf(",required:[%s]", strings.Join(requiredParts, ","))
		}
		merged += "}"
		if wire.NeedsDiscriminator {
			merged = envelope("-1", merged)
		}
		arms = append(arms, merged)
	}
	return fmt.Sprintf("{anyOf:[%s],jsType:'union'}", strings.Join(arms, ","))
}

// mergedPropText is stricter than the type on purpose: a key only a sibling declares must hold the sibling's type.
// Candidate slice positions ARE the sub-indexes, stripped ones nil.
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
	return fmt.Sprintf("{anyOf:[%s]}", strings.Join(arms, ","))
}

// unionNaturalText is the raw-union / layout-less spelling.
//
//mion:kind-subset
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
		return fmt.Sprintf("{enum:[%s]}", strings.Join(SortArms(literalParts), ","))
	}
	if len(armRefs) == 1 {
		return r.expr(armRefs[0])
	}
	return fmt.Sprintf("{anyOf:[%s]}", strings.Join(SortArms(r.exprs(armRefs)), ","))
}

// wireArms drops the union arms no encoder writes and the validator skips.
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

// keepObjectMember warns when it drops a member as unspellable.
//
//mion:every-kind TestKeepObjectMember_EveryKindHasARow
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
		r.leaveOut("%s", KindLabel(member.Kind))
		return false
	}
	panic("unreachable")
}

// objectText also renders a user class's structural wire. A property no encoder writes checks nothing.
func (r *docRenderer) objectText(node *reflection.RunType) string {
	var indexes []indexPair
	var properties []objectProperty
	var requiredParts, readonlyParts []string
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.unreadType()
		}
		if member.IsStatic {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			indexKey := r.resolve(member.Index)
			indexValue := r.resolve(member.Child)
			if indexKey == nil || indexValue == nil {
				return r.unreadType()
			}
			if reflection.NonDataOf(indexKey, r.resolve) != reflection.NonDataSymbol && (reflection.NonDataOf(indexValue, r.resolve) == reflection.NonDataNever || r.isData(indexValue)) {
				indexes = append(indexes, indexPair{key: indexKey, value: indexValue, member: member})
			}
			continue
		}
		if !r.keepObjectMember(member) || reflection.IsSymbolKeyedName(member.Name) || reflection.IsUnsafePropertyName(member.Name) {
			continue
		}
		child := r.resolve(member.Child)
		if child == nil {
			return r.unreadType()
		}
		written := reflection.NonDataOf(child, r.resolve) == reflection.NonDataNever || r.isData(child)
		key := member.Name
		if !member.IsSafeName {
			key = QuoteSingle(member.Name)
		}
		text := "{}"
		if written {
			text = r.propertyText(member.Name, func() string { return r.expr(member.Child) })
		} else if isAnnotationOnly(child) {
			text = r.quietly(member.Child)
		}
		properties = append(properties, objectProperty{name: member.Name, key: key, text: text})
		if written && !member.Optional && !r.admitsUndefined(child) {
			requiredParts = append(requiredParts, QuoteSingle(member.Name))
		}
		if member.Readonly {
			readonlyParts = append(readonlyParts, QuoteSingle(member.Name))
		}
	}
	params := StructuralAnnotationParams(node)
	keys := r.indexKeyRules(node, indexes, properties)
	out := "{type:'object'"
	if len(properties) > 0 {
		out += fmt.Sprintf(",properties:{%s}", propertiesText(properties, params, keys))
	}
	if len(requiredParts) > 0 {
		out += fmt.Sprintf(",required:[%s]", strings.Join(requiredParts, ","))
	}
	if len(readonlyParts) > 0 {
		out += fmt.Sprintf(",tsReadonly:[%s]", strings.Join(readonlyParts, ","))
	}
	if keys.indexed {
		out += ",additionalProperties:" + keys.additional
	}
	if keys.tsIndexes != "" {
		out += "," + keys.tsIndexes
	}
	if parts := r.structuralParts(node, params, keys); len(parts) > 0 {
		out += "," + strings.Join(parts, ",")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(params)) + "}"
}

type objectProperty struct{ name, key, text string }

// propertiesText: with `additionalOwn` present, a declared name it leaves out also holds the index signature's value.
func propertiesText(properties []objectProperty, params map[string]any, keys keyRules) string {
	ownNames, hasOwn := stringList(params["additionalOwn"])
	checksIndex := hasOwn && keys.catchAll
	parts := make([]string, 0, len(properties))
	for _, property := range properties {
		text := property.text
		if checksIndex && !slices.Contains(ownNames, property.name) {
			text = fmt.Sprintf("{allOf:[%s,%s]}", text, keys.additional)
		}
		parts = append(parts, property.key+":"+text)
	}
	return strings.Join(parts, ",")
}

// admitsUndefined: an `undefined` property may be missing from the JSON.
func (r *docRenderer) admitsUndefined(node *reflection.RunType) bool {
	check := &reflection.CheckWalk[bool]{Resolve: r.resolve}
	check.Visitor = func(node *reflection.RunType) bool { return admitsUndefinedVisitor(node, check) }
	return check.Visit(node)
}

//mion:visitor TestAdmitsUndefined_EveryKindHasARow
func admitsUndefinedVisitor(node *reflection.RunType, check *reflection.CheckWalk[bool]) bool {
	switch node.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindUndefined, reflection.KindVoid:
		return true
	case reflection.KindUnion:
		return slices.ContainsFunc(node.Children, check.Visit)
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

// HoldsOnlyPrimitives: two different values of the type are never equal JSON (`undefined` may be sent as `null`).
func HoldsOnlyPrimitives(node *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	check := &reflection.CheckWalk[bool]{Resolve: resolve}
	check.Visitor = func(node *reflection.RunType) bool { return holdsOnlyPrimitivesVisitor(node, check) }
	return check.Visit(node)
}

//mion:visitor TestHoldsOnlyPrimitives_EveryKindHasARow
func holdsOnlyPrimitivesVisitor(node *reflection.RunType, check *reflection.CheckWalk[bool]) bool {
	switch node.Kind {
	case reflection.KindNever, reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindNull, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindEnum,
		reflection.KindEnumMember:
		return true
	case reflection.KindUnion:
		return !slices.ContainsFunc(node.Children, func(arm *reflection.RunType) bool { return !check.Visit(arm) })
	case reflection.KindAny, reflection.KindUnknown, reflection.KindUndefined, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindRegexp, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

// sameWire says whether a value both types take is written the same way for both: a union's index or a tuple's marker belongs to one type.
func (r *docRenderer) sameWire(left, right *reflection.RunType) bool {
	left, right = r.resolve(left), r.resolve(right)
	if left != nil && right != nil && left.ID != "" && left.ID == right.ID {
		return true
	}
	return !r.writesPairs(left) && !r.writesPairs(right)
}

// writesPairs reports a union written as `[index, value]`, or a padded tuple, anywhere in the type.
func (r *docRenderer) writesPairs(node *reflection.RunType) bool {
	found := false
	reflection.WalkGraphResolved(node, r.resolve, func(node *reflection.RunType) reflection.WalkAction {
		if node.Kind == reflection.KindUnion && r.layoutFor != nil {
			wire := r.layoutFor(node)
			found = wire != nil && wire.hasDiscriminator()
		}
		if node.Kind == reflection.KindTuple && r.fixedTuples {
			found = slices.ContainsFunc(node.Children, func(memberRef *reflection.RunType) bool {
				member := r.resolve(memberRef)
				return member != nil && (member.Optional || nodeHasFlag(member, "rest"))
			})
		}
		if found {
			return reflection.WalkStop
		}
		return reflection.WalkSkipBrand
	})
	return found
}

// isAnnotationOnly: a value no encoder writes whose schema constrains nothing, kept to record the type.
func isAnnotationOnly(node *reflection.RunType) bool {
	return node.Kind == reflection.KindSymbol || node.Kind == reflection.KindPromise || node.Kind == reflection.KindFunction
}

type indexPair struct {
	key, value, member *reflection.RunType
}

type keyRules struct {
	// declared are the printed properties.
	declared []string
	// indexed: the object has an index signature, whose `additionalProperties` text is additional.
	indexed    bool
	additional string
	// catchAll: one of the signatures takes every string key.
	catchAll bool
	// patterns are the narrower signatures.
	patterns  []keyPattern
	tsIndexes string
	// allowed are the schemas of which a key must fit one, none when every key may stand.
	allowed []string
}

// keyPattern is one `patternProperties` entry, values the schemas a matching key must all fit.
type keyPattern struct {
	source string
	values []string
}

// groupedSource finds a named group or a back-reference, whose meaning changes once two sources share a regex.
var groupedSource = regexp.MustCompile(`\\[1-9k]|\(\?<[^=!]`)

// hasKeyFormat reports an index key with one of mion's formats.
func hasKeyFormat(key *reflection.RunType) bool {
	annotation := key.FormatAnnotation
	if annotation == nil || annotation.IsStructural() || annotation.Refused() != "" {
		return false
	}
	_, isKnown := FormatParamsByName[annotation.Name]
	return isKnown
}

func (r *docRenderer) indexKey(key *reflection.RunType) string {
	r.inKey = true
	defer func() { r.inKey = false }()
	return r.expr(key)
}

// indexKeyRules: a string signature takes every key the narrower ones leave; without one those keys are refused.
func (r *docRenderer) indexKeyRules(node *reflection.RunType, indexes []indexPair, properties []objectProperty) keyRules {
	var rules keyRules
	for _, property := range properties {
		rules.declared = append(rules.declared, property.name)
	}
	if len(indexes) == 0 {
		return rules
	}
	rules.indexed = true
	var catchAll *reflection.RunType
	// A key that fits no format is refused by name, so its value is never asked for.
	var formatted []indexPair
	indexes, read := r.sortIndexes(indexes)
	for _, index := range read {
		switch {
		case index.key.Kind != reflection.KindString:
			if hasKeyFormat(index.key) {
				r.leaveOut("the format of its %s keys", KindLabel(index.key.Kind))
			}
		case hasKeyFormat(index.key):
			formatted = append(formatted, index)
			if index.key.FormatAnnotation.Params["transform"] != nil {
				r.leaveOut("the `transform` of its keys")
			}
		default:
			catchAll = index.value
		}
	}
	rules.additional = "false"
	if catchAll != nil {
		rules.catchAll = true
		rules.additional = r.expr(catchAll)
	}
	if len(indexes) == 1 && catchAll != nil {
		return rules
	}
	// No document can say which value a key's format asks for, so any of them fits.
	var values []string
	for _, index := range formatted {
		values = append(values, r.expr(index.value))
	}
	if len(formatted) > 0 {
		if catchAll != nil {
			values = append(values, rules.additional)
		}
		rules.additional = anyOfTexts(values)
	}
	isLoose := len(formatted) > 0 && rules.additional != values[0]
	// A key `patternProperties` matches is not an index key, as in the validator.
	exempt := ""
	for _, check := range node.PatternProps {
		if len(formatted) == len(read) {
			break
		}
		if groupedSource.MatchString(check.Source) {
			r.leaveOut("the types of its number and template keys, beside a key pattern with a named group or a back-reference")
			rules.indexed = false
			return rules
		}
		exempt += fmt.Sprintf(`(?![\s\S]*(?:%s))`, check.Source)
	}
	ownNames, hasOwn := stringList(StructuralAnnotationParams(node)["additionalOwn"])
	if !hasOwn {
		ownNames = rules.declared
	}
	pairs := make([]string, 0, len(indexes))
	for _, index := range indexes {
		pairs = append(pairs, fmt.Sprintf("{key:%s,value:%s}", r.indexKey(index.key), r.expr(index.value)))
	}
	for at, index := range read {
		if index.key.Kind == reflection.KindString {
			if catchAll == nil {
				rules.allowed = append(rules.allowed, r.expr(index.key))
			}
			continue
		}
		if catchAll != nil && index.value.ID != "" && index.value.ID == catchAll.ID {
			continue
		}
		source := r.keyPatternSource(index.key)
		own := r.expr(index.value)
		accepted := append([]string{own}, values...)
		for otherAt, other := range read {
			switch {
			case otherAt == at || !KeysOverlap(index.key, other.key):
			case otherAt > at && hasKeyFormat(index.key), otherAt < at && hasKeyFormat(other.key) && !r.sameWire(other.value, index.value):
				// The pattern says nothing of the format, so a key it refuses, which has the other value, matches too.
				accepted = append(accepted, r.expr(other.value))
			case otherAt < at && other.key.Kind != reflection.KindString && !r.sameWire(other.value, index.value):
				// Each pattern a key matches is asked, and JSON written for the earlier value does not fit this one.
				source = fmt.Sprintf(`(?![\s\S]*(?:%s))`, r.keyPatternSource(other.key)) + source
			}
		}
		source = exempt + exemptNames(ownNames, source) + source
		if !slices.ContainsFunc(rules.patterns, func(pattern keyPattern) bool { return pattern.source == source }) {
			value := anyOfTexts(accepted)
			isLoose = isLoose || value != own
			rules.patterns = append(rules.patterns, keyPattern{source: source, values: []string{value}})
		}
	}
	if isLoose {
		r.leaveOut("which value the format of a key asks for")
	}
	if len(rules.allowed) > 0 {
		if len(rules.declared) > 0 {
			names := make([]string, 0, len(rules.declared))
			for _, name := range rules.declared {
				names = append(names, QuoteSingle(name))
			}
			rules.allowed = append(rules.allowed, "{enum:["+strings.Join(names, ",")+"]}")
		}
		for _, pattern := range rules.patterns {
			rules.allowed = append(rules.allowed, fmt.Sprintf("{pattern:%s}", QuoteSingle(pattern.source)))
		}
		for _, check := range node.PatternProps {
			rules.allowed = append(rules.allowed, fmt.Sprintf("{pattern:%s}", QuoteSingle(check.Source)))
		}
	}
	rules.tsIndexes = fmt.Sprintf("tsIndexes:[%s]", strings.Join(pairs, ","))
	return rules
}

// sortIndexes gives the signatures in the order the functions ask them. read leaves out those that a text one hides.
func (r *docRenderer) sortIndexes(indexes []indexPair) (sorted, read []indexPair) {
	rank := func(member *reflection.RunType) int {
		switch key := r.resolve(member.Index); {
		case key.Kind == reflection.KindTemplateLiteral:
			return 0
		case hasKeyFormat(key):
			return 1
		case key.Kind == reflection.KindNumber:
			return 2
		}
		return 3
	}
	members := make([]*reflection.RunType, 0, len(indexes))
	for _, index := range indexes {
		members = append(members, index.member)
	}
	for _, member := range SortKeyRules(members, rank, r.resolve) {
		sorted = append(sorted, indexes[slices.Index(members, member)])
	}
	if text := slices.IndexFunc(sorted, func(index indexPair) bool { return rank(index.member) == 3 }); text >= 0 {
		return sorted, sorted[:text+1]
	}
	return sorted, sorted
}

func anyOfTexts(texts []string) string {
	var arms []string
	for _, text := range texts {
		if !slices.Contains(arms, text) {
			arms = append(arms, text)
		}
	}
	if len(arms) == 1 {
		return arms[0]
	}
	return fmt.Sprintf("{anyOf:[%s]}", strings.Join(arms, ","))
}

// exemptNames keeps a key pattern off the declared names it matches.
func exemptNames(names []string, source string) string {
	var matched []string
	for _, name := range names {
		if patternMatches(source, name) {
			matched = append(matched, regexp.QuoteMeta(name))
		}
	}
	if len(matched) == 0 {
		return ""
	}
	return fmt.Sprintf("(?!(?:%s)$)", strings.Join(matched, "|"))
}

// patternMatches answers yes for a JavaScript regex Go cannot read.
func patternMatches(source, key string) bool {
	pattern, err := regexp.Compile(source)
	return err != nil || pattern.MatchString(key)
}

// keyPatternSource is the anchored regex of a number or template literal index key.
func (r *docRenderer) keyPatternSource(key *reflection.RunType) string {
	if key.Kind == reflection.KindNumber {
		return numberKeyPattern
	}
	if r.templateKeyPattern != nil {
		return r.templateKeyPattern(key)
	}
	texts, _, ok := TemplateParts(key)
	if !ok {
		return "" // every key
	}
	return TemplateWirePattern(texts)
}

// objectKeywordText renders the bare `object`, whose count rules read keys on an object and items on an array.
func (r *docRenderer) objectKeywordText(node *reflection.RunType) string {
	for _, rule := range structuralRuleNames(node) {
		if rule == "closed" || rule == "patternProperties" || rule == "propertyNames" {
			r.leaveOut("`%s` on an array value", rule)
		}
	}
	params := itemParams(node)
	maps.Copy(params, StructuralAnnotationParams(node))
	out := "{type:['object','array'],jsType:'object'"
	if parts := r.structuralParts(node, params, keyRules{}); len(parts) > 0 {
		out += "," + strings.Join(parts, ",")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(StructuralAnnotationParams(node))) + "}"
}

// itemRules are the rules an array document can say.
var itemRules = map[string]bool{"minItems": true, "maxItems": true, "uniqueItems": true, "contains": true, "minProperties": true, "maxProperties": true}

// itemParams reads a key count as an item count: the keys of an array are its indexes.
func itemParams(node *reflection.RunType) map[string]any {
	params := map[string]any{}
	maps.Copy(params, StructuralAnnotationParams(node))
	if least, isSet := params["minProperties"].(float64); isSet {
		if items, both := params["minItems"].(float64); both {
			least = max(least, items)
		}
		params["minItems"] = least
	}
	if most, isSet := params["maxProperties"].(float64); isSet {
		if items, both := params["maxItems"].(float64); both {
			most = min(most, items)
		}
		params["maxItems"] = most
	}
	delete(params, "minProperties")
	delete(params, "maxProperties")
	return params
}

// structuralRuleNames leaves out a param that is the standard's own default.
func structuralRuleNames(node *reflection.RunType) []string {
	params := StructuralAnnotationParams(node)
	defaulted := DefaultedStructuralParams(params)
	var names []string
	for name := range params {
		if _, isDefault := defaulted[name]; !isDefault && name != "closedPatterns" && name != "additionalOwn" {
			names = append(names, name)
		}
	}
	if len(node.Contains) > 0 {
		names = append(names, "contains")
	}
	if len(node.PatternProps) > 0 {
		names = append(names, "patternProperties")
	}
	if len(node.PropNames) > 0 {
		names = append(names, "propertyNames")
	}
	sort.Strings(names)
	return names
}

// keepRules warns about each rule it drops: the document has no way to say it on host.
func (r *docRenderer) keepRules(node *reflection.RunType, kept map[string]bool, host string) *reflection.RunType {
	reduced := *node
	params := map[string]any{}
	maps.Copy(params, StructuralAnnotationParams(node))
	for _, name := range structuralRuleNames(node) {
		if kept[name] {
			continue
		}
		r.leaveOut("`%s` on %s", name, host)
		delete(params, name)
		switch name {
		case "contains":
			reduced.Contains = nil
		case "patternProperties":
			reduced.PatternProps = nil
		case "propertyNames":
			reduced.PropNames = nil
		}
	}
	if annotation := node.FormatAnnotation; annotation != nil && annotation.IsStructural() {
		reduced.FormatAnnotation = &reflection.FormatAnnotation{Name: annotation.Name, Params: params}
	}
	return &reduced
}

// collectionBag is leading-comma text; printedKey is one the shape already prints (a Set's `uniqueItems`), "" for none.
func (r *docRenderer) collectionBag(node *reflection.RunType, printedKey string) string {
	if !HasStructuralPayload(node) {
		return ""
	}
	params := itemParams(node)
	delete(params, printedKey)
	out := ""
	if parts := r.structuralParts(node, params, keyRules{}); len(parts) > 0 {
		out = "," + strings.Join(parts, ",")
	}
	return out + RTFormatParamsSuffix(DefaultedStructuralParams(params))
}

// structuralParts merges the node's own checks with the index key rules.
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
		valueText, ok := ParamValueText(params[name], false, "")
		if !ok {
			r.leaveOut("`%s`", name)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%s", name, valueText))
	}
	var checks []string
	items := r.itemTypes(node)
	for _, check := range node.Contains {
		if slices.ContainsFunc(items, func(item *reflection.RunType) bool { return !r.sameWire(check.Child, item) }) {
			r.leaveOut("`contains`, for items sent as an `[index, value]` pair")
			continue
		}
		text := fmt.Sprintf("contains:%s", r.expr(check.Child))
		if check.Min != 1 {
			text += fmt.Sprintf(",minContains:%s", strconv.FormatFloat(check.Min, 'g', -1, 64))
		}
		if check.Max >= 0 {
			text += fmt.Sprintf(",maxContains:%s", strconv.FormatFloat(check.Max, 'g', -1, 64))
		}
		checks = append(checks, text)
	}
	if len(checks) > 0 {
		parts = append(parts, checks[0])
	}
	if len(checks) > 1 {
		parts = append(parts, fmt.Sprintf("allOf:[{%s}]", strings.Join(checks[1:], "},{")))
	}
	if patterns := append(r.patternPropRules(node), keys.patterns...); len(patterns) > 0 {
		texts := make([]string, 0, len(patterns))
		for _, pattern := range patterns {
			valueText := pattern.values[0]
			if len(pattern.values) > 1 {
				valueText = fmt.Sprintf("{allOf:[%s]}", strings.Join(pattern.values, ","))
			}
			texts = append(texts, QuoteSingle(pattern.source)+":"+valueText)
		}
		parts = append(parts, fmt.Sprintf("patternProperties:{%s}", strings.Join(texts, ",")))
	}
	keyChecks := r.exprs(node.PropNames)
	if len(keys.allowed) > 0 {
		keyChecks = append(keyChecks, anyOfTexts(keys.allowed))
	}
	closed, allowedNames := closedText(node, params, keys)
	if allowedNames != "" {
		keyChecks = append(keyChecks, allowedNames)
	}
	switch len(keyChecks) {
	case 0:
	case 1:
		parts = append(parts, "propertyNames:"+keyChecks[0])
	default:
		parts = append(parts, fmt.Sprintf("propertyNames:{allOf:[%s]}", strings.Join(keyChecks, ",")))
	}
	if closed {
		parts = append(parts, "additionalProperties:false")
	}
	return parts
}

// itemTypes are the types a `contains` check meets.
func (r *docRenderer) itemTypes(node *reflection.RunType) []*reflection.RunType {
	if node.Kind == reflection.KindClass {
		return r.nativeArguments(node)
	}
	if node.Child != nil {
		return []*reflection.RunType{node.Child}
	}
	items := make([]*reflection.RunType, 0, len(node.Children))
	for _, memberRef := range node.Children {
		if member := r.resolve(memberRef); member != nil {
			items = append(items, member.Child)
		}
	}
	return items
}

// patternPropRules lists the `patternProperties` checks, those of one source together.
func (r *docRenderer) patternPropRules(node *reflection.RunType) []keyPattern {
	var patterns []keyPattern
	for i, check := range node.PatternProps {
		valueText := "{}"
		if r.meetsOtherWire(node, i) {
			r.leaveOut("the value of the `%s` key pattern, beside a value sent as an `[index, value]` pair", check.Source)
		} else {
			valueText = r.expr(check.Value)
		}
		at := slices.IndexFunc(patterns, func(pattern keyPattern) bool { return pattern.source == check.Source })
		if at < 0 {
			patterns = append(patterns, keyPattern{source: check.Source, values: []string{valueText}})
		} else {
			patterns[at].values = append(patterns[at].values, valueText)
		}
	}
	return patterns
}

// meetsOtherWire: the encoder writes a key the declared property's way, else the first matching pattern's way.
func (r *docRenderer) meetsOtherWire(node *reflection.RunType, patternIndex int) bool {
	check := node.PatternProps[patternIndex]
	return slices.ContainsFunc(node.PatternProps[:patternIndex], func(earlier *reflection.PatternPropCheck) bool {
		return !r.sameWire(check.Value, earlier.Value)
	}) || slices.ContainsFunc(node.Children, func(memberRef *reflection.RunType) bool {
		member := r.resolve(memberRef)
		return member != nil && member.Child != nil && member.Kind != reflection.KindIndexSignature &&
			patternMatches(check.Source, member.Name) && !r.sameWire(check.Value, member.Child)
	})
}

// closedText: a closed list naming exactly the declared keys and patterns closes the object, any other lists its names.
func closedText(node *reflection.RunType, params map[string]any, keys keyRules) (closed bool, allowedNames string) {
	closedNames, isClosed := stringList(params["closed"])
	if !isClosed {
		return false, ""
	}
	closedPatterns, _ := stringList(params["closedPatterns"])
	declaredPatterns := make([]string, 0, len(node.PatternProps))
	for _, check := range node.PatternProps {
		declaredPatterns = append(declaredPatterns, check.Source)
	}
	if !keys.indexed && sameNames(closedNames, keys.declared) && sameNames(closedPatterns, declaredPatterns) {
		return true, ""
	}
	allowed := make([]string, 0, len(closedPatterns)+1)
	if len(closedNames) > 0 {
		namesText, _ := ParamValueText(params["closed"], false, "")
		allowed = append(allowed, "{enum:"+namesText+"}")
	}
	for _, pattern := range closedPatterns {
		allowed = append(allowed, fmt.Sprintf("{pattern:%s}", QuoteSingle(pattern)))
	}
	if len(allowed) == 0 {
		return false, "false"
	}
	return false, anyOfTexts(allowed)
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

func (r *docRenderer) tupleText(node *reflection.RunType) string {
	node = r.keepRules(node, itemRules, "a tuple")
	if !r.fixedTuples {
		return r.shortTupleText(node)
	}
	members := make([]*reflection.RunType, 0, len(node.Children))
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.unreadType()
		}
		members = append(members, member)
	}
	return r.tupleSlotsText(members, false, node)
}

// tupleBag: a minItems param can raise the count the required slots already print, never lower it.
func (r *docRenderer) tupleBag(node *reflection.RunType, required int) (minItems, bag string) {
	least := float64(required)
	if param, ok := itemParams(node)["minItems"].(float64); ok {
		least = max(least, param)
	}
	if least > 0 {
		minItems = ",minItems:" + strconv.FormatFloat(least, 'g', -1, 64)
	}
	return minItems, r.collectionBag(node, "minItems")
}

// tupleSlotsText: tsTuple marks the optional and rest slots so a reader can rebuild the TypeScript tuple.
// restIsArray: a rest parameter's child is the whole array, a rest tuple member's the element.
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
				prefixParts = append(prefixParts, fmt.Sprintf("{type:'array',items:%s}", r.expr(member.Child)))
			}
		case member.Optional:
			seenOptional = true
			optionalIndexes = append(optionalIndexes, strconv.Itoa(i))
			prefixParts = append(prefixParts, r.optionalSlotText(member.Child, r.absentMarker(member.Child)))
		default:
			if seenOptional {
				r.leaveOut("the types of the tuple items")
				return "{type:'array'}"
			}
			prefixParts = append(prefixParts, r.expr(member.Child))
		}
	}
	if len(optionalIndexes) > 0 || restIndex >= 0 {
		// The wire pads optional slots and nests the rest, so a count or an item rule would check the wrong items.
		r.keepRules(payload, nil, "a tuple with optional or rest items")
		payload = &reflection.RunType{}
	}
	minItems, bag := r.tupleBag(payload, len(members))
	out := fmt.Sprintf("{type:'array'%s%s,items:false%s", prefixItemsText(prefixParts), minItems, bag)
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		out += fmt.Sprintf(",tsLabels:[%s]", strings.Join(quoted, ","))
	}
	if len(optionalIndexes) > 0 || restIndex >= 0 {
		shape := make([]string, 0, 2)
		if len(optionalIndexes) > 0 {
			shape = append(shape, fmt.Sprintf("optional:[%s]", strings.Join(optionalIndexes, ",")))
		}
		if restIndex >= 0 {
			shape = append(shape, fmt.Sprintf("rest:%d", restIndex))
		}
		out += fmt.Sprintf(",tsTuple:{%s}", strings.Join(shape, ","))
	}
	return out + "}"
}

// prefixItemsText is leading-comma text, "" for no slot: JSON Schema refuses an empty prefixItems.
func prefixItemsText(slots []string) string {
	if len(slots) == 0 {
		return ""
	}
	return fmt.Sprintf(",prefixItems:[%s]", strings.Join(slots, ","))
}

// optionalSlotText: a missing item before a sent one is written as the marker.
func (r *docRenderer) optionalSlotText(child *reflection.RunType, marker string) string {
	return fmt.Sprintf("{anyOf:[%s,{const:%s}]}", r.expr(child), marker)
}

func (r *docRenderer) absentMarker(child *reflection.RunType) string {
	return r.markerFor(child)
}

func (r *docRenderer) shortTupleText(node *reflection.RunType) string {
	var leading []string
	var rest *reflection.RunType
	var labels []string
	required, labelCount := 0, 0
	continuesAfterRest := false
	for _, memberRef := range node.Children {
		member := r.resolve(memberRef)
		if member == nil {
			return r.unreadType()
		}
		if member.Name != "" {
			labelCount++
		}
		labels = append(labels, member.Name)
		if nodeHasFlag(member, "rest") {
			rest = member.Child
			continue
		}
		if !member.Optional {
			required++
		}
		if rest != nil {
			continuesAfterRest = true
			continue
		}
		if member.Optional {
			leading = append(leading, r.optionalSlotText(member.Child, "null"))
		} else {
			leading = append(leading, r.expr(member.Child))
		}
	}
	if continuesAfterRest {
		// JSON Schema counts positions from the start alone.
		r.leaveOut("the types of the tuple items from the rest item on")
		minItems, bag := r.tupleBag(node, required)
		return fmt.Sprintf("{type:'array'%s%s%s}", prefixItemsText(leading), minItems, bag)
	}
	labeled := len(labels) > 0 && labelCount == len(labels)
	itemsText := "false"
	if rest != nil {
		itemsText = r.expr(rest)
	}
	minItems, bag := r.tupleBag(node, required)
	out := fmt.Sprintf("{type:'array'%s%s,items:%s%s", prefixItemsText(leading), minItems, itemsText, bag)
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		out += fmt.Sprintf(",tsLabels:[%s]", strings.Join(quoted, ","))
	}
	return out + "}"
}

func (r *docRenderer) exprs(nodes []*reflection.RunType) []string {
	texts := make([]string, 0, len(nodes))
	for _, node := range nodes {
		texts = append(texts, r.expr(node))
	}
	return texts
}

func (r *docRenderer) templateText(node *reflection.RunType) string {
	keywords, ok := templateKeywords(node)
	if !ok {
		return r.unreadType()
	}
	return "{type:'string'," + keywords + "}"
}

// templateKeywords leaves out `tsTemplate` when a part cannot be written; false means an unread template.
func templateKeywords(node *reflection.RunType) (string, bool) {
	texts, placeholders, ok := TemplateParts(node)
	if !ok {
		return "", false
	}
	pattern := "pattern:" + QuoteSingle(TemplateWirePattern(texts))
	quotedTexts := make([]string, 0, len(texts))
	for _, text := range texts {
		quotedTexts = append(quotedTexts, QuoteSingle(text))
	}
	placeholderTexts := make([]string, 0, len(placeholders))
	for _, placeholder := range placeholders {
		placeholderText, placeholderOK := TemplateSpanSchemaText(placeholder)
		if !placeholderOK {
			// Only the exact recovery is lost, the pattern still checks the string.
			return pattern, true
		}
		placeholderTexts = append(placeholderTexts, placeholderText)
	}
	return fmt.Sprintf("%s,tsTemplate:{texts:[%s],placeholders:[%s]}", pattern, strings.Join(quotedTexts, ","), strings.Join(placeholderTexts, ",")), true
}

// functionText renders a signature as the tsFunction annotation, which no validator reads.
func (r *docRenderer) functionText(node *reflection.RunType) string {
	r.leaveOut("a function is never valid JSON")
	r.quiet++
	defer func() { r.quiet-- }()
	if !r.fixedTuples {
		return r.shortFunctionText(node)
	}
	params := make([]*reflection.RunType, 0, len(node.Parameters))
	for _, paramRef := range node.Parameters {
		param := r.resolve(paramRef)
		if param == nil || param.DefaultVal != nil || nodeHasFlag(param, "nonLiteralDefault") {
			return "{}" // no spelling for a default
		}
		params = append(params, param)
	}
	returnText := "{jsType:'void'}"
	if node.Return != nil {
		returnText = r.expr(node.Return)
	}
	return fmt.Sprintf("{tsFunction:{params:%s,return:%s}}", r.tupleSlotsText(params, true, &reflection.RunType{}), returnText)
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
			return "{}"
		}
		if param.Name == "" {
			labeled = false
		}
		labels = append(labels, param.Name)
		prefixParts = append(prefixParts, r.expr(param.Child))
		requiredCount++
	}
	returnText := "{jsType:'void'}"
	if node.Return != nil {
		returnText = r.expr(node.Return)
	}
	paramsText := "{type:'array'" + prefixItemsText(prefixParts)
	if requiredCount > 0 {
		paramsText += fmt.Sprintf(",minItems:%d", requiredCount)
	}
	paramsText += ",items:false"
	if labeled {
		quoted := make([]string, 0, len(labels))
		for _, label := range labels {
			quoted = append(quoted, QuoteSingle(label))
		}
		paramsText += fmt.Sprintf(",tsLabels:[%s]", strings.Join(quoted, ","))
	}
	paramsText += "}"
	return fmt.Sprintf("{tsFunction:{params:%s,return:%s}}", paramsText, returnText)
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

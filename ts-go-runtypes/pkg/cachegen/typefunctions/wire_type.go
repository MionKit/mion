package typefunctions

// wire_type.go prints the JSON wire type of a node: what the clone and mutate encoders write (`W_<id>`), and the
// fully typed `JSON.parse` target of the same wire (`WP_<id>`). Every rule is read from the emitters' own
// decisions (buildFlatLayout, the strip rules, objectMembers), never copied, so the printed type cannot drift.

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// WireForm picks the spelling Text prints.
type WireForm int

const (
	// WireExact is the type of what the encoder writes, `W_<id>`.
	WireExact WireForm = iota
	// WireParse is the safe `JSON.parse` target, `WP_<id>`: no `any` / `unknown`, envelopes merged per payload class.
	WireParse
)

// NoWireReason says why a node has no text in a form.
type NoWireReason int

const (
	// NoWireNotData: the encoder always throws for this node, a function, symbol or `never` in a value slot.
	NoWireNotData NoWireReason = iota + 1
	// NoWireOverride: a registered jsonEncoder / jsonDecoder writes a user defined wire.
	NoWireOverride
	// NoWireUntyped: parse form only, a written `any`, `unknown`, `object` or `{}`.
	NoWireUntyped
	// NoWireOverlap: parse form only, two different object shapes, or a shape no merge can type, in one payload.
	NoWireOverlap
)

func (reason NoWireReason) String() string {
	switch reason {
	case NoWireNotData:
		return "not data"
	case NoWireOverride:
		return "json override"
	case NoWireUntyped:
		return "untyped"
	case NoWireOverlap:
		return "overlap"
	}
	return "unknown reason"
}

// NoWire is why a node has no text in a form, and where under the printed node the rule fired.
type NoWire struct {
	Reason NoWireReason
	Path   string
}

// WireRef is the export name of typeID's wire module in form.
func WireRef(typeID string, form WireForm) string {
	if form == WireParse {
		return constants.WireParseRefPrefix + typeID
	}
	return constants.WireRefPrefix + typeID
}

// armClass is what a merge needs to know of one union arm.
type armClass int

const (
	armPrimitive armClass = iota
	armArray
	armObject
	// armOpaque: a reference to a union still being printed, whose arms are not known yet.
	armOpaque
)

// wireArm is one arm of a printed union.
type wireArm struct {
	text  string
	class armClass
	// items are an array arm's item and slot types in parse form, which the merge spreads; nil when unknown.
	items []wireArm
	// alts stand for a reference to a multi arm union, which the merge expands.
	alts []wireArm
	// empty marks an object printed `{}`, untyped in parse form.
	empty bool
	refs  []string
}

type wireResult struct {
	arms []wireArm
	why  *NoWire
}

func (result wireResult) text() string { return joinArms(result.arms) }

// WirePrinter prints wire types over one ref table; it memoizes per type id and form.
type WirePrinter struct {
	ctx        *EmitContext
	worthy     func(*reflection.RunType) bool
	memo       [2]map[string]wireResult
	inProgress [2]map[string]bool
	// assumed collects the in progress ids the current walk printed as optimistic references.
	assumed  map[string]bool
	inlining map[string]bool
}

// NewWirePrinter builds a printer; worthy says which nodes print as a reference to their own module.
// It never records a diagnostic: its walker has no sink.
func NewWirePrinter(refTable map[string]*reflection.RunType, facts *FactsTable, worthy func(*reflection.RunType) bool) *WirePrinter {
	walker := NewWalker(&reflection.RunType{}, "wire", PrepareForJsonCloneEmitter{})
	walker.RefTable = refTable
	walker.facts = facts
	printer := &WirePrinter{ctx: walker.getEmitContext(walker.Vλl), worthy: worthy, assumed: map[string]bool{}, inlining: map[string]bool{}}
	for form := range printer.memo {
		printer.memo[form] = map[string]wireResult{}
		printer.inProgress[form] = map[string]bool{}
	}
	return printer
}

// Text prints node in form. refs are the type ids of the wire modules the text names.
// ok false means no text in this form; why says which rule fired and names the member or arm.
func (p *WirePrinter) Text(node *reflection.RunType, form WireForm) (text string, refs []string, why *NoWire, ok bool) {
	result := p.root(node, form)
	if result.why != nil {
		why := *result.why
		if why.Path == "" || strings.HasPrefix(why.Path, ":") {
			why.Path = "(root)" + why.Path
		}
		return "", nil, &why, false
	}
	// A root with no JSON form of its own is written as `[null]`, the encoder's root wrap. Only a root reaches here:
	// `undefined` and `void` are never worthy of a module of their own.
	if rootNeedsDataOnlyWrap(p.ctx.ResolveRef(node)) {
		return "[" + result.text() + "]", collectRefs(result.arms), nil, true
	}
	return result.text(), collectRefs(result.arms), nil, true
}

// root prints node itself, never as a reference to its own module.
func (p *WirePrinter) root(node *reflection.RunType, form WireForm) wireResult {
	node = p.ctx.ResolveRef(node)
	if node == nil {
		return failWire(NoWireNotData, "")
	}
	if node.ID == "" {
		return p.wire(node, form, "")
	}
	if result, known := p.memo[form][node.ID]; known {
		return result
	}
	outer := p.assumed
	p.assumed = map[string]bool{}
	p.inProgress[form][node.ID] = true
	result := p.wire(node, form, "")
	delete(p.inProgress[form], node.ID)
	delete(p.assumed, node.ID)
	// A result leaning on an ancestor still in progress is recomputed later: that ancestor may yet fail.
	if len(p.assumed) == 0 {
		p.memo[form][node.ID] = result
	}
	for id := range p.assumed {
		outer[id] = true
	}
	p.assumed = outer
	return result
}

// child prints a node below the root: a module worthy node is a reference, anything else is inlined.
func (p *WirePrinter) child(ref *reflection.RunType, form WireForm, path string) wireResult {
	node := p.ctx.ResolveRef(ref)
	if node == nil {
		return failWire(NoWireNotData, path)
	}
	if node.ID == "" || !p.worthy(node) {
		// Every cycle closes through a module worthy node, so an inline re-entry has no finite text.
		if p.inlining[node.ID] {
			return failWire(NoWireNotData, path)
		}
		if node.ID != "" {
			p.inlining[node.ID] = true
			defer delete(p.inlining, node.ID)
		}
		return p.wire(node, form, path)
	}
	reference := wireArm{text: WireRef(node.ID, form), refs: []string{node.ID}}
	if p.inProgress[form][node.ID] {
		p.assumed[node.ID] = true
		reference.class = classOfKind(node)
		return wireResult{arms: []wireArm{reference}}
	}
	result := p.root(node, form)
	if result.why != nil {
		return failWire(result.why.Reason, joinPath(path, result.why.Path))
	}
	if len(result.arms) == 1 {
		reference.class = result.arms[0].class
		reference.items = result.arms[0].items
		reference.empty = result.arms[0].empty
	} else {
		reference.class = armOpaque
		reference.alts = result.arms
	}
	return wireResult{arms: []wireArm{reference}}
}

// classOfKind classes a node whose arms are not printed yet; a union stays opaque.
func classOfKind(node *reflection.RunType) armClass {
	switch node.Kind {
	case reflection.KindObjectLiteral, reflection.KindIndexSignature:
		return armObject
	case reflection.KindArray, reflection.KindTuple:
		return armArray
	case reflection.KindClass:
		switch node.SubKind {
		case reflection.SubKindNone:
			return armObject
		case reflection.SubKindMap, reflection.SubKindSet:
			return armArray
		}
	}
	return armOpaque
}

// wire is the one kind switch of the printer.
func (p *WirePrinter) wire(node *reflection.RunType, form WireForm, path string) wireResult {
	if node.Overrides["jsonEncoder"] != "" || node.Overrides["jsonDecoder"] != "" {
		return failWire(NoWireOverride, path)
	}
	switch node.Kind {
	case reflection.KindString:
		return primitiveWire("string")
	case reflection.KindNumber:
		return primitiveWire("number")
	case reflection.KindBoolean:
		return primitiveWire("boolean")
	case reflection.KindNull, reflection.KindUndefined, reflection.KindVoid:
		// JSON writes `undefined` as null wherever it keeps the slot; an object key holding it is left out.
		return primitiveWire("null")
	case reflection.KindBigInt:
		return primitiveWire("string")
	case reflection.KindLiteral:
		return wireLiteral(node, path)
	case reflection.KindEnum:
		return wireEnum(node, path)
	case reflection.KindTemplateLiteral:
		return wireTemplateLiteral(node, path)
	case reflection.KindAny, reflection.KindUnknown:
		return untypedWire("unknown", form, path)
	case reflection.KindObject:
		return untypedWire("object", form, path)
	case reflection.KindClass:
		return p.wireClass(node, form, path)
	case reflection.KindObjectLiteral:
		return p.wireObjectLiteral(node, form, path)
	case reflection.KindIndexSignature:
		return p.wireObject(node, []*reflection.RunType{node}, form, path)
	case reflection.KindArray:
		return p.wireArray(node, form, path)
	case reflection.KindTuple:
		return p.wireTuple(node, form, path)
	case reflection.KindUnion:
		return p.wireUnion(node, form, path)
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember:
		// Consumed by the parent; at the root the encoder writes the child's wire.
		if node.Child == nil {
			return failWire(NoWireNotData, path)
		}
		return p.child(node.Child, form, path)
	}
	// never, symbol, RegExp, Promise, functions, intersections (resolved by the checker first) and declaration
	// only kinds: the encoder has no wire for them.
	return failWire(NoWireNotData, path)
}

func primitiveWire(text string) wireResult {
	return wireResult{arms: []wireArm{{text: text, class: armPrimitive}}}
}

// failWire records the path below the printed node; Text spells an empty one `(root)`.
func failWire(reason NoWireReason, path string) wireResult {
	return wireResult{why: &NoWire{Reason: reason, Path: path}}
}

// untypedWire is a written `any`, `unknown` or `object`: data in the exact form, refused by the parse form.
func untypedWire(text string, form WireForm, path string) wireResult {
	if form == WireParse {
		return failWire(NoWireUntyped, path)
	}
	return wireResult{arms: []wireArm{{text: text, class: armOpaque}}}
}

// wireLiteral: a bigint literal travels as its digit string; a symbol literal has no wire.
func wireLiteral(node *reflection.RunType, path string) wireResult {
	switch literalFlavour(node) {
	case litBigInt:
		digits, _ := node.Literal.(string)
		return primitiveWire(schemadoc.QuoteSingle(strings.TrimSuffix(digits, "n")))
	case litSymbol:
		return failWire(NoWireNotData, path)
	}
	text, ok := schemadoc.LiteralValueText(node)
	if !ok {
		return failWire(NoWireNotData, path)
	}
	return primitiveWire(text)
}

// wireEnum is the union of the member values, in member name order like the type modules.
func wireEnum(node *reflection.RunType, path string) wireResult {
	names := make([]string, 0, len(node.EnumVal))
	for name := range node.EnumVal {
		names = append(names, name)
	}
	sort.Strings(names)
	var arms []wireArm
	for _, name := range names {
		text, ok := schemadoc.LiteralValueText(&reflection.RunType{Literal: node.EnumVal[name]})
		if !ok {
			return failWire(NoWireNotData, path)
		}
		arms = append(arms, wireArm{text: text, class: armPrimitive})
	}
	if len(arms) == 0 {
		return failWire(NoWireNotData, path)
	}
	return wireResult{arms: dedupeArms(arms)}
}

// wireTemplateLiteral prints the template; an `any` / `unknown` span matches any string, so it prints `string`.
func wireTemplateLiteral(node *reflection.RunType, path string) wireResult {
	texts, spans, ok := schemadoc.TemplateParts(node)
	if !ok {
		return failWire(NoWireNotData, path)
	}
	var out strings.Builder
	out.WriteByte('`')
	for i, span := range spans {
		out.WriteString(escapeTemplateSegment(texts[i]))
		spanText, spanOK := templateSpanWire(span)
		if !spanOK {
			return failWire(NoWireNotData, path)
		}
		out.WriteString("${" + spanText + "}")
	}
	out.WriteString(escapeTemplateSegment(texts[len(texts)-1]))
	out.WriteByte('`')
	return primitiveWire(out.String())
}

func templateSpanWire(span map[string]any) (string, bool) {
	kind, ok := schemadoc.SpanKind(span["kind"])
	if !ok {
		return "", false
	}
	switch kind {
	case reflection.KindString, reflection.KindAny, reflection.KindUnknown:
		return "string", true
	case reflection.KindNumber:
		return "number", true
	case reflection.KindBigInt:
		return "bigint", true
	case reflection.KindLiteral:
		switch literal := span["literal"].(type) {
		case string:
			return schemadoc.QuoteSingle(literal), true
		case float64:
			return schemadoc.FormatNumberLiteral(literal)
		case bool:
			return strconv.FormatBool(literal), true
		}
	}
	return "", false
}

func escapeTemplateSegment(text string) string {
	return strings.NewReplacer("\\", "\\\\", "`", "\\`", "${", "\\${", "\r", "\\r").Replace(text)
}

// wireClass: Date, URL and Temporal travel as strings, Map and Set as arrays, a user class as its data members.
func (p *WirePrinter) wireClass(node *reflection.RunType, form WireForm, path string) wireResult {
	if reflection.IsTemporalSubKind(node.SubKind) {
		return primitiveWire("string")
	}
	switch node.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return primitiveWire("string")
	case reflection.SubKindMap, reflection.SubKindSet:
		return p.wireIterable(node, form, path)
	case reflection.SubKindNone:
		return p.wireObjectLiteral(node, form, path)
	}
	return failWire(NoWireNotData, path)
}

// wireIterable: a Map is an array of `[key, value]` pairs, a Set an array of its items.
func (p *WirePrinter) wireIterable(node *reflection.RunType, form WireForm, path string) wireResult {
	inner := iterableInnerTypes(node, p.ctx)
	if node.SubKind == reflection.SubKindMap {
		key := p.child(inner[0], form, joinPath(path, "<key>"))
		if key.why != nil {
			return key
		}
		value := p.child(inner[1], form, joinPath(path, "<value>"))
		if value.why != nil {
			return value
		}
		pair := tupleArm([]string{key.text(), value.text()}, append(key.arms, value.arms...))
		return wireResult{arms: []wireArm{arrayArm([]wireArm{pair})}}
	}
	item := p.child(inner[0], form, joinPath(path, "<item>"))
	if item.why != nil {
		return item
	}
	return wireResult{arms: []wireArm{arrayArm(item.arms)}}
}

func (p *WirePrinter) wireArray(node *reflection.RunType, form WireForm, path string) wireResult {
	if node.Child == nil {
		return failWire(NoWireNotData, path)
	}
	item := p.child(node.Child, form, joinPath(path, "[]"))
	if item.why != nil {
		return item
	}
	return wireResult{arms: []wireArm{arrayArm(item.arms)}}
}

// arrayArm is `item[]`, parenthesized when the item is a union.
func arrayArm(items []wireArm) wireArm {
	return wireArm{text: suffixable(items) + "[]", class: armArray, items: items, refs: collectRefs(items)}
}

func tupleArm(slotTexts []string, items []wireArm) wireArm {
	return wireArm{text: "[" + strings.Join(slotTexts, ", ") + "]", class: armArray, items: items, refs: collectRefs(items)}
}

// tupleSlot is one tuple member's printed wire.
type tupleSlot struct {
	arms     []wireArm
	optional bool
	rest     bool
}

// wireTuple prints `[A, (B | null)?, ...C[]]`; the parse form spells optional slots as one tuple per allowed
// length (P4) and a rest slot as one array over every slot type (P5).
func (p *WirePrinter) wireTuple(node *reflection.RunType, form WireForm, path string) wireResult {
	var slots []tupleSlot
	for i, childRef := range node.Children {
		member := p.ctx.ResolveRef(childRef)
		if member == nil || member.Kind != reflection.KindTupleMember || member.Child == nil {
			continue
		}
		slotPath := joinPath(path, "["+strconv.Itoa(i)+"]")
		var arms []wireArm
		if p.ctx.ResolveRef(member.Child) == nil {
			arms = []wireArm{{text: "null", class: armPrimitive}}
		} else {
			slot := p.child(member.Child, form, slotPath)
			if slot.why != nil {
				return slot
			}
			arms = slot.arms
		}
		if isRestTupleMember(member) {
			slots = append(slots, tupleSlot{arms: arms, rest: true})
			break
		}
		if member.Optional {
			// `null` keeps a non trailing optional slot in the JSON form.
			arms = dedupeArms(append(append([]wireArm(nil), arms...), wireArm{text: "null", class: armPrimitive}))
		}
		slots = append(slots, tupleSlot{arms: arms, optional: member.Optional})
	}
	hasOptional, hasRest := false, false
	for _, slot := range slots {
		hasOptional = hasOptional || slot.optional
		hasRest = hasRest || slot.rest
	}
	if form == WireExact || (!hasOptional && !hasRest) {
		var texts []string
		var items []wireArm
		for _, slot := range slots {
			items = append(items, slot.arms...)
			switch {
			case slot.rest:
				texts = append(texts, "..."+suffixable(slot.arms)+"[]")
			case slot.optional:
				texts = append(texts, suffixable(slot.arms)+"?")
			default:
				texts = append(texts, joinArms(slot.arms))
			}
		}
		return wireResult{arms: []wireArm{tupleArm(texts, items)}}
	}
	if hasRest {
		var items []wireArm
		for _, slot := range slots {
			items = append(items, slot.arms...)
		}
		merged, why := p.merge(items, path)
		if why != nil {
			return wireResult{why: why}
		}
		return wireResult{arms: []wireArm{arrayArm(merged)}}
	}
	var arms []wireArm
	var texts []string
	var items []wireArm
	for _, slot := range slots {
		if slot.optional {
			arms = append(arms, tupleArm(append([]string(nil), texts...), append([]wireArm(nil), items...)))
		}
		texts = append(texts, joinArms(slot.arms))
		items = append(items, slot.arms...)
	}
	arms = append(arms, tupleArm(texts, items))
	return wireResult{arms: arms}
}

// wireObjectLiteral prints an object or a user class over the members its encoder writes.
func (p *WirePrinter) wireObjectLiteral(node *reflection.RunType, form WireForm, path string) wireResult {
	if isCallableValue(node, p.ctx) {
		return failWire(NoWireNotData, path)
	}
	return p.wireObject(node, objectMembers(node), form, path)
}

// wireMember is one printed object key.
type wireMember struct {
	name     string
	key      string
	optional bool
	arms     []wireArm
}

// wireObject prints `{k: W; k2?: W2; [key: string]: V}`, keys sorted by name like the type modules.
// JSON keys are strings, so every kept index signature prints as one string keyed signature whose value also
// admits each named member's wire, or TypeScript would refuse a named member its signature does not cover.
func (p *WirePrinter) wireObject(node *reflection.RunType, members []*reflection.RunType, form WireForm, path string) wireResult {
	var props []wireMember
	var indexArms []wireArm
	hasIndex := false
	for _, memberRef := range members {
		member := p.ctx.ResolveRef(memberRef)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			if (member != node && repeatsIndexSignature(node, member, p.ctx)) || symbolKeyedIndexSignatureDrop(member, p.ctx) || member.Child == nil {
				continue
			}
			value := p.ctx.ResolveRef(member.Child)
			if value == nil || indexSignatureValueDrop(member, value, p.ctx) {
				continue
			}
			valueWire := p.child(member.Child, form, joinPath(path, "[key]"))
			if valueWire.why != nil {
				return valueWire
			}
			hasIndex = true
			indexArms = append(indexArms, valueWire.arms...)
			continue
		}
		if member.Kind != reflection.KindProperty && member.Kind != reflection.KindPropertySignature || member.Child == nil {
			continue
		}
		value := p.ctx.ResolveRef(member.Child)
		if value == nil || strippedPropertyDrop(value, member.Name, p.ctx) {
			continue
		}
		valueWire := p.child(member.Child, form, joinPath(path, "."+member.Name))
		if valueWire.why != nil {
			return valueWire
		}
		props = append(props, wireMember{
			name: member.Name,
			key:  jsonObjectKeyLiteral(member.Name, member.IsSafeName),
			// A guarded member is left out when not own enumerable; an `undefined` value is left out by JSON.
			optional: member.Optional || isEnumerabilityGuarded(member) || writesUndefined(value),
			arms:     valueWire.arms,
		})
	}
	return objectWire(props, hasIndex, indexArms, form, path)
}

// writesUndefined reports a value JSON leaves out of an object.
func writesUndefined(value *reflection.RunType) bool {
	return value.Kind == reflection.KindUndefined || value.Kind == reflection.KindVoid
}

func objectWire(props []wireMember, hasIndex bool, indexArms []wireArm, form WireForm, path string) wireResult {
	sort.Slice(props, func(i, j int) bool { return props[i].name < props[j].name })
	parts := make([]string, 0, len(props)+1)
	var all []wireArm
	for _, prop := range props {
		mark := ""
		if prop.optional {
			mark = "?"
		}
		parts = append(parts, prop.key+mark+": "+joinArms(prop.arms))
		all = append(all, prop.arms...)
	}
	if hasIndex {
		valueArms := dedupeArms(append(append([]wireArm(nil), indexArms...), all...))
		parts = append(parts, "[key: string]: "+joinArms(valueArms))
		all = append(all, indexArms...)
	}
	if len(parts) == 0 {
		if form == WireParse {
			return failWire(NoWireUntyped, path)
		}
		return wireResult{arms: []wireArm{{text: "{}", class: armObject, empty: true}}}
	}
	return wireResult{arms: []wireArm{{text: "{" + strings.Join(parts, "; ") + "}", class: armObject, refs: collectRefs(all)}}}
}

// wireUnion reads the layout the encoders compile from: raw members, or `[index, W]` arms and a `[-1, merged]` arm.
func (p *WirePrinter) wireUnion(node *reflection.RunType, form WireForm, path string) wireResult {
	layout := buildFlatLayout(node, p.ctx)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return failWire(NoWireNotData, path)
	}
	if !layout.AtomicNeedsTuple {
		var arms []wireArm
		for _, member := range layout.AtomicMembers {
			memberWire := p.child(member.Ref, form, joinPath(path, "|"+strconv.Itoa(member.OriginalIndex)))
			if memberWire.why != nil {
				return memberWire
			}
			arms = append(arms, memberWire.arms...)
		}
		for i, member := range layout.ObjectMembers {
			memberWire := p.child(member.Ref, form, joinPath(path, "|object "+strconv.Itoa(i)))
			if memberWire.why != nil {
				return memberWire
			}
			arms = append(arms, memberWire.arms...)
		}
		return wireResult{arms: dedupeArms(arms)}
	}
	var envelopes []wireArm
	var payloads []wireArm
	for _, member := range layout.AtomicMembers {
		memberWire := p.child(member.Ref, form, joinPath(path, "|"+strconv.Itoa(member.OriginalIndex)))
		if memberWire.why != nil {
			return memberWire
		}
		envelopes = append(envelopes, envelopeArm(strconv.Itoa(member.OriginalIndex), memberWire.arms))
		payloads = append(payloads, memberWire.arms...)
	}
	if len(layout.ObjectMembers) > 0 {
		merged := p.wireMergedObject(layout, form, joinPath(path, "|-1"))
		if merged.why != nil {
			return merged
		}
		envelopes = append(envelopes, envelopeArm("-1", merged.arms))
		payloads = append(payloads, merged.arms...)
	}
	if form == WireExact {
		return wireResult{arms: envelopes}
	}
	merged, why := p.merge(payloads, path)
	if why != nil {
		return wireResult{why: why}
	}
	return wireResult{arms: []wireArm{envelopeArm("number", merged)}}
}

// envelopeArm is `[index, payload]`; its items are what a merge of two envelopes spreads.
func envelopeArm(index string, payload []wireArm) wireArm {
	items := append([]wireArm{{text: "number", class: armPrimitive}}, payload...)
	return wireArm{text: "[" + index + ", " + joinArms(payload) + "]", class: armArray, items: items, refs: collectRefs(payload)}
}

// wireMergedObject prints the `-1` arm: every object member's keys, required only when every member requires them.
func (p *WirePrinter) wireMergedObject(layout FlatLayout, form WireForm, path string) wireResult {
	var props []wireMember
	for _, mergedProp := range layout.MergedProps {
		propPath := joinPath(path, "."+mergedProp.Name)
		var arms []wireArm
		optional := !mergedProp.Required || mergedProp.HasStrippedCandidate
		switch {
		case len(mergedProp.Candidates) == 1:
			candidate := mergedProp.Candidates[0]
			candidateWire := p.child(candidate.ChildRef, form, propPath)
			if candidateWire.why != nil {
				return candidateWire
			}
			arms = candidateWire.arms
			optional = optional || writesUndefined(candidate.Resolved)
		case !mergedProp.NeedsSubWrap:
			for _, candidate := range mergedProp.Candidates {
				if candidate.Resolved == nil {
					continue
				}
				candidateWire := p.child(candidate.ChildRef, form, propPath)
				if candidateWire.why != nil {
					return candidateWire
				}
				arms = append(arms, candidateWire.arms...)
			}
			arms = dedupeArms(arms)
		default:
			// A value no candidate accepts drops the key unless the discriminant picks the candidate (F5).
			optional = optional || !mergedProp.hasDiscDispatch()
			var envelopes, payloads []wireArm
			for i, candidate := range mergedProp.Candidates {
				if candidate.Resolved == nil {
					continue
				}
				candidateWire := p.child(candidate.ChildRef, form, joinPath(propPath, "|"+strconv.Itoa(i)))
				if candidateWire.why != nil {
					return candidateWire
				}
				envelopes = append(envelopes, envelopeArm(strconv.Itoa(i), candidateWire.arms))
				payloads = append(payloads, candidateWire.arms...)
			}
			arms = envelopes
			if form == WireParse {
				merged, why := p.merge(payloads, propPath)
				if why != nil {
					return wireResult{why: why}
				}
				arms = []wireArm{envelopeArm("number", merged)}
			}
		}
		props = append(props, wireMember{
			name:     mergedProp.Name,
			key:      jsonObjectKeyLiteral(mergedProp.Name, mergedProp.IsSafeName),
			optional: optional,
			arms:     arms,
		})
	}
	return objectWire(props, false, nil, form, path)
}

// merge is the parse form merge of one payload: duplicates dropped, primitives kept, every array arm folded into
// one array over all their items, and at most one object shape. Two shapes refuse with NoWireOverlap.
func (p *WirePrinter) merge(arms []wireArm, path string) ([]wireArm, *NoWire) {
	var expanded []wireArm
	for _, arm := range arms {
		if len(arm.alts) > 0 {
			expanded = append(expanded, arm.alts...)
			continue
		}
		expanded = append(expanded, arm)
	}
	expanded = dedupeArms(expanded)
	var out []wireArm
	var arrays []wireArm
	arrayAt, objectAt := -1, -1
	for _, arm := range expanded {
		switch arm.class {
		case armPrimitive:
			out = append(out, arm)
		case armArray:
			if arrayAt < 0 {
				arrayAt = len(out)
				out = append(out, arm)
			}
			arrays = append(arrays, arm)
		case armObject:
			if arm.empty {
				return nil, &NoWire{Reason: NoWireUntyped, Path: path}
			}
			if objectAt >= 0 {
				return nil, overlap(path, out[objectAt].text, arm.text)
			}
			objectAt = len(out)
			out = append(out, arm)
		default:
			if len(expanded) > 1 {
				return nil, overlap(path, arm.text, "another arm")
			}
			out = append(out, arm)
		}
	}
	if len(arrays) > 1 {
		var items []wireArm
		for _, array := range arrays {
			if array.items == nil {
				return nil, overlap(path, arrays[0].text, array.text)
			}
			items = append(items, array.items...)
		}
		mergedItems, why := p.merge(items, joinPath(path, "[]"))
		if why != nil {
			return nil, why
		}
		out[arrayAt] = arrayArm(mergedItems)
	}
	return out, nil
}

func overlap(path, first, second string) *NoWire {
	return &NoWire{Reason: NoWireOverlap, Path: path + ": " + first + " and " + second}
}

func joinPath(parent, segment string) string {
	if segment == "" {
		return parent
	}
	return parent + segment
}

func joinArms(arms []wireArm) string {
	texts := make([]string, len(arms))
	for i, arm := range arms {
		texts[i] = arm.text
	}
	return strings.Join(texts, " | ")
}

// suffixable parenthesizes a union before a `[]` or `?` suffix.
func suffixable(arms []wireArm) string {
	if len(arms) == 1 {
		return arms[0].text
	}
	return "(" + joinArms(arms) + ")"
}

func dedupeArms(arms []wireArm) []wireArm {
	seen := make(map[string]bool, len(arms))
	out := make([]wireArm, 0, len(arms))
	for _, arm := range arms {
		if seen[arm.text] {
			continue
		}
		seen[arm.text] = true
		out = append(out, arm)
	}
	return out
}

// collectRefs lists the type ids an arm list names, sorted and unique.
func collectRefs(arms []wireArm) []string {
	seen := map[string]bool{}
	var refs []string
	for _, arm := range arms {
		for _, ref := range arm.refs {
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	sort.Strings(refs)
	return refs
}

// wireSeedTags are the families whose type travels the clone / mutate JSON wire; the compact wire is another shape.
var wireSeedTags = map[string]bool{"pj": true, "pjs": true, "rj": true, "rjs": true, "jeCL": true, "jeMU": true, "jdCL": true, "jdMU": true}

// WireSeed reads a type fn entry key back to the type id whose wire module it needs, false off the JSON wire.
func WireSeed(key string) (typeID string, ok bool) {
	tag, typeID := keyFamily(key)
	if !wireSeedTags[tag] {
		return "", false
	}
	return typeID, true
}

// PayloadClass is the layout class of one envelope arm's payload.
type PayloadClass int

const (
	PayloadPrimitive PayloadClass = iota
	PayloadArray
	PayloadObject
	// PayloadMixed: the payload is itself a union over several classes.
	PayloadMixed
)

// PayloadArm is one arm of an enveloped payload in parse form.
type PayloadArm struct {
	// Index is the wire index, -1 for the merged object arm.
	Index int
	Text  string
	Class PayloadClass
	// Merged is true when the arm's class was folded with another arm's into one parse text.
	Merged bool
}

// Payload gives the merge facts of an enveloped union: each arm and the merged payload text `M`, so a later emit
// narrows `[number, M]` without copying the merge rule. ok is false for a raw union or one with no parse form.
func (p *WirePrinter) Payload(node *reflection.RunType) (arms []PayloadArm, merged string, ok bool) {
	node = p.ctx.ResolveRef(node)
	if node == nil || node.Kind != reflection.KindUnion {
		return nil, "", false
	}
	layout := buildFlatLayout(node, p.ctx)
	if !layout.AtomicNeedsTuple {
		return nil, "", false
	}
	var indexes []int
	var payloads [][]wireArm
	for _, member := range layout.AtomicMembers {
		memberWire := p.child(member.Ref, WireParse, "")
		if memberWire.why != nil {
			return nil, "", false
		}
		indexes = append(indexes, member.OriginalIndex)
		payloads = append(payloads, memberWire.arms)
	}
	if len(layout.ObjectMembers) > 0 {
		mergedObject := p.wireMergedObject(layout, WireParse, "")
		if mergedObject.why != nil {
			return nil, "", false
		}
		indexes = append(indexes, -1)
		payloads = append(payloads, mergedObject.arms)
	}
	return p.payloadArms(indexes, payloads)
}

// KeyPayload is Payload for a sub wrapped key of a union's merged object arm, indexed by candidate.
func (p *WirePrinter) KeyPayload(union *reflection.RunType, key string) (arms []PayloadArm, merged string, ok bool) {
	union = p.ctx.ResolveRef(union)
	if union == nil || union.Kind != reflection.KindUnion {
		return nil, "", false
	}
	for _, mergedProp := range buildFlatLayout(union, p.ctx).MergedProps {
		if mergedProp.Name != key || !mergedProp.NeedsSubWrap || len(mergedProp.Candidates) < 2 {
			continue
		}
		var indexes []int
		var payloads [][]wireArm
		for i, candidate := range mergedProp.Candidates {
			if candidate.Resolved == nil {
				continue
			}
			candidateWire := p.child(candidate.ChildRef, WireParse, "")
			if candidateWire.why != nil {
				return nil, "", false
			}
			indexes = append(indexes, i)
			payloads = append(payloads, candidateWire.arms)
		}
		return p.payloadArms(indexes, payloads)
	}
	return nil, "", false
}

func (p *WirePrinter) payloadArms(indexes []int, payloads [][]wireArm) ([]PayloadArm, string, bool) {
	var all []wireArm
	arrayTexts := map[string]bool{}
	for _, payload := range payloads {
		all = append(all, payload...)
		for _, arm := range payload {
			if arm.class == armArray || (arm.class == armOpaque && len(arm.alts) > 0) {
				arrayTexts[arm.text] = true
			}
		}
	}
	merged, why := p.merge(all, "")
	if why != nil {
		return nil, "", false
	}
	arms := make([]PayloadArm, len(indexes))
	for i, payload := range payloads {
		class := payloadClass(payload)
		arms[i] = PayloadArm{Index: indexes[i], Text: joinArms(payload), Class: class, Merged: class == PayloadArray && len(arrayTexts) > 1}
	}
	return arms, joinArms(merged), true
}

func payloadClass(arms []wireArm) PayloadClass {
	classes := map[armClass]bool{}
	for _, arm := range arms {
		if len(arm.alts) > 0 {
			for _, alt := range arm.alts {
				classes[alt.class] = true
			}
			continue
		}
		classes[arm.class] = true
	}
	if len(classes) != 1 {
		return PayloadMixed
	}
	switch {
	case classes[armArray]:
		return PayloadArray
	case classes[armObject]:
		return PayloadObject
	}
	return PayloadPrimitive
}

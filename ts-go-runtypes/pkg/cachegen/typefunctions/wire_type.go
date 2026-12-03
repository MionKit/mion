package typefunctions

// wire_type.go prints what the clone and mutate encoders write (`W_<id>`) and its typed `JSON.parse` target (`WP_<id>`).
// Every rule is read from the emitters' own decisions (buildFlatLayout, strip rules, objectMembers), never copied.

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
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
	// noWireReasonEnd follows the last reason, so a test can visit them all.
	noWireReasonEnd
)

// noWireCodes is the diagnostic a static build reports for each reason.
var noWireCodes = map[NoWireReason]string{
	NoWireNotData:  diagnostics.CodeStaticDataNoWire,
	NoWireOverride: diagnostics.CodeStaticOverrideUnsupported,
	NoWireUntyped:  diagnostics.CodeStaticDataUntyped,
	NoWireOverlap:  diagnostics.CodeStaticDataUnionOverlap,
}

// Code is the diagnostic a static build reports when a node has no wire for this reason.
func (reason NoWireReason) Code() string {
	return noWireCodes[reason]
}

// NoWire is why a node has no text in a form, and where under the printed node the rule fired.
type NoWire struct {
	Reason NoWireReason
	Path   string
}

// wireRef is the export name of typeID's wire module in form.
func wireRef(typeID string, form WireForm) string {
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
	// envelope marks a static `{i, v}` envelope, whose items are its payload arms; two of them merge into one.
	envelope bool
	// pairKey and pairValue are a static Map entry's `{k, v}` arms; two entries merge into one.
	pairKey, pairValue []wireArm
	refs               []string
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
	// started holds the class of each node whose arm has begun, for a reference that closes a cycle into it.
	started map[string]armClass
	// static keeps array / tuple `readonly`, which the encoder may hand through, and declared key order for scriptc's layout.
	static bool
	// mionClass says a class node is one of mion's own, whose error classes travel by the members mion sends.
	mionClass func(*reflection.RunType) bool
	// paramsRoots are the route params tuples a static build sends as an object keyed by position.
	paramsRoots map[string]bool
}

// Static returns the emitMode static printer: mion's error classes print by the members mion sends, route params
// and union envelopes print as objects.
func (printer *WirePrinter) Static(mionClass func(*reflection.RunType) bool, paramsRoots map[string]bool) *WirePrinter {
	printer.static = true
	printer.mionClass = mionClass
	printer.paramsRoots = paramsRoots
	return printer
}

// NewWirePrinter builds a printer; worthy says which nodes print as a reference to their own module.
// It records no diagnostic: its walker has no sink.
func NewWirePrinter(refTable map[string]*reflection.RunType, facts *FactsTable, worthy func(*reflection.RunType) bool) *WirePrinter {
	walker := NewWalker(&reflection.RunType{}, "wire", PrepareForJsonCloneEmitter{})
	walker.RefTable = refTable
	walker.facts = facts
	printer := &WirePrinter{ctx: walker.getEmitContext(walker.Vλl), worthy: worthy, assumed: map[string]bool{}, inlining: map[string]bool{}, started: map[string]armClass{}}
	for form := range printer.memo {
		printer.memo[form] = map[string]wireResult{}
		printer.inProgress[form] = map[string]bool{}
	}
	return printer
}

// Text prints node in form. refs are the type ids of the wire modules the text names.
// ok false means no text in this form; why says which rule fired and names the member or arm.
func (printer *WirePrinter) Text(node *reflection.RunType, form WireForm) (text string, refs []string, why *NoWire, ok bool) {
	result := printer.root(node, form)
	if result.why != nil {
		why := *result.why
		if why.Path == "" || strings.HasPrefix(why.Path, ":") {
			why.Path = "(root)" + why.Path
		}
		return "", nil, &why, false
	}
	// The encoder wraps a root with no JSON form as `[null]`; `undefined` / `void` never get a module, so only a root.
	if rootNeedsDataOnlyWrap(printer.ctx.ResolveRef(node)) {
		return "[" + result.text() + "]", collectRefs(result.arms), nil, true
	}
	return result.text(), collectRefs(result.arms), nil, true
}

// root prints node itself, never as a reference to its own module.
func (printer *WirePrinter) root(node *reflection.RunType, form WireForm) wireResult {
	node = printer.ctx.ResolveRef(node)
	if node == nil {
		return failWire(NoWireNotData, "")
	}
	if node.ID == "" {
		return printer.wire(node, form, "")
	}
	if result, known := printer.memo[form][node.ID]; known {
		return result
	}
	outer := printer.assumed
	printer.assumed = map[string]bool{}
	printer.inProgress[form][node.ID] = true
	result := printer.wire(node, form, "")
	delete(printer.inProgress[form], node.ID)
	delete(printer.assumed, node.ID)
	// A result leaning on an ancestor still in progress is recomputed later: that ancestor may yet fail.
	if len(printer.assumed) == 0 {
		printer.memo[form][node.ID] = result
	}
	for id := range printer.assumed {
		outer[id] = true
	}
	printer.assumed = outer
	return result
}

// child prints a node below the root: a module worthy node is a reference, anything else is inlined.
func (printer *WirePrinter) child(ref *reflection.RunType, form WireForm, path string) wireResult {
	node := printer.ctx.ResolveRef(ref)
	if node == nil {
		return failWire(NoWireNotData, path)
	}
	if node.ID == "" || !printer.worthy(node) {
		// Every cycle closes through a module worthy node, so an inline re-entry has no finite text.
		if printer.inlining[node.ID] {
			return failWire(NoWireNotData, path)
		}
		if node.ID != "" {
			printer.inlining[node.ID] = true
			defer delete(printer.inlining, node.ID)
		}
		return printer.wire(node, form, path)
	}
	reference := wireArm{text: wireRef(node.ID, form), refs: []string{node.ID}}
	if printer.inProgress[form][node.ID] {
		printer.assumed[node.ID] = true
		reference.class = armOpaque
		if class, known := printer.started[node.ID]; known {
			reference.class = class
		}
		return wireResult{arms: []wireArm{reference}}
	}
	result := printer.root(node, form)
	if result.why != nil {
		return failWire(result.why.Reason, path+result.why.Path)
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

// start records the class of the arm node begins, so a cycle back into node knows it before node is printed.
func (printer *WirePrinter) start(node *reflection.RunType, class armClass) {
	if node.ID != "" {
		printer.started[node.ID] = class
	}
}

// wire is the one kind switch of the printer.
func (printer *WirePrinter) wire(node *reflection.RunType, form WireForm, path string) wireResult {
	if node.Overrides["jsonEncoder"] != "" || node.Overrides["jsonDecoder"] != "" {
		return failWire(NoWireOverride, path)
	}
	// DataOnly's own verdict: the encoder throws for a function, symbol, never, Promise or RegExp in a value slot.
	if nonDataOf(node, printer.ctx) != reflection.Data {
		return failWire(NoWireNotData, path)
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
		return printer.wireClass(node, form, path)
	case reflection.KindObjectLiteral:
		return printer.wireObject(node, objectMembers(node), form, path)
	case reflection.KindIndexSignature:
		return printer.wireObject(node, []*reflection.RunType{node}, form, path)
	case reflection.KindArray:
		return printer.wireArray(node, form, path)
	case reflection.KindTuple:
		if printer.static && printer.paramsRoots[node.ID] {
			return printer.wireParams(node, form, path)
		}
		return printer.wireTuple(node, form, path)
	case reflection.KindUnion:
		return printer.wireUnion(node, form, path)
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember:
		// Consumed by the parent; at the root the encoder writes the child's wire.
		if node.Child == nil {
			return failWire(NoWireNotData, path)
		}
		return printer.child(node.Child, form, path)
	}
	// Intersections (resolved by the checker first) and declaration only kinds: the encoder has no wire for them.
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

// wireLiteral: a bigint literal travels as its digit string.
func wireLiteral(node *reflection.RunType, path string) wireResult {
	if literalFlavour(node) == litBigInt {
		digits, _ := node.Literal.(string)
		return primitiveWire(schemadoc.QuoteSingle(strings.TrimSuffix(digits, "n")))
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
		out.WriteString(schemadoc.EscapeTemplateText(texts[i]))
		spanText, spanOK := schemadoc.TemplateSpanText(span)
		if !spanOK {
			return failWire(NoWireNotData, path)
		}
		if spanText == "any" || spanText == "unknown" {
			spanText = "string"
		}
		out.WriteString("${" + spanText + "}")
	}
	out.WriteString(schemadoc.EscapeTemplateText(texts[len(texts)-1]))
	out.WriteByte('`')
	return primitiveWire(out.String())
}

// wireClass: Date, URL and Temporal travel as strings, Map and Set as arrays, a user class as its data members.
func (printer *WirePrinter) wireClass(node *reflection.RunType, form WireForm, path string) wireResult {
	if reflection.IsTemporalSubKind(node.SubKind) {
		return primitiveWire("string")
	}
	switch node.SubKind {
	case reflection.SubKindDate, reflection.SubKindUrl:
		return primitiveWire("string")
	case reflection.SubKindMap, reflection.SubKindSet:
		return printer.wireIterable(node, form, path)
	case reflection.SubKindNone:
		if printer.static && printer.mionClass != nil && printer.mionClass(node) {
			if members, ok := mionClassMembers(node, printer.ctx); ok {
				return printer.wireObject(node, members, form, path)
			}
		}
		return printer.wireObject(node, objectMembers(node), form, path)
	}
	return failWire(NoWireNotData, path)
}

// wireIterable: a Map is an array of `[key, value]` pairs, a Set an array of its items.
func (printer *WirePrinter) wireIterable(node *reflection.RunType, form WireForm, path string) wireResult {
	printer.start(node, armArray)
	inner := iterableInnerTypes(node, printer.ctx)
	if node.SubKind == reflection.SubKindMap {
		key := printer.child(inner[0], form, path+"<key>")
		if key.why != nil {
			return key
		}
		value := printer.child(inner[1], form, path+"<value>")
		if value.why != nil {
			return value
		}
		if printer.static {
			return wireResult{arms: []wireArm{arrayArm([]wireArm{pairArm(key.arms, value.arms)})}}
		}
		pair := tupleArm([]string{key.text(), value.text()}, append(key.arms, value.arms...))
		return wireResult{arms: []wireArm{arrayArm([]wireArm{pair})}}
	}
	item := printer.child(inner[0], form, path+"<item>")
	if item.why != nil {
		return item
	}
	return wireResult{arms: []wireArm{arrayArm(item.arms)}}
}

func (printer *WirePrinter) wireArray(node *reflection.RunType, form WireForm, path string) wireResult {
	printer.start(node, armArray)
	if node.Child == nil {
		return failWire(NoWireNotData, path)
	}
	item := printer.child(node.Child, form, path+"[]")
	if item.why != nil {
		return item
	}
	return wireResult{arms: []wireArm{readonlyArm(arrayArm(item.arms), printer.static && node.Readonly)}}
}

// readonlyArm marks a readonly array or tuple, as the type module spells it.
func readonlyArm(arm wireArm, readonly bool) wireArm {
	if readonly {
		arm.text = "readonly " + arm.text
	}
	return arm
}

// arrayArm is `item[]`, parenthesized when the item is a union.
func arrayArm(items []wireArm) wireArm {
	return wireArm{text: suffixable(items) + "[]", class: armArray, items: items, refs: collectRefs(items)}
}

// pairArm is a static build's Map entry, `{k: K; v: V}`: scriptc's fast parser takes no tuple.
func pairArm(key, value []wireArm) wireArm {
	return wireArm{text: "{k: " + joinArms(key) + "; v: " + joinArms(value) + "}", class: armObject, pairKey: key, pairValue: value,
		refs: collectRefs(append(append([]wireArm{}, key...), value...))}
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
func (printer *WirePrinter) wireTuple(node *reflection.RunType, form WireForm, path string) wireResult {
	printer.start(node, armArray)
	var slots []tupleSlot
	hasOptional, hasRest := false, false
	for i, childRef := range node.Children {
		member := printer.ctx.ResolveRef(childRef)
		if member == nil || member.Kind != reflection.KindTupleMember || member.Child == nil {
			continue
		}
		slotPath := path + "[" + strconv.Itoa(i) + "]"
		var arms []wireArm
		if printer.ctx.ResolveRef(member.Child) == nil {
			arms = []wireArm{{text: "null", class: armPrimitive}}
		} else {
			slot := printer.child(member.Child, form, slotPath)
			if slot.why != nil {
				return slot
			}
			arms = slot.arms
		}
		if isRestTupleMember(member) {
			slots = append(slots, tupleSlot{arms: arms, rest: true})
			hasRest = true
			break
		}
		if member.Optional {
			// `null` keeps a non trailing optional slot in the JSON form.
			arms = dedupeArms(append(append([]wireArm(nil), arms...), wireArm{text: "null", class: armPrimitive}))
		}
		slots = append(slots, tupleSlot{arms: arms, optional: member.Optional})
		hasOptional = hasOptional || member.Optional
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
		return wireResult{arms: []wireArm{readonlyArm(tupleArm(texts, items), printer.static && node.Readonly)}}
	}
	if hasRest {
		var items []wireArm
		for _, slot := range slots {
			items = append(items, slot.arms...)
		}
		merged, why := printer.merge(items, path)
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

// wireParams prints route params as an object keyed by position: an optional param is an optional key, the rest one
// optional array member. scriptc's fast JSON parser takes records, never tuples. No params is the empty record.
func (printer *WirePrinter) wireParams(node *reflection.RunType, form WireForm, path string) wireResult {
	printer.start(node, armObject)
	var props []wireMember
	for i, childRef := range node.Children {
		member := printer.ctx.ResolveRef(childRef)
		if member == nil || member.Kind != reflection.KindTupleMember || member.Child == nil {
			continue
		}
		key := strconv.Itoa(i)
		arms := []wireArm{{text: "null", class: armPrimitive}}
		if printer.ctx.ResolveRef(member.Child) != nil {
			slot := printer.child(member.Child, form, path+"["+key+"]")
			if slot.why != nil {
				return slot
			}
			arms = slot.arms
		}
		rest := isRestTupleMember(member)
		if rest {
			arms = []wireArm{arrayArm(arms)}
		}
		// An absent rest key is no rest items, as a tuple that ends early.
		props = append(props, wireMember{name: key, key: quoteJS(key), optional: member.Optional || rest, arms: arms})
	}
	if len(props) == 0 {
		return wireResult{arms: []wireArm{{text: NoParamsType, class: armObject}}}
	}
	return objectWire(props, false, nil, form, path, true)
}

// NoParamsType is the empty params record, in the type modules too: scriptc's fast parser takes it, `{}` is untyped.
const NoParamsType = "{[key: string]: never}"

// wireMember is one printed object key.
type wireMember struct {
	name     string
	key      string
	optional bool
	arms     []wireArm
}

// wireObject sorts keys like the type modules; JSON keys are strings, so index signatures print as one `[key: string]`.
// Its value also admits each named member's wire, or TypeScript would refuse a member the signature does not cover.
func (printer *WirePrinter) wireObject(node *reflection.RunType, members []*reflection.RunType, form WireForm, path string) wireResult {
	printer.start(node, armObject)
	var props []wireMember
	var indexArms []wireArm
	hasIndex := false
	for _, memberRef := range members {
		member := printer.ctx.ResolveRef(memberRef)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			if (member != node && repeatsIndexSignature(node, member, printer.ctx)) || symbolKeyedIndexSignatureDrop(member, printer.ctx) || member.Child == nil {
				continue
			}
			value := printer.ctx.ResolveRef(member.Child)
			if value == nil || indexSignatureValueDrop(member, value, printer.ctx) {
				continue
			}
			valueWire := printer.child(member.Child, form, path+"[key]")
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
		value := printer.ctx.ResolveRef(member.Child)
		if value == nil || strippedPropertyDrop(value, member.Name, printer.ctx) {
			continue
		}
		valueWire := printer.child(member.Child, form, path+"."+member.Name)
		if valueWire.why != nil {
			return valueWire
		}
		props = append(props, wireMember{
			name: member.Name,
			key:  jsonObjectKeyLiteral(member.Name, member.IsSafeName),
			// A guarded member is left out when not own enumerable; an `undefined` value is left out by JSON.
			optional: member.Optional || isEnumerabilityGuarded(member) || rootNeedsDataOnlyWrap(value),
			arms:     valueWire.arms,
		})
	}
	return objectWire(props, hasIndex, indexArms, form, path, printer.static)
}

func objectWire(props []wireMember, hasIndex bool, indexArms []wireArm, form WireForm, path string, declaredOrder bool) wireResult {
	if !declaredOrder {
		sort.Slice(props, func(i, j int) bool { return props[i].name < props[j].name })
	}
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
func (printer *WirePrinter) wireUnion(node *reflection.RunType, form WireForm, path string) wireResult {
	layout := buildFlatLayout(node, printer.ctx)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return failWire(NoWireNotData, path)
	}
	payloads, why := printer.unionPayloads(layout, form, path)
	if why != nil {
		return wireResult{why: why}
	}
	if !layout.AtomicNeedsTuple {
		var arms []wireArm
		for _, payload := range payloads {
			arms = append(arms, payload.arms...)
		}
		return wireResult{arms: dedupeArms(arms)}
	}
	return printer.envelopes(payloads, form, path)
}

// indexedPayload is one union member or merged key candidate under its wire index.
type indexedPayload struct {
	index int
	arms  []wireArm
}

// unionPayloads prints each member under its index; an enveloped layout merges its object members into one arm at -1.
func (printer *WirePrinter) unionPayloads(layout FlatLayout, form WireForm, path string) ([]indexedPayload, *NoWire) {
	var payloads []indexedPayload
	for _, member := range layout.AtomicMembers {
		memberWire := printer.child(member.Ref, form, path+"|"+strconv.Itoa(member.OriginalIndex))
		if memberWire.why != nil {
			return nil, memberWire.why
		}
		payloads = append(payloads, indexedPayload{index: member.OriginalIndex, arms: memberWire.arms})
	}
	if !layout.AtomicNeedsTuple {
		for i, member := range layout.ObjectMembers {
			memberWire := printer.child(member.Ref, form, path+"|object "+strconv.Itoa(i))
			if memberWire.why != nil {
				return nil, memberWire.why
			}
			payloads = append(payloads, indexedPayload{index: -1, arms: memberWire.arms})
		}
		return payloads, nil
	}
	if len(layout.ObjectMembers) > 0 {
		merged := printer.wireMergedObject(layout, form, path+"|-1")
		if merged.why != nil {
			return nil, merged.why
		}
		payloads = append(payloads, indexedPayload{index: -1, arms: merged.arms})
	}
	return payloads, nil
}

// envelopes prints `[index, W]` per payload, or in parse form one `[number, M]` over the merged payloads.
// Static prints `{i: 'index', v: W}`: scriptc's fast parser takes records, and a discriminant only when it is a string.
func (printer *WirePrinter) envelopes(payloads []indexedPayload, form WireForm, path string) wireResult {
	var arms, all []wireArm
	for _, payload := range payloads {
		arms = append(arms, printer.envelopeArm(strconv.Itoa(payload.index), payload.arms))
		all = append(all, payload.arms...)
	}
	if form == WireExact {
		return wireResult{arms: arms}
	}
	if printer.static {
		// One tuple per index: the index alone narrows the payload, so a Date beside a string, or two object shapes, decode.
		if split, ok := printer.splitEnvelopes(payloads, path); ok {
			return wireResult{arms: split}
		}
	}
	merged, why := printer.merge(all, path)
	if why != nil {
		return wireResult{why: why}
	}
	return wireResult{arms: []wireArm{printer.envelopeArm("", merged)}}
}

// splitEnvelopes is the parse form `[index, P]` per index; false when a payload or index still holds two object shapes.
func (printer *WirePrinter) splitEnvelopes(payloads []indexedPayload, path string) ([]wireArm, bool) {
	seen := map[int]bool{}
	var arms []wireArm
	for _, payload := range payloads {
		if seen[payload.index] {
			return nil, false
		}
		seen[payload.index] = true
		merged, why := printer.merge(payload.arms, path)
		if why != nil {
			return nil, false
		}
		arms = append(arms, printer.envelopeArm(strconv.Itoa(payload.index), merged))
	}
	return arms, true
}

// envelopeArm is `[index, payload]`, static `{i: 'index'; v: payload}`; an empty index is any index.
// Its items are what a merge of two envelopes spreads.
func (printer *WirePrinter) envelopeArm(index string, payload []wireArm) wireArm {
	if printer.static {
		indexText := "string"
		if index != "" {
			indexText = quoteJS(index)
		}
		return wireArm{text: "{i: " + indexText + "; v: " + joinArms(payload) + "}", class: armObject, items: payload, envelope: true, refs: collectRefs(payload)}
	}
	if index == "" {
		index = "number"
	}
	items := append([]wireArm{{text: "number", class: armPrimitive}}, payload...)
	return wireArm{text: "[" + index + ", " + joinArms(payload) + "]", class: armArray, items: items, refs: collectRefs(payload)}
}

// candidatePayloads prints each candidate of a merged key, indexed by candidate.
func (printer *WirePrinter) candidatePayloads(mergedProp FlatMergedProp, form WireForm, path string) ([]indexedPayload, *NoWire) {
	var payloads []indexedPayload
	for i, candidate := range mergedProp.Candidates {
		if candidate.Resolved == nil {
			continue
		}
		candidatePath := path
		if mergedProp.NeedsSubWrap && len(mergedProp.Candidates) > 1 {
			candidatePath += "|" + strconv.Itoa(i)
		}
		candidateWire := printer.child(candidate.ChildRef, form, candidatePath)
		if candidateWire.why != nil {
			return nil, candidateWire.why
		}
		payloads = append(payloads, indexedPayload{index: i, arms: candidateWire.arms})
	}
	return payloads, nil
}

// wireMergedObject prints the `-1` arm: every object member's keys, required only when every member requires them.
func (printer *WirePrinter) wireMergedObject(layout FlatLayout, form WireForm, path string) wireResult {
	var props []wireMember
	for _, mergedProp := range layout.MergedProps {
		propPath := path + "." + mergedProp.Name
		payloads, why := printer.candidatePayloads(mergedProp, form, propPath)
		if why != nil {
			return wireResult{why: why}
		}
		optional := !mergedProp.Required || mergedProp.HasStrippedCandidate
		var arms []wireArm
		switch {
		case len(mergedProp.Candidates) == 1 || !mergedProp.NeedsSubWrap:
			for _, payload := range payloads {
				arms = append(arms, payload.arms...)
			}
			arms = dedupeArms(arms)
			if len(mergedProp.Candidates) == 1 {
				optional = optional || rootNeedsDataOnlyWrap(mergedProp.Candidates[0].Resolved)
			}
		default:
			// A value no candidate accepts drops the key unless the discriminant picks the candidate (F5).
			optional = optional || !mergedProp.hasDiscDispatch()
			wrapped := printer.envelopes(payloads, form, propPath)
			if wrapped.why != nil {
				return wrapped
			}
			arms = wrapped.arms
		}
		props = append(props, wireMember{
			name:     mergedProp.Name,
			key:      jsonObjectKeyLiteral(mergedProp.Name, mergedProp.IsSafeName),
			optional: optional,
			arms:     arms,
		})
	}
	return objectWire(props, false, nil, form, path, printer.static)
}

// merge is the parse form merge of one payload: all array arms fold into one array, two object shapes refuse.
func (printer *WirePrinter) merge(arms []wireArm, path string) ([]wireArm, *NoWire) {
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
	var arrays, merged []wireArm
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
				// two envelopes, or two Map entries, fold into one; any other two objects overlap
				if sameMergeKind(out[objectAt], arm) {
					merged = append(merged, arm)
					continue
				}
				return nil, overlap(path, out[objectAt].text, arm.text)
			}
			objectAt = len(out)
			out = append(out, arm)
			merged = []wireArm{arm}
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
		mergedItems, why := printer.merge(items, path+"[]")
		if why != nil {
			return nil, why
		}
		out[arrayAt] = arrayArm(mergedItems)
	}
	if len(merged) > 1 && merged[0].envelope {
		var payload []wireArm
		for _, envelope := range merged {
			payload = append(payload, envelope.items...)
		}
		mergedPayload, why := printer.merge(payload, path)
		if why != nil {
			return nil, why
		}
		out[objectAt] = printer.envelopeArm("", mergedPayload)
	}
	if len(merged) > 1 && merged[0].pairKey != nil {
		var keys, values []wireArm
		for _, pair := range merged {
			keys = append(keys, pair.pairKey...)
			values = append(values, pair.pairValue...)
		}
		mergedKeys, why := printer.merge(keys, path+"<key>")
		if why != nil {
			return nil, why
		}
		mergedValues, why := printer.merge(values, path+"<value>")
		if why != nil {
			return nil, why
		}
		out[objectAt] = pairArm(mergedKeys, mergedValues)
	}
	return out, nil
}

func sameMergeKind(first, second wireArm) bool {
	return (first.envelope && second.envelope) || (first.pairKey != nil && second.pairKey != nil)
}

func overlap(path, first, second string) *NoWire {
	return &NoWire{Reason: NoWireOverlap, Path: path + ": " + first + " and " + second}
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
	if len(arms) == 1 && !strings.HasPrefix(arms[0].text, "readonly ") {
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
func (printer *WirePrinter) Payload(node *reflection.RunType) (arms []PayloadArm, merged string, ok bool) {
	node = printer.ctx.ResolveRef(node)
	if node == nil || node.Kind != reflection.KindUnion {
		return nil, "", false
	}
	layout := buildFlatLayout(node, printer.ctx)
	if !layout.AtomicNeedsTuple {
		return nil, "", false
	}
	payloads, why := printer.unionPayloads(layout, WireParse, "")
	if why != nil {
		return nil, "", false
	}
	return printer.payloadArms(payloads)
}

// KeyPayload is Payload for a sub wrapped key of a union's merged object arm, indexed by candidate.
func (printer *WirePrinter) KeyPayload(union *reflection.RunType, key string) (arms []PayloadArm, merged string, ok bool) {
	union = printer.ctx.ResolveRef(union)
	if union == nil || union.Kind != reflection.KindUnion {
		return nil, "", false
	}
	for _, mergedProp := range buildFlatLayout(union, printer.ctx).MergedProps {
		if mergedProp.Name != key || !mergedProp.NeedsSubWrap || len(mergedProp.Candidates) < 2 {
			continue
		}
		payloads, why := printer.candidatePayloads(mergedProp, WireParse, "")
		if why != nil {
			return nil, "", false
		}
		return printer.payloadArms(payloads)
	}
	return nil, "", false
}

func (printer *WirePrinter) payloadArms(payloads []indexedPayload) ([]PayloadArm, string, bool) {
	var all []wireArm
	arrayTexts := map[string]bool{}
	for _, payload := range payloads {
		all = append(all, payload.arms...)
		for _, arm := range payload.arms {
			if arm.class == armArray || (arm.class == armOpaque && len(arm.alts) > 0) {
				arrayTexts[arm.text] = true
			}
		}
	}
	merged, why := printer.merge(all, "")
	if why != nil {
		return nil, "", false
	}
	arms := make([]PayloadArm, len(payloads))
	for i, payload := range payloads {
		class := payloadClass(payload.arms)
		arms[i] = PayloadArm{Index: payload.index, Text: joinArms(payload.arms), Class: class, Merged: class == PayloadArray && len(arrayTexts) > 1}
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

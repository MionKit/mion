package typefunctions

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// MockImpossibleIDs lists the types that surely no value can satisfy: two patterns that never meet stay unseen.
// No draw may depend on it, or seeded values move.
func MockImpossibleIDs(nodes map[string]*reflection.RunType) map[string]bool {
	types := mockTypes{resolve: func(node *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(node, nodes) }}
	return reflection.NoValueUnderRules(nodes, isOverridden, types.refuse)
}

type mockTypes struct {
	resolve func(*reflection.RunType) *reflection.RunType
}

// mockPlace is a key or index that every value has, with the type of its value.
type mockPlace struct {
	name string
	rt   *reflection.RunType
}

// mockPlacesAtMost ends the walk over the first items of a long list.
const mockPlacesAtMost = 64

func (types mockTypes) refuse(node *reflection.RunType, hasNone func(*reflection.RunType) bool) bool {
	bounds := mockBoundsOf(node)
	rules := bounds.rules
	if bounds.format == "" && len(rules.contains)+len(rules.patterns)+len(rules.names) == 0 {
		return false
	}
	if bounds.format != "" && !bounds.fitsKind(node) {
		return false
	}
	if bounds.contradict() || rules.contradict() {
		return true
	}
	items := types.itemsOf(node, bounds)
	for _, place := range items.places {
		if slices.ContainsFunc(rules.names, func(name *reflection.RunType) bool { return types.refusesName(name, place.name) }) {
			return true
		}
		for _, pattern := range rules.patterns {
			if surelyMatches(pattern.Source, place.name) && (types.takesNone(pattern.Value, hasNone) || types.neverMeet(place.rt, pattern.Value)) {
				return true
			}
		}
	}
	if bounds.needsItems() && slices.ContainsFunc(items.parts, hasNone) {
		return true
	}
	// A Set holds a value once, a Map a key.
	isUnique := bounds.unique || isSetOrMap(node)
	if isUnique && len(items.parts) > 0 && types.fewerThan(items.parts[:1], bounds.min) {
		return true
	}
	if bounds.unique && node.Kind == reflection.KindTuple && types.fewerThan(items.required(), float64(len(items.places))) {
		return true
	}
	return slices.ContainsFunc(rules.contains, func(check *reflection.ContainsCheck) bool {
		if check.Min <= 0 {
			return false
		}
		return bounds.most != "" && check.Min > bounds.max || types.takesNone(check.Child, hasNone) ||
			isUnique && types.fewerThan([]*reflection.RunType{check.Child}, check.Min) || items.takeFewer(check, types)
	})
}

// takesNone: a rule of type rt takes no value that a mock can hold.
func (types mockTypes) takesNone(rt *reflection.RunType, hasNone func(*reflection.RunType) bool) bool {
	return hasNone(rt) || reflection.MockLeavesOut(types.resolve(rt), types.resolve)
}

// mockHeld is what the values of a node hold.
type mockHeld struct {
	// parts are the type of any item, or a Map's key and value types; nil for a tuple and for declared members.
	parts  []*reflection.RunType
	places []mockPlace
	// slots are the types of a tuple's slots; hasRest: more can follow.
	slots   []mockHeldSlot
	hasRest bool
	isMap   bool
}

type mockHeldSlot struct {
	rt       *reflection.RunType
	optional bool
}

func (held mockHeld) required() []*reflection.RunType {
	required := make([]*reflection.RunType, len(held.places))
	for i, place := range held.places {
		required[i] = place.rt
	}
	return required
}

//mion:kind-subset
func (types mockTypes) itemsOf(node *reflection.RunType, bounds mockBounds) (held mockHeld) {
	switch node.Kind {
	case reflection.KindArray:
		held.parts = []*reflection.RunType{node.Child}
		for i := 0; i < int(math.Min(bounds.min, mockPlacesAtMost)); i++ {
			held.addPlace(strconv.Itoa(i), node.Child, types)
		}
	case reflection.KindTuple:
		for i, ref := range node.Children {
			member := types.resolve(ref)
			if member == nil || isRestTupleMember(member) {
				held.hasRest = true
				continue
			}
			held.slots = append(held.slots, mockHeldSlot{member.Child, member.Optional})
			if !member.Optional && !held.hasRest {
				held.addPlace(strconv.Itoa(i), member.Child, types)
			}
		}
	case reflection.KindClass:
		if isSetOrMap(node) {
			held.isMap = node.SubKind == reflection.SubKindMap
			for _, argument := range node.Arguments {
				held.parts = append(held.parts, types.resolve(argument).Child)
			}
			return held
		}
		fallthrough
	case reflection.KindObjectLiteral:
		if len(node.Children) == 1 {
			// A key that a pattern matches takes the pattern's type alone, and only a text key names every key.
			signature := types.resolve(node.Children[0])
			if signature != nil && signature.Kind == reflection.KindIndexSignature && len(bounds.rules.patterns) == 0 && types.isTextKeyed(signature) {
				held.parts = []*reflection.RunType{signature.Child}
			}
		}
		for _, ref := range node.Children {
			member := types.resolve(ref)
			if member == nil || member.Optional || reflection.MockDrops(member, types.resolve) {
				continue
			}
			if member.Kind == reflection.KindProperty || member.Kind == reflection.KindPropertySignature {
				held.addPlace(member.Name, member.Child, types)
			}
		}
	}
	return held
}

// addPlace skips a value that can be `undefined`, which stands for no key at all, or is no data, which `validate` skips.
func (held *mockHeld) addPlace(name string, rt *reflection.RunType, types mockTypes) {
	kinds, known := types.kindsOf(rt)
	if known && !slices.Contains(kinds, "undefined") && reflection.ValueNonData(types.resolve(rt), types.resolve) == reflection.Data {
		held.places = append(held.places, mockPlace{name: name, rt: rt})
	}
}

// takeFewer: fewer items than check needs can be of its type.
func (held mockHeld) takeFewer(check *reflection.ContainsCheck, types mockTypes) bool {
	switch {
	case held.isMap:
		return len(held.parts) == 2 && types.refusesPair(check, held.parts)
	case len(held.parts) > 0:
		return types.neverMeet(held.parts[0], check.Child)
	case held.hasRest || len(held.slots) == 0:
		return false
	}
	fitting := 0
	for _, slot := range held.slots {
		if !types.slotNever(slot, check.Child) {
			fitting++
		}
	}
	return float64(fitting) < check.Min
}

// refusesPair: a Map cannot hold the `[key, value]` pairs check needs, each with a key of its own.
func (types mockTypes) refusesPair(check *reflection.ContainsCheck, parts []*reflection.RunType) bool {
	pair := types.resolve(check.Child)
	if pair == nil || isOverridden(pair) {
		return false
	}
	if kinds, known := types.kindsOf(pair); known && !slices.Contains(kinds, "object") {
		return true
	}
	if pair.Kind != reflection.KindTuple {
		return false
	}
	held := types.itemsOf(pair, mockBounds{})
	if held.hasRest {
		return false
	}
	if len(held.slots) < 2 || len(held.places) > 2 {
		return true
	}
	key, value := held.slots[0], held.slots[1]
	return !key.optional && types.fewerThan([]*reflection.RunType{key.rt}, check.Min) || types.slotNever(key, parts[0]) || types.slotNever(value, parts[1])
}

func (types mockTypes) isTextKeyed(signature *reflection.RunType) bool {
	key := types.resolve(signature.Index)
	return key != nil && key.Kind == reflection.KindString && key.FormatAnnotation == nil
}

// slotNever: no value of the slot is of type rt. An optional slot also takes `undefined`, which its type leaves out.
func (types mockTypes) slotNever(slot mockHeldSlot, rt *reflection.RunType) bool {
	if !types.neverMeet(slot.rt, rt) {
		return false
	}
	kinds, _ := types.kindsOf(rt)
	return !slot.optional || !slices.Contains(kinds, "undefined")
}

func (types mockTypes) neverMeet(left, right *reflection.RunType) bool {
	some, isKnown := types.kindsOf(left)
	others, areKnown := types.kindsOf(right)
	return isKnown && areKnown && !slices.ContainsFunc(some, func(kind string) bool { return slices.Contains(others, kind) })
}

// kindsOf are the JavaScript types a value can have; false when any is possible, or not known.
//
//mion:kind-subset
func (types mockTypes) kindsOf(ref *reflection.RunType) (kinds []string, known bool) {
	node := types.resolve(ref)
	if node == nil || isOverridden(node) {
		return nil, false
	}
	switch node.Kind {
	case reflection.KindUnion:
		for _, arm := range node.Children {
			ofArm, armKnown := types.kindsOf(arm)
			if !armKnown {
				return nil, false
			}
			kinds = append(kinds, ofArm...)
		}
		return kinds, len(node.Children) > 0
	case reflection.KindEnum:
		for _, value := range node.Values {
			kinds = append(kinds, mockLiteralTypeof(&reflection.RunType{Kind: reflection.KindLiteral, Literal: value}))
		}
		return kinds, len(kinds) > 0 && !slices.Contains(kinds, "")
	case reflection.KindUndefined, reflection.KindVoid:
		return []string{"undefined"}, true
	case reflection.KindObjectLiteral:
		// `{}` takes a text too.
		return []string{"object"}, len(node.Children) > 0
	}
	kind := mockTypeof(node)
	return []string{kind}, kind != ""
}

// fewerThan: the types have fewer different values than count, together.
func (types mockTypes) fewerThan(of []*reflection.RunType, count float64) bool {
	total, counted := 0, map[string]bool{}
	for _, ref := range of {
		node := types.resolve(ref)
		if node != nil && counted[node.ID] {
			continue
		}
		values := types.valuesOf(node)
		if values < 0 {
			return false
		}
		if node.ID != "" {
			counted[node.ID] = true
		}
		total += values
	}
	return float64(total) < count
}

// valuesOf is the most different values a type can have, -1 for no known end.
//
//mion:kind-subset
func (types mockTypes) valuesOf(ref *reflection.RunType) int {
	node := types.resolve(ref)
	if node == nil || isOverridden(node) {
		return -1
	}
	switch node.Kind {
	case reflection.KindLiteral, reflection.KindNull, reflection.KindUndefined, reflection.KindVoid:
		return 1
	case reflection.KindBoolean:
		return 2
	case reflection.KindEnum:
		return len(node.Values)
	case reflection.KindUnion:
		total := 0
		for _, arm := range node.Children {
			values := types.valuesOf(arm)
			if values < 0 {
				return -1
			}
			total += values
		}
		return total
	}
	return -1
}

// refusesName: rule, a type for names, surely takes no name.
//
//mion:kind-subset
func (types mockTypes) refusesName(rule *reflection.RunType, name string) bool {
	node := types.resolve(rule)
	if node == nil || isOverridden(node) {
		return false
	}
	switch node.Kind {
	case reflection.KindNever:
		return true
	case reflection.KindLiteral:
		return node.Literal != any(name)
	case reflection.KindUnion:
		return len(node.Children) > 0 && !slices.ContainsFunc(node.Children, func(arm *reflection.RunType) bool { return !types.refusesName(arm, name) })
	case reflection.KindString:
		return node.FormatAnnotation != nil && node.FormatAnnotation.Name == "stringFormat" && refusesLength(node.FormatAnnotation.Params, name)
	}
	kind := mockTypeof(node)
	return kind != "" && kind != "string"
}

func refusesLength(params map[string]any, name string) bool {
	if !plainName.MatchString(name) {
		return false
	}
	length := float64(len(name))
	least, hasLeast := formats.ReadNumberParam(params, "minLength")
	most, hasMost := formats.ReadNumberParam(params, "maxLength")
	exact, hasExact := formats.ReadNumberParam(params, "length")
	return hasLeast && length < least || hasMost && length > most || hasExact && length != exact
}

// isOverridden: a validator of the user's own can take any value.
func isOverridden(node *reflection.RunType) bool { return len(node.Overrides) > 0 }

var (
	// plainName is counted and matched the same way by Go and JavaScript.
	plainName = regexp.MustCompile(`^[ -~]*$`)
	// plainPattern leaves out what the two read differently: `[]`, `[^]`, a set in a set, braces, rare escapes.
	plainPattern = regexp.MustCompile(`^(?:[^\\[\]{}]|\\[dw.$^|()\[\]{}*+?/\\-]|\[\^?(?:[^\\[\]^]|\\[dw.\]\\/-])+\])*$`)
)

// surelyMatches is false for a pattern that Go may read otherwise.
func surelyMatches(source, name string) bool {
	if !plainName.MatchString(source) || !plainName.MatchString(name) || !plainPattern.MatchString(source) || strings.Contains(source, "(?") {
		return false
	}
	pattern, err := regexp.Compile(source)
	return err == nil && pattern.MatchString(name)
}

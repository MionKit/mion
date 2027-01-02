package reflection

import "slices"

// HoldsMemo keeps HoldsAllOf's answers and each object's keys. Not safe for concurrent use.
type HoldsMemo struct {
	answers map[[2]*RunType]bool
	keys    map[*RunType]ObjectKeys
	nonData *valueWalk
}

// HoldsAllOf: a value of both types, written as one, keeps all it keeps written as other.
// Data neither type declares is not counted, so any holds least.
func HoldsAllOf(one, other *RunType, resolve func(*RunType) *RunType, memo *HoldsMemo) bool {
	if memo.answers == nil {
		memo.answers = map[[2]*RunType]bool{}
	}
	walk := holdsWalk{resolve: resolve, memo: memo}
	return walk.visit(one, other)
}

type holdsWalk struct {
	resolve func(*RunType) *RunType
	memo    *HoldsMemo
	// open is the pairs begun and not proven, in order: a pair reached again counts as held until its cycle ends.
	open [][2]*RunType
	// lowest is the earliest open pair the current one rests on.
	lowest int
}

func (walk *holdsWalk) visit(one, other *RunType) bool {
	one, other = walk.resolve(one), walk.resolve(other)
	if one == nil || other == nil {
		return false
	}
	if one == other || one.ID != "" && one.ID == other.ID {
		return true
	}
	pair := [2]*RunType{one, other}
	if answer, known := walk.memo.answers[pair]; known {
		return answer
	}
	if at := slices.Index(walk.open, pair); at >= 0 {
		walk.lowest = min(walk.lowest, at)
		return true
	}
	start, outer := len(walk.open), walk.lowest
	walk.open, walk.lowest = append(walk.open, pair), len(walk.open)
	holds := walk.holdsVisitor(one, other)
	if holds && walk.lowest < start {
		walk.lowest = min(walk.lowest, outer)
		return true
	}
	if holds {
		for _, proven := range walk.open[start:] {
			walk.memo.answers[proven] = true
		}
	}
	// A guess only ever says yes, so a no is final.
	walk.memo.answers[pair] = holds
	walk.open, walk.lowest = walk.open[:start], outer
	return holds
}

// holdsVisitor answers by one's kind; each case reads other through armsOf.
//
//mion:visitor TestHoldsAllOf_EveryKindHasARow
func (walk *holdsWalk) holdsVisitor(one, other *RunType) bool {
	switch one.Kind {
	case KindAny, KindUnknown, KindObject:
		return IsAnyValue(other)
	case KindString, KindNumber, KindBoolean, KindBigInt, KindNull, KindUndefined, KindVoid, KindLiteral,
		KindTemplateLiteral, KindEnum:
		return walk.armsOf(one, other, isScalar)
	case KindArray:
		return walk.armsOf(one, other, func(other *RunType) bool { return walk.listHolds(one, other) })
	case KindTuple:
		return walk.armsOf(one, other, func(other *RunType) bool { return walk.tupleHolds(one, other) })
	case KindObjectLiteral, KindClass:
		return walk.armsOf(one, other, func(other *RunType) bool { return walk.objectHolds(one, other) })
	case KindUnion:
		if IsAnyValue(other) {
			return true
		}
		arms := []*RunType{other}
		if other.Kind == KindUnion {
			arms = other.Children
		}
		return !slices.ContainsFunc(arms, func(arm *RunType) bool {
			return !slices.ContainsFunc(one.Children, func(own *RunType) bool { return walk.visit(own, arm) })
		})
	// No data of its own, or resolved before a value is written.
	case KindNever, KindSymbol, KindRegexp, KindFunction, KindPromise, KindMethod, KindMethodSignature,
		KindCallSignature, KindProperty, KindPropertySignature, KindIndexSignature, KindTupleMember, KindParameter,
		KindRest, KindEnumMember, KindIntersection, KindTypeParameter, KindInfer, KindRef:
		return false
	}
	panic("unreachable")
}

// armsOf asks holds of other, or of each arm a value of one may also fit.
func (walk *holdsWalk) armsOf(one, other *RunType, holds func(other *RunType) bool) bool {
	if IsAnyValue(other) {
		return true
	}
	if other.Kind != KindUnion {
		return holds(other)
	}
	held := false
	for _, ref := range other.Children {
		arm := walk.resolve(ref)
		if walk.visit(one, arm) {
			held = true
		} else if arm != nil && arm.Kind == one.Kind && !walk.toldApart(one, arm) {
			return false
		}
	}
	return held
}

func (walk *holdsWalk) listHolds(one, other *RunType) bool {
	if other.Kind == KindTuple {
		return !slices.ContainsFunc(other.Children, func(slot *RunType) bool { return !walk.visit(one.Child, walk.slotValue(slot)) })
	}
	return other.Kind == KindArray && walk.visit(one.Child, other.Child)
}

func (walk *holdsWalk) tupleHolds(one, other *RunType) bool {
	if other.Kind != KindArray && (other.Kind != KindTuple || len(one.Children) != len(other.Children)) {
		return false
	}
	for i, slot := range one.Children {
		against := other.Child
		if other.Kind == KindTuple {
			against = walk.slotValue(other.Children[i])
		}
		if !walk.visit(walk.slotValue(slot), against) {
			return false
		}
	}
	return true
}

func (walk *holdsWalk) slotValue(slot *RunType) *RunType {
	return walk.resolve(slot).Child
}

// objectHolds: a builtin holds another of its own by their type arguments, any other object by its keys.
func (walk *holdsWalk) objectHolds(one, other *RunType) bool {
	if other.Kind != KindObjectLiteral && other.Kind != KindClass || one.SubKind != other.SubKind ||
		len(one.Arguments) != len(other.Arguments) || walk.toldApart(one, other) {
		return false
	}
	// A plain object does not keep which class an instance is of.
	if one.Kind != KindClass && other.Kind == KindClass {
		return false
	}
	for i := range one.Arguments {
		if !walk.visit(walk.resolve(one.Arguments[i]).Child, walk.resolve(other.Arguments[i]).Child) {
			return false
		}
	}
	own, keys := walk.memo.KeysOf(one, walk.resolve), walk.memo.KeysOf(other, walk.resolve)
	for _, name := range keys.Names {
		mine := own.Of(name)
		if mine == nil || !walk.visit(mine, keys.Values[name]) {
			return false
		}
	}
	if keys.Index == nil {
		return true
	}
	for _, name := range own.Names {
		if keys.Values[name] == nil && !walk.visit(own.Values[name], keys.Index) {
			return false
		}
	}
	return own.Index == nil || walk.visit(own.Index, keys.Index)
}

// toldApart: both objects hold a literal under one key, and not the same one, so no value is of both.
func (walk *holdsWalk) toldApart(one, other *RunType) bool {
	if one.SubKind != SubKindNone || one.Kind != KindObjectLiteral && one.Kind != KindClass {
		return false
	}
	own, keys := walk.memo.KeysOf(one, walk.resolve), walk.memo.KeysOf(other, walk.resolve)
	return slices.ContainsFunc(own.Names, func(name string) bool {
		mine, theirs := own.Values[name], keys.Values[name]
		return theirs != nil && mine.Kind == KindLiteral && theirs.Kind == KindLiteral && mine.ID != theirs.ID
	})
}

// IsAnyValue: a value of rt is written whole, with no key of it declared.
func IsAnyValue(rt *RunType) bool {
	return rt.Kind == KindAny || rt.Kind == KindUnknown || rt.Kind == KindObject
}

//mion:kind-subset
func isScalar(rt *RunType) bool {
	switch rt.Kind {
	case KindString, KindNumber, KindBoolean, KindBigInt, KindNull, KindUndefined, KindVoid, KindLiteral,
		KindTemplateLiteral, KindEnum:
		return true
	}
	return false
}

// ObjectKeys is the data an object type declares, its names in declared order.
type ObjectKeys struct {
	Names  []string
	Values map[string]*RunType
	// Index is the value type of every other key, nil when none is declared.
	Index *RunType
}

// Of is the type the value of a key has, nil when the object does not declare it.
func (keys ObjectKeys) Of(name string) *RunType {
	if value := keys.Values[name]; value != nil {
		return value
	}
	return keys.Index
}

// KeysOf reads the keys the codecs write: no method, static or symbol key, and no value that is not data.
// A pattern counts as an index signature, the last one wins.
func (memo *HoldsMemo) KeysOf(rt *RunType, resolve func(*RunType) *RunType) ObjectKeys {
	if keys, known := memo.keys[rt]; known {
		return keys
	}
	if memo.keys == nil {
		memo.keys, memo.nonData = map[*RunType]ObjectKeys{}, newValueWalk(resolve)
	}
	keys := ObjectKeys{Values: map[string]*RunType{}}
	for _, ref := range rt.Children {
		member := resolve(ref)
		if member == nil || member.IsStatic || member.Child == nil || memo.nonData.settle(member.Child) != Data {
			continue
		}
		value := resolve(member.Child)
		if member.Kind == KindIndexSignature {
			keys.Index = value
		} else if value != nil && (member.Kind == KindProperty || member.Kind == KindPropertySignature) &&
			!IsUnsafePropertyName(member.Name) && !IsSymbolKeyedName(member.Name) && keys.Values[member.Name] == nil {
			keys.Names = append(keys.Names, member.Name)
			keys.Values[member.Name] = value
		}
	}
	for _, pattern := range rt.PatternProps {
		if pattern != nil && pattern.Value != nil {
			keys.Index = resolve(pattern.Value)
		}
	}
	memo.keys[rt] = keys
	return keys
}

// NarrowFirst orders items: again and again the first by compare that no item left is narrower than.
// Two that each hold all of the other tie; so does a ring of narrower ones.
func NarrowFirst[T any](items []T, compare func(one, other T) int, holds func(one, other T) bool) []T {
	left := slices.SortedFunc(slices.Values(items), compare)
	sorted := make([]T, 0, len(items))
	for len(left) > 1 {
		next := 0
		for next < len(left) && slices.ContainsFunc(left, func(other T) bool { return holds(other, left[next]) && !holds(left[next], other) }) {
			next++
		}
		next %= len(left)
		sorted = append(sorted, left[next])
		left = slices.Delete(left, next, next+1)
	}
	return append(sorted, left...)
}

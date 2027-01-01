package reflection

import "maps"

// ValueNonData is how every emitter treats a value, Data when any of it is written. A slot that cannot be skipped
// (an array, Set or tuple item, a Map key or value) passes its non-data up; an object, record or class whose every
// member is skipped for its value, or a union whose every arm is, is NonDataAllSkipped. `never` in a container stays
// data, and a cycle counts as data. DataOnly<T> keeps both kinds of value on purpose.
func ValueNonData(node *RunType, resolve func(*RunType) *RunType) NonData {
	return newValueWalk(resolve).settle(node)
}

type valueWalk struct {
	resolve func(*RunType) *RunType
	onStack map[*RunType]bool
	// done includes guess-fed verdicts, so a type many paths reach is read once per pass.
	done map[*RunType]NonData
	// guessed holds the types a cycle read as data; stale is set once one is not.
	guessed map[*RunType]bool
	stale   bool
}

func newValueWalk(resolve func(*RunType) *RunType) *valueWalk {
	return &valueWalk{resolve: resolve, onStack: map[*RunType]bool{}, done: map[*RunType]NonData{}, guessed: map[*RunType]bool{}}
}

// settle walks again while a guess was wrong. A guess can only add data, so a non-data verdict always holds.
func (walk *valueWalk) settle(node *RunType) NonData {
	for {
		walk.stale = false
		verdict := walk.value(node)
		if verdict != Data || !walk.stale {
			return verdict
		}
		maps.DeleteFunc(walk.done, func(_ *RunType, done NonData) bool { return done == Data })
	}
}

func (walk *valueWalk) deref(node *RunType) *RunType {
	if node != nil && node.Kind == KindRef && walk.resolve != nil {
		return walk.resolve(node)
	}
	return node
}

func (walk *valueWalk) value(node *RunType) NonData {
	node = walk.deref(node)
	if node == nil {
		return Data
	}
	if walk.onStack[node] {
		walk.guessed[node] = true
		return Data
	}
	if verdict, ok := walk.done[node]; ok {
		return verdict
	}
	walk.onStack[node] = true
	verdict := walk.valueNonDataVisitor(node)
	delete(walk.onStack, node)
	walk.done[node] = verdict
	walk.stale = walk.stale || (verdict != Data && walk.guessed[node])
	return verdict
}

// valueNonDataVisitor: TestValueNonData_EveryKindHasARow runs every kind through it.
//
//mion:visitor TestValueNonData_EveryKindHasARow
func (walk *valueWalk) valueNonDataVisitor(node *RunType) NonData {
	switch node.Kind {
	case KindUnion:
		return valueOfUnion(walk, node)
	case KindArray:
		return walk.slot(node.Child)
	case KindTuple:
		return valueOfTuple(walk, node)
	case KindClass:
		return valueOfClass(walk, node)
	case KindObjectLiteral:
		return valueOfObject(walk, node)
	case KindNever, KindSymbol, KindRegexp, KindLiteral, KindFunction, KindParameter, KindPromise, KindCallSignature,
		KindMethod, KindMethodSignature:
		return NonDataOf(node, walk.resolve)
	// Emitters get an intersection merged; a member or slot is read by its owner's arm; an unresolved ref is data.
	case KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindBigInt, KindNull,
		KindUndefined, KindTemplateLiteral, KindEnum, KindEnumMember, KindTypeParameter, KindInfer, KindIntersection,
		KindProperty, KindPropertySignature, KindIndexSignature, KindTupleMember, KindRest, KindRef:
		return Data
	}
	panic("unreachable")
}

// valueOfUnion: a union with every arm skipped is skipped whole, so `X | (() => void)` is one decision.
func valueOfUnion(walk *valueWalk, node *RunType) NonData {
	if len(node.Children) == 0 {
		return Data
	}
	for _, arm := range node.Children {
		if walk.value(arm) == Data {
			return Data
		}
	}
	return NonDataAllSkipped
}

func valueOfTuple(walk *valueWalk, node *RunType) NonData {
	for _, slot := range node.Children {
		if slot = walk.deref(slot); slot == nil {
			continue
		}
		if class := walk.slot(slot.Child); class != Data {
			return class
		}
	}
	return Data
}

// valueOfClass reads Map / Set items from their type arguments and a user class's members.
func valueOfClass(walk *valueWalk, node *RunType) NonData {
	if class := NonDataOf(node, walk.resolve); class != Data {
		return class
	}
	switch node.SubKind {
	case SubKindMap, SubKindSet:
		for _, argument := range node.Arguments {
			if argument = walk.deref(argument); argument == nil {
				continue
			}
			if class := walk.slot(argument.Child); class != Data {
				return class
			}
		}
		return Data
	case SubKindNone:
		return walk.members(node)
	}
	return Data
}

func valueOfObject(walk *valueWalk, node *RunType) NonData {
	if class := NonDataOf(node, walk.resolve); class != Data {
		return class
	}
	return walk.members(node)
}

// slot is a position that cannot be skipped; a `never` there is an empty collection, still data.
func (walk *valueWalk) slot(item *RunType) NonData {
	if class := walk.value(item); class != NonDataNever {
		return class
	}
	return Data
}

// members: a written `{}`, a pattern key, and a member dropped for its key or typed `never` leave the object data.
// A method is a skipped member like any other non-data value, so `{run(): void}` is all-skipped.
func (walk *valueWalk) members(node *RunType) NonData {
	if _, allSkipped := walk.skippedMembers(node); allSkipped {
		return NonDataAllSkipped
	}
	return Data
}

// skippedMembers lists the members dropped for their value, allSkipped when no member is written. An object with a
// required `never` is not skipped: it has no value, so validate and parse must refuse it.
//
//mion:kind-subset
func (walk *valueWalk) skippedMembers(node *RunType) (skipped []*RunType, allSkipped bool) {
	if len(node.PatternProps) > 0 {
		return nil, false
	}
	for _, member := range node.Children {
		if member = walk.deref(member); member == nil || member.IsStatic {
			continue
		}
		switch member.Kind {
		case KindProperty, KindPropertySignature:
			if IsSymbolKeyedName(member.Name) || IsUnsafePropertyName(member.Name) {
				continue
			}
		case KindIndexSignature:
			if NonDataOf(walk.deref(member.Index), walk.resolve) == NonDataSymbol {
				continue
			}
		case KindMethod, KindMethodSignature, KindCallSignature:
			skipped = append(skipped, member)
			continue
		default:
			continue
		}
		switch walk.value(member.Child) {
		case Data:
			return nil, false
		case NonDataNever:
			if IsNeverMember(member, walk.resolve) {
				return nil, false
			}
		default:
			skipped = append(skipped, member)
		}
	}
	return skipped, len(skipped) > 0
}

// AllSkippedParts lists why ValueNonData calls node NonDataAllSkipped: a union's arms, or the members an object,
// record or class drops for their value. Nil for any other node.
func AllSkippedParts(node *RunType, resolve func(*RunType) *RunType) []*RunType {
	walk := newValueWalk(resolve)
	node = walk.deref(node)
	if node == nil || walk.settle(node) != NonDataAllSkipped {
		return nil
	}
	if node.Kind == KindUnion {
		arms := make([]*RunType, 0, len(node.Children))
		for _, arm := range node.Children {
			arms = append(arms, walk.deref(arm))
		}
		return arms
	}
	skipped, _ := walk.skippedMembers(node)
	return skipped
}

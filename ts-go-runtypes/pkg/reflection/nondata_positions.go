package reflection

import "strconv"

// NonDataPosition is one place below a root that `DataOnly<T>` drops or turns into `never`.
type NonDataPosition struct {
	// Path spells the position from the root: `a.b[]`, `c | arm 2`, `m<value>`, `t[1]`, `[tag]` for a symbol key.
	Path string
	// Node is the non-data value, or the member whose key is dropped.
	Node *RunType
	// Class is why the value is not data; NonDataNever for a member typed `never`.
	Class NonData
	// KeyDropped marks a member dropped for its key (a symbol key, `__proto__`, a symbol index), whatever its value.
	KeyDropped bool
}

// dataOnlyDepth is DataOnly's recursion budget: a value this many levels below the root is kept as written.
const dataOnlyDepth = 8

// NonDataPositions lists every position below root that `DataOnly<T>` (packages/run-types/src/runtypes/dataOnly.ts)
// drops or turns into `never`, as its compile tests pin: a property, method, index value, union arm, array / Set
// item, Map key or value, or tuple slot holding non-data, a member typed `never`, a symbol key, a symbol index and
// `__proto__`, down to DataOnly's depth budget. A platform class (`Error`, `Blob`) counts as non-data, as NonDataOf
// says: DataOnly keeps unlisted classes by shape on purpose, but the emitters skip them. The root is not a position,
// nor statics and non-public members. A type reached twice is reported at its shallowest first path.
func NonDataPositions(root *RunType, refTable map[string]*RunType) []NonDataPosition {
	walk := &nonDataWalk{refTable: refTable, visited: map[string]int{}}
	walk.visitChildren(walk.resolve(root), "", 0)
	return walk.found
}

type nonDataWalk struct {
	refTable map[string]*RunType
	// visited holds the shallowest level each type id was walked at; a deeper visit finds nothing new.
	visited map[string]int
	found   []NonDataPosition
}

func (walk *nonDataWalk) resolve(node *RunType) *RunType {
	return ResolveRef(node, walk.refTable)
}

func (walk *nonDataWalk) report(path string, node *RunType, class NonData) {
	walk.found = append(walk.found, NonDataPosition{Path: path, Node: node, Class: class})
}

// visit checks the value at path, level steps below the root, then descends into it. A `never` value is the
// caller's to report: DataOnly drops a `never` member but leaves a `never` item as it is.
func (walk *nonDataWalk) visit(node *RunType, path string, level int) {
	node = walk.resolve(node)
	if node == nil || level >= dataOnlyDepth {
		return
	}
	if class := NonDataOf(node, walk.resolve); class != Data {
		if class != NonDataNever {
			walk.report(path, node, class)
		}
		return
	}
	walk.visitChildren(node, path, level)
}

// visitMember checks a member's value: a `never` value drops the member.
func (walk *nonDataWalk) visitMember(value *RunType, path string, level int) {
	if resolved := walk.resolve(value); resolved != nil && level < dataOnlyDepth && NonDataOf(resolved, walk.resolve) == NonDataNever {
		walk.report(path, resolved, NonDataNever)
		return
	}
	walk.visit(value, path, level)
}

// visitChildren descends into node's data positions, node itself being level steps below the root.
func (walk *nonDataWalk) visitChildren(node *RunType, path string, level int) {
	if node == nil || level >= dataOnlyDepth {
		return
	}
	if node.ID != "" {
		if seen, ok := walk.visited[node.ID]; ok && seen <= level {
			return
		}
		walk.visited[node.ID] = level
	}
	if descend, _ := nonDataPositionArm(node.Kind); descend != nil {
		descend(walk, node, path, level)
	}
}

// nonDataPositionArm returns the walk into one kind's data positions; nil marks a kind with none (a leaf, or non-data
// NonDataOf reports before descent). ok is false for a kind with no arm, which TestNonDataPositions_EveryKindHasARow catches.
func nonDataPositionArm(kind ReflectionKind) (descend func(walk *nonDataWalk, node *RunType, path string, level int), ok bool) {
	switch kind {
	case KindProperty, KindPropertySignature, KindIndexSignature, KindTupleMember, KindRest:
		return visitChildSlot, true
	case KindClass:
		return visitClass, true
	case KindObjectLiteral:
		return visitMembers, true
	case KindUnion:
		return visitUnionArms, true
	case KindIntersection:
		return visitIntersection, true
	case KindArray:
		return visitArrayItem, true
	case KindTuple:
		return visitTupleSlots, true
	case KindNever, KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindBigInt, KindNull,
		KindUndefined, KindLiteral, KindTemplateLiteral, KindEnum, KindEnumMember, KindTypeParameter, KindInfer:
		return nil, true
	case KindSymbol, KindRegexp, KindPromise, KindFunction, KindMethod, KindMethodSignature, KindCallSignature, KindParameter:
		return nil, true
	}
	return nil, false
}

func visitChildSlot(walk *nonDataWalk, node *RunType, path string, level int) {
	walk.visit(node.Child, path, level)
}

// visitUnionArms: DataOnly maps each arm at the union's own level.
func visitUnionArms(walk *nonDataWalk, node *RunType, path string, level int) {
	for i, arm := range node.Children {
		walk.visit(arm, path+" | arm "+strconv.Itoa(i+1), level)
	}
}

func visitIntersection(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, part := range node.Children {
		walk.visitChildren(walk.resolve(part), path, level)
	}
}

func visitArrayItem(walk *nonDataWalk, node *RunType, path string, level int) {
	walk.visit(node.Child, path+"[]", level+1)
}

func visitTupleSlots(walk *nonDataWalk, node *RunType, path string, level int) {
	for i, slot := range node.Children {
		if slot = walk.resolve(slot); slot != nil {
			walk.visit(slot.Child, path+"["+strconv.Itoa(i)+"]", level+1)
		}
	}
}

// visitClass reads Map / Set items from their type arguments and a user class's members; other built-ins are leaves.
func visitClass(walk *nonDataWalk, node *RunType, path string, level int) {
	switch node.SubKind {
	case SubKindMap:
		walk.visitArguments(node, path, level, "<key>", "<value>")
	case SubKindSet:
		walk.visitArguments(node, path, level, "<item>")
	case SubKindNone:
		visitMembers(walk, node, path, level)
	}
}

func (walk *nonDataWalk) visitArguments(node *RunType, path string, level int, labels ...string) {
	for i, argument := range node.Arguments {
		if argument = walk.resolve(argument); argument != nil && i < len(labels) {
			walk.visit(argument.Child, path+labels[i], level+1)
		}
	}
}

// visitMembers walks the instance's public members; statics and non-public members are not among its keys.
func visitMembers(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, member := range node.Children {
		member = walk.resolve(member)
		if member == nil || member.IsStatic || (member.Visibility != nil && *member.Visibility != VisibilityPublic) {
			continue
		}
		switch member.Kind {
		case KindMethod, KindMethodSignature:
			if level+1 < dataOnlyDepth {
				walk.report(memberPath(path, member.Name), member, NonDataFunction)
			}
		case KindIndexSignature:
			if index := walk.resolve(member.Index); index != nil && index.Kind == KindSymbol {
				walk.found = append(walk.found, NonDataPosition{Path: path + "[key: symbol]", Node: member, Class: NonDataSymbol, KeyDropped: true})
				continue
			}
			walk.visitMember(member.Child, path+"[key]", level+1)
		case KindProperty, KindPropertySignature:
			if IsSymbolKeyedName(member.Name) || member.Name == "__proto__" {
				walk.found = append(walk.found, NonDataPosition{Path: memberPath(path, member.Name), Node: member, Class: NonDataSymbol, KeyDropped: true})
				continue
			}
			walk.visitMember(member.Child, memberPath(path, member.Name), level+1)
		}
	}
}

func memberPath(path, name string) string {
	if IsSymbolKeyedName(name) {
		return path + SymbolKeyLabel(name)
	}
	if path == "" {
		return name
	}
	return path + "." + name
}

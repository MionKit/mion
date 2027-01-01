package typeprint

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// IndexSignature is one `[key: K]: V` member: its node, dereferenced key and value.
type IndexSignature struct {
	Node     *reflection.RunType
	Key      *reflection.RunType
	Value    *reflection.RunType
	Readonly bool
}

// Shape is an object's admitted members, then its index signatures, in print order.
type Shape struct {
	Members []*reflection.RunType
	Indexes []IndexSignature
	// WidenIndexes: a JSON object's string key reads every index's value, so the string index prints their union.
	WidenIndexes bool
	// fieldValues join that union once a template key widens to string: TS checks each declared field against it.
	fieldValues []*reflection.RunType
	// optionalField adds `undefined` to that union: TS checks an optional field's `T | undefined`.
	optionalField bool
}

// ShapeFunc is an output's rule admitting an object's members before any prints.
type ShapeFunc func(n *reflection.RunType) (Shape, error)

// KeyFunc spells a member's key.
type KeyFunc func(member *reflection.RunType) (string, error)

// CollectShape admits n's members: statics and the members drop names skip, and a member no printed
// form spells refuses before any member prints. guardsSpelled: the output tags or drops
// @nonEnumerable members and accessor copies.
func CollectShape(w *Walk, n *reflection.RunType, drop func(member *reflection.RunType) bool, guardsSpelled bool, key KeyFunc) (Shape, error) {
	var shape Shape
	inClass := n.Kind == reflection.KindClass
	for _, memberRef := range n.Children {
		member := w.Deref(memberRef)
		if member == nil {
			return Shape{}, Unsupported(n)
		}
		if member.IsStatic {
			// Only a declared class has statics, and the id leaves them out.
			continue
		}
		if drop != nil && drop(member) {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			indexKey := w.Deref(member.Index)
			indexValue := w.Deref(member.Child)
			if indexKey == nil || indexValue == nil {
				return Shape{}, Unsupported(n)
			}
			// Every index spells as a type; only the builders form lacks a word for some, and it escapes.
			shape.Indexes = append(shape.Indexes, IndexSignature{Node: member, Key: indexKey, Value: indexValue, Readonly: member.Readonly})
			continue
		}
		if member.NonEnumerable && !guardsSpelled {
			// The @nonEnumerable JSDoc marker folds into the id but has no printed spelling, and
			// dropping it would move the id, so the declaration refuses.
			return Shape{}, refuse("member %q is marked @nonEnumerable, which has no conversion spelling yet", member.Name)
		}
		if _, err := key(member); err != nil && member.Kind != reflection.KindCallSignature {
			return Shape{}, err
		}
		if err := admitMember(w, n, member, inClass, guardsSpelled); err != nil {
			return Shape{}, err
		}
		shape.Members = append(shape.Members, member)
	}
	return shape, nil
}

// SortMembers orders members by name: merged declarations list them in the order the compiler bound the files, which varies.
func (shape *Shape) SortMembers() {
	name := func(member *reflection.RunType) string {
		if member.Kind == reflection.KindCallSignature {
			return ""
		}
		return member.Name
	}
	sort.SliceStable(shape.Members, func(i, j int) bool { return name(shape.Members[i]) < name(shape.Members[j]) })
}

// PlainStringIndex reports a lone, writable string index and nothing else: the shape `Record<string, V>` says.
func (shape Shape) PlainStringIndex() bool {
	if len(shape.Indexes) != 1 || len(shape.Members) > 0 || shape.Indexes[0].Readonly {
		return false
	}
	return IsPlainStringKey(shape.Indexes[0].Key)
}

// IsPlainStringKey: a format or a brand on the key is part of the type, so `Record<string, V>` would lose it.
func IsPlainStringKey(key *reflection.RunType) bool {
	return key.Kind == reflection.KindString && key.FormatAnnotation == nil && len(key.TypeMeta) == 0
}

var stringKey = &reflection.RunType{Kind: reflection.KindString}

// WidenCheckedKeys prints template, format and brand keys as `string`: a JSON key is any string, validation checks it.
func (shape *Shape) WidenCheckedKeys() {
	widened := false
	for i, index := range shape.Indexes {
		if index.Key.Kind != reflection.KindTemplateLiteral && index.Key.Kind != reflection.KindString || IsPlainStringKey(index.Key) {
			continue
		}
		node := *index.Node
		node.Index = stringKey
		shape.Indexes[i].Node, shape.Indexes[i].Key = &node, stringKey
		widened = true
	}
	if !widened {
		return
	}
	shape.WidenIndexes = true
	shape.collectFieldValues()
}

// MergeRepeatedKeys prints each key once, as TypeScript refuses a repeat: `string & Brand` prints `string` too.
// It also refuses a narrower key with a wider value in one object, which only joined records have.
func (shape *Shape) MergeRepeatedKeys() {
	seen := map[reflection.ReflectionKind]bool{}
	for _, index := range shape.Indexes {
		isWider := slices.ContainsFunc(shape.Indexes, func(other IndexSignature) bool {
			rule, wide := index.Node.WrittenRule, other.Node.WrittenRule
			return other.Key.Kind == reflection.KindString && rule != nil && wide != nil && !rule.Fits[wide.At]
		})
		shape.WidenIndexes = shape.WidenIndexes || seen[index.Key.Kind] || isWider
		seen[index.Key.Kind] = true
	}
}

// WidenFieldValues joins every declared field's value into a string index's union: a wire field's value can differ
// from the index value (a Date field writes a string), and TS checks each field against the string index.
func (shape *Shape) WidenFieldValues() {
	if shape.fieldValues != nil {
		return
	}
	for _, index := range shape.Indexes {
		if index.Key.Kind == reflection.KindString {
			shape.WidenIndexes = true
			shape.collectFieldValues()
			return
		}
	}
}

func (shape *Shape) collectFieldValues() {
	for _, member := range shape.Members {
		if member.Kind == reflection.KindProperty || member.Kind == reflection.KindPropertySignature {
			shape.fieldValues = append(shape.fieldValues, member.Child)
			shape.optionalField = shape.optionalField || member.Optional || member.NonEnumerable
		}
	}
}

// MemberKey spells a member's key: an identifier or a quoted string; a symbol key refuses.
func MemberKey(member *reflection.RunType) (string, error) {
	if reflection.IsSymbolKeyedName(member.Name) {
		return "", refuse("symbol-keyed member %q is not convertible yet", member.Name)
	}
	if member.IsSafeName {
		return member.Name, nil
	}
	return schemadoc.QuoteSingle(member.Name), nil
}

// IsNonDataMember reports a member the encoders never write (IsNonDataArm).
// Private and protected fields stay: JSON.stringify writes them, though DataOnly<T>'s keyof cannot name them.
//
//mion:kind-subset
func IsNonDataMember(w *Walk, member *reflection.RunType) bool {
	switch member.Kind {
	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		return true
	}
	if reflection.IsSymbolKeyedName(member.Name) || member.Name == "__proto__" {
		return true
	}
	if member.Kind == reflection.KindIndexSignature {
		return false
	}
	return IsNonDataArm(w, w.Deref(member.Child))
}

// IsNonDataArm reports a node the encoders never write, dropped from a union: one with no data form, or one holding
// non-data deeper inside (reflection.ValueNonData).
func IsNonDataArm(w *Walk, n *reflection.RunType) bool {
	return reflection.ValueNonData(n, w.Deref) != reflection.Data
}

// ObjectText spells an object node: `Record<string, V>` for a lone plain string index, else the object literal.
func ObjectText(w *Walk, n *reflection.RunType, shapeOf ShapeFunc) (string, error) {
	shape, err := shapeOf(n)
	if err != nil {
		return "", err
	}
	switch {
	case len(shape.Indexes) > 0 && !shape.PlainStringIndex():
		// The object-literal form spells any index, and is what the builders escape embeds as its type text.
	case len(shape.Indexes) > 0 && recordAliasWouldCycle(w, shape.Indexes[0].Value, shapeOf):
		// `Record<>`'s argument resolves with the declaration, so a value reaching back is TS2456; the literal defers.
	case len(shape.Indexes) > 0:
		valueText, err := Print(w, shape.Indexes[0].Value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Record<string, %s>", valueText), nil
	}
	return objectLiteralText(w, n, shape)
}

// admitMember answers nil for a member the shape keeps, else the refusal for its kind.
//
//mion:every-kind TestAdmitMember_EveryKindHasARow
func admitMember(w *Walk, n, member *reflection.RunType, inClass, guardsSpelled bool) error {
	switch member.Kind {
	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		return nil
	case reflection.KindPropertySignature, reflection.KindProperty:
		if HasFlag(member, reflection.FlagAccessor) && !inClass && !guardsSpelled {
			// Same reason as @nonEnumerable: a copy of a class accessor folds into the id with no builder spelling.
			return refuse("member %q is a class getter or setter, which has no conversion spelling yet", member.Name)
		}
		if w.Deref(member.Child) == nil {
			return Unsupported(n)
		}
		return nil
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindInfer, reflection.KindRef:
		// CollectShape takes an index signature before it asks here.
		return refuse("object member %q (%s) is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", member.Name, schemadoc.KindLabel(member.Kind))
	}
	panic("unreachable")
}

// recordAliasWouldCycle reports whether `Record<string, V>` would make the declaration reference itself (TS2456).
// TypeScript resolves union arms and alias type arguments eagerly: `type Idx = Record<string, Idx>` is rejected.
func recordAliasWouldCycle(w *Walk, value *reflection.RunType, shapeOf ShapeFunc) bool {
	walk := &recordCycleWalk{printWalk: w, shapeOf: shapeOf}
	walk.check = reflection.CheckWalk[bool]{Resolve: w.Deref, Visitor: walk.recordAliasCycleVisitor, Known: walk.isRoot, KeepSeen: true}
	return walk.check.Visit(value)
}

// recordCycleWalk asks whether a Record value reaches the printed root through eager positions.
type recordCycleWalk struct {
	printWalk *Walk
	shapeOf   ShapeFunc
	check     reflection.CheckWalk[bool]
}

func (walk *recordCycleWalk) isRoot(node *reflection.RunType) (bool, bool) {
	return true, node.ID == walk.printWalk.RootID
}

//mion:visitor TestRecordAliasCycleVisitor_EveryKindHasARow
func (walk *recordCycleWalk) recordAliasCycleVisitor(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindUnion:
		for _, armRef := range node.Children {
			if walk.check.Visit(armRef) {
				return true
			}
		}
		return false
	case reflection.KindObjectLiteral:
		// A nested record's value is another `Record<>` type argument and stays eager; every other member defers.
		shape, err := walk.shapeOf(node)
		if err != nil || !shape.PlainStringIndex() {
			return false
		}
		return walk.check.Visit(shape.Indexes[0].Value)
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		// Every other position defers; a ref left unresolved (nil Resolve) has no shape to read.
		return false
	}
	panic("unreachable")
}

// objectLiteralText renders a shape as a TypeScript object literal.
func objectLiteralText(w *Walk, container *reflection.RunType, shape Shape) (string, error) {
	texts, err := MemberTexts(w, container, shape)
	if err != nil {
		return "", err
	}
	return "{" + strings.Join(texts, "; ") + "}", nil
}

// MemberTexts prints each member, then each index signature, for an object literal or a class body.
func MemberTexts(w *Walk, container *reflection.RunType, shape Shape) ([]string, error) {
	texts := make([]string, 0, len(shape.Members)+len(shape.Indexes))
	for i, member := range shape.Members {
		text, err := PrintMember(w, container, i, member)
		if err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	if shape.WidenIndexes && (len(shape.Indexes) > 1 || len(shape.fieldValues) > 0) {
		indexTexts, err := widenedIndexTexts(w, shape)
		if err != nil {
			return nil, err
		}
		return append(texts, indexTexts...), nil
	}
	for i, index := range shape.Indexes {
		text, err := PrintMember(w, container, len(shape.Members)+i, index.Node)
		if err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	return texts, nil
}

// widenedIndexTexts prints each key once, readonly if every one is; a string key takes every index's and field's value.
func widenedIndexTexts(w *Walk, shape Shape) ([]string, error) {
	type printedKey struct {
		text     string
		values   []string
		readonly bool
	}
	var keys []*printedKey
	var allValues []string
	addValue := func(values []string, text string) []string {
		if slices.Contains(values, text) {
			return values
		}
		return append(values, text)
	}
	var stringEntry *printedKey
	for _, index := range shape.Indexes {
		keyText, err := Print(w, index.Key)
		if err != nil {
			return nil, err
		}
		valueText, err := Print(w, index.Value)
		if err != nil {
			return nil, err
		}
		at := slices.IndexFunc(keys, func(key *printedKey) bool { return key.text == keyText })
		if at < 0 {
			at = len(keys)
			keys = append(keys, &printedKey{text: keyText, readonly: true})
		}
		key := keys[at]
		key.readonly = key.readonly && index.Readonly
		key.values = addValue(key.values, valueText)
		allValues = addValue(allValues, valueText)
		if index.Key.Kind == reflection.KindString {
			stringEntry = key
		}
	}
	for _, field := range shape.fieldValues {
		valueText, err := Print(w, field)
		if err != nil {
			return nil, err
		}
		allValues = addValue(allValues, valueText)
	}
	if shape.optionalField {
		allValues = addValue(allValues, "undefined")
	}
	if stringEntry != nil {
		stringEntry.values = allValues
	}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, fmt.Sprintf("%s[key: %s]: %s", ReadonlyPrefix(key.readonly), key.text, strings.Join(key.values, " | ")))
	}
	return out, nil
}

// IndexSignatureText prints index signature n as `[key: K]: V`, a member of the walk's container.
func IndexSignatureText(w *Walk, n *reflection.RunType, readonly bool) (string, error) {
	if w.Container() == nil {
		return "", Unsupported(n)
	}
	keyText, err := Print(w, n.Index)
	if err != nil {
		return "", err
	}
	valueText, err := Print(w, n.Child)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s[key: %s]: %s", ReadonlyPrefix(readonly), keyText, valueText), nil
}

// DataPropertyText prints property n's DataOnly<T> projection; the wire may omit a guarded member, so it is optional.
func DataPropertyText(w *Walk, n *reflection.RunType, readonly bool) (string, error) {
	if w.Container() == nil {
		return "", Unsupported(n)
	}
	key, err := MemberKey(n)
	if err != nil {
		return "", err
	}
	child := w.Deref(n.Child)
	if IsTypeless(n, child) {
		return ReadonlyPrefix(readonly) + key, nil
	}
	childText, err := Print(w, child)
	if err != nil {
		return "", err
	}
	optionalMark := ""
	if n.Optional || n.NonEnumerable {
		optionalMark = "?"
	}
	return fmt.Sprintf("%s%s%s: %s", ReadonlyPrefix(readonly), key, optionalMark, childText), nil
}

// IsTypeless: a typeless `private x;` is how a `.d.ts` hides a private member's type; the id reads it as optional `any`.
func IsTypeless(member, child *reflection.RunType) bool {
	return member.Visibility != nil && *member.Visibility == reflection.VisibilityPrivate && child.Kind == reflection.KindAny
}

// ClassDataText prints a user class instance's data projection: its admitted members, structurally.
func ClassDataText(w *Walk, n *reflection.RunType, shapeOf ShapeFunc) (string, error) {
	shape, err := shapeOf(n)
	if err != nil {
		return "", err
	}
	return objectLiteralText(w, n, shape)
}

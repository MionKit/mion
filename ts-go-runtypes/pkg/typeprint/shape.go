package typeprint

import (
	"fmt"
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

// Shape is an object's admitted members in print order: properties, method and call signatures, then
// every index signature.
type Shape struct {
	Members []*reflection.RunType
	Indexes []IndexSignature
	// WidenIndexes: a JSON object's string key reads every index's value, so the string index prints their union.
	WidenIndexes bool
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
			// A non-string key, several signatures and named members beside an index all SPELL fine
			// as a type; only the value-first builders form lacks a word for them, and it escapes.
			shape.Indexes = append(shape.Indexes, IndexSignature{Node: member, Key: indexKey, Value: indexValue, Readonly: member.Readonly})
			continue
		}
		if member.NonEnumerable && !guardsSpelled {
			// The @nonEnumerable JSDoc marker folds into the id but has no printed spelling, and
			// dropping it would move the id, so the declaration refuses.
			return Shape{}, Refuse("member %q is marked @nonEnumerable, which has no conversion spelling yet", member.Name)
		}
		if _, err := key(member); err != nil && member.Kind != reflection.KindCallSignature {
			return Shape{}, err
		}
		switch member.Kind {
		case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		case reflection.KindPropertySignature, reflection.KindProperty:
			if HasFlag(member, reflection.FlagAccessor) && !inClass && !guardsSpelled {
				// Same reason as @nonEnumerable: a copy of a class accessor folds into the id with no builder spelling.
				return Shape{}, Refuse("member %q is a class getter or setter, which has no conversion spelling yet", member.Name)
			}
			if w.Deref(member.Child) == nil {
				return Shape{}, Unsupported(n)
			}
		default:
			return Shape{}, Refuse("object member %q (%s) is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", member.Name, schemadoc.KindLabel(member.Kind))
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
	return len(shape.Indexes) == 1 && len(shape.Members) == 0 && shape.Indexes[0].Key.Kind == reflection.KindString && !shape.Indexes[0].Readonly
}

// MemberKey spells a member's key: an identifier or a quoted string; a symbol key refuses.
func MemberKey(member *reflection.RunType) (string, error) {
	if reflection.IsSymbolKeyedName(member.Name) {
		return "", Refuse("symbol-keyed member %q is not convertible yet", member.Name)
	}
	if member.IsSafeName {
		return member.Name, nil
	}
	return schemadoc.QuoteSingle(member.Name), nil
}

// IsNonDataMember reports a member DataOnly<T> drops: a method or call signature, a symbol key, a non-public member, or a
// value with no data form.
func IsNonDataMember(w *Walk, member *reflection.RunType) bool {
	switch member.Kind {
	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		return true
	}
	if reflection.IsSymbolKeyedName(member.Name) || member.Name == "__proto__" {
		return true
	}
	if member.Visibility != nil && *member.Visibility != reflection.VisibilityPublic {
		return true
	}
	if member.Kind == reflection.KindIndexSignature {
		return false
	}
	return IsNonDataArm(w, w.Deref(member.Child))
}

// IsNonDataArm reports a node with no data form, which DataOnly<T> drops from a union.
func IsNonDataArm(w *Walk, n *reflection.RunType) bool {
	return reflection.NonDataOf(n, w.Deref) != reflection.Data
}

// ObjectText spells an object node: `Record<string, V>` for a lone plain string index, else the object literal.
func ObjectText(w *Walk, n *reflection.RunType, shapeOf ShapeFunc) (string, error) {
	shape, err := shapeOf(n)
	if err != nil {
		return "", err
	}
	switch {
	case len(shape.Indexes) > 0 && !shape.PlainStringIndex():
		// The object-literal form spells a non-string key, several signatures and an index beside
		// named members alike, and is what the builders escape embeds as its type text.
	case len(shape.Indexes) > 0 && RecordAliasWouldCycle(w, shape.Indexes[0].Value, shapeOf):
		// `Record<>` is a mapped ALIAS whose argument resolves while the declaration does, so a
		// value reaching back here is TS2456; the literal spelling defers and is legal.
	case len(shape.Indexes) > 0:
		valueText, err := Print(w, shape.Indexes[0].Value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Record<string, %s>", valueText), nil
	}
	return ObjectLiteralText(w, n, shape)
}

// RecordAliasWouldCycle reports whether printing an index signature as the mapped alias
// `Record<string, V>` would make the declaration circularly reference itself (TS2456).
//
// TypeScript resolves an alias body eagerly through its own union arms and through another alias's
// type ARGUMENTS, so `type Idx = Record<string, Idx>` is rejected while every deferred position is
// fine. The index-signature literal defers like an ordinary member and is always legal, so it is
// printed whenever the alias spelling would not compile.
func RecordAliasWouldCycle(w *Walk, value *reflection.RunType, shapeOf ShapeFunc) bool {
	seen := map[string]bool{}
	var walk func(node *reflection.RunType) bool
	walk = func(node *reflection.RunType) bool {
		node = w.Deref(node)
		if node == nil {
			return false
		}
		if node.ID == w.RootID {
			return true
		}
		if seen[node.ID] {
			return false
		}
		seen[node.ID] = true
		if node.Kind == reflection.KindUnion {
			for _, armRef := range node.Children {
				if arm := w.Deref(armRef); arm != nil && walk(arm) {
					return true
				}
			}
			return false
		}
		if node.Kind != reflection.KindObjectLiteral {
			return false
		}
		// A nested record's VALUE is another `Record<>` type argument and stays eager; every other
		// object member defers.
		shape, err := shapeOf(node)
		if err != nil || !shape.PlainStringIndex() {
			return false
		}
		return walk(shape.Indexes[0].Value)
	}
	return walk(value)
}

// ObjectLiteralText renders a shape as a TypeScript object literal: its named members, then one
// `[key: K]: V` clause per index signature.
func ObjectLiteralText(w *Walk, container *reflection.RunType, shape Shape) (string, error) {
	texts, err := MemberTexts(w, container, shape)
	if err != nil {
		return "", err
	}
	return "{" + strings.Join(texts, "; ") + "}", nil
}

// MemberTexts prints each member, then each index signature, through the generator, for an object
// literal or a class body.
func MemberTexts(w *Walk, container *reflection.RunType, shape Shape) ([]string, error) {
	texts := make([]string, 0, len(shape.Members)+len(shape.Indexes))
	for i, member := range shape.Members {
		text, err := PrintMember(w, container, i, member)
		if err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	if shape.WidenIndexes && len(shape.Indexes) > 1 {
		indexTexts, err := widenedIndexTexts(w, shape.Indexes)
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

// widenedIndexTexts prints several index signatures, the string one's value the union of every index's value.
func widenedIndexTexts(w *Walk, indexes []IndexSignature) ([]string, error) {
	keyTexts := make([]string, len(indexes))
	valTexts := make([]string, len(indexes))
	seenVals := make(map[string]bool, len(indexes))
	var unionVals []string
	for i, index := range indexes {
		keyText, err := Print(w, index.Key)
		if err != nil {
			return nil, err
		}
		valueText, err := Print(w, index.Value)
		if err != nil {
			return nil, err
		}
		keyTexts[i], valTexts[i] = keyText, valueText
		if !seenVals[valueText] {
			seenVals[valueText] = true
			unionVals = append(unionVals, valueText)
		}
	}
	widened := strings.Join(unionVals, " | ")
	out := make([]string, len(indexes))
	for i, index := range indexes {
		valueText := valTexts[i]
		if index.Key.Kind == reflection.KindString {
			valueText = widened
		}
		out[i] = fmt.Sprintf("%s[key: %s]: %s", ReadonlyPrefix(index.Readonly), keyTexts[i], valueText)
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

// DataPropertyText prints property n's DataOnly<T> projection, a member of the walk's container: the
// wire may omit a guarded member, so it is optional. A typeless `private x;` prints its key alone.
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
	return ObjectLiteralText(w, n, shape)
}

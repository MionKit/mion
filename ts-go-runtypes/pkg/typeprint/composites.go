package typeprint

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// ArrayText prints `T[]`, readonly kept; the element takes parens when its text needs them.
func ArrayText(w *Walk, n *reflection.RunType) (string, error) {
	item := w.Deref(n.Child)
	itemText, err := Print(w, item)
	if err != nil {
		return "", err
	}
	return ReadonlyPrefix(n.Readonly) + WrapForSuffix(item, itemText) + "[]", nil
}

// NativeArguments derefs the KindParameter wrappers a Map / Set node carries in Arguments, in order; nil on a dangling one.
func NativeArguments(w *Walk, n *reflection.RunType) []*reflection.RunType {
	var out []*reflection.RunType
	for _, argumentRef := range n.Arguments {
		argument := w.Deref(argumentRef)
		if argument == nil {
			return nil
		}
		child := w.Deref(argument.Child)
		if child == nil {
			return nil
		}
		out = append(out, child)
	}
	return out
}

// MapEntryTexts prints a Map's key and value type arguments.
func MapEntryTexts(w *Walk, n *reflection.RunType) (string, string, error) {
	arguments := NativeArguments(w, n)
	if len(arguments) != 2 {
		return "", "", Unsupported(n)
	}
	keyText, err := Print(w, arguments[0])
	if err != nil {
		return "", "", err
	}
	valueText, err := Print(w, arguments[1])
	if err != nil {
		return "", "", err
	}
	return keyText, valueText, nil
}

// SetItemText prints a Set's item type argument, wrapped for a `[]` suffix when wrap is set.
func SetItemText(w *Walk, n *reflection.RunType, wrap bool) (string, error) {
	arguments := NativeArguments(w, n)
	if len(arguments) != 1 {
		return "", Unsupported(n)
	}
	item := w.Deref(arguments[0])
	text, err := Print(w, item)
	if err != nil || !wrap {
		return text, err
	}
	return WrapForSuffix(item, text), nil
}

// ClassText spells a class by its builtin or declared name with its type arguments.
func ClassText(w *Walk, n *reflection.RunType) (string, error) {
	name := n.TypeName
	switch {
	case n.ClassRef != nil && n.ClassRef.Builtin != "":
		name = n.ClassRef.Builtin
	case name == "" && n.ClassRef != nil:
		name = n.ClassRef.Name
	}
	if name == "" {
		return "", Unsupported(n)
	}
	return TypeArgumentsText(w, name, n)
}

// TypeArgumentsText appends n's type arguments to name: `Name<A, B>`.
func TypeArgumentsText(w *Walk, name string, n *reflection.RunType) (string, error) {
	if len(n.Arguments) == 0 {
		return name, nil
	}
	argumentTexts := make([]string, 0, len(n.Arguments))
	for _, argumentRef := range n.Arguments {
		argumentText, err := Print(w, argumentRef)
		if err != nil {
			return "", err
		}
		argumentTexts = append(argumentTexts, argumentText)
	}
	return fmt.Sprintf("%s<%s>", name, strings.Join(argumentTexts, ", ")), nil
}

// TupleText prints `[A, B?, ...C[]]` or `[A, ...B[], C]`, each member through the generator.
func TupleText(w *Walk, n *reflection.RunType, readonly bool) (string, error) {
	if !tupleSpellable(w, n) {
		return "", Unsupported(n)
	}
	parts := make([]string, 0, len(n.Children))
	for index, memberRef := range n.Children {
		text, err := PrintMember(w, n, index, w.Deref(memberRef))
		if err != nil {
			return "", err
		}
		parts = append(parts, text)
	}
	return ReadonlyPrefix(readonly) + "[" + strings.Join(parts, ", ") + "]", nil
}

// TupleMemberText prints tuple member n: optional, rest and label kept.
func TupleMemberText(w *Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", Unsupported(n)
	}
	inner := w.Deref(n.Child)
	innerText, err := Print(w, inner)
	if err != nil {
		return "", err
	}
	// Unions, metadata intersections and arrows bind looser than the `?` suffix and the rest `[]`.
	return TupleMemberSpelling(n, WrapForSuffix(inner, innerText), innerText), nil
}

// TupleMemberSpelling spells member n around its printed inner type: wrapped is the text a `?` or `[]` follows.
func TupleMemberSpelling(n *reflection.RunType, wrapped, bare string) string {
	label := n.Name
	switch isRest := HasFlag(n, "rest"); {
	case isRest && label != "":
		return fmt.Sprintf("...%s: %s[]", label, wrapped)
	case isRest:
		return fmt.Sprintf("...%s[]", wrapped)
	case n.Optional && label != "":
		return fmt.Sprintf("%s?: %s", label, wrapped)
	case n.Optional:
		return wrapped + "?"
	case label != "":
		return fmt.Sprintf("%s: %s", label, bare)
	}
	return bare
}

// UnionText prints `A | B`, arms sorted, the arms dropArm names left out; no arm left is `never`.
func UnionText(w *Walk, n *reflection.RunType, dropArm func(w *Walk, arm *reflection.RunType) bool) (string, error) {
	var parts []string
	for _, armRef := range n.Children {
		arm := w.Deref(armRef)
		if dropArm != nil && dropArm(w, arm) {
			continue
		}
		armText, err := Print(w, arm)
		if err != nil {
			return "", err
		}
		// A bare arrow arm is a parse error; a metadata intersection is fine under `|`.
		if arm != nil && arm.Kind == reflection.KindFunction && !isIdentifierText(armText) {
			armText = "(" + armText + ")"
		}
		parts = append(parts, armText)
	}
	if len(parts) == 0 {
		return "never", nil
	}
	return strings.Join(schemadoc.SortArms(parts), " | "), nil
}

// tupleSpellable is the TS tuple grammar: required, then optional, then one rest, with required items allowed after
// the rest only when no optional came before; every member labeled or none.
func tupleSpellable(w *Walk, n *reflection.RunType) bool {
	optional, rest := false, false
	labels := 0
	for _, memberRef := range n.Children {
		member := w.Deref(memberRef)
		if member == nil || w.Deref(member.Child) == nil {
			return false
		}
		if member.Name != "" {
			labels++
		}
		switch {
		case HasFlag(member, "rest"):
			if rest {
				return false
			}
			rest = true
		case member.Optional:
			if rest {
				return false
			}
			optional = true
		case optional:
			return false
		}
	}
	return labels == 0 || labels == len(n.Children)
}

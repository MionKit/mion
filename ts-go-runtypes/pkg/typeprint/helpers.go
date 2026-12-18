package typeprint

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

const declRefMark = "\x00"

// DeclRef is the placeholder printed text holds for the declaration or module under key.
func DeclRef(key string) string { return declRefMark + key + declRefMark }

// ReplaceDeclRefs spells every placeholder in text with spell.
func ReplaceDeclRefs(text string, spell func(key string) string) string {
	var out strings.Builder
	for {
		start := strings.Index(text, declRefMark)
		if start < 0 {
			out.WriteString(text)
			return out.String()
		}
		end := strings.Index(text[start+1:], declRefMark)
		if end < 0 {
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:start])
		out.WriteString(spell(text[start+1 : start+1+end]))
		text = text[start+1+end+1:]
	}
}

// DeclRefKeys lists the placeholder keys text holds, in order of first use.
func DeclRefKeys(text string) []string {
	var keys []string
	seen := map[string]bool{}
	ReplaceDeclRefs(text, func(key string) string {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
		return ""
	})
	return keys
}

// TypeModuleKey is the placeholder key a data type module gives a referenced child node.
func TypeModuleKey(typeID string) string { return "t:" + typeID }

// TypeModuleID reads a placeholder key back to its node id, false for any other key.
func TypeModuleID(key string) (string, bool) { return strings.CutPrefix(key, "t:") }

// WireModuleKey is the placeholder key a wire type module gives a referenced child node.
func WireModuleKey(typeID string) string { return "w:" + typeID }

// WireModuleID reads a wire placeholder key back to its node id, false for any other key.
func WireModuleID(key string) (string, bool) { return strings.CutPrefix(key, "w:") }

// CompactModuleKey is the placeholder key a compact wire type module gives a referenced child node.
func CompactModuleKey(typeID string) string { return "c:" + typeID }

// CompactModuleID reads a compact wire placeholder key back to its node id, false for any other key.
func CompactModuleID(key string) (string, bool) { return strings.CutPrefix(key, "c:") }

// ReferenceWorthy: atoms inline, or an aliased `string` would make every structurally-equal string a name reference.
func ReferenceWorthy(n *reflection.RunType) bool {
	switch n.Kind {
	case reflection.KindObjectLiteral, reflection.KindTuple, reflection.KindUnion,
		reflection.KindArray, reflection.KindFunction, reflection.KindTemplateLiteral,
		reflection.KindEnum, reflection.KindClass, reflection.KindPromise:
		return true
	}
	return false
}

// IsUserClass: a class declared in source, not a platform class.
func IsUserClass(n *reflection.RunType) bool {
	return n.Kind == reflection.KindClass && n.ClassRef != nil && n.ClassRef.Builtin == "" && n.ClassRef.Name != ""
}

// ModuleRef points a nested module-worthy node at its own module through key; the root prints in place.
func ModuleRef(w *Walk, n *reflection.RunType, key func(id string) string) (string, bool, error) {
	if w.Depth() > 0 && ModuleWorthy(n) {
		return DeclRef(key(n.ID)), true, nil
	}
	return "", false, nil
}

// ModuleWorthy: a node printed in its own type module, the kinds users name; platform classes and atoms inline.
func ModuleWorthy(n *reflection.RunType) bool {
	if n.Kind == reflection.KindClass {
		return IsUserClass(n)
	}
	return ReferenceWorthy(n)
}

// typeSuffixNeedsParens marks spellings binding looser than a postfix `[]` / `?`.
func typeSuffixNeedsParens(n *reflection.RunType) bool {
	if n == nil {
		return false
	}
	if n.Readonly && (n.Kind == reflection.KindArray || n.Kind == reflection.KindTuple) {
		return true
	}
	if len(n.TypeMeta) > 0 {
		return true
	}
	return n.Kind == reflection.KindUnion || n.Kind == reflection.KindFunction
}

// WrapForSuffix parenthesizes text that would misparse under a following suffix, unless it printed as a plain name.
func WrapForSuffix(n *reflection.RunType, text string) string {
	if !typeSuffixNeedsParens(n) || isIdentifierText(text) {
		return text
	}
	return "(" + text + ")"
}

// isIdentifierText reports a bare (possibly qualified) identifier spelling.
func isIdentifierText(text string) bool {
	if text == "" {
		return false
	}
	for _, char := range text {
		if !(char == '.' || char == '_' || char == '$' ||
			(char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')) {
			return false
		}
	}
	return true
}

func ReadonlyPrefix(readonly bool) string {
	if readonly {
		return "readonly "
	}
	return ""
}

// HasFlag reports whether the node carries the given free-form flag marker.
func HasFlag(n *reflection.RunType, flag string) bool {
	for _, candidate := range n.Flags {
		if candidate == flag {
			return true
		}
	}
	return false
}

// templateLiteralText reconstructs the backtick spelling from the reflected texts and spans.
func templateLiteralText(n *reflection.RunType) (string, bool) {
	payload, ok := n.Literal.(map[string]any)
	if !ok {
		return "", false
	}
	inner, ok := payload["templateLiteral"].(map[string]any)
	if !ok {
		return "", false
	}
	texts, textsOK := inner["texts"].([]any)
	placeholders, placeholdersOK := inner["placeholders"].([]any)
	if !textsOK || !placeholdersOK || len(texts) != len(placeholders)+1 {
		return "", false
	}
	var out strings.Builder
	out.WriteByte('`')
	for index, placeholder := range placeholders {
		text, textOK := texts[index].(string)
		if !textOK {
			return "", false
		}
		out.WriteString(escapeTemplateText(text))
		span, spanOK := placeholder.(map[string]any)
		if !spanOK {
			return "", false
		}
		spanText, spanTextOK := templateSpanText(span)
		if !spanTextOK {
			return "", false
		}
		out.WriteString("${" + spanText + "}")
	}
	lastText, lastOK := texts[len(texts)-1].(string)
	if !lastOK {
		return "", false
	}
	out.WriteString(escapeTemplateText(lastText))
	out.WriteByte('`')
	return out.String(), true
}

// templateSpanText spells one placeholder span (an atomic kind or a literal).
func templateSpanText(span map[string]any) (string, bool) {
	kind, ok := schemadoc.SpanKind(span["kind"])
	if !ok {
		return "", false
	}
	switch kind {
	case reflection.KindString:
		return "string", true
	case reflection.KindNumber:
		return "number", true
	case reflection.KindBigInt:
		return "bigint", true
	case reflection.KindAny:
		return "any", true
	case reflection.KindUnknown:
		return "unknown", true
	case reflection.KindLiteral:
		switch literal := span["literal"].(type) {
		case string:
			return schemadoc.QuoteSingle(literal), true
		case float64:
			return schemadoc.FormatNumberLiteral(literal)
		case bool:
			if literal {
				return "true", true
			}
			return "false", true
		}
		return "", false
	case reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return "", false
	}
	return "", false // a payload number outside the enum
}

// escapeTemplateText escapes a raw CR too: the TS scanner normalizes CR / CRLF to LF in cooked template text.
func escapeTemplateText(text string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "`", "\\`", "${", "\\${", "\r", "\\r")
	return replacer.Replace(text)
}

// TupleShape is a tuple in builder positions; Labeled only when every slot is labeled, as the TS grammar demands.
type TupleShape struct {
	Required       []*reflection.RunType
	Optional       []*reflection.RunType
	Rest           *reflection.RunType
	RequiredLabels []string
	OptionalLabels []string
	RestLabel      string
	Labeled        bool
}

// TupleMembers answers false for a layout no printer can express, such as interleaved optionals.
func TupleMembers(w *Walk, n *reflection.RunType) (*TupleShape, bool) {
	shape := &TupleShape{}
	memberCount, labelCount := 0, 0
	for _, memberRef := range n.Children {
		member := w.Deref(memberRef)
		if member == nil {
			return nil, false
		}
		inner := w.Deref(member.Child)
		if inner == nil {
			return nil, false
		}
		memberCount++
		if member.Name != "" {
			labelCount++
		}
		switch {
		case HasFlag(member, "rest"):
			if shape.Rest != nil {
				return nil, false
			}
			shape.Rest = inner
			shape.RestLabel = member.Name
		case member.Optional:
			if shape.Rest != nil {
				return nil, false
			}
			shape.Optional = append(shape.Optional, inner)
			shape.OptionalLabels = append(shape.OptionalLabels, member.Name)
		default:
			if len(shape.Optional) > 0 || shape.Rest != nil {
				return nil, false
			}
			shape.Required = append(shape.Required, inner)
			shape.RequiredLabels = append(shape.RequiredLabels, member.Name)
		}
	}
	shape.Labeled = memberCount > 0 && labelCount == memberCount
	if labelCount > 0 && labelCount != memberCount {
		// Partially labeled has no printable spelling on any target.
		return nil, false
	}
	return shape, true
}

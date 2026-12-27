package typeprint

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// LiteralText spells a literal node's value.
func LiteralText(n *reflection.RunType) (string, error) {
	text, ok := schemadoc.LiteralValueText(n)
	if !ok {
		return "", Unsupported(n)
	}
	return text, nil
}

// TemplateLiteral spells a template literal node in backticks.
func TemplateLiteral(n *reflection.RunType) (string, error) {
	text, ok := templateLiteralText(n)
	if !ok {
		return "", Unsupported(n)
	}
	return text, nil
}

// EnumValueText spells one enum member value.
func EnumValueText(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return schemadoc.QuoteSingle(typed), true
	case int64:
		return strconv.FormatInt(typed, 10), true
	case int:
		return strconv.Itoa(typed), true
	case float64:
		return schemadoc.FormatNumberLiteral(typed)
	}
	return "", false
}

// EnumValues spells an enum's data projection, the union of its member values.
func EnumValues(n *reflection.RunType) (string, error) {
	names := make([]string, 0, len(n.EnumVal))
	for name, value := range n.EnumVal {
		// No function accepts NaN, and it has no type to print.
		if reflection.IsNaN(value) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[string]bool{}
	var parts []string
	for _, name := range names {
		valueText, ok := EnumValueText(n.EnumVal[name])
		if !ok {
			return "", Unsupported(n)
		}
		if !seen[valueText] {
			seen[valueText] = true
			parts = append(parts, valueText)
		}
	}
	if len(parts) == 0 {
		return "never", nil
	}
	return strings.Join(parts, " | "), nil
}

// Package jsquote renders Go strings as JS string literals for the emitted cache modules.
// runtype/module.go keeps its own quoteJS over GoForm: the runTypes module bytes depend on that form.
// C0 controls (NUL included), DEL and U+2028 / U+2029 become `\uXXXX`, so no emitted .js carries a raw control byte or ends a line inside a literal.
package jsquote

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Single renders s as a single-quoted JS string literal; single quotes keep the escape budget small inside a serialized cache.
func Single(s string) string {
	return quote(s, '\'')
}

// Double renders s as a double-quoted JS string literal, for `new RegExp(...)` sources already dense with backslashes.
func Double(s string) string {
	return quote(s, '"')
}

// DoubleList is each text as Double writes it, for a message.
func DoubleList(texts []string) string {
	quoted := make([]string, len(texts))
	for i, text := range texts {
		quoted[i] = Double(text)
	}
	return strings.Join(quoted, ", ")
}

func quote(s string, delimiter rune) string {
	if at, escape := HalfCharacter(s); at >= 0 {
		before, after := quote(s[:at], delimiter), quote(s[at+3:], delimiter)
		return before[:len(before)-1] + escape + after[1:]
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteRune(delimiter)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == delimiter:
			b.WriteByte('\\')
			b.WriteRune(delimiter)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteRune(delimiter)
	return b.String()
}

// GoForm is strconv.Quote, for output whose bytes depend on that form, except for escapes JavaScript misreads:
// `\a` and `\U000e0067` are plain letters there, `\xed\xa0\x80` three characters.
func GoForm(s string) string {
	quoted := strconv.Quote(s)
	if len(quoted) == len(s)+2 {
		return quoted
	}
	unprintable := func(r rune) bool { return r > 0xffff && !strconv.IsPrint(r) }
	if at, _ := HalfCharacter(s); at >= 0 || strings.Contains(s, "\a") ||
		strings.Contains(quoted, `\U`) && strings.ContainsFunc(s, unprintable) {
		return Double(s)
	}
	return quoted
}

// HalfCharacter finds the first surrogate half (three bytes that are not UTF-8 in Go) and its JS escape, `\ud800`; at is -1 for none.
func HalfCharacter(s string) (at int, escape string) {
	for i := strings.IndexByte(s, 0xed); i >= 0 && i+2 < len(s); i++ {
		if s[i] == 0xed && s[i+1]&0xe0 == 0xa0 && s[i+2]&0xc0 == 0x80 {
			return i, fmt.Sprintf(`\u%04x`, 0xd000|rune(s[i+1]&0x3f)<<6|rune(s[i+2]&0x3f))
		}
	}
	return -1, ""
}

// CodePointLen counts code points, which is what the emitted length check counts (following JSON Schema, so '💩💩' is 2).
// Neither Go's len() (bytes) nor JS `String.length` (UTF-16 units) matches it, and either would report an
// astral sample as out of bounds while it validates fine at run time.
func CodePointLen(s string) int {
	count := utf8.RuneCountInString(s)
	// Half a surrogate pair is one character in JavaScript, three broken bytes here.
	for at, _ := HalfCharacter(s); at >= 0; at, _ = HalfCharacter(s) {
		count -= 2
		s = s[at+3:]
	}
	return count
}

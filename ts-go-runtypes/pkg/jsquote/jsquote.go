// Package jsquote renders Go strings as JS string literals for the emitted cache modules.
// runtype/module.go keeps its own quoteJS over GoForm on purpose: the runTypes module bytes depend on that form.
// C0 controls (NUL included), DEL and U+2028 / U+2029 become `\uXXXX`, so no emitted .js carries a raw control byte or ends a line inside a literal.
package jsquote

import (
	"fmt"
	"strconv"
	"strings"
)

// Single renders s as a single-quoted JS string literal; single quotes keep the escape budget small inside a serialized cache.
func Single(s string) string {
	return quote(s, '\'')
}

// Double renders s as a double-quoted JS string literal, for `new RegExp(...)` sources already dense with backslashes.
func Double(s string) string {
	return quote(s, '"')
}

func quote(s string, delimiter rune) string {
	if at, unit := halfCharacter(s); at >= 0 {
		before, after := quote(s[:at], delimiter), quote(s[at+3:], delimiter)
		return before[:len(before)-1] + fmt.Sprintf(`\u%04x`, unit) + after[1:]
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

// GoForm renders s as strconv.Quote does, for output whose bytes depend on that form, unless JavaScript would read another
// text: `\a` and `\U000e0067` are plain letters there, and `\xed\xa0\x80` three characters. Such a text takes Double's form.
func GoForm(s string) string {
	quoted := strconv.Quote(s)
	if len(quoted) == len(s)+2 {
		return quoted
	}
	unprintable := func(r rune) bool { return r > 0xffff && !strconv.IsPrint(r) }
	if at, _ := halfCharacter(s); at >= 0 || strings.Contains(s, "\a") ||
		strings.Contains(quoted, `\U`) && strings.ContainsFunc(s, unprintable) {
		return Double(s)
	}
	return quoted
}

// halfCharacter finds the first half of a surrogate pair, `'\ud800'`, which Go holds as three bytes that are not UTF-8.
func halfCharacter(s string) (at int, unit rune) {
	for i := strings.IndexByte(s, 0xed); i >= 0 && i+2 < len(s); i++ {
		if s[i] == 0xed && s[i+1]&0xe0 == 0xa0 && s[i+2]&0xc0 == 0x80 {
			return i, 0xd000 | rune(s[i+1]&0x3f)<<6 | rune(s[i+2]&0x3f)
		}
	}
	return -1, 0
}

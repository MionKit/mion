package jsquote

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Go holds `'\ud800'` and `'\udfff'`, half a character each, as these bytes.
const halfHigh, halfLow = "\xed\xa0\x80", "\xed\xbf\xbf"

// Every emitted string literal in the cache modules goes through Single or
// Double, so the pair is the one place a type-derived name or literal could
// break out of its quotes. The table pins the characters that matter: the
// quote each form uses, the backslash, the line terminators (JS treats U+2028
// and U+2029 as line terminators too), the C0 controls (NUL included, so a
// committed .js never carries a raw control byte), DEL, and astral characters,
// which pass through untouched.
func TestSingle(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "''"},
		{"plain", "'plain'"},
		{"it's", "'it\\'s'"},
		{"say \"hi\"", "'say \"hi\"'"},
		{"back\\slash", "'back\\\\slash'"},
		{"ends with \\", "'ends with \\\\'"},
		{"line\nbreak", "'line\\nbreak'"},
		{"cr\rlf", "'cr\\rlf'"},
		{"tab\there", "'tab\\there'"},
		{"nul\x00byte", "'nul\\u0000byte'"},
		{"bell\x07", "'bell\\u0007'"},
		{"del\x7f", "'del\\u007f'"},
		{"ls\u2028ps\u2029", "'ls\\u2028ps\\u2029'"},
		{"caf\u00e9 \u4e2d \U0001F600", "'caf\u00e9 \u4e2d \U0001F600'"},
		{halfHigh, "'\\ud800'"},
		{"a" + halfLow + "b" + halfHigh, "'a\\udfffb\\ud800'"},
		{halfHigh + halfLow, "'\\ud800\\udfff'"},
		{"\xed\xa0", "'\uFFFD\uFFFD'"},
		{"\xed\x9f\xbf\xff\uFFFD", "'\uD7FF\uFFFD\uFFFD'"},
		{"\xa0\x80" + halfHigh + "\x80", "'\uFFFD\uFFFD\\ud800\uFFFD'"},
	}
	for _, c := range cases {
		if got := Single(c.in); got != c.want {
			t.Errorf("Single(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestDouble(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "\"\""},
		{"say \"hi\"", "\"say \\\"hi\\\"\""},
		{"it's", "\"it's\""},
		{"^\\d+$", "\"^\\\\d+$\""},
		{"line\nbreak", "\"line\\nbreak\""},
		{"nul\x00byte", "\"nul\\u0000byte\""},
		{"ls\u2028ps\u2029", "\"ls\\u2028ps\\u2029\""},
	}
	for _, c := range cases {
		if got := Double(c.in); got != c.want {
			t.Errorf("Double(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// The output never carries a raw line terminator or control byte: that is the
// property the generated-code corpus scan asserts over whole emitted modules.
func TestNoRawControlOrTerminator(t *testing.T) {
	var raw strings.Builder
	for r := rune(0); r < 0x20; r++ {
		raw.WriteRune(r)
	}
	raw.WriteRune(0x7f)
	raw.WriteString("\u2028\u2029'\"\\")
	for _, quoted := range []string{Single(raw.String()), Double(raw.String())} {
		for _, r := range quoted {
			if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 {
				t.Fatalf("quoted output carries raw %U: %s", r, quoted)
			}
		}
	}
}

// GoForm differs from strconv.Quote only where JavaScript would read another text.
func TestGoForm(t *testing.T) {
	for _, row := range []struct{ in, want string }{
		{"\a", `"\u0007"`},
		{"\U000E0067", "\"\U000E0067\""},
		{"\U0010FFFF", "\"\U0010FFFF\""},
		{halfHigh, `"\ud800"`},
		{"it's \"\a\\a\n" + halfLow, `"it's \"\u0007\\a\n\udfff"`},
	} {
		if got := GoForm(row.in); got != row.want {
			t.Errorf("GoForm(%q) = %s, want %s", row.in, got, row.want)
		}
	}
	for char := rune(0); char <= utf8.MaxRune; char++ {
		if !utf8.ValidRune(char) || char == '\a' || char > 0xffff && !strconv.IsPrint(char) {
			continue
		}
		for _, value := range []string{string(char), `x"\a` + string(char) + `'é`} {
			if got := GoForm(value); got != strconv.Quote(value) {
				t.Fatalf("GoForm(%q) = %s, want strconv's form", value, got)
			}
		}
	}
	for _, value := range []string{"", "\xff", "\xed\xa0", "\uFFFD", "\xed\x9f\xbf"} {
		if got := GoForm(value); got != strconv.Quote(value) {
			t.Errorf("GoForm(%q) = %s, want strconv's form", value, got)
		}
	}
}

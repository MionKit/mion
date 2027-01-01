package jsquote

import "testing"

func TestCodePointLen(t *testing.T) {
	for text, want := range map[string]int{"": 0, "a💩": 2, "\xed\xa0\x80": 1, "a\xed\xa0\x80b\xed\xbf\xbf": 4} {
		if got := CodePointLen(text); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}

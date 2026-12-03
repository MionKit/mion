package purefunctions

import (
	"regexp"
	"testing"
)

// TestRuntimeGlobalDeclarations: a body that tests `typeof Bun` / `typeof Deno` gets one declaration each, typed
// without an untyped word, since a static module holds no `any` or `unknown`.
func TestRuntimeGlobalDeclarations(t *testing.T) {
	got := runtimeGlobalDeclarations("if (typeof Bun !== 'undefined' && typeof Bun === 'object' || typeof Deno !== 'undefined') {}")
	want := "declare const Bun: object | undefined;\ndeclare const Deno: object | undefined;\n"
	if got != want {
		t.Errorf("declarations = %q, want %q", got, want)
	}
	if regexp.MustCompile(`\b(any|unknown)\b`).MatchString(got) {
		t.Errorf("a declaration holds an untyped word: %q", got)
	}
	if runtimeGlobalDeclarations("return typeof x === 'string';") != "" {
		t.Error("a body testing no runtime global gets no declaration")
	}
}

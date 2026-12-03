package purefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"regexp"
	"strings"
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

// TestStaticBuiltins_EveryBuiltinHasARow: every pure function run-types registers has a static row, a typed body or
// the reason it has none; a typed body names no untyped word and calls only built ins, by their static binding.
func TestStaticBuiltins_EveryBuiltinHasARow(t *testing.T) {
	untypedWord := regexp.MustCompile(`\b(any|unknown)\b`)
	quoted := regexp.MustCompile(`'[^'\n]*'`)
	binding := regexp.MustCompile(`__rt_pf\$[\w$-]+`)
	bindings := map[string]bool{}
	for _, id := range purefnids.All() {
		bindings[StaticPureFnBinding(id)] = true
	}
	typed := 0
	for _, id := range purefnids.All() {
		body, ok := purefnids.Static(id)
		switch {
		case !ok:
			t.Errorf("%s (%s) has no static row", purefnids.NameOf(id), id)
		case body.Untyped != "":
			if body.Code != "" || body.Type != "" {
				t.Errorf("%s is refused yet has a body", purefnids.NameOf(id))
			}
		case body.Code == "" || body.Type == "":
			t.Errorf("%s has neither a typed body nor a reason", purefnids.NameOf(id))
		default:
			typed++
			if match := untypedWord.FindString(quoted.ReplaceAllString(body.Code+body.Type, "''")); match != "" {
				t.Errorf("%s's typed body names `%s`", purefnids.NameOf(id), match)
			}
			for _, call := range binding.FindAllString(body.Code, -1) {
				if !bindings[call] {
					t.Errorf("%s calls %s, no built in's static binding", purefnids.NameOf(id), call)
				}
			}
		}
	}
	if typed == 0 {
		t.Error("no built in has a typed body")
	}
}

// staticOf extracts the fixture and returns the static entry of the registration bound to name.
func staticOf(t *testing.T, name string, sources map[string]string) Entry {
	t.Helper()
	entries, _ := extractFromOverlay(t, sources)
	for _, entry := range entries {
		if entry.BindingName == name {
			return entry
		}
	}
	t.Fatalf("no registration bound to %q; entries=%+v", name, entries)
	return Entry{}
}

// TestStaticUserPureFn: a fully annotated user pure function keeps its types and calls a dependency by its static
// binding; one with an untyped word, a missing annotation or a type outside the allowed set is refused, saying why.
func TestStaticUserPureFn(t *testing.T) {
	dep := "import {registerPureFn} from '@mionjs/run-types/runtime';\n" +
		"export const slugify = registerPureFn((s: string): string => s.toLowerCase());\n"
	typed := staticOf(t, "titleOf", map[string]string{"dep.ts": dep, "a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import {slugify} from './dep';
export const titleOf = registerPureFnFactory(function (utl) {
  return function _f(s: string, max: number): string {
    return utl.getPureFn(slugify)(s).slice(0, max);
  };
});`})
	module := staticEntry(typed)
	if module.StaticRefusal != nil {
		t.Fatalf("an annotated pure function is typed, got %+v", module.StaticRefusal)
	}
	if !strings.Contains(module.ArgsText, "(s: string, max: number): string") ||
		!strings.Contains(module.ArgsText, ": (s: string, max: number) => string = (function () {") {
		t.Errorf("the static module keeps the source types:\n%s", module.ArgsText)
	}
	if len(typed.PureFnDependencies) != 1 || !strings.Contains(module.ArgsText, StaticPureFnBinding(typed.PureFnDependencies[0])+"(s)") {
		t.Errorf("the dependency is called by its static binding:\n%s", module.ArgsText)
	}
	if strings.Contains(module.ArgsText, "utl") {
		t.Errorf("no registry read:\n%s", module.ArgsText)
	}
	for name, tc := range map[string]struct{ fn, reason string }{
		"an any parameter":    {"function _f(s: any): string {return String(s);}", "it uses `any`"},
		"an unknown result":   {"function _f(s: string): unknown {return s;}", "it uses `unknown`"},
		"a missing parameter": {"function _f(s): string {return String(s);}", "parameter `s` has no type"},
		"a missing result":    {"function _f(s: string) {return s;}", "its result has no type"},
		"a user type":         {"function _f(s: Slug): string {return s.value;}", "it names the type `Slug`"},
		"an as cast":          {"function _f(s: string): number {return s.codePointAt(0) as number;}", "it casts with `as`"},
		"an angle cast":       {"function _f(s: string): number {return <number>s.codePointAt(0);}", "it casts with `as`"},
	} {
		t.Run(name, func(t *testing.T) {
			entry := staticOf(t, "bad", map[string]string{"a.ts": "import {registerPureFnFactory} from '@mionjs/run-types/runtime';\n" +
				"interface Slug {value: string}\nexport const bad = registerPureFnFactory(function () {return " + tc.fn + "});\n"})
			refusal := staticEntry(entry).StaticRefusal
			if refusal == nil || refusal.Code != diagnostics.CodePurefnStaticUntyped || len(refusal.Args) != 2 || refusal.Args[1] != tc.reason {
				t.Fatalf("want %s saying %q, got %+v", diagnostics.CodePurefnStaticUntyped, tc.reason, refusal)
			}
		})
	}
}

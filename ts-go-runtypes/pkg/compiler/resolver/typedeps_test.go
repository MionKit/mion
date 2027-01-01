// TypeDeps: the per-file set of source files that DECLARE the types a call
// site reflects. A
// host declares these to its bundler so editing a type in ANOTHER file re-runs
// the file that reflects it, which no bundler can work out on its own (the
// import is erased, or never existed).
package resolver_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// transformDeps runs OpTransform for one file and returns its reported
// TypeDeps, reduced to basenames so assertions do not carry the temp dir.
func transformDeps(t *testing.T, session *resolver.Session, file string) []string {
	t.Helper()
	response := session.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{file}})
	if response.Error != "" {
		t.Fatalf("transform %s: %s", file, response.Error)
	}
	result, ok := response.Transformed[file]
	if !ok {
		t.Fatalf("transform %s: no TransformResult", file)
	}
	out := make([]string, 0, len(result.TypeDeps))
	for _, dep := range result.TypeDeps {
		out = append(out, filepath.Base(dep))
	}
	return out
}

func hasDep(deps []string, want string) bool {
	for _, dep := range deps {
		if dep == want {
			return true
		}
	}
	return false
}

func assertDep(t *testing.T, deps []string, want string) {
	t.Helper()
	if !hasDep(deps, want) {
		t.Fatalf("expected %q among the reported type deps, got %v", want, deps)
	}
}

func assertNoDep(t *testing.T, deps []string, unwanted string) {
	t.Helper()
	if hasDep(deps, unwanted) {
		t.Fatalf("did not expect %q among the reported type deps, got %v", unwanted, deps)
	}
}

// TestTypeDeps_ReportsDeclaringFile is the base case: the reflected type lives
// in another module, so that module must be reported. An unrelated file — one
// the program contains but this site's type never touches — must NOT be, or the
// mechanism is just the coarse stamp with extra steps.
func TestTypeDeps_ReportsDeclaringFile(t *testing.T) {
	session := setupInline(t, map[string]string{
		"models.ts":    `export interface Signup { email: string; age: number }`,
		"unrelated.ts": `export interface Unrelated { nothing: boolean }`,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Signup} from './models.ts';
export const id = getRunTypeId<Signup>();
`,
	})
	deps := transformDeps(t, session, "uses.ts")
	assertDep(t, deps, "models.ts")
	assertNoDep(t, deps, "unrelated.ts")
}

// `Mine<Id>` is read as `Id`, and an edit to `Mine` can change that.
func TestTypeDeps_MappedTypeReadAsItsSource(t *testing.T) {
	for shape, call := range map[string]string{
		"static": "export const id = getRunTypeId<Mine<Id>>();\n",
		"value":  "declare const value: Mine<Id>;\nexport const id = getRunTypeId(value);\n",
	} {
		session := setupInline(t, map[string]string{
			"mine.ts": "export type Mine<T> = {[K in keyof T]: T[K]};\n",
			"id.ts":   "export type Id = string & {readonly __brand: 'Id'};\n",
			"uses.ts": "import {getRunTypeId} from '@mionjs/run-types';\nimport type {Id} from './id.ts';\n" +
				"import type {Mine} from './mine.ts';\n" + call,
		})
		deps := transformDeps(t, session, "uses.ts")
		if !hasDep(deps, "mine.ts") || !hasDep(deps, "id.ts") {
			t.Errorf("%s: want mine.ts and id.ts among %v", shape, deps)
		}
	}
}

// TestTypeDeps_AmbientDeclaration covers the case the Next adapter's invariant 7
// was proven on: a type declared in a .d.ts and never imported. There is
// genuinely no import edge for a bundler to follow, so if the walk does not
// report the file, nothing ever will.
func TestTypeDeps_AmbientDeclaration(t *testing.T) {
	session := setupInline(t, map[string]string{
		"ambient.d.ts": `declare interface AmbientUser { id: number; nickname: string }`,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<AmbientUser>();
`,
	})
	deps := transformDeps(t, session, "uses.ts")
	assertDep(t, deps, "ambient.d.ts")
}

// TestTypeDeps_WarmCacheStillReports is the memoization trap, and the reason
// recording is keyed by wire id rather than hung off the type walk. assignID
// short-circuits on a warm pointer/structural cache, so the SECOND transform of
// a file walks nothing — and a collector attached to the walk would report an
// empty set there. Empty means "unknown" to every host, which degrades it to
// coarse invalidation on exactly the incremental-update path this exists for.
func TestTypeDeps_WarmCacheStillReports(t *testing.T) {
	session := setupInline(t, map[string]string{
		"models.ts": `export interface Signup { email: string; age: number }`,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Signup} from './models.ts';
export const id = getRunTypeId<Signup>();
`,
	})
	first := transformDeps(t, session, "uses.ts")
	assertDep(t, first, "models.ts")

	second := transformDeps(t, session, "uses.ts")
	assertDep(t, second, "models.ts")
	if strings.Join(first, ",") != strings.Join(second, ",") {
		t.Fatalf("a warm transform reported different deps:\n cold: %v\n warm: %v", first, second)
	}
}

// TestTypeDeps_SharedIDAcrossFiles pins the structural-cache path. Two files
// declaring the SAME shape collapse to one wire id, and only the first is
// projected — so the second file's declaration is never walked. Editing either
// one changes the demanded id, so both must be reported, which is why
// recordDeclFiles unions on a structural hit instead of recording once.
func TestTypeDeps_SharedIDAcrossFiles(t *testing.T) {
	session := setupInline(t, map[string]string{
		"a.ts": `export interface ShapeA { same: string }`,
		"b.ts": `export interface ShapeB { same: string }`,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {ShapeA} from './a.ts';
import type {ShapeB} from './b.ts';
export const first = getRunTypeId<ShapeA>();
export const second = getRunTypeId<ShapeB>();
`,
	})
	deps := transformDeps(t, session, "uses.ts")
	assertDep(t, deps, "a.ts")
	assertDep(t, deps, "b.ts")
}

// TestTypeDeps_NestedTypeFile pins transitivity: the site names one type, but
// the file that declares a MEMBER's type is just as much a dependency — editing
// it changes the outer type's shape and therefore the injected fn.
func TestTypeDeps_NestedTypeFile(t *testing.T) {
	session := setupInline(t, map[string]string{
		"inner.ts": `export interface Address { street: string; zip: string }`,
		"outer.ts": `import type {Address} from './inner.ts';
export interface Customer { name: string; address: Address }
`,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Customer} from './outer.ts';
export const id = getRunTypeId<Customer>();
`,
	})
	deps := transformDeps(t, session, "uses.ts")
	assertDep(t, deps, "outer.ts")
	assertDep(t, deps, "inner.ts")
}

// TestTypeDeps_FormEquivalence requires equal ids and dependencies for both marker forms (AGENTS.md).
func TestTypeDeps_FormEquivalence(t *testing.T) {
	const models = `export interface Signup { email: string; age: number }`

	staticSession := setupInline(t, map[string]string{
		"models.ts": models,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Signup} from './models.ts';
export const id = getRunTypeId<Signup>();
`,
	})
	staticDeps := transformDeps(t, staticSession, "uses.ts")
	assertDep(t, staticDeps, "models.ts")

	reflectionSession := setupInline(t, map[string]string{
		"models.ts": models,
		"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Signup} from './models.ts';
const value: Signup = {email: 'a@b.c', age: 30};
export const id = getRunTypeId(value);
`,
	})
	reflectionDeps := transformDeps(t, reflectionSession, "uses.ts")
	assertDep(t, reflectionDeps, "models.ts")

	staticID := siteTypeID(t, staticSession, "uses.ts")
	reflectionID := siteTypeID(t, reflectionSession, "uses.ts")
	if staticID != reflectionID {
		t.Fatalf("the two getRunTypeId call shapes resolved to different ids: static %q vs reflection %q", staticID, reflectionID)
	}
}

// editProject swaps the whole program and scans uses.ts, as the vite plugin does for one edit.
func editProject(t *testing.T, session *resolver.Session, sources map[string]string) {
	t.Helper()
	keepProjectUpload(t, session, false, sources)
	if response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"uses.ts"}, IncludeEntryModules: true}); response.Error != "" {
		t.Fatalf("scanFiles: %s", response.Error)
	}
}

func markerCalls(typeText string) map[string]string {
	return map[string]string{
		"static": "export const id = getRunTypeId<" + typeText + ">();\n",
		"value":  "declare const value: " + typeText + ";\nexport const id = getRunTypeId(value);\n",
	}
}

// The types are known after the first scan, so an edit reads only the outermost one again: its list must stay complete.
func TestTypeDeps_StayCompleteAfterAnEdit(t *testing.T) {
	for _, testCase := range []struct {
		typeText string
		want     []string
	}{
		{"{size: Size}", []string{"size.ts"}},
		{"Holder", []string{"middle.ts", "size.ts"}},
		{"Outer", []string{"middle.ts", "size.ts"}},
		{"{a: {b: Size}}", []string{"size.ts"}},
		{"{u: Size | string}", []string{"size.ts"}},
		{"Size | null", []string{"size.ts"}},
		{"Size[]", []string{"size.ts"}},
		{"[Size, number]", []string{"size.ts"}},
		{"Map<string, Size>", []string{"size.ts"}},
		{"Record<string, Size>", []string{"size.ts"}},
		{"Box<Size>", []string{"middle.ts", "size.ts"}},
		{"{b: Box<Size>}", []string{"middle.ts", "size.ts"}},
		{"Child", []string{"middle.ts", "size.ts"}},
		{"{c: Child}", []string{"middle.ts", "size.ts"}},
		{"{p: Partial<Size>}", []string{"size.ts"}},
		{"{m: Mine<Id>}", []string{"middle.ts", "size.ts"}},
		{"{n: Node}", []string{"middle.ts", "size.ts"}},
		{"{k: Level}", []string{"size.ts"}},
		{"Related", []string{"relay.ts", "related.ts", "size.ts"}},
		{"{r: Related}", []string{"relay.ts", "related.ts", "size.ts"}},
		{"Worker", []string{"relay.ts", "related.ts"}},
		{"Names<Size>", []string{"related.ts", "size.ts"}},
		{"{n: Names<{deep: Relay}>}", []string{"relay.ts", "related.ts", "size.ts"}},
		{"Growing<string>", []string{"related.ts"}},
		{"{el: HTMLElement; link: URL; list: Map<string, URL>}", nil},
	} {
		for shape, call := range markerCalls(testCase.typeText) {
			project := map[string]string{
				"other.ts": "export const x = 1;\n",
				"size.ts": "export interface Size {n: number}\nexport enum Level {A = 1, B = 2}\n" +
					"export type Id = string & {readonly __brand: 'Id'};\n",
				"middle.ts": `import type {Size} from './size.ts';
export interface Box<T> {v: T}
export type Holder = {size: Size};
export interface Middle {s: Size}
export interface Outer {m: Middle}
export interface Child extends Size {c: 1}
export interface Node {next?: Node; size: Size}
export type Mine<T> = {[K in keyof T]: T[K]};
`,
				"relay.ts": "import type {Size} from './size.ts';\nexport interface Relay extends Size {}\n",
				// Types no member names: a base without members, `implements`, a type argument read through `keyof` or not at all.
				"related.ts": `import type {Relay} from './relay.ts';
export interface Related extends Relay {own: 1}
export declare class Worker implements Relay {n: number}
export type Names<T> = {names: keyof T};
type Unread<T> = {plain: 1};
export interface Growing<T> {again: Unread<Growing<T[]>>}
`,
				"uses.ts": `import {getRunTypeId} from '@mionjs/run-types';
import type {Id, Level, Size} from './size.ts';
import type {Relay} from './relay.ts';
import type {Growing, Names, Related, Worker} from './related.ts';
import type {Box, Child, Holder, Mine, Node, Outer} from './middle.ts';
` + call,
			}
			session := setupInline(t, project)
			built := transformDeps(t, session, "uses.ts")
			project["other.ts"] = "export const x = 2;\n"
			editProject(t, session, project)
			edited := transformDeps(t, session, "uses.ts")
			for _, want := range testCase.want {
				if !hasDep(built, want) || !hasDep(edited, want) {
					t.Errorf("%s (%s): want %s, built %v, after an edit %v", testCase.typeText, shape, want, built, edited)
				}
			}
			// The lib files too: a list that grew with the DOM would flood the watcher.
			if !slices.Equal(built, edited) || len(built) > 20 {
				t.Errorf("%s (%s): want one short list, built %v, after an edit %v", testCase.typeText, shape, built, edited)
			}
		}
	}
}

// The second shape is known from the first build on, without any edit.
func TestTypeDeps_NestedSharedShapeAcrossFiles(t *testing.T) {
	for shape, call := range markerCalls("{s: ShapeB}") {
		session := setupInline(t, map[string]string{
			"a.ts":     "export interface ShapeA {same: string}\n",
			"b.ts":     "export interface ShapeB {same: string}\n",
			"first.ts": "import {getRunTypeId} from '@mionjs/run-types';\nimport type {ShapeA} from './a.ts';\nexport const id = getRunTypeId<{s: ShapeA}>();\n",
			"uses.ts":  "import {getRunTypeId} from '@mionjs/run-types';\nimport type {ShapeB} from './b.ts';\n" + call,
		})
		assertDep(t, transformDeps(t, session, "first.ts"), "a.ts")
		if deps := transformDeps(t, session, "uses.ts"); !hasDep(deps, "b.ts") {
			t.Errorf("%s: want b.ts among %v", shape, deps)
		}
	}
}

// A file that left the chain must not keep triggering rebuilds.
func TestTypeDeps_ForgetAFileThatLeftTheChain(t *testing.T) {
	for shape, call := range markerCalls("{size: Size}") {
		assertForgetsFiles(t, shape, call)
	}
}

func assertForgetsFiles(t *testing.T, shape, call string) {
	t.Helper()
	uses := func(imports string) string {
		return "import {getRunTypeId} from '@mionjs/run-types';\n" + imports + call
	}
	before := map[string]string{
		"size.ts": "export interface Size {n: number}\n",
		"uses.ts": uses("import type {Size} from './size.ts';\n"),
	}
	for label, edit := range map[string]func(project map[string]string) (want string){
		"renamed file": func(project map[string]string) string {
			delete(project, "size.ts")
			project["moved.ts"] = before["size.ts"]
			project["uses.ts"] = uses("import type {Size} from './moved.ts';\n")
			return "moved.ts"
		},
		"type moved to the using file": func(project map[string]string) string {
			project["uses.ts"] = uses("interface Size {n: number}\n")
			return "uses.ts"
		},
		"nested type removed": func(project map[string]string) string {
			project["uses.ts"] = uses("type Size = string;\n")
			return "uses.ts"
		},
		"deleted file": func(project map[string]string) string {
			delete(project, "size.ts")
			return "uses.ts"
		},
	} {
		session := setupInline(t, before)
		assertDep(t, transformDeps(t, session, "uses.ts"), "size.ts")
		project := maps.Clone(before)
		want := edit(project)
		editProject(t, session, project)
		if deps := transformDeps(t, session, "uses.ts"); hasDep(deps, "size.ts") || !hasDep(deps, want) {
			t.Errorf("%s (%s): want %s and no size.ts, got %v", label, shape, want, deps)
		}
	}
}

// siteTypeID returns the wire id of the single marker site in file.
func siteTypeID(t *testing.T, session *resolver.Session, file string) string {
	t.Helper()
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{file}})
	if response.Error != "" {
		t.Fatalf("scanFiles %s: %s", file, response.Error)
	}
	if len(response.Sites) != 1 {
		t.Fatalf("expected exactly one site in %s, got %d", file, len(response.Sites))
	}
	return response.Sites[0].ID
}

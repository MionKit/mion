package resolver_test

import (
	"strings"
	"testing"
)

const markTypes = `import {getRunTypeId} from '@mionjs/run-types';
interface Dead {a: never; b: string}
interface Loop {a: Loop}
interface Live {a?: Dead; b: never[]; c: string}
interface Box {dead: Dead | string; loop: Loop; live: Live}
`

func impossibleRows(modules map[string]string) int {
	count := 0
	for _, text := range modules {
		count += strings.Count(text, "'impossible'")
	}
	return count
}

const impossibleTypes = `import {getRunTypeId} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type Ruled = TF.FormattedArray<string[], {contains: number}>;
interface Box {ruled: Ruled; b: string}
interface Outer {box?: Box; list: Ruled[]; other: Ruled | string}
`

// The rules leave no value: the list and the object that needs it, but not what can do without.
func assertImpossibleMarks(t *testing.T, site string) {
	t.Helper()
	modules := scanEntryModules(t, impossibleTypes+site)
	if got := impossibleRows(modules); got != 2 {
		t.Errorf("rows marked impossible = %d, want 2 (Ruled and Box)", got)
	}
}

func TestMockMarks_ImpossibleStatic(t *testing.T) {
	assertImpossibleMarks(t, `getRunTypeId<Outer>();`)
}

func TestMockMarks_ImpossibleReflection(t *testing.T) {
	assertImpossibleMarks(t, `declare const outer: Outer; getRunTypeId(outer);`)
}

func TestMockMarks_FormEquivalence(t *testing.T) {
	session := setupInline(t, map[string]string{
		"static.ts": markTypes + `getRunTypeId<Box>();`,
		"value.ts":  markTypes + `declare const box: Box; getRunTypeId(box);`,
	})
	if static, value := resolveFile(t, session, "static.ts"), resolveFile(t, session, "value.ts"); static.ID != value.ID {
		t.Fatalf("static and value forms of Box must share one type id, got %q vs %q", static.ID, value.ID)
	}
}

func assertNoMarks(t *testing.T, site string) {
	t.Helper()
	modules := scanEntryModules(t, `import {getRunTypeId} from '@mionjs/run-types';
interface Tree {v: string; kids: Tree[]; next?: Tree}
`+site)
	if got := impossibleRows(modules); got != 0 {
		t.Errorf("rows marked impossible = %d, want none", got)
	}
}

func TestMockMarks_OrdinaryTypeHasNoneStatic(t *testing.T) {
	assertNoMarks(t, `getRunTypeId<Tree>();`)
}

func TestMockMarks_OrdinaryTypeHasNoneReflection(t *testing.T) {
	assertNoMarks(t, `declare const tree: Tree; getRunTypeId(tree);`)
}

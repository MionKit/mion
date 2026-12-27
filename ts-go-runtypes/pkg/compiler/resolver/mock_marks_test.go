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

// markedRows counts the rows carrying mark over every rendered module.
func markedRows(modules map[string]string, mark string) int {
	count := 0
	for _, text := range modules {
		count += strings.Count(text, "'"+mark+"'")
	}
	return count
}

// Two rows can never hold a value: `Dead` and `never`.
func assertNoValueMarks(t *testing.T, site string) {
	t.Helper()
	if got := markedRows(scanEntryModules(t, markTypes+site), "noValue"); got != 2 {
		t.Errorf("rows marked noValue = %d, want 2 (Dead and never)", got)
	}
}

func TestMockMarks_NoValueStatic(t *testing.T) {
	assertNoValueMarks(t, `getRunTypeId<Box>();`)
}

func TestMockMarks_NoValueReflection(t *testing.T) {
	assertNoValueMarks(t, `declare const box: Box; getRunTypeId(box);`)
}

const nonDataTypes = `import {getRunTypeId} from '@mionjs/run-types';
interface Silent {a: symbol; run(): void}
interface Mixed {a: symbol; b: string}
interface Box {silent: Silent | string; list: symbol[] | string; mixed: Mixed | string}
`

// Two arms hold nothing but non-data: `Silent` and `symbol[]`. `symbol` itself is notSupported already.
func assertNonDataMarks(t *testing.T, site string) {
	t.Helper()
	if got := markedRows(scanEntryModules(t, nonDataTypes+site), "nonDataValue"); got != 2 {
		t.Errorf("rows marked nonDataValue = %d, want 2 (Silent and symbol[])", got)
	}
}

func TestMockMarks_NonDataStatic(t *testing.T) {
	assertNonDataMarks(t, `getRunTypeId<Box>();`)
}

func TestMockMarks_NonDataReflection(t *testing.T) {
	assertNonDataMarks(t, `declare const box: Box; getRunTypeId(box);`)
}

func TestMockMarks_OrdinaryTypeHasNone(t *testing.T) {
	modules := scanEntryModules(t, `import {getRunTypeId} from '@mionjs/run-types';
interface Tree {v: string; kids: Tree[]; next?: Tree}
getRunTypeId<Tree>();
`)
	for _, mark := range []string{"noValue", "nonDataValue"} {
		if got := markedRows(modules, mark); got != 0 {
			t.Errorf("rows marked %s = %d, want none", mark, got)
		}
	}
}

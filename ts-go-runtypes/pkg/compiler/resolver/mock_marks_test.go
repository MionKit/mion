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

func TestMockMarks_OrdinaryTypeHasNone(t *testing.T) {
	modules := scanEntryModules(t, `import {getRunTypeId} from '@mionjs/run-types';
interface Tree {v: string; kids: Tree[]; next?: Tree}
getRunTypeId<Tree>();
`)
	if got := markedRows(modules, "noValue"); got != 0 {
		t.Errorf("rows marked noValue = %d, want none", got)
	}
}

package resolver_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const markTypes = `import {getRunTypeId} from '@mionjs/run-types';
interface Dead {a: never; b: string}
interface Loop {a: Loop}
interface Live {a?: Dead; b: never[]; c: string}
interface Box {dead: Dead | string; loop: Loop; live: Live}
`

func markedRows(modules map[string]string, mark string) int {
	count := 0
	for _, text := range modules {
		count += strings.Count(text, "'"+mark+"'")
	}
	return count
}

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
	if got := markedRows(modules, "impossible"); got != 2 {
		t.Errorf("rows marked impossible = %d, want 2 (Ruled and Box)", got)
	}
	if got := markedRows(modules, "noValue"); got != 0 {
		t.Errorf("rows marked noValue = %d, want none: that mark changes what is drawn", got)
	}
}

func TestMockMarks_ImpossibleStatic(t *testing.T) {
	assertImpossibleMarks(t, `getRunTypeId<Outer>();`)
}

func TestMockMarks_ImpossibleReflection(t *testing.T) {
	assertImpossibleMarks(t, `declare const outer: Outer; getRunTypeId(outer);`)
}

const nonDataTypes = `import {getRunTypeId} from '@mionjs/run-types';
interface Silent {a: symbol; run(): void}
interface Mixed {a: symbol; b: string}
interface Box {silent: Silent | string; list: symbol[] | string; mixed: Mixed | string}
`

// `symbol` itself gets no mark: it is notSupported already.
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
	for _, mark := range []string{"noValue", "impossible", "nonDataValue"} {
		if got := markedRows(modules, mark); got != 0 {
			t.Errorf("rows marked %s = %d, want none", mark, got)
		}
	}
}

func TestMockMarks_OrdinaryTypeHasNoneStatic(t *testing.T) {
	assertNoMarks(t, `getRunTypeId<Tree>();`)
}

func TestMockMarks_OrdinaryTypeHasNoneReflection(t *testing.T) {
	assertNoMarks(t, `declare const tree: Tree; getRunTypeId(tree);`)
}

// `b?: never` keeps its `never` only without strictNullChecks: strict reads it as `undefined`, which mocks fine unmarked.
func assertOptionalNeverByStrictness(t *testing.T, site string) {
	t.Helper()
	for options, want := range map[string]int{
		`"strict": false`: 1,
		`"strict": true`:  0,
		`"strict": true, "exactOptionalPropertyTypes": true`: 0,
	} {
		session := setupInlineWith(t, map[string]string{"a.ts": `import {getRunTypeId} from '@mionjs/run-types';
` + site}, func(programOpts *program.Options, _ *resolver.Options) {
			writeDisk(t, filepath.Join(programOpts.Cwd, "tsconfig.json"), `{"compilerOptions": {"module": "esnext", "target": "esnext",
				"moduleResolution": "bundler", "customConditions": ["source"], `+options+`}}`)
			config, err := program.ParseInferredConfig(programOpts.Cwd, "tsconfig.json")
			if err != nil {
				t.Fatalf("ParseInferredConfig: %v", err)
			}
			programOpts.Config = config
		})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
		if response.Error != "" {
			t.Fatalf("scan: %s", response.Error)
		}
		if got := markedRows(response.EntryModules, "noValue"); got != want {
			t.Errorf("%s: rows marked noValue = %d, want %d", options, got, want)
		}
	}
}

func TestMockMarks_OptionalNeverByStrictnessStatic(t *testing.T) {
	assertOptionalNeverByStrictness(t, `getRunTypeId<{a: number; b?: never}>();`)
}

func TestMockMarks_OptionalNeverByStrictnessReflection(t *testing.T) {
	assertOptionalNeverByStrictness(t, `declare const value: {a: number; b?: never}; getRunTypeId(value);`)
}

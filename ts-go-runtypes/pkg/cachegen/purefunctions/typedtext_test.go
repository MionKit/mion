package purefunctions

import (
	"strings"
	"testing"
)

func typedEntry(t *testing.T, files map[string]string, name string) Entry {
	t.Helper()
	entries, diags := extractFromOverlay(t, files)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	return entryNamed(t, entries, name)
}

func wantTyped(t *testing.T, entry Entry, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(entry.TypedCode, fragment) {
			t.Errorf("typed code lacks %q:\n%s", fragment, entry.TypedCode)
		}
	}
}

func TestTypedCode_KeepsTheAuthorsParameterAndReturnTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const isDate = registerPureFnFactory(function () {
  // a comment the typed text drops too
  return function _isDate(year: string | undefined, month: string, day?: string): boolean {
    return year !== undefined && month.length + (day ?? '').length > 0;
  };
});`}, "isDate")
	wantTyped(t, entry, "_isDate(year: string | undefined, month: string, day?: string): boolean")
	if strings.Contains(entry.TypedCode, "comment") || strings.Contains(entry.Code, ": string") {
		t.Errorf("typed code keeps a comment or Code kept a type:\n%s\n%s", entry.TypedCode, entry.Code)
	}
}

// The id hashes the JS body: a change to a type alone moves no id.
func TestTypedCode_TypesDoNotReachTheID(t *testing.T) {
	source := func(paramType string) map[string]string {
		return map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const len = registerPureFnFactory(function () {
  return function _len(value: ` + paramType + `): number { return value.length; };
});`}
	}
	first, second := typedEntry(t, source("string"), "len"), typedEntry(t, source("readonly number[]"), "len")
	if first.ID != second.ID || first.TypedCode == second.TypedCode {
		t.Errorf("ids %s / %s, typed code:\n%s\n%s", first.ID, second.ID, first.TypedCode, second.TypedCode)
	}
}

// A module type is copied in, non-exported and nested ones included; a name the body declares is never shadowed.
func TestTypedCode_CopiesModuleTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"params.ts": "export type Key = string | number;\nexport interface Limits {\n  max: number;\n  keys: Key[];\n}\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Limits} from './params.ts';
interface UUIDParams {
  version: string;
}
export const check = registerPureFnFactory(function () {
  type Key = boolean;
  return function _check(value: string, params: UUIDParams, limits: Limits, flag: Key): boolean {
    return flag && value.length <= limits.max && params.version !== '' && limits.keys.length > 0;
  };
});`,
	}, "check")
	wantTyped(t, entry,
		"interface UUIDParams {\n  version: string;\n}",
		"interface Limits {\n  max: number;\n  keys: Key_1[];\n}",
		"type Key_1 = string | number;",
		"type Key = boolean;",
		"params: UUIDParams, limits: Limits, flag: Key)",
	)
	if strings.Contains(entry.TypedCode, "export") {
		t.Errorf("a copy keeps its export modifier:\n%s", entry.TypedCode)
	}
}

// A run-types type keeps its public name, which the typed module imports; a type that cannot be copied is `any`.
func TestTypedCode_PublicNamesAndUncopyableTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"shapes.ts": "export class Box { size = 1; }\nexport const SIZES = ['s', 'm'] as const;\nexport const config = {big: new Box()};\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {RTValidationError, RTValidationErrorPathSegment as Segment} from '@mionjs/run-types';
import {type Box, SIZES, config} from './shapes.ts';
export const push = registerPureFnFactory(function () {
  return function _push(path: Segment[], errs: RTValidationError[], box: Box, size: (typeof SIZES)[number], cfg: typeof config): void {
    errs.push({expected: String(box) + size + String(cfg), path});
  };
});`,
	}, "push")
	wantTyped(t, entry,
		"path: RTValidationErrorPathSegment[], errs: RTValidationError[], box: any",
		`size: (readonly ["s", "m"])[number], cfg: any`,
	)
}

// An untyped parameter is `any` unless its context types it, as the author's checker sees it.
func TestTypedCode_UntypedParameters(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const loose = registerPureFnFactory(function () {
  // @ts-ignore: an implicit any on purpose
  return function _loose(value, list: string[]) {
    return list.map((item) => item + value).some(item => item.length > 0);
  };
});`}, "loose")
	wantTyped(t, entry, "_loose(value?: any, list: string[])", "map((item) => item + value)", "some(item => item.length")
}

// The factory's first parameter is RTUtils by contract; lowered dep ids are branded for getPureFn.
func TestCreatePureFnTS_TypedFactory(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
export const base = registerPureFnFactory(function () {
  return function _base(value: string): number { return value.length; };
});
export const twice = registerPureFnFactory(function (utl: RTUtils) {
  const baseFn = utl.getPureFn(base) as (value: string) => number;
  return function _twice(value: string): number { return 2 * baseFn(value); };
});`}, "twice")
	module := createPureFnTS(entry.Code, entry.TypedCode, entry.ParamNames)
	if !strings.HasPrefix(module, "function(utl: RTUtils){") || !strings.Contains(module, "utl.getPureFn('"+entry.PureFnDependencies[0]+"' as PureFnId) as (value: string) => number") {
		t.Errorf("typed factory:\n%s", module)
	}
	entries, _ := extractFromOverlay(t, map[string]string{"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
export const unused = registerPureFnFactory(function (utl: RTUtils) {
  return function _unused(value: string): string { return value; };
});`})
	if got := createPureFnTS(entries[0].Code, entries[0].TypedCode, entries[0].ParamNames); !strings.HasPrefix(got, "function(_utl: RTUtils){") {
		t.Errorf("an unused utl keeps no `_` prefix:\n%s", got)
	}
}

// Every syntax kind that names a type has an arm: one fixture per kind, each resolved or typed `any`.
func TestTypedCode_EveryTypeNameKindHasAnArm(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"shapes.ts": "export interface Base {\n  id: number;\n}\nexport type Pair<V> = [V, V];\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Base} from './shapes.ts';
export const kinds = registerPureFnFactory(function () {
  interface Child extends Base {
    name: string;
  }
  return function _kinds(child: Child, pair: import('./shapes.ts').Pair<string>, at: typeof import('./shapes.ts'), point: typeof Math, loose): number {
    return child.id + pair.length + (at ? 1 : 0) + point.PI + (loose ? 1 : 0);
  };
});`,
	}, "kinds")
	wantTyped(t, entry,
		"interface Base {\n  id: number;\n}",        // KindExpressionWithTypeArguments, in a heritage clause
		"child: Child, pair: Pair<string>, at: any", // KindTypeReference, KindImportType (both shapes)
		"point: typeof Math, loose?: any",           // KindTypeQuery of a global, KindParameter
		"type Pair<V> = [V, V];",
	)
}

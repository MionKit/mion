package resolver_test

import (
	"regexp"
	"strings"
	"testing"
)

// ctxFnLocalTypes declares the shapes whose hoisted context fns take a walker local: a Map entry, a union's object
// payload, a Map key and value under a typed-input validator, and a tuple's rest item.
const ctxFnLocalTypes = `import {createJsonDecoderFn, createJsonParseFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface Item { id: number; at: Date }
interface A { kind: 'a'; at: Date; m: Map<string, {x: bigint}> }
interface B { kind: 'b'; n: number; s: Set<{d: Date}> }
export type Pairs = Map<string, Item>;
export type Keyed = Map<Item, Item>;
export type Shape = A | B | number;
export type Big = Map<string, bigint[]>;
export type Keys = Map<string[], number>;
export type Row = [string, ...Item[]];
`

const ctxFnLocalCallsStatic = `export const decodePairs = createJsonDecoderFn<Pairs>();
export const parsePairs = createJsonParseFn<Pairs>();
export const parseKeyed = createJsonParseFn<Keyed>();
export const parseShape = createJsonParseFn<Shape>();
export const isBig = createValidateFn<Big>(undefined, {typedInput: true});
export const bigErrors = createGetValidationErrorsFn<Big>(undefined, {typedInput: true});
export const isKeys = createValidateFn<Keys>(undefined, {typedInput: true});
export const keysErrors = createGetValidationErrorsFn<Keys>(undefined, {typedInput: true});
export const isRow = createValidateFn<Row>(undefined, {typedInput: true});
export const rowErrors = createGetValidationErrorsFn<Row>(undefined, {typedInput: true});
`

const ctxFnLocalCallsReflection = `const item: Item = {id: 1, at: new Date(0)};
const pairs: Pairs = new Map([['a', item]]);
const keyed: Keyed = new Map([[item, item]]);
const shape = 1 as Shape;
const big: Big = new Map([['a', [1n]]]);
const row: Row = ['a', item];
const keys: Keys = new Map([[['a'], 1]]);
export const decodePairs = createJsonDecoderFn(pairs);
export const parsePairs = createJsonParseFn(pairs);
export const parseKeyed = createJsonParseFn(keyed);
export const parseShape = createJsonParseFn(shape);
export const isBig = createValidateFn(big, {typedInput: true});
export const bigErrors = createGetValidationErrorsFn(big, {typedInput: true});
export const isKeys = createValidateFn(keys, {typedInput: true});
export const keysErrors = createGetValidationErrorsFn(keys, {typedInput: true});
export const isRow = createValidateFn(row, {typedInput: true});
export const rowErrors = createGetValidationErrorsFn(row, {typedInput: true});
`

// typedCtxFnAnyParam is a context fn whose first param is typed but a later one fell back to `any`.
var typedCtxFnAnyParam = regexp.MustCompile(`function\(_?v: [WT]_\w+,[^)]*\?: any[,)]`)

// assertCtxFnLocalsTyped: each local carries the type its declaration names, so no typed fn lands on scriptc's dynamic tier.
func assertCtxFnLocalsTyped(t *testing.T, calls string) {
	t.Helper()
	rendered := strings.Join(sortedModuleBodies(scriptcEntryModules(t, ctxFnLocalTypes+calls)), "\n")
	if found := typedCtxFnAnyParam.FindAllString(rendered, -1); len(found) > 0 {
		t.Errorf("typed context fns take untyped locals: %v", found)
	}
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`,me0: (W_\w+)\[number\],`),
		regexp.MustCompile(`,mk0: (W_\w+)\[number\]\[0\],`),
		regexp.MustCompile(`,mv0: (W_\w+)\[number\]\[1\],`),
		regexp.MustCompile(`,obj0: Extract<W_\w+, \[-1, object\]>\[1\]\)`),
		regexp.MustCompile(`,val0: T_\w+\)`),
		regexp.MustCompile(`,k0: T_\w+\)`),
		regexp.MustCompile(`\.fn\(\(v\[i0\] as T_\w+\)\)`),
		regexp.MustCompile(`\(\(v\[i0\] as T_\w+\),`),
	} {
		if !want.MatchString(rendered) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

func TestTypedCtxFnLocals_StaticForm(t *testing.T) {
	assertCtxFnLocalsTyped(t, ctxFnLocalCallsStatic)
}

func TestTypedCtxFnLocals_ReflectionForm(t *testing.T) {
	assertCtxFnLocalsTyped(t, ctxFnLocalCallsReflection)
}

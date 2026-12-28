import {afterEach, describe, expect, it} from 'vitest';
import {getRunType, type RunType} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import type {MockFormatFn} from '../../../src/mocking/mockRegistry.ts';
import {RunTypeKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase, MockShape} from '../../util/generatedMockCase.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import * as Structural from './Structural.ts';
import {STRUCTURAL_NODE} from './StructuralNode.ts';

const CASES: GeneratedMockCase[] = [...Object.values(Structural), STRUCTURAL_NODE].flatMap((group) => Object.values(group));
const KINDS = [RunTypeKind.array, RunTypeKind.tuple, RunTypeKind.objectLiteral, RunTypeKind.object, RunTypeKind.class];

const registerAll = (fnOf: (kind: RunTypeKindValue) => MockFormatFn) =>
  KINDS.forEach((kind) => registerMockingFunction(kind, fnOf(kind)));

class Pair {
  a?: number = 1;
  b?: number = 2;
}
Object.assign(Pair.prototype, {inherited: 1, more: 2});

type Low = TF.Lowercase<{maxLength: 48}>;
type Lows = TF.FormattedArray<Low[], {minItems: 1; maxItems: 2}>;
type LowBox = TF.FormattedObject<{text: Low}, {maxProperties: 2}>;
type Differing = TF.FormattedArray<string[], {uniqueItems: true; maxItems: 49}>;
type Ids = TF.FormattedArray<{id: number}[], {uniqueItems: true; maxItems: 3}>;
type Texts = TF.FormattedSet<Set<string>, {uniqueItems: true; maxItems: 4}>;
type Entries = TF.FormattedMap<Map<{id: number}, number>, {uniqueItems: true; maxItems: 3}>;
type Pairs = TF.FormattedObject<Pair, {maxProperties: 2}>;
type FewAny = TF.FormattedObject<object, {maxProperties: 1}>;
type Two = TF.FormattedArray<[string, string?], {uniqueItems: true}>;

const LOWS = {mock: createMockDataFn<Lows>(), runType: getRunType<Lows>()};
const LOW_BOX = {mock: createMockDataFn<LowBox>(), runType: getRunType<LowBox>()};
const DIFFERING = {mock: createMockDataFn<Differing>(), runType: getRunType<Differing>()};
const IDS = {mock: createMockDataFn<Ids>(), runType: getRunType<Ids>()};
const TEXTS = {mock: createMockDataFn<Texts>(), runType: getRunType<Texts>()};
const ENTRIES = {mock: createMockDataFn<Entries>(), runType: getRunType<Entries>()};
const PAIRS = {mock: createMockDataFn<Pairs>(), runType: getRunType<Pairs>()};
const FEW_ANY = {mock: createMockDataFn<FewAny>(), runType: getRunType<FewAny>()};
const TWO = {mock: createMockDataFn<Two>(), runType: getRunType<Two>()};

const mocksOf = () => {
  const lows = ['a'] as Lows;
  const texts = new Set(['a']) as Texts;
  const ids = [{id: 1}] as Ids;
  return {
    lows: [createMockDataFn<Lows>(), createMockDataFn(lows)],
    texts: [createMockDataFn<Texts>(), createMockDataFn(texts)],
    ids: [createMockDataFn<Ids>(), createMockDataFn(ids)],
  };
};

/** Each row: a type, its kind, a value the user's function returns, and what the mock then holds, `undefined` for a throw. **/
const SUPPLIED: [title: string, shape: MockShape, kind: RunTypeKindValue, value: () => unknown, held?: unknown][] = [
  ['a text for a list', LOWS, RunTypeKind.array, () => 'ab'],
  ['null for a list', LOWS, RunTypeKind.array, () => null],
  ['a list-like object for a list', LOWS, RunTypeKind.array, () => ({length: 1})],
  ['a list too long', LOWS, RunTypeKind.array, () => ['a', 'b', 'c']],
  ['a list with texts to rewrite', LOWS, RunTypeKind.array, () => ['AB'], ['ab']],
  ['an object with a text to rewrite', LOW_BOX, RunTypeKind.objectLiteral, () => ({text: 'AB'}), {text: 'ab'}],
  ['a list with a repeat', DIFFERING, RunTypeKind.array, () => ['a', 'a']],
  ['a list with no value of its type', DIFFERING, RunTypeKind.array, () => [1, {a: 1}], [1, {a: 1}]],
  [
    'items that differ in a key their type lacks',
    IDS,
    RunTypeKind.array,
    () => [
      {id: 1, x: 1},
      {id: 1, x: 2},
    ],
    [
      {id: 1, x: 1},
      {id: 1, x: 2},
    ],
  ],
  [
    'items that repeat, keys in another order',
    IDS,
    RunTypeKind.array,
    () => [
      {id: 1, x: 1},
      {x: 1, id: 1},
    ],
  ],
  ['a Set of texts that holds equal objects', TEXTS, RunTypeKind.class, () => new Set([{a: 1}, {a: 1}])],
  ['null beside a Date with no time', DIFFERING, RunTypeKind.array, () => [new Date(NaN), null]],
  ['a Date beside its own text', DIFFERING, RunTypeKind.array, () => [new Date(0), '1970-01-01T00:00:00.000Z']],
  [
    'a Map with two equal entries',
    ENTRIES,
    RunTypeKind.class,
    () =>
      new Map([
        [{id: 1}, 1],
        [{id: 1}, 1],
      ]),
  ],
  ['a list for a Set', TEXTS, RunTypeKind.class, () => ['a']],
  ['a tuple with a repeat', TWO, RunTypeKind.tuple, () => ['a', 'a']],
  ['a class value with inherited keys', PAIRS, RunTypeKind.class, () => new Pair(), new Pair()],
  ['a class value with a key too many', PAIRS, RunTypeKind.class, () => Object.assign(new Pair(), {c: 3})],
  ['a text for an object', FEW_ANY, RunTypeKind.object, () => 'a'],
  ['a list for an object', FEW_ANY, RunTypeKind.object, () => ['a'], ['a']],
];

describe('generated mocks: counts and closed keys with a registered function', () => {
  afterEach(() => registerAll(() => () => undefined));

  it('its answer is the value when it fits, and undefined leaves the draw to the type', async () => {
    const answers: Partial<Record<RunTypeKindValue, unknown[]>> = {
      [RunTypeKind.array]: [[], [0], [0, 1, 2], [1, 1], 'text', null],
      [RunTypeKind.tuple]: [[], [0], [0, 1], [0, 0], {}, null],
      [RunTypeKind.objectLiteral]: [{}, {a: 1}, {a: 1, b: 2, c: 3}, [], 'text', null],
      [RunTypeKind.object]: [{}, {a: 1}, 1, null],
      [RunTypeKind.class]: [new Set([1]), new Set([1, 2]), new Map([[1, 1]]), {a: 1}, null],
    };
    let answered = 0;
    registerAll((kind) => (annotation, random) => {
      const n = random!.int(0, 11);
      if (n >= answers[kind]!.length) return undefined;
      answered++;
      return answers[kind]![n];
    });
    for (const testCase of CASES) {
      for (const {runType} of [testCase.static(), testCase.value()]) {
        const options = testCase.slow ? {maxRandomItemsLength: 4} : {};
        const report = await checkSameValues(runType as RunType, {title: testCase.title, seeds: [1, 2, 3], calls: 3, options});
        expect(report.generated, testCase.title).toBe(true);
        expect(report.difference, testCase.title).toBeUndefined();
      }
    }
    expect(answered).toBeGreaterThan(1000);
  });

  it.each(SUPPLIED)('%s', async (title, {mock, runType}, kind, value, held) => {
    registerMockingFunction(kind, value);
    const report = await checkSameValues(runType as RunType, {title, seeds: [1], calls: 1});
    expect(report.generated).toBe(true);
    expect(report.difference).toBeUndefined();
    if (held === undefined) expect(mock).toThrow('32 candidates all failed');
    else expect(mock()).toEqual(held);
  });

  it('both call shapes ask it', () => {
    const {lows, texts, ids} = mocksOf();
    registerMockingFunction(RunTypeKind.array, () => [{id: 1}, {id: 2}]);
    registerMockingFunction(RunTypeKind.class, () => new Set(['x']));
    for (const mock of ids) expect(mock()).toEqual([{id: 1}, {id: 2}]);
    for (const mock of texts) expect(mock()).toEqual(new Set(['x']));
    registerMockingFunction(RunTypeKind.array, () => ['AB']);
    for (const mock of lows) expect(mock()).toEqual(['ab']);
  });
});

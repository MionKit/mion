import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../util/mockSeeds.ts';

type SizeRows = string | TF.FormattedArray<SizeRows[], {minItems: 5}>;
type SizeMap = string | TF.FormattedMap<Map<string, SizeMap>, {minItems: 5}>;
type SizeSet = string | TF.FormattedSet<Set<SizeSet>, {minItems: 5}>;
type SizeLeft = {name: string} | {rows: TF.FormattedArray<SizeRight[], {minItems: 4}>};
type SizeRight = {tag: string} | {cells: TF.FormattedArray<SizeLeft[], {minItems: 4}>};
/** Needs distinct values that no single member can give. */
type SizeTags = null | string | TF.FormattedArray<SizeTags[], {uniqueItems: true; minItems: 5}>;
type SizeTagged = {tags: TF.FormattedArray<SizeTags[], {uniqueItems: true; minItems: 5}>};
/** The list takes no more text past the third, so another member must fill it. */
type SizeHolds = TF.FormattedArray<(number | string | SizeHolds)[], {contains: string; minContains: 3; minItems: 9}>;
type SizeIds = TF.UUIDv4 | TF.FormattedArray<SizeIds[], {minItems: 5}>;
/** Large, but past the limit only `null` is left for a list of distinct items. */
type SizeNulls = null | TF.FormattedArray<SizeNulls[], {minItems: 5}>;
type SizeWords = TF.FormattedArray<('a' | 'b' | SizeWords)[], {uniqueItems: true; minItems: 6}>;
type SizeCube =
  | string
  | TF.FormattedArray<TF.FormattedArray<TF.FormattedArray<SizeCube[], {minItems: 8}>[], {minItems: 8}>[], {minItems: 8}>;

const plain = (_key: string, value: unknown): unknown => (value instanceof Map || value instanceof Set ? [...value] : value);
const largest = (values: unknown[]): number => Math.max(...values.map((value) => JSON.stringify(value, plain).length));

describe('a recursive union with a minimum stays near 100 kB', () => {
  it('static createMockDataFn<T>()', () => {
    expect(largest(expectSeedsValid(createMockDataFn<SizeRows>(), createValidateFn<SizeRows>()))).toBeLessThan(150_000);
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.circular(RT.array(RT.union([RT.self(), TF.string()]), {minItems: 5}));
    expect(largest(expectSeedsValid(createMockDataFn(schema), createValidateFn(schema)))).toBeLessThan(150_000);
  });

  it('in two types that hold each other', () => {
    expect(largest(expectSeedsValid(createMockDataFn<SizeLeft>(), createValidateFn<SizeLeft>()))).toBeLessThan(150_000);
  });

  it('in a Map or a Set', () => {
    expect(largest(expectSeedsValid(createMockDataFn<SizeMap>(), createValidateFn<SizeMap>()))).toBeLessThan(150_000);
    expect(largest(expectSeedsValid(createMockDataFn<SizeSet>(), createValidateFn<SizeSet>()))).toBeLessThan(150_000);
  });

  it('in a list with a rule that one member of the union cannot meet', () => {
    expect(largest(expectSeedsValid(createMockDataFn<SizeTagged>(), createValidateFn<SizeTagged>()))).toBeLessThan(150_000);
    expect(largest(expectSeedsValid(createMockDataFn<SizeHolds>(), createValidateFn<SizeHolds>()))).toBeLessThan(150_000);
  });

  it('with ids of the platform, which count like seeded ones', () => {
    const mock = createMockDataFn<SizeIds>();
    expect(largest(Array.from({length: 60}, () => mock()))).toBeLessThan(150_000);
  });

  it('a minimum no union can cut still fills', () => {
    const mock = createMockDataFn<SizeCube>();
    const values = [1, 2, 3, 4, 5, 6].map((seed) => mock({mock: {seed}}));
    expect(values.every(createValidateFn<SizeCube>())).toBe(true);
    expect(largest(values)).toBeGreaterThan(100_000);
  });
});

it('a call without a seed has the whole size, whatever came before', () => {
  const mock = createMockDataFn<SizeRows>();
  const sizes = Array.from({length: 40}, () => JSON.stringify(mock()).length);
  expect(sizes.slice(-20).some((size) => size > 50_000)).toBe(true);
});

it('a list that cannot fill past the limit throws, and says why', () => {
  const mock = createMockDataFn<SizeWords>();
  const reasonOf = (count: number): RegExp =>
    new RegExp(`produce ${count} distinct values.* grew past its size limit.*lower .minItems. or .maxMockRecursion.`);
  for (let seed = 1; seed <= 20; seed++) expect(() => mock({mock: {seed}})).toThrow(reasonOf(6));
  const nulls = createMockDataFn<{tags: TF.FormattedArray<SizeNulls[], {uniqueItems: true; minItems: 5}>}>();
  expect(() => {
    for (let seed = 1; seed <= 20; seed++) nulls({mock: {seed}});
  }).toThrow(reasonOf(5));
  const short = createMockDataFn<TF.FormattedArray<string[], {uniqueItems: true; minItems: 3}>>();
  expect(() => short({mock: {seed: 1, stringLength: 0}})).toThrow(/with the `values` option\.$/);
});

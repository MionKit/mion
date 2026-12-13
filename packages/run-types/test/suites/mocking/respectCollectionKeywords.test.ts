// Separate from the format-validation matrix (which pins one keyword / one draw) to test combined
// collection keywords across 200 draws. Distinctness uses a local JSON key instead of the walker's
// canonical form so assertions are independent (sound because each drawn object has fixed key order).

import {describe, it, expect} from 'vitest';
import {createValidateFn, type DataOnly} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {structuralFormatAccepts} from '../../../src/mocking/structuralFormat.ts';

const DRAWS = 200;

const entriesOf = (value: unknown): unknown[] => {
  if (value instanceof Map) return [...value];
  if (value instanceof Set) return [...value];
  return value as unknown[];
};
// Plain JSON.stringify throws on bigint and collapses NaN/Infinity/null; nested objects drawn here hold finite numbers.
const jsonKey = (item: unknown): string => {
  if (item === null || typeof item !== 'object') return `${typeof item}:${String(item)}`;
  if (item instanceof Date) return `date:${item.toISOString()}`;
  if (item instanceof RegExp) return `re:${String(item)}`;
  if (item instanceof Map) return `map:${JSON.stringify([...item].map(([k, v]) => [jsonKey(k), jsonKey(v)]))}`;
  if (item instanceof Set) return `set:${JSON.stringify([...item].map(jsonKey))}`;
  return JSON.stringify(item, (_key, value) => (typeof value === 'bigint' ? {bigint: value.toString()} : value)) ?? 'undefined';
};
const allDistinct = (items: readonly unknown[]): boolean => new Set(items.map(jsonKey)).size === items.length;

describe('mock: uniqueItems together with the count bounds', () => {
  const arraySchema = RT.array(RT.object({id: TF.number()}), {minItems: 3, maxItems: 5, uniqueItems: true});
  const setSchema = RT.set(RT.object({id: TF.number()}), {minItems: 3, maxItems: 5, uniqueItems: true});
  const mapSchema = RT.map(RT.object({id: TF.number()}), TF.string(), {minItems: 3, maxItems: 5, uniqueItems: true});
  const cases: ReadonlyArray<[string, () => (v: unknown) => boolean, () => () => unknown]> = [
    ['array', () => createValidateFn(arraySchema), () => createMockDataFn(arraySchema)],
    ['set', () => createValidateFn(setSchema), () => createMockDataFn(setSchema)],
    ['map', () => createValidateFn(mapSchema), () => createMockDataFn(mapSchema)],
  ];

  for (const [family, getValidate, getMock] of cases) {
    it(`${family}: every draw validates, fits 3..5 entries and repeats nothing`, () => {
      const validate = getValidate();
      const mock = getMock();
      for (let i = 0; i < DRAWS; i++) {
        const value = mock();
        expect(validate(value)).toBe(true);
        const entries = entriesOf(value);
        expect(entries.length).toBeGreaterThanOrEqual(3);
        expect(entries.length).toBeLessThanOrEqual(5);
        expect(allDistinct(entries)).toBe(true);
      }
    });
  }
});

describe('mock: uniqueItems together with contains', () => {
  it('a Set reaches minContains 2 while staying unique by value', () => {
    const schema = RT.set(RT.unknown(), {uniqueItems: true, minItems: 2, contains: TF.number(), minContains: 2});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) {
      const value = mock() as Set<unknown>;
      expect(validate(value)).toBe(true);
      const members = [...value];
      expect(members.filter((member) => typeof member === 'number').length).toBeGreaterThanOrEqual(2);
      expect(allDistinct(members)).toBe(true);
    }
  });

  // A Map's entry is its `[key, value]` pair, so the contains child is a tuple
  // and the count is over pairs.
  it('a Map reaches minContains 2 on the value half while staying unique by pair', () => {
    const schema = RT.map(TF.string(), TF.number(), {
      uniqueItems: true,
      minItems: 2,
      contains: RT.tuple({required: [RT.unknown(), RT.literal(100)]}),
      minContains: 2,
    });
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) {
      const value = mock() as Map<string, number>;
      expect(validate(value)).toBe(true);
      const entries = [...value];
      expect(entries.filter(([, score]) => score === 100).length).toBeGreaterThanOrEqual(2);
      expect(allDistinct(entries)).toBe(true);
    }
  });

  // maxContains is the one a rejection sampler would never hit reliably: the
  // count has to be EXACT, which is why fillers that match are dropped.
  it('a Map holds exactly one maxContains match, never a second by accident', () => {
    const schema = RT.map(TF.string(), TF.number(), {
      uniqueItems: true,
      minItems: 3,
      contains: RT.tuple({required: [RT.unknown(), RT.literal(100)]}),
      maxContains: 1,
    });
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) {
      const value = mock() as Map<string, number>;
      expect(validate(value)).toBe(true);
      expect([...value].filter(([, score]) => score === 100).length).toBe(1);
      expect(value.size).toBeGreaterThanOrEqual(3);
    }
  });
});

// The type-first road reaches the same walker through the reflected type, so it
// must draw just as soundly. One per family, the same combined bag.
type UniqueArr = TF.FormattedArray<{id: number}[], {minItems: 3; maxItems: 5; uniqueItems: true}>;
type UniqueSet = TF.FormattedSet<Set<{id: number}>, {minItems: 3; maxItems: 5; uniqueItems: true}>;
type UniqueMap = TF.FormattedMap<Map<{id: number}, string>, {minItems: 3; maxItems: 5; uniqueItems: true}>;

describe('mock: the type-first spelling draws the same', () => {
  const cases: ReadonlyArray<[string, () => (v: unknown) => boolean, () => () => unknown]> = [
    ['FormattedArray', () => createValidateFn<UniqueArr>(), () => createMockDataFn<UniqueArr>()],
    ['FormattedSet', () => createValidateFn<UniqueSet>(), () => createMockDataFn<UniqueSet>()],
    ['FormattedMap', () => createValidateFn<UniqueMap>(), () => createMockDataFn<UniqueMap>()],
  ];

  for (const [label, getValidate, getMock] of cases) {
    it(`${label}: every draw validates, fits 3..5 entries and repeats nothing`, () => {
      const validate = getValidate();
      const mock = getMock();
      for (let i = 0; i < DRAWS; i++) {
        const value = mock();
        expect(validate(value)).toBe(true);
        const entries = entriesOf(value);
        expect(entries.length).toBeGreaterThanOrEqual(3);
        expect(entries.length).toBeLessThanOrEqual(5);
        expect(allDistinct(entries)).toBe(true);
      }
    });
  }

  // The DataOnly projection of a branded collection keeps the brand, so its
  // validator carries the same keywords and the same draw has to satisfy it.
  it('the DataOnly projection keeps the keywords', () => {
    const validate = createValidateFn<DataOnly<UniqueSet>>();
    const mock = createMockDataFn<UniqueSet>();
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
});

// The mock and the validator must agree on what a duplicate is: two Dates, Sets or Maps repeat when their JSON does.
type UniqueDates = TF.FormattedArray<Date[], {minItems: 3; uniqueItems: true}>;
type UniqueTagged = TF.FormattedArray<{tags: Set<string>; counts: Map<string, number>}[], {minItems: 3; uniqueItems: true}>;

describe('mock: uniqueItems over Dates, Sets and Maps (static and reflection)', () => {
  const dates: UniqueDates = [new Date(1), new Date(2), new Date(3)];
  const tagged: UniqueTagged = [1, 2, 3].map((n) => ({tags: new Set([String(n)]), counts: new Map([['n', n]])}));
  const cases: ReadonlyArray<[string, (v: unknown) => boolean, () => unknown, () => unknown]> = [
    ['Dates', createValidateFn<UniqueDates>(), createMockDataFn<UniqueDates>(), createMockDataFn(dates)],
    ['Sets and Maps', createValidateFn<UniqueTagged>(), createMockDataFn<UniqueTagged>(), createMockDataFn(tagged)],
  ];

  for (const [label, validate, staticMock, reflectMock] of cases) {
    it(`${label}: every draw validates`, () => {
      for (let i = 0; i < DRAWS; i++) {
        expect(validate(staticMock())).toBe(true);
        expect(validate(reflectMock())).toBe(true);
      }
    });
  }
});

// A shape whose constraints cannot all hold must FAIL LOUDLY rather than ship a
// value its own validator rejects. Three ways to be unsatisfiable, one message
// each: too few distinct values to reach minItems, and the two collapse cases
// where the collection itself dedupes the matches a minContains asked for.
describe('mock: an unsatisfiable combination throws instead of shipping a bad value', () => {
  it('a Set of booleans cannot hold 3 distinct members', () => {
    // Only `true` and `false` exist, so minItems 3 under uniqueItems is empty.
    const mock = createMockDataFn(RT.set(RT.boolean(), {minItems: 3, uniqueItems: true}));
    expect(() => mock()).toThrow(/Cannot mock a structural format.*mock hook/);
  });

  it('a Map holds one entry per key, so a pinned key cannot reach minContains 2', () => {
    const mock = createMockDataFn(
      RT.map(TF.string(), TF.number(), {
        contains: RT.tuple({required: [RT.literal('admin'), RT.unknown()]}),
        minContains: 2,
      })
    );
    expect(() => mock()).toThrow(/a Map holds one entry per key/);
  });

  it('a Set holds one copy of a member, so a pinned member cannot reach minContains 2', () => {
    const mock = createMockDataFn(RT.set(TF.string(), {contains: RT.literal('admin'), minContains: 2}));
    expect(() => mock()).toThrow(/a Set holds one copy of a member/);
  });
});

describe('mock: a contains child whose matcher reads the string value sets', () => {
  // The matcher must read `{val}` as the validator does, or filler entries also match and blow `maxContains`.
  it('allowedValues: exactly the asked count of matching entries', () => {
    const schema = RT.array(TF.string(), {
      minItems: 3,
      contains: TF.string({allowedValues: {val: ['x']}}),
      minContains: 1,
      maxContains: 1,
    });
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) {
      const value = mock();
      expect(validate(value), JSON.stringify(value)).toBe(true);
      expect(value.filter((entry) => entry === 'x')).toHaveLength(1);
    }
  });

  it('allowedChars: the matcher tests the char set instead of throwing', () => {
    const schema = RT.array(TF.string(), {contains: TF.string({allowedChars: {val: 'ab'}, minLength: 2}), minContains: 2});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
});

describe('mock: a contains child read through the shared string acceptor', () => {
  // maxContains 1: a matcher that over-matches lets a filler entry count too, and the draw fails its validator.
  const bounds = {minItems: 2, minContains: 1, maxContains: 1} as const;
  const disallowedChars = RT.array(TF.string(), {
    ...bounds,
    contains: TF.string({
      disallowedChars: {val: 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ', mockSamples: '0123456789'},
    }),
  });
  const disallowedValues = RT.array(TF.string({allowedValues: {val: ['x', 'y']}}), {
    ...bounds,
    contains: TF.string({disallowedValues: {val: ['x'], mockSamples: ['y']}}),
  });
  const isRegex = RT.array(TF.string(), {...bounds, contains: TF.regexString()});
  const contentMediaType = RT.array(TF.string(), {...bounds, contains: TF.string({contentMediaType: 'application/json'})});
  const astralMinLength = RT.array(TF.string(), {
    ...bounds,
    contains: TF.string({allowedChars: {val: '💩'}, minLength: 2, maxLength: 2}),
  });
  const cases: ReadonlyArray<[string, () => (v: unknown) => boolean, () => () => unknown]> = [
    ['disallowedChars', () => createValidateFn(disallowedChars), () => createMockDataFn(disallowedChars)],
    ['disallowedValues', () => createValidateFn(disallowedValues), () => createMockDataFn(disallowedValues)],
    ['isRegex', () => createValidateFn(isRegex), () => createMockDataFn(isRegex)],
    ['contentMediaType', () => createValidateFn(contentMediaType), () => createMockDataFn(contentMediaType)],
    ['astralMinLength', () => createValidateFn(astralMinLength), () => createMockDataFn(astralMinLength)],
  ];
  for (const [name, getValidate, getMock] of cases) {
    it(`${name}: every draw validates`, () => {
      const validate = getValidate();
      const mock = getMock();
      for (let i = 0; i < 100; i++) {
        const value = mock();
        expect(validate(value), JSON.stringify(value)).toBe(true);
      }
    });
  }
});

// The mock dedupe keys entries with its own twin of the validator's canonical form: the two must split values alike.
describe('mock: the uniqueItems twin agrees with the validator, kind by kind', () => {
  type UniqueUnknowns = TF.FormattedArray<unknown[], {uniqueItems: true}>;
  type UniqueMembers = TF.FormattedSet<Set<unknown>, {uniqueItems: true}>;
  type UniquePairs = TF.FormattedMap<Map<unknown, unknown>, {uniqueItems: true}>;
  const fn = () => 1;
  const regexp = /a/;
  const arrays: unknown[][] = [
    [{a: 1, b: undefined}, {a: 1}],
    [
      {a: 1, f: () => 1},
      {a: 1, f: () => 2},
    ],
    [() => 1, () => 1],
    [fn, fn],
    [[Symbol('a')], [Symbol('a')]],
    [/a/, /a/],
    [regexp, regexp],
    [new Uint8Array([1]), new Uint8Array([1])],
    [new Set([1, 2]), new Set([2, 1])],
    [new Date(1), new Date(1)],
  ];
  const twinAccepts = (value: unknown, name: string) => structuralFormatAccepts(value, {name, params: {uniqueItems: true}});

  it('arrays', () => {
    const validate = createValidateFn<UniqueUnknowns>();
    for (const items of arrays) expect(twinAccepts(items, 'formattedArray')).toBe(validate(items));
  });

  it('Sets', () => {
    const validate = createValidateFn<UniqueMembers>();
    for (const items of arrays) expect(twinAccepts(new Set(items), 'formattedSet')).toBe(validate(new Set(items)));
  });

  it('Maps', () => {
    const validate = createValidateFn<UniquePairs>();
    for (const items of arrays) {
      const pairs = new Map<unknown, unknown>(items.map((item) => [{k: 1, item}, 'x']));
      expect(twinAccepts(pairs, 'formattedMap')).toBe(validate(pairs));
    }
  });
});

describe('mock: uniqueItems over non-data compares by reference', () => {
  type UniqueCallbacks = TF.FormattedArray<(() => void)[], {uniqueItems: true; minItems: 3}>;
  const callbacks: UniqueCallbacks = [() => {}, () => {}, () => {}];

  it('fresh functions with the same source are distinct entries (static and reflection)', () => {
    for (const mock of [
      createMockDataFn<UniqueCallbacks>(undefined, {mock: {nonDataTypes: true}}),
      createMockDataFn(callbacks, {mock: {nonDataTypes: true}}),
    ]) {
      const drawn = mock() as unknown[];
      expect(drawn.length).toBeGreaterThanOrEqual(3);
      expect(new Set(drawn).size).toBe(drawn.length);
    }
  });
});

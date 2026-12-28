// Nothing here may call createFormatTransformFn: it would load the transforms another way and hide a lost one.

import {describe, expect, it} from 'vitest';
import {createMockDataFn, type MockNodeHook, type MockStep} from '@mionjs/run-types/mocking';
import type {TypeFormat} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// mockSamples are not part of a type id, so each type needs its own maxLength.
type Low = TF.String<{maxLength: 921; transform: {lowercase: true}; mockSamples: ['A', 'B']}>;
type Twice = TF.String<{maxLength: 922; transform: {replaceAll: {searchValue: 'a'; replaceValue: 'aa'}}; mockSamples: ['a']}>;
type Same = TF.String<{maxLength: 923; transform: {lowercase: true}; mockSamples: ['C', 'c']}>;
type Mail = TypeFormat<
  string,
  'email',
  {localPart: {maxLength: 924; mockSamples: ['Me']; transform: {lowercase: true}}; domain: {mockSamples: ['Example.com']}},
  never
>;

interface Holder {
  prop: Low;
  maybe?: Low;
  list: Low[];
  pair: [Low, Low];
  byKey: Map<Low, Low>;
  members: Set<Low>;
  record: Record<string, Low>;
  either: Low | null;
  deep: {inner: {low: Low}[]};
  mail: Mail;
}

const SEEDS = Array.from({length: 50}, (_, index) => index + 1);

/** Every string of a value, keys of a Map included. **/
function strings(value: unknown): string[] {
  if (typeof value === 'string') return [value];
  if (value instanceof Map) return [...value].flatMap(strings);
  if (value instanceof Set) return [...value].flatMap(strings);
  return value !== null && typeof value === 'object' ? Object.values(value).flatMap(strings) : [];
}

/** Supplies `value` at the node the steps lead to. **/
function supplyAt(target: string, value: unknown): MockNodeHook<string> {
  return {
    root: '',
    descend: (cursor, step: MockStep) => `${cursor}/${step.kind}`,
    value: (cursor) => (cursor === target ? {value: structuredClone(value)} : undefined),
  };
}

describe('mock applies the transform of a format below the root', () => {
  it('in every container', () => {
    const mock = createMockDataFn<Holder>();
    let seen = 0;
    for (const seed of SEEDS) {
      const drawn = mock({mock: {seed}});
      const texts = strings(drawn);
      seen += texts.length;
      expect(texts.filter((text) => !['a', 'b', 'me@Example.com'].includes(text))).toEqual([]);
      expect(drawn.mail).toBe('me@Example.com');
    }
    expect(seen).toBeGreaterThan(SEEDS.length * 10);
  });

  it('for a type read from a value', () => {
    const value: {low: Low; list: Low[]} = {low: 'a', list: []};
    const drawn = createMockDataFn(value)({mock: {seed: 1, arrayLength: 2}});
    expect(strings(drawn).filter((text) => text !== 'a' && text !== 'b')).toEqual([]);
    expect(drawn.list).toHaveLength(2);
  });

  it('once, in a formatted list too', () => {
    expect(createMockDataFn<Twice>()()).toBe('aa');
    expect(createMockDataFn<TF.FormattedArray<Twice[], {minItems: 1; maxItems: 1}>>()()).toEqual(['aa']);
    expect(createMockDataFn<{list: TF.FormattedArray<Twice[], {minItems: 1; maxItems: 1}>}>()()).toEqual({list: ['aa']});
  });

  it('before the values are compared: equal ones are no longer two distinct items', () => {
    type Pair = TF.FormattedArray<Same[], {minItems: 2; uniqueItems: true}>;
    expect(() => createMockDataFn<Pair>()()).toThrow('cannot produce 2 distinct values');
    type Members = TF.FormattedSet<Set<Same>, {minItems: 2}>;
    expect(() => createMockDataFn<Members>()()).toThrow('Cannot mock a structural format');
  });

  it('to the keys a propertyNames rule draws', () => {
    type Named = TF.FormattedObject<Record<string, number>, {propertyNames: Low}>;
    const mock = createMockDataFn<Named>();
    const keys = new Set(SEEDS.flatMap((seed) => Object.keys(mock({mock: {seed}}))));
    expect([...keys].sort()).toEqual(['a', 'b']);
  });
});

describe('a formatted collection runs its own transform on a value supplied whole', () => {
  type Rows = TF.FormattedArray<{a: Low}[], {minItems: 1; maxItems: 2}>;

  it('rewrites a list the hook supplies', () => {
    expect(createMockDataFn<Rows>()({hook: supplyAt('', [{a: 'A'}])})).toEqual([{a: 'a'}]);
  });

  it('leaves an item the hook supplies as it is', () => {
    const rows = createMockDataFn<Rows>()({hook: supplyAt('/item', {a: 'A'})});
    expect(rows.length).toBeGreaterThan(0);
    expect(rows.every((row) => row.a === 'A')).toBe(true);
  });

  it('leaves an unformatted part the hook supplies as it is', () => {
    type Row = TF.FormattedObject<{list: Low[]}, {minProperties: 1}>;
    expect(createMockDataFn<Row>()({hook: supplyAt('/property', ['A'])})).toEqual({list: ['A']});
  });

  it('rewrites a string the hook supplies inside the list', () => {
    const rows = createMockDataFn<Rows>()({hook: supplyAt('/item/property', 'Z')});
    expect(rows.every((row) => row.a === 'z')).toBe(true);
  });
});

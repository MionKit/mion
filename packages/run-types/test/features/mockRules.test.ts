// What a mock with `contains`, `patternProperties` or `propertyNames` says when no value fits.

import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {mockKeyOrder} from '../../src/mocking/mockDraw-pure-fns.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {runTypeOf} from '../util/generatedMockCase.ts';
import {checkSameValues} from '../util/sameValues.ts';

const SUPPLY = 'Supply its values with a mock hook that satisfies the constraint.';

// Every item without `a` or with a number matches, so no filler is left.
type NoFiller = TF.FormattedArray<{a?: number}[], {contains: {a?: number}; minContains: 0; minItems: 1; maxItems: 4}>;
type Clash = TF.FormattedArray<string[], {contains: number}>;
type SetClash = TF.FormattedSet<Set<string>, {contains: number}>;
type MapClash = TF.FormattedMap<Map<string, number>, {contains: [string, string]}>;
type PatternClash = TF.FormattedObject<{a: string}, {patternProperties: {'^a': number}}>;
type NameRefused = TF.FormattedObject<{ab: string}, {propertyNames: TF.String<{maxLength: 1}>}>;
type IndexClash = TF.FormattedObject<[string, number], {patternProperties: {'^0$': number}}>;
type TwoRules = TF.FormattedArray<TF.FormattedArray<string[], {contains: 'x'; maxItems: 6}>, {contains: TF.IPv4; minContains: 2}>;

const messageOf = (run: () => unknown): string => {
  try {
    return `no error: ${JSON.stringify(run())}`;
  } catch (error) {
    return (error as Error).message;
  }
};
const seeded = (mock: (options: {mock: {seed: number}}) => unknown) => () => mock({mock: {seed: 1}});

describe('a mock no value can fill', () => {
  it('has no filler that is not a match', () => {
    const none = [{a: 1}] as NoFiller;
    const text = 'Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. ';
    for (const mock of [createMockDataFn<NoFiller>(), createMockDataFn(none)]) {
      expect(messageOf(seeded(mock))).toBe(`${text}Supply its values with a mock hook that satisfies them.`);
      expect(mock({hook: {root: 0, value: () => ({value: none})}})).toEqual([{a: 1}]);
    }
  });

  it('names the rule and what it clashes with', () => {
    expect({
      list: messageOf(seeded(createMockDataFn<Clash>())),
      set: messageOf(seeded(createMockDataFn<SetClash>())),
      map: messageOf(seeded(createMockDataFn<MapClash>())),
      pattern: messageOf(seeded(createMockDataFn<PatternClash>())),
      name: messageOf(seeded(createMockDataFn<NameRefused>())),
      index: messageOf(seeded(createMockDataFn<IndexClash>())),
    }).toEqual({
      list: 'Cannot mock contains: the contains child and the items type are contradictory. Supply its values with a mock hook.',
      set: 'Cannot mock contains: the contains child and the Set member type are contradictory. Supply its values with a mock hook.',
      map: 'Cannot mock contains: the contains child and the Map entry type are contradictory (a Map entry is its [key, value] pair). Supply its values with a mock hook.',
      pattern: `Cannot mock a constrained child (no value found for property 'a' that fits patternProperties and its own type). ${SUPPLY}`,
      name: `Cannot mock a constrained child (closed or propertyNames refuses property 'ab'). ${SUPPLY}`,
      index: `Cannot mock a constrained child (no value found for index 0 that fits patternProperties and its own type). ${SUPPLY}`,
    });
  });
});

describe('two `contains` on one list', () => {
  it('meets both, as the walker does', async () => {
    const list = ['x', '1.1.1.1', '1.1.1.2'] as unknown as TwoRules;
    const isValid = createValidateFn<TwoRules>();
    for (const mock of [createMockDataFn<TwoRules>(), createMockDataFn(list)]) {
      for (let seed = 1; seed <= 10; seed++) expect(isValid(mock({mock: {seed}}))).toBe(true);
    }
    const report = await checkSameValues(runTypeOf(getRunTypeId<TwoRules>()), {title: 'two', seeds: [1, 2, 3, 4, 5]});
    expect([report.generated, report.difference]).toEqual([true, undefined]);
  });
});

describe('mockKeyOrder', () => {
  it('lists the keys of two objects as JavaScript does', () => {
    const keyOrder = getRTUtils().getPureFn(mockKeyOrder) as (first: string[], second: string[]) => string[];
    const keys = ['b', '10', '01', '2', '4294967295', '4294967294', '-1', '1.5', '0', 'a', ' 1', '12345678901'];
    for (let cut = 0; cut <= keys.length; cut++) {
      const [first, second] = [keys.slice(0, cut), keys.slice(cut)];
      const entries = [...first, ...second].map((key) => [key, 1]);
      expect(keyOrder(first, second)).toEqual(Object.keys(Object.fromEntries(entries)));
    }
  });
});

import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, registerMockGenerator} from '@mionjs/run-types/mocking';
import {expectSeedsValid, seedsWhere} from '../../util/mockSeeds.ts';

declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    unionFallbackThrows: true;
  }
}

describe('a union tries its next arm after every sampling failure', () => {
  type TooFewDistinct = TF.FormattedArray<(1 | 2)[], {minItems: 5; uniqueItems: true}> | string;
  type NoCandidate = TF.FormattedArray<never[], {minItems: 1}> | string;
  type Contradictory = TF.FormattedArray<number[], {contains: boolean}> | string;
  type ContradictorySet = TF.FormattedSet<Set<number>, {contains: boolean}> | string;
  type CollapsedSet = TF.FormattedSet<Set<1 | number>, {contains: 1; minContains: 2}> | string;
  type FewContains = TF.FormattedArray<number[], {contains: 1; minContains: 2; uniqueItems: true}> | string;
  type TupleContains = TF.FormattedArray<[string | number, string | number], {contains: string; minContains: 0; maxContains: 1}>;
  type LongDomain = TF.Domain<{minLength: 200}>;
  type RequiredSlots = TF.FormattedArray<[string, string, string], {maxItems: 2}> | string;
  const isText = (value: unknown): boolean => typeof value === 'string';

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<TooFewDistinct>(), isText);
    expectSeedsValid(createMockDataFn<NoCandidate>(), isText);
    // @mion-downgrade-error format-invalid-params
    expectSeedsValid(createMockDataFn<Contradictory>(), isText);
    // @mion-downgrade-error format-invalid-params
    expectSeedsValid(createMockDataFn<ContradictorySet>(), isText);
    expectSeedsValid(createMockDataFn<CollapsedSet>(), isText);
    expectSeedsValid(createMockDataFn<FewContains>(), isText);
    expectSeedsValid(createMockDataFn<RequiredSlots>(), isText);
    // @mion-downgrade-error format-sample-out-of-bounds
    expectSeedsValid(createMockDataFn<LongDomain | number>(), (value) => typeof value === 'number');
    expectSeedsValid(createMockDataFn<TupleContains | boolean>(), createValidateFn<TupleContains | boolean>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const list = RT.array(RT.union([RT.literal(1), RT.literal(2)]), {minItems: 5, uniqueItems: true});
    expectSeedsValid(createMockDataFn(RT.union([list, TF.string()])), isText);
  });

  it('an explicit unionIndex has no next arm', () => {
    const mock = createMockDataFn<TooFewDistinct>();
    expect(() => mock({mock: {seed: 1, unionIndex: 1}})).toThrow('cannot produce 5 distinct values');
  });

  it('a schema that is empty on paper still throws', () => {
    type Empty = TF.FormattedArray<number[], {contains: number; minContains: 3; maxContains: 2}> | string;
    // @mion-downgrade-error format-invalid-params
    const mock = createMockDataFn<Empty>();
    const attempt = (): number[] => seedsWhere(mock, () => true);
    expect(attempt).toThrow('no value meets them');
  });

  it('an error of the caller still throws', () => {
    registerMockGenerator('unionFallbackThrows', () => {
      throw new Error('from the caller');
    });
    const mock = createMockDataFn<TF.String<{generator: 'unionFallbackThrows'; maxLength: 20}> | number>();
    expect(() => seedsWhere(mock, () => true)).toThrow('from the caller');
  });
});

describe('unionIndex must be a whole number', () => {
  const message = 'unionIndex must be between 0 and the number of types in the union.';

  it('static createMockDataFn<T>()', () => {
    const mock = createMockDataFn<string | number>();
    for (const unionIndex of [0.5, 1.5, NaN, -0.5]) expect(() => mock({mock: {unionIndex}})).toThrow(message);
  });

  it('value-first createMockDataFn(schema)', () => {
    const mock = createMockDataFn(RT.union([TF.string(), TF.number()]));
    expect(() => mock({mock: {unionIndex: 0.5}})).toThrow(message);
  });
});

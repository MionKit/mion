import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid, expectSeedsInvalid} from '../../util/mockSeeds.ts';

describe('a rest that is not last is flattened where it sits', () => {
  type MidRest = [boolean, ...string[], number];
  type FirstRest = [...string[], number];

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<MidRest>(), createValidateFn<MidRest>());
    expectSeedsValid(createMockDataFn<FirstRest>(), createValidateFn<FirstRest>());
  });

  it('keeps its draws: the values the slots give apart', () => {
    const flat = createMockDataFn<MidRest>();
    const apart = createMockDataFn<[boolean, string[], number]>();
    for (let seed = 1; seed <= 20; seed++) {
      const [first, middle, last] = apart({mock: {seed}});
      expect(flat({mock: {seed}})).toEqual([first, ...middle, last]);
    }
  });

  it('counts and key rules read the slot each item sits in', () => {
    type Counted = TF.FormattedArray<MidRest, {minItems: 4}>;
    type Ruled = TF.FormattedObject<[boolean, ...unknown[], number], {patternProperties: {'^1$': number}; minProperties: 3}>;
    expectSeedsValid(createMockDataFn<Counted>(), createValidateFn<Counted>());
    expectSeedsValid(createMockDataFn<Ruled>(), createValidateFn<Ruled>());
  });

  it('a contains child with such a tuple matches its own mocks', () => {
    type Holder = TF.FormattedArray<(MidRest | string)[], {contains: MidRest}>;
    expectSeedsValid(createMockDataFn<Holder>(), createValidateFn<Holder>());
  });

  it('invalid mocks are refused', () => {
    expectSeedsInvalid(createMockDataFn<MidRest>(), createValidateFn<MidRest>());
  });
});

describe('uniqueItems over a tuple never moves a slot', () => {
  type TwoDigits = TF.FormattedArray<[1 | 2 | 3, 1 | 2 | 3], {uniqueItems: true}>;
  type Optionals = TF.FormattedArray<[string?, string?, number?], {uniqueItems: true}>;
  type RestDigits = TF.FormattedArray<[1 | 2, ...(1 | 2 | 3)[], 'end'], {uniqueItems: true}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<TwoDigits>(), createValidateFn<TwoDigits>());
    expectSeedsValid(createMockDataFn<Optionals>(), createValidateFn<Optionals>());
    expectSeedsValid(createMockDataFn<RestDigits>(), createValidateFn<RestDigits>());
  });
});

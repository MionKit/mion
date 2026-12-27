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
    type EndedRest = TF.FormattedObject<MidRest, {patternProperties: {'^1$': number}}>;
    expectSeedsValid(createMockDataFn<Counted>(), createValidateFn<Counted>());
    // No string fits the rule at index 1, so the rest ends and the number moves there.
    expectSeedsValid(createMockDataFn<EndedRest>(), (value) => (value as unknown[]).length === 2);
    expectSeedsValid(createMockDataFn<Ruled>(), createValidateFn<Ruled>());
  });

  it('a contains child with such a tuple matches its own mocks', () => {
    type Holder = TF.FormattedArray<(MidRest | string)[], {contains: MidRest}>;
    expectSeedsValid(createMockDataFn<Holder>(), createValidateFn<Holder>());
  });

  it('invalid mocks are refused', () => {
    expectSeedsInvalid(createMockDataFn<MidRest>(), createValidateFn<MidRest>());
  });

  it('invalid mocks of a closing rest keep their values', () => {
    const mock = createMockDataFn<[string, ...number[]]>();
    const options = {invalid: true, maxRandomItemsLength: 4, maxRandomStringLength: 3, stringCharSet: 'ab'};
    expect(mock({mock: {...options, seed: 7}})).toEqual([123, 4723, 9090, 1859]);
    expect(mock({mock: {...options, seed: 12}})).toEqual(['aa', 5798, 'not-a-number', 5560]);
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

describe('a maximum on a tuple never cuts a required slot', () => {
  type MaxMidRest = TF.FormattedArray<[boolean, ...string[], number], {maxItems: 3}>;
  type MaxMidRestKeys = TF.FormattedObject<[boolean, ...string[], number], {maxProperties: 3}>;
  type MaxOptionals = TF.FormattedArray<[string, number?, boolean?], {maxItems: 2}>;
  type TooShort = TF.FormattedArray<[string, string, string], {maxItems: 2}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<MaxMidRest>(), createValidateFn<MaxMidRest>());
    expectSeedsValid(createMockDataFn<MaxMidRestKeys>(), createValidateFn<MaxMidRestKeys>());
    expectSeedsValid(createMockDataFn<MaxOptionals>(), createValidateFn<MaxOptionals>());
  });

  it('cuts the rest from its end: the rest keeps its first item', () => {
    const cut = createMockDataFn<MaxMidRest>();
    type Whole = [boolean, ...string[], number];
    const whole = createMockDataFn<Whole>();
    for (let seed = 1; seed <= 20; seed++) {
      const full = whole({mock: {seed}}) as unknown[];
      const expected = full.length <= 3 ? full : [full[0], full[1], full[full.length - 1]];
      expect(cut({mock: {seed}})).toEqual(expected);
    }
  });

  it('fails when the required slots alone pass the maximum', () => {
    expect(() => createMockDataFn<TooShort>()({mock: {seed: 1}})).toThrow('Cannot mock a structural format: 32 candidates');
  });
});

import {describe, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../../util/mockSeeds.ts';

describe('multipleOf and whole numbers stay inside the bounds', () => {
  type Tens = TF.Number<{min: 5; max: 12; multipleOf: 10}>;
  type NegativeTens = TF.Number<{min: -12; max: -5; multipleOf: 10}>;
  type IntegerTens = TF.Number<{min: 5; max: 32; multipleOf: 10; integer: true}>;
  type ExclusiveTens = TF.Number<{gt: 10; lt: 30; multipleOf: 10}>;
  type Tenths = TF.Number<{min: 0.25; max: 0.55; multipleOf: 0.1}>;
  type Quarters = TF.Number<{min: 0.3; max: 0.8; multipleOf: 0.25}>;
  type BigTens = TF.BigInt<{min: 5n; max: 12n; multipleOf: 10n}>;
  type NegativeBigTens = TF.BigInt<{min: -12n; max: -5n; multipleOf: 10n}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Tens>(), createValidateFn<Tens>());
    expectSeedsValid(createMockDataFn<NegativeTens>(), createValidateFn<NegativeTens>());
    expectSeedsValid(createMockDataFn<IntegerTens>(), createValidateFn<IntegerTens>());
    expectSeedsValid(createMockDataFn<ExclusiveTens>(), createValidateFn<ExclusiveTens>());
    expectSeedsValid(createMockDataFn<Tenths>(), createValidateFn<Tenths>());
    expectSeedsValid(createMockDataFn<Quarters>(), createValidateFn<Quarters>());
    expectSeedsValid(createMockDataFn<BigTens>(), createValidateFn<BigTens>());
    expectSeedsValid(createMockDataFn<NegativeBigTens>(), createValidateFn<NegativeBigTens>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = TF.number({min: 5, max: 12, multipleOf: 10});
    expectSeedsValid(createMockDataFn(schema), (value) => value === 10);
  });
});

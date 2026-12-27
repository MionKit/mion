import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid, seedsWhere} from '../../util/mockSeeds.ts';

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

describe('bigint bounds past the safe number range', () => {
  type AboveSafe = TF.BigInt<{min: 9100000000000000000n}>;
  type BelowSafe = TF.BigInt<{max: -9100000000000000000n}>;
  type AboveDefault = TF.BigInt<{min: 200000n}>;
  type Wide = TF.BigInt<{min: -9223372036854775808n; max: 9223372036854775807n}>;
  type HighMultiple = TF.BigInt<{min: 9100000000000000001n; max: 9100000000000000012n; multipleOf: 10n}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<AboveSafe>(), createValidateFn<AboveSafe>());
    expectSeedsValid(createMockDataFn<BelowSafe>(), createValidateFn<BelowSafe>());
    expectSeedsValid(createMockDataFn<AboveDefault>(), createValidateFn<AboveDefault>());
    expectSeedsValid(createMockDataFn<HighMultiple>(), createValidateFn<HighMultiple>());
  });

  it('a wide range reaches past the safe numbers', () => {
    const mock = createMockDataFn<Wide>();
    expectSeedsValid(mock, createValidateFn<Wide>());
    const past = seedsWhere(mock, (value) => (value as bigint) > BigInt(Number.MAX_SAFE_INTEGER));
    expect(past.length).toBeGreaterThan(20);
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = TF.bigInt({min: 9100000000000000000n});
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema));
  });
});

describe('number limits past the default range, or closer than the step of gt and lt', () => {
  type Above = TF.Number<{min: 200000}>;
  type Below = TF.Number<{max: -200000}>;
  type AboveInteger = TF.Number<{min: 200000; integer: true}>;
  type BelowInteger = TF.Number<{max: -200000; integer: true}>;
  type HalfPast = TF.Number<{min: 99999.5}>;
  type JustBelow = TF.Number<{max: -100000; integer: true}>;
  type Huge = TF.Number<{min: 1e22}>;
  type HugeExclusive = TF.Number<{gt: 1e22}>;
  type HugeNegative = TF.Number<{max: -1e22}>;
  type HugeInteger = TF.Number<{min: 1e22; integer: true}>;
  type HugeNegativeInteger = TF.Number<{max: -1e22; integer: true}>;
  type Largest = TF.Number<{min: 1.7e308}>;
  type BothAbove = TF.Number<{gt: 200000; lt: 300000}>;
  type Narrow = TF.Number<{gt: 5; lt: 5.5}>;
  type NarrowMin = TF.Number<{min: 5; lt: 5.5}>;
  type NarrowMax = TF.Number<{gt: 5; max: 5.5}>;
  type Tiny = TF.Number<{gt: 5; lt: 5.0000000001}>;
  type TinyFloat = TF.Number<{gt: 5; lt: 5.0000000001; float: true}>;
  type OneInteger = TF.Number<{gt: 5.5; lt: 7; integer: true}>;
  type RoundedInteger = TF.Number<{gt: 4.9; max: 5.5; integer: true}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Above>(), createValidateFn<Above>());
    expectSeedsValid(createMockDataFn<Below>(), createValidateFn<Below>());
    expectSeedsValid(createMockDataFn<AboveInteger>(), createValidateFn<AboveInteger>());
    expectSeedsValid(createMockDataFn<BelowInteger>(), createValidateFn<BelowInteger>());
    expectSeedsValid(createMockDataFn<HalfPast>(), createValidateFn<HalfPast>());
    expectSeedsValid(createMockDataFn<JustBelow>(), createValidateFn<JustBelow>());
    expectSeedsValid(createMockDataFn<Huge>(), createValidateFn<Huge>());
    expectSeedsValid(createMockDataFn<HugeExclusive>(), createValidateFn<HugeExclusive>());
    expectSeedsValid(createMockDataFn<HugeNegative>(), createValidateFn<HugeNegative>());
    expectSeedsValid(createMockDataFn<HugeInteger>(), createValidateFn<HugeInteger>());
    expectSeedsValid(createMockDataFn<HugeNegativeInteger>(), createValidateFn<HugeNegativeInteger>());
    expectSeedsValid(createMockDataFn<Largest>(), createValidateFn<Largest>());
    expectSeedsValid(createMockDataFn<BothAbove>(), createValidateFn<BothAbove>());
    expectSeedsValid(createMockDataFn<Narrow>(), createValidateFn<Narrow>());
    expectSeedsValid(createMockDataFn<NarrowMin>(), createValidateFn<NarrowMin>());
    expectSeedsValid(createMockDataFn<NarrowMax>(), createValidateFn<NarrowMax>());
    expectSeedsValid(createMockDataFn<Tiny>(), createValidateFn<Tiny>());
    expectSeedsValid(createMockDataFn<TinyFloat>(), createValidateFn<TinyFloat>());
    expect(new Set(expectSeedsValid(createMockDataFn<OneInteger>(), createValidateFn<OneInteger>()))).toEqual(new Set([6]));
    expect(new Set(expectSeedsValid(createMockDataFn<RoundedInteger>(), createValidateFn<RoundedInteger>()))).toEqual(
      new Set([5])
    );
  });

  it('the range is really spread', () => {
    expect(new Set(expectSeedsValid(createMockDataFn<Above>(), createValidateFn<Above>())).size).toBeGreaterThan(190);
    expect(new Set(expectSeedsValid(createMockDataFn<Huge>(), createValidateFn<Huge>())).size).toBeGreaterThan(190);
    expect(new Set(expectSeedsValid(createMockDataFn<Tiny>(), createValidateFn<Tiny>())).size).toBeGreaterThan(190);
  });

  it('value-first createMockDataFn(schema)', () => {
    const above = TF.number({min: 200000});
    expectSeedsValid(createMockDataFn(above), createValidateFn(above));
    const below = TF.number({max: -200000});
    expectSeedsValid(createMockDataFn(below), createValidateFn(below));
    const aboveInteger = TF.number({min: 200000, integer: true});
    expectSeedsValid(createMockDataFn(aboveInteger), createValidateFn(aboveInteger));
    const belowInteger = TF.number({max: -200000, integer: true});
    expectSeedsValid(createMockDataFn(belowInteger), createValidateFn(belowInteger));
    const huge = TF.number({min: 1e22});
    expectSeedsValid(createMockDataFn(huge), createValidateFn(huge));
    const hugeNegative = TF.number({max: -1e22});
    expectSeedsValid(createMockDataFn(hugeNegative), createValidateFn(hugeNegative));
    const hugeInteger = TF.number({min: 1e22, integer: true});
    expectSeedsValid(createMockDataFn(hugeInteger), createValidateFn(hugeInteger));
    const hugeNegativeInteger = TF.number({max: -1e22, integer: true});
    expectSeedsValid(createMockDataFn(hugeNegativeInteger), createValidateFn(hugeNegativeInteger));
    const bothAbove = TF.number({gt: 200000, lt: 300000});
    expectSeedsValid(createMockDataFn(bothAbove), createValidateFn(bothAbove));
    const narrow = TF.number({gt: 5, lt: 5.5});
    expectSeedsValid(createMockDataFn(narrow), createValidateFn(narrow));
    const narrowMin = TF.number({min: 5, lt: 5.5});
    expectSeedsValid(createMockDataFn(narrowMin), createValidateFn(narrowMin));
    const narrowMax = TF.number({gt: 5, max: 5.5});
    expectSeedsValid(createMockDataFn(narrowMax), createValidateFn(narrowMax));
    const oneInteger = TF.number({gt: 5.5, lt: 7, integer: true});
    expectSeedsValid(createMockDataFn(oneInteger), createValidateFn(oneInteger));
  });

  it('crossed limits that are always right keep their seeded values', () => {
    const seeded = (mock: (options: {mock: {seed: number}}) => number): number[] => [1, 2].map((seed) => mock({mock: {seed}}));
    expect(seeded(createMockDataFn<TF.Number<{gt: 5; lt: 6}>>())).toEqual([5.798836015630513, 5.232829297194257]);
    expect(seeded(createMockDataFn<TF.Number<{gt: 99999}>>())).toEqual([99999.79883601563, 99999.2328292972]);
    expect(seeded(createMockDataFn<TF.Number<{min: 100000; integer: true}>>())).toEqual([100000, 100000]);
    expect(seeded(createMockDataFn<TF.Number<{min: 200000; multipleOf: 10}>>())).toEqual([200000, 200000]);
    expect(seeded(createMockDataFn<TF.Number<{gt: 5; lt: 10}>>())).toEqual([6.60349195310846, 8.301512108417228]);
  });
});

describe('bigint with an inclusive and an exclusive limit takes the stricter one', () => {
  type Min = TF.BigInt<{min: 5n; gt: 0n; max: 9n}>;
  type Max = TF.BigInt<{max: -5n; lt: 0n; min: -9n}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
    expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const min = TF.bigInt({min: 5n, gt: 0n, max: 9n});
    expectSeedsValid(createMockDataFn(min), createValidateFn(min));
    const max = TF.bigInt({max: -5n, lt: 0n, min: -9n});
    expectSeedsValid(createMockDataFn(max), createValidateFn(max));
  });
});

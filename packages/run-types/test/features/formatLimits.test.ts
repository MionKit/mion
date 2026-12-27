import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';

describe('two limits on one side, one of them 0', () => {
  it('the stricter one counts', () => {
    type Above = TF.Positive & TF.Number<{gt: 5}>;
    const isAbove = createValidateFn<Above>();
    expect([0, 5, 5.5, 6].map((value) => isAbove(value))).toEqual([false, false, true, true]);
    type Below = TF.Negative & TF.Number<{lt: -5}>;
    const isBelow = createValidateFn<Below>();
    expect([0, -5, -5.5, -6].map((value) => isBelow(value))).toEqual([false, false, true, true]);
    const isBig = createValidateFn(TF.bigInt({min: 5n, gt: 0n}));
    expect([1n, 4n, 5n].map((value) => isBig(value))).toEqual([false, false, true]);
  });

  it('mocks stay inside', () => {
    type Between = TF.PositiveInt & TF.Number<{gt: 5; lt: 9}>;
    const isBetween = createValidateFn<Between>();
    const mock = createMockDataFn<Between>();
    for (let seed = 1; seed <= 50; seed++) expect(isBetween(mock({mock: {seed}}))).toBe(true);
  });
});

describe('limits no value fits', () => {
  // Each call is a format-invalid-params error, downgraded; an unused downgrade prints comment-downgrade-error-unused.
  it('are build errors in a type', () => {
    // @mion-downgrade-error format-invalid-params
    const isNone = createValidateFn<TF.Number<{min: 5; max: 0}>>();
    expect([0, 3, 5].some((value) => isNone(value))).toBe(false);
    // @mion-downgrade-error format-invalid-params
    const isText = createValidateFn<TF.Number<{min: 5; max: 0}> | string>();
    expect([3, 'a'].map((value) => isText(value))).toEqual([false, true]);
  });

  it('are build errors in a builder', () => {
    // @mion-downgrade-error format-invalid-params
    const isNone = createValidateFn(TF.number({min: 5, max: 0}));
    expect([0, 3, 5].some((value) => isNone(value))).toBe(false);
    // @mion-downgrade-error format-invalid-params
    const isText = createValidateFn(RT.union([TF.number({min: 5, max: 0}), TF.string()]));
    expect([3, 'a'].map((value) => isText(value))).toEqual([false, true]);
  });
});

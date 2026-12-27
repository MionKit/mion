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

describe('formats joined on one value', () => {
  // A downgraded call checks the base type only.
  it('two different formats are a build error in a type', () => {
    // @mion-downgrade-error format-invalid-params
    const isText = createValidateFn<TF.Email & TF.String<{maxLength: 20}>>();
    expect(['a', 1].map((value) => isText(value))).toEqual([true, false]);
    // @mion-downgrade-error format-invalid-params
    const isAddress = createValidateFn<TF.IP & TF.Email>();
    expect(['a', 1].map((value) => isAddress(value))).toEqual([true, false]);
    // @mion-downgrade-error format-invalid-params
    const isMember = createValidateFn<{a: TF.Email} & {a: TF.UUIDv4}>();
    expect([{a: 'a'}, {a: 1}].map((value) => isMember(value))).toEqual([true, false]);
  });

  it('two different formats are a build error in a builder', () => {
    // @mion-downgrade-error format-invalid-params
    const isText = createValidateFn(RT.intersection(TF.email(), TF.string({maxLength: 20})));
    expect(['a', 1].map((value) => isText(value))).toEqual([true, false]);
  });

  it('a param written twice is a build error', () => {
    // @mion-downgrade-error format-invalid-params
    const isNumber = createValidateFn<TF.Number<{min: 5} & {min: 6}>>();
    expect([1, 'a'].map((value) => isNumber(value))).toEqual([true, false]);
    // @mion-downgrade-error format-invalid-params
    const isMember = createValidateFn<{a: TF.Number<{min: 5}>} & {a: TF.Number<{min: 8}>}>();
    expect([{a: 1}, {a: 'a'}].map((value) => isMember(value))).toEqual([true, false]);
  });

  it('joined objects keep the limits of both members', () => {
    type Joined = {a: TF.Number<{min: 1}>} & {a: TF.Number<{max: 5}>};
    const isJoined = createValidateFn<Joined>();
    expect([0, 1, 5, 6].map((a) => isJoined({a}))).toEqual([false, true, true, false]);
    type SameId = {id: TF.UUIDv4} & {id: TF.UUIDv4};
    const isSame = createValidateFn<SameId>();
    expect([isSame({id: 'b7e6c2a4-6f0d-4c1e-9a53-0d8f5b1e2c37'}), isSame({id: 'x'})]).toEqual([true, false]);
  });
});

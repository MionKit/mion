// A record key is checked as a value of its type is: a wrong one is refused, never rewritten. The shared validation
// cases hold one row per format; this file holds what a key's format decides elsewhere.

import {describe, expect, it} from 'vitest';
import {
  createFormatTransformFn,
  createGetValidationErrorsFn,
  createJsonParseFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
  overrideFormatTransform,
  overrideValidate,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const uuid = '2f3e61d9-6e1d-4124-8e25-d3c2944275bd';
const day = new Date('2026-01-02T00:00:00.000Z');

type ByEmail = Record<TF.Email, number>;
type Member = Record<TF.Email, Date> | Record<TF.UUIDv4, Date> | Record<string, string>;
type Lower = Record<TF.Lowercase, TF.Lowercase>;
type ShortId = Record<`id-${string}` & TF.String<{maxLength: 6}>, number>;
type Either = Record<TF.Email | TF.UUIDv4, number>;
// An override holds for the whole program, so these two lengths are used nowhere else.
type MineKey = TF.String<{maxLength: 3701}>;
type OtherKey = TF.String<{maxLength: 3702}>;
type ScoreKey = TF.Number<{max: 3703}>;
type MyLowerKey = TF.String<{maxLength: 3704; transform: {lowercase: true}}>;
type Filled = TF.FormattedObject<Record<TF.UUIDv4, number>, {minProperties: 4}>;
type Full = TF.FormattedObject<Record<TF.String<{allowedValues: {val: ['a', 'b']}}>, number>, {minProperties: 3}>;

describe('a wrong key', () => {
  it('fails parse with the format and the key (static and reflect)', () => {
    const value: ByEmail = {};
    expect(getRunTypeId(value)).toBe(getRunTypeId<ByEmail>());
    for (const parse of [createParseFn<ByEmail>(), createParseFn(value)]) {
      expect(parse({'a@b.com': 1})).toEqual({'a@b.com': 1});
      expect(() => parse({nope: 1})).toThrow('expected email at $.nope');
    }
  });

  it('fails every JSON parser', () => {
    for (const parse of [
      createJsonParseFn<ByEmail>(),
      createJsonParseFn<ByEmail>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<ByEmail>(undefined, {strategy: 'compact'}),
    ]) {
      expect(parse('{"a@b.com":1}')).toEqual({'a@b.com': 1});
      expect(() => parse('{"nope":1}')).toThrow('expected email at $.nope');
    }
  });

  it('of a number format, or one a transform would change, fails parse', () => {
    const byNumber = createParseFn<Record<TF.Int8, number>>();
    const jsonByNumber = createJsonParseFn<Record<TF.Int8, number>>();
    expect(byNumber({5: 1})).toEqual({5: 1});
    for (const key of ['5000', '05', 'abc']) {
      expect(() => byNumber({[key]: 1}), key).toThrow(`at $.${key}`);
      expect(() => jsonByNumber(`{"${key}":1}`), key).toThrow(`at $.${key}`);
    }
    expect(() => createParseFn<Record<TF.Lowercase, number>>()({ABC: 1})).toThrow('at $.ABC');
  });

  it('of a template literal with a format fits both', () => {
    const validate = createValidateFn<ShortId>();
    expect(['id-1', 'id-1234', '1'].map((key) => validate({[key]: 1}))).toEqual([true, false, false]);
    expect(createGetValidationErrorsFn<ShortId>()({'id-1234': 1})).toHaveLength(1);
    expect(createParseFn<ShortId>()({'id-1': 1})).toEqual({'id-1': 1});
    expect(() => createParseFn<ShortId>()({'id-1234': 1})).toThrow('id-1234');
  });

  it('is an unknown key', () => {
    expect(createRemoveUnknownKeysFn<ByEmail>()({'a@b.com': 1, nope: 2} as ByEmail)).toEqual({'a@b.com': 1});
    expect(createValidateFn<ByEmail>(undefined, {checkUnknowns: true})({nope: 1})).toBe(false);
    expect(createGetValidationErrorsFn<ByEmail>(undefined, {checkUnknowns: true})({nope: 1})).toHaveLength(2);
    expect(createValidateFn<Either>(undefined, {checkUnknowns: true})({nope: 1})).toBe(false);
    expect(createGetValidationErrorsFn<Either>(undefined, {checkUnknowns: true})({nope: 1})).toEqual([
      {path: ['nope'], expected: 'never'},
    ]);
  });

  it('keeps its name and its value through a format transform', () => {
    const transform = createFormatTransformFn<Lower>();
    expect(transform({abc: 'ABC'} as Lower)).toEqual({abc: 'abc'});
    expect(transform({ABC: 'ABC'} as Lower)).toEqual({ABC: 'ABC'});
  });
});

describe('the key picks', () => {
  it('the member of a union', () => {
    const validate = createValidateFn<Member>();
    expect(validate({'a@b.com': day})).toBe(true);
    expect(validate({[uuid]: day})).toBe(true);
    expect(validate({nope: 'text'})).toBe(true);
    expect(validate({nope: day})).toBe(false);
    expect(createGetValidationErrorsFn<Member>()({nope: day})).toHaveLength(1);
  });
});

describe('a check of your own on the key type', () => {
  it('runs on each key', () => {
    overrideValidate<MineKey>((v): v is MineKey => typeof v === 'string' && v.startsWith('my'));
    expect(createValidateFn<Record<MineKey, number>>()({my1: 1})).toBe(true);
    expect(createValidateFn<Record<MineKey, number>>()({other: 1})).toBe(false);
    expect(createGetValidationErrorsFn<Record<MineKey, number>>()({other: 1})).toHaveLength(1);
    expect(createParseFn<Record<MineKey, number>>()({my1: 1})).toEqual({my1: 1});
    expect(() => createParseFn<Record<MineKey, number>>()({other: 1})).toThrow('at $.other');
  });

  it('a transform of your own refuses a key it would change', () => {
    overrideFormatTransform<OtherKey>((v) => v.replace('!', '') as typeof v);
    expect(createValidateFn<Record<OtherKey, number>>()({ab: 1})).toBe(true);
    expect(createValidateFn<Record<OtherKey, number>>()({'ab!': 1})).toBe(false);
    expect(createGetValidationErrorsFn<Record<OtherKey, number>>()({'ab!': 1})).toEqual([{path: ['ab!'], expected: 'never'}]);
    expect(() => createParseFn<Record<OtherKey, number>>()({'ab!': 1})).toThrow('at $');
  });

  it('a transform of a number key runs on the number', () => {
    overrideFormatTransform<ScoreKey>((v) => Math.abs(v) as typeof v);
    expect(createValidateFn<Record<ScoreKey, number>>()({5: 1})).toBe(true);
    expect(createGetValidationErrorsFn<Record<ScoreKey, number>>()({'-5': 1})).toEqual([{path: ['-5'], expected: 'never'}]);
  });

  it('is not reported as the work of a transform', () => {
    overrideValidate<MyLowerKey>((v): v is MyLowerKey => typeof v === 'string' && v.startsWith('my'));
    expect(createGetValidationErrorsFn<Record<MyLowerKey, number>>()({abc: 1})).toEqual([{path: ['abc'], expected: 'never'}]);
  });
});

describe('mocks', () => {
  it('draw keys the format takes', () => {
    const rows: [() => unknown, (value: unknown) => boolean][] = [
      [createMockDataFn<ByEmail>(), createValidateFn<ByEmail>()],
      [createMockDataFn<Lower>(), createValidateFn<Lower>()],
      [createMockDataFn<Filled>(), createValidateFn<Filled>()],
      [createMockDataFn<Record<TF.Int8, number>>(), createValidateFn<Record<TF.Int8, number>>()],
      [createMockDataFn<Record<TF.Negative, number>>(), createValidateFn<Record<TF.Negative, number>>()],
    ];
    for (const [mock, isValid] of rows) for (let i = 0; i < 30; i++) expect(isValid(mock())).toBe(true);
  });

  it('fill a minimum or throw', () => {
    const filled = createMockDataFn<Filled>();
    for (let i = 0; i < 30; i++) expect(Object.keys(filled({mock: {maxRandomItemsLength: 1}})).length).toBeGreaterThanOrEqual(4);
    expect(() => createMockDataFn<Full>()()).toThrow('Cannot mock');
  });
});

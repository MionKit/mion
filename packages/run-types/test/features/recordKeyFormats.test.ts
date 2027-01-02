// A wrong key is refused, never rewritten. The row per format is in test/suites/validation/Object.ts.

import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
  overrideFormatTransform,
  overrideGetValidationErrors,
  overrideValidate,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {rewriteFn} from '../util/rewriteFn.ts';

const uuid = '2f3e61d9-6e1d-4124-8e25-d3c2944275bd';
const day = new Date('2026-01-02T00:00:00.000Z');

type LongKey = string & {readonly __brand: 'recordKeyLong'};
type NeverDrawnKey = string & {readonly __brand: 'recordKeyNeverDrawn'};
type ByEmail = Record<TF.Email, number>;
type Member = Record<TF.Email, Date> | Record<TF.UUIDv4, Date> | Record<string, string>;
type Lower = Record<TF.Lowercase, TF.Lowercase>;
type ShortId = Record<`id-${string}` & TF.String<{maxLength: 6}>, number>;
type Either = Record<TF.Email | TF.UUIDv4, number>;
// An override holds for the whole program, so these limits are used nowhere else.
type MineKey = TF.String<{maxLength: 3701}>;
type OtherKey = TF.String<{maxLength: 3702}>;
type ScoreKey = TF.Number<{max: 3703}>;
type MyLowerKey = TF.String<{maxLength: 3704; transform: {lowercase: true}}>;
type Filled = TF.FormattedObject<Record<TF.UUIDv4, number>, {minProperties: 4}>;
type Full = TF.FormattedObject<Record<TF.String<{allowedValues: {val: ['a', 'b']}}>, number>, {minProperties: 3}>;

// Template keys with a format, for the mocks.
type Fixed = Record<`id-${string}` & TF.String<{length: 8}>, number>;
type TwoParts = Record<`${string}:${string}` & TF.String<{minLength: 6; maxLength: 9}>, number>;
type Numbered = Record<`n${number}-${string}` & TF.String<{maxLength: 40}>, number>;
type Digits = Record<`-${string}` & TF.String<{allowedChars: {val: '-0123456789'; mockSamples: ''}}>, number>;
type NoDigits = Record<`id-${string}` & TF.String<{disallowedChars: {val: '0123456789'; mockSamples: 'abc'}}>, number>;
type LowerId = Record<`id-${string}` & TF.Lowercase, number>;
type Chosen = Record<`id-${string}` & TF.String<{allowedValues: {val: ['id-a', 'id-b', 'other']}}>, number>;
type Patterned = Record<
  `id-${string}` & TF.String<{pattern: {source: '^id-[0-9]{3}$'; flags: ''; mockSamples: ['id-123', 'id-456']}}>,
  number
>;
type Staff = Record<`${string}@mion.io` & TF.Email, number>;
type Dashed = Record<`${string}-${string}` & TF.UUIDv4, number>;
type StartOfUuid = Record<`a${string}` & TF.UUIDv4, number>;
type Mailed = Record<`id-${string}` & TF.String<{maxLength: 6}>, TF.Email>;
type NoUuid = Record<`id-${string}` & TF.UUIDv4, number>;
type NoLower = Record<`ID-${string}` & TF.Lowercase, number>;
type TooLong = Record<`a-long-prefix-${string}` & TF.String<{maxLength: 4}>, number>;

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
    const transform = rewriteFn<Lower>();
    expect(transform({abc: 'ABC'} as Lower)).toEqual({abc: 'abc'});
    expect(transform({ABC: 'ABC'} as Lower)).toEqual({ABC: 'ABC'});
  });
});

describe('two rules for the same keys', () => {
  // TypeScript joins the two values, so both are asked for.
  type Joined = Record<string, {a: number}> & {[key: string]: {b: number}};

  it('ask for both values (static and reflect)', () => {
    const value: Joined = {k: {a: 1, b: 2}};
    expect(getRunTypeId(value)).toBe(getRunTypeId<Joined>());
    for (const validate of [createValidateFn<Joined>(), createValidateFn(value)]) {
      expect(validate({k: {a: 1, b: 2}})).toBe(true);
      expect(validate({k: {a: 1}})).toBe(false);
      expect(validate({k: {b: 2}})).toBe(false);
    }
  });

  it('with one value work as one', () => {
    type Days = {[key: Uppercase<string>]: Date; [key: string]: Date};
    const value = {AB: day, ab: day} as Days;
    for (const validate of [createValidateFn<Days>(), createValidateFn(value)]) {
      expect(validate(value)).toBe(true);
      expect(validate({AB: 1})).toBe(false);
    }
    expect(createParseFn<Days>()(JSON.parse(JSON.stringify(value)))).toEqual(value);
    expect(createJsonParseFn<Days>()(JSON.stringify(value))).toEqual(value);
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

// scriptc refuses to compile a brand key beside a `string` one, so these run on Node only.
type BesideA = string & {readonly __brand: 'recordKeyBesideA'};
overrideGetValidationErrors<BesideA>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideB = string & {readonly __brand: 'recordKeyBesideB'};
overrideGetValidationErrors<BesideB>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideC = string & {readonly __brand: 'recordKeyBesideC'};
overrideGetValidationErrors<BesideC>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideD = string & {readonly __brand: 'recordKeyBesideD'};
overrideGetValidationErrors<BesideD>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideFew = string & {readonly __brand: 'recordKeyBesideFew'};
overrideValidate<BesideFew>((v): v is BesideFew => v === 'few');
overrideGetValidationErrors<BesideFew>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideFormat = TF.String<{maxLength: 8}>;
overrideGetValidationErrors<BesideFormat>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideTag = `beside${string}`;
overrideGetValidationErrors<BesideTag>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type BesideNumber = number & {readonly __brand: 'recordKeyBesideNumber'};
overrideGetValidationErrors<BesideNumber>((value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: typeof value} as never);
  return out;
});

describe('an errors override beside a second key rule', () => {
  it('an errors override runs beside a second key rule of the same value', () => {
    // Several brands: the type ids decide the order of the rules.
    for (const errorsOf of [
      createGetValidationErrorsFn<{[k: BesideA]: number; [k: string]: number}>(),
      createGetValidationErrorsFn<{[k: BesideB]: number; [k: string]: number}>(),
      createGetValidationErrorsFn<{[k: BesideC]: number; [k: string]: number}>(),
      createGetValidationErrorsFn<{[k: BesideD]: number; [k: string]: number}>(),
      createGetValidationErrorsFn<{[k: BesideFormat]: number; [k: string]: number}>(),
      createGetValidationErrorsFn<{[k: BesideTag]: number; [k: string]: number}>(),
    ]) {
      expect(errorsOf({besideA: 1})).toEqual([{path: ['besideA'], expected: 'override'}]);
    }
    expect(createGetValidationErrorsFn<{[k: BesideFew]: number; [k: string]: number}>()({few: 1, other: 2})).toEqual([
      {path: ['few'], expected: 'override'},
    ]);
    expect(createGetValidationErrorsFn<{[k: BesideA]: number; [k: BesideB]: number}>()({a: 1} as never)).toHaveLength(2);
    expect(createGetValidationErrorsFn<{[k: BesideNumber]: number; [k: string]: number}>()({1: 1, x: 2})).toEqual([
      {path: ['1'], expected: 'number'},
    ]);
  });
});

describe('mocks', () => {
  it('draw only keys an override of a brand takes, and throw when a needed key is never drawn', () => {
    overrideValidate<LongKey>((v): v is LongKey => typeof v === 'string' && v.length > 3);
    // Longer than any text a mock draws.
    overrideValidate<NeverDrawnKey>((v): v is NeverDrawnKey => typeof v === 'string' && v.length > 1000);
    const [mockLong, validateLong] = [createMockDataFn<Record<LongKey, number>>(), createValidateFn<Record<LongKey, number>>()];
    let drawn = 0;
    for (let i = 0; i < 20; i++) {
      const mocked = mockLong();
      drawn += Object.keys(mocked).length;
      expect(validateLong(mocked)).toBe(true);
    }
    expect(drawn).toBeGreaterThan(0);
    expect(createMockDataFn<Record<NeverDrawnKey, number>>()()).toEqual({});
    expect(() => createMockDataFn<TF.FormattedObject<Record<NeverDrawnKey, number>, {minProperties: 1}>>()()).toThrow(
      'Cannot mock a structural format: 32 candidates all failed the formattedObject constraints'
    );
  });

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

  it('draw a template key that fits its format too', () => {
    const rows: [string, (options?: {mock: {seed: number}}) => unknown, (value: unknown) => boolean][] = [
      ['maxLength', createMockDataFn<ShortId>(), createValidateFn<ShortId>()],
      ['length', createMockDataFn<Fixed>(), createValidateFn<Fixed>()],
      ['two free parts', createMockDataFn<TwoParts>(), createValidateFn<TwoParts>()],
      ['a number part', createMockDataFn<Numbered>(), createValidateFn<Numbered>()],
      ['allowedChars', createMockDataFn<Digits>(), createValidateFn<Digits>()],
      ['disallowedChars', createMockDataFn<NoDigits>(), createValidateFn<NoDigits>()],
      ['lowercase', createMockDataFn<LowerId>(), createValidateFn<LowerId>()],
      ['allowedValues', createMockDataFn<Chosen>(), createValidateFn<Chosen>()],
      ['pattern', createMockDataFn<Patterned>(), createValidateFn<Patterned>()],
      ['email', createMockDataFn<Staff>(), createValidateFn<Staff>()],
      ['uuid', createMockDataFn<Dashed>(), createValidateFn<Dashed>()],
      ['a uuid with a given start', createMockDataFn<StartOfUuid>(), createValidateFn<StartOfUuid>()],
      ['a formatted value', createMockDataFn<Mailed>(), createValidateFn<Mailed>()],
    ];
    for (const [name, mock, isValid] of rows) {
      let keys = 0;
      for (let seed = 0; seed < 2000; seed++) {
        const value = mock({mock: {seed}}) as object;
        keys += Object.keys(value).length;
        if (!isValid(value)) expect(`${name}, seed ${seed}: ${JSON.stringify(value)}`).toBe('valid');
      }
      expect(keys, name).toBeGreaterThan(1000);
    }
  });

  it('name the template key when nothing fits both rules', () => {
    for (const mock of [createMockDataFn<NoUuid>(), createMockDataFn<NoLower>(), createMockDataFn<TooLong>()]) {
      const results = Array.from({length: 30}, (_, seed) => {
        try {
          return JSON.stringify(mock({mock: {seed}}));
        } catch (error) {
          return (error as Error).message.replace(/`.*/, '');
        }
      });
      // A record of no keys is valid.
      expect(new Set([...results, '{}'])).toEqual(new Set(['{}', 'Cannot mock ']));
    }
  });
});

type Big = Record<TF.Email, bigint> | Record<string, number | bigint>;
// The last rule takes every key with the narrower value, so the second asks nothing.
type Between = Record<TF.Email, Date> & Record<TF.String<{maxLength: 9}>, Date | bigint> & Record<string, Date>;

it('a wider key with a narrower value goes first', () => {
  expect(createValidateFn<Between>()({'a@b.com': 1n})).toBe(false);
  expect(createValidateFn<Between>()({ab: 1n})).toBe(false);
  expect(createValidateFn<Between>()({ab: day})).toBe(true);
});

it('the key picks the member of a union, which its JSON names', () => {
  const encode = createJsonEncoderFn<Member>();
  const decode = createJsonDecoderFn<Member>();
  const rows: [Member, string][] = [
    [{'a@b.com': day}, `[1,{"a@b.com":"${day.toISOString()}"}]`],
    [{[uuid]: day}, `[2,{"${uuid}":"${day.toISOString()}"}]`],
    [{x: 'text'}, '[0,{"x":"text"}]'],
  ];
  for (const [value, json] of rows) {
    expect(encode(value)).toBe(json);
    expect(decode(json)).toEqual(value);
  }
  const big = createJsonEncoderFn<Big>()({x: 1n} as Big)!;
  expect(createJsonDecoderFn<Big>()(big)).toEqual({x: 1n});
});

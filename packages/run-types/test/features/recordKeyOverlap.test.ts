// A key that fits two rules must hold a value both take. Two keys with a format are in recordKeyFormatValues.test.ts,
// the refused pairs in resolver/key_rules_test.go.

import {describe, expect, it} from 'vitest';
import {
  createFormatTransformFn,
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createJsonSchemaFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const day = new Date('2026-01-02T00:00:00.000Z');

// The wider value is written first, and is the one read first.
type Templates = Record<`id-${string}`, number | string> & Record<`${string}-1`, number>;
type Joined = Record<string, number> & Record<number, number | string>;
type Small = {a: number};
type Large = {a: number; b: Date};
type Objects = Record<`id-${string}`, Small> & Record<`${string}-1`, Large>;
type Tagged = Record<`id-${string}`, number | bigint | Date> & Record<`${string}-1`, number | bigint>;
type Three = Record<`a${string}`, number | string | boolean> & Record<`${string}b`, number | string> & Record<string, number>;
type Optional = {[key: number]: {a: number}; [key: string]: {a: number; b?: string}};
type OptionalLists = {[key: number]: {a: number}[]; [key: string]: {a: number; b?: string}[]};
type Counted = {[key: `key${number}`]: 1; [key: string]: number};
type NumberApart = {[key: `id-${string}`]: Date; [key: number]: string};
type Lower = Record<`id-${string}`, string> & Record<`${string}-1`, TF.Lowercase>;

describe('the narrower value is asked of a key that fits both rules', () => {
  it('by validate and its errors (static and reflect)', () => {
    const templates: Templates = {'id-1': 1, 'id-2': 'x', 'b-1': 2};
    expect(getRunTypeId(templates)).toBe(getRunTypeId<Templates>());
    for (const validate of [createValidateFn<Templates>(), createValidateFn(templates)]) {
      expect(validate(templates)).toBe(true);
      expect(validate({'id-1': 'x'})).toBe(false);
      expect(validate({'b-1': 'x'})).toBe(false);
      expect(validate({other: 1})).toBe(false);
    }
    for (const errors of [createGetValidationErrorsFn<Templates>(), createGetValidationErrorsFn(templates)]) {
      expect(errors(templates)).toEqual([]);
      expect(errors({'id-1': 'x'})).toEqual([{path: ['id-1'], expected: 'number'}]);
    }
    expect(createValidateFn<Templates>(undefined, {checkUnknowns: true})({'id-1': 'x'})).toBe(false);
  });

  it('by every parser', () => {
    const value: Templates = {'id-1': 1, 'id-2': 'x'};
    for (const parse of [
      createParseFn<Templates>(),
      createParseFn(value),
      createParseFn<Templates>(undefined, {strategy: 'mutate'}),
    ]) {
      expect(parse({...value})).toEqual(value);
      expect(() => parse({'id-1': 'x'})).toThrow('expected number at $.id-1');
    }
    for (const parse of [
      createJsonParseFn<Templates>(),
      createJsonParseFn<Templates>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<Templates>(undefined, {strategy: 'compact'}),
    ]) {
      expect(() => parse('{"id-1":[1,"x"]}')).toThrow('id-1');
      expect(() => parse('{"id-1":"x"}')).toThrow('id-1');
    }
  });

  it('whatever the two keys are', () => {
    const joined = createValidateFn<Joined>();
    expect([{1: 1}, {1: 'x'}, {a: 'x'}].map(joined)).toEqual([true, false, false]);
    const three = createValidateFn<Three>();
    expect([{ab: 1}, {ab: 'x'}, {a: 'x'}, {c: 'x'}].map(three)).toEqual([true, false, false, false]);
  });

  it('with an optional field too, as TypeScript asks', () => {
    const one: Optional = {1: {a: 1}, x: {a: 1, b: 'b'}};
    for (const validate of [createValidateFn<Optional>(), createValidateFn(one)]) {
      expect(validate(one)).toBe(true);
      expect(validate({1: {a: 1, b: 5}})).toBe(false);
    }
    expect(createValidateFn<OptionalLists>()({1: [{a: 1, b: 5}]})).toBe(false);
    expect(createValidateFn<OptionalLists>()({1: [{a: 1, b: 'b'}]})).toBe(true);
  });

  it('and a format transform runs on it', () => {
    expect(createFormatTransformFn<Lower>()({'id-1': 'AB', 'id-2': 'AB'} as Lower)).toEqual({'id-1': 'ab', 'id-2': 'AB'});
  });
});

describe('no field is lost', () => {
  const both: Large = {a: 1, b: day};
  const value: Objects = {'id-1': both, 'id-2': {a: 2}};

  it('when unknown keys are removed or a value is parsed', () => {
    expect(createRemoveUnknownKeysFn<Objects>()(value)).toEqual(value);
    expect(createParseFn<Objects>()(JSON.parse(JSON.stringify(value)))).toEqual(value);
  });

  it('on the way through JSON', () => {
    const tagged: Tagged = {'id-1': 5n, 'id-2': day, 'b-1': 7};
    const rows = [
      [
        createJsonEncoderFn<Objects>(),
        createJsonDecoderFn<Objects>(),
        createJsonEncoderFn<Tagged>(),
        createJsonDecoderFn<Tagged>(),
      ],
      [
        createJsonEncoderFn<Objects>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<Objects>(undefined, {strategy: 'mutate'}),
        createJsonEncoderFn<Tagged>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<Tagged>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<Objects>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<Objects>(undefined, {strategy: 'compact'}),
        createJsonEncoderFn<Tagged>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<Tagged>(undefined, {strategy: 'compact'}),
      ],
    ] as const;
    for (const [encode, decode, encodeTagged, decodeTagged] of rows) {
      expect(decode(encode(structuredClone(value))!)).toEqual(value);
      expect(decodeTagged(encodeTagged(structuredClone(tagged))!)).toEqual(tagged);
    }
  });
});

it('keys that no text can share keep a value each', () => {
  expect(createValidateFn<NumberApart>()({'id-1': day, 1: 'x'})).toBe(true);
});

it('the JSON schema asks a hidden rule of no key', () => {
  const schema = createJsonSchemaFn<Joined>()() as Record<string, unknown>;
  expect(schema.additionalProperties).toEqual({type: 'number'});
  expect(schema.patternProperties).toBeUndefined();
  const templates = createJsonSchemaFn<Templates>()() as {patternProperties: Record<string, unknown>};
  expect(Object.values(templates.patternProperties)).toContainEqual({type: 'number'});
});

it('every mock is valid', () => {
  type Mock = (options?: {mock: {seed: number}}) => unknown;
  const rows: [string, Mock, (value: unknown) => boolean][] = [
    ['templates', createMockDataFn<Templates>(), createValidateFn<Templates>()],
    ['joined', createMockDataFn<Joined>(), createValidateFn<Joined>()],
    ['objects', createMockDataFn<Objects>(), createValidateFn<Objects>()],
    ['tagged', createMockDataFn<Tagged>(), createValidateFn<Tagged>()],
    ['three', createMockDataFn<Three>(), createValidateFn<Three>()],
    ['optional', createMockDataFn<Optional>(), createValidateFn<Optional>()],
    ['counted', createMockDataFn<Counted>(), createValidateFn<Counted>()],
  ];
  for (const [name, mock, isValid] of rows) {
    let keys = 0;
    for (let seed = 0; seed < 2000; seed++) {
      const value = mock({mock: {seed}}) as object;
      keys += Object.keys(value).length;
      if (!isValid(value)) expect(`${name}, seed ${seed}: ${Object.keys(value)}`).toBe('valid');
    }
    expect(keys, name).toBeGreaterThan(1000);
  }
});

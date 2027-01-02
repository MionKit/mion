// An override on a record's key type checks each key and never rewrites it, unlike a `Map` key.

import {it, expect} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  overrideFormatTransform,
  overrideGetValidationErrors,
  overrideParse,
  overrideValidate,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

type Id = string & {readonly __brand: 'recordKeyId'};
overrideValidate<Id>((v): v is Id => v === 'ok');
type ById = Record<Id, number>;
type ByIdSignature = {[id: Id]: number; total: number};
const ids = (key: string) => ({[key]: 1}) as ById;

// The `typeof` refuses a key given as text.
type NumId = number & {readonly __brand: 'recordKeyNumId'};
overrideValidate<NumId>((v): v is NumId => typeof v === 'number' && v === 1);
type ByNumId = Record<NumId, string>;

type Tagged = `tag${string}`;
overrideValidate<Tagged>((v): v is Tagged => v === 'tagged');
type ByTag = Record<Tagged, number>;

type Code = TF.String<{maxLength: 906; pattern: {source: '^c'; mockSamples: ['c']}}>;
overrideValidate<Code>((v): v is Code => v === 'other');
type ByCode = Record<Code, number>;

type Listed = string & {readonly __brand: 'recordKeyListed'};
overrideGetValidationErrors<Listed>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type ListedTag = `listed${string}`;
overrideGetValidationErrors<ListedTag>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
type ListedFormat = TF.String<{maxLength: 907}>;
overrideGetValidationErrors<ListedFormat>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});

type ListedNumber = number & {readonly __brand: 'recordKeyListedNumber'};
overrideGetValidationErrors<ListedNumber>((value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: typeof value} as never);
  return out;
});
type Upper = string & {readonly __brand: 'recordKeyUpper'};
overrideFormatTransform<Upper>((v) => (v as string).toUpperCase() as Upper);

type UpperTag = `up${string}`;
overrideFormatTransform<UpperTag>((v) => (v as string).replace('!', '') as UpperTag);
type Whole = number & {readonly __brand: 'recordKeyWhole'};
overrideFormatTransform<Whole>((v) => Math.round(v as number) as Whole);

type Renamed = string & {readonly __brand: 'recordKeyRenamed'};
overrideParse<Renamed>((v) => ('parsed ' + String(v)) as Renamed);

// Only `Tagged` has an override.
type Mixed = {[tag: Tagged]: number; [other: `plain${string}`]: string};

const refusedKey = (key: string) => `rt-parse-validation-error: expected string at $.${key}, got string`;

/** Call inside a describe. */
export function registerRecordKeysCase(): void {
  it('RecordKeys — validate and its errors ask the override for each key', () => {
    const validate = createValidateFn<ById>();
    expect(validate(ids('ok'))).toBe(true);
    expect(validate(ids('no'))).toBe(false);
    expect(createValidateFn(ids('ok'))(ids('no'))).toBe(false);
    expect(createValidateFn<ById>(undefined, {typedInput: true})(ids('no'))).toBe(false);
    expect(createValidateFn<ById>(undefined, {checkUnknowns: true})(ids('no'))).toBe(false);
    expect(createValidateFn<ByIdSignature>()({ok: 1, total: 2} as ByIdSignature)).toBe(true);
    expect(createValidateFn<ByIdSignature>()({no: 1, total: 2} as ByIdSignature)).toBe(false);
    expect(createGetValidationErrorsFn<ById>()(ids('no'))).toEqual([{path: ['no'], expected: 'never'}]);
    expect(createGetValidationErrorsFn<ById>()(ids('ok'))).toEqual([]);
  });

  it('RecordKeys — parse refuses a key the override refuses', () => {
    for (const parse of [
      createParseFn<ById>(),
      createParseFn<ById>(undefined, {strategy: 'mutate'}),
      createParseFn<ById>(undefined, {strategy: 'compact'}),
    ]) {
      expect(parse({ok: 1})).toEqual({ok: 1});
      expect(() => parse({no: 1})).toThrow(refusedKey('no'));
    }
    expect(() => createJsonParseFn<ById>()('{"no":1}')).toThrow(refusedKey('no'));
  });

  it('RecordKeys — a refused key is unknown, and fits no union member', () => {
    expect(createRemoveUnknownKeysFn<ById>()({ok: 1, no: 2} as ById)).toEqual({ok: 1});
    const encode = createJsonEncoderFn<Record<Id, Date> | boolean[]>();
    expect(() => encode({no: new Date(0)} as Record<Id, Date>)).toThrow('item does not belong to the union');
  });

  it('RecordKeys — a number key reaches the override as a number', () => {
    expect(createValidateFn<ByNumId>()({1: 'a'} as ByNumId)).toBe(true);
    expect(createValidateFn<ByNumId>()({2: 'a'} as ByNumId)).toBe(false);
    expect(createParseFn<ByNumId>()({1: 'a'})).toEqual({1: 'a'});
    expect(() => createParseFn<ByNumId>()({2: 'a'})).toThrow(refusedKey('2'));
    expect(createGetValidationErrorsFn<ByNumId>()({2: 'a'} as ByNumId)).toEqual([{path: ['2'], expected: 'never'}]);
  });

  it('RecordKeys — a template key must fit its template and the override', () => {
    const validate = createValidateFn<ByTag>();
    expect(validate({tagged: 1})).toBe(true);
    expect(validate({tagOther: 1})).toBe(false);
    expect(validate({other: 1} as never)).toBe(false);
    expect(() => createParseFn<ByTag>()({tagOther: 1})).toThrow(refusedKey('tagOther'));
  });

  it('RecordKeys — the override answers in place of a pattern', () => {
    expect(createValidateFn<Code>()('other')).toBe(true);
    expect(createValidateFn<ByCode>()({other: 1} as ByCode)).toBe(true);
    expect(createValidateFn<ByCode>()({code: 1} as ByCode)).toBe(false);
  });

  it('RecordKeys — a key rule with no override keeps its own check', () => {
    const validate = createValidateFn<Mixed>();
    expect(validate({tagged: 1, plainA: 'a'})).toBe(true);
    expect(validate({tagOther: 1})).toBe(false);
    expect(validate({plainA: 1} as never)).toBe(false);
    expect(validate({other: 'a'} as never)).toBe(false);
    expect(createParseFn<Mixed>()({tagged: 1, plainA: 'a'})).toEqual({tagged: 1, plainA: 'a'});
  });

  it('RecordKeys — an errors override lists the errors of each key', () => {
    const atKey = (key: string) => [{path: [key], expected: 'override'}];
    expect(createGetValidationErrorsFn<Record<Listed, number>>()({a: 1} as Record<Listed, number>)).toEqual(atKey('a'));
    expect(createGetValidationErrorsFn<Record<Listed, unknown>>()({a: 1} as Record<Listed, unknown>)).toEqual(atKey('a'));
    const listTag = createGetValidationErrorsFn<Record<ListedTag, number>>();
    expect(listTag({listedA: 1})).toEqual(atKey('listedA'));
    expect(listTag({other: 1} as never)).toEqual(atKey('other'));
    const listFormat = createGetValidationErrorsFn<Record<ListedFormat, number>>();
    expect(listFormat({a: 1} as Record<ListedFormat, number>)).toEqual(atKey('a'));
    const tooLong = 'k'.repeat(908);
    expect(listFormat({[tooLong]: 1} as Record<ListedFormat, number>)).toEqual(atKey(tooLong));
  });

  it('RecordKeys — an errors override of a number key gets the number, and no key that is not one', () => {
    const errors = createGetValidationErrorsFn<Record<ListedNumber, number>>()({1: 1, x: 2} as never);
    expect(errors).toEqual([
      {path: ['1'], expected: 'number'},
      {path: ['x'], expected: 'never'},
    ]);
  });

  it('RecordKeys — a key is checked, never rewritten or parsed', () => {
    const upper = createParseFn<Record<Upper, number>>();
    expect(upper({OK: 1})).toEqual({OK: 1});
    expect(() => upper({ok: 1})).toThrow(refusedKey('ok'));
    const upperTag = createValidateFn<Record<UpperTag, number>>();
    expect(upperTag({upA: 1})).toBe(true);
    expect(upperTag({'upA!': 1})).toBe(false);
    const whole = createValidateFn<Record<Whole, number>>();
    expect(whole({1: 1} as Record<Whole, number>)).toBe(true);
    expect(whole({1.5: 1} as Record<Whole, number>)).toBe(false);
    expect(createParseFn<Record<Renamed, number>>()({a: 1})).toEqual({a: 1});
  });
}

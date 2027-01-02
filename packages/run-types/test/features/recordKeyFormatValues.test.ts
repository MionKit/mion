// Not built natively: two formatted or branded keys of one type are one `string` key there.

import {expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createGetValidationErrorsFn,
  createValidateFn,
  getRunTypeId,
  overrideGetValidationErrors,
  overrideValidate,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const uuid = '2f3e61d9-6e1d-4124-8e25-d3c2944275bd';
const day = new Date('2026-01-02T00:00:00.000Z');

type TwoValues = {[k: TF.Email]: Date; [k: TF.UUIDv4]: bigint};
// The keys of the first also fit the second, and a number key can fit both.
type Overlap = {[k: TF.String<{maxLength: 2}>]: Date; [k: TF.String<{maxLength: 9}>]: bigint | Date; [k: number]: Date};
type AfterTemplate = {[k: `a${string}`]: bigint; [k: TF.String<{allowedValues: {val: ['ab', 'ac', 'b']}}>]: bigint | Date};
// The narrower value is written last, yet goes first.
type Templates = Record<`id-${string}`, number | string> & Record<`id-${string}` & TF.String<{maxLength: 6}>, number>;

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
type BesideFormat = TF.String<{maxLength: 917}>;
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

it('the key picks the type of its value, in every codec', () => {
  const value = {'a@b.com': day, [uuid]: 5n} as unknown as TwoValues;
  for (const [encode, decode] of [
    [createJsonEncoderFn<TwoValues>(), createJsonDecoderFn<TwoValues>()],
    [
      createJsonEncoderFn<TwoValues>(undefined, {strategy: 'mutate'}),
      createJsonDecoderFn<TwoValues>(undefined, {strategy: 'mutate'}),
    ],
    [
      createJsonEncoderFn<TwoValues>(undefined, {strategy: 'compact'}),
      createJsonDecoderFn<TwoValues>(undefined, {strategy: 'compact'}),
    ],
  ] as const)
    expect(decode(encode({...value})!)).toEqual(value);
  expect(createValidateFn<TwoValues>()(value)).toBe(true);
  expect(createValidateFn<TwoValues>()({'a@b.com': 5n})).toBe(false);
});

it('validates the same from a value', () => {
  const value = {} as TwoValues;
  expect(getRunTypeId(value)).toBe(getRunTypeId<TwoValues>());
  const validate = createValidateFn(value);
  expect(validate({'a@b.com': day, [uuid]: 5n})).toBe(true);
  expect(validate({[uuid]: day})).toBe(false);
});

it('the narrower value is asked of a key that fits both', () => {
  const validate = createValidateFn<Templates>();
  expect([{'id-1': 1}, {'id-1': 'x'}, {'id-1234': 'x'}].map(validate)).toEqual([true, false, true]);
});

it('the JSON schema takes the value of a key that the format refuses', () => {
  const {patternProperties} = createJsonSchemaFn<Templates>()() as {patternProperties: Record<string, unknown>};
  expect(Object.values(patternProperties)).toEqual([{anyOf: [{type: 'number'}, {anyOf: [{type: 'number'}, {type: 'string'}]}]}]);
});

it('a mock gives each key the value its format asks for', () => {
  const rows: [() => unknown, (value: unknown) => boolean][] = [
    [createMockDataFn<TwoValues>(), createValidateFn<TwoValues>()],
    [createMockDataFn<Overlap>(), createValidateFn<Overlap>()],
    [createMockDataFn<Templates>(), createValidateFn<Templates>()],
    [createMockDataFn<AfterTemplate>(), createValidateFn<AfterTemplate>()],
  ];
  for (const [mock, isValid] of rows) for (let i = 0; i < 40; i++) expect(isValid(mock())).toBe(true);
});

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

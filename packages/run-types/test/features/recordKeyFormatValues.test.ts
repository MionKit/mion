// Not built natively: two formatted keys of one type are one `string` key there.

import {expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const uuid = '2f3e61d9-6e1d-4124-8e25-d3c2944275bd';
const day = new Date('2026-01-02T00:00:00.000Z');

type TwoValues = {[k: TF.Email]: Date; [k: TF.UUIDv4]: bigint};
// The keys of the first also fit the second, and a number key can fit both.
type Overlap = {[k: TF.String<{maxLength: 2}>]: Date; [k: TF.String<{maxLength: 9}>]: bigint; [k: number]: bigint};
type AfterTemplate = {[k: `a${string}`]: bigint; [k: TF.String<{allowedValues: {val: ['ab', 'ac', 'b']}}>]: bigint | Date};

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

it('a mock gives each key the value its format asks for', () => {
  const rows: [() => unknown, (value: unknown) => boolean][] = [
    [createMockDataFn<TwoValues>(), createValidateFn<TwoValues>()],
    [createMockDataFn<Overlap>(), createValidateFn<Overlap>()],
    [createMockDataFn<AfterTemplate>(), createValidateFn<AfterTemplate>()],
  ];
  for (const [mock, isValid] of rows) for (let i = 0; i < 40; i++) expect(isValid(mock())).toBe(true);
});

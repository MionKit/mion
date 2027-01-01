import {expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const DRAWS = 40;

function expectSound(mock: () => unknown, isValid: (value: unknown) => boolean): void {
  for (let i = 0; i < DRAWS; i++) expect(isValid(mock())).toBe(true);
}

type Counted = TF.FormattedObject<{a: number; [key: string]: number}, {maxProperties: 4}>;
type OtherValues = {a: string; [key: `x${string}`]: number};
type Patterned = TF.FormattedObject<{a: number; [key: string]: number}, {patternProperties: {'^k': number}}>;
type Added = TF.FormattedObject<{a: string}, {minProperties: 2; patternProperties: {'^[0-9]$': number}}>;
type Named = TF.FormattedObject<{a: number; [key: string]: number}, {propertyNames: TF.String<{maxLength: 6}>}>;

it('a key maximum (static)', () => {
  expectSound(createMockDataFn<Counted>(), createValidateFn<Counted>());
});

it('a key maximum (value)', () => {
  const counted = {a: 1} as Counted;
  expectSound(createMockDataFn(counted), createValidateFn(counted));
});

it('index values of another type than the own keys (static)', () => {
  expectSound(createMockDataFn<OtherValues>(), createValidateFn<OtherValues>());
});

it('index values of another type than the own keys (value)', () => {
  const other: OtherValues = {a: 'x'};
  expectSound(createMockDataFn(other), createValidateFn(other));
});

it('patternProperties (static)', () => {
  expectSound(createMockDataFn<Patterned>(), createValidateFn<Patterned>());
});

it('patternProperties (value)', () => {
  const patterned = {a: 1} as Patterned;
  expectSound(createMockDataFn(patterned), createValidateFn(patterned));
});

it('patternProperties beside own keys only (static)', () => {
  const mock = createMockDataFn<Added>();
  expectSound(mock, createValidateFn<Added>());
  expect(Object.keys(mock()).length >= 2).toBe(true);
});

it('patternProperties beside own keys only (value)', () => {
  const added = {a: 'x'} as Added;
  const mock = createMockDataFn(added);
  expectSound(mock, createValidateFn(added));
  expect(Object.keys(mock()).length >= 2).toBe(true);
});

it('propertyNames (static)', () => {
  expectSound(createMockDataFn<Named>(), createValidateFn<Named>());
});

it('propertyNames (value)', () => {
  const named = {a: 1} as Named;
  expectSound(createMockDataFn(named), createValidateFn(named));
});

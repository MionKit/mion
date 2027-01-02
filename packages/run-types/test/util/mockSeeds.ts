import {expect} from 'vitest';
import type {MockOptions, MockTypeFn} from '@mionjs/run-types/mocking';

const SEEDS = 200;
export const NO_INVALID =
  'Cannot make an invalid mock: every value tried is valid for this type, as with `any`, `unknown` or a type for any JSON.';

/** The seeds, of 1 to 200, whose mock passes `test`. A mock that throws fails the test. **/
export function seedsWhere<T>(
  mock: MockTypeFn<T>,
  test: (value: unknown) => boolean,
  options: Partial<MockOptions> = {}
): number[] {
  const found: number[] = [];
  for (let seed = 1; seed <= SEEDS; seed++) if (test(mock({mock: {...options, seed}}))) found.push(seed);
  return found;
}

/** `validate` accepts every mock. Returns them. **/
export function expectSeedsValid<T>(
  mock: MockTypeFn<T>,
  validate: (value: unknown) => boolean,
  options: Partial<MockOptions> = {}
): unknown[] {
  const values: unknown[] = [];
  const refused = (value: unknown): boolean => {
    values.push(value);
    return !validate(value);
  };
  expect(seedsWhere(mock, refused, options)).toEqual([]);
  return values;
}

/** `invalid: true` mocks: `validate` refuses every one. **/
export function expectSeedsInvalid<T>(
  mock: MockTypeFn<T>,
  validate: (value: unknown) => boolean,
  options: Partial<MockOptions> = {}
): void {
  expect(seedsWhere(mock, validate, {...options, invalid: true})).toEqual([]);
}

/** No `invalid: true` mock exists: every one throws, however deep the wrong value may be. **/
export function expectNoInvalid<T>(mock: MockTypeFn<T>): void {
  for (const invalidLeafProbability of [0, 0.85, 1])
    for (let seed = 1; seed <= 20; seed++)
      expect(() => mock({mock: {seed, invalid: true, invalidLeafProbability}})).toThrow(NO_INVALID);
}

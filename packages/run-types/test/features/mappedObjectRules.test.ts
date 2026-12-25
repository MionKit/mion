// A mapped type or a `{}` base keeps the object rules; the build errors for mapped collections: refused_rules_test.go.

import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import; a value import must register format mocks first (AGENTS.md).
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

type ReadonlyMin = Readonly<TF.FormattedObject<{a?: number; b?: number}, {minProperties: 1}>>;
type PartialMin = Partial<TF.FormattedObject<{a: number; b: number}, {minProperties: 1}>>;
type PartialPattern = Partial<TF.FormattedObject<{a: unknown; b: unknown}, {patternProperties: {'^a': number}}>>;
type PartialNames = Partial<TF.FormattedObject<{a: number; long: number}, {propertyNames: TF.String<{maxLength: 1}>}>>;
type EmptyMin = TF.FormattedObject<{}, {minProperties: 1}>;
type EmptyBoth = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': number}}>;
interface ExtendedMin extends TF.FormattedObject<{a?: number}, {minProperties: 1}> {
  b?: number;
}

function expectRule(
  isValid: (value: unknown) => boolean,
  getErrors: (value: unknown) => {format?: {name?: string}}[],
  parse: ((value: unknown) => unknown) | undefined, // undefined: parse drops an undeclared key before it counts
  mock: () => unknown,
  good: unknown,
  bad: unknown,
  formatName: string
): void {
  expect(isValid(good)).toBe(true);
  expect(getErrors(good)).toEqual([]);
  if (parse) expect(parse(good)).toEqual(good);
  expect(isValid(bad)).toBe(false);
  expect(getErrors(bad).some((error) => error.format?.name === formatName)).toBe(true);
  if (parse) expect(() => parse(bad)).toThrow();
  for (let i = 0; i < 40; i++) expect(isValid(mock())).toBe(true);
}

describe('object rules on a mapped or empty object', () => {
  it('Readonly and Partial (static)', () => {
    expectRule(
      createValidateFn<ReadonlyMin>(),
      createGetValidationErrorsFn<ReadonlyMin>(),
      createParseFn<ReadonlyMin>(),
      createMockDataFn<ReadonlyMin>(),
      {a: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<PartialMin>(),
      createGetValidationErrorsFn<PartialMin>(),
      createParseFn<PartialMin>(),
      createMockDataFn<PartialMin>(),
      {b: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<PartialPattern>(),
      createGetValidationErrorsFn<PartialPattern>(),
      createParseFn<PartialPattern>(),
      createMockDataFn<PartialPattern>(),
      {a: 1, b: 'x'},
      {a: 'x'},
      'patternProperties'
    );
    expectRule(
      createValidateFn<PartialNames>(),
      createGetValidationErrorsFn<PartialNames>(),
      createParseFn<PartialNames>(),
      createMockDataFn<PartialNames>(),
      {a: 1},
      {long: 1},
      'propertyNames'
    );
  });

  it('Readonly and Partial (value)', () => {
    const readonlyMin: ReadonlyMin = {a: 1};
    expectRule(
      createValidateFn(readonlyMin),
      createGetValidationErrorsFn(readonlyMin),
      createParseFn(readonlyMin),
      createMockDataFn(readonlyMin),
      {a: 1},
      {},
      'formattedObject'
    );
    const partialMin: PartialMin = {a: 1};
    expectRule(
      createValidateFn(partialMin),
      createGetValidationErrorsFn(partialMin),
      createParseFn(partialMin),
      createMockDataFn(partialMin),
      {b: 1},
      {},
      'formattedObject'
    );
    const partialPattern: PartialPattern = {a: 1};
    expectRule(
      createValidateFn(partialPattern),
      createGetValidationErrorsFn(partialPattern),
      createParseFn(partialPattern),
      createMockDataFn(partialPattern),
      {a: 1, b: 'x'},
      {a: 'x'},
      'patternProperties'
    );
    const partialNames: PartialNames = {a: 1};
    expectRule(
      createValidateFn(partialNames),
      createGetValidationErrorsFn(partialNames),
      createParseFn(partialNames),
      createMockDataFn(partialNames),
      {a: 1},
      {long: 1},
      'propertyNames'
    );
  });

  it('an empty base and an interface (static)', () => {
    expectRule(
      createValidateFn<EmptyMin>(),
      createGetValidationErrorsFn<EmptyMin>(),
      undefined,
      createMockDataFn<EmptyMin>(),
      {x: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<EmptyBoth>(),
      createGetValidationErrorsFn<EmptyBoth>(),
      createParseFn<EmptyBoth>(),
      createMockDataFn<EmptyBoth>(),
      {a: 1},
      {},
      'formattedObject'
    );
    expect(createValidateFn<EmptyBoth>()({a: 'x'})).toBe(false);
    expectRule(
      createValidateFn<ExtendedMin>(),
      createGetValidationErrorsFn<ExtendedMin>(),
      createParseFn<ExtendedMin>(),
      createMockDataFn<ExtendedMin>(),
      {b: 1},
      {},
      'formattedObject'
    );
  });

  it('an empty base and an interface (value)', () => {
    const emptyMin = {x: 1} as EmptyMin;
    expectRule(
      createValidateFn(emptyMin),
      createGetValidationErrorsFn(emptyMin),
      undefined,
      createMockDataFn(emptyMin),
      {x: 1},
      {},
      'formattedObject'
    );
    const emptyBoth = {a: 1} as EmptyBoth;
    expectRule(
      createValidateFn(emptyBoth),
      createGetValidationErrorsFn(emptyBoth),
      createParseFn(emptyBoth),
      createMockDataFn(emptyBoth),
      {a: 1},
      {},
      'formattedObject'
    );
    expect(createValidateFn(emptyBoth)({a: 'x'})).toBe(false);
    const extendedMin: ExtendedMin = {a: 1};
    expectRule(
      createValidateFn(extendedMin),
      createGetValidationErrorsFn(extendedMin),
      createParseFn(extendedMin),
      createMockDataFn(extendedMin),
      {b: 1},
      {},
      'formattedObject'
    );
  });
});

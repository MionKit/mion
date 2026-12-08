import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';

type NumberAndString = {[k: string]: string | bigint; [k: number]: bigint};
type PatternAndString = {[k: string]: string | bigint; [k: `n${number}`]: bigint};

describe('overlapping index signatures with different value types', () => {
  it('validates and reports errors for number + string index signatures (static and reflect)', () => {
    const validate = createValidateFn<NumberAndString>();
    const getErrors = createGetValidationErrorsFn<NumberAndString>();
    const sample: NumberAndString = {a: 'x', b: 9n, 0: 5n, 42: 100n};
    const validateReflect = createValidateFn(sample);
    const getErrorsReflect = createGetValidationErrorsFn(sample);

    expect(getRunTypeId<NumberAndString>()).toBe(getRunTypeId(sample));

    for (const [check, errors] of [
      [validate, getErrors],
      [validateReflect, getErrorsReflect],
    ] as const) {
      expect(check({})).toBe(true);
      expect(check({a: 'x'})).toBe(true);
      expect(check(sample)).toBe(true);
      expect(errors(sample)).toEqual([]);

      expect(check({0: 'not-bigint'})).toBe(false);
      expect(errors({0: 'not-bigint'})).toEqual([{path: ['0'], expected: 'bigint'}]);

      expect(check({a: 123})).toBe(false);
      expect(errors({a: 123})).toHaveLength(1);
    }
  });

  it('round-trips number + string index signatures across clone, mutate, and compact', () => {
    const make = (): NumberAndString => ({a: 'x', b: 9n, 0: 5n, 42: 100n});
    const pairs = [
      [
        'clone',
        createJsonEncoderFn<NumberAndString>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<NumberAndString>(undefined, {strategy: 'clone'}),
      ],
      [
        'mutate',
        createJsonEncoderFn<NumberAndString>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<NumberAndString>(undefined, {strategy: 'mutate'}),
      ],
      [
        'compact',
        createJsonEncoderFn<NumberAndString>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<NumberAndString>(undefined, {strategy: 'compact'}),
      ],
    ] as const;

    for (const [strategy, encode, decode] of pairs) {
      const encoded = encode(make());
      expect(encoded, `[${strategy}] encode`).toBeTruthy();
      expect(decode(encoded!), `[${strategy}] round-trip`).toEqual(make());
    }

    const strip = createRemoveUnknownKeysFn<NumberAndString>();
    expect(strip(make())).toEqual(make());
  });

  it('validates and reports errors for pattern + string index signatures (static and reflect)', () => {
    const validate = createValidateFn<PatternAndString>();
    const getErrors = createGetValidationErrorsFn<PatternAndString>();
    const sample: PatternAndString = {a: 'x', b: 9n, n1: 5n, n42: 100n};
    const validateReflect = createValidateFn(sample);
    const getErrorsReflect = createGetValidationErrorsFn(sample);

    expect(getRunTypeId<PatternAndString>()).toBe(getRunTypeId(sample));

    for (const [check, errors] of [
      [validate, getErrors],
      [validateReflect, getErrorsReflect],
    ] as const) {
      expect(check({})).toBe(true);
      expect(check({a: 'x'})).toBe(true);
      expect(check(sample)).toBe(true);
      expect(errors(sample)).toEqual([]);

      expect(check({n1: 'not-bigint'})).toBe(false);
      expect(errors({n1: 'not-bigint'})).toEqual([{path: ['n1'], expected: 'bigint'}]);

      expect(check({a: 123})).toBe(false);
      expect(errors({a: 123})).toHaveLength(1);
    }
  });

  it('round-trips pattern + string index signatures across clone, mutate, and compact', () => {
    const make = (): PatternAndString => ({a: 'x', b: 9n, n1: 5n, n42: 100n});
    const pairs = [
      [
        'clone',
        createJsonEncoderFn<PatternAndString>(undefined, {strategy: 'clone'}),
        createJsonDecoderFn<PatternAndString>(undefined, {strategy: 'clone'}),
      ],
      [
        'mutate',
        createJsonEncoderFn<PatternAndString>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<PatternAndString>(undefined, {strategy: 'mutate'}),
      ],
      [
        'compact',
        createJsonEncoderFn<PatternAndString>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<PatternAndString>(undefined, {strategy: 'compact'}),
      ],
    ] as const;

    for (const [strategy, encode, decode] of pairs) {
      const encoded = encode(make());
      expect(encoded, `[${strategy}] encode`).toBeTruthy();
      expect(decode(encoded!), `[${strategy}] round-trip`).toEqual(make());
    }

    const strip = createRemoveUnknownKeysFn<PatternAndString>();
    expect(strip(make())).toEqual(make());
  });

  it('drops non-numeric keys in removeUnknownKeys for standalone number index signatures', () => {
    const strip = createRemoveUnknownKeysFn<{[k: number]: string}>();
    expect(strip({0: 'a', extra: 'b'} as {[k: number]: string})).toEqual({0: 'a'});
  });
});

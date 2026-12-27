import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createValidateFn, getRunType} from '@mionjs/run-types';

enum Endless {
  Up = 1e999,
}

const others = [0, 1, Number.MAX_VALUE, NaN, 'Infinity', null, undefined];

describe('a number literal past the largest number is Infinity', () => {
  it('static: createValidateFn<1e999>()', () => {
    const [up, down] = [createValidateFn<1e999>(), createValidateFn<-1e999>()];
    expect([up(Infinity), down(-Infinity), up(-Infinity), down(Infinity)]).toEqual([true, true, false, false]);
    for (const other of others) expect([up(other), down(other)]).toEqual([false, false]);
  });

  it('reflect: createValidateFn(1e999)', () => {
    const [up, down] = [createValidateFn(1e999 as const), createValidateFn(-1e999 as const)];
    expect([up(Infinity), down(-Infinity), up(-Infinity), down(Infinity)]).toEqual([true, true, false, false]);
  });

  it('inside a union, an object and an enum', () => {
    const union = createValidateFn<1e999 | 'x'>();
    expect([union(Infinity), union('x'), union(-Infinity)]).toEqual([true, true, false]);
    const object = createValidateFn<{limit: 1e999}>();
    expect([object({limit: Infinity}), object({limit: 1})]).toEqual([true, false]);
    const enumValue = createValidateFn<Endless>();
    expect([enumValue(Infinity), enumValue(1)]).toEqual([true, false]);
  });

  it('reports any other value', () => {
    expect(createGetValidationErrorsFn<1e999>()(Infinity)).toEqual([]);
    expect(createGetValidationErrorsFn<1e999>()(5)).toHaveLength(1);
  });

  it('is held by the type graph', () => {
    expect(getRunType<1e999>().literal).toBe(Infinity);
    expect(getRunType<-1e999>().literal).toBe(-Infinity);
  });
});

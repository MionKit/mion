import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonEncoderFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunType,
  overrideJsonEncoder,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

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

  it('inside a union and an object', () => {
    const union = createValidateFn<1e999 | 'x'>();
    expect([union(Infinity), union('x'), union(-Infinity)]).toEqual([true, true, false]);
    const object = createValidateFn<{limit: 1e999}>();
    expect([object({limit: Infinity}), object({limit: 1})]).toEqual([true, false]);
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

describe('an infinite number with no JSON function', () => {
  interface Range {
    low: -1e999;
    high: 1e999;
  }
  const range: Range = {low: -Infinity as -1e999, high: Infinity as 1e999};

  it('works in the other functions', () => {
    for (const parse of [createParseFn<Range>(), createParseFn(range)]) expect(parse({...range})).toEqual(range);
    for (const copy of [createRemoveUnknownKeysFn<Range>(), createRemoveUnknownKeysFn(range)]) expect(copy(range)).toEqual(range);
    expect(createValidateFn(range)(range)).toBe(true);
    expect(createMockDataFn<Range>()({mock: {seed: 1}}).high).toBe(Infinity);
  });

  it('is written by the encoder of the user', () => {
    type Limit = 1e999 | 'none';
    overrideJsonEncoder<Limit>((value) => (value === 'none' ? '"none"' : '"Infinity"'));
    expect(createJsonEncoderFn<Limit>()(Infinity as Limit)).toBe('"Infinity"');
    expect(createJsonEncoderFn(Infinity as Limit)(Infinity as Limit)).toBe('"Infinity"');
  });

  it('is written as `null` when the error is lowered', () => {
    // @mion-downgrade-error json-infinite-value
    expect(createJsonEncoderFn<{limit: 1e999}>()({limit: Infinity as 1e999})).toBe('{"limit":null}');
  });
});

// A rule that names a type JSON cannot hold: `contains` and `patternProperties`.

import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

type HasSymbol = TF.FormattedArray<unknown[], {contains: symbol}>;
type SymbolKeys = TF.FormattedObject<{a: number; xNote?: unknown}, {patternProperties: {'^x': symbol}}>;

describe('a rule that names a symbol', () => {
  // Each call is a format-invalid-params error, downgraded; an unused downgrade prints comment-downgrade-error-unused.
  it('contains matches no item (static)', () => {
    // @mion-downgrade-error format-invalid-params
    const isValid = createValidateFn<HasSymbol>();
    // @mion-downgrade-error format-invalid-params
    const getErrors = createGetValidationErrorsFn<HasSymbol>();
    // @mion-downgrade-error format-invalid-params
    const parse = createParseFn<HasSymbol>();
    expect(isValid(['a'])).toBe(false);
    expect(getErrors(['a']).map((error) => error.format?.formatPath)).toEqual([['minContains']]);
    expect(() => parse(['a'])).toThrow();
  });

  it('contains matches no item (value)', () => {
    const list = ['a'] as unknown as HasSymbol;
    // @mion-downgrade-error format-invalid-params
    const isValid = createValidateFn(list);
    expect(isValid(['a'])).toBe(false);
  });

  it('patternProperties refuses every key it names (static)', () => {
    // @mion-downgrade-error format-invalid-params
    const isValid = createValidateFn<SymbolKeys>();
    // @mion-downgrade-error format-invalid-params
    const getErrors = createGetValidationErrorsFn<SymbolKeys>();
    expect(isValid({a: 1})).toBe(true);
    expect(isValid({a: 1, xNote: 'n'})).toBe(false);
    expect(getErrors({a: 1})).toEqual([]);
    expect(getErrors({a: 1, xNote: 'n'})).not.toEqual([]);
  });

  it('patternProperties refuses every key it names (value)', () => {
    const noted = {a: 1} as unknown as SymbolKeys;
    // @mion-downgrade-error format-invalid-params
    const isValid = createValidateFn(noted);
    expect(isValid({a: 1})).toBe(true);
    expect(isValid({a: 1, xNote: 'n'})).toBe(false);
  });
});

// A `g` or `y` regex remembers where its last match ended, so one shared by every call would refuse an equal value
// on the next call. A check has no such memory: `g` changes nothing, `y` asks for a match at the start.

import type * as TF from '@mionjs/run-types/formats';
import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn, registerFormatPattern} from '@mionjs/run-types';
import '@mionjs/run-types/formats';

type Anywhere = TF.String<{pattern: {source: 'ab'; flags: 'g'; mockSamples: ['ab']}}>;
type AtStart = TF.String<{pattern: {source: 'ab|cd'; flags: 'y'; mockSamples: ['ab']}}>;
type AtStartOfText = TF.String<{pattern: {source: '^ab'; flags: 'gimy'; mockSamples: ['ab']}}>;
type Both = {a: Anywhere; b: Anywhere};

describe('pattern flags that remember the last match', () => {
  it('`g` gives every call and every property the same answer', () => {
    const validate = createValidateFn<Anywhere>();
    const errors = createGetValidationErrorsFn<Anywhere>();
    const parse = createParseFn<Anywhere>();
    const validateBoth = createValidateFn<Both>();
    for (let call = 0; call < 3; call++) {
      expect(validate('xab')).toBe(true);
      expect(validate('xa')).toBe(false);
      expect(errors('xab')).toEqual([]);
      expect(errors('xa')).toHaveLength(1);
      expect(parse('xab')).toBe('xab');
      expect(validateBoth({a: 'xxab', b: 'ab'})).toBe(true);
    }
  });

  it('`y` matches at the start, on every call', () => {
    const validate = createValidateFn<AtStart>();
    const errors = createGetValidationErrorsFn<AtStart>();
    const parse = createParseFn<AtStart>();
    for (let call = 0; call < 3; call++) {
      expect(validate('abx')).toBe(true);
      expect(validate('cdx')).toBe(true);
      expect(validate('xab')).toBe(false);
      expect(validate('xcd')).toBe(false);
      expect(errors('ab')).toEqual([]);
      expect(errors('xab')).toHaveLength(1);
      expect(parse('abx')).toBe('abx');
      expect(() => parse('xab')).toThrow();
    }
  });

  it('`y` beside `m` still means the start of the text, not of a line', () => {
    const validate = createValidateFn<AtStartOfText>();
    const errors = createGetValidationErrorsFn<AtStartOfText>();
    const parse = createParseFn<AtStartOfText>();
    for (let call = 0; call < 3; call++) {
      expect(validate('AB\nx')).toBe(true);
      expect(validate('x\nab')).toBe(false);
      expect(errors('AB\nx')).toEqual([]);
      expect(errors('x\nab')).toHaveLength(1);
      expect(parse('AB\nx')).toBe('AB\nx');
      expect(() => parse('x\nab')).toThrow();
    }
  });

  it('registerFormatPattern refuses a sample `y` does not match', () => {
    expect(() => registerFormatPattern({source: 'ab', flags: 'g', mockSamples: ['xab', 'ab', 'xxab']})).not.toThrow();
    expect(() => registerFormatPattern({source: 'ab', flags: 'y', mockSamples: ['ab', 'abx', 'ab']})).not.toThrow();
    expect(() => registerFormatPattern({source: 'ab', flags: 'y', mockSamples: ['xab']})).toThrow('does not match /ab/y');
  });
});

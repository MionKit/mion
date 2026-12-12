// Pins the one refusal validate can never make: it runs after the `[index, value]` envelope is gone, so the decoder
// itself refuses an index matching no member, with a parse error naming the index slot and its kind.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

interface Holder {
  when: Date | bigint;
}

describe('union envelope index', () => {
  const decode = createJsonDecoderFn<Holder>();

  it('a valid index restores the member', () => {
    const encode = createJsonEncoderFn<Holder>();
    const value = decode(encode({when: new Date('2024-01-01T00:00:00.000Z')}) as string);
    expect(value.when).toBeInstanceOf(Date);
    expect(decode(encode({when: 5n}) as string).when).toBe(5n);
  });

  for (const [index, got] of [
    [7, 'number'],
    [-1, 'number'],
    [1.5, 'number'],
    ['0', 'string'],
    [true, 'boolean'],
    [null, 'null'],
  ] as const) {
    it(`index ${JSON.stringify(index)} is refused by the decoder at the index slot`, () => {
      const text = JSON.stringify({when: [index, '1']});
      // An index that is no number fails the wire's number slot, as a native binary's checked read reports it.
      const expected = got === 'number' ? 'union' : 'number';
      expect(() => decode(text)).toThrow(`rt-parse-validation-error: expected ${expected} at $.when[0], got ${got}`);
    });
  }
});

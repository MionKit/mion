// Pins the one decode-time refusal the validator can never make: the union
// envelope's index. Validation runs on the decoded value, after the
// `[index, value]` envelope is gone, so an index that matches no member is
// refused by the decoder itself, and the message names what arrived.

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

  for (const [index, rendered] of [
    [7, '7'],
    [-1, '-1'],
    [1.5, '1.5'],
    ['0', '0'],
    [true, 'true'],
    [null, 'null'],
  ] as const) {
    it(`index ${JSON.stringify(index)} is refused by the decoder, naming it`, () => {
      const text = JSON.stringify({when: [index, '1']});
      expect(() => decode(text)).toThrow(`[mion] Can not json decode union: invalid union index ${rendered}`);
    });
  }
});

// A static build sends `{i: 'index', v: payload}`; every build reads it, and keeps writing `[index, payload]`.
describe('union envelope sent as an object', () => {
  const decode = createJsonDecoderFn<Holder>();
  const encode = createJsonEncoderFn<Holder>();

  it('restores the member it names, like the tuple form', () => {
    const tuple = JSON.parse(encode({when: new Date('2024-01-01T00:00:00.000Z')}) as string) as {when: [number, string]};
    const [index, payload] = tuple.when;
    const fromObject = decode(JSON.stringify({when: {i: String(index), v: payload}}));
    expect(fromObject.when).toEqual(new Date('2024-01-01T00:00:00.000Z'));
    expect(Array.isArray(tuple.when)).toBe(true);
  });

  for (const [envelope, rendered] of [
    [{i: '7', v: '1'}, '7'],
    [{i: 0, v: '1'}, '[object Object]'],
    [{v: '1'}, '[object Object]'],
  ] as const) {
    it(`${JSON.stringify(envelope)} is refused by the decoder`, () => {
      expect(() => decode(JSON.stringify({when: envelope}))).toThrow(
        `[mion] Can not json decode union: invalid union index ${rendered}`
      );
    });
  }
});

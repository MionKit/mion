// The native half of wireTypesClasses.rows.ts: its round trip runs in wireTypesEveryNodeJs.test.ts, since under scriptc
// PrepareForJsonFn<Price> promises the declared props, a type can not see the serializer's wire, and the binary checks it.
import {describe, expect, it} from 'vitest';
import {Price, priceJson} from './wireTypesClasses.rows.ts';

describe('the JSON string functions hold a class with its own serializer', () => {
  it('encodes Price through its handler and decodes it back', () => {
    for (const encode of priceJson.encoders) expect(encode(new Price(150))).toBe('"150"');
    for (const decode of priceJson.decoders) expect(decode('"150"')).toStrictEqual(new Price(150));
  });
});

// The native half of wireTypesClasses.rows.ts: its round trip runs in wireTypesEveryNodeJs.test.ts, since under scriptc
// PrepareForJsonFn<Money> promises the declared props, a type can not see the serializer's wire, and the binary checks it.
import {describe, expect, it} from 'vitest';
import {Money, moneyJson} from './wireTypesClasses.rows.ts';

describe('the JSON string functions hold a class with its own serializer', () => {
  it('encodes Money through its handler and decodes it back', () => {
    for (const encode of moneyJson.encoders) expect(encode(new Money(150))).toBe('"150"');
    for (const decode of moneyJson.decoders) expect(decode('"150"')).toStrictEqual(new Money(150));
  });
});

// A JSON Schema `patternProperties` value is data every codec carries: before
// this, validate enforced that a `^d_` key holds a Date while the JSON
// encoders and decoders, the clone and the compact road ignored the
// slot, so a Date under a pattern key came back as its ISO string. Now the
// pattern-keyed values are transformed exactly like index-signature values,
// keys that do not match the pattern are left alone, and the decoders refuse a
// prototype-named key on that sweep too.

import {describe, expect, it} from 'vitest';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type {Email, FormattedObject} from '@mionjs/run-types/formats';
import {
  createRemoveUnknownKeysFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
} from '@mionjs/run-types';

type Stamped = FormattedObject<{name: string; [key: string]: unknown}, {patternProperties: {'^d_': Date}}>;

const sample = (): Stamped => ({name: 'log', d_created: new Date('2024-01-02T03:04:05.000Z'), note: 'plain'});

describe('patternProperties values round-trip through every codec', () => {
  // The keyed encoders pair with the default decoder; compact pairs with compact.
  // Every strategy is spelled at its own call site: the build reads it as a literal, so a variable
  // resolves to no strategy and the call falls back instead of compiling the one named.
  const pairs = [
    ['clone', createJsonEncoderFn<Stamped>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Stamped>()],
    ['mutate', createJsonEncoderFn<Stamped>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<Stamped>()],
    [
      'compact',
      createJsonEncoderFn<Stamped>(undefined, {strategy: 'compact'}),
      createJsonDecoderFn<Stamped>(undefined, {strategy: 'compact'}),
    ],
  ] as const;
  for (const [strategy, encode, decode] of pairs) {
    it(`JSON ${strategy}: the ^d_ Date is restored, the other keys are untouched`, () => {
      const decoded = decode(encode(sample()) as string) as Stamped;
      expect(decoded.d_created).toBeInstanceOf(Date);
      expect((decoded.d_created as Date).toISOString()).toBe('2024-01-02T03:04:05.000Z');
      expect(decoded.name).toBe('log');
      expect(decoded.note).toBe('plain');
      expect(createValidateFn<Stamped>()(decoded)).toBe(true);
    });
  }

  it('removeUnknownKeys: the ^d_ Date is a fresh Date, not the same reference', () => {
    const clone = createRemoveUnknownKeysFn<Stamped>();
    const value = sample();
    const copy = clone(value) as Stamped;
    expect(copy.d_created).toBeInstanceOf(Date);
    expect(copy.d_created).not.toBe(value.d_created);
    expect((copy.d_created as Date).getTime()).toBe((value.d_created as Date).getTime());
  });

  it('the pattern decode sweep refuses a prototype-named key', () => {
    const decode = createJsonDecoderFn<Stamped>();
    expect(() => decode('{"name":"x","__proto__":{"admin":true}}')).toThrow('[mion] Unsafe property name: __proto__');
  });
});

// A pattern takes a key before the format of the record's own keys is asked.
type ByEmail = FormattedObject<Record<Email, unknown>, {patternProperties: {'@mion\\.io$': Date; '^x-': Date}}>;

describe('patternProperties beside a key format', () => {
  const day = new Date('2024-01-02T03:04:05.000Z');
  const value = () => ({'a@mion.io': day, 'x-1': day, 'a@b.com': 'plain'}) as ByEmail;

  it('every codec and parser reads the value the pattern asks for', () => {
    expect(createValidateFn<ByEmail>()(value())).toBe(true);
    const json = createJsonEncoderFn<ByEmail>()(value())!;
    const compact = createJsonEncoderFn<ByEmail>(undefined, {strategy: 'compact'})(value())!;
    expect(createJsonEncoderFn<ByEmail>(undefined, {strategy: 'mutate'})(value())).toBe(json);
    expect(createJsonDecoderFn<ByEmail>()(json)).toEqual(value());
    expect(createJsonDecoderFn<ByEmail>(undefined, {strategy: 'mutate'})(json)).toEqual(value());
    expect(createJsonDecoderFn<ByEmail>(undefined, {strategy: 'compact'})(compact)).toEqual(value());
    expect(createJsonParseFn<ByEmail>()(json)).toEqual(value());
    expect(createJsonParseFn<ByEmail>(undefined, {strategy: 'mutate'})(json)).toEqual(value());
    expect(createJsonParseFn<ByEmail>(undefined, {strategy: 'compact'})(compact)).toEqual(value());
  });

  it('a key neither takes is refused', () => {
    expect(createValidateFn<ByEmail>()({nope: 1})).toBe(false);
    expect(() => createParseFn<ByEmail>()({nope: 1})).toThrow('expected email at $.nope');
  });
});

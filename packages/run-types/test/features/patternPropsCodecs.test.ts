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
import {createMockDataFn} from '@mionjs/run-types/mocking';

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

// A key that fits both takes the value of the pattern.
type ByTemplate = FormattedObject<Record<`id-${string}`, Date>, {patternProperties: {'9$': string}}>;
type ByNumber = FormattedObject<Record<number, Date>, {patternProperties: {'^1': string}}>;
type ByText = FormattedObject<Record<string, Date>, {patternProperties: {'^x-': string}}>;
type Plain = FormattedObject<Record<`id-${string}`, number>, {patternProperties: {'^x-': string}}>;
interface EachKey {
  template: ByTemplate;
  number: ByNumber;
  text: ByText;
  plain: Plain;
}

describe('patternProperties beside a template, number or text key', () => {
  const day = '2024-01-02T03:04:05.000Z';
  const typed = (read: (text: string) => unknown) =>
    ({
      template: {'id-1': read(day), 'id-9': 'a', x9: 'b'},
      number: {2: read(day), 1: 'a', 10: 'b'},
      text: {any: read(day), 'x-1': 'a'},
      plain: {'id-1': 1, 'x-1': 'a'},
    }) as unknown as EachKey;
  const value = () => typed((text) => new Date(text));
  const validateStatic = createValidateFn<EachKey>();

  it('the encoder and the decoder of each strategy agree', () => {
    const json = createJsonEncoderFn<EachKey>()(value())!;
    const compact = createJsonEncoderFn<EachKey>(undefined, {strategy: 'compact'})(value())!;
    expect(JSON.parse(json)).toEqual(typed((text) => text));
    expect(createJsonEncoderFn<EachKey>(undefined, {strategy: 'mutate'})(value())).toBe(json);
    expect(createJsonDecoderFn<EachKey>()(json)).toEqual(value());
    expect(createJsonDecoderFn<EachKey>(undefined, {strategy: 'mutate'})(json)).toEqual(value());
    expect(createJsonDecoderFn<EachKey>(undefined, {strategy: 'compact'})(compact)).toEqual(value());
  });

  it('parse takes what validate takes (static and reflect)', () => {
    const sample = value();
    expect(validateStatic(sample)).toBe(true);
    expect(createValidateFn(sample)(value())).toBe(true);
    expect(createParseFn<EachKey>()(typed((text) => text))).toEqual(value());
    expect(createParseFn(sample)(typed((text) => text))).toEqual(value());
    const json = createJsonEncoderFn<EachKey>()(value())!;
    const compact = createJsonEncoderFn<EachKey>(undefined, {strategy: 'compact'})(value())!;
    expect(createJsonParseFn<EachKey>()(json)).toEqual(value());
    expect(createJsonParseFn<EachKey>(undefined, {strategy: 'mutate'})(json)).toEqual(value());
    expect(createJsonParseFn<EachKey>(undefined, {strategy: 'compact'})(compact)).toEqual(value());
  });

  it('a wrong value under a pattern key, and a key no rule takes, are refused', () => {
    for (const wrong of [
      {template: {'id-9': 1}},
      {number: {1: 1}},
      {text: {'x-1': 1}},
      {plain: {'x-1': 1}},
      {template: {nope: day}},
      {plain: {nope: 1}},
    ]) {
      const name = JSON.stringify(wrong);
      expect(validateStatic({...value(), ...wrong}), name).toBe(false);
      expect(() => createParseFn<EachKey>()({...typed((text) => text), ...wrong}), name).toThrow('expected');
    }
  });

  it('removeUnknownKeys and a mock follow the pattern', () => {
    expect(createRemoveUnknownKeysFn<EachKey>()(value())).toEqual(value());
    const mock = createMockDataFn<EachKey>();
    for (let seed = 0; seed < 2000; seed++) expect(validateStatic(mock({mock: {seed}})), String(seed)).toBe(true);
  });
});

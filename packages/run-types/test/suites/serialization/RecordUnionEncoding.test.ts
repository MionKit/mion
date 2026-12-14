// Regression: a union member is written bare unless it collides with another on its JSON kind and does not read back
// as written. This covers the record-union case the user flagged
// (`Record<string, number> | {type: string; isTypeError: true}`), pure-object and mixed atomic/object unions, and the
// `Record<string, Date>` member that collides with the plain object and is the `[index, value]` pair.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

// A bare TOP-LEVEL member never starts with the `[<index>,` pair. A nested property pair shows up as `:[<digit>`.
const TOP_ENVELOPE = /^\[-?\d/;
const PROP_ENVELOPE = /:\[\d/;

type RecordUnion = Record<string, number> | {type: string; isTypeError: true};

describe('serialization / record-union JSON encoding (regression)', () => {
  it('Record<string, number> | {type, isTypeError} → bare object, never paired', () => {
    const clone = createJsonEncoderFn<RecordUnion>();
    const mutate = createJsonEncoderFn<RecordUnion>(undefined, {strategy: 'mutate'});
    const compact = createJsonEncoderFn<RecordUnion>(undefined, {strategy: 'compact'});

    for (const enc of [clone, mutate, compact]) {
      // Object arm — declared-shape order (type, isTypeError).
      expect(enc({type: 'oops', isTypeError: true})).toBe('{"type":"oops","isTypeError":true}');
      // Record arm — bare object, no wrapper.
      expect(enc({a: 1, b: 2})).toBe('{"a":1,"b":2}');
      for (const value of [{type: 'oops', isTypeError: true} as RecordUnion, {a: 1, b: 2} as RecordUnion]) {
        const wire = enc(value)!;
        expect(wire).not.toMatch(TOP_ENVELOPE);
        expect(wire).not.toMatch(PROP_ENVELOPE);
      }
    }
  });

  it('record-union round-trips through the decoder with an identity decode', () => {
    const enc = createJsonEncoderFn<RecordUnion>();
    const dec = createJsonDecoderFn<RecordUnion>();
    expect(dec(enc({type: 'oops', isTypeError: true})!)).toEqual({type: 'oops', isTypeError: true});
    expect(dec(enc({a: 1, b: 2})!)).toEqual({a: 1, b: 2});
    expect(dec(enc({})!)).toEqual({});
  });

  it('pure object union {a: string} | {b: number} → bare object, no pair', () => {
    const clone = createJsonEncoderFn<{a: string} | {b: number}>();
    const mutate = createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'mutate'});

    for (const enc of [clone, mutate]) {
      expect(enc({a: 'hi'})).toBe('{"a":"hi"}');
      expect(enc({b: 7})).toBe('{"b":7}');
      expect(enc({a: 'hi'})).not.toMatch(TOP_ENVELOPE);
      expect(enc({b: 7})).not.toMatch(TOP_ENVELOPE);
    }
  });

  it('mixed atomic + object union string | {a: number} → bare value, no pair', () => {
    const clone = createJsonEncoderFn<string | {a: number}>();
    const dec = createJsonDecoderFn<string | {a: number}>();
    expect(clone('hi')).toBe('"hi"');
    expect(clone({a: 1})).toBe('{"a":1}');
    expect(clone('hi')).not.toMatch(TOP_ENVELOPE);
    expect(clone({a: 1})).not.toMatch(TOP_ENVELOPE);
    expect(dec(clone('hi')!)).toBe('hi');
    expect(dec(clone({a: 1})!)).toEqual({a: 1});
  });

  it('safe decoder still strips undeclared keys on a bare union wire', () => {
    // A bare wire must not weaken the default clone decoder: it still drops undeclared keys.
    const dec = createJsonDecoderFn<{a: string} | {b: number}>();
    const dirty = JSON.stringify({a: 'hi', evil: 'sneaky'});
    const back = dec(dirty) as Record<string, unknown>;
    expect(back.a).toBe('hi');
    expect(back.evil).toBeUndefined();
  });

  it('Record<string, Date> | {type, isTypeError} pairs only the Date record (both write an object)', () => {
    // Both members write an object; the plain one reads back as written and stays bare, the Date record does not and
    // is the `[index, value]` pair, so the decoder knows to rebuild Dates. Round-trip must still be exact.
    type DateRecordUnion = Record<string, Date> | {type: string; isTypeError: true};
    const enc = createJsonEncoderFn<DateRecordUnion>();
    const dec = createJsonDecoderFn<DateRecordUnion>();

    const objWire = enc({type: 'oops', isTypeError: true})!;
    const recWire = enc({when: new Date('2020-01-02T03:04:05.000Z')})!;
    expect(objWire).toBe('{"type":"oops","isTypeError":true}');
    expect(recWire).toMatch(TOP_ENVELOPE);

    expect(dec(objWire)).toEqual({type: 'oops', isTypeError: true});
    const restored = dec(recWire) as Record<string, unknown>;
    expect(restored.when).toBeInstanceOf(Date);
    expect((restored.when as Date).toISOString()).toBe('2020-01-02T03:04:05.000Z');
  });
});

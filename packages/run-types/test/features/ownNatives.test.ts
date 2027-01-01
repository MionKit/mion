// The type decides, never its name: an own `Map`, `Set`, `Date` or `RegExp` follows its members in every function.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonSchemaFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as Own from '../support/ownNatives.ts';
import {Map as OwnMapClass} from '../support/ownNativeClass.ts';

type Held = {
  map: Own.Map<string, number>;
  set: Own.Set<string>;
  date: Own.Date;
  rule: Own.RegExp;
};
type Places = {list: Own.Map<string, number>[]; record: Record<string, Own.Set<number>>};
type Either = Own.Map<string, number> | Map<string, number>;

const held: Held = {map: {key: 'a', val: 1}, set: {one: 'x'}, date: {day: 'mon'}, rule: {rule: '^a$'}};
const places: Places = {list: [{key: 'a', val: 1}], record: {r: {one: 2}}};

describe('own types named as built-in classes', () => {
  it('validate by their members', () => {
    const isHeld = createValidateFn<Held>();
    expect(isHeld(held)).toBe(true);
    expect(createValidateFn(held)(held)).toBe(true);
    expect(isHeld({...held, map: new Map([['a', 1]])})).toBe(false);
    expect(isHeld({...held, set: new Set(['x'])})).toBe(false);
    expect(isHeld({...held, date: new Date(0)})).toBe(false);
    expect(isHeld({...held, rule: /^a$/})).toBe(false);
    expect(createValidateFn<Places>()(places)).toBe(true);
    expect(createValidateFn<Places>()({...places, record: {r: {one: 'x'}}})).toBe(false);
  });

  it('a class too, in both call shapes', () => {
    const own = new OwnMapClass();
    expect(createValidateFn<OwnMapClass>()(own)).toBe(true);
    expect(createValidateFn(own)(own)).toBe(true);
    expect(getRunTypeId(own)).toBe(getRunTypeId<OwnMapClass>());
    expect(getRunTypeId<OwnMapClass>()).not.toBe(getRunTypeId<Map<string, string>>());
  });

  it('round-trip as plain objects', () => {
    const text = createJsonEncoderFn<Held>()(held);
    expect(text).toBe('{"map":{"key":"a","val":1},"set":{"one":"x"},"date":{"day":"mon"},"rule":{"rule":"^a$"}}');
    expect(createJsonDecoderFn<Held>()(text!)).toEqual(held);
    const placesText = createJsonEncoderFn<Places>()(places);
    expect(placesText).toBe('{"list":[{"key":"a","val":1}],"record":{"r":{"one":2}}}');
    expect(createJsonDecoderFn<Places>()(placesText!)).toEqual(places);
  });

  it('stay apart from the real one in a union', () => {
    const encode = createJsonEncoderFn<Either>();
    const decode = createJsonDecoderFn<Either>();
    const isEither = createValidateFn<Either>();
    const own: Either = {key: 'a', val: 1};
    const real: Either = new Map([['x', 2]]);
    expect(encode(own)).toBe('{"key":"a","val":1}');
    expect(encode(real)).toBe('[["x",2]]');
    expect(decode('{"key":"a","val":1}')).toEqual(own);
    expect(decode('[["x",2]]')).toEqual(real);
    expect(isEither(own)).toBe(true);
    expect(isEither(real)).toBe(true);
    expect(isEither({key: 'a'})).toBe(false);
  });

  it('mock plain objects', () => {
    const value = createMockDataFn<Held>()();
    expect(createValidateFn<Held>()(value)).toBe(true);
    expect(typeof value.date.day).toBe('string');
    expect(typeof value.map.val).toBe('number');
  });

  it('read as objects by the JSON schema', () => {
    const text = JSON.stringify(createJsonSchemaFn<{date: Own.Date}>()());
    expect(text).toContain('"day"');
    expect(text).not.toContain('date-time');
  });
});

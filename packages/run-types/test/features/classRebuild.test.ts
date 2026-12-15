/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Every decode family rebuilds a registered class the same way: the registered `deserialize`, else a bare
// `new cls()` given each declared property by name. Undeclared wire keys never reach the instance.

import {afterEach, describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {clearClassSerializers} from '../../src/runtypes/classSerializerRegistry.ts';

afterEach(() => {
  clearClassSerializers();
});

class Pt {
  x = 0;
  y = 0;
  sum(): number {
    return this.x + this.y;
  }
}

class RebuildNeedy {
  x = 0;
  constructor() {
    throw new Error('RebuildNeedy needs arguments');
  }
}

const strategies = ['clone', 'mutate', 'compact'] as const;
type Strategy = (typeof strategies)[number];
// Decoded values stay `unknown` until checked: a decoder's data-only result type is not the class layout under scriptc.
type Codec = {encode: (value: Pt) => string; decode: (json: string) => unknown; parse: (json: string) => unknown};

// Options are compile-time literals, so each strategy builds its own functions.
function codec(strategy: Strategy): Codec {
  if (strategy === 'mutate') {
    return {
      encode: (value) => createJsonEncoderFn<Pt>(undefined, {strategy: 'mutate'})(value) as string,
      decode: (json) => createJsonDecoderFn<Pt>(undefined, {strategy: 'mutate'})(json),
      parse: (json) => createJsonParseFn<Pt>(undefined, {strategy: 'mutate'})(json),
    };
  }
  if (strategy === 'compact') {
    return {
      encode: (value) => createJsonEncoderFn<Pt>(undefined, {strategy: 'compact'})(value) as string,
      decode: (json) => createJsonDecoderFn<Pt>(undefined, {strategy: 'compact'})(json),
      parse: (json) => createJsonParseFn<Pt>(undefined, {strategy: 'compact'})(json),
    };
  }
  return {
    encode: (value) => createJsonEncoderFn<Pt>()(value) as string,
    decode: (json) => createJsonDecoderFn<Pt>()(json),
    parse: (json) => createJsonParseFn<Pt>()(json),
  };
}

function decodeAll(strategy: Strategy, value: Pt): unknown[] {
  const {encode, decode, parse} = codec(strategy);
  const json = encode(value);
  return [decode(json), parse(json)];
}

function pt(x: number, y: number): Pt {
  const value = new Pt();
  value.x = x;
  value.y = y;
  return value;
}

describe('class rebuild / every registry case decodes the same in every family', () => {
  for (const strategy of strategies) {
    it(`${strategy} — no registration decodes a plain object`, () => {
      for (const back of decodeAll(strategy, pt(1, 2))) {
        expect(back).not.toBeInstanceOf(Pt);
        expect(back).toEqual({x: 1, y: 2});
      }
    });

    it(`${strategy} — no handler auto-instantiates and writes the declared props`, () => {
      registerClassSerializer(Pt);
      for (const back of decodeAll(strategy, pt(1, 2))) {
        expect(back).toBeInstanceOf(Pt);
        expect((back as Pt).sum()).toBe(3);
      }
    });

    it(`${strategy} — deserialize only rebuilds through the handler`, () => {
      registerClassSerializer(Pt, {deserialize: (data) => pt(data.x * 10, data.y * 10)});
      for (const back of decodeAll(strategy, pt(1, 2))) {
        expect(back).toBeInstanceOf(Pt);
        expect((back as Pt).sum()).toBe(30);
      }
    });

    it(`${strategy} — serialize only auto-instantiates from the custom wire`, () => {
      registerClassSerializer<Pt, {x: number; y: number}>(Pt, {serialize: (value) => ({x: value.y, y: value.x})});
      for (const back of decodeAll(strategy, pt(1, 2))) {
        expect(back).toBeInstanceOf(Pt);
        expect([(back as Pt).x, (back as Pt).y]).toEqual([2, 1]);
      }
    });

    it(`${strategy} — serialize and deserialize round trip through both handlers`, () => {
      registerClassSerializer<Pt, {x: number; y: number}>(Pt, {
        serialize: (value) => ({x: value.x + 1, y: value.y + 1}),
        deserialize: (data) => pt(data.x - 1, data.y - 1),
      });
      for (const back of decodeAll(strategy, pt(1, 2))) {
        expect(back).toBeInstanceOf(Pt);
        expect([(back as Pt).x, (back as Pt).y]).toEqual([1, 2]);
      }
    });
  }
});

describe('class rebuild / undeclared keys never touch the instance', () => {
  for (const strategy of ['clone', 'mutate'] as const) {
    it(`${strategy} — an extra key and an own __proto__ stay off the rebuilt instance`, () => {
      registerClassSerializer(Pt);
      const {decode, parse} = codec(strategy);
      const json = '{"x":1,"y":2,"extra":3,"__proto__":{"polluted":true}}';
      for (const back of [decode(json), parse(json)]) {
        expect(back).toBeInstanceOf(Pt);
        expect(Object.keys(back as object).sort()).toEqual(['x', 'y']);
        expect((back as Pt & {polluted?: boolean}).polluted).toBeUndefined();
      }
    });
  }
});

function needyCodec(strategy: Strategy): {decode: (json: string) => unknown; parse: (json: string) => unknown} {
  if (strategy === 'mutate') {
    return {
      decode: (json) => createJsonDecoderFn<RebuildNeedy>(undefined, {strategy: 'mutate'})(json),
      parse: (json) => createJsonParseFn<RebuildNeedy>(undefined, {strategy: 'mutate'})(json),
    };
  }
  if (strategy === 'compact') {
    return {
      decode: (json) => createJsonDecoderFn<RebuildNeedy>(undefined, {strategy: 'compact'})(json),
      parse: (json) => createJsonParseFn<RebuildNeedy>(undefined, {strategy: 'compact'})(json),
    };
  }
  return {decode: (json) => createJsonDecoderFn<RebuildNeedy>()(json), parse: (json) => createJsonParseFn<RebuildNeedy>()(json)};
}

describe('class rebuild / a constructor needing arguments fails with data-class-constructor-failed', () => {
  for (const strategy of strategies) {
    it(`${strategy} — decode and parse throw naming the class`, () => {
      registerClassSerializer(RebuildNeedy);
      const {decode, parse} = needyCodec(strategy);
      const json = strategy === 'compact' ? '[1]' : '{"x":1}';
      expect(() => decode(json)).toThrow(/data-class-constructor-failed.*RebuildNeedy/);
      expect(() => parse(json)).toThrow(/data-class-constructor-failed.*RebuildNeedy/);
    });
  }
});

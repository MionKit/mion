// The type decides, never its name: an own type named as a built-in follows its members in every function.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonSchemaFn,
  createParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as Own from '../support/ownNatives.ts';
import type {URL as PackageUrl} from '../support/packageUrl.d.ts';
import type {Note} from '../support/lib.notes.d.ts';
import {Chunk, Map as OwnMapClass, Promise as OwnPromiseClass, Set as OwnSetClass} from '../support/ownNativeClass.ts';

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
    const ownSet = new OwnSetClass();
    expect(createValidateFn<OwnSetClass>()(ownSet)).toBe(true);
    expect(createValidateFn(ownSet)(ownSet)).toBe(true);
    expect(createValidateFn<OwnSetClass>()(new Set(['x']))).toBe(false);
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
    expect(createValidateFn<Places>()(createMockDataFn<Places>()())).toBe(true);
    expect(createValidateFn<Either>()(createMockDataFn<Either>()())).toBe(true);
  });

  it('read as objects by the JSON schema', () => {
    const text = JSON.stringify(createJsonSchemaFn<Held>()());
    for (const member of ['key', 'val', 'one', 'day', 'rule']) expect(text).toContain(`"${member}"`);
    expect(text).not.toContain('date-time');
    expect(JSON.stringify(createJsonSchemaFn<Places>()())).toContain('"val"');
    expect(JSON.stringify(createJsonSchemaFn<Either>()())).toContain('"val"');
  });
});

type Named = {
  promise: Own.Promise<number>;
  like: Own.PromiseLike;
  frame: Own.Frame;
  day: Own.Temporal.PlainDate;
  page: PackageUrl;
};
const named: Named = {promise: {val: 1}, like: {key: 'a'}, frame: {size: 1, label: 'x'}, day: {day: 'mon'}, page: {page: 'home'}};

describe('own types named as a Promise, a buffer, a Temporal type or a URL', () => {
  it('validate by their members, in both call shapes', () => {
    const isNamed = createValidateFn<Named>();
    expect(isNamed(named)).toBe(true);
    expect(createValidateFn(named)(named)).toBe(true);
    expect(getRunTypeId(named)).toBe(getRunTypeId<Named>());
    expect(isNamed({...named, promise: {val: 'x'}})).toBe(false);
    expect(isNamed({...named, like: {}})).toBe(false);
    expect(isNamed({...named, frame: {size: 1}})).toBe(false);
    expect(isNamed({...named, day: {day: 1}})).toBe(false);
    expect(isNamed({...named, page: {page: 1}})).toBe(false);
  });

  it('a class too', () => {
    const promise = new OwnPromiseClass();
    const chunk = new Chunk();
    expect(createValidateFn<OwnPromiseClass>()(promise)).toBe(true);
    expect(createValidateFn(promise)(promise)).toBe(true);
    expect(createValidateFn<Chunk>()(chunk)).toBe(true);
    expect(createValidateFn(chunk)(chunk)).toBe(true);
    expect(createJsonEncoderFn<Chunk>()(chunk)).toBe('{"label":"x","size":1}');
  });

  it('round-trip as plain objects', () => {
    const text = createJsonEncoderFn<Named>()(named);
    expect(text).toBe(
      '{"promise":{"val":1},"like":{"key":"a"},"frame":{"label":"x","size":1},"day":{"day":"mon"},"page":{"page":"home"}}'
    );
    expect(createJsonDecoderFn<Named>()(text!)).toEqual(named);
  });

  it('mock plain objects', () => {
    const value = createMockDataFn<Named>()();
    expect(createValidateFn<Named>()(value)).toBe(true);
    expect(typeof value.day.day).toBe('string');
    expect(typeof value.page.page).toBe('string');
  });

  it('read as objects by the JSON schema', () => {
    const text = JSON.stringify(createJsonSchemaFn<Named>()());
    for (const member of ['val', 'key', 'size', 'label', 'day', 'page']) expect(text).toContain(`"${member}":{`);
    expect(text).not.toContain('"format"');
  });
});

class NoteOfGetter implements Note {
  title = 'a';
  get text() {
    return 'b';
  }
}

describe('a type of a file named like a TypeScript lib', () => {
  it('keeps an optional key that is not an own one in JSON', () => {
    expect(createJsonEncoderFn<Note>()(new NoteOfGetter())).toBe('{"title":"a","text":"b"}');
    const note: Note = new NoteOfGetter();
    expect(createJsonEncoderFn(note)(note)).toBe('{"title":"a","text":"b"}');
  });
});

interface Packet {
  buffer: string;
  byteLength: number;
  byteOffset: number;
}
class PacketClass {
  buffer = 'x';
  byteLength = 1;
  byteOffset = 2;
}
interface TextLength {
  buffer?: ArrayBuffer;
  byteLength: string;
  byteOffset: number;
}
type Packets = {one: Packet; many: PacketClass[]; text: TextLength; bytes?: Packet | string};
const packet: Packet = {buffer: 'x', byteLength: 1, byteOffset: 2};
const packets: Packets = {one: packet, many: [new PacketClass()], text: {byteLength: 'a', byteOffset: 1}, bytes: packet};

describe('own types with the key names of a typed array', () => {
  it('validate by their members, in both call shapes', () => {
    const isPackets = createValidateFn<Packets>();
    expect(isPackets(packets)).toBe(true);
    expect(createValidateFn(packets)(packets)).toBe(true);
    expect(getRunTypeId(packets)).toBe(getRunTypeId<Packets>());
    expect(isPackets({...packets, one: 3})).toBe(false);
    expect(isPackets({...packets, one: {...packet, buffer: 1}})).toBe(false);
    expect(isPackets({...packets, text: {byteLength: 1, byteOffset: 1}})).toBe(false);
    const own = new PacketClass();
    expect(createValidateFn<PacketClass>()(own)).toBe(true);
    expect(createValidateFn(own)(own)).toBe(true);
  });

  it('round-trip as plain objects', () => {
    const text = createJsonEncoderFn<Packets>()(packets);
    const one = '{"buffer":"x","byteLength":1,"byteOffset":2}';
    expect(text).toBe(`{"one":${one},"many":[${one}],"text":{"byteLength":"a","byteOffset":1},"bytes":${one}}`);
    expect(createJsonDecoderFn<Packets>()(text!)).toEqual(packets);
    expect(createParseFn<Packets>()(JSON.parse(text!))).toEqual(packets);
    expect(createRemoveUnknownKeysFn<Packet>()(packet)).toEqual(packet);
    expect(createGetValidationErrorsFn<Packet>()({...packet, buffer: 1}).length).toBe(1);
  });

  it('mock plain objects, and the JSON schema reads them as such', () => {
    const value = createMockDataFn<Packets>()();
    expect(createValidateFn<Packets>()(value)).toBe(true);
    expect(typeof value.one.buffer).toBe('string');
    expect(JSON.stringify(createJsonSchemaFn<Packet>()())).toContain('"buffer":{"type":"string"}');
  });
});

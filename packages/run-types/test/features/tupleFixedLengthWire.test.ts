// A tuple's JSON is fixed length in every strategy: every slot written, a missing optional as its absent marker
// (the first of 0, null, false the slot cannot hold), the rest items as one array in the rest slot.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
import type {JsonDecoderFn, JsonEncoderFn} from '@mionjs/run-types';

type Codec = {strategy: string; encode: JsonEncoderFn<any>; decode: JsonDecoderFn<unknown>};

function codecs(
  clone: [JsonEncoderFn<any>, JsonDecoderFn<unknown>],
  mutate: [JsonEncoderFn<any>, JsonDecoderFn<unknown>],
  compact: [JsonEncoderFn<any>, JsonDecoderFn<unknown>]
): Codec[] {
  return [
    {strategy: 'clone', encode: clone[0], decode: clone[1]},
    {strategy: 'mutate', encode: mutate[0], decode: mutate[1]},
    {strategy: 'compact', encode: compact[0], decode: compact[1]},
  ];
}

// Mutate encodes in place: each strategy gets its own copy of the value.
function expectWire(all: Codec[], value: () => unknown, wire: string, decoded: unknown = value()): void {
  for (const {strategy, encode, decode} of all) {
    const json = String(encode(value()));
    expect(json, strategy).toBe(wire);
    expect(decode(json), strategy).toStrictEqual(decoded);
  }
}

type Opt = [number, string?];
type TwoOpt = [number, string?, boolean?];
type Rest = [number, ...string[]];
type OptRest = [number, string?, ...Date[]];
type DateRest = [string, ...Date[]];
type BigRest = [string, ...bigint[]];
type NestedRest = [string, ...string[][]];
type Fixed = [number, string];

const opt = codecs(
  [createJsonEncoderFn<Opt>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Opt>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<Opt>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<Opt>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<Opt>(undefined, {strategy: 'compact'}), createJsonDecoderFn<Opt>(undefined, {strategy: 'compact'})]
);
const twoOpt = codecs(
  [createJsonEncoderFn<TwoOpt>(undefined, {strategy: 'clone'}), createJsonDecoderFn<TwoOpt>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<TwoOpt>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<TwoOpt>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<TwoOpt>(undefined, {strategy: 'compact'}), createJsonDecoderFn<TwoOpt>(undefined, {strategy: 'compact'})]
);
const rest = codecs(
  [createJsonEncoderFn<Rest>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Rest>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<Rest>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<Rest>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<Rest>(undefined, {strategy: 'compact'}), createJsonDecoderFn<Rest>(undefined, {strategy: 'compact'})]
);
const optRest = codecs(
  [createJsonEncoderFn<OptRest>(undefined, {strategy: 'clone'}), createJsonDecoderFn<OptRest>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<OptRest>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<OptRest>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<OptRest>(undefined, {strategy: 'compact'}), createJsonDecoderFn<OptRest>(undefined, {strategy: 'compact'})]
);
const dateRest = codecs(
  [createJsonEncoderFn<DateRest>(undefined, {strategy: 'clone'}), createJsonDecoderFn<DateRest>(undefined, {strategy: 'clone'})],
  [
    createJsonEncoderFn<DateRest>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<DateRest>(undefined, {strategy: 'mutate'}),
  ],
  [
    createJsonEncoderFn<DateRest>(undefined, {strategy: 'compact'}),
    createJsonDecoderFn<DateRest>(undefined, {strategy: 'compact'}),
  ]
);
const bigRest = codecs(
  [createJsonEncoderFn<BigRest>(undefined, {strategy: 'clone'}), createJsonDecoderFn<BigRest>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<BigRest>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<BigRest>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<BigRest>(undefined, {strategy: 'compact'}), createJsonDecoderFn<BigRest>(undefined, {strategy: 'compact'})]
);
const nestedRest = codecs(
  [
    createJsonEncoderFn<NestedRest>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<NestedRest>(undefined, {strategy: 'clone'}),
  ],
  [
    createJsonEncoderFn<NestedRest>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<NestedRest>(undefined, {strategy: 'mutate'}),
  ],
  [
    createJsonEncoderFn<NestedRest>(undefined, {strategy: 'compact'}),
    createJsonDecoderFn<NestedRest>(undefined, {strategy: 'compact'}),
  ]
);
const fixed = codecs(
  [createJsonEncoderFn<Fixed>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Fixed>(undefined, {strategy: 'clone'})],
  [createJsonEncoderFn<Fixed>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<Fixed>(undefined, {strategy: 'mutate'})],
  [createJsonEncoderFn<Fixed>(undefined, {strategy: 'compact'}), createJsonDecoderFn<Fixed>(undefined, {strategy: 'compact'})]
);

const day = '2026-01-02T03:04:05.006Z';

describe('tuple JSON is fixed length in every strategy', () => {
  it('a fixed tuple is unchanged', () => {
    expectWire(fixed, (): Fixed => [1, 'a'], '[1,"a"]');
  });

  it('a missing optional is its absent marker, decoded back as undefined', () => {
    expectWire(opt, (): Opt => [1], '[1,0]', [1, undefined]);
    expectWire(opt, (): Opt => [1, undefined], '[1,0]', [1, undefined]);
    expectWire(opt, (): Opt => [1, 'a'], '[1,"a"]');
    expectWire(twoOpt, (): TwoOpt => [1, undefined, true], '[1,0,true]');
    expectWire(twoOpt, (): TwoOpt => [1], '[1,0,0]', [1, undefined, undefined]);
  });

  it('a rest is one array in the last slot, with 0, 1 and many items', () => {
    expectWire(rest, (): Rest => [1], '[1,[]]');
    expectWire(rest, (): Rest => [1, 'a'], '[1,["a"]]');
    expectWire(rest, (): Rest => [1, 'a', 'b', 'c'], '[1,["a","b","c"]]');
  });

  it('an optional then a rest', () => {
    expectWire(optRest, (): OptRest => [1], '[1,0,[]]', [1, undefined]);
    expectWire(optRest, (): OptRest => [1, 'a', new Date(day)], `[1,"a",["${day}"]]`);
    expectWire(optRest, (): OptRest => [1, undefined, new Date(day)], `[1,0,["${day}"]]`);
  });

  it('a rest whose element needs a transform', () => {
    expectWire(dateRest, (): DateRest => ['a', new Date(day), new Date(day)], `["a",["${day}","${day}"]]`);
    expectWire(bigRest, (): BigRest => ['a', 1n, 22n], '["a",["1","22"]]');
  });

  it('a rest whose element is itself an array', () => {
    expectWire(nestedRest, (): NestedRest => ['a', ['x', 'y'], []], '["a",[["x","y"],[]]]');
    expectWire(nestedRest, (): NestedRest => ['a'], '["a",[]]');
  });

  it('a long rest decodes without spreading it into one call', () => {
    const many = Array.from({length: 200_000}, (_, i) => `s${i}`);
    for (const {strategy, encode, decode} of rest) {
      expect((decode(String(encode([1, ...many]))) as Rest).length, strategy).toBe(many.length + 1);
    }
  });
});

describe('the absent marker is picked per slot from its type', () => {
  type NumSlot = [string, number?];
  type NumNull = [string, (number | null)?];
  type AllThree = [string, (number | null | boolean)?];
  type StrNull = [string, (string | null)?];
  type NumOrStr = [number, (number | string)?];

  it('number → null, number | null → false, number | string → null', () => {
    const numEnc = createJsonEncoderFn<NumSlot>();
    const numDec = createJsonDecoderFn<NumSlot>();
    expect(numEnc(['a'])).toBe('["a",null]');
    expect(numDec('["a",null]')).toStrictEqual(['a', undefined]);
    expect(numDec('["a",0]')).toStrictEqual(['a', 0]);
    const numNullEnc = createJsonEncoderFn<NumNull>();
    const numNullDec = createJsonDecoderFn<NumNull>();
    expect(numNullEnc(['a'])).toBe('["a",false]');
    expect(numNullEnc(['a', null])).toBe('["a",null]');
    expect(numNullDec('["a",null]')).toStrictEqual(['a', null]);
    expect(numNullDec('["a",false]')).toStrictEqual(['a', undefined]);
    expect(createJsonEncoderFn<NumOrStr>()([1])).toBe('[1,null]');
  });

  it('a slot that can hold all three uses null, so a present null reads back as missing', () => {
    const encode = createJsonEncoderFn<AllThree>();
    const decode = createJsonDecoderFn<AllThree>();
    expect(encode(['a'])).toBe('["a",null]');
    expect(encode(['a', null])).toBe('["a",null]');
    expect(decode('["a",null]')).toStrictEqual(['a', undefined]);
    expect(decode('["a",false]')).toStrictEqual(['a', false]);
  });

  it('a present null in a slot that cannot hold a number survives', () => {
    const encode = createJsonEncoderFn<StrNull>();
    const decode = createJsonDecoderFn<StrNull>();
    expect(encode(['a', null])).toBe('["a",null]');
    expect(encode(['a'])).toBe('["a",0]');
    expect(decode(String(encode(['a', null])))).toStrictEqual(['a', null]);
  });
});

describe('a tuple nested in other shapes', () => {
  interface Holder {
    pair: Opt;
    tail: Rest;
    list: Rest[];
    byKey: Map<string, OptRest>;
  }
  const value = (): Holder => ({
    pair: [1],
    tail: [2, 'a'],
    list: [[3], [4, 'b', 'c']],
    byKey: new Map([['k', [5, undefined, new Date(day)] as OptRest]]),
  });
  const decoded: Holder = {
    pair: [1, undefined],
    tail: [2, 'a'],
    list: [[3], [4, 'b', 'c']],
    byKey: new Map([['k', [5, undefined, new Date(day)] as OptRest]]),
  };
  const keyed = `{"pair":[1,0],"tail":[2,["a"]],"list":[[3,[]],[4,["b","c"]]],"byKey":[["k",[5,0,["${day}"]]]]}`;

  it('inside an object, an array and a Map value', () => {
    const keyedCodecs: [JsonEncoderFn<any>, JsonDecoderFn<unknown>][] = [
      [createJsonEncoderFn<Holder>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Holder>(undefined, {strategy: 'clone'})],
      [
        createJsonEncoderFn<Holder>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<Holder>(undefined, {strategy: 'mutate'}),
      ],
    ];
    for (const [encodeKeyed, decodeKeyed] of keyedCodecs) {
      const json = String(encodeKeyed(value()));
      expect(json).toBe(keyed);
      expect(decodeKeyed(json)).toStrictEqual(decoded);
    }
    const encode = createJsonEncoderFn<Holder>(undefined, {strategy: 'compact'});
    const decode: JsonDecoderFn<unknown> = createJsonDecoderFn<Holder>(undefined, {strategy: 'compact'});
    const json = String(encode(value()));
    expect(json).toBe(`[[1,0],[2,["a"]],[[3,[]],[4,["b","c"]]],[["k",[5,0,["${day}"]]]]]`);
    expect(decode(json)).toStrictEqual(decoded);
  });

  it('as a union member, inside the [index, value] envelope', () => {
    type WithRest = Rest | string;
    const encode = createJsonEncoderFn<WithRest>();
    const decode: JsonDecoderFn<unknown> = createJsonDecoderFn<WithRest>();
    const json = String(encode([1, 'a', 'b']));
    expect(JSON.parse(json)).toStrictEqual([expect.any(Number), [1, ['a', 'b']]]);
    expect(decode(json)).toStrictEqual([1, 'a', 'b']);
    expect(decode(String(encode('x')))).toBe('x');
  });
});

describe('decoders convert only the exact wire form', () => {
  const validate = createValidateFn<Rest>();
  // any other length or a non-array rest slot is refused; a non-array body goes to validation
  const refused = ['[1]', '[1,"a","b"]', '[1,"a"]', '[1,["a"],"b"]', '[1,{"0":"a"}]'];
  const leftAlone = ['{"0":1,"1":[]}', 'null'];

  for (const text of refused) {
    it(`${text} is refused`, () => {
      for (const {strategy, decode} of rest) {
        // Node refuses the wire form; a native binary's checked read throws the parse error, at the rest slot first.
        expect(() => decode(text), strategy).toThrow(
          /^(\[mion\] Can not json decode tuple|rt-parse-validation-error: expected (tuple at \$, got array|array at \$\[1\], got \w+)$)/
        );
      }
    });
  }

  for (const text of leftAlone) {
    it(`${text} is left for validation`, () => {
      for (const {strategy, decode} of rest) {
        let value: unknown;
        try {
          value = decode(text);
        } catch (err) {
          // A native binary checks the whole wire, so it refuses a non-array root up front.
          expect((err as Error).message, strategy).toMatch(/^rt-parse-validation-error: expected \w+ at \$, got (object|null)$/);
          continue;
        }
        expect(value, strategy).toStrictEqual(JSON.parse(text));
        expect(validate(value), strategy).toBe(false);
      }
    });
  }

  it('a nested tuple with an optional item, of the wrong length, is refused too', () => {
    type Holder = {pair: [number, string?]};
    const decoders: [string, JsonDecoderFn<unknown>, string, string][] = [
      ['clone', createJsonDecoderFn<Holder>(undefined, {strategy: 'clone'}), '{"pair":[1]}', '{"pair":[1,"a"]}'],
      ['mutate', createJsonDecoderFn<Holder>(undefined, {strategy: 'mutate'}), '{"pair":[1]}', '{"pair":[1,"a"]}'],
      ['compact', createJsonDecoderFn<Holder>(undefined, {strategy: 'compact'}), '[[1]]', '[[1,"a"]]'],
    ];
    for (const [strategy, decode, short, good] of decoders) {
      expect(() => decode(short), strategy).toThrow(
        /^(\[mion\] Can not json decode tuple|rt-parse-validation-error: expected tuple at \$(\.pair|\[0\]), got array$)/
      );
      expect(decode(good), strategy).toStrictEqual({pair: [1, 'a']});
    }
  });
});

// A batch mapping sends `null` for a mapped param; the server writes the real value there before it decodes.
describe('a root tuple slot that cannot hold null lets a null placeholder through', () => {
  type Params = [{at: Date}, [string, ...Date[]], ...Date[]];
  const encoders = [
    ['clone', createJsonEncoderFn<Params>(undefined, {strategy: 'clone'})],
    ['mutate', createJsonEncoderFn<Params>(undefined, {strategy: 'mutate'})],
    ['compact', createJsonEncoderFn<Params>(undefined, {strategy: 'compact'})],
  ] as const;

  for (const [strategy, encode] of encoders) {
    it(strategy, () => {
      const json = String(encode([null, ['s', new Date(day)], new Date(day), null] as unknown as Params));
      expect(JSON.parse(json)).toEqual([null, ['s', [day]], [day, null]]);
    });
  }
});

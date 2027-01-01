// An optional tuple slot holding `undefined` is written as a stand-in and read back as `undefined`, never as a `null`
// its type does not hold. A `null` its type holds stays `null`, in every decoder and parser alike.

import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {fixedTuples} from '../support/fixedTuples.ts';

type Pair = [number, number?];
type NullPair = [number, (number | null)?];
type Rows = {
  num: Pair;
  str: [number, string?];
  bool: [boolean?];
  literal: [number, 'x'?];
  either: [number, (string | number)?];
  orUndefined: [number, (number | undefined)?];
  nullItems: [number, (string | null)[]?];
  date: [number, Date?];
  object: [number, {a: number}?];
  rest: [number, number?, ...string[]];
  nested: [[number, number?], string?];
  list: Pair[];
  required: [number, number | undefined];
  nullable: NullPair;
  onlyNull: [number, null?];
  nullDate: [number, (Date | null)?];
  open: [number, unknown?];
  everyMarker: [number, (null | boolean | number)?];
  besideText: Pair | string;
  besideObject: Pair | {a: string};
  besideDate: Pair | Date;
  nullBesideDate: NullPair | Date;
  twoTuples: Pair | [string, null?];
};

const day = new Date('2026-01-02T00:00:00.000Z');

type Read = (json: string) => Rows;
const strategies: [string, (value: Rows) => string | undefined, decode: Read, parse: Read][] = [
  ['clone', createJsonEncoderFn<Rows>(), createJsonDecoderFn<Rows>(), createJsonParseFn<Rows>()],
  [
    'mutate',
    createJsonEncoderFn<Rows>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<Rows>(undefined, {strategy: 'mutate'}),
    createJsonParseFn<Rows>(undefined, {strategy: 'mutate'}),
  ],
  [
    'compact',
    createJsonEncoderFn<Rows>(undefined, {strategy: 'compact'}),
    createJsonDecoderFn<Rows>(undefined, {strategy: 'compact'}),
    createJsonParseFn<Rows>(undefined, {strategy: 'compact'}),
  ],
];

const absent = (): Rows => ({
  num: [0, undefined],
  str: [0, undefined],
  bool: [undefined],
  literal: [0, undefined],
  either: [0, undefined],
  orUndefined: [0, undefined],
  nullItems: [0, undefined],
  date: [0, undefined],
  object: [0, undefined],
  rest: [0, undefined, 'a'],
  nested: [[0, undefined], undefined],
  list: [[0, undefined]],
  required: [0, undefined],
  nullable: [0, undefined],
  onlyNull: [0, undefined],
  nullDate: [0, undefined],
  open: [0, undefined],
  everyMarker: [0, undefined],
  besideText: [0, undefined],
  besideObject: [0, undefined],
  besideDate: [0, undefined],
  nullBesideDate: [0, undefined],
  twoTuples: [0, undefined],
});

const holdingNull = (): Rows => ({
  ...absent(),
  nullItems: [0, [null]],
  nullable: [0, null],
  onlyNull: [0, null],
  nullDate: [0, null],
  open: [0, null],
  everyMarker: [0, null],
  nullBesideDate: [0, null],
  twoTuples: ['a', null],
});

const present = (): Rows => ({
  num: [0, 1],
  str: [0, 'a'],
  bool: [false],
  literal: [0, 'x'],
  either: [0, 'a'],
  orUndefined: [0, 0],
  nullItems: [0, ['a']],
  date: [0, day],
  object: [0, {a: 1}],
  rest: [0, 1, 'a'],
  nested: [[0, 1], 'a'],
  list: [[0, 1], [0]],
  required: [0, 1],
  nullable: [0, 1],
  onlyNull: [0, null],
  nullDate: [0, day],
  open: [0, 'a'],
  everyMarker: [0, true],
  besideText: 'a',
  besideObject: {a: 'a'},
  besideDate: day,
  nullBesideDate: [0, 1],
  twoTuples: [0, 1],
});

// JSON has one `null` for both, so `undefined` reads back as the `null` the type holds. With fixedTuples only a slot
// that also holds a number and a boolean has no free stand-in.
const absentReadBack = (): Rows => {
  const rows: Rows = {...absent(), open: [0, null], everyMarker: [0, null]};
  if (fixedTuples) return rows;
  return {...rows, nullable: [0, null], onlyNull: [0, null], nullDate: [0, null], nullBesideDate: [0, null]};
};

const presentReadBack = (): Rows =>
  fixedTuples
    ? {
        ...present(),
        list: [
          [0, 1],
          [0, undefined],
        ],
      }
    : present();

describe('an optional tuple slot after a round trip', () => {
  const isRows = createValidateFn<Rows>();
  for (const [strategy, encode, decode, parse] of strategies) {
    for (const [road, read] of [
      ['decoder', decode],
      ['parse', parse],
    ] as [string, Read][]) {
      it(`${road} ${strategy}: undefined`, () => {
        const back = read(encode(absent())!);
        expect(back).toStrictEqual(absentReadBack());
        expect(isRows(back)).toBe(true);
      });
      it(`${road} ${strategy}: null where the type holds it`, () => {
        const back = read(encode(holdingNull())!);
        expect(back).toStrictEqual(holdingNull());
        expect(isRows(back)).toBe(true);
      });
      it(`${road} ${strategy}: a value`, () => {
        expect(read(encode(present())!)).toStrictEqual(presentReadBack());
      });
    }
  }

  it('the same from a value', () => {
    const rows = absent();
    expect(getRunTypeId(rows)).toBe(getRunTypeId<Rows>());
    for (const read of [
      createJsonDecoderFn(rows),
      createJsonDecoderFn(rows, {strategy: 'mutate'}),
      createJsonParseFn(rows),
      createJsonParseFn(rows, {strategy: 'mutate'}),
    ])
      expect(read(createJsonEncoderFn(rows)(absent())!)).toStrictEqual(absentReadBack());
    const compact = createJsonEncoderFn(rows, {strategy: 'compact'})(absent())!;
    expect(createJsonDecoderFn(rows, {strategy: 'compact'})(compact)).toStrictEqual(absentReadBack());
    expect(createJsonParseFn(rows, {strategy: 'compact'})(compact)).toStrictEqual(absentReadBack());
  });
});

describe('an optional slot of a root tuple', () => {
  const pair = [0, undefined] as Pair;
  const nullPair = [0, null] as NullPair;

  it('both call shapes share one type', () => {
    expect(getRunTypeId<Pair>()).toBe(getRunTypeId(pair));
    expect(getRunTypeId<NullPair>()).toBe(getRunTypeId(nullPair));
  });

  it('null reads back as undefined (static)', () => {
    expect(createJsonDecoderFn<Pair>()('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn<Pair>(undefined, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn<Pair>(undefined, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createParseFn<Pair>()([0, null])).toStrictEqual([0, undefined]);
    expect(createParseFn<Pair>(undefined, {strategy: 'mutate'})([0, null])).toStrictEqual([0, undefined]);
  });

  it('null reads back as undefined (value)', () => {
    expect(createJsonDecoderFn(pair)('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn(pair, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn(pair, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createParseFn(pair)([0, null])).toStrictEqual([0, undefined]);
    expect(createParseFn(pair, {strategy: 'mutate'})([0, null])).toStrictEqual([0, undefined]);
  });

  it('a null the slot holds stays (static)', () => {
    expect(createJsonDecoderFn<NullPair>()('[0,null]')).toStrictEqual([0, null]);
    expect(createJsonDecoderFn<NullPair>(undefined, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, null]);
    expect(createJsonDecoderFn<NullPair>(undefined, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, null]);
    expect(createParseFn<NullPair>()([0, null])).toStrictEqual([0, null]);
    expect(createParseFn<NullPair>(undefined, {strategy: 'mutate'})([0, null])).toStrictEqual([0, null]);
  });

  it('a null the slot holds stays (value)', () => {
    expect(createJsonDecoderFn(nullPair)('[0,null]')).toStrictEqual([0, null]);
    expect(createJsonDecoderFn(nullPair, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, null]);
    expect(createJsonDecoderFn(nullPair, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, null]);
    expect(createParseFn(nullPair)([0, null])).toStrictEqual([0, null]);
    expect(createParseFn(nullPair, {strategy: 'mutate'})([0, null])).toStrictEqual([0, null]);
  });
});

describe('a root union holding a tuple with an optional slot', () => {
  it('reads the slot back in every strategy (static)', () => {
    type Mixed = Pair | string;
    expect(createJsonDecoderFn<Mixed>()('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn<Mixed>(undefined, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn<Mixed>(undefined, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonParseFn<Mixed>()('[0,null]')).toStrictEqual([0, undefined]);
  });

  it('reads the slot back in every strategy (value)', () => {
    const mixed = [0, undefined] as Pair | string;
    expect(createJsonDecoderFn(mixed)('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn(mixed, {strategy: 'mutate'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonDecoderFn(mixed, {strategy: 'compact'})('[0,null]')).toStrictEqual([0, undefined]);
    expect(createJsonParseFn(mixed)('[0,null]')).toStrictEqual([0, undefined]);
  });
});

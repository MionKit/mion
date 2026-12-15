// The class rows, apart from wireTypesEveryNode.rows.ts: under --strict scriptc each class adds a branch to code that is
// already untyped (a loose encoder, the test helpers), so their suite carries its own pin.
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createPrepareForJsonFn,
  createRestoreFromJsonFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {row, type WireRow} from './wireRow.ts';

// Its own serialize handler writes the wire: W_ and C_ are the W its registration states, on every target.
export class Price {
  constructor(public cents: number) {}
}
registerClassSerializer<Price, string>(Price, {
  serialize: (price) => String(price.cents),
  deserialize: (cents) => new Price(Number(cents)),
});
const firstPrice = new Price(1);

// An object W: the compact wire keeps it an object, since the handler writes it.
export interface CoinWire {
  value: number;
  unit: string;
}
export class Coin {
  constructor(
    public value: number = 0,
    public unit: string = 'eur'
  ) {}
}
registerClassSerializer<Coin, CoinWire>(Coin, {
  serialize: (coin) => ({value: coin.value, unit: coin.unit}),
  deserialize: (wire) => new Coin(wire.value, wire.unit),
});
const firstCoin = new Coin(1);

// W wider than what the lambda returns: the wire type is the stated W.
export interface StampWire {
  at: string;
  note?: string;
}
export class Stamp {
  constructor(public at: string = '') {}
}
registerClassSerializer<Stamp, StampWire>(Stamp, {
  serialize: (stamp) => ({at: stamp.at}),
  deserialize: (wire) => new Stamp(wire.at),
});
const firstStamp = new Stamp('x');

// A union decides its wire by the class's type alone, registered or not, so it is the same on every target.
export class Tock {
  constructor(public n: string = '') {}
}
registerClassSerializer<Tock, {n: string}>(Tock, {
  serialize: (tock) => ({n: tock.n}),
  deserialize: (wire) => new Tock(wire.n),
});
// A class with an index signature: a type reads it as a record, the build as a named class.
export class Bag {
  [key: string]: string;
}
registerClassSerializer<Bag, Record<string, string>>(Bag, {
  serialize: (bag) => {
    const wire: Record<string, string> = {};
    for (const key of Object.keys(bag)) wire[key] = bag[key];
    return wire;
  },
  deserialize: (wire) => {
    const bag = new Bag();
    for (const key of Object.keys(wire)) bag[key] = wire[key];
    return bag;
  },
});
const bagOf = (key: string, value: string): Bag => {
  const bag = new Bag();
  bag[key] = value;
  return bag;
};
export type BagsOrTexts = Bag[] | string[];
export type BagOrCounts = Bag | Record<string, number>;
export type TocksOrTexts = Tock[] | string[];
export type TockPropOrTexts = {a: Tock[]} | {a: string[]};

export const classRows: WireRow[] = [
  row<Price>({
    name: 'class with its own serialize handler',
    json: {clone: ['"150"', '"0"'], compact: ['"150"', '"0"']},
    samples: () => [new Price(150), new Price(0)],
    ids: [getRunTypeId<Price>(), getRunTypeId(firstPrice)],
    clone: [createPrepareForJsonFn<Price>(), createRestoreFromJsonFn<Price>()],
    compact: [
      createPrepareForJsonFn<Price>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Price>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Coin>({
    name: 'class whose serialize writes an object',
    json: {clone: ['{"value":5,"unit":"usd"}'], compact: ['{"value":5,"unit":"usd"}']},
    samples: () => [new Coin(5, 'usd')],
    ids: [getRunTypeId<Coin>(), getRunTypeId(firstCoin)],
    clone: [createPrepareForJsonFn<Coin>(), createRestoreFromJsonFn<Coin>()],
    compact: [
      createPrepareForJsonFn<Coin>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Coin>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Stamp>({
    name: 'class whose wire type is wider than its serialize return',
    json: {clone: ['{"at":"noon"}'], compact: ['{"at":"noon"}']},
    samples: () => [new Stamp('noon')],
    ids: [getRunTypeId<Stamp>(), getRunTypeId(firstStamp)],
    clone: [createPrepareForJsonFn<Stamp>(), createRestoreFromJsonFn<Stamp>()],
    compact: [
      createPrepareForJsonFn<Stamp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Stamp>(undefined, {strategy: 'compact'}),
    ],
  }),
  // A named class pairs the union on every target, whether or not it is registered.
  row<TocksOrTexts>({
    name: 'an array of a class beside a string array',
    json: {clone: ['[1,[{"n":"x"}]]', '[0,["y"]]'], compact: ['[1,[{"n":"x"}]]', '[0,["y"]]']},
    samples: (): TocksOrTexts[] => [[new Tock('x')], ['y']],
    ids: [getRunTypeId<TocksOrTexts>(), getRunTypeId([new Tock('x')] as TocksOrTexts)],
    clone: [createPrepareForJsonFn<TocksOrTexts>(), createRestoreFromJsonFn<TocksOrTexts>()],
    compact: [
      createPrepareForJsonFn<TocksOrTexts>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TocksOrTexts>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TockPropOrTexts>({
    name: 'a merged prop holding a class array or a string array',
    json: {clone: ['{"a":[0,[{"n":"x"}]]}', '{"a":[1,["y"]]}'], compact: ['[[0,[{"n":"x"}]]]', '[[1,["y"]]]']},
    samples: (): TockPropOrTexts[] => [{a: [new Tock('x')]}, {a: ['y']}],
    ids: [getRunTypeId<TockPropOrTexts>(), getRunTypeId({a: ['y']} as TockPropOrTexts)],
    clone: [createPrepareForJsonFn<TockPropOrTexts>(), createRestoreFromJsonFn<TockPropOrTexts>()],
    compact: [
      createPrepareForJsonFn<TockPropOrTexts>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TockPropOrTexts>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<BagsOrTexts>({
    name: 'an array of an indexed class beside a string array',
    json: {clone: ['[1,[{"k":"x"}]]', '[0,["y"]]'], compact: ['[1,[{"k":"x"}]]', '[0,["y"]]']},
    samples: (): BagsOrTexts[] => [[bagOf('k', 'x')], ['y']],
    ids: [getRunTypeId<BagsOrTexts>(), getRunTypeId(['y'] as BagsOrTexts)],
    clone: [createPrepareForJsonFn<BagsOrTexts>(), createRestoreFromJsonFn<BagsOrTexts>()],
    compact: [
      createPrepareForJsonFn<BagsOrTexts>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<BagsOrTexts>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<BagOrCounts>({
    name: 'an indexed class beside a record',
    json: {clone: ['[0,{"k":"x"}]', '[1,{"n":1}]'], compact: ['[0,{"k":"x"}]', '[1,{"n":1}]']},
    samples: (): BagOrCounts[] => [bagOf('k', 'x'), {n: 1}],
    ids: [getRunTypeId<BagOrCounts>(), getRunTypeId({n: 1} as BagOrCounts)],
    clone: [createPrepareForJsonFn<BagOrCounts>(), createRestoreFromJsonFn<BagOrCounts>()],
    compact: [
      createPrepareForJsonFn<BagOrCounts>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<BagOrCounts>(undefined, {strategy: 'compact'}),
    ],
  }),
];

/** The JSON string functions type no wire, so they hold a class with its own serializer on every target. **/
export const priceJson = {
  encoders: [createJsonEncoderFn<Price>(), createJsonEncoderFn(firstPrice)],
  decoders: [createJsonDecoderFn<Price>(), createJsonDecoderFn(firstPrice)],
};

// Class rows whose serialize writes an object. Kept out of wireTypesClasses' native strict suite: a typed restore of
// untyped JSON into an object wire is dynamic under scriptc, so each row would raise that suite's pin.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {row, type WireRow} from './wireRow.ts';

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

export const classObjectRows: WireRow[] = [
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
];

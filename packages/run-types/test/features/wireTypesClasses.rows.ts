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

// Its own serialize handler writes the wire: W_ and C_ are what serialize returns under scriptc, which registers it at
// build time. On Node the registry fills at run time, after the build printed the declared props.
export class Money {
  constructor(public cents: number) {}
}
registerClassSerializer(Money, {
  serialize: (money: Money): string => String(money.cents),
  deserialize: (cents) => new Money(Number(cents)),
});
const firstMoney = new Money(1);

export const classRows: WireRow[] = [
  row<Money>({
    name: 'class with its own serialize handler',
    samples: () => [new Money(150), new Money(0)],
    ids: [getRunTypeId<Money>(), getRunTypeId(firstMoney)],
    clone: [createPrepareForJsonFn<Money>(), createRestoreFromJsonFn<Money>()],
    compact: [
      createPrepareForJsonFn<Money>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Money>(undefined, {strategy: 'compact'}),
    ],
  }),
];

/** The JSON string functions type no wire, so they hold a class with its own serializer on every target. **/
export const moneyJson = {
  encoders: [createJsonEncoderFn<Money>(), createJsonEncoderFn(firstMoney)],
  decoders: [createJsonDecoderFn<Money>(), createJsonDecoderFn(firstMoney)],
};

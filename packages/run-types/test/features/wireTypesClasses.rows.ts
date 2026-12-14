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
];

/** The JSON string functions type no wire, so they hold a class with its own serializer on every target. **/
export const priceJson = {
  encoders: [createJsonEncoderFn<Price>(), createJsonEncoderFn(firstPrice)],
  decoders: [createJsonDecoderFn<Price>(), createJsonDecoderFn(firstPrice)],
};

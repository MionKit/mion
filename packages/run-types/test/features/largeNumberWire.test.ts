// The shared large samples on the wire: a bigint is written as its exact digit string, a number as JSON writes it,
// and each decodes back to the same value. Both call shapes, every strategy.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import {LARGE_BIGINTS, LARGE_NUMBERS} from '../suites/largeNumbers.ts';

interface Holder {
  big: bigint;
  n: number;
}

const sample: Holder = {big: 1n, n: 1};

const pipelines = {
  'static clone': [createJsonEncoderFn<Holder>(undefined, {strategy: 'clone'}), createJsonDecoderFn<Holder>()],
  'static mutate': [
    createJsonEncoderFn<Holder>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<Holder>(undefined, {strategy: 'mutate'}),
  ],
  'static compact': [
    createJsonEncoderFn<Holder>(undefined, {strategy: 'compact'}),
    createJsonDecoderFn<Holder>(undefined, {strategy: 'compact'}),
  ],
  'value clone': [createJsonEncoderFn(sample, {strategy: 'clone'}), createJsonDecoderFn(sample)],
  'value mutate': [createJsonEncoderFn(sample, {strategy: 'mutate'}), createJsonDecoderFn(sample, {strategy: 'mutate'})],
  'value compact': [createJsonEncoderFn(sample, {strategy: 'compact'}), createJsonDecoderFn(sample, {strategy: 'compact'})],
} as const;

describe('large numbers on the JSON wire', () => {
  for (const [name, [encode, decode]] of Object.entries(pipelines)) {
    it(`${name}: a bigint travels as its exact digit string`, () => {
      for (const big of LARGE_BIGINTS) {
        const document = encode({big, n: 0});
        expect(document).toContain(`"${big.toString()}"`);
        expect(decode(document as string).big).toBe(big);
      }
    });

    it(`${name}: a number travels as JSON writes it`, () => {
      for (const n of LARGE_NUMBERS) {
        const document = encode({big: 0n, n});
        expect(document).toContain(JSON.stringify(n));
        expect(decode(document as string).n).toBe(Object.is(n, -0) ? 0 : n);
      }
    });
  }
});

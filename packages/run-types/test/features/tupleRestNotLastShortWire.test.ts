// Without fixedTuples a rest anywhere in a tuple builds and writes its items flat. A fixedTuples build refuses
// it (marker-tuple-rest-not-last), so this file stays out of the fixedTuples suite.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

type Lead = [...string[], number];
type Middle = {scores: [boolean, ...string[], number]};

describe('a rest before other tuple items, short wire', () => {
  const strategies: [
    string,
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (v: any) => string | undefined,
    (s: string) => unknown,
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (v: any) => string | undefined,
    (s: string) => unknown,
  ][] = [
    [
      'clone',
      createJsonEncoderFn<Lead>(undefined, {strategy: 'clone'}),
      createJsonDecoderFn<Lead>(undefined, {strategy: 'clone'}),
      createJsonEncoderFn<Middle>(undefined, {strategy: 'clone'}),
      createJsonDecoderFn<Middle>(undefined, {strategy: 'clone'}),
    ],
    [
      'mutate',
      createJsonEncoderFn<Lead>(undefined, {strategy: 'mutate'}),
      createJsonDecoderFn<Lead>(undefined, {strategy: 'mutate'}),
      createJsonEncoderFn<Middle>(undefined, {strategy: 'mutate'}),
      createJsonDecoderFn<Middle>(undefined, {strategy: 'mutate'}),
    ],
    [
      'compact',
      createJsonEncoderFn<Lead>(undefined, {strategy: 'compact'}),
      createJsonDecoderFn<Lead>(undefined, {strategy: 'compact'}),
      createJsonEncoderFn<Middle>(undefined, {strategy: 'compact'}),
      createJsonDecoderFn<Middle>(undefined, {strategy: 'compact'}),
    ],
  ];

  for (const [strategy, encodeLead, decodeLead, encodeMiddle, decodeMiddle] of strategies) {
    it(`${strategy}: writes the items flat and reads them back`, () => {
      const lead = String(encodeLead(['a', 'b', 1]));
      expect(lead).toBe('["a","b",1]');
      expect(decodeLead(lead)).toStrictEqual(['a', 'b', 1]);
      const middle = String(encodeMiddle({scores: [true, 'a', 2]}));
      // compact writes an object as its values array
      expect(middle).toBe(strategy === 'compact' ? '[[true,"a",2]]' : '{"scores":[true,"a",2]}');
      expect(decodeMiddle(middle)).toStrictEqual({scores: [true, 'a', 2]});
    });
  }
});

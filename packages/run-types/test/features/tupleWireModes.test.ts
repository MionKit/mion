// Both tuple wires, short by default and full length with fixedTuples, read back as the value in every strategy.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import {fixedTuples} from '../support/fixedTuples.ts';

type OptRest = [number, string?, ...Date[]];

const day = new Date('2026-01-02T00:00:00.000Z');
const dayJson = '"2026-01-02T00:00:00.000Z"';

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const strategies: [string, (v: any) => string | undefined, (s: string) => unknown][] = [
  [
    'clone',
    createJsonEncoderFn<OptRest>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<OptRest>(undefined, {strategy: 'clone'}),
  ],
  [
    'mutate',
    createJsonEncoderFn<OptRest>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<OptRest>(undefined, {strategy: 'mutate'}),
  ],
  [
    'compact',
    createJsonEncoderFn<OptRest>(undefined, {strategy: 'compact'}),
    createJsonDecoderFn<OptRest>(undefined, {strategy: 'compact'}),
  ],
];

// [value, short wire, fixedTuples wire, what fixedTuples reads back when not the value]
const cases: [() => unknown, string, string, unknown][] = [
  // the full length wire reads a missing optional back as an `undefined` item
  [() => [1], '[1]', '[1,0,[]]', [1, undefined]],
  [() => [1, 'a'], '[1,"a"]', '[1,"a",[]]', undefined],
  [() => [1, undefined, day], `[1,null,${dayJson}]`, `[1,0,[${dayJson}]]`, undefined],
  [() => [1, 'a', day, day], `[1,"a",${dayJson},${dayJson}]`, `[1,"a",[${dayJson},${dayJson}]]`, undefined],
];

describe('the tuple JSON follows the build mode', () => {
  for (const [strategy, encode, decode] of strategies) {
    it(`${strategy}: encodes the mode's wire and reads it back`, () => {
      for (const [value, short, full, fixedDecoded] of cases) {
        const json = String(encode(value()));
        expect(json).toBe(fixedTuples ? full : short);
        expect(decode(json)).toStrictEqual((fixedTuples && fixedDecoded) || value());
      }
    });
  }
});

// Without fixedTuples a batch `null` placeholder throws here, and the client sends the params in plain wire form.
describe('a null placeholder in a root tuple slot', () => {
  // Loose on purpose: scriptc checks a `[null] as unknown as [bigint]` cast and throws before the encoder runs.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const encode: (v: any) => string | undefined = createJsonEncoderFn<[bigint]>(undefined, {strategy: 'clone'});

  it(fixedTuples ? 'passes through with fixedTuples' : 'throws without fixedTuples', () => {
    const write = () => String(encode([null]));
    if (fixedTuples) expect(write()).toBe('[null]');
    else expect(write).toThrow();
  });
});

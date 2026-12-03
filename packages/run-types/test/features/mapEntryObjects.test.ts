// A static build sends a Map's entries as `{k, v}` objects; every build's JSON decoder reads them beside `[k, v]` pairs.
// The compact strategy has its own positional wire, which a static build never sends.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

interface Holder {
  byId: Map<bigint, Date>;
  flags: Map<string, boolean>;
}

const at = '2024-01-01T00:00:00.000Z';
const expected = {byId: new Map([[7n, new Date(at)]]), flags: new Map([['on', true]])};

describe('Map entries sent as {k, v} objects', () => {
  const decoders = {
    clone: createJsonDecoderFn<Holder>(undefined, {strategy: 'clone'}),
    mutate: createJsonDecoderFn<Holder>(undefined, {strategy: 'mutate'}),
  };
  for (const [strategy, decode] of Object.entries(decoders)) {
    it(`the ${strategy} decoder restores them like the pair form`, () => {
      expect(decode(JSON.stringify({byId: [{k: '7', v: at}], flags: [{k: 'on', v: true}]}))).toEqual(expected);
      expect(decode(JSON.stringify({byId: [['7', at]], flags: [['on', true]]}))).toEqual(expected);
    });
  }

  it('the encoder keeps writing [k, v] pairs', () => {
    const encode = createJsonEncoderFn<Holder>();
    expect(JSON.parse(encode(expected) as string)).toEqual({byId: [['7', at]], flags: [['on', true]]});
  });
});

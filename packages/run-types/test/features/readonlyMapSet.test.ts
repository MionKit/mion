// `ReadonlyMap` and `ReadonlySet` are the Map and Set classes: checked, encoded and decoded like them, in both call
// shapes. They read as a method-only object before, so a member of that type was never checked.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';

interface Holder {
  readonly lookup: ReadonlyMap<string, number>;
  readonly tags: ReadonlySet<bigint>;
}

const sample: Holder = {lookup: new Map([['a', 1]]), tags: new Set([1n])};

describe('ReadonlyMap and ReadonlySet', () => {
  for (const [shape, isHolder] of [
    ['static', createValidateFn<Holder>()],
    ['value', createValidateFn(sample)],
  ] as const) {
    it(`${shape} call shape: checks the entries`, () => {
      expect(isHolder(sample)).toBe(true);
      expect(isHolder({lookup: new Map([['a', 'x']]), tags: new Set([1n])})).toBe(false);
      expect(isHolder({lookup: new Map(), tags: new Set(['x'])})).toBe(false);
      expect(isHolder({lookup: {}, tags: new Set()})).toBe(false);
    });
  }

  it('round trips through JSON', () => {
    const json = createJsonEncoderFn<Holder>()(sample) ?? '';
    const decoded = createJsonDecoderFn<Holder>()(json);
    expect(decoded.lookup).toEqual(new Map([['a', 1]]));
    expect(decoded.tags).toEqual(new Set([1n]));
  });

  it('a readonly Map keeps its own id, apart from Map', () => {
    expect(getRunTypeId<ReadonlyMap<string, number>>()).not.toBe(getRunTypeId<Map<string, number>>());
  });
});

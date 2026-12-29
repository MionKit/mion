// A suite of its own, so its own binary: scriptc can crash on a Record that is read as `unknown`.

import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface Stock {
  counts: Record<string, number>;
  named: {main: string; [key: string]: string};
  rows: {id: number; tags: Record<string, boolean>}[];
}

const stock: Stock = {counts: {a: 1}, named: {main: 'm'}, rows: []};

describe('mock values beside keys the type leaves open', () => {
  const values = {
    counts: () => ({a: 1, b: 2}),
    named: {main: () => 'first'},
    rows: {length: 2, items: {id: () => 7}},
  };

  it('a record is answered whole, a declared field beside open keys by name', () => {
    const isStock = createValidateFn<Stock>();
    for (const mock of [createMockDataFn<Stock>(undefined, {values}), createMockDataFn(stock, {values})]) {
      for (let seed = 1; seed <= 20; seed++) {
        const drawn = mock({mock: {seed}});
        expect(isStock(drawn)).toBe(true);
        expect(Object.keys(drawn.counts).join()).toBe('a,b');
        expect(drawn.named.main).toBe('first');
        expect(drawn.rows.map((row) => row.id).join()).toBe('7,7');
      }
    }
  });
});

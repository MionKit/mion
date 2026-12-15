import {describe, it, expect} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface SymbolKeyed {
  a: string;
  [k: symbol]: Date;
}

describe('mock: a symbol-keyed index signature', () => {
  it('writes its entries under symbol keys', () => {
    const mock = createMockDataFn<SymbolKeyed>();
    const draws = Array.from({length: 50}, () => mock() as SymbolKeyed);
    const symbolValues = draws.flatMap((draw) => Object.getOwnPropertySymbols(draw).map((key) => draw[key]));
    expect(symbolValues.length).toBeGreaterThan(0);
    for (const value of symbolValues) expect(value).toBeInstanceOf(Date);
  });
});

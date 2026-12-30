// A strict native build loads no validator for a mock, so `invalid` has nothing to prove the value wrong with.
import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface StrictInvalidUser {
  name: string;
  age: number;
}

function answer(make: () => unknown): string {
  try {
    const value: unknown = make();
    return typeof value;
  } catch (error) {
    return error instanceof Error ? error.message : 'threw no Error';
  }
}

const REFUSED = /^`invalid: true` needs the type's validator, .+: run it on Node\.$/;

describe('scriptc strict mock with the invalid option', () => {
  it('the binary says why it throws; JavaScript breaks a leaf', () => {
    const user = createMockDataFn<StrictInvalidUser>();
    const either = createMockDataFn<string | number>();
    for (let seed = 1; seed <= 20; seed++) {
      const got = answer(() => user({mock: {seed, invalid: true, invalidLeafProbability: 1}}));
      expect(got === 'object' || REFUSED.test(got)).toBe(true);
      const other = answer(() => either({mock: {seed, invalid: true}}));
      expect(['string', 'number', 'boolean'].includes(other) || REFUSED.test(other)).toBe(true);
    }
  });
});

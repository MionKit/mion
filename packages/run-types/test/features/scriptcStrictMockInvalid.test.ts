// A strict native build loads no validator for a mock, so `invalid` has nothing to prove the value wrong with.
import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {runsNatively} from '../util/runsNatively.ts';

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

const REFUSED = "`invalid: true` needs the type's validator, which a build with `target: 'scriptc'` leaves out: run it on Node.";

describe('scriptc strict mock with the invalid option', () => {
  it('the binary says why it throws; JavaScript breaks a leaf', () => {
    const user = createMockDataFn<StrictInvalidUser>();
    const either = createMockDataFn<string | number>();
    for (let seed = 1; seed <= 20; seed++) {
      const got = answer(() => user({mock: {seed, invalid: true, invalidLeafProbability: 1}}));
      expect(got).toBe(runsNatively() ? REFUSED : 'object');
      const other = answer(() => either({mock: {seed, invalid: true}}));
      expect(runsNatively() ? [REFUSED] : ['string', 'number', 'boolean']).toContain(other);
    }
  });
});

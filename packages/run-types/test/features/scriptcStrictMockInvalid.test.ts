// A strict native build loads no validator for a mock, so `invalid` has nothing to prove the value wrong with.
import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface StrictInvalidUser {
  name: string;
  age: number;
}

/** The mock's kind on Node, its error in a native program: only there a wrong cast throws. */
function answer(make: () => unknown): string {
  let program = 'Node';
  try {
    const one: unknown = 1;
    if ((one as string).length === 1) return 'one is a text';
  } catch {
    program = 'native';
  }
  try {
    const value: unknown = make();
    return `${program}: ${typeof value}`;
  } catch (error) {
    return `${program}: ${error instanceof Error ? error.message : 'threw no Error'}`;
  }
}

const REFUSED =
  "native: `invalid: true` needs the type's validator, which this build did not make: call `createMockDataFn` where the type is " +
  "written, and run it on Node when the target is 'scriptc'.";

describe('scriptc strict mock with the invalid option', () => {
  it('the binary says why it throws; JavaScript breaks a leaf', () => {
    const user = createMockDataFn<StrictInvalidUser>();
    const either = createMockDataFn<string | number>();
    for (let seed = 1; seed <= 20; seed++) {
      const got = answer(() => user({mock: {seed, invalid: true, invalidLeafProbability: 1}}));
      expect([REFUSED, 'Node: object']).toContain(got);
      const other = answer(() => either({mock: {seed, invalid: true}}));
      expect([REFUSED, 'Node: string', 'Node: number', 'Node: boolean']).toContain(other);
    }
  });
});

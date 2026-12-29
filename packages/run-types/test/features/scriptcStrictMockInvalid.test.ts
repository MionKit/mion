// A strict native build loads no validator for a mock, so `invalid` replaces the whole value.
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

describe('scriptc strict mock with the invalid option', () => {
  it('the binary throws, naming the whole value; JavaScript breaks a leaf', () => {
    const user = createMockDataFn<StrictInvalidUser>();
    for (let seed = 1; seed <= 20; seed++) {
      const got = answer(() => user({mock: {seed, invalid: true, invalidLeafProbability: 1}}));
      expect(got).toMatch(/^object$|^expected object at \$, got string$/);
    }
  });

  it('a union that can hold the replaced value does not throw', () => {
    const either = createMockDataFn<string | number>();
    for (let seed = 1; seed <= 20; seed++) {
      const got = answer(() => either({mock: {seed, invalid: true}}));
      expect(['string', 'number', 'boolean']).toContain(got);
    }
  });
});

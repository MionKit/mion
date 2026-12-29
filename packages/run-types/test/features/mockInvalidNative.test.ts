// The `invalid` option where a native build runs too: JavaScript gives the wrong value, a native program throws naming
// its place, because it cannot hold it.
import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface User {
  name: string;
  age: number;
}
type State = 'on' | 'off';

/** What stops an invalid mock from passing for a valid one: the validator, or the program itself. **/
function refusal(isValid: (value: unknown) => boolean, make: () => unknown): string {
  try {
    const value: unknown = make();
    return isValid(value) ? 'accepted' : 'refused';
  } catch (error) {
    return error instanceof Error ? error.message : 'threw no Error';
  }
}

describe('an invalid mock never passes for a valid value', () => {
  it('static: createMockDataFn<T>()', () => {
    const isUser = createValidateFn<User>();
    const user = createMockDataFn<User>();
    const isState = createValidateFn<State>();
    const state = createMockDataFn<State>();
    for (let seed = 1; seed <= 20; seed++) {
      for (const invalidLeafProbability of [0, 1]) {
        const options = {seed, invalid: true, invalidLeafProbability};
        expect(refusal(isUser, () => user({mock: options}))).toMatch(/^refused$|^expected .+ at \$/);
        expect(refusal(isState, () => state({mock: options}))).toMatch(/^refused$|^expected string at \$/);
      }
    }
  });

  it('value: createMockDataFn(value)', () => {
    const sample: User = {name: 'Ada', age: 36};
    const isUser = createValidateFn(sample);
    const user = createMockDataFn(sample);
    for (let seed = 1; seed <= 20; seed++) {
      const options = {seed, invalid: true};
      expect(refusal(isUser, () => user({mock: options}))).toMatch(/^refused$|^expected .+ at \$/);
    }
  });
});

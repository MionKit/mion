// JavaScript gives the wrong value; a native program cannot hold it, so it throws naming its place.
import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface User {
  name: string;
  age: number;
}
type State = 'on' | 'off';

/** The validator refuses the value, or a native program throws before it gets one. **/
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

  it('a type that accepts everything throws', () => {
    const any = createMockDataFn<unknown>();
    const message = refusal(createValidateFn<unknown>(), () => any({mock: {seed: 1, invalid: true}}));
    expect(message).toContain('Cannot make an invalid mock: every value tried is valid for this type');
  });
});

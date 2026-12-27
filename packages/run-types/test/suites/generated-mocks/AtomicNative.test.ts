// The atomic cases without `await`, which the native runner does not wait for: the generated function gives the walker's
// values in a native build too.
import {describe, expect, it} from 'vitest';
import type {MockOptions} from '../../../src/mocking/mockTypes.ts';
import {mockRunType} from '../../../src/mocking/mockType.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {ATOMIC} from './Atomic.ts';

const SEEDS = [1, 2, 3, 4, 5];

/** A value as text, so two symbols of one name count as equal; a throw as its message. */
function textOf(mock: () => unknown): string {
  try {
    const value = mock();
    return `${typeof value} ${String(value)}`;
  } catch (error) {
    return `throws ${(error as Error).message}`;
  }
}

describe('generated mocks: atomic types without await', () => {
  for (const testCase of Object.values(ATOMIC)) {
    it(testCase.title, () => {
      for (const {mock, runType} of [testCase.static(), testCase.value()]) {
        const inRange = (testCase.options ?? []).filter(({enumIndex}) => enumIndex === undefined || enumIndex < 2);
        const bags: Partial<MockOptions>[] = [{}, ...inRange];
        for (const options of bags) {
          for (const seed of SEEDS) {
            const walked = {...defaultMockOptions, ...options, random: new MockRandom(seed)};
            expect(textOf(() => mock({mock: {...options, seed}}))).toBe(textOf(() => mockRunType(runType, {mock: walked}, [])));
          }
        }
      }
    });
  }

  it('an enum index past the end does not end the program', () => {
    // JS reads undefined there; a native build throws.
    expect(textOf(() => ATOMIC.string_enum.static().mock({mock: {enumIndex: 9}}))).toMatch(/^(undefined undefined|throws )/);
  });
});

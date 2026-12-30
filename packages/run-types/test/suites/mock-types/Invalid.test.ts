// Every mock case with the `invalid` option.
import {describe, expect, it} from 'vitest';
import {MOCK_TYPE_CASES} from './index.ts';
import type {MockShape} from '../../util/mockCase.ts';
import {validatorOf} from '../../util/mockCaseAsserts.ts';

const SEEDS = 20;
const LEAF_PROBABILITIES = [0, 0.85, 1];
const ACCEPT_ANYTHING = ['any', 'unknown'];

/** Some cases are there to throw. */
function throwsFor(mock: () => unknown): boolean {
  try {
    mock();
    return false;
  } catch {
    return true;
  }
}

function acceptedMocks({mock, runType}: MockShape): string[] {
  const accepts = validatorOf(runType.id);
  const accepted: string[] = [];
  for (const invalidLeafProbability of LEAF_PROBABILITIES) {
    for (let seed = 1; seed <= SEEDS; seed++) {
      const valid = {seed, maxRandomItemsLength: 5};
      if (throwsFor(() => mock({mock: valid}))) continue;
      const options = {...valid, invalid: true, invalidLeafProbability};
      const value = mock({mock: options});
      if (accepts(value)) accepted.push(JSON.stringify(options));
    }
  }
  return accepted;
}

const tested = Object.entries(MOCK_TYPE_CASES).flatMap(([group, cases]) =>
  Object.values(cases)
    .filter(({slow, title}) => !slow && !ACCEPT_ANYTHING.includes(title))
    .map((testCase) => ({name: `${group}: ${testCase.title}`, testCase}))
);

describe('an invalid mock fails its validator', () => {
  for (const {name, testCase} of tested) {
    it(name, () => {
      expect(acceptedMocks(testCase.static())).toEqual([]);
      expect(acceptedMocks(testCase.value())).toEqual([]);
    });
  }
});

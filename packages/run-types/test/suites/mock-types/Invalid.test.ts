// Every mock case with the `invalid` option.
import {describe, expect, it} from 'vitest';
import {MOCK_TYPE_CASES} from './index.ts';
import type {MockShape} from '../../util/mockCase.ts';
import {validatorOf} from '../../util/mockCaseAsserts.ts';
import {expectNoInvalid} from '../../util/mockSeeds.ts';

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
    .filter(({slow}) => !slow)
    .map((testCase) => ({name: `${group}: ${testCase.title}`, testCase}))
);
const refusing = tested.filter(({testCase}) => !ACCEPT_ANYTHING.includes(testCase.title));
const accepting = tested.filter(({testCase}) => ACCEPT_ANYTHING.includes(testCase.title));

describe('an invalid mock fails its validator', () => {
  for (const {name, testCase} of refusing) {
    it(name, () => {
      expect(acceptedMocks(testCase.static())).toEqual([]);
      expect(acceptedMocks(testCase.value())).toEqual([]);
    });
  }
});

describe('a type that accepts everything has no invalid mock', () => {
  it('both are tested', () => expect(accepting.map(({testCase}) => testCase.title)).toEqual(ACCEPT_ANYTHING));

  for (const {name, testCase} of accepting) {
    it(name, () => {
      expectNoInvalid(testCase.static().mock);
      expectNoInvalid(testCase.value().mock);
    });
  }
});

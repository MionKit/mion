// Every case of the generated mocks with the `invalid` option: the type's own validator refuses the mock.
import {describe, expect, it} from 'vitest';
import {getRTUtils} from '@mionjs/run-types/runtime';
import {getFnHash} from '../../../src/fnHash.ts';
import {GENERATED_MOCKS} from './index.ts';
import type {MockShape} from '../../util/generatedMockCase.ts';

const SEEDS = 20;
const LEAF_PROBABILITIES = [0, 0.85, 1];
/** Types that accept every value. */
const ACCEPT_ANYTHING = ['any', 'unknown'];

/** Types that hold no data, so nothing says what is wrong: their whole value is replaced. */
const NO_VALIDATOR = [
  'ARRAY: symbol[]',
  'ATOMIC: symbol',
  'CLASS_NODE: a Map of functions',
  'CLASS_NODE: a RegExp',
  'CLASS_NODE: a buffer, refused without nonDataTypes',
  'CLASS_NODE: a function',
  'CLASS_NODE: a union of only non-data',
  'CLASS_NODE: a unique symbol, the same each time',
  'CLASS_NODE: an interface that is only a call signature',
  'CLASS_NODE: every buffer, and one that has none',
  'FORMAT_NESTED: a promise of a format',
  'OBJECT_NODE: a call signature with members',
  'OBJECT_NODE: only a symbol',
  'RECORD: a record of symbols',
];

/** None for a type that is never data: its validator throws when it is built. */
function validatorOf(typeId: string): ((value: unknown) => boolean) | undefined {
  try {
    return getRTUtils().getRT(`${getFnHash('validate')}_${typeId}`)?.fn as (value: unknown) => boolean;
  } catch {
    return undefined;
  }
}

/** Some cases are there to throw. */
function throwsFor(mock: () => unknown): boolean {
  try {
    mock();
    return false;
  } catch {
    return true;
  }
}

/** The options whose invalid mock the validator accepts, or 'no validator'. */
function acceptedMocks({mock, runType}: MockShape): string[] | 'no validator' {
  const accepts = validatorOf(runType.id);
  if (!accepts) return 'no validator';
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

// A slow case waits on timers.
const tested = Object.entries(GENERATED_MOCKS).flatMap(([group, cases]) =>
  Object.values(cases)
    .filter(({slow, title}) => !slow && !ACCEPT_ANYTHING.includes(title))
    .map((testCase) => ({name: `${group}: ${testCase.title}`, testCase}))
);

describe('an invalid mock fails its validator', () => {
  for (const {name, testCase} of tested) {
    it(name, () => {
      const expected = NO_VALIDATOR.includes(name) ? 'no validator' : [];
      expect(acceptedMocks(testCase.static())).toEqual(expected);
      expect(acceptedMocks(testCase.value())).toEqual(expected);
    });
  }
});

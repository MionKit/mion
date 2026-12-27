// The one runner of test/suites/generated-mocks: each case in both call shapes, over seeds and option bags.

import {expect} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase, MockShape} from './generatedMockCase.ts';
import {checkSameValues, compareSides} from './sameValues.ts';

const SEEDS = Array.from({length: 50}, (_, i) => i + 1);
/** For lists of thousands of items. */
const UNCAPPED = {seeds: SEEDS.slice(0, 2), calls: 2};
/** For lists in lists in lists. */
const DEEP = {seeds: SEEDS.slice(0, 5), calls: 2};

const ATOMIC_OPTIONS: (keyof MockOptions)[] = [
  'anyValuesList',
  'maxRandomStringLength',
  'minNumber',
  'maxNumber',
  'stringCharSet',
  'symbolName',
  'symbolLength',
  'symbolCharSet',
  'enumIndex',
  'stringLength',
];
const PARENT_KINDS: RunTypeKindName[] = ['array', 'tuple', 'objectLiteral', 'union'];
const PARENT_OPTIONS: (keyof MockOptions)[] = [
  'arrayLength',
  'maxRandomItemsLength',
  'optionalProbability',
  'optionalPropertyProbability',
  'nonDataTypes',
  'unionIndex',
  'tupleOptions',
  'paramsOptions',
];

/** An option present but unset must fall back too. Short lists: only the fallback is asked. */
function unsetOptions(names: (keyof MockOptions)[]): Partial<MockOptions>[] {
  const oneByOne: Partial<MockOptions>[] = names.map((name) => ({maxRandomItemsLength: 5, [name]: undefined}));
  const allUnset = Object.assign({}, ...oneByOne, {maxRandomItemsLength: undefined});
  return [...oneByOne, allUnset, {...allUnset, maxRandomItemsLength: 5}];
}

/** The public function against the walker, for a type with a generated mock or without one. */
export function comparePublicMock({mock, runType}: MockShape, title: string, options: Partial<MockOptions> = {}) {
  const seed = 11;
  return compareSides(
    (_, resolved) => mockRunType(runType, {mock: {...resolved, random: new MockRandom(seed)}}, []),
    () => mock({mock: {...options, seed}}),
    {title, seeds: [seed], calls: 2, options}
  );
}

export async function assertGeneratedMock(testCase: GeneratedMockCase): Promise<void> {
  const {levels = 1} = testCase;
  const hasChildren = PARENT_KINDS.includes(testCase.kind);
  const unset = unsetOptions(hasChildren ? PARENT_OPTIONS : ATOMIC_OPTIONS);
  for (const shape of ['static', 'value'] as const) {
    const {runType, mock} = testCase[shape]();
    const title = `${testCase.title} (${shape})`;
    expect(runType.kind, title).toBe(RunTypeKind[testCase.kind]);
    for (const options of [{}, ...(testCase.options ?? []), ...unset]) {
      // An unset cap draws up to 10000 items, at each level.
      const unsetCap = 'maxRandomItemsLength' in options && options.maxRandomItemsLength === undefined;
      if (unsetCap && levels > 1) continue;
      const {seeds, calls} = unsetCap ? UNCAPPED : levels > 2 ? DEEP : {seeds: SEEDS, calls: 5};
      const report = await checkSameValues(runType, {title, seeds, calls, options});
      expect(report.generated, `${title} has a generated mock`).toBe(true);
      expect(report.difference, `${title} ${Object.keys(options)}`).toBeUndefined();
    }
    // The public function gives the same values too.
    const report = await comparePublicMock({mock, runType}, title);
    expect(report.difference, `${title} through createMockDataFn`).toBeUndefined();
  }
}

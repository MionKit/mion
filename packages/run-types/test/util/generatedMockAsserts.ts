// The one runner of test/suites/generated-mocks: each case in both call shapes, over seeds and option bags.

import {expect} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase} from './generatedMockCase.ts';
import {checkSameValues, compareSides} from './sameValues.ts';

const SEEDS = Array.from({length: 50}, (_, i) => i + 1);
/** For a list of thousands of items. */
const LONG_LIST_SEEDS = SEEDS.slice(0, 5);
const LONG_LIST_CALLS = 2;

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
const LIST_OPTIONS: (keyof MockOptions)[] = [
  'arrayLength',
  'maxRandomItemsLength',
  'optionalProbability',
  'tupleOptions',
  'paramsOptions',
];

/** Every option a mock falls back for, left present but unset: one at a time, then all at once. */
function unsetOptions(names: (keyof MockOptions)[]): Partial<MockOptions>[] {
  const oneByOne: Partial<MockOptions>[] = names.map((name) => ({[name]: undefined}));
  return [...oneByOne, Object.assign({}, ...oneByOne)];
}

export async function assertGeneratedMock(testCase: GeneratedMockCase): Promise<void> {
  const {levels = 1} = testCase;
  const isList = testCase.kind === 'array' || testCase.kind === 'tuple';
  const unset = unsetOptions(isList ? LIST_OPTIONS : ATOMIC_OPTIONS);
  for (const shape of ['static', 'value'] as const) {
    const {runType, mock} = testCase[shape]();
    const title = `${testCase.title} (${shape})`;
    expect(runType.kind, title).toBe(RunTypeKind[testCase.kind]);
    for (const options of [{}, ...(testCase.options ?? []), ...unset]) {
      // An unset cap draws up to 10000 items, at each level.
      const unsetCap = 'maxRandomItemsLength' in options && options.maxRandomItemsLength === undefined;
      if (unsetCap && levels > 1) continue;
      const [seeds, calls] = unsetCap || levels > 2 ? [LONG_LIST_SEEDS, LONG_LIST_CALLS] : [SEEDS, 5];
      const report = await checkSameValues(runType, {title, seeds, calls, options});
      expect(report.generated, `${title} has a generated mock`).toBe(true);
      expect(report.difference, `${title} ${Object.keys(options)}`).toBeUndefined();
    }
    // The public function gives the same values too.
    const seed = 11;
    const report = await compareSides(
      (_, options) => mockRunType(runType, {mock: {...options, random: new MockRandom(seed)}}, []),
      () => mock({mock: {seed}}),
      {title, seeds: [seed], calls: 2}
    );
    expect(report.difference, `${title} through createMockDataFn`).toBeUndefined();
  }
}

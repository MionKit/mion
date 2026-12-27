// The one runner of test/suites/generated-mocks: each case in both call shapes, over seeds and option bags.

import {expect} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase} from '../suites/generated-mocks/types.ts';
import {checkSameValues, compareSides} from './sameValues.ts';

const SEEDS = Array.from({length: 50}, (_, i) => i + 1);

/** Every option a mock falls back for, left present but unset: one at a time, then all at once. */
const UNSET_OPTIONS: Partial<MockOptions>[] = (
  [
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
  ] as const
).map((name) => ({[name]: undefined}));
UNSET_OPTIONS.push(Object.assign({}, ...UNSET_OPTIONS));

export async function assertGeneratedMock(testCase: GeneratedMockCase): Promise<void> {
  for (const shape of ['static', 'value'] as const) {
    const {runType, mock} = testCase[shape]();
    const title = `${testCase.title} (${shape})`;
    expect(runType.kind, title).toBe(RunTypeKind[testCase.kind]);
    for (const options of [{}, ...(testCase.options ?? []), ...UNSET_OPTIONS]) {
      const report = await checkSameValues(runType, {title, seeds: SEEDS, options});
      expect(report.generated, `${title} has a generated mock`).toBe(true);
      expect(report.difference, `${title} ${Object.keys(options)}`).toBeUndefined();
    }
    // The public function gives the same values too.
    const seed = 11;
    const report = await compareSides(
      (_, options) => mockRunType(runType, {mock: {...options, random: new MockRandom(seed)}}, []),
      () => mock({mock: {seed}}),
      {title, seeds: [seed], calls: 2, options: defaultMockOptions}
    );
    expect(report.difference, `${title} through createMockDataFn`).toBeUndefined();
  }
}

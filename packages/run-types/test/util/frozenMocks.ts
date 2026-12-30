// One row per case of test/suites/generated-mocks: what its seeded mocks give, so that no value changes unseen.

import {expect, vi} from 'vitest';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {isImpossible} from '../../src/mocking/childMatch.ts';
import {impossibleError} from '../../src/mocking/mockValues.ts';
import {userMocksOf} from '../../src/mocking/mockRegistry.ts';
import type {GeneratedMockFn, MockOptions} from '../../src/mocking/mockTypes.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {exactText, outcome} from './exactText.ts';
import type {MockSide} from './exactText.ts';
import {unsetOptions} from './generatedMockAsserts.ts';
import type {FrozenRow, GeneratedMockCase, MockShape} from './generatedMockCase.ts';
import {Digest, mockedText, sharedDigest} from './generatedMockNativeAsserts.ts';
import {RecordingRandom} from './sameValues.ts';
import {walkedMock} from './walkedMock.ts';

const SEEDS = Array.from({length: 10}, (_, i) => i + 1);
/** A list with no cap has thousands of items. */
const UNCAPPED_SEEDS = SEEDS.slice(0, 1);
const CALLS = 2;
const FIRST_LENGTH = 60;

/** `call` is one public call with a seed, `side` the function behind it on a random source of its own. */
interface FrozenSide {
  call: (options: Partial<MockOptions>, seed: number) => unknown;
  side: MockSide;
}

function walkerSide({runType}: MockShape): FrozenSide {
  const side: MockSide = (random, mock) => walkedMock(runType, {mock: {...mock, random}});
  return {side, call: (options, seed) => side(new MockRandom(seed), {...defaultMockOptions, ...options})};
}

function generatedSide({mock, runType}: MockShape): FrozenSide {
  const fn = getRTUtils().findRTForType('mk', runType.id)?.fn as GeneratedMockFn | undefined;
  if (!fn) throw new Error(`no generated mock for ${runType.id}`);
  return {
    side: (random, options) => {
      if (isImpossible(runType)) throw impossibleError(runType.kind as number);
      return fn({r: random, o: {...options, random}, d: defaultMockOptions, f: userMocksOf(undefined), itemLevel: 0}, undefined);
    },
    call: (options, seed) => mock({mock: {...options, seed}}),
  };
}

/** The rows of a case by name: the walker's, which each generated function gives too. A second one where the value's union has its
 *  arms in another order: that is another type. */
export async function frozenRows(name: string, testCase: GeneratedMockCase): Promise<Record<string, FrozenRow>> {
  const rows: Record<string, FrozenRow> = {};
  const shapes = {[name]: testCase.static(), [`${name}_value`]: testCase.value()};
  for (const [rowName, shape] of Object.entries(shapes)) {
    const sameType = rowName !== name && shape.runType.id === shapes[name].runType.id;
    const row = sameType ? rows[name] : (rows[rowName] = await rowOf(testCase, walkerSide(shape)));
    expect(await rowOf(testCase, generatedSide(shape)), `${testCase.title}: ${rowName}`).toEqual(row);
  }
  return rows;
}

async function rowOf(testCase: GeneratedMockCase, {call, side}: FrozenSide): Promise<FrozenRow> {
  const shared = sharedDigest(testCase, call);
  const exact = new Digest();
  for (const options of [{}, ...(testCase.options ?? []), ...unsetOptions(testCase.kind)]) {
    const uncapped = 'maxRandomItemsLength' in options && options.maxRandomItemsLength === undefined;
    if (uncapped && ((testCase.levels ?? 1) > 1 || testCase.slow)) continue;
    for (const seed of uncapped ? UNCAPPED_SEEDS : SEEDS) {
      const random = new RecordingRandom(seed);
      for (let i = 0; i < CALLS; i++) {
        const result = outcome(side, random, {...defaultMockOptions, ...options});
        // A mock that fails leaves delayed promises, which still draw.
        await vi.runAllTimersAsync();
        exact.add(`${exactText(await result)} after ${random.log.length}`);
      }
    }
  }
  return [shared, exact.text(), firstText(mockedText(() => call({}, SEEDS[0])))];
}

/** Needs no escape in the table, whatever the value holds. */
function firstText(text: string): string {
  const plain = text.replace(/[^ -~]|['"\\`]/gu, (char) => `<${char.codePointAt(0)?.toString(16)}>`);
  return plain.length > FIRST_LENGTH ? `${plain.slice(0, FIRST_LENGTH)}...` : plain;
}

/** The whole table as `pnpm run format` would leave it. */
export function frozenTable(groups: Record<string, Record<string, FrozenRow>>): string {
  const lines = [
    '// Written by Frozen.test.ts with `vitest -u`, never by hand.',
    '',
    "import type {FrozenRow} from './generatedMockCase.ts';",
    '',
  ];
  lines.push('export const FROZEN_MOCKS: Record<string, Record<string, FrozenRow>> = {');
  for (const [group, rows] of Object.entries(groups)) {
    lines.push(`  ${group}: {`);
    for (const [name, row] of Object.entries(rows)) lines.push(`    ${name}: [${row.map((part) => `'${part}'`).join(', ')}],`);
    lines.push('  },');
  }
  return [...lines, '};', ''].join('\n');
}

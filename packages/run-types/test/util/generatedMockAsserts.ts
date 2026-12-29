// The one runner of test/suites/generated-mocks: each case in both call shapes, over seeds and option bags.

import {inspect} from 'node:util';
import {expect, inject} from 'vitest';
import type {RunType} from '../../src/runtypes/types.ts';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {isImpossible} from '../../src/mocking/childMatch.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase, MockShape} from './generatedMockCase.ts';
import {checkSameValues, compareSides} from './sameValues.ts';
import {valuesOf} from './valuesOf.ts';
import {walkedMock} from './walkedMock.ts';

declare module 'vitest' {
  interface ProvidedContext {
    /** Set by vitest.ts-emit.config.ts. */
    emitsTypes?: true;
  }
}

const SEEDS = Array.from({length: 50}, (_, i) => i + 1);
/** For lists of thousands of items. */
const UNCAPPED = {seeds: SEEDS.slice(0, 2), calls: 2};
/** For lists in lists in lists, and slow cases. */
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
  'regexpList',
  'objectList',
];
const PARENT_KINDS: RunTypeKindName[] = ['array', 'tuple', 'objectLiteral', 'union', 'class', 'promise'];
const PARENT_OPTIONS: (keyof MockOptions)[] = [
  'arrayLength',
  'maxRandomItemsLength',
  'optionalProbability',
  'optionalPropertyProbability',
  'nonDataTypes',
  'unionIndex',
  'tupleOptions',
  'paramsOptions',
  'minDate',
  'maxDate',
  'promiseTimeOut',
  'promiseReject',
];

/** An option present but unset must fall back too. Short lists: only the fallback is asked. */
function unsetOptions(names: (keyof MockOptions)[]): Partial<MockOptions>[] {
  const oneByOne: Partial<MockOptions>[] = names.map((name) => ({maxRandomItemsLength: 5, [name]: undefined}));
  const allUnset = Object.assign({}, ...oneByOne, {maxRandomItemsLength: undefined});
  return [...oneByOne, allUnset, {...allUnset, maxRandomItemsLength: 5}];
}

/** The cap keeps lists in lists short, and every option bag above ran without `values`. */
const VALUES_OPTIONS: Partial<MockOptions>[] = [
  {maxRandomItemsLength: 4},
  {maxRandomItemsLength: 4, optionalProbability: 0},
  {maxRandomItemsLength: 4, nonDataTypes: true},
];

async function assertSameWithValues(runType: RunType, title: string, count: number): Promise<void> {
  // createMockDataFn throws for these before it asks either side.
  if (isImpossible(runType)) return;
  for (let i = 0; i < count; i++) {
    const values = i === 0 ? {} : valuesOf(runType, i);
    const report = await checkSameValues(runType, {
      title,
      seeds: [i + 1, i + 101],
      calls: 3,
      options: VALUES_OPTIONS[i % 3],
      values,
    });
    expect(report.difference, `${title}, values ${i}: ${inspect(values, {depth: 8})}`).toBeUndefined();
  }
}

/** The public function against the walker, with or without a generated mock. */
function comparePublicMock({mock, runType}: MockShape, title: string, options: Partial<MockOptions> = {}) {
  const seed = 11;
  return compareSides(
    (_, resolved) => walkedMock(runType, {mock: {...resolved, random: new MockRandom(seed)}}),
    () => mock({mock: {...options, seed}}),
    {title, seeds: [seed], calls: 2, options}
  );
}

export async function assertGeneratedMock(testCase: GeneratedMockCase): Promise<void> {
  const {levels = 1, slow, jsOnly} = testCase;
  const generated = !(jsOnly && inject('emitsTypes'));
  const hasChildren = PARENT_KINDS.includes(testCase.kind);
  const unset = unsetOptions(hasChildren ? PARENT_OPTIONS : ATOMIC_OPTIONS);
  for (const shape of ['static', 'value'] as const) {
    const {runType, mock} = testCase[shape]();
    const title = `${testCase.title} (${shape})`;
    expect(runType.kind, title).toBe(RunTypeKind[testCase.kind]);
    for (const options of [{}, ...(testCase.options ?? []), ...unset]) {
      // An unset cap draws up to 10000 items, at each level.
      const unsetCap = 'maxRandomItemsLength' in options && options.maxRandomItemsLength === undefined;
      if (unsetCap && (levels > 1 || slow)) continue;
      const {seeds, calls} = unsetCap ? UNCAPPED : levels > 2 || slow ? DEEP : {seeds: SEEDS, calls: 5};
      const report = await checkSameValues(runType, {title, seeds, calls, options});
      expect(report.generated, `${title} has a generated mock`).toBe(generated);
      expect(report.difference, `${title} ${Object.keys(options)}`).toBeUndefined();
    }
    await assertSameWithValues(runType, title, levels > 2 || slow ? 10 : 40);
    // The public function gives the same values too.
    const report = await comparePublicMock({mock, runType}, title);
    expect(report.difference, `${title} through createMockDataFn`).toBeUndefined();
  }
}

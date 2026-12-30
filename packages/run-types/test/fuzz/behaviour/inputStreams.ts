// Every input is a pure function of seed, type, stream and number, so the base and the head process build the same.

import type {RunType} from '../../../src/runtypes/types.ts';
import type {RunTypeMockOptions} from '../../../src/mocking/mockTypes.ts';
import {deepCopyValue, mutateWithExtras} from '../cloning/extrasValue.ts';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {collectPositions, samplePositions} from '../security/positions.ts';
import {pumpStrings} from '../security/stringPumps.ts';
import {bigintSafe, blindAttack, dictionaryAttacks} from '../security/treeMutations.ts';
import {randomJunk} from '../value/fuzzRunner.ts';
import {hideOwnKey} from '../value/hiddenKeyValue.ts';
import {applyMutation, collectMutationTargets} from '../value/invalidValue.ts';
import {plantNonData} from '../value/plantNonData.ts';
import {corruptValue, validValue} from '../value/shapeValue.ts';
import {plantUnknownKey} from '../value/unknownKeyPositions.ts';
import type {CorpusType} from './corpus.ts';
import {tieValue, type Tie} from './tiedValue.ts';

export interface CallOptions {
  seed: number;
  /** The wire was written with `--fixed-tuples`. **/
  fixedTuples: boolean;
}

/** A type whose mock or RunType could not be built keeps the streams that need neither. **/
export interface Subject extends CallOptions, Pick<CorpusType, 'id' | 'gen'> {
  runType?: RunType;
  mock?: (options: RunTypeMockOptions) => unknown;
}

/** The type offers nothing for this stream (no key to hide, no two places of one type). **/
export const NO_VALUE = Symbol('no value');

export interface ValueStream {
  name: string;
  count: number;
  build: (index: number) => unknown;
}

interface TextStream {
  name: string;
  texts: readonly string[];
}

/** Longer lists and deeper nesting cost time and reach no new code. **/
const SMALL = {maxRandomItemsLength: 4, maxRandomStringLength: 24, maxMockRecursion: 3} satisfies RunTypeMockOptions['mock'];
const MAX_INVALID = 6;
const MAX_POSITIONS = 5;
const BLIND_ATTACKS = 8;
/** A few attacks are a huge text on purpose: they test speed, which this check does not compare. **/
const MAX_ATTACK_TEXT = 8192;

const orNoValue = (value: unknown): unknown => (value === null ? NO_VALUE : value);

type MockKind = 'mock' | 'mockData' | 'mockFull';
const MOCK_OPTIONS: Readonly<Record<MockKind, RunTypeMockOptions['mock']>> = {
  mock: {optionalProbability: 0.5},
  mockData: {},
  mockFull: {optionalProbability: 1},
};

export function valueStreams(subject: Subject): ValueStream[] {
  const {id, seed, gen, runType, mock} = subject;
  // A copy: the mock hands out the objects of one shared list for `any`, and a call may change them.
  const drawn = (kind: MockKind, index: number): unknown =>
    deepCopyValue(mock!({mock: {...SMALL, ...MOCK_OPTIONS[kind], seed: mixSeed(seed, `${id}/${kind}`, index)}}));
  const mocked = (kind: MockKind, index: number): unknown => {
    const {optionalProbability} = MOCK_OPTIONS[kind] ?? {};
    return runType && kind !== 'mockData'
      ? plantNonData(runType, () => drawn(kind, index), optionalProbability)
      : drawn(kind, index);
  };
  const stream = (name: string, count: number, build: (index: number) => unknown): ValueStream => ({
    name,
    count,
    build: (index) => withSeededRandom(mixSeed(seed, `${id}/${name}`, index), () => build(index)),
  });
  const mocks = (name: MockKind, count: number): ValueStream => stream(name, count, (index) => mocked(name, index));
  const tied = (tie: Tie, count: number): ValueStream =>
    stream(tie, count, (index) => orNoValue(tieValue(runType!, mocked('mockFull', index), tie, Math.random)));

  const streams = [stream('junk', 3, () => randomJunk(0))];
  if (gen) {
    streams.push(
      stream('model', 2, () => validValue(gen)),
      stream('corrupt', 2, () => corruptValue(gen, validValue(gen))?.value ?? NO_VALUE)
    );
  }
  if (mock) streams.push(mocks('mock', 3), mocks('mockData', 2), mocks('mockFull', 2));
  if (mock)
    streams.push(stream('hidden', 4, (index) => orNoValue(hideOwnKey(mocked('mock', index), Math.random)?.value ?? null)));
  if (mock && runType) {
    streams.push(
      stream('invalid', MAX_INVALID, (index) => {
        const value = mocked('mockFull', 0);
        const targets = collectMutationTargets(runType, value);
        const step = Math.max(1, targets.length / MAX_INVALID);
        const target = targets[Math.floor(index * step)];
        return target ? applyMutation(value, target.path, target.value) : NO_VALUE;
      }),
      stream('extras', 2, (index) => mutateWithExtras(runType, mocked('mock', index), Math.random)?.value ?? NO_VALUE),
      stream('planted', 3, (index) => plantUnknownKey(runType, mocked('mockFull', index), Math.random)?.value ?? NO_VALUE),
      tied('shared', 2),
      tied('cycle', 1)
    );
  }
  return streams;
}

const FIXED_TEXTS: readonly string[] = [
  '',
  '{',
  'nul',
  'null',
  'true',
  '1',
  '-0',
  '"x"',
  '[]',
  '{}',
  '[null]',
  '[0,{}]',
  '[-1,{}]',
  '[99,1]',
  '{"__proto__":{"a":1},"constructor":1}',
];

/** `wire` is the text the type's own encoder wrote: the attacks land on its places. **/
export function textStreams(subject: Subject, values: readonly unknown[], wire: string | undefined): TextStream[] {
  const {id, seed, gen, fixedTuples} = subject;
  const streams: TextStream[] = [
    {name: 'json', texts: values.map((value) => JSON.stringify(value, bigintSafe)).filter((text) => text !== undefined)},
    {name: 'text', texts: wire === undefined ? FIXED_TEXTS : [...FIXED_TEXTS, wire.slice(0, -1), `${wire} `, `${wire},`]},
  ];
  if (gen && wire !== undefined) {
    const tree = JSON.parse(wire) as unknown;
    streams.push({
      name: 'hostile',
      texts: withSeededRandom(mixSeed(seed, `${id}/hostile`, 0), () => {
        const positions = collectPositions(gen, tree, fixedTuples);
        const listed = samplePositions(positions, MAX_POSITIONS, Math.random).flatMap((position) =>
          dictionaryAttacks(tree, position, Math.random)
        );
        const blind = Array.from({length: BLIND_ATTACKS}, (_, index) => blindAttack(tree, positions, index));
        return [...listed, ...blind].flatMap((attack) => (attack && attack.text.length <= MAX_ATTACK_TEXT ? [attack.text] : []));
      }),
    });
  }
  return streams;
}

/** Long and odd strings, for a type that is one string format. **/
export function pumpStream({id, seed, gen}: Subject): ValueStream | null {
  if (gen?.root.kind !== 'format') return null;
  const pumps = withSeededRandom(mixSeed(seed, `${id}/pump`, 0), () => pumpStrings(Math.random, [String(validValue(gen))]));
  return {name: 'pump', count: pumps.length, build: (index) => pumps[index].input};
}

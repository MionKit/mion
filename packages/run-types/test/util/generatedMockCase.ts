import type {RunType} from '@mionjs/run-types';
import {getRTUtils} from '@mionjs/run-types/runtime';
import type {MockOptions, MockTypeFn} from '@mionjs/run-types/mocking';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';

/** `createMockDataFn` brings the generated function, `getRunType` the node the walker reads. */
export interface MockShape {
  mock: (options?: Parameters<MockTypeFn>[0]) => unknown;
  runType: RunType<unknown>;
}

export const MEMBERS: Partial<MockOptions>[] = [
  {optionalProbability: 0},
  {optionalProbability: 1},
  {optionalPropertyProbability: {a: 0, b: 1, nick: 1, secret: 0, unknown: 1}},
  {optionalProbability: 0, optionalPropertyProbability: {unknown: 1}},
];
export const LISTS: Partial<MockOptions>[] = [
  {maxRandomItemsLength: 0},
  {maxRandomItemsLength: 3},
  {arrayLength: 2, maxRandomItemsLength: 4},
];
export const NON_DATA: Partial<MockOptions>[] = [{nonDataTypes: true}, {nonDataTypes: true, optionalProbability: 1}];

/** Not `getRunType`: with a record there, a native build crashes on any record held as `unknown`. */
export function runTypeOf(id: string): RunType<unknown> {
  const runType = getRTUtils().getRunType(id);
  if (!runType) throw new Error(`no RunType for ${id}`);
  return runType;
}

export interface GeneratedMockCase {
  title: string;
  kind: RunTypeKindName;
  /** `createMockDataFn<T>()`. */
  static: () => MockShape;
  /** `createMockDataFn(value)`. */
  value: () => MockShape;
  /** How many lists sit in each other, when more than one. */
  levels?: number;
  /** It waits on a timer, or draws until a key is new: fewer seeds, and no unset cap. */
  slow?: true;
  /** TypeScript output leaves it to the walker: a native program could not take the generated value. */
  jsOnly?: true;
  /** Compared too, after the defaults. */
  options?: Partial<MockOptions>[];
}

/** What a native program gives too, what only Node can show (key order, `-0`, promises, draws), and the first value. */
export type FrozenRow = [shared: string, exact: string, first: string];

import type {RunType} from '@mionjs/run-types';
import {getRTUtils} from '@mionjs/run-types/runtime';
import type {MockOptions, MockTypeFn} from '@mionjs/run-types/mocking';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';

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
  /** It waits on a timer, or draws until a key is new: fewer seeds. */
  slow?: true;
  /** Some of its mocks throw, or hold a promise that rejects. */
  throws?: true;
  /** Why the validator refuses some values of this mock. */
  refused?: string;
  /** Mocked too, after the defaults. */
  options?: Partial<MockOptions>[];
}

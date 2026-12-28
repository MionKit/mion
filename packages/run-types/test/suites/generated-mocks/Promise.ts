import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {LISTS, MEMBERS, runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const promise = Promise.resolve('x') as Promise<string>;
const lists = [] as Promise<number[][]>[];
const member = {p: Promise.resolve(1), s: 'x'} as {p: Promise<number>; s: string};
const nothing = Promise.resolve() as Promise<void>;
const optional = {s: 'x'} as {p?: Promise<Date>; s: string};
const ofUnion = Promise.resolve(null) as Promise<string | null>;

export const PROMISES: Partial<MockOptions>[] = [
  {promiseTimeOut: 0},
  {promiseTimeOut: 2},
  {promiseReject: new Error('no')},
  {promiseReject: 'no', promiseTimeOut: 0},
  {promiseReject: 0},
];

export const PROMISE: Record<string, GeneratedMockCase> = {
  promise: {
    title: 'a Promise',
    kind: 'promise',
    slow: true,
    static: () => ({mock: createMockDataFn<Promise<string>>(), runType: runTypeOf(getRunTypeId<Promise<string>>())}),
    value: () => ({mock: createMockDataFn(promise), runType: runTypeOf(getRunTypeId(promise))}),
    options: PROMISES,
  },
  of_lists: {
    title: 'a list of Promises of lists',
    kind: 'array',
    slow: true,
    static: () => ({mock: createMockDataFn<Promise<number[][]>[]>(), runType: runTypeOf(getRunTypeId<Promise<number[][]>[]>())}),
    value: () => ({mock: createMockDataFn(lists), runType: runTypeOf(getRunTypeId(lists))}),
    levels: 4,
    options: [...PROMISES, ...LISTS],
  },
  member: {
    title: 'a Promise next to a member',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({
      mock: createMockDataFn<{p: Promise<number>; s: string}>(),
      runType: runTypeOf(getRunTypeId<{p: Promise<number>; s: string}>()),
    }),
    value: () => ({mock: createMockDataFn(member), runType: runTypeOf(getRunTypeId(member))}),
    options: PROMISES,
  },
  of_void: {
    title: 'a Promise of nothing',
    kind: 'promise',
    slow: true,
    static: () => ({mock: createMockDataFn<Promise<void>>(), runType: runTypeOf(getRunTypeId<Promise<void>>())}),
    value: () => ({mock: createMockDataFn(nothing), runType: runTypeOf(getRunTypeId(nothing))}),
    options: PROMISES,
  },
  optional: {
    title: 'an optional Promise of a Date',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({
      mock: createMockDataFn<{p?: Promise<Date>; s: string}>(),
      runType: runTypeOf(getRunTypeId<{p?: Promise<Date>; s: string}>()),
    }),
    value: () => ({mock: createMockDataFn(optional), runType: runTypeOf(getRunTypeId(optional))}),
    options: [...PROMISES, ...MEMBERS],
  },
  of_union: {
    title: 'a Promise of a union',
    kind: 'promise',
    slow: true,
    static: () => ({
      mock: createMockDataFn<Promise<string | null>>(),
      runType: runTypeOf(getRunTypeId<Promise<string | null>>()),
    }),
    value: () => ({mock: createMockDataFn(ofUnion), runType: runTypeOf(getRunTypeId(ofUnion))}),
    options: [...PROMISES, {unionIndex: 1, promiseTimeOut: 0}],
  },
};

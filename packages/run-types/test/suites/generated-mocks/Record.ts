import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Lists = {[k: string]: number[]};

const lists: Partial<MockOptions>[] = [
  {maxRandomItemsLength: 0},
  {maxRandomItemsLength: 3},
  {arrayLength: 2, maxRandomItemsLength: 4},
];

export const RECORD: Record<string, GeneratedMockCase> = {
  string_keys: {
    title: 'string keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: string]: string}>(), runType: runTypeOf(getRunTypeId<{[k: string]: string}>())}),
    value: () => {
      const value = {a: 'x'} as {[k: string]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  number_keys: {
    title: 'number keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: number]: string}>(), runType: runTypeOf(getRunTypeId<{[k: number]: string}>())}),
    value: () => {
      const value = {1: 'x'} as {[k: number]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  readonly_keys: {
    title: 'a readonly index',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{readonly [k: string]: string}>(),
      runType: runTypeOf(getRunTypeId<{readonly [k: string]: string}>()),
    }),
    value: () => {
      const value = {a: 'x'} as {readonly [k: string]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  same_value: {
    title: 'an index next to a member of the same type',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: number; [k: string]: number}>(),
      runType: runTypeOf(getRunTypeId<{a: number; [k: string]: number}>()),
    }),
    value: () => {
      const value = {a: 1} as {a: number; [k: string]: number};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  literal_key: {
    title: 'a member keeps its value under an index key',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{key0: 'lit'; [k: string]: string}>(),
      runType: runTypeOf(getRunTypeId<{key0: 'lit'; [k: string]: string}>()),
    }),
    value: () => {
      const value = {key0: 'lit'} as {key0: 'lit'; [k: string]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  // scriptc lists the numbers after `n`, Node before it: the native check compares them sorted.
  number_after_name: {
    title: 'number keys next to a named member',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: string; [k: number]: string}>(),
      runType: runTypeOf(getRunTypeId<{n: string; [k: number]: string}>()),
    }),
    value: () => {
      const value = {n: 'x'} as {n: string; [k: number]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  literal_number: {
    title: 'a numbered member keeps its value',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{0: 'x'; [k: number]: string}>(),
      runType: runTypeOf(getRunTypeId<{0: 'x'; [k: number]: string}>()),
    }),
    value: () => {
      const value = {0: 'x'} as {0: 'x'; [k: number]: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  absent_key: {
    title: 'an absent member keeps its key',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{key0?: string; [k: string]: any}>(),
      runType: runTypeOf(getRunTypeId<{key0?: string; [k: string]: any}>()),
    }),
    value: () => {
      const value = {} as {key0?: string; [k: string]: any};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  record_of_records: {
    title: 'a record of records',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, Record<string, string>>>(),
      runType: runTypeOf(getRunTypeId<Record<string, Record<string, string>>>()),
    }),
    value: () => {
      const value = {a: {a: 'x'}} as Record<string, Record<string, string>>;
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
    levels: 2,
  },
  array_of_records: {
    title: 'an array of records',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<Record<string, string>[]>(),
      runType: runTypeOf(getRunTypeId<Record<string, string>[]>()),
    }),
    value: () => {
      const value = [{a: 'x'}] as Record<string, string>[];
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
    levels: 2,
  },
  record_of_arrays: {
    title: 'a record of arrays',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, string[]>>(),
      runType: runTypeOf(getRunTypeId<Record<string, string[]>>()),
    }),
    value: () => {
      const value = {a: ['x']} as Record<string, string[]>;
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
    levels: 2,
  },
  record_of_objects: {
    title: 'a record of objects',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, {a?: string}>>(),
      runType: runTypeOf(getRunTypeId<Record<string, {a?: string}>>()),
    }),
    value: () => {
      const value = {a: {}} as Record<string, {a?: string}>;
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  named_two_levels: {
    title: 'a named record at two levels',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: Lists; r: Record<string, Lists>}>(),
      runType: runTypeOf(getRunTypeId<{n: Lists; r: Record<string, Lists>}>()),
    }),
    value: () => {
      const value = {n: {a: [1]}, r: {a: {a: [1]}}} as {n: Lists; r: Record<string, Lists>};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
    levels: 3,
  },
  record_of_symbols: {
    title: 'a record of symbols',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, symbol>>(),
      runType: runTypeOf(getRunTypeId<Record<string, symbol>>()),
    }),
    value: () => {
      const value = {a: Symbol('s')} as Record<string, symbol>;
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
  record_of_never: {
    title: 'a record of never',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; r: Record<string, never>; b: string}>(),
      runType: runTypeOf(getRunTypeId<{a: string; r: Record<string, never>; b: string}>()),
    }),
    value: () => {
      const value = {a: 'x', r: {}, b: 'x'} as {a: string; r: Record<string, never>; b: string};
      return {mock: createMockDataFn(value), runType: runTypeOf(getRunTypeId(value))};
    },
    options: lists,
  },
};

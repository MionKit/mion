import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {LISTS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

interface Hidden {
  a: string;
  /** @nonEnumerable */
  s?: number;
}
type Lists = {[k: string]: number[]};

const stringKeys = {a: 'x'} as {[k: string]: string};
const numberKeys = {1: 'x'} as {[k: number]: string};
const readonlyKeys = {a: 'x'} as {readonly [k: string]: string};
const sameValue = {a: 1} as {a: number; [k: string]: number};
const literalKey = {key0: 'lit'} as {key0: 'lit'; [k: string]: string};
const numberAfterName = {n: 'x'} as {n: string; [k: number]: string};
const literalNumber = {0: 'x'} as {0: 'x'; [k: number]: string};
const absentKey = {} as {key0?: string; [k: string]: any};
const recordOfRecords = {a: {a: 'x'}} as Record<string, Record<string, string>>;
const arrayOfRecords = [{a: 'x'}] as Record<string, string>[];
const recordOfArrays = {a: ['x']} as Record<string, string[]>;
const recordOfObjects = {a: {}} as Record<string, {a?: string}>;
const namedTwoLevels = {n: {a: [1]}, r: {a: {a: [1]}}} as {n: Lists; r: Record<string, Lists>};
const recordOfNever = {a: 'x', r: {}, b: 'x'} as {a: string; r: Record<string, never>; b: string};
const recordOfHidden = {a: {a: 'x'}} as Record<string, Hidden>;

export const RECORD: Record<string, MockCase> = {
  string_keys: {
    title: 'string keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: string]: string}>(), runType: getRunType<{[k: string]: string}>()}),
    value: () => ({mock: createMockDataFn(stringKeys), runType: getRunType(stringKeys)}),
    options: LISTS,
  },
  number_keys: {
    title: 'number keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: number]: string}>(), runType: getRunType<{[k: number]: string}>()}),
    value: () => ({mock: createMockDataFn(numberKeys), runType: getRunType(numberKeys)}),
    options: LISTS,
  },
  readonly_keys: {
    title: 'a readonly index',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{readonly [k: string]: string}>(),
      runType: getRunType<{readonly [k: string]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(readonlyKeys), runType: getRunType(readonlyKeys)}),
    options: LISTS,
  },
  same_value: {
    title: 'an index next to a member of the same type',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: number; [k: string]: number}>(),
      runType: getRunType<{a: number; [k: string]: number}>(),
    }),
    value: () => ({mock: createMockDataFn(sameValue), runType: getRunType(sameValue)}),
    options: LISTS,
  },
  literal_key: {
    title: 'a member keeps its value under an index key',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{key0: 'lit'; [k: string]: string}>(),
      runType: getRunType<{key0: 'lit'; [k: string]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(literalKey), runType: getRunType(literalKey)}),
    options: LISTS,
  },
  // scriptc lists the numbers after `n`, Node before it: the native check compares them sorted.
  number_after_name: {
    title: 'number keys next to a named member',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: string; [k: number]: string}>(),
      runType: getRunType<{n: string; [k: number]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(numberAfterName), runType: getRunType(numberAfterName)}),
    options: LISTS,
  },
  literal_number: {
    title: 'a numbered member keeps its value',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{0: 'x'; [k: number]: string}>(),
      runType: getRunType<{0: 'x'; [k: number]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(literalNumber), runType: getRunType(literalNumber)}),
    options: LISTS,
  },
  absent_key: {
    title: 'an absent member keeps its key',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{key0?: string; [k: string]: any}>(),
      runType: getRunType<{key0?: string; [k: string]: any}>(),
    }),
    value: () => ({mock: createMockDataFn(absentKey), runType: getRunType(absentKey)}),
    options: LISTS,
  },
  record_of_records: {
    title: 'a record of records',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, Record<string, string>>>(),
      runType: getRunType<Record<string, Record<string, string>>>(),
    }),
    value: () => ({mock: createMockDataFn(recordOfRecords), runType: getRunType(recordOfRecords)}),
    options: LISTS,
  },
  array_of_records: {
    title: 'an array of records',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<Record<string, string>[]>(),
      runType: getRunType<Record<string, string>[]>(),
    }),
    value: () => ({mock: createMockDataFn(arrayOfRecords), runType: getRunType(arrayOfRecords)}),
    options: LISTS,
  },
  record_of_arrays: {
    title: 'a record of arrays',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, string[]>>(),
      runType: getRunType<Record<string, string[]>>(),
    }),
    value: () => ({mock: createMockDataFn(recordOfArrays), runType: getRunType(recordOfArrays)}),
    options: LISTS,
  },
  record_of_objects: {
    title: 'a record of objects',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, {a?: string}>>(),
      runType: getRunType<Record<string, {a?: string}>>(),
    }),
    value: () => ({mock: createMockDataFn(recordOfObjects), runType: getRunType(recordOfObjects)}),
    options: LISTS,
  },
  named_two_levels: {
    title: 'a named record at two levels',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: Lists; r: Record<string, Lists>}>(),
      runType: getRunType<{n: Lists; r: Record<string, Lists>}>(),
    }),
    value: () => ({mock: createMockDataFn(namedTwoLevels), runType: getRunType(namedTwoLevels)}),
    options: LISTS,
  },
  record_of_never: {
    title: 'a record of never',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; r: Record<string, never>; b: string}>(),
      runType: getRunType<{a: string; r: Record<string, never>; b: string}>(),
    }),
    value: () => ({mock: createMockDataFn(recordOfNever), runType: getRunType(recordOfNever)}),
    options: LISTS,
  },
  record_of_hidden: {
    title: 'a record of objects with a non-enumerable member',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<Record<string, Hidden>>(),
      runType: getRunType<Record<string, Hidden>>(),
    }),
    value: () => ({mock: createMockDataFn(recordOfHidden), runType: getRunType(recordOfHidden)}),
    options: LISTS,
  },
};

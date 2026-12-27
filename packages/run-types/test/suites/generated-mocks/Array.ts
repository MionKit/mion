import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

enum Letter {
  A = 'a',
  B = 'b',
}
type Row = boolean[];

const strings = ['x'] as string[];
const numbers = [1] as number[];
const bigints = [1n] as bigint[];
const booleans = [true] as boolean[];
const symbols = [Symbol('x')] as symbol[];
const anys = ['x'] as any[];
const unknowns = ['x'] as unknown[];
const nulls = [null] as null[];
const undefineds = [undefined] as undefined[];
const letters = [Letter.A] as Letter[];
const literals = ['on'] as 'on'[];
const templates = ['v1'] as `v${number}`[];
const readonlys = ['x'] as readonly string[];
const nested2 = [[1]] as number[][];
const nested3 = [[[true]]] as readonly (readonly boolean[])[][];
const nested5 = [[[[[true]]]]] as boolean[][][][][];
const rows = [[true]] as Row[];
const rowsAtTwoLevels = [[[true]], [true]] as [Row[], Row];
const nevers = [] as never[];
const neverTuples = [] as [never][];
const neverObjects = [] as {a: never}[];

const lengths: Partial<MockOptions>[] = [
  {arrayLength: 0},
  {arrayLength: 2},
  {maxRandomItemsLength: 0},
  {maxRandomItemsLength: 3},
  {arrayLength: 1, maxRandomItemsLength: 7},
  // No loop here, so the recursion limit changes nothing.
  {maxMockRecursion: 0},
  {maxMockRecursion: 1},
];

export const ARRAY: Record<string, GeneratedMockCase> = {
  string_array: {
    title: 'string[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<string[]>(), runType: getRunType<string[]>()}),
    value: () => ({mock: createMockDataFn(strings), runType: getRunType(strings)}),
    options: [...lengths, {stringLength: 2, arrayLength: 3}],
  },
  number_array: {
    title: 'number[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<number[]>(), runType: getRunType<number[]>()}),
    value: () => ({mock: createMockDataFn(numbers), runType: getRunType(numbers)}),
    options: [
      {minNumber: -3, maxNumber: 3},
      {minNumber: 20000, arrayLength: 1},
    ],
  },
  bigint_array: {
    title: 'bigint[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<bigint[]>(), runType: getRunType<bigint[]>()}),
    value: () => ({mock: createMockDataFn(bigints), runType: getRunType(bigints)}),
  },
  boolean_array: {
    title: 'boolean[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<boolean[]>(), runType: getRunType<boolean[]>()}),
    value: () => ({mock: createMockDataFn(booleans), runType: getRunType(booleans)}),
  },
  symbol_array: {
    title: 'symbol[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<symbol[]>(), runType: getRunType<symbol[]>()}),
    value: () => ({mock: createMockDataFn(symbols), runType: getRunType(symbols)}),
  },
  any_array: {
    title: 'any[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<any[]>(), runType: getRunType<any[]>()}),
    value: () => ({mock: createMockDataFn(anys), runType: getRunType(anys)}),
    options: [{anyValuesList: ['only']}],
  },
  unknown_array: {
    title: 'unknown[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<unknown[]>(), runType: getRunType<unknown[]>()}),
    value: () => ({mock: createMockDataFn(unknowns), runType: getRunType(unknowns)}),
  },
  null_array: {
    title: 'null[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<null[]>(), runType: getRunType<null[]>()}),
    value: () => ({mock: createMockDataFn(nulls), runType: getRunType(nulls)}),
  },
  undefined_array: {
    title: 'undefined[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<undefined[]>(), runType: getRunType<undefined[]>()}),
    value: () => ({mock: createMockDataFn(undefineds), runType: getRunType(undefineds)}),
  },
  enum_array: {
    title: 'an array of an enum',
    kind: 'array',
    static: () => ({mock: createMockDataFn<Letter[]>(), runType: getRunType<Letter[]>()}),
    value: () => ({mock: createMockDataFn(letters), runType: getRunType(letters)}),
    options: [{enumIndex: 1}],
  },
  literal_array: {
    title: 'an array of a literal',
    kind: 'array',
    static: () => ({mock: createMockDataFn<'on'[]>(), runType: getRunType<'on'[]>()}),
    value: () => ({mock: createMockDataFn(literals), runType: getRunType(literals)}),
  },
  template_array: {
    title: 'an array of a template literal',
    kind: 'array',
    static: () => ({mock: createMockDataFn<`v${number}`[]>(), runType: getRunType<`v${number}`[]>()}),
    value: () => ({mock: createMockDataFn(templates), runType: getRunType(templates)}),
  },
  readonly_array: {
    title: 'readonly string[]',
    kind: 'array',
    static: () => ({mock: createMockDataFn<readonly string[]>(), runType: getRunType<readonly string[]>()}),
    value: () => ({mock: createMockDataFn(readonlys), runType: getRunType(readonlys)}),
  },
  two_levels: {
    title: 'number[][]',
    kind: 'array',
    levels: 2,
    static: () => ({mock: createMockDataFn<number[][]>(), runType: getRunType<number[][]>()}),
    value: () => ({mock: createMockDataFn(nested2), runType: getRunType(nested2)}),
    options: lengths,
  },
  three_levels_readonly: {
    title: 'three levels, some readonly',
    kind: 'array',
    levels: 3,
    static: () => ({
      mock: createMockDataFn<readonly (readonly boolean[])[][]>(),
      runType: getRunType<readonly (readonly boolean[])[][]>(),
    }),
    value: () => ({mock: createMockDataFn(nested3), runType: getRunType(nested3)}),
  },
  five_levels: {
    title: 'five levels',
    kind: 'array',
    levels: 5,
    static: () => ({mock: createMockDataFn<boolean[][][][][]>(), runType: getRunType<boolean[][][][][]>()}),
    value: () => ({mock: createMockDataFn(nested5), runType: getRunType(nested5)}),
    options: lengths,
  },
  named_items: {
    title: 'an array of a named array',
    kind: 'array',
    levels: 2,
    static: () => ({mock: createMockDataFn<Row[]>(), runType: getRunType<Row[]>()}),
    value: () => ({mock: createMockDataFn(rows), runType: getRunType(rows)}),
    options: lengths,
  },
  named_at_two_levels: {
    title: 'one named array at two levels',
    kind: 'tuple',
    levels: 2,
    static: () => ({mock: createMockDataFn<[Row[], Row]>(), runType: getRunType<[Row[], Row]>()}),
    value: () => ({mock: createMockDataFn(rowsAtTwoLevels), runType: getRunType(rowsAtTwoLevels)}),
    options: lengths,
  },
  never_array: {
    title: 'never[] is always empty',
    kind: 'array',
    static: () => ({mock: createMockDataFn<never[]>(), runType: getRunType<never[]>()}),
    value: () => ({mock: createMockDataFn(nevers), runType: getRunType(nevers)}),
    options: lengths,
  },
  never_tuple_array: {
    title: '[never][] is always empty',
    kind: 'array',
    static: () => ({mock: createMockDataFn<[never][]>(), runType: getRunType<[never][]>()}),
    value: () => ({mock: createMockDataFn(neverTuples), runType: getRunType(neverTuples)}),
    options: lengths,
  },
  never_object_array: {
    title: '{a: never}[] is always empty',
    kind: 'array',
    static: () => ({mock: createMockDataFn<{a: never}[]>(), runType: getRunType<{a: never}[]>()}),
    value: () => ({mock: createMockDataFn(neverObjects), runType: getRunType(neverObjects)}),
    options: lengths,
  },
};

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Row = boolean[];
type Args = Parameters<(name: string, size?: number, ...flags: boolean[]) => void>;

const fixed = ['x', 1, true] as [string, number, boolean];
const optional = [1, 'x'] as [number, string?];
const optionals = [true, 1, 'x'] as [boolean?, number?, string?];
const rest = [1] as [number, ...string[]];
const optionalAndRest = [1, 'x'] as [number, string?, ...boolean[]];
const restFirst = [1] as [...string[], number];
const restMiddle = [true, 1] as [boolean, ...string[], number];
const labelled = [1, 'x'] as [size: number, name?: string, ...flags: boolean[]];
const empty = [] as [];
const readonlyFixed = ['x', ['y']] as readonly [string, readonly string[]];
const readonlyRest = [1] as readonly [number, ...string[]];
const inArray = [[1, 'x']] as [number, string?][];
const withLists = [[1], [[true], true]] as [number[], ...[Row, boolean?][]];
const args = ['x', 1] as Args;
const lateArray = [[['x', [1]]]] as [string, number[]?][][];
const neverRest = [1] as [number, ...never[]];
const neverOptional = [1, undefined, true] as [number, [never]?, boolean?];
const neverRequired = [1, 1] as unknown as [number, never];

const five: MockOptions = {...defaultMockOptions, minNumber: 5, maxNumber: 5};
const short: MockOptions = {...defaultMockOptions, stringLength: 1, maxRandomItemsLength: 2, optionalProbability: 1};
const absent: MockOptions = {...defaultMockOptions, optionalProbability: 0};
const nested: MockOptions = {...defaultMockOptions, tupleOptions: [short, five], arrayLength: 2};
const unbounded: MockOptions = {...defaultMockOptions, maxMockRecursion: 0};

const slots: Partial<MockOptions>[] = [
  {optionalProbability: 0},
  {optionalProbability: 0.5},
  {optionalProbability: 1},
  {maxRandomItemsLength: 0},
  {maxRandomItemsLength: 3},
  // A rest reads no `arrayLength`.
  {arrayLength: 1, maxRandomItemsLength: 6},
  {maxMockRecursion: 0},
  {maxMockRecursion: 1},
];

const bags: Partial<MockOptions>[] = [
  {tupleOptions: [five]},
  {tupleOptions: [five, short, five]},
  {tupleOptions: [short, absent]},
  {paramsOptions: [five, short, absent]},
  {tupleOptions: [short], paramsOptions: [five, five, five]},
  {tupleOptions: [nested, nested, nested]},
  {tupleOptions: [unbounded, unbounded, unbounded], maxMockRecursion: 1},
];

export const TUPLE: Record<string, GeneratedMockCase> = {
  fixed: {
    title: 'required slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[string, number, boolean]>(), runType: getRunType<[string, number, boolean]>()}),
    value: () => ({mock: createMockDataFn(fixed), runType: getRunType(fixed)}),
    options: bags,
  },
  optional: {
    title: 'an optional slot',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[number, string?]>(), runType: getRunType<[number, string?]>()}),
    value: () => ({mock: createMockDataFn(optional), runType: getRunType(optional)}),
    options: [...slots, ...bags],
  },
  optionals: {
    title: 'several optional slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[boolean?, number?, string?]>(), runType: getRunType<[boolean?, number?, string?]>()}),
    value: () => ({mock: createMockDataFn(optionals), runType: getRunType(optionals)}),
    options: slots,
  },
  rest: {
    title: 'a rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[number, ...string[]]>(), runType: getRunType<[number, ...string[]]>()}),
    value: () => ({mock: createMockDataFn(rest), runType: getRunType(rest)}),
    options: [...slots, ...bags],
  },
  optional_and_rest: {
    title: 'an optional slot, then a rest',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<[number, string?, ...boolean[]]>(),
      runType: getRunType<[number, string?, ...boolean[]]>(),
    }),
    value: () => ({mock: createMockDataFn(optionalAndRest), runType: getRunType(optionalAndRest)}),
    options: [...slots, ...bags],
  },
  rest_then_null: {
    title: 'a rest, then null',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[...boolean[], null]>(), runType: getRunType<[...boolean[], null]>()}),
    value: () => ({
      mock: createMockDataFn([null] as [...boolean[], null]),
      runType: getRunType([null] as [...boolean[], null]),
    }),
    options: slots,
  },
  rest_first: {
    title: 'a rest first',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[...string[], number]>(), runType: getRunType<[...string[], number]>()}),
    value: () => ({mock: createMockDataFn(restFirst), runType: getRunType(restFirst)}),
    options: [...slots, ...bags],
  },
  rest_middle: {
    title: 'a rest in the middle',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<[boolean, ...string[], number]>(),
      runType: getRunType<[boolean, ...string[], number]>(),
    }),
    value: () => ({mock: createMockDataFn(restMiddle), runType: getRunType(restMiddle)}),
    options: [...slots, ...bags],
  },
  labelled: {
    title: 'labelled slots',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<[size: number, name?: string, ...flags: boolean[]]>(),
      runType: getRunType<[size: number, name?: string, ...flags: boolean[]]>(),
    }),
    value: () => ({mock: createMockDataFn(labelled), runType: getRunType(labelled)}),
  },
  empty: {
    title: 'an empty tuple',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[]>(), runType: getRunType<[]>()}),
    value: () => ({mock: createMockDataFn(empty), runType: getRunType(empty)}),
    options: slots,
  },
  readonly_fixed: {
    title: 'a readonly tuple holding a readonly array',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<readonly [string, readonly string[]]>(),
      runType: getRunType<readonly [string, readonly string[]]>(),
    }),
    value: () => ({mock: createMockDataFn(readonlyFixed), runType: getRunType(readonlyFixed)}),
  },
  readonly_rest: {
    title: 'a readonly tuple with a rest',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<readonly [number, ...string[]]>(),
      runType: getRunType<readonly [number, ...string[]]>(),
    }),
    value: () => ({mock: createMockDataFn(readonlyRest), runType: getRunType(readonlyRest)}),
    options: slots,
  },
  in_array: {
    title: 'an array of tuples',
    kind: 'array',
    static: () => ({mock: createMockDataFn<[number, string?][]>(), runType: getRunType<[number, string?][]>()}),
    value: () => ({mock: createMockDataFn(inArray), runType: getRunType(inArray)}),
    options: [...slots, ...bags],
  },
  with_lists: {
    title: 'a tuple of arrays and of a rest of tuples',
    kind: 'tuple',
    levels: 2,
    static: () => ({
      mock: createMockDataFn<[number[], ...[Row, boolean?][]]>(),
      runType: getRunType<[number[], ...[Row, boolean?][]]>(),
    }),
    value: () => ({mock: createMockDataFn(withLists), runType: getRunType(withLists)}),
    options: [...slots, ...bags],
  },
  parameters: {
    title: 'the parameters of a function',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Args>(), runType: getRunType<Args>()}),
    value: () => ({mock: createMockDataFn(args), runType: getRunType(args)}),
    options: bags,
  },
  bag_below_arrays: {
    title: 'a slot bag resets the cap, not the level',
    kind: 'array',
    levels: 3,
    static: () => ({mock: createMockDataFn<[string, number[]?][][]>(), runType: getRunType<[string, number[]?][][]>()}),
    value: () => ({mock: createMockDataFn(lateArray), runType: getRunType(lateArray)}),
    options: bags,
  },
  never_rest: {
    title: 'a rest with no possible item',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[number, ...never[]]>(), runType: getRunType<[number, ...never[]]>()}),
    value: () => ({mock: createMockDataFn(neverRest), runType: getRunType(neverRest)}),
    options: slots,
  },
  never_optional: {
    title: 'an optional slot with no possible value',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<[number, [never]?, boolean?]>(),
      runType: getRunType<[number, [never]?, boolean?]>(),
    }),
    value: () => ({mock: createMockDataFn(neverOptional), runType: getRunType(neverOptional)}),
    options: slots,
  },
  never_required: {
    title: 'a required never throws',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[number, never]>(), runType: getRunType<[number, never]>()}),
    value: () => ({mock: createMockDataFn(neverRequired), runType: getRunType(neverRequired)}),
  },
};

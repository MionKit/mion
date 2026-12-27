import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const tag: unique symbol = Symbol('tag');
interface Base {
  id: number;
}
interface Extended extends Base {
  nick?: string;
}
interface Hidden {
  a: string;
  /** @nonEnumerable */
  secret?: string;
  /** @nonEnumerable */
  toString?: any;
  b: string;
}
interface Large {
  a1: string;
  a2: string;
  a3?: number;
  a4: string;
  a5: string;
  a6: string;
  a7: number;
  a8: string;
  a9: string;
  b1: string;
  b2: string;
  b3: number;
  b4: string;
  b5: string;
  b6: string;
  b7: number;
  b8: string;
  b9: string;
  c1: string;
  c2: string;
  c3: number;
  c4: string;
  c5: string;
  c6: string;
  c7?: number;
  c8: string;
  c9: string;
  d1: string;
  d2: string;
  d3: number;
  d4: string;
  d5: string;
  d6: string;
  d7: number;
  d8: string;
  d9: string;
  e1: string;
  e2: string;
  e3: number;
  e4: string;
  e5: string;
  e6: string;
  e7: number;
  e8: string;
  e9: string;
}
const largeValue: Large = {
  a1: 'x',
  a2: 'x',
  a3: 1,
  a4: 'x',
  a5: 'x',
  a6: 'x',
  a7: 1,
  a8: 'x',
  a9: 'x',
  b1: 'x',
  b2: 'x',
  b3: 1,
  b4: 'x',
  b5: 'x',
  b6: 'x',
  b7: 1,
  b8: 'x',
  b9: 'x',
  c1: 'x',
  c2: 'x',
  c3: 1,
  c4: 'x',
  c5: 'x',
  c6: 'x',
  c7: 1,
  c8: 'x',
  c9: 'x',
  d1: 'x',
  d2: 'x',
  d3: 1,
  d4: 'x',
  d5: 'x',
  d6: 'x',
  d7: 1,
  d8: 'x',
  d9: 'x',
  e1: 'x',
  e2: 'x',
  e3: 1,
  e4: 'x',
  e5: 'x',
  e6: 'x',
  e7: 1,
  e8: 'x',
  e9: 'x',
};

const members: Partial<MockOptions>[] = [
  {optionalProbability: 0},
  {optionalProbability: 1},
  {optionalPropertyProbability: {a: 0, b: 1, nick: 1, secret: 0, unknown: 1}},
  {optionalProbability: 0, optionalPropertyProbability: {unknown: 1}},
];
const lists: Partial<MockOptions>[] = [
  {maxRandomItemsLength: 0},
  {maxRandomItemsLength: 3},
  {arrayLength: 2, maxRandomItemsLength: 4},
];
const nonData: Partial<MockOptions>[] = [{nonDataTypes: true}, {nonDataTypes: true, optionalProbability: 1}];
const short: MockOptions = {...defaultMockOptions, stringLength: 1, maxRandomItemsLength: 2, optionalProbability: 1};
const byName: MockOptions = {...defaultMockOptions, optionalPropertyProbability: {nick: 1, a: 0}};
const bags: Partial<MockOptions>[] = [{tupleOptions: [short, byName]}, {tupleOptions: [byName]}];

export const OBJECT: Record<string, GeneratedMockCase> = {
  empty: {
    title: 'an empty object',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{}>(), runType: getRunType<{}>()}),
    value: () => {
      const value = {} as {};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
  },
  required_and_optional: {
    title: 'required and optional members',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; b?: number; c: boolean}>(),
      runType: getRunType<{a: string; b?: number; c: boolean}>(),
    }),
    value: () => {
      const value = {a: 'x', c: true} as {a: string; b?: number; c: boolean};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  all_optional: {
    title: 'only optional members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{a?: string; b?: number}>(), runType: getRunType<{a?: string; b?: number}>()}),
    value: () => {
      const value = {} as {a?: string; b?: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  readonly_members: {
    title: 'readonly members',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{readonly a?: string; readonly b: number}>(),
      runType: getRunType<{readonly a?: string; readonly b: number}>(),
    }),
    value: () => {
      const value = {b: 1} as {readonly a?: string; readonly b: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  nested: {
    title: 'nested unnamed objects',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{x: {y: {z?: string}; w?: {q: number}}; e: Extended}>(),
      runType: getRunType<{x: {y: {z?: string}; w?: {q: number}}; e: Extended}>(),
    }),
    value: () => {
      const value = {x: {y: {}}, e: {id: 1}} as {x: {y: {z?: string}; w?: {q: number}}; e: Extended};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  extended: {
    title: 'an interface that extends another',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Extended>(), runType: getRunType<Extended>()}),
    value: () => {
      const value = {id: 1} as Extended;
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  large: {
    title: 'more than 40 members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Large>(), runType: getRunType<Large>()}),
    value: () => {
      const value = largeValue as Large;
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
  },
  large_twice: {
    title: 'one large unnamed type twice',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{one: Pick<Large, keyof Large>; two: Pick<Large, keyof Large>}>(),
      runType: getRunType<{one: Pick<Large, keyof Large>; two: Pick<Large, keyof Large>}>(),
    }),
    value: () => {
      const value = {one: largeValue, two: largeValue} as {one: Pick<Large, keyof Large>; two: Pick<Large, keyof Large>};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
  },
  in_array: {
    title: 'an array of objects',
    kind: 'array',
    static: () => ({mock: createMockDataFn<Extended[]>(), runType: getRunType<Extended[]>()}),
    value: () => {
      const value = [{id: 1}] as Extended[];
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: lists,
  },
  in_tuple: {
    title: 'a tuple of objects, each slot with its own bag',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<[Extended, {a?: string}]>(), runType: getRunType<[Extended, {a?: string}]>()}),
    value: () => {
      const value = [{id: 1}, {}] as [Extended, {a?: string}];
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: bags,
  },
  quoted_names: {
    title: 'names that need quotes',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{'a-b': string; 1: number; toString: string; constructor: number; "q'\\": string; $x?: string}>(),
      runType: getRunType<{'a-b': string; 1: number; toString: string; constructor: number; "q'\\": string; $x?: string}>(),
    }),
    value: () => {
      const value = {'a-b': 'x', 1: 1, toString: 'x', constructor: 1, "q'\\": 'x'} as {
        'a-b': string;
        1: number;
        toString: string;
        constructor: number;
        "q'\\": string;
        $x?: string;
      };
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  inherited_optional: {
    title: 'an optional member named like an inherited one',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{toString?: string; n: number}>(),
      runType: getRunType<{toString?: string; n: number}>(),
    }),
    value: () => {
      const value = {n: 1} as {toString?: string; n: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  method: {
    title: 'methods and function members',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; greet(): void; 'x-y': () => void; b: number}>(),
      runType: getRunType<{a: string; greet(): void; 'x-y': () => void; b: number}>(),
    }),
    value: () => {
      const value = {a: 'x', greet() {}, 'x-y': () => {}, b: 1} as {a: string; greet(): void; 'x-y': () => void; b: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: nonData,
  },
  symbol_first: {
    title: 'a symbol first',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{s: symbol; a: string}>(), runType: getRunType<{s: symbol; a: string}>()}),
    value: () => {
      const value = {s: Symbol('s'), a: 'x'} as {s: symbol; a: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_middle: {
    title: 'an optional symbol in the middle',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; s?: symbol; b: string}>(),
      runType: getRunType<{a: string; s?: symbol; b: string}>(),
    }),
    value: () => {
      const value = {a: 'x', b: 'x'} as {a: string; s?: symbol; b: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_last: {
    title: 'a symbol last',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{a?: string; s: symbol}>(), runType: getRunType<{a?: string; s: symbol}>()}),
    value: () => {
      const value = {s: Symbol('s')} as {a?: string; s: symbol};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_name: {
    title: 'a member named by a unique symbol',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; [tag]: string; b: string}>(),
      runType: getRunType<{a: string; [tag]: string; b: string}>(),
    }),
    value: () => {
      const value = {a: 'x', [tag]: 'x', b: 'x'} as {a: string; [tag]: string; b: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  optional_never: {
    title: 'an optional never',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: number; b?: never; c: number}>(),
      runType: getRunType<{a: number; b?: never; c: number}>(),
    }),
    value: () => {
      const value = {a: 1, c: 1} as {a: number; b?: never; c: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  non_enumerable: {
    title: 'an absent non-enumerable member',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Hidden>(), runType: getRunType<Hidden>()}),
    value: () => {
      const value = {a: 'x', b: 'x'} as Hidden;
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_trailing_name: {
    title: 'a unique symbol last',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{a?: string; [tag]: string}>(), runType: getRunType<{a?: string; [tag]: string}>()}),
    value: () => {
      const value = {[tag]: 'x'} as {a?: string; [tag]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
};

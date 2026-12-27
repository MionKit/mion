// Types scriptc refuses in a test file, so no native suite reads them.
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const tag: unique symbol = Symbol('tag');
interface Callable {
  (): void;
  a: string;
  b?: number;
}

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
// So few numbers that a key is drawn twice.
const keys: Partial<MockOptions>[] = [...lists, {minNumber: 0, maxNumber: 0}, {minNumber: 0, maxNumber: 2}];
const nonData: Partial<MockOptions>[] = [{nonDataTypes: true}, {nonDataTypes: true, optionalProbability: 1}];

export const OBJECT_NODE: Record<string, GeneratedMockCase> = {
  proto: {
    title: 'a member named __proto__',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; ['__proto__']: {x: number}; b: string}>(),
      runType: getRunType<{a: string; ['__proto__']: {x: number}; b: string}>(),
    }),
    value: () => {
      const value = JSON.parse('{"a":"x","b":"x"}') as {a: string; ['__proto__']: {x: number}; b: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  callable: {
    title: 'a call signature with members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Callable>(), runType: getRunType<Callable>()}),
    value: () => {
      const value = Object.assign(() => {}, {a: 'x'}) as Callable;
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_only: {
    title: 'only a symbol',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{s: symbol}>(), runType: getRunType<{s: symbol}>()}),
    value: () => {
      const value = {s: Symbol('s')} as {s: symbol};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
  },
  with_tuples: {
    title: 'members that are tuples',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{t: [number, string?]; r: [number, ...string[]]}>(),
      runType: getRunType<{t: [number, string?]; r: [number, ...string[]]}>(),
    }),
    value: () => {
      const value = {t: [1], r: [1]} as {t: [number, string?]; r: [number, ...string[]]};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: members,
  },
  symbol_keys: {
    title: 'symbol keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: symbol]: string}>(), runType: getRunType<{[k: symbol]: string}>()}),
    value: () => {
      const value = {[tag]: 'x'} as {[k: symbol]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: lists,
  },
  two_keys: {
    title: 'string and number keys',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: string]: string; [k: number]: 'a'}>(),
      runType: getRunType<{[k: string]: string; [k: number]: 'a'}>(),
    }),
    value: () => {
      const value = {a: 'x'} as {[k: string]: string; [k: number]: 'a'};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: lists,
  },
  string_and_symbol: {
    title: 'string and symbol keys',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: string]: string; [k: symbol]: number}>(),
      runType: getRunType<{[k: string]: string; [k: symbol]: number}>(),
    }),
    value: () => {
      const value = {a: 'x'} as {[k: string]: string; [k: symbol]: number};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: lists,
  },
  template_keys: {
    title: 'template keys, some drawn twice',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: `id-${number}`]: string}>(),
      runType: getRunType<{[k: `id-${number}`]: string}>(),
    }),
    value: () => {
      const value = {'id-1': 'x'} as {[k: `id-${number}`]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: keys,
  },
  template_text_keys: {
    title: 'template keys holding a text',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: `x${string}`]: string}>(), runType: getRunType<{[k: `x${string}`]: string}>()}),
    value: () => {
      const value = {xa: 'x'} as {[k: `x${string}`]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: lists,
  },
  template_taken: {
    title: 'template keys next to a member they can match',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{'id-1': string; [k: `id-${number}`]: string}>(),
      runType: getRunType<{'id-1': string; [k: `id-${number}`]: string}>(),
    }),
    value: () => {
      const value = {'id-1': 'x'} as {'id-1': string; [k: `id-${number}`]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: keys,
  },
  other_value: {
    title: 'an index next to members of other types',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: number; o?: boolean; [k: `id-${number}`]: string}>(),
      runType: getRunType<{n: number; o?: boolean; [k: `id-${number}`]: string}>(),
    }),
    value: () => {
      const value = {n: 1} as {n: number; o?: boolean; [k: `id-${number}`]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: keys,
  },
  index_and_method: {
    title: 'an index next to a method',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{greet(): void; [k: `a${number}`]: string}>(),
      runType: getRunType<{greet(): void; [k: `a${number}`]: string}>(),
    }),
    value: () => {
      const value = {greet() {}} as {greet(): void; [k: `a${number}`]: string};
      return {mock: createMockDataFn(value), runType: getRunType(value)};
    },
    options: nonData,
  },
};

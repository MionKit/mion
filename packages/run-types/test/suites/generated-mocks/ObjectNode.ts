// Types scriptc refuses in a test file, so no native suite reads them.
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS, NON_DATA} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const tag: unique symbol = Symbol('tag');
interface HiddenAndIndex {
  a: string;
  /** @nonEnumerable */
  s?: number;
  [k: `id-${number}`]: string;
}
type CountedSymbols = TF.FormattedObject<{a: string; [k: symbol]: number}, {maxProperties: 4}>;
interface Callable {
  (): void;
  a: string;
  b?: number;
}

// So few numbers that a key is drawn twice.
const keys: Partial<MockOptions>[] = [...LISTS, {minNumber: 0, maxNumber: 0}, {minNumber: 0, maxNumber: 2}];

const proto = JSON.parse('{"a":"x","b":"x"}') as {a: string; ['__proto__']: {x: number}; b: string};
const callable = Object.assign(() => {}, {a: 'x'}) as Callable;
const symbolOnly = {s: Symbol('s')} as {s: symbol};
const withTuples = {t: [1], r: [1]} as {t: [number, string?]; r: [number, ...string[]]};
const symbolKeys = {[tag]: 'x'} as {[k: symbol]: string};
const twoKeys = {a: 'x'} as {[k: string]: string; [k: number]: 'a'};
const stringAndSymbol = {a: 'x'} as {[k: string]: string; [k: symbol]: number};
const countedSymbols = {a: 'x'} as CountedSymbols;
const templateKeys = {'id-1': 'x'} as {[k: `id-${number}`]: string};
const templateTextKeys = {xa: 'x'} as {[k: `x${string}`]: string};
const templateTaken = {'id-1': 'x'} as {'id-1': string; [k: `id-${number}`]: string};
const otherValue = {n: 1} as {n: number; o?: boolean; [k: `id-${number}`]: string};
const indexAndMethod = {greet() {}} as {greet(): void; [k: `a${number}`]: string};
const readonlyOtherValue = {n: 1} as {n: number; readonly [k: `id-${number}`]: string};
const hiddenAndIndex = {a: 'x'} as HiddenAndIndex;

export const OBJECT_NODE: Record<string, GeneratedMockCase> = {
  proto: {
    title: 'a member named __proto__',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{a: string; ['__proto__']: {x: number}; b: string}>(),
      runType: getRunType<{a: string; ['__proto__']: {x: number}; b: string}>(),
    }),
    value: () => ({mock: createMockDataFn(proto), runType: getRunType(proto)}),
  },
  callable: {
    title: 'a call signature with members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Callable>(), runType: getRunType<Callable>()}),
    value: () => ({mock: createMockDataFn(callable), runType: getRunType(callable)}),
    options: MEMBERS,
  },
  symbol_only: {
    title: 'only a symbol',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{s: symbol}>(), runType: getRunType<{s: symbol}>()}),
    value: () => ({mock: createMockDataFn(symbolOnly), runType: getRunType(symbolOnly)}),
  },
  with_tuples: {
    title: 'members that are tuples',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{t: [number, string?]; r: [number, ...string[]]}>(),
      runType: getRunType<{t: [number, string?]; r: [number, ...string[]]}>(),
    }),
    value: () => ({mock: createMockDataFn(withTuples), runType: getRunType(withTuples)}),
    options: MEMBERS,
  },
  symbol_keys: {
    title: 'symbol keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: symbol]: string}>(), runType: getRunType<{[k: symbol]: string}>()}),
    value: () => ({mock: createMockDataFn(symbolKeys), runType: getRunType(symbolKeys)}),
    options: LISTS,
  },
  two_keys: {
    title: 'string and number keys',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: string]: string; [k: number]: 'a'}>(),
      runType: getRunType<{[k: string]: string; [k: number]: 'a'}>(),
    }),
    value: () => ({mock: createMockDataFn(twoKeys), runType: getRunType(twoKeys)}),
    options: LISTS,
  },
  string_and_symbol: {
    title: 'string and symbol keys',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: string]: string; [k: symbol]: number}>(),
      runType: getRunType<{[k: string]: string; [k: symbol]: number}>(),
    }),
    value: () => ({mock: createMockDataFn(stringAndSymbol), runType: getRunType(stringAndSymbol)}),
    options: LISTS,
  },
  counted_symbols: {
    title: 'symbol keys under a key maximum',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<CountedSymbols>(), runType: getRunType<CountedSymbols>()}),
    value: () => ({mock: createMockDataFn(countedSymbols), runType: getRunType(countedSymbols)}),
    options: LISTS,
  },
  template_keys: {
    title: 'template keys, some drawn twice',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{[k: `id-${number}`]: string}>(),
      runType: getRunType<{[k: `id-${number}`]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(templateKeys), runType: getRunType(templateKeys)}),
    options: keys,
  },
  template_text_keys: {
    title: 'template keys holding a text',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{[k: `x${string}`]: string}>(), runType: getRunType<{[k: `x${string}`]: string}>()}),
    value: () => ({mock: createMockDataFn(templateTextKeys), runType: getRunType(templateTextKeys)}),
    options: LISTS,
  },
  template_taken: {
    title: 'template keys next to a member they can match',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{'id-1': string; [k: `id-${number}`]: string}>(),
      runType: getRunType<{'id-1': string; [k: `id-${number}`]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(templateTaken), runType: getRunType(templateTaken)}),
    options: keys,
  },
  other_value: {
    title: 'an index next to members of other types',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: number; o?: boolean; [k: `id-${number}`]: string}>(),
      runType: getRunType<{n: number; o?: boolean; [k: `id-${number}`]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(otherValue), runType: getRunType(otherValue)}),
    options: keys,
  },
  index_and_method: {
    title: 'an index next to a method',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{greet(): void; [k: `a${number}`]: string}>(),
      runType: getRunType<{greet(): void; [k: `a${number}`]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(indexAndMethod), runType: getRunType(indexAndMethod)}),
    options: NON_DATA,
  },
  readonly_other_value: {
    title: 'a readonly index next to a member of another type',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{n: number; readonly [k: `id-${number}`]: string}>(),
      runType: getRunType<{n: number; readonly [k: `id-${number}`]: string}>(),
    }),
    value: () => ({mock: createMockDataFn(readonlyOtherValue), runType: getRunType(readonlyOtherValue)}),
    options: keys,
  },
  hidden_and_index: {
    title: 'a non-enumerable member next to an index',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<HiddenAndIndex>(), runType: getRunType<HiddenAndIndex>()}),
    value: () => ({mock: createMockDataFn(hiddenAndIndex), runType: getRunType(hiddenAndIndex)}),
    options: [...LISTS, ...MEMBERS],
  },
};

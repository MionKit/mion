// Types scriptc refuses in a test file, so no native suite reads them.
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';
import {ClassMockAccount} from './Class.ts';

const tag: unique symbol = Symbol('tag');
interface Hidden {
  re: RegExp;
  run: () => void;
  bytes: Uint8Array;
  maybe?: ArrayBuffer;
  blob?: Blob;
  shared: ArrayBufferLike;
  mixed: symbol | (() => void);
  n: number;
}
interface MapLoop {
  kids: Map<string, MapLoop>;
  own?: Set<MapLoop>;
  n: number;
}
interface SetLoop {
  kids: Set<SetLoop>;
}
interface Loop {
  p: Promise<Loop>;
  n: number;
}
interface LoopNull {
  p: Promise<LoopNull | null>;
  n: number;
}
interface LoopSkip {
  p: Promise<LoopSkip> | (() => void);
  n: number;
}
interface Times {
  instant: Temporal.Instant;
  zoned: Temporal.ZonedDateTime;
  date: Temporal.PlainDate;
  time: Temporal.PlainTime;
  dateTime: Temporal.PlainDateTime;
  yearMonth: Temporal.PlainYearMonth;
  monthDay: Temporal.PlainMonthDay;
  duration?: Temporal.Duration;
}
interface KeylessFirst {
  [tag]: string;
  bytes: Uint8Array;
  n: number;
}
interface OptionalRun {
  f?: () => void;
  n: number;
}
interface Dead {
  next: Dead;
}
/** Its inner union has one arm that is data. */
type OneArmLeft = Dead | {u: {again?: OneArmLeft} | {s: symbol}; n: number};
/** The first arm would end soonest, but it is no data. */
interface SoonestMoves {
  u: {s: symbol} | {a: SoonestMoves} | {b: number};
  n: number;
}
type HiddenArm = {a: symbol} | string;
type HiddenArms = (Date | string | (() => void))[];
type NoneLeft = {a: never} | {b: symbol};

const keylessFirst = {} as KeylessFirst;
const optionalRun = {} as OptionalRun;
const oneArmLeft = {} as OneArmLeft;
const soonestMoves = {} as SoonestMoves;
const noneLeftList = [] as NoneLeft[];
const byName = new Map() as Map<string, ClassMockAccount>;
const url = new URL('https://example.com');
const object = {} as object;
const objectOf = {} as {o?: object};
const hidden = {} as Hidden;
const times = {} as Times;
const empty = new Set() as Set<undefined>;
const mapLoop = {} as MapLoop;
const setLoop = {} as SetLoop;
const loop = {} as Loop;
const loopNull = {} as LoopNull;
const loopSkip = {} as LoopSkip;
const hiddenArm = 'x' as HiddenArm;
const hiddenArms = [] as HiddenArms;
const noneLeft = {} as NoneLeft;
const optionalUnion = {m: 1} as {p?: HiddenArm; m: number};

const ARMS: Partial<MockOptions>[] = [undefined, 0, 1, 2, 9].map((unionIndex) => ({unionIndex}));
const LIMITS: Partial<MockOptions>[] = [1, 2, 3].flatMap((maxMockRecursion) => [
  {maxMockRecursion},
  {maxMockRecursion, optionalProbability: 1},
]);

export const CLASS_NODE: Record<string, MockCase> = {
  map_of_class: {
    title: 'a Map of a class',
    kind: 'class',
    static: () => ({
      mock: createMockDataFn<Map<string, ClassMockAccount>>(),
      runType: getRunType<Map<string, ClassMockAccount>>(),
    }),
    value: () => ({mock: createMockDataFn(byName), runType: getRunType(byName)}),
    options: LISTS,
  },
  url: {
    title: 'a URL',
    kind: 'class',
    static: () => ({mock: createMockDataFn<URL>(), runType: getRunType<URL>()}),
    value: () => ({mock: createMockDataFn(url), runType: getRunType(url)}),
  },
  object: {
    title: 'object, from its pool',
    kind: 'object',
    static: () => ({mock: createMockDataFn<object>(), runType: getRunType<object>()}),
    value: () => ({mock: createMockDataFn(object), runType: getRunType(object)}),
    options: [{objectList: [{q: 1}]}, {objectList: [{q: 1}, {}, {r: [2]}]}],
  },
  object_member: {
    title: 'an optional object',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{o?: object}>(), runType: getRunType<{o?: object}>()}),
    value: () => ({mock: createMockDataFn(objectOf), runType: getRunType(objectOf)}),
    options: MEMBERS,
  },
  hidden: {
    title: 'members with no data form',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Hidden>(), runType: getRunType<Hidden>()}),
    value: () => ({mock: createMockDataFn(hidden), runType: getRunType(hidden)}),
  },
  keyless_first: {
    title: 'a member with no key before a buffer',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<KeylessFirst>(), runType: getRunType<KeylessFirst>()}),
    value: () => ({mock: createMockDataFn(keylessFirst), runType: getRunType(keylessFirst)}),
  },
  optional_run: {
    title: 'an optional function before a number',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<OptionalRun>(), runType: getRunType<OptionalRun>()}),
    value: () => ({mock: createMockDataFn(optionalRun), runType: getRunType(optionalRun)}),
    options: [{optionalPropertyProbability: {f: 1}}],
  },
  temporal: {
    title: 'every Temporal type',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Times>(), runType: getRunType<Times>()}),
    value: () => ({mock: createMockDataFn(times), runType: getRunType(times)}),
    options: MEMBERS,
  },
  set_of_undefined: {
    title: 'a Set of undefined',
    kind: 'class',
    slow: true,
    static: () => ({mock: createMockDataFn<Set<undefined>>(), runType: getRunType<Set<undefined>>()}),
    value: () => ({mock: createMockDataFn(empty), runType: getRunType(empty)}),
    options: LISTS,
  },
  map_loop: {
    title: 'a type that holds itself in a Map and a Set',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({mock: createMockDataFn<MapLoop>(), runType: getRunType<MapLoop>()}),
    value: () => ({mock: createMockDataFn(mapLoop), runType: getRunType(mapLoop)}),
    options: LIMITS,
  },
  set_loop: {
    title: 'a type that holds itself in a Set',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({mock: createMockDataFn<SetLoop>(), runType: getRunType<SetLoop>()}),
    value: () => ({mock: createMockDataFn(setLoop), runType: getRunType(setLoop)}),
    options: LIMITS,
  },
  hidden_arm: {
    title: 'an arm of non-data next to a text',
    kind: 'union',
    static: () => ({mock: createMockDataFn<HiddenArm>(), runType: getRunType<HiddenArm>()}),
    value: () => ({mock: createMockDataFn(hiddenArm), runType: getRunType(hiddenArm)}),
    options: ARMS,
  },
  hidden_arms: {
    title: 'a list of a union with a function',
    kind: 'array',
    static: () => ({mock: createMockDataFn<HiddenArms>(), runType: getRunType<HiddenArms>()}),
    value: () => ({mock: createMockDataFn(hiddenArms), runType: getRunType(hiddenArms)}),
    options: [...ARMS, ...LISTS],
  },
  none_left: {
    title: 'one arm no value fits, one of non-data',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<NoneLeft>(), runType: getRunType<NoneLeft>()}),
    value: () => ({mock: createMockDataFn(noneLeft), runType: getRunType(noneLeft)}),
    options: ARMS,
  },
  none_left_list: {
    title: 'a list of a union with no arm left',
    kind: 'array',
    static: () => ({mock: createMockDataFn<NoneLeft[]>(), runType: getRunType<NoneLeft[]>()}),
    value: () => ({mock: createMockDataFn(noneLeftList), runType: getRunType(noneLeftList)}),
    options: [...ARMS, ...LISTS],
  },
  one_arm_left: {
    title: 'a loop through a union that keeps one arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<OneArmLeft>(), runType: getRunType<OneArmLeft>()}),
    value: () => ({mock: createMockDataFn(oneArmLeft), runType: getRunType(oneArmLeft)}),
    options: LIMITS,
  },
  soonest_moves: {
    title: 'a loop whose soonest arm is no data',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<SoonestMoves>(), runType: getRunType<SoonestMoves>()}),
    value: () => ({mock: createMockDataFn(soonestMoves), runType: getRunType(soonestMoves)}),
    options: LIMITS,
  },
  optional_union: {
    title: 'an optional union with an arm of non-data',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<{p?: HiddenArm; m: number}>(), runType: getRunType<{p?: HiddenArm; m: number}>()}),
    value: () => ({mock: createMockDataFn(optionalUnion), runType: getRunType(optionalUnion)}),
    options: [...ARMS, ...MEMBERS],
  },
  loop: {
    title: 'a Promise of the type itself',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({mock: createMockDataFn<Loop>(), runType: getRunType<Loop>()}),
    value: () => ({mock: createMockDataFn(loop), runType: getRunType(loop)}),
    options: LIMITS,
  },
  loop_of_union: {
    title: 'a Promise of the type or null',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({mock: createMockDataFn<LoopNull>(), runType: getRunType<LoopNull>()}),
    value: () => ({mock: createMockDataFn(loopNull), runType: getRunType(loopNull)}),
    options: LIMITS,
  },
  loop_or_function: {
    title: 'a Promise of the type or a function',
    kind: 'objectLiteral',
    slow: true,
    static: () => ({mock: createMockDataFn<LoopSkip>(), runType: getRunType<LoopSkip>()}),
    value: () => ({mock: createMockDataFn(loopSkip), runType: getRunType(loopSkip)}),
    options: LIMITS,
  },
};

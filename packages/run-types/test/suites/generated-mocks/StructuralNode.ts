// Counts and `closed` on types scriptc refuses in a test file, so no native suite reads them.
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS, NON_DATA} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Digit = 0 | 1 | 2 | 3;
interface Hidden {
  b?: string;
  /** @nonEnumerable */
  s?: number;
}
interface HiddenAndIndex {
  /** @nonEnumerable */
  s?: Digit;
  [key: `id-${number}`]: Digit | undefined;
}
declare const tag: unique symbol;
interface LoopHiddenNode {
  [tag]?: string;
  a?: Digit;
  more?: TF.FormattedObject<{b?: Digit; [key: string]: LoopHiddenNode | Digit | undefined}, {minProperties: 4}>;
}
type TupleOptional = TF.FormattedArray<[Digit, Digit?, ...Digit[]], {uniqueItems: true; maxItems: 3}>;
type TupleMaxOptional = TF.FormattedArray<[string, number?, ...boolean[]], {maxItems: 1}>;
type TupleKeys = TF.FormattedObject<[string, number?, ...boolean[]], {maxProperties: 2}>;
type TupleClosed = TF.FormattedObject<[string, number?, ...boolean[]], {closed: ['0', '1', '2']}>;
type InheritedMax = TF.FormattedObject<{toString?: any; a?: Digit; b?: Digit}, {closed: ['a', 'b']; maxProperties: 1}>;
type LoopSetNode = {v: Digit; kids?: TF.FormattedSet<Set<LoopSetNode>, {maxItems: 2; uniqueItems: true}>};
type LastIndex = TF.FormattedObject<{b?: Digit; 4294967295?: Digit; 3?: Digit}, {maxProperties: 1}>;
type OptionalOnly = TF.FormattedArray<[Digit?, Digit?, Digit?], {uniqueItems: true}>;
type OptionalMax = TF.FormattedArray<[Digit?, Digit?], {maxItems: 0}>;
type ClosedAllOptional = TF.FormattedObject<[Digit?, Digit?], {closed: ['0']}>;
type RestFirst = TF.FormattedArray<[...Digit[], Digit], {uniqueItems: true; maxItems: 3}>;
type RestFirstClosed = TF.FormattedObject<[...string[], number], {closed: ['0', '1']}>;
type TupleMaxEnd = TF.FormattedArray<[string, number?, boolean?], {maxItems: 2}>;
type ClosedOptional = TF.FormattedObject<[string, Digit?, Digit?], {closed: ['0', '2']}>;
type ClosedSecond = TF.FormattedObject<[string, Digit?], {closed: []}>;
type HiddenMember = TF.FormattedObject<Hidden, {minProperties: 1; maxProperties: 1}>;
type HiddenIndex = TF.FormattedObject<HiddenAndIndex, {maxProperties: 3; closed: ['s']; closedPatterns: ['^id-']}>;
type MethodKeys = TF.FormattedObject<{a?: string; go(): void; run: () => void; b?: number}, {maxProperties: 2}>;
type NonDataKeys = TF.FormattedObject<{a?: string; e?: Error; r: RegExp; s?: symbol}, {minProperties: 1; maxProperties: 2}>;
type NoKeyMembers = TF.FormattedObject<{a?: string; ['__proto__']: Digit; b?: Digit}, {maxProperties: 1}>;
type InheritedName = TF.FormattedObject<{toString?: any; n?: number}, {closed: ['n']; minProperties: 1}>;
type ManyKeys = TF.FormattedObject<{[key: string]: Digit}, {closed: ['key0', 'key2', 'b', 'c', 'd', 'e', 'f', 'g', 'h']}>;
type ClosedNone = TF.FormattedObject<{a?: Digit; [key: string]: Digit | undefined}, {closed: []}>;
type TemplateTaken = TF.FormattedObject<{'id-1'?: Digit; [key: `id-${number}`]: Digit | undefined}, {minProperties: 4}>;
type LoopHidden = LoopHiddenNode;
type RecordSymbols = TF.FormattedObject<{[key: string]: Digit; [key: symbol]: Digit}, {maxProperties: 3}>;

// So few numbers that a key is drawn twice.
const NUMBERS: Partial<MockOptions>[] = [...LISTS, {minNumber: 0, maxNumber: 0}, {minNumber: 0, maxNumber: 2}];
const LOOPS: Partial<MockOptions>[] = [1, 2, 3].map((maxMockRecursion) => ({
  maxMockRecursion,
  optionalProbability: 1,
  maxRandomItemsLength: 4,
}));
const proto = JSON.parse('{"__proto__":1}') as NoKeyMembers;
const tupleOptional = [1] as TupleOptional;
const tupleMaxOptional = ['x'] as TupleMaxOptional;
const tupleKeys = ['x'] as TupleKeys;
const tupleClosed = ['x'] as TupleClosed;
const inheritedMax = {a: 1} as InheritedMax;
const loopSetNode = {v: 1} as LoopSetNode;
const lastIndex = {b: 1} as LastIndex;
const optionalOnly = [] as OptionalOnly;
const optionalMax = [] as OptionalMax;
const closedAllOptional = [] as ClosedAllOptional;
const restFirst = [1] as RestFirst;
const restFirstClosed = [1] as RestFirstClosed;
const tupleMaxEnd = ['x'] as TupleMaxEnd;
const closedOptional = ['x'] as ClosedOptional;
const closedSecond = ['x'] as ClosedSecond;
const hiddenMember = {b: 'x'} as HiddenMember;
const hiddenIndex = {} as HiddenIndex;
const methodKeys = {go() {}, run() {}} as MethodKeys;
const nonDataKeys = {r: /x/} as NonDataKeys;
const inheritedName = {n: 1} as InheritedName;
const manyKeys = {} as ManyKeys;
const closedNone = {} as ClosedNone;
const templateTaken = {} as TemplateTaken;
const loopHidden = {} as LoopHidden;
const recordSymbols = {} as RecordSymbols;

export const STRUCTURAL_NODE: Record<string, GeneratedMockCase> = {
  tuple_optional_rest: {
    title: 'a unique tuple whose optional slot repeats',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleOptional>(), runType: getRunType<TupleOptional>()}),
    value: () => ({mock: createMockDataFn(tupleOptional), runType: getRunType(tupleOptional)}),
    options: [...MEMBERS, ...LISTS],
  },
  tuple_max_optional: {
    title: 'a tuple cut to its required slot',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleMaxOptional>(), runType: getRunType<TupleMaxOptional>()}),
    value: () => ({mock: createMockDataFn(tupleMaxOptional), runType: getRunType(tupleMaxOptional)}),
    options: [...MEMBERS, ...LISTS],
  },
  tuple_keys: {
    title: 'a tuple whose indexes are counted',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleKeys>(), runType: getRunType<TupleKeys>()}),
    value: () => ({mock: createMockDataFn(tupleKeys), runType: getRunType(tupleKeys)}),
    options: [...MEMBERS, ...LISTS],
  },
  tuple_closed: {
    title: 'a tuple of closed indexes',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleClosed>(), runType: getRunType<TupleClosed>()}),
    value: () => ({mock: createMockDataFn(tupleClosed), runType: getRunType(tupleClosed)}),
    options: [...MEMBERS, ...LISTS],
  },
  loop_set: {
    title: 'a counted Set of its own parent',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LoopSetNode>(), runType: getRunType<LoopSetNode>()}),
    value: () => ({mock: createMockDataFn(loopSetNode), runType: getRunType(loopSetNode)}),
    options: LOOPS,
    jsOnly: true,
  },
  inherited_name_max: {
    title: 'a dropped member named as an inherited one, under a maximum',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<InheritedMax>(), runType: getRunType<InheritedMax>()}),
    value: () => ({mock: createMockDataFn(inheritedMax), runType: getRunType(inheritedMax)}),
    options: MEMBERS,
  },
  last_index: {
    title: 'the number that is no index comes in written order',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LastIndex>(), runType: getRunType<LastIndex>()}),
    value: () => ({mock: createMockDataFn(lastIndex), runType: getRunType(lastIndex)}),
    options: MEMBERS,
  },
  tuple_optional_only: {
    title: 'only optional slots, all different',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<OptionalOnly>(), runType: getRunType<OptionalOnly>()}),
    value: () => ({mock: createMockDataFn(optionalOnly), runType: getRunType(optionalOnly)}),
    options: MEMBERS,
  },
  tuple_optional_max: {
    title: 'only optional slots, cut to none',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<OptionalMax>(), runType: getRunType<OptionalMax>()}),
    value: () => ({mock: createMockDataFn(optionalMax), runType: getRunType(optionalMax)}),
    options: MEMBERS,
  },
  tuple_closed_all_optional: {
    title: 'a refused index in a tuple of optional slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ClosedAllOptional>(), runType: getRunType<ClosedAllOptional>()}),
    value: () => ({mock: createMockDataFn(closedAllOptional), runType: getRunType(closedAllOptional)}),
    options: MEMBERS,
  },
  tuple_rest_first: {
    title: 'a unique tuple that starts with its rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<RestFirst>(), runType: getRunType<RestFirst>()}),
    value: () => ({mock: createMockDataFn(restFirst), runType: getRunType(restFirst)}),
    options: LISTS,
  },
  tuple_rest_first_closed: {
    title: 'closed indexes of a tuple that starts with its rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<RestFirstClosed>(), runType: getRunType<RestFirstClosed>()}),
    value: () => ({mock: createMockDataFn(restFirstClosed), runType: getRunType(restFirstClosed)}),
    options: LISTS,
  },
  tuple_max_end: {
    title: 'a tuple cut to one optional slot',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleMaxEnd>(), runType: getRunType<TupleMaxEnd>()}),
    value: () => ({mock: createMockDataFn(tupleMaxEnd), runType: getRunType(tupleMaxEnd)}),
    options: MEMBERS,
  },
  tuple_closed_optional: {
    title: 'an optional slot at a refused index',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ClosedOptional>(), runType: getRunType<ClosedOptional>()}),
    value: () => ({mock: createMockDataFn(closedOptional), runType: getRunType(closedOptional)}),
    options: MEMBERS,
  },
  tuple_closed_second: {
    title: 'no index allowed, a required slot first',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ClosedSecond>(), runType: getRunType<ClosedSecond>()}),
    value: () => ({mock: createMockDataFn(closedSecond), runType: getRunType(closedSecond)}),
    options: MEMBERS,
  },
  hidden_member: {
    title: 'a member that leaves no key',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<HiddenMember>(), runType: getRunType<HiddenMember>()}),
    value: () => ({mock: createMockDataFn(hiddenMember), runType: getRunType(hiddenMember)}),
    options: MEMBERS,
  },
  hidden_index: {
    title: 'a member that leaves no key beside a record',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<HiddenIndex>(), runType: getRunType<HiddenIndex>()}),
    value: () => ({mock: createMockDataFn(hiddenIndex), runType: getRunType(hiddenIndex)}),
    options: [...MEMBERS, ...LISTS],
    slow: true,
  },
  method_keys: {
    title: 'methods that count as keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MethodKeys>(), runType: getRunType<MethodKeys>()}),
    value: () => ({mock: createMockDataFn(methodKeys), runType: getRunType(methodKeys)}),
    options: [...MEMBERS, ...NON_DATA],
    jsOnly: true,
  },
  non_data_keys: {
    title: 'members of types with no data form',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NonDataKeys>(), runType: getRunType<NonDataKeys>()}),
    value: () => ({mock: createMockDataFn(nonDataKeys), runType: getRunType(nonDataKeys)}),
    options: [...MEMBERS, ...NON_DATA],
    jsOnly: true,
  },
  no_key_members: {
    title: 'members that are no keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NoKeyMembers>(), runType: getRunType<NoKeyMembers>()}),
    value: () => ({mock: createMockDataFn(proto), runType: getRunType(proto)}),
    options: MEMBERS,
  },
  inherited_name: {
    title: 'a member named as an inherited one',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<InheritedName>(), runType: getRunType<InheritedName>()}),
    value: () => ({mock: createMockDataFn(inheritedName), runType: getRunType(inheritedName)}),
    options: MEMBERS,
  },
  many_keys: {
    title: 'more closed keys than a chain of tests',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ManyKeys>(), runType: getRunType<ManyKeys>()}),
    value: () => ({mock: createMockDataFn(manyKeys), runType: getRunType(manyKeys)}),
    options: LISTS,
    slow: true,
  },
  closed_none: {
    title: 'no key at all',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ClosedNone>(), runType: getRunType<ClosedNone>()}),
    value: () => ({mock: createMockDataFn(closedNone), runType: getRunType(closedNone)}),
    options: LISTS,
    slow: true,
  },
  template_taken: {
    title: 'a declared name that a written key can equal',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<TemplateTaken>(), runType: getRunType<TemplateTaken>()}),
    value: () => ({mock: createMockDataFn(templateTaken), runType: getRunType(templateTaken)}),
    options: NUMBERS,
    slow: true,
  },
  loop_hidden: {
    title: 'a record on a loop with members that are no keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LoopHidden>(), runType: getRunType<LoopHidden>()}),
    value: () => ({mock: createMockDataFn(loopHidden), runType: getRunType(loopHidden)}),
    options: LOOPS,
    slow: true,
  },
  record_symbols: {
    title: 'a record of symbol keys beside texts',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordSymbols>(), runType: getRunType<RecordSymbols>()}),
    value: () => ({mock: createMockDataFn(recordSymbols), runType: getRunType(recordSymbols)}),
    options: LISTS,
    slow: true,
  },
};

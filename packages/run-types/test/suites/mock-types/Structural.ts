// Counts, `uniqueItems` and `closed` keys, on every kind of list and object.

import {getRunType} from '@mionjs/run-types';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

type Digit = 0 | 1 | 2 | 3;
type OneDate = TF.Date<{min: '2020-01-01T00:00:00.000Z'; max: '2020-01-01T00:00:00.000Z'}>;
type Low = TF.String<{maxLength: 37; transform: {lowercase: true}; mockSamples: ['A', 'a', 'B', 'c']}>;
type Fives = [Digit, Digit, Digit, Digit, number[]];
class StructuralPet {
  name = '';
  nick?: string;
  age?: number;
  born?: Date;
}
type ListMax = TF.FormattedArray<string[], {maxItems: 2}>;
type ListMin = TF.FormattedArray<number[], {minItems: 14}>;
type ListBoth = TF.FormattedArray<Date[], {minItems: 1; maxItems: 3}>;
type ListUnique = TF.FormattedArray<Digit[], {uniqueItems: true}>;
type ListUniqueBounds = TF.FormattedArray<Digit[], {minItems: 2; maxItems: 3; uniqueItems: true}>;
type ListUniqueObjects = TF.FormattedArray<{id: Digit; on?: boolean}[], {maxItems: 6; uniqueItems: true}>;
type ListUniqueDates = TF.FormattedArray<(OneDate | '2020-01-01T00:00:00.000Z' | null)[], {maxItems: 4; uniqueItems: true}>;
type ListUniqueSets = TF.FormattedArray<Set<Digit>[], {maxItems: 4; uniqueItems: true}>;
type ListUniqueRewritten = TF.FormattedArray<Low[], {minItems: 2; uniqueItems: true}>;
type ListNever = TF.FormattedArray<never[], {maxItems: 3; uniqueItems: true}>;
type ListKeys = TF.FormattedObject<string[], {minProperties: 2; maxProperties: 4}>;
type ListClosed = TF.FormattedObject<string[], {closed: ['0', '1']; closedPatterns: ['^2$']}>;
type ListNested = TF.FormattedArray<TF.FormattedArray<Digit[], {minItems: 1; maxItems: 2}>[], {minItems: 2; uniqueItems: true}>;
type ListTries = TF.FormattedArray<Fives, {minItems: 5; uniqueItems: true}>;
type TupleRequired = TF.FormattedArray<[Digit, Digit], {uniqueItems: true}>;
type TupleRest = TF.FormattedArray<[Digit, ...Digit[]], {uniqueItems: true}>;
type TupleRestBetween = TF.FormattedArray<[Digit, ...Digit[], Digit], {uniqueItems: true}>;
type TupleDates = TF.FormattedArray<[OneDate, '2020-01-01T00:00:00.000Z' | 'x'], {uniqueItems: true}>;
type TupleMax = TF.FormattedArray<[boolean, ...string[], number], {maxItems: 3}>;
type TupleMin = TF.FormattedArray<[string, ...number[]], {minItems: 4}>;
type TupleReadonly = TF.FormattedArray<readonly [string, ...Digit[]], {maxItems: 3; uniqueItems: true}>;
type TupleSlotOptions = TF.FormattedArray<[number, ...number[]], {maxItems: 4}>;
type ClosedRequired = TF.FormattedObject<[string, string], {closed: ['0']}>;
type SetBounds = TF.FormattedSet<Set<string>, {minItems: 2; maxItems: 4}>;
type SetUnique = TF.FormattedSet<Set<{id: Digit}>, {maxItems: 3; uniqueItems: true}>;
type SetUniqueDates = TF.FormattedSet<Set<OneDate | '2020-01-01T00:00:00.000Z'>, {uniqueItems: true}>;
type SetRewritten = TF.FormattedSet<Set<Low>, {minItems: 2}>;
type MapBounds = TF.FormattedMap<Map<string, number>, {minItems: 1; maxItems: 3}>;
type MapUnique = TF.FormattedMap<Map<{id: Digit}, boolean>, {maxItems: 5; uniqueItems: true}>;
type SetNever = TF.FormattedSet<Set<never>, {maxItems: 3; uniqueItems: true}>;
type ObjectMin = TF.FormattedObject<{name?: string; age?: number}, {minProperties: 1}>;
type ObjectMax = TF.FormattedObject<{b?: string; 1?: number; a: boolean; 0?: Digit}, {maxProperties: 2}>;
type ObjectReadonly = TF.FormattedObject<{readonly a?: string; readonly b?: number; readonly c: null}, {maxProperties: 1}>;
type ObjectClosed = TF.FormattedObject<{a: string; b?: number; c2?: number}, {closed: ['a']; closedPatterns: ['^c']}>;
type RecordMin = TF.FormattedObject<{[key: string]: string}, {minProperties: 5}>;
type RecordMax = TF.FormattedObject<{[key: string]: number | null}, {maxProperties: 2}>;
type RecordNumbers = TF.FormattedObject<{[key: number]: string}, {minProperties: 2; maxProperties: 3}>;
type RecordMixed = TF.FormattedObject<
  {b?: string; key1?: string; a: string; [key: string]: string | undefined},
  {minProperties: 4; maxProperties: 5}
>;
type RecordMixedTypes = TF.FormattedObject<
  {b?: boolean; a: number; [key: string]: string | number | boolean | undefined},
  {maxProperties: 3}
>;
type RecordMixedNumbers = TF.FormattedObject<{a?: string; [key: number]: string}, {maxProperties: 3}>;
type RecordTwo = TF.FormattedObject<{[key: string]: Digit; [key: number]: Digit}, {minProperties: 14}>;
type RecordTemplate = TF.FormattedObject<{[key: `id-${number}`]: Digit}, {minProperties: 3; maxProperties: 6}>;
type RecordClosed = TF.FormattedObject<
  {key1: Digit; [key: string]: Digit},
  {closed: ['key0', 'key1', 'key4']; closedPatterns: ['3$']; minProperties: 2}
>;
type RecordDeep = TF.FormattedObject<{[key: string]: null}, {minProperties: 5}>[][];
type ObjectInside = {
  tags: TF.FormattedArray<Low[], {minItems: 1; maxItems: 2}>;
  either?: ObjectMin | TF.FormattedArray<number[], {maxItems: 1}>;
  pairs: SetUnique[];
};
type BareObject = TF.FormattedObject<object, {minProperties: 2; maxProperties: 3}>;
type BareObjectClosed = TF.FormattedObject<object, {closed: ['a', 'key1']; closedPatterns: ['0$']; minProperties: 1}>;
type BareObjectEmpty = TF.FormattedObject<object, {minProperties: 0}>;
type EmptyObject = TF.FormattedObject<{}, {minProperties: 3}>;
type ClassMembers = TF.FormattedObject<StructuralPet, {minProperties: 2; maxProperties: 3}>;
type ThrowsSet = TF.FormattedSet<Set<1 | 2>, {minItems: 3}>;
type ThrowsUnique = TF.FormattedArray<(1 | 2)[], {minItems: 3; uniqueItems: true}>;
type ThrowsClosedList = TF.FormattedObject<string[], {closed: ['0']; minProperties: 2}>;
type ThrowsClosedTuple = TF.FormattedObject<[string, ...number[], string], {closed: ['0']}>;
type ThrowsNever = TF.FormattedArray<never[], {minItems: 1; uniqueItems: true}>;
type ThrowsTuple = TF.FormattedArray<[string, string, string], {maxItems: 2}>;
type ThrowsObject = TF.FormattedObject<{a: string; b?: string}, {closed: ['a']; minProperties: 2}>;
type ThrowsSymbols = TF.FormattedObject<{[key: symbol]: Digit}, {minProperties: 1}>;
type ThrowsUnion = ThrowsUnique | string;
interface LoopListNode {
  v: Digit;
  kids?: TF.FormattedArray<LoopListNode[], {minItems: 1; maxItems: 2}>;
}
type LoopList = LoopListNode;
type LoopUnion = string | TF.FormattedArray<LoopUnion[], {minItems: 2; maxItems: 3}>;
interface LoopRecordNode {
  [key: string]: TF.FormattedObject<LoopRecordNode, {minProperties: 4}> | Digit;
}
type LoopRecord = TF.FormattedObject<LoopRecordNode, {minProperties: 4}>;
interface LoopUniqueNode {
  v: Digit;
  next?: TF.FormattedArray<[Digit, ...LoopUniqueNode[]], {uniqueItems: true; maxItems: 3}>;
}
type LoopUnique = LoopUniqueNode;
const listMax = ['x'] as ListMax;
const listMin = [] as ListMin;
const listBoth = [] as ListBoth;
const listUnique = [] as ListUnique;
const listUniqueBounds = [] as ListUniqueBounds;
const listUniqueObjects = [] as ListUniqueObjects;
const listUniqueDates = [] as ListUniqueDates;
const listUniqueSets = [] as ListUniqueSets;
const listUniqueRewritten = [] as ListUniqueRewritten;
const listNever = [] as ListNever;
const listKeys = [] as ListKeys;
const listClosed = [] as ListClosed;
const listNested = [] as ListNested;
const listTries = [0, 0, 0, 0, []] as ListTries;
const tupleRequired = [1, 2] as TupleRequired;
const tupleRest = [1] as TupleRest;
const tupleRestBetween = [1, 2] as TupleRestBetween;
const tupleDates = [new Date(0), 'x'] as TupleDates;
const tupleMax = [true, 1] as TupleMax;
const tupleMin = ['x', 1, 2, 3] as TupleMin;
const tupleReadonly = ['x'] as TupleReadonly;
const tupleSlotOptions = [1] as TupleSlotOptions;
const closedRequired = ['x', 'y'] as ClosedRequired;
const setBounds = new Set() as SetBounds;
const setUnique = new Set() as SetUnique;
const setUniqueDates = new Set() as SetUniqueDates;
const setRewritten = new Set() as SetRewritten;
const mapBounds = new Map() as MapBounds;
const mapUnique = new Map() as MapUnique;
const setNever = new Set() as SetNever;
const objectMin = {name: 'x'} as ObjectMin;
const objectMax = {a: true} as ObjectMax;
const objectReadonly = {c: null} as ObjectReadonly;
const objectClosed = {a: 'x'} as ObjectClosed;
const recordMin = {} as RecordMin;
const recordMax = {} as RecordMax;
const recordNumbers = {} as RecordNumbers;
const recordMixed = {a: 'x'} as RecordMixed;
const recordMixedTypes = {a: 1} as RecordMixedTypes;
const recordMixedNumbers = {} as RecordMixedNumbers;
const recordTwo = {} as RecordTwo;
const recordTemplate = {} as RecordTemplate;
const recordClosed = {key1: 1} as RecordClosed;
const recordDeep = [] as RecordDeep;
const objectInside = {tags: ['a'], pairs: []} as ObjectInside;
const bareObject = {a: 1, b: 2} as BareObject;
const bareObjectClosed = {a: 1} as BareObjectClosed;
const bareObjectEmpty = {} as BareObjectEmpty;
const emptyObject = {a: 1, b: 1, c: 1} as EmptyObject;
const classMembers = new StructuralPet() as ClassMembers;
const throwsSet = new Set() as ThrowsSet;
const throwsUnique = [] as ThrowsUnique;
const throwsClosedList = [] as ThrowsClosedList;
const throwsClosedTuple = ['x', 'y'] as ThrowsClosedTuple;
const throwsNever = [] as ThrowsNever;
const throwsTuple = ['x', 'x', 'x'] as ThrowsTuple;
const throwsObject = {a: 'x', b: 'x'} as ThrowsObject;
const throwsSymbols = {} as ThrowsSymbols;
const throwsUnion = 'x' as ThrowsUnion;
const loopList = {v: 1} as LoopList;
const loopUnion = 'x' as LoopUnion;
const loopRecord = {} as LoopRecord;
const loopUnique = {v: 1} as LoopUnique;

const POOLS: Partial<MockOptions>[] = [{objectList: [{}, {a: 1, b: undefined, c: 3, d: 4}]}, {objectList: [{key0: 'a', 7: 'b'}]}];
const LOW: MockOptions = {...defaultMockOptions, minNumber: 1, maxNumber: 2};
const HIGH: MockOptions = {...defaultMockOptions, minNumber: 3, maxNumber: 9, maxRandomItemsLength: 6};
const LOOPS: Partial<MockOptions>[] = [1, 2, 3].flatMap((maxMockRecursion) => [
  {maxMockRecursion, optionalProbability: 1, maxRandomItemsLength: 4},
  {maxMockRecursion, maxRandomItemsLength: 5},
]);

export const STRUCTURAL: Record<string, MockCase> = {
  list_max: {
    title: 'a list with a maximum',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListMax>(), runType: getRunType<ListMax>()}),
    value: () => ({mock: createMockDataFn(listMax), runType: getRunType(listMax)}),
    options: LISTS,
  },
  list_min: {
    title: 'a list with a minimum above the usual length',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListMin>(), runType: getRunType<ListMin>()}),
    value: () => ({mock: createMockDataFn(listMin), runType: getRunType(listMin)}),
    options: LISTS,
  },
  list_both: {
    title: 'a list between two counts',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListBoth>(), runType: getRunType<ListBoth>()}),
    value: () => ({mock: createMockDataFn(listBoth), runType: getRunType(listBoth)}),
    options: LISTS,
  },
  list_unique: {
    title: 'a unique list of literals',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUnique>(), runType: getRunType<ListUnique>()}),
    value: () => ({mock: createMockDataFn(listUnique), runType: getRunType(listUnique)}),
    slow: true,
    options: LISTS,
  },
  list_unique_bounds: {
    title: 'a unique list between two counts',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUniqueBounds>(), runType: getRunType<ListUniqueBounds>()}),
    value: () => ({mock: createMockDataFn(listUniqueBounds), runType: getRunType(listUniqueBounds)}),
    options: LISTS,
  },
  list_unique_objects: {
    title: 'a unique list of objects with optional members',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUniqueObjects>(), runType: getRunType<ListUniqueObjects>()}),
    value: () => ({mock: createMockDataFn(listUniqueObjects), runType: getRunType(listUniqueObjects)}),
    options: LISTS,
  },
  list_unique_dates: {
    title: 'a unique list of dates and texts',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUniqueDates>(), runType: getRunType<ListUniqueDates>()}),
    value: () => ({mock: createMockDataFn(listUniqueDates), runType: getRunType(listUniqueDates)}),
    options: LISTS,
  },
  list_unique_sets: {
    title: 'a unique list of Sets',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUniqueSets>(), runType: getRunType<ListUniqueSets>()}),
    value: () => ({mock: createMockDataFn(listUniqueSets), runType: getRunType(listUniqueSets)}),
    slow: true,
    options: LISTS,
  },
  list_unique_rewritten: {
    title: 'a unique list of rewritten texts',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListUniqueRewritten>(), runType: getRunType<ListUniqueRewritten>()}),
    value: () => ({mock: createMockDataFn(listUniqueRewritten), runType: getRunType(listUniqueRewritten)}),
    slow: true,
    options: LISTS,
  },
  list_never: {
    title: 'a list of never with no rule it breaks',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListNever>(), runType: getRunType<ListNever>()}),
    value: () => ({mock: createMockDataFn(listNever), runType: getRunType(listNever)}),
    options: LISTS,
  },
  list_keys: {
    title: 'a list whose indexes are counted',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListKeys>(), runType: getRunType<ListKeys>()}),
    value: () => ({mock: createMockDataFn(listKeys), runType: getRunType(listKeys)}),
    options: LISTS,
  },
  list_closed: {
    title: 'a list of closed indexes',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListClosed>(), runType: getRunType<ListClosed>()}),
    value: () => ({mock: createMockDataFn(listClosed), runType: getRunType(listClosed)}),
    options: LISTS,
  },
  list_nested: {
    title: 'a list with rules in a list with rules',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ListNested>(), runType: getRunType<ListNested>()}),
    value: () => ({mock: createMockDataFn(listNested), runType: getRunType(listNested)}),
    slow: true,
    options: LISTS,
  },
  list_tries: {
    title: 'a unique list that needs many tries',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ListTries>(), runType: getRunType<ListTries>()}),
    value: () => ({mock: createMockDataFn(listTries), runType: getRunType(listTries)}),
  },
  tuple_required: {
    title: 'a unique tuple of required slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleRequired>(), runType: getRunType<TupleRequired>()}),
    value: () => ({mock: createMockDataFn(tupleRequired), runType: getRunType(tupleRequired)}),
  },
  tuple_rest: {
    title: 'a unique tuple with a rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleRest>(), runType: getRunType<TupleRest>()}),
    value: () => ({mock: createMockDataFn(tupleRest), runType: getRunType(tupleRest)}),
    options: LISTS,
  },
  tuple_rest_between: {
    title: 'a unique tuple with a rest between two slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleRestBetween>(), runType: getRunType<TupleRestBetween>()}),
    value: () => ({mock: createMockDataFn(tupleRestBetween), runType: getRunType(tupleRestBetween)}),
    options: LISTS,
  },
  tuple_dates: {
    title: 'a unique tuple of a date and its own text',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleDates>(), runType: getRunType<TupleDates>()}),
    value: () => ({mock: createMockDataFn(tupleDates), runType: getRunType(tupleDates)}),
  },
  tuple_max: {
    title: 'a tuple whose rest is cut',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleMax>(), runType: getRunType<TupleMax>()}),
    value: () => ({mock: createMockDataFn(tupleMax), runType: getRunType(tupleMax)}),
    options: LISTS,
  },
  tuple_min: {
    title: 'a tuple that needs a longer rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleMin>(), runType: getRunType<TupleMin>()}),
    value: () => ({mock: createMockDataFn(tupleMin), runType: getRunType(tupleMin)}),
  },
  tuple_readonly: {
    title: 'a readonly tuple whose rest is cut',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleReadonly>(), runType: getRunType<TupleReadonly>()}),
    value: () => ({mock: createMockDataFn(tupleReadonly), runType: getRunType(tupleReadonly)}),
    options: LISTS,
  },
  tuple_slot_options: {
    title: 'a tuple with rules and options by slot',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleSlotOptions>(), runType: getRunType<TupleSlotOptions>()}),
    value: () => ({mock: createMockDataFn(tupleSlotOptions), runType: getRunType(tupleSlotOptions)}),
    options: [{tupleOptions: [LOW, HIGH]}],
  },
  tuple_closed_required: {
    title: 'a refused index in a tuple of required slots',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ClosedRequired>(), runType: getRunType<ClosedRequired>()}),
    value: () => ({mock: createMockDataFn(closedRequired), runType: getRunType(closedRequired)}),
    options: MEMBERS,
  },
  set_bounds: {
    title: 'a Set between two counts',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetBounds>(), runType: getRunType<SetBounds>()}),
    value: () => ({mock: createMockDataFn(setBounds), runType: getRunType(setBounds)}),
    options: LISTS,
  },
  set_unique: {
    title: 'a unique Set of objects',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetUnique>(), runType: getRunType<SetUnique>()}),
    value: () => ({mock: createMockDataFn(setUnique), runType: getRunType(setUnique)}),
    slow: true,
    options: LISTS,
  },
  set_unique_dates: {
    title: 'a unique Set of dates and texts',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetUniqueDates>(), runType: getRunType<SetUniqueDates>()}),
    value: () => ({mock: createMockDataFn(setUniqueDates), runType: getRunType(setUniqueDates)}),
    slow: true,
    options: LISTS,
  },
  set_rewritten: {
    title: 'a Set of rewritten texts',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetRewritten>(), runType: getRunType<SetRewritten>()}),
    value: () => ({mock: createMockDataFn(setRewritten), runType: getRunType(setRewritten)}),
    slow: true,
    options: LISTS,
  },
  map_bounds: {
    title: 'a Map between two counts',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapBounds>(), runType: getRunType<MapBounds>()}),
    value: () => ({mock: createMockDataFn(mapBounds), runType: getRunType(mapBounds)}),
    options: LISTS,
  },
  map_unique: {
    title: 'a unique Map with objects as keys',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapUnique>(), runType: getRunType<MapUnique>()}),
    value: () => ({mock: createMockDataFn(mapUnique), runType: getRunType(mapUnique)}),
    slow: true,
    options: LISTS,
  },
  set_never: {
    title: 'a Set of never with a maximum',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetNever>(), runType: getRunType<SetNever>()}),
    value: () => ({mock: createMockDataFn(setNever), runType: getRunType(setNever)}),
    options: LISTS,
  },
  object_min: {
    title: 'an object that needs a member',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ObjectMin>(), runType: getRunType<ObjectMin>()}),
    value: () => ({mock: createMockDataFn(objectMin), runType: getRunType(objectMin)}),
    options: MEMBERS,
  },
  object_max: {
    title: 'an object that drops optional members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ObjectMax>(), runType: getRunType<ObjectMax>()}),
    value: () => ({mock: createMockDataFn(objectMax), runType: getRunType(objectMax)}),
    options: MEMBERS,
  },
  object_readonly: {
    title: 'an object that drops readonly members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ObjectReadonly>(), runType: getRunType<ObjectReadonly>()}),
    value: () => ({mock: createMockDataFn(objectReadonly), runType: getRunType(objectReadonly)}),
    options: MEMBERS,
  },
  object_closed: {
    title: 'a closed object',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ObjectClosed>(), runType: getRunType<ObjectClosed>()}),
    value: () => ({mock: createMockDataFn(objectClosed), runType: getRunType(objectClosed)}),
    options: MEMBERS,
  },
  record_min: {
    title: 'a record with more keys than the usual cap',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordMin>(), runType: getRunType<RecordMin>()}),
    value: () => ({mock: createMockDataFn(recordMin), runType: getRunType(recordMin)}),
    options: LISTS,
  },
  record_max: {
    title: 'a record with few keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordMax>(), runType: getRunType<RecordMax>()}),
    value: () => ({mock: createMockDataFn(recordMax), runType: getRunType(recordMax)}),
    slow: true,
    options: LISTS,
  },
  record_numbers: {
    title: 'a record of numbered keys between two counts',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordNumbers>(), runType: getRunType<RecordNumbers>()}),
    value: () => ({mock: createMockDataFn(recordNumbers), runType: getRunType(recordNumbers)}),
    slow: true,
    options: LISTS,
  },
  record_mixed: {
    title: 'a record with declared members between two counts',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordMixed>(), runType: getRunType<RecordMixed>()}),
    value: () => ({mock: createMockDataFn(recordMixed), runType: getRunType(recordMixed)}),
    slow: true,
    options: [...MEMBERS, ...LISTS],
  },
  record_mixed_types: {
    title: 'a record beside members of other types',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordMixedTypes>(), runType: getRunType<RecordMixedTypes>()}),
    value: () => ({mock: createMockDataFn(recordMixedTypes), runType: getRunType(recordMixedTypes)}),
    slow: true,
    options: [...MEMBERS, ...LISTS],
  },
  record_mixed_numbers: {
    title: 'a record of numbered keys beside a member',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordMixedNumbers>(), runType: getRunType<RecordMixedNumbers>()}),
    value: () => ({mock: createMockDataFn(recordMixedNumbers), runType: getRunType(recordMixedNumbers)}),
    slow: true,
    options: [...MEMBERS, ...LISTS],
  },
  record_two: {
    title: 'a record of two signatures with a minimum',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordTwo>(), runType: getRunType<RecordTwo>()}),
    value: () => ({mock: createMockDataFn(recordTwo), runType: getRunType(recordTwo)}),
    slow: true,
    options: LISTS,
  },
  record_template: {
    title: 'a record of written keys with a minimum',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordTemplate>(), runType: getRunType<RecordTemplate>()}),
    value: () => ({mock: createMockDataFn(recordTemplate), runType: getRunType(recordTemplate)}),
    slow: true,
    options: LISTS,
  },
  record_closed: {
    title: 'a record of closed keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RecordClosed>(), runType: getRunType<RecordClosed>()}),
    value: () => ({mock: createMockDataFn(recordClosed), runType: getRunType(recordClosed)}),
    slow: true,
    options: LISTS,
  },
  record_deep: {
    title: 'a record with a minimum inside two lists',
    kind: 'array',
    static: () => ({mock: createMockDataFn<RecordDeep>(), runType: getRunType<RecordDeep>()}),
    value: () => ({mock: createMockDataFn(recordDeep), runType: getRunType(recordDeep)}),
    options: LISTS,
  },
  object_inside: {
    title: 'rules inside an object, a union and a list',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ObjectInside>(), runType: getRunType<ObjectInside>()}),
    value: () => ({mock: createMockDataFn(objectInside), runType: getRunType(objectInside)}),
    slow: true,
    options: [...MEMBERS, ...LISTS],
  },
  bare_object: {
    title: 'any object between two counts',
    kind: 'object',
    static: () => ({mock: createMockDataFn<BareObject>(), runType: getRunType<BareObject>()}),
    value: () => ({mock: createMockDataFn(bareObject), runType: getRunType(bareObject)}),
    options: POOLS,
  },
  bare_object_closed: {
    title: 'any object of closed keys',
    kind: 'object',
    static: () => ({mock: createMockDataFn<BareObjectClosed>(), runType: getRunType<BareObjectClosed>()}),
    value: () => ({mock: createMockDataFn(bareObjectClosed), runType: getRunType(bareObjectClosed)}),
    options: POOLS,
  },
  bare_object_empty: {
    title: 'any object with a minimum of nothing',
    kind: 'object',
    static: () => ({mock: createMockDataFn<BareObjectEmpty>(), runType: getRunType<BareObjectEmpty>()}),
    value: () => ({mock: createMockDataFn(bareObjectEmpty), runType: getRunType(bareObjectEmpty)}),
    options: POOLS,
  },
  empty_object: {
    title: 'an object of no member with a minimum',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<EmptyObject>(), runType: getRunType<EmptyObject>()}),
    value: () => ({mock: createMockDataFn(emptyObject), runType: getRunType(emptyObject)}),
  },
  class_members: {
    title: 'a class that drops optional members',
    kind: 'class',
    static: () => ({mock: createMockDataFn<ClassMembers>(), runType: getRunType<ClassMembers>()}),
    value: () => ({mock: createMockDataFn(classMembers), runType: getRunType(classMembers)}),
    options: MEMBERS,
  },
  throws_set: {
    title: 'a Set with too few values',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<ThrowsSet>(), runType: getRunType<ThrowsSet>()}),
    value: () => ({mock: createMockDataFn(throwsSet), runType: getRunType(throwsSet)}),
    slow: true,
  },
  throws_unique: {
    title: 'a unique list with too few values',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ThrowsUnique>(), runType: getRunType<ThrowsUnique>()}),
    value: () => ({mock: createMockDataFn(throwsUnique), runType: getRunType(throwsUnique)}),
  },
  throws_closed_list: {
    title: 'a closed list with a minimum above its keys',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ThrowsClosedList>(), runType: getRunType<ThrowsClosedList>()}),
    value: () => ({mock: createMockDataFn(throwsClosedList), runType: getRunType(throwsClosedList)}),
  },
  throws_closed_tuple: {
    title: 'a closed tuple that refuses a required slot',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ThrowsClosedTuple>(), runType: getRunType<ThrowsClosedTuple>()}),
    value: () => ({mock: createMockDataFn(throwsClosedTuple), runType: getRunType(throwsClosedTuple)}),
  },
  throws_never: {
    title: 'a list of never with a minimum',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ThrowsNever>(), runType: getRunType<ThrowsNever>()}),
    value: () => ({mock: createMockDataFn(throwsNever), runType: getRunType(throwsNever)}),
  },
  throws_tuple: {
    title: 'a tuple longer than its maximum',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<ThrowsTuple>(), runType: getRunType<ThrowsTuple>()}),
    value: () => ({mock: createMockDataFn(throwsTuple), runType: getRunType(throwsTuple)}),
  },
  throws_object: {
    title: 'a closed object below its minimum',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ThrowsObject>(), runType: getRunType<ThrowsObject>()}),
    value: () => ({mock: createMockDataFn(throwsObject), runType: getRunType(throwsObject)}),
  },
  throws_symbols: {
    title: 'a record of symbol keys with a minimum',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ThrowsSymbols>(), runType: getRunType<ThrowsSymbols>()}),
    value: () => ({mock: createMockDataFn(throwsSymbols), runType: getRunType(throwsSymbols)}),
    slow: true,
  },
  throws_union: {
    title: 'a union whose first arm has too few values',
    kind: 'union',
    static: () => ({mock: createMockDataFn<ThrowsUnion>(), runType: getRunType<ThrowsUnion>()}),
    value: () => ({mock: createMockDataFn(throwsUnion), runType: getRunType(throwsUnion)}),
  },
  loop_list: {
    title: 'an optional list with a minimum on a loop',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LoopList>(), runType: getRunType<LoopList>()}),
    value: () => ({mock: createMockDataFn(loopList), runType: getRunType(loopList)}),
    options: LOOPS,
  },
  loop_union: {
    title: 'a list with a minimum as an arm of itself',
    kind: 'union',
    static: () => ({mock: createMockDataFn<LoopUnion>(), runType: getRunType<LoopUnion>()}),
    value: () => ({mock: createMockDataFn(loopUnion), runType: getRunType(loopUnion)}),
    options: LOOPS,
  },
  loop_record: {
    title: 'a record with a minimum inside itself',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LoopRecord>(), runType: getRunType<LoopRecord>()}),
    value: () => ({mock: createMockDataFn(loopRecord), runType: getRunType(loopRecord)}),
    slow: true,
    options: LOOPS,
  },
  loop_unique: {
    title: 'a unique tuple on a loop',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<LoopUnique>(), runType: getRunType<LoopUnique>()}),
    value: () => ({mock: createMockDataFn(loopUnique), runType: getRunType(loopUnique)}),
    options: LOOPS,
  },
};

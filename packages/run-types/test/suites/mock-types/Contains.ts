// `contains` on every kind of list.

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

type Digit = 0 | 1 | 2 | 3;
interface RuleNode {
  text: string;
  next?: RuleNode;
}
class RulePoint {
  x = 0;
}
const LOOPS = [{maxRandomItemsLength: 2, maxMockRecursion: 2}];

type ContainsSame = TF.FormattedArray<string[], {contains: string}>;
type ContainsTwice = TF.FormattedArray<string[], {contains: 'x'; minContains: 2}>;
type ContainsCounted = TF.FormattedArray<
  number[],
  {contains: TF.Number<{integer: true; max: 5}>; minContains: 1; maxContains: 2; maxItems: 6}
>;
type ContainsFormat = TF.FormattedArray<string[], {contains: TF.IPv4}>;
type ContainsCard = TF.FormattedArray<string[], {contains: TF.CreditCard}>;
type ContainsTemplate = TF.FormattedArray<string[], {contains: `a${number}`}>;
type ContainsBigint = TF.FormattedArray<bigint[], {contains: TF.BigInt<{min: 0n}>}>;
type ContainsDate = TF.FormattedArray<Date[], {contains: TF.Date<{min: '2020-01-01T00:00:00'}>}>;
type ContainsObject = TF.FormattedArray<{id: number; on?: boolean}[], {contains: {id: number; on?: boolean}}>;
type ContainsOptional = TF.FormattedArray<{a?: number}[], {contains: {a?: number}}>;
type ContainsNarrow = TF.FormattedArray<{kind: string; n: number}[], {contains: {kind: 'a'; n: number}}>;
type ContainsArm = TF.FormattedArray<(string | number)[], {contains: number; minItems: 3}>;
type ContainsObjectArm = TF.FormattedArray<({a: number} | string)[], {contains: {a: number}}>;
type ContainsNode = TF.FormattedArray<RuleNode[], {contains: RuleNode}>;
type ContainsClass = TF.FormattedArray<RulePoint[], {contains: RulePoint}>;
type ContainsMap = TF.FormattedArray<Map<string, Digit>[], {contains: Map<string, Digit>}>;
type ContainsSet = TF.FormattedArray<Set<Digit>[], {contains: Set<Digit>}>;
type ContainsList = TF.FormattedArray<Digit[][], {contains: Digit[]}>;
type ContainsTuple = TF.FormattedArray<[string, number][], {contains: [string, number]}>;
type ContainsRewritten = TF.FormattedArray<string[], {contains: TF.String<{maxLength: 5; transform: {uppercase: true}}>}>;
type ContainsTrimmed = TF.FormattedArray<
  string[],
  {contains: TF.String<{minLength: 1; maxLength: 4; transform: {trim: true}}>; minContains: 2}
>;
type ContainsUnique = TF.FormattedArray<(Digit | string)[], {contains: Digit; minContains: 3; uniqueItems: true; maxItems: 8}>;
type ContainsNone = TF.FormattedArray<(string | number)[], {contains: number; minContains: 0; maxContains: 0; minItems: 2}>;
type ContainsFull = TF.FormattedArray<(string | number)[], {contains: number; minContains: 2; maxItems: 2}>;
type ContainsNoFiller = TF.FormattedArray<{a?: number}[], {contains: {a?: number}; minContains: 0; minItems: 1; maxItems: 4}>;
type ContainsClash = TF.FormattedArray<string[], {contains: number}>;
type ContainsClashFormat = TF.FormattedArray<TF.UUIDv4[], {contains: TF.UUIDv7}>;
type ContainsNever = TF.FormattedArray<string[], {contains: never; minContains: 0}>;
type ContainsNoItem = TF.FormattedArray<never[], {contains: string}>;
type ContainsWider = TF.FormattedArray<{a: number}[], {contains: {a: number; b: string}}>;
type ContainsInner = TF.FormattedArray<{a?: string}[], {contains: {a?: number}; maxItems: 4}>;
type ContainsEither = TF.FormattedArray<{a: string}[], {contains: {a: string} | {b: number}; maxItems: 4}>;
type ContainsInnerClash = TF.FormattedArray<{a: {b: string}}[], {contains: {a: {b: number}}}>;
type ContainsOtherList = TF.FormattedArray<Digit[][], {contains: string[]; maxItems: 4}>;
type ContainsNoDate = TF.FormattedArray<Date[], {contains: {a: string}}>;
type SetSame = TF.FormattedSet<Set<string>, {contains: string}>;
type SetEither = TF.FormattedSet<Set<string>, {contains: string | number; maxItems: 4}>;
type SetFormat = TF.FormattedSet<Set<string>, {contains: TF.IPv4; minContains: 2}>;
type SetOptional = TF.FormattedSet<Set<{a?: number}>, {contains: {a?: number}}>;
type SetCounted = TF.FormattedSet<Set<Digit | string>, {contains: Digit; minContains: 2; maxContains: 3; maxItems: 5}>;
type SetNoRoom = TF.FormattedSet<Set<1 | 2>, {contains: 1; minContains: 2}>;
type MapPair = TF.FormattedMap<Map<string, number>, {contains: [string, number]}>;
type MapFormat = TF.FormattedMap<Map<string, number>, {contains: [string, TF.Number<{integer: true; max: 9}>]; minContains: 2}>;
type MapKey = TF.FormattedMap<Map<string, Digit>, {contains: ['x', Digit]; maxItems: 4}>;
type MapHalves = TF.FormattedMap<Map<Digit, string>, {contains: [number, string]; minContains: 2}>;
type MapInner = TF.FormattedMap<Map<string, {a?: string}>, {contains: [string, {a?: number}]; maxItems: 4}>;
type MapEither = TF.FormattedMap<Map<string, number>, {contains: [string | number, number | string]; maxItems: 4}>;
type MapClash = TF.FormattedMap<Map<string, TF.UUIDv4>, {contains: [string, TF.UUIDv7]}>;
type TupleContains = TF.FormattedArray<[string, Digit], {contains: Digit; minContains: 0; maxContains: 1}>;
type TupleRestContains = TF.FormattedArray<[string, ...(string | number)[]], {contains: number; minContains: 0; maxContains: 1}>;
type TupleMust = TF.FormattedArray<[Digit, Digit], {contains: Digit}>;
type ContainsTwoRules = TF.FormattedArray<
  TF.FormattedArray<string[], {contains: 'x'; maxItems: 6}>,
  {contains: TF.IPv4; minContains: 2}
>;
type ContainsIdClash = TF.FormattedArray<{a: TF.UUIDv4}[], {contains: {a: TF.UUIDv7}}>;
type ContainsPair = TF.FormattedArray<[string, number?][], {contains: [string, number]}>;
type ContainsAnyDate = TF.FormattedArray<TF.Date<{min: '2020-01-01T00:00:00'}>[], {contains: Date}>;
type ContainsNoText = TF.FormattedArray<string[], {contains: TF.Date<{min: '2021-01-01T00:00:00'}>; minContains: 0}>;
type SetUnique = TF.FormattedSet<Set<Digit[]>, {contains: Digit[]; minContains: 2; uniqueItems: true}>;
type MapUnique = TF.FormattedMap<Map<string, Digit[]>, {contains: [string, Digit[]]; minContains: 2; uniqueItems: true}>;
type MapCounted = TF.FormattedMap<Map<string, string | number>, {contains: [string, number]; minContains: 1; maxContains: 2}>;
type ContainsMember = {tags: ContainsTwice; either: ContainsCounted | string};
type ContainsInList = {pets: ContainsObject[]};

const containsSame = [] as ContainsSame;
const containsTwice = [] as ContainsTwice;
const containsCounted = [] as ContainsCounted;
const containsFormat = [] as ContainsFormat;
const containsCard = [] as ContainsCard;
const containsTemplate = [] as ContainsTemplate;
const containsBigint = [] as ContainsBigint;
const containsDate = [] as ContainsDate;
const containsObject = [] as ContainsObject;
const containsOptional = [] as ContainsOptional;
const containsNarrow = [] as ContainsNarrow;
const containsArm = [] as ContainsArm;
const containsObjectArm = [] as ContainsObjectArm;
const containsNode = [] as ContainsNode;
const containsClass = [] as ContainsClass;
const containsMap = [] as ContainsMap;
const containsSet = [] as ContainsSet;
const containsList = [] as ContainsList;
const containsTuple = [] as ContainsTuple;
const containsRewritten = [] as ContainsRewritten;
const containsTrimmed = [] as ContainsTrimmed;
const containsUnique = [] as ContainsUnique;
const containsNone = [] as ContainsNone;
const containsFull = [] as ContainsFull;
const containsNoFiller = [] as ContainsNoFiller;
const containsClash = [] as unknown as ContainsClash;
const containsClashFormat = [] as unknown as ContainsClashFormat;
const containsNever = [] as unknown as ContainsNever;
const containsNoItem = [] as unknown as ContainsNoItem;
const containsWider = [] as unknown as ContainsWider;
const containsInner = [] as unknown as ContainsInner;
const containsEither = [] as ContainsEither;
const containsInnerClash = [] as unknown as ContainsInnerClash;
const containsOtherList = [] as unknown as ContainsOtherList;
const containsNoDate = [] as unknown as ContainsNoDate;
const setSame = new Set() as SetSame;
const setEither = new Set() as SetEither;
const setFormat = new Set() as SetFormat;
const setOptional = new Set() as SetOptional;
const setCounted = new Set() as SetCounted;
const setNoRoom = new Set() as SetNoRoom;
const mapPair = new Map() as MapPair;
const mapFormat = new Map() as MapFormat;
const mapKey = new Map() as MapKey;
const mapHalves = new Map() as MapHalves;
const mapInner = new Map() as unknown as MapInner;
const mapEither = new Map() as MapEither;
const mapClash = new Map() as unknown as MapClash;
const tupleContains = ['x', 1] as TupleContains;
const tupleRestContains = ['x', 1, 2] as TupleRestContains;
const tupleMust = [1, 2] as unknown as TupleMust;
const containsTwoRules = [] as unknown as ContainsTwoRules;
const containsIdClash = [] as unknown as ContainsIdClash;
const containsPair = [] as ContainsPair;
const containsAnyDate = [] as unknown as ContainsAnyDate;
const containsNoText = [] as unknown as ContainsNoText;
const setUnique = new Set() as SetUnique;
const mapUnique = new Map() as MapUnique;
const mapCounted = new Map() as MapCounted;
const containsMember = {tags: [], either: ''} as ContainsMember;
const containsInList = {pets: []} as ContainsInList;

export const CONTAINS: Record<string, MockCase> = {
  contains_same: {
    title: 'a list that contains its own item type',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsSame>(), runType: getRunType<ContainsSame>()}),
    value: () => ({mock: createMockDataFn(containsSame), runType: getRunType(containsSame)}),
    options: LISTS,
  },
  contains_twice: {
    title: 'a literal, twice',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsTwice>(), runType: getRunType<ContainsTwice>()}),
    value: () => ({mock: createMockDataFn(containsTwice), runType: getRunType(containsTwice)}),
    options: LISTS,
  },
  contains_counted: {
    title: 'a bounded count of matches',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsCounted>(), runType: getRunType<ContainsCounted>()}),
    value: () => ({mock: createMockDataFn(containsCounted), runType: getRunType(containsCounted)}),
    options: LISTS,
  },
  contains_format: {
    title: 'a format',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsFormat>(), runType: getRunType<ContainsFormat>()}),
    value: () => ({mock: createMockDataFn(containsFormat), runType: getRunType(containsFormat)}),
    options: LISTS,
  },
  contains_card: {
    title: 'a card number',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsCard>(), runType: getRunType<ContainsCard>()}),
    value: () => ({mock: createMockDataFn(containsCard), runType: getRunType(containsCard)}),
    options: LISTS,
  },
  contains_template: {
    title: 'a template',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsTemplate>(), runType: getRunType<ContainsTemplate>()}),
    value: () => ({mock: createMockDataFn(containsTemplate), runType: getRunType(containsTemplate)}),
    options: LISTS,
  },
  contains_bigint: {
    title: 'a bounded bigint',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsBigint>(), runType: getRunType<ContainsBigint>()}),
    value: () => ({mock: createMockDataFn(containsBigint), runType: getRunType(containsBigint)}),
    options: LISTS,
  },
  contains_date: {
    title: 'a bounded date',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsDate>(), runType: getRunType<ContainsDate>()}),
    value: () => ({mock: createMockDataFn(containsDate), runType: getRunType(containsDate)}),
    options: LISTS,
  },
  contains_object: {
    title: 'an object',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsObject>(), runType: getRunType<ContainsObject>()}),
    value: () => ({mock: createMockDataFn(containsObject), runType: getRunType(containsObject)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_optional: {
    title: 'an object whose only member is optional',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsOptional>(), runType: getRunType<ContainsOptional>()}),
    value: () => ({mock: createMockDataFn(containsOptional), runType: getRunType(containsOptional)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_narrow: {
    title: 'an object narrower than the items',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNarrow>(), runType: getRunType<ContainsNarrow>()}),
    value: () => ({mock: createMockDataFn(containsNarrow), runType: getRunType(containsNarrow)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_arm: {
    title: 'one arm of a union',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsArm>(), runType: getRunType<ContainsArm>()}),
    value: () => ({mock: createMockDataFn(containsArm), runType: getRunType(containsArm)}),
    options: LISTS,
  },
  contains_object_arm: {
    title: 'an object arm of a union',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsObjectArm>(), runType: getRunType<ContainsObjectArm>()}),
    value: () => ({mock: createMockDataFn(containsObjectArm), runType: getRunType(containsObjectArm)}),
    options: LISTS,
  },
  contains_node: {
    title: 'its own node',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNode>(), runType: getRunType<ContainsNode>()}),
    value: () => ({mock: createMockDataFn(containsNode), runType: getRunType(containsNode)}),
    options: LOOPS,
    slow: true,
  },
  contains_class: {
    title: 'a class',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsClass>(), runType: getRunType<ContainsClass>()}),
    value: () => ({mock: createMockDataFn(containsClass), runType: getRunType(containsClass)}),
    options: LISTS,
  },
  contains_map: {
    title: 'a Map',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsMap>(), runType: getRunType<ContainsMap>()}),
    value: () => ({mock: createMockDataFn(containsMap), runType: getRunType(containsMap)}),
    options: LISTS,
    slow: true,
  },
  contains_set: {
    title: 'a Set',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsSet>(), runType: getRunType<ContainsSet>()}),
    value: () => ({mock: createMockDataFn(containsSet), runType: getRunType(containsSet)}),
    options: LISTS,
    slow: true,
  },
  contains_list: {
    title: 'a list',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsList>(), runType: getRunType<ContainsList>()}),
    value: () => ({mock: createMockDataFn(containsList), runType: getRunType(containsList)}),
    options: LISTS,
  },
  contains_tuple: {
    title: 'a tuple',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsTuple>(), runType: getRunType<ContainsTuple>()}),
    value: () => ({mock: createMockDataFn(containsTuple), runType: getRunType(containsTuple)}),
    options: LISTS,
  },
  contains_rewritten: {
    title: 'a rule child with a rewrite',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsRewritten>(), runType: getRunType<ContainsRewritten>()}),
    value: () => ({mock: createMockDataFn(containsRewritten), runType: getRunType(containsRewritten)}),
    options: LISTS,
  },
  contains_trimmed: {
    title: 'a trimmed rule child',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsTrimmed>(), runType: getRunType<ContainsTrimmed>()}),
    value: () => ({mock: createMockDataFn(containsTrimmed), runType: getRunType(containsTrimmed)}),
    options: LISTS,
  },
  contains_unique: {
    title: 'matches and fillers all different',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsUnique>(), runType: getRunType<ContainsUnique>()}),
    value: () => ({mock: createMockDataFn(containsUnique), runType: getRunType(containsUnique)}),
    options: LISTS,
  },
  contains_none: {
    title: 'no match asked',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNone>(), runType: getRunType<ContainsNone>()}),
    value: () => ({mock: createMockDataFn(containsNone), runType: getRunType(containsNone)}),
    options: LISTS,
  },
  contains_full: {
    title: 'no more room than matches',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsFull>(), runType: getRunType<ContainsFull>()}),
    value: () => ({mock: createMockDataFn(containsFull), runType: getRunType(containsFull)}),
    options: LISTS,
  },
  contains_no_filler: {
    title: 'a filler that always matches',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNoFiller>(), runType: getRunType<ContainsNoFiller>()}),
    value: () => ({mock: createMockDataFn(containsNoFiller), runType: getRunType(containsNoFiller)}),
    options: [...MEMBERS, ...LISTS],
    slow: true,
  },
  contains_clash: {
    title: 'a child no item can be',
    throws: true,
    kind: 'array',
    // @mion-downgrade-error format-invalid-params
    static: () => ({mock: createMockDataFn<ContainsClash>(), runType: getRunType<ContainsClash>()}),
    // @mion-downgrade-error format-invalid-params
    value: () => ({mock: createMockDataFn(containsClash), runType: getRunType(containsClash)}),
    options: LISTS,
  },
  contains_clash_format: {
    title: 'two clashing ids',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsClashFormat>(), runType: getRunType<ContainsClashFormat>()}),
    value: () => ({mock: createMockDataFn(containsClashFormat), runType: getRunType(containsClashFormat)}),
    options: LISTS,
  },
  contains_never: {
    title: 'never, not asked',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNever>(), runType: getRunType<ContainsNever>()}),
    value: () => ({mock: createMockDataFn(containsNever), runType: getRunType(containsNever)}),
    options: LISTS,
  },
  contains_no_item: {
    title: 'a list that can only be empty',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNoItem>(), runType: getRunType<ContainsNoItem>()}),
    value: () => ({mock: createMockDataFn(containsNoItem), runType: getRunType(containsNoItem)}),
    options: LISTS,
  },
  contains_wider: {
    title: 'a wider object',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsWider>(), runType: getRunType<ContainsWider>()}),
    value: () => ({mock: createMockDataFn(containsWider), runType: getRunType(containsWider)}),
    options: LISTS,
  },
  contains_inner: {
    title: 'an object that clashes inside',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsInner>(), runType: getRunType<ContainsInner>()}),
    value: () => ({mock: createMockDataFn(containsInner), runType: getRunType(containsInner)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_either: {
    title: 'one object or another',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsEither>(), runType: getRunType<ContainsEither>()}),
    value: () => ({mock: createMockDataFn(containsEither), runType: getRunType(containsEither)}),
    options: LISTS,
  },
  contains_inner_clash: {
    title: 'an object that never fits inside',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsInnerClash>(), runType: getRunType<ContainsInnerClash>()}),
    value: () => ({mock: createMockDataFn(containsInnerClash), runType: getRunType(containsInnerClash)}),
    options: LISTS,
  },
  contains_other_list: {
    title: 'a list of another type',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsOtherList>(), runType: getRunType<ContainsOtherList>()}),
    value: () => ({mock: createMockDataFn(containsOtherList), runType: getRunType(containsOtherList)}),
    options: LISTS,
  },
  contains_no_date: {
    title: 'an object where dates are',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNoDate>(), runType: getRunType<ContainsNoDate>()}),
    value: () => ({mock: createMockDataFn(containsNoDate), runType: getRunType(containsNoDate)}),
    options: LISTS,
  },
  set_same: {
    title: 'a Set that contains its own type',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetSame>(), runType: getRunType<SetSame>()}),
    value: () => ({mock: createMockDataFn(setSame), runType: getRunType(setSame)}),
    options: LISTS,
    slow: true,
  },
  set_either: {
    title: 'a Set of texts that holds a text or a number',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetEither>(), runType: getRunType<SetEither>()}),
    value: () => ({mock: createMockDataFn(setEither), runType: getRunType(setEither)}),
    options: LISTS,
    slow: true,
  },
  set_format: {
    title: 'a Set with a format',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetFormat>(), runType: getRunType<SetFormat>()}),
    value: () => ({mock: createMockDataFn(setFormat), runType: getRunType(setFormat)}),
    options: LISTS,
  },
  set_optional: {
    title: 'a Set of optional members',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetOptional>(), runType: getRunType<SetOptional>()}),
    value: () => ({mock: createMockDataFn(setOptional), runType: getRunType(setOptional)}),
    options: [...MEMBERS, ...LISTS],
    slow: true,
  },
  set_counted: {
    title: 'a Set of digits, counted',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetCounted>(), runType: getRunType<SetCounted>()}),
    value: () => ({mock: createMockDataFn(setCounted), runType: getRunType(setCounted)}),
    options: LISTS,
  },
  set_no_room: {
    title: 'a Set with no room',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetNoRoom>(), runType: getRunType<SetNoRoom>()}),
    value: () => ({mock: createMockDataFn(setNoRoom), runType: getRunType(setNoRoom)}),
    options: LISTS,
  },
  map_pair: {
    title: 'a Map that contains a pair',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapPair>(), runType: getRunType<MapPair>()}),
    value: () => ({mock: createMockDataFn(mapPair), runType: getRunType(mapPair)}),
    options: LISTS,
    slow: true,
  },
  map_format: {
    title: 'a Map pair whose value is a format',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapFormat>(), runType: getRunType<MapFormat>()}),
    value: () => ({mock: createMockDataFn(mapFormat), runType: getRunType(mapFormat)}),
    options: LISTS,
  },
  map_key: {
    title: 'a Map pair with a fixed key',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapKey>(), runType: getRunType<MapKey>()}),
    value: () => ({mock: createMockDataFn(mapKey), runType: getRunType(mapKey)}),
    options: LISTS,
  },
  map_halves: {
    title: 'a Map pair whose halves are redrawn',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapHalves>(), runType: getRunType<MapHalves>()}),
    value: () => ({mock: createMockDataFn(mapHalves), runType: getRunType(mapHalves)}),
    options: LISTS,
    slow: true,
  },
  map_inner: {
    title: 'a Map pair that clashes inside',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapInner>(), runType: getRunType<MapInner>()}),
    value: () => ({mock: createMockDataFn(mapInner), runType: getRunType(mapInner)}),
    options: [...MEMBERS, ...LISTS],
  },
  map_either: {
    title: 'a Map pair of two unions',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapEither>(), runType: getRunType<MapEither>()}),
    value: () => ({mock: createMockDataFn(mapEither), runType: getRunType(mapEither)}),
    options: LISTS,
    slow: true,
  },
  map_clash: {
    title: 'a Map pair with two clashing ids',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapClash>(), runType: getRunType<MapClash>()}),
    value: () => ({mock: createMockDataFn(mapClash), runType: getRunType(mapClash)}),
    options: LISTS,
  },
  tuple_contains: {
    title: 'a tuple within its count of matches',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleContains>(), runType: getRunType<TupleContains>()}),
    value: () => ({mock: createMockDataFn(tupleContains), runType: getRunType(tupleContains)}),
    options: LISTS,
  },
  tuple_rest_contains: {
    title: 'a tuple whose rest may match too often',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleRestContains>(), runType: getRunType<TupleRestContains>()}),
    value: () => ({mock: createMockDataFn(tupleRestContains), runType: getRunType(tupleRestContains)}),
    options: LISTS,
  },
  tuple_must: {
    title: 'a tuple that must hold a match',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleMust>(), runType: getRunType<TupleMust>()}),
    value: () => ({mock: createMockDataFn(tupleMust), runType: getRunType(tupleMust)}),
    options: LISTS,
  },
  contains_two_rules: {
    title: 'two rules on one list',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsTwoRules>(), runType: getRunType<ContainsTwoRules>()}),
    value: () => ({mock: createMockDataFn(containsTwoRules), runType: getRunType(containsTwoRules)}),
    options: LISTS,
  },
  contains_id_clash: {
    title: 'items whose keys clash by id',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsIdClash>(), runType: getRunType<ContainsIdClash>()}),
    value: () => ({mock: createMockDataFn(containsIdClash), runType: getRunType(containsIdClash)}),
    options: LISTS,
  },
  contains_pair: {
    title: 'a pair with an optional half',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsPair>(), runType: getRunType<ContainsPair>()}),
    value: () => ({mock: createMockDataFn(containsPair), runType: getRunType(containsPair)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_any_date: {
    title: 'dates of which one is any date',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsAnyDate>(), runType: getRunType<ContainsAnyDate>()}),
    value: () => ({mock: createMockDataFn(containsAnyDate), runType: getRunType(containsAnyDate)}),
    options: LISTS,
  },
  contains_no_text: {
    title: 'no text is a date',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsNoText>(), runType: getRunType<ContainsNoText>()}),
    value: () => ({mock: createMockDataFn(containsNoText), runType: getRunType(containsNoText)}),
    options: LISTS,
  },
  set_unique: {
    title: 'a Set of lists, all different',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetUnique>(), runType: getRunType<SetUnique>()}),
    value: () => ({mock: createMockDataFn(setUnique), runType: getRunType(setUnique)}),
    options: LISTS,
    slow: true,
  },
  map_unique: {
    title: 'a Map of lists, all different',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapUnique>(), runType: getRunType<MapUnique>()}),
    value: () => ({mock: createMockDataFn(mapUnique), runType: getRunType(mapUnique)}),
    options: LISTS,
    slow: true,
  },
  map_counted: {
    title: 'a Map with a maximum of matches',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapCounted>(), runType: getRunType<MapCounted>()}),
    value: () => ({mock: createMockDataFn(mapCounted), runType: getRunType(mapCounted)}),
    options: LISTS,
  },
  contains_member: {
    title: 'rules in members and unions',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ContainsMember>(), runType: getRunType<ContainsMember>()}),
    value: () => ({mock: createMockDataFn(containsMember), runType: getRunType(containsMember)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_in_list: {
    title: 'rules in lists of lists',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ContainsInList>(), runType: getRunType<ContainsInList>()}),
    value: () => ({mock: createMockDataFn(containsInList), runType: getRunType(containsInList)}),
    options: [...MEMBERS, ...LISTS],
    slow: true,
  },
};

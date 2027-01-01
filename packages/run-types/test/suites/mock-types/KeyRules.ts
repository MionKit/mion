// `patternProperties` and `propertyNames` on every kind of list and object.

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

const SEEDED = {mock: {seed: 1}};

type Digit = 0 | 1 | 2 | 3;
interface RuleNode {
  word: string;
  next?: RuleNode;
}
class RulePet {
  age = 1;
  name = '';
  at?: number;
}
const LOOPS = [{maxRandomItemsLength: 2, maxMockRecursion: 2}];

type PatternList = TF.FormattedObject<(string | number)[], {patternProperties: {'^0$': number}}>;
type PatternListClash = TF.FormattedObject<string[], {patternProperties: {'^1$': number}}>;
type PatternListFormat = TF.FormattedObject<number[], {patternProperties: {'.': TF.Number<{integer: true; max: 9}>}}>;
type PatternListContains = TF.FormattedObject<
  TF.FormattedArray<(string | number)[], {contains: number; maxItems: 5}>,
  {patternProperties: {'^[02]$': string}}
>;
type PatternListUnique = TF.FormattedObject<
  TF.FormattedArray<(Digit | string)[], {uniqueItems: true; maxItems: 5}>,
  {patternProperties: {'^[012]$': Digit}}
>;
type NamedList = TF.FormattedObject<string[], {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedListNone = TF.FormattedObject<string[], {propertyNames: TF.String<{minLength: 2}>}>;
type PatternTuple = TF.FormattedObject<[string | number, string], {patternProperties: {'^0$': number}}>;
type PatternTupleClash = TF.FormattedObject<[string, number], {patternProperties: {'^0$': number}}>;
type PatternTupleRest = TF.FormattedObject<[string, ...(string | number)[]], {patternProperties: {'^[12]$': number}}>;
type NamedTupleRefused = TF.FormattedObject<[string, string], {propertyNames: '0'}>;
type NamedTupleRest = TF.FormattedObject<[string, ...string[]], {propertyNames: '0' | '1'}>;
type PatternDeclared = TF.FormattedObject<{at: string | number; b: string}, {patternProperties: {'^a': number}}>;
type PatternOptional = TF.FormattedObject<{a?: number; b: string}, {patternProperties: {'^a': TF.Integer}}>;
type PatternBase = TF.FormattedObject<{a: TF.Number<{integer: true; min: 0}>; b: string}, {patternProperties: {'^a': number}}>;
type PatternTwo = TF.FormattedObject<{ab: string | number}, {patternProperties: {'^a': number; b$: TF.Integer}}>;
type PatternExtra = TF.FormattedObject<{n: number}, {patternProperties: {'^x_': string; '^y_': boolean}}>;
type PatternExtraMax = TF.FormattedObject<{n: number}, {maxProperties: 1; patternProperties: {'^x_': string}}>;
type PatternClosed = TF.FormattedObject<
  {n: number},
  {closed: ['n']; closedPatterns: ['^x_']; patternProperties: {'^x_': string}}
>;
type PatternClash = TF.FormattedObject<{a: string}, {patternProperties: {'^a': number}}>;
type PatternClashOptional = TF.FormattedObject<{a?: string; b: string}, {patternProperties: {'^a': number}}>;
type PatternNever = TF.FormattedObject<{a?: string; b: string}, {patternProperties: {'^a': never}}>;
type PatternClass = TF.FormattedObject<RulePet, {patternProperties: {'^a': TF.Integer}}>;
type PatternRecord = TF.FormattedObject<Record<string, string | number>, {patternProperties: {'^key0$': number}}>;
type PatternRecordOwn = TF.FormattedObject<
  {name: string; [key: string]: string | number},
  {patternProperties: {'^key': number; '^n': string}}
>;
type PatternInner = TF.FormattedObject<{x?: {a?: string}; y: number}, {patternProperties: {'^x': {a?: number}}}>;
type PatternListInner = TF.FormattedObject<{a?: string}[], {patternProperties: {'^0$': {a?: number}}}>;
type PatternTupleInner = TF.FormattedObject<[{a?: string}, number], {patternProperties: {'^0$': {a?: number}}}>;
type PatternExtraClash = TF.FormattedObject<{n: number}, {patternProperties: {'^xy$': {a?: string}; '^(xy)$': {a?: number}}}>;
type PatternObject = TF.FormattedObject<object, {patternProperties: {'^a': number}}>;
type PatternEmpty = TF.FormattedObject<{}, {patternProperties: {'^a': number; '^b': {c?: string}}}>;
type PatternNode = TF.FormattedObject<{v: string}, {patternProperties: {'^n': RuleNode}}>;
type NamedRecord = TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedCards = TF.FormattedObject<Record<string, number>, {propertyNames: TF.CreditCard}>;
type NamedListed = TF.FormattedObject<Record<string, number>, {propertyNames: 'a' | 'b' | '1' | '01'}>;
type NamedRewritten = TF.FormattedObject<
  Record<string, Digit>,
  {propertyNames: TF.String<{minLength: 2; maxLength: 3; transform: {uppercase: true}}>}
>;
type NamedNever = TF.FormattedObject<Record<string, number>, {propertyNames: never}>;
type NamedPatterns = TF.FormattedObject<
  Record<string, string | number>,
  {minProperties: 2; maxProperties: 5; propertyNames: TF.String<{maxLength: 6}>; patternProperties: {'^key': number}}
>;
type NamedDeclared = TF.FormattedObject<{a: string; b?: number}, {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedRefused = TF.FormattedObject<{ab: string}, {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedOptional = TF.FormattedObject<{a: string; long?: number}, {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedObject = TF.FormattedObject<object, {propertyNames: TF.String<{maxLength: 1}>}>;
type NamedNumbers = TF.FormattedObject<{b: string; [key: number]: string}, {propertyNames: TF.String<{maxLength: 3}>}>;
type NamedListContains = TF.FormattedObject<
  TF.FormattedArray<(string | number)[], {contains: number; minContains: 2; maxItems: 4}>,
  {propertyNames: '0'}
>;
type NamedListFillers = TF.FormattedObject<
  TF.FormattedArray<(string | number)[], {contains: number; minContains: 0; minItems: 2}>,
  {propertyNames: '0'}
>;
type PatternTupleEnd = TF.FormattedObject<[...number[], string, boolean], {patternProperties: {'^1$': string | boolean}}>;
type PatternOwnType = TF.FormattedObject<{a: string | number}, {patternProperties: {'^a': string | number; a$: number}}>;
type PatternTwice = TF.FormattedObject<{ab?: string; n: number}, {patternProperties: {'^a': 'x' | 'y'; b$: 'x' | 'y'}}>;
type PatternLists = TF.FormattedObject<{a: Digit[][]; b: string}, {patternProperties: {'^a': Digit[][]}}>;
type PatternRestLists = TF.FormattedObject<[string, ...Digit[][]], {patternProperties: {'^[12]$': Digit[]}}>;
type PatternEscaped = TF.FormattedObject<{'"/\\': string | number; n: number}, {patternProperties: {'^\"/\\\\$': number}}>;
type PatternNumbers = TF.FormattedObject<{n: string; [key: number]: string}, {patternProperties: {'^n$': string; '^1$': string}}>;
type RulesInside = {one: PatternDeclared; many: PatternExtra[]; either: PatternClash | null};

const patternList = [] as PatternList;
const patternListClash = [] as unknown as PatternListClash;
const patternListFormat = [] as PatternListFormat;
const patternListContains = [] as PatternListContains;
const patternListUnique = [] as PatternListUnique;
const namedList = [] as NamedList;
const namedListNone = [] as NamedListNone;
const patternTuple = [1, 'x'] as PatternTuple;
const patternTupleClash = ['x', 1] as unknown as PatternTupleClash;
const patternTupleRest = ['x'] as PatternTupleRest;
const namedTupleRefused = ['x', 'y'] as unknown as NamedTupleRefused;
const namedTupleRest = ['x'] as NamedTupleRest;
const patternDeclared = {at: 1, b: 'x'} as PatternDeclared;
const patternOptional = {b: 'x'} as PatternOptional;
const patternBase = {a: 1, b: 'x'} as PatternBase;
const patternTwo = {ab: 1} as PatternTwo;
const patternExtra = {n: 1} as PatternExtra;
const patternExtraMax = {n: 1} as PatternExtraMax;
const patternClosed = {n: 1} as PatternClosed;
const patternClash = {a: 'x'} as unknown as PatternClash;
const patternClashOptional = {b: 'x'} as PatternClashOptional;
const patternNever = {b: 'x'} as PatternNever;
const patternClass = new RulePet() as PatternClass;
const patternRecord = {} as PatternRecord;
const patternRecordOwn = {name: 'x'} as PatternRecordOwn;
const patternInner = {y: 1} as unknown as PatternInner;
const patternListInner = [] as unknown as PatternListInner;
const patternTupleInner = [{}, 1] as unknown as PatternTupleInner;
const patternExtraClash = {n: 1} as PatternExtraClash;
const patternObject = {} as PatternObject;
const patternEmpty = {} as PatternEmpty;
const patternNode = {v: 'x'} as PatternNode;
const namedRecord = {} as NamedRecord;
const namedCards = {} as NamedCards;
const namedListed = {} as NamedListed;
const namedRewritten = {} as NamedRewritten;
const namedNever = {} as unknown as NamedNever;
const namedPatterns = {} as NamedPatterns;
const namedDeclared = {a: 'x'} as NamedDeclared;
const namedRefused = {ab: 'x'} as unknown as NamedRefused;
const namedOptional = {a: 'x'} as NamedOptional;
const namedObject = {} as NamedObject;
const namedNumbers = {b: 'x'} as NamedNumbers;
const namedListContains = [] as unknown as NamedListContains;
const namedListFillers = [] as unknown as NamedListFillers;
const patternTupleEnd = ['x', true] as PatternTupleEnd;
const patternOwnType = {a: 1} as PatternOwnType;
const patternTwice = {n: 1} as PatternTwice;
const patternLists = {a: [], b: 'x'} as PatternLists;
const patternRestLists = ['x'] as PatternRestLists;
const patternEscaped = {'"/\\': 1, n: 1} as PatternEscaped;
const patternNumbers = {n: 'x'} as PatternNumbers;
const rulesInside = {one: {at: 1, b: 'x'}, many: [], either: null} as RulesInside;

// A literal seed at a call fixes the sample keys the build draws for a pattern that allows several.
export const KEY_RULES: Record<string, MockCase> = {
  pattern_list: {
    title: 'a list with a pattern',
    kind: 'array',
    static: () => ({mock: createMockDataFn<PatternList>(), runType: getRunType<PatternList>()}),
    value: () => ({mock: createMockDataFn(patternList), runType: getRunType(patternList)}),
    options: LISTS,
  },
  pattern_list_clash: {
    title: 'a list whose pattern no item can meet',
    kind: 'array',
    static: () => ({mock: createMockDataFn<PatternListClash>(), runType: getRunType<PatternListClash>()}),
    value: () => ({mock: createMockDataFn(patternListClash), runType: getRunType(patternListClash)}),
    options: LISTS,
  },
  pattern_list_format: {
    title: 'a list with a format under every index',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<PatternListFormat>(undefined, SEEDED),
      runType: getRunType<PatternListFormat>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternListFormat, SEEDED),
      runType: getRunType(patternListFormat),
    }),
    options: LISTS,
  },
  pattern_list_contains: {
    title: 'a list with a pattern and a match',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<PatternListContains>(undefined, SEEDED),
      runType: getRunType<PatternListContains>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternListContains, SEEDED),
      runType: getRunType(patternListContains),
    }),
    options: LISTS,
  },
  pattern_list_unique: {
    title: 'a unique list with a pattern',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<PatternListUnique>(undefined, SEEDED),
      runType: getRunType<PatternListUnique>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternListUnique, SEEDED),
      runType: getRunType(patternListUnique),
    }),
    options: LISTS,
  },
  named_list: {
    title: 'a list with short index names',
    kind: 'array',
    static: () => ({mock: createMockDataFn<NamedList>(), runType: getRunType<NamedList>()}),
    value: () => ({mock: createMockDataFn(namedList), runType: getRunType(namedList)}),
    options: [...LISTS, {arrayLength: 12}],
  },
  named_list_none: {
    title: 'a list whose indexes all fail',
    kind: 'array',
    static: () => ({mock: createMockDataFn<NamedListNone>(), runType: getRunType<NamedListNone>()}),
    value: () => ({mock: createMockDataFn(namedListNone), runType: getRunType(namedListNone)}),
    options: LISTS,
  },
  pattern_tuple: {
    title: 'a tuple with a pattern',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternTuple>(), runType: getRunType<PatternTuple>()}),
    value: () => ({mock: createMockDataFn(patternTuple), runType: getRunType(patternTuple)}),
    options: LISTS,
  },
  pattern_tuple_clash: {
    title: 'a tuple whose slot meets no pattern',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternTupleClash>(), runType: getRunType<PatternTupleClash>()}),
    value: () => ({mock: createMockDataFn(patternTupleClash), runType: getRunType(patternTupleClash)}),
    options: LISTS,
  },
  pattern_tuple_rest: {
    title: 'a tuple whose rest meets a pattern',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<PatternTupleRest>(undefined, SEEDED),
      runType: getRunType<PatternTupleRest>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternTupleRest, SEEDED),
      runType: getRunType(patternTupleRest),
    }),
    options: LISTS,
  },
  named_tuple_refused: {
    title: 'a tuple whose names refuse a slot',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedTupleRefused>(), runType: getRunType<NamedTupleRefused>()}),
    value: () => ({mock: createMockDataFn(namedTupleRefused), runType: getRunType(namedTupleRefused)}),
    options: LISTS,
  },
  named_tuple_rest: {
    title: 'a tuple whose names cut the rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedTupleRest>(), runType: getRunType<NamedTupleRest>()}),
    value: () => ({mock: createMockDataFn(namedTupleRest), runType: getRunType(namedTupleRest)}),
    options: LISTS,
  },
  pattern_declared: {
    title: 'declared keys under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternDeclared>(), runType: getRunType<PatternDeclared>()}),
    value: () => ({mock: createMockDataFn(patternDeclared), runType: getRunType(patternDeclared)}),
    options: MEMBERS,
  },
  pattern_optional: {
    title: 'a declared optional key under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternOptional>(), runType: getRunType<PatternOptional>()}),
    value: () => ({mock: createMockDataFn(patternOptional), runType: getRunType(patternOptional)}),
    options: MEMBERS,
  },
  pattern_base: {
    title: 'a declared key with a format of its own',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternBase>(), runType: getRunType<PatternBase>()}),
    value: () => ({mock: createMockDataFn(patternBase), runType: getRunType(patternBase)}),
    options: MEMBERS,
  },
  pattern_two: {
    title: 'one key under two patterns',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternTwo>(), runType: getRunType<PatternTwo>()}),
    value: () => ({mock: createMockDataFn(patternTwo), runType: getRunType(patternTwo)}),
    options: MEMBERS,
  },
  pattern_extra: {
    title: 'extra keys of two patterns',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternExtra>(), runType: getRunType<PatternExtra>()}),
    value: () => ({mock: createMockDataFn(patternExtra), runType: getRunType(patternExtra)}),
    options: MEMBERS,
  },
  pattern_extra_max: {
    title: 'extra keys with no room',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternExtraMax>(), runType: getRunType<PatternExtraMax>()}),
    value: () => ({mock: createMockDataFn(patternExtraMax), runType: getRunType(patternExtraMax)}),
    options: MEMBERS,
  },
  pattern_closed: {
    title: 'extra keys with closed names',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternClosed>(), runType: getRunType<PatternClosed>()}),
    value: () => ({mock: createMockDataFn(patternClosed), runType: getRunType(patternClosed)}),
    options: MEMBERS,
  },
  pattern_clash: {
    title: 'a key no value fits',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternClash>(), runType: getRunType<PatternClash>()}),
    value: () => ({mock: createMockDataFn(patternClash), runType: getRunType(patternClash)}),
    options: MEMBERS,
  },
  pattern_clash_optional: {
    title: 'an optional key no value fits',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternClashOptional>(), runType: getRunType<PatternClashOptional>()}),
    value: () => ({mock: createMockDataFn(patternClashOptional), runType: getRunType(patternClashOptional)}),
    options: MEMBERS,
  },
  pattern_never: {
    title: 'never under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternNever>(), runType: getRunType<PatternNever>()}),
    value: () => ({mock: createMockDataFn(patternNever), runType: getRunType(patternNever)}),
    options: MEMBERS,
  },
  pattern_class: {
    title: 'a class under a pattern',
    kind: 'class',
    static: () => ({mock: createMockDataFn<PatternClass>(), runType: getRunType<PatternClass>()}),
    value: () => ({mock: createMockDataFn(patternClass), runType: getRunType(patternClass)}),
    options: MEMBERS,
  },
  pattern_record: {
    title: 'a record with a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternRecord>(), runType: getRunType<PatternRecord>()}),
    value: () => ({mock: createMockDataFn(patternRecord), runType: getRunType(patternRecord)}),
    options: LISTS,
  },
  pattern_record_own: {
    title: 'a record with an own key under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternRecordOwn>(), runType: getRunType<PatternRecordOwn>()}),
    value: () => ({mock: createMockDataFn(patternRecordOwn), runType: getRunType(patternRecordOwn)}),
    options: LISTS,
  },
  pattern_inner: {
    title: 'an object that clashes inside a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternInner>(), runType: getRunType<PatternInner>()}),
    value: () => ({mock: createMockDataFn(patternInner), runType: getRunType(patternInner)}),
    options: MEMBERS,
  },
  pattern_list_inner: {
    title: 'a list item that clashes inside a pattern',
    kind: 'array',
    static: () => ({mock: createMockDataFn<PatternListInner>(), runType: getRunType<PatternListInner>()}),
    value: () => ({mock: createMockDataFn(patternListInner), runType: getRunType(patternListInner)}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_tuple_inner: {
    title: 'a tuple slot that clashes inside a pattern',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternTupleInner>(), runType: getRunType<PatternTupleInner>()}),
    value: () => ({mock: createMockDataFn(patternTupleInner), runType: getRunType(patternTupleInner)}),
    options: MEMBERS,
  },
  pattern_extra_clash: {
    title: 'extra keys of two clashing patterns',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternExtraClash>(), runType: getRunType<PatternExtraClash>()}),
    value: () => ({mock: createMockDataFn(patternExtraClash), runType: getRunType(patternExtraClash)}),
    options: MEMBERS,
  },
  pattern_object: {
    title: 'object under a pattern',
    kind: 'object',
    static: () => ({mock: createMockDataFn<PatternObject>(), runType: getRunType<PatternObject>()}),
    value: () => ({mock: createMockDataFn(patternObject), runType: getRunType(patternObject)}),
  },
  pattern_empty: {
    title: '{} under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternEmpty>(), runType: getRunType<PatternEmpty>()}),
    value: () => ({mock: createMockDataFn(patternEmpty), runType: getRunType(patternEmpty)}),
    options: MEMBERS,
  },
  pattern_node: {
    title: 'a circular pattern value',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternNode>(), runType: getRunType<PatternNode>()}),
    value: () => ({mock: createMockDataFn(patternNode), runType: getRunType(patternNode)}),
    options: LOOPS,
  },
  named_record: {
    title: 'a record with short names',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedRecord>(), runType: getRunType<NamedRecord>()}),
    value: () => ({mock: createMockDataFn(namedRecord), runType: getRunType(namedRecord)}),
    options: LISTS,
  },
  named_cards: {
    title: 'a record with card names',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedCards>(), runType: getRunType<NamedCards>()}),
    value: () => ({mock: createMockDataFn(namedCards), runType: getRunType(namedCards)}),
    options: LISTS,
  },
  named_listed: {
    title: 'a record with listed names',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedListed>(), runType: getRunType<NamedListed>()}),
    value: () => ({mock: createMockDataFn(namedListed), runType: getRunType(namedListed)}),
    options: LISTS,
  },
  named_rewritten: {
    title: 'a record with uppercase names',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedRewritten>(), runType: getRunType<NamedRewritten>()}),
    value: () => ({mock: createMockDataFn(namedRewritten), runType: getRunType(namedRewritten)}),
    options: LISTS,
  },
  named_never: {
    title: 'a record no name fits',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedNever>(), runType: getRunType<NamedNever>()}),
    value: () => ({mock: createMockDataFn(namedNever), runType: getRunType(namedNever)}),
    options: LISTS,
  },
  named_patterns: {
    title: 'names, patterns and counts at once',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedPatterns>(), runType: getRunType<NamedPatterns>()}),
    value: () => ({mock: createMockDataFn(namedPatterns), runType: getRunType(namedPatterns)}),
    options: LISTS,
    slow: true,
  },
  named_declared: {
    title: 'declared keys the names accept',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedDeclared>(), runType: getRunType<NamedDeclared>()}),
    value: () => ({mock: createMockDataFn(namedDeclared), runType: getRunType(namedDeclared)}),
    options: MEMBERS,
  },
  named_refused: {
    title: 'a declared key the names refuse',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedRefused>(), runType: getRunType<NamedRefused>()}),
    value: () => ({mock: createMockDataFn(namedRefused), runType: getRunType(namedRefused)}),
    options: MEMBERS,
  },
  named_optional: {
    title: 'an optional key the names refuse',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedOptional>(), runType: getRunType<NamedOptional>()}),
    value: () => ({mock: createMockDataFn(namedOptional), runType: getRunType(namedOptional)}),
    options: MEMBERS,
  },
  named_object: {
    title: 'object with short names',
    kind: 'object',
    static: () => ({mock: createMockDataFn<NamedObject>(), runType: getRunType<NamedObject>()}),
    value: () => ({mock: createMockDataFn(namedObject), runType: getRunType(namedObject)}),
  },
  named_numbers: {
    title: 'index keys that are no text order',
    refused: '`propertyNames` draws text keys for a number index',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedNumbers>(), runType: getRunType<NamedNumbers>()}),
    value: () => ({mock: createMockDataFn(namedNumbers), runType: getRunType(namedNumbers)}),
    options: LISTS,
  },
  named_list_contains: {
    title: 'a match with no index left',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<NamedListContains>(), runType: getRunType<NamedListContains>()}),
    value: () => ({mock: createMockDataFn(namedListContains), runType: getRunType(namedListContains)}),
    options: LISTS,
  },
  named_list_fillers: {
    title: 'fillers with too few indexes',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<NamedListFillers>(), runType: getRunType<NamedListFillers>()}),
    value: () => ({mock: createMockDataFn(namedListFillers), runType: getRunType(namedListFillers)}),
    options: LISTS,
  },
  pattern_tuple_end: {
    title: 'two slots after a rest',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternTupleEnd>(), runType: getRunType<PatternTupleEnd>()}),
    value: () => ({mock: createMockDataFn(patternTupleEnd), runType: getRunType(patternTupleEnd)}),
    options: LISTS,
  },
  pattern_own_type: {
    title: 'a pattern of the type itself beside another',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternOwnType>(), runType: getRunType<PatternOwnType>()}),
    value: () => ({mock: createMockDataFn(patternOwnType), runType: getRunType(patternOwnType)}),
    options: MEMBERS,
  },
  pattern_twice: {
    title: 'two patterns of one type',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternTwice>(), runType: getRunType<PatternTwice>()}),
    value: () => ({mock: createMockDataFn(patternTwice), runType: getRunType(patternTwice)}),
    options: MEMBERS,
  },
  pattern_lists: {
    title: 'lists in lists under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternLists>(), runType: getRunType<PatternLists>()}),
    value: () => ({mock: createMockDataFn(patternLists), runType: getRunType(patternLists)}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_rest_lists: {
    title: 'lists in a rest under a pattern',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<PatternRestLists>(undefined, SEEDED),
      runType: getRunType<PatternRestLists>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternRestLists, SEEDED),
      runType: getRunType(patternRestLists),
    }),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_escaped: {
    title: 'a pattern of quotes and slashes',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternEscaped>(), runType: getRunType<PatternEscaped>()}),
    value: () => ({mock: createMockDataFn(patternEscaped), runType: getRunType(patternEscaped)}),
    options: MEMBERS,
  },
  pattern_numbers: {
    title: 'added number keys under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternNumbers>(), runType: getRunType<PatternNumbers>()}),
    value: () => ({mock: createMockDataFn(patternNumbers), runType: getRunType(patternNumbers)}),
    options: [...MEMBERS, ...LISTS],
  },
  rules_inside: {
    title: 'key rules in members, lists and unions',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<RulesInside>(), runType: getRunType<RulesInside>()}),
    value: () => ({mock: createMockDataFn(rulesInside), runType: getRunType(rulesInside)}),
    options: [...MEMBERS, ...LISTS],
  },
};

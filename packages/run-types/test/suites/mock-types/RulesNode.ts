// Rules on types scriptc refuses in a test file, so no native suite reads them.

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {MockCase} from '../../util/mockCase.ts';

const SEEDED = {mock: {seed: 1}};

type Digit = 0 | 1 | 2 | 3;
type Mixed = string | number;
const shortText: MockOptions = {...defaultMockOptions, maxRandomStringLength: 2};
const longText: MockOptions = {...defaultMockOptions, maxRandomStringLength: 90};
type ContainsClashing = TF.FormattedArray<string[], {contains: number}>;
declare const ruleTag: unique symbol;
class RuleBox {
  age = 1;
  born?: Date;
  go() {}
}

type PatternMethod = TF.FormattedObject<{a?: number; run(): void}, {patternProperties: {'^(a|r)': number}}>;
type NamedMethod = TF.FormattedObject<{a: number; run(): void}, {propertyNames: TF.String<{maxLength: 1}>}>;
type PatternSymbol = TF.FormattedObject<{[ruleTag]?: string; a: number}, {patternProperties: {'^b': string}}>;
type PatternReadonly = TF.FormattedObject<
  {readonly a: string | number; readonly b?: string},
  {patternProperties: {'^a': number}}
>;
type PatternOrder = TF.FormattedObject<
  {'01': Mixed; b: Mixed; 4294967295: Mixed; '-1': Mixed; 3: Mixed; 1?: Mixed},
  {patternProperties: {'^.': number}}
>;
type NamedOrder = TF.FormattedObject<
  {'01'?: Digit; b?: Digit; 3?: Digit; 1?: Digit; [key: string]: Digit | undefined},
  {propertyNames: TF.String<{maxLength: 1}>}
>;
type PatternInherited = TF.FormattedObject<{toString?: any; n: number}, {patternProperties: {'^to': string}}>;
type PatternProto = TF.FormattedObject<{['__proto__']: Digit; b?: Digit}, {patternProperties: {'^(_|b)': number}}>;
type NamedRestFirst = TF.FormattedObject<[...string[], number], {propertyNames: '0' | '1'}>;
type PatternSlotOptional = TF.FormattedObject<
  [string, (string | number)?, ...(string | number)[]],
  {patternProperties: {'^1$': number}}
>;
type PatternSlotClash = TF.FormattedObject<[string, string?], {patternProperties: {'^1$': number}}>;
type NamedSlots = TF.FormattedObject<[Digit?, Digit?, Digit?], {propertyNames: '0'}>;
type TupleOptionalContains = TF.FormattedArray<[Digit?, string?], {contains: string; minContains: 0; maxContains: 1}>;
type ContainsOtherSet = TF.FormattedArray<Set<string>[], {contains: Set<Digit>; maxItems: 4}>;
type SetInner = TF.FormattedSet<Set<{a?: string}>, {contains: {a?: number}; maxItems: 4}>;
type ContainsAny = TF.FormattedArray<any[], {contains: number; minContains: 2}>;
type ContainsRecord = TF.FormattedArray<unknown[], {contains: Record<string, number>}>;
type ContainsUnknown = TF.FormattedArray<string[], {contains: unknown}>;
type MapUnknown = TF.FormattedMap<Map<string, {a?: number}>, {contains: [unknown, {a?: number}]}>;
type RuleFallback = ContainsClashing | {a: 1};
type PatternUnknown = TF.FormattedObject<{a: {a?: number}}, {patternProperties: {'^a': unknown; '^b': any}}>;
type ContainsDay = TF.FormattedArray<TF.StringDate<{format: 'DD-MM-YYYY'}>[], {contains: TF.StringDate<{format: 'DD-MM-YYYY'}>}>;
type NamedDays = TF.FormattedObject<Record<string, number>, {propertyNames: TF.StringDate<{format: 'DD-MM-YYYY'}>}>;
type PatternTemplate = TF.FormattedObject<{[key: `id-${number}`]: Mixed}, {patternProperties: {'^id-[1-4]': number}}>;
type NamedClosed = TF.FormattedObject<
  {[key: string]: Digit},
  {closed: ['key0', 'key1']; closedPatterns: ['^k.y3$']; propertyNames: TF.String<{pattern: {source: '^key[013]$'; flags: ''}}>}
>;
type ContainsTemplateRecord = TF.FormattedArray<unknown[], {contains: Record<`a${string}`, number>}>;
type PatternSlotOptions = TF.FormattedObject<[string, ...string[]], {patternProperties: {'^[01]$': string}}>;
type NamedClass = TF.FormattedObject<RuleBox, {propertyNames: TF.String<{maxLength: 3}>}>;

const patternMethod = {run() {}} as PatternMethod;
const namedMethod = {a: 1, run() {}} as NamedMethod;
const patternSymbol = {a: 1} as PatternSymbol;
const patternReadonly = {a: 1} as PatternReadonly;
const patternOrder = {'01': 1, b: 1, 4294967295: 1, '-1': 1, 3: 1} as PatternOrder;
const namedOrder = {} as NamedOrder;
const patternInherited = {n: 1} as PatternInherited;
const patternProto = {b: 1} as unknown as PatternProto;
const namedRestFirst = [1] as NamedRestFirst;
const patternSlotOptional = ['x'] as PatternSlotOptional;
const patternSlotClash = ['x'] as PatternSlotClash;
const namedSlots = [] as NamedSlots;
const tupleOptionalContains = [] as TupleOptionalContains;
const containsOtherSet = [] as unknown as ContainsOtherSet;
const setInner = new Set() as unknown as SetInner;
const containsAny = [] as ContainsAny;
const containsRecord = [] as ContainsRecord;
const containsUnknown = [] as ContainsUnknown;
const mapUnknown = new Map() as MapUnknown;
const ruleFallback = {a: 1} as RuleFallback;
const patternUnknown = {a: {}} as PatternUnknown;
const containsDay = [] as ContainsDay;
const namedDays = {} as NamedDays;
const patternTemplate = {} as PatternTemplate;
const namedClosed = {} as NamedClosed;
const containsTemplateRecord = [] as ContainsTemplateRecord;
const patternSlotOptions = ['x'] as PatternSlotOptions;
const namedClass = new RuleBox() as NamedClass;

// A literal seed at a call fixes the sample keys the build draws for a pattern that allows several.
export const RULES_NODE: Record<string, MockCase> = {
  pattern_method: {
    title: 'a method under a pattern',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternMethod>(undefined, SEEDED),
      runType: getRunType<PatternMethod>(),
    }),
    value: () => ({mock: createMockDataFn(patternMethod, SEEDED), runType: getRunType(patternMethod)}),
    options: MEMBERS,
  },
  named_method: {
    title: 'a method the names refuse',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedMethod>(), runType: getRunType<NamedMethod>()}),
    value: () => ({mock: createMockDataFn(namedMethod), runType: getRunType(namedMethod)}),
    options: MEMBERS,
  },
  pattern_symbol: {
    title: 'a symbol key beside a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternSymbol>(), runType: getRunType<PatternSymbol>()}),
    value: () => ({mock: createMockDataFn(patternSymbol), runType: getRunType(patternSymbol)}),
    options: MEMBERS,
  },
  pattern_readonly: {
    title: 'a readonly key under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternReadonly>(), runType: getRunType<PatternReadonly>()}),
    value: () => ({mock: createMockDataFn(patternReadonly), runType: getRunType(patternReadonly)}),
    options: MEMBERS,
  },
  pattern_order: {
    title: 'number-like keys in JavaScript order',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternOrder>(undefined, SEEDED),
      runType: getRunType<PatternOrder>(),
    }),
    value: () => ({mock: createMockDataFn(patternOrder, SEEDED), runType: getRunType(patternOrder)}),
    options: MEMBERS,
  },
  named_order: {
    title: 'names over number-like keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedOrder>(), runType: getRunType<NamedOrder>()}),
    value: () => ({mock: createMockDataFn(namedOrder), runType: getRunType(namedOrder)}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_inherited: {
    title: 'an inherited name under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternInherited>(), runType: getRunType<PatternInherited>()}),
    value: () => ({mock: createMockDataFn(patternInherited), runType: getRunType(patternInherited)}),
    options: MEMBERS,
  },
  pattern_proto: {
    title: 'a key JavaScript keeps for itself',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternProto>(undefined, SEEDED),
      runType: getRunType<PatternProto>(),
    }),
    value: () => ({mock: createMockDataFn(patternProto, SEEDED), runType: getRunType(patternProto)}),
    options: MEMBERS,
  },
  named_rest_first: {
    title: 'a list whose rest is refused before fixed slots',
    throws: true,
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedRestFirst>(), runType: getRunType<NamedRestFirst>()}),
    value: () => ({mock: createMockDataFn(namedRestFirst), runType: getRunType(namedRestFirst)}),
    options: LISTS,
  },
  pattern_slot_optional: {
    title: 'an optional slot under a pattern',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternSlotOptional>(), runType: getRunType<PatternSlotOptional>()}),
    value: () => ({mock: createMockDataFn(patternSlotOptional), runType: getRunType(patternSlotOptional)}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_slot_clash: {
    title: 'an optional slot no value fits',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternSlotClash>(), runType: getRunType<PatternSlotClash>()}),
    value: () => ({mock: createMockDataFn(patternSlotClash), runType: getRunType(patternSlotClash)}),
    options: MEMBERS,
  },
  named_slots: {
    title: 'only optional slots with names',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedSlots>(), runType: getRunType<NamedSlots>()}),
    value: () => ({mock: createMockDataFn(namedSlots), runType: getRunType(namedSlots)}),
    options: MEMBERS,
  },
  tuple_optional_contains: {
    title: 'a tuple of optional slots that may match',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleOptionalContains>(), runType: getRunType<TupleOptionalContains>()}),
    value: () => ({mock: createMockDataFn(tupleOptionalContains), runType: getRunType(tupleOptionalContains)}),
    options: MEMBERS,
  },
  contains_other_set: {
    title: 'a Set of another type',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsOtherSet>(), runType: getRunType<ContainsOtherSet>()}),
    value: () => ({mock: createMockDataFn(containsOtherSet), runType: getRunType(containsOtherSet)}),
    options: LISTS,
  },
  set_inner: {
    title: 'a Set of objects that clash inside',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetInner>(), runType: getRunType<SetInner>()}),
    value: () => ({mock: createMockDataFn(setInner), runType: getRunType(setInner)}),
    options: [...MEMBERS, ...LISTS],
  },
  contains_any: {
    title: 'any and unknown',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsAny>(), runType: getRunType<ContainsAny>()}),
    value: () => ({mock: createMockDataFn(containsAny), runType: getRunType(containsAny)}),
    options: LISTS,
  },
  contains_record: {
    title: 'unknown that contains a record',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsRecord>(), runType: getRunType<ContainsRecord>()}),
    value: () => ({mock: createMockDataFn(containsRecord), runType: getRunType(containsRecord)}),
    options: LISTS,
  },
  contains_unknown: {
    title: 'a child that takes anything',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsUnknown>(), runType: getRunType<ContainsUnknown>()}),
    value: () => ({mock: createMockDataFn(containsUnknown), runType: getRunType(containsUnknown)}),
    options: LISTS,
  },
  map_unknown: {
    title: 'a Map pair with an unknown half',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapUnknown>(), runType: getRunType<MapUnknown>()}),
    value: () => ({mock: createMockDataFn(mapUnknown), runType: getRunType(mapUnknown)}),
    options: [...MEMBERS, ...LISTS],
    slow: true,
  },
  rule_fallback: {
    title: 'a union with a fallback arm',
    kind: 'union',
    // @mion-downgrade-error format-invalid-params
    static: () => ({mock: createMockDataFn<RuleFallback>(), runType: getRunType<RuleFallback>()}),
    // @mion-downgrade-error format-invalid-params
    value: () => ({mock: createMockDataFn(ruleFallback), runType: getRunType(ruleFallback)}),
  },
  pattern_unknown: {
    title: 'a pattern that takes anything',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternUnknown>(), runType: getRunType<PatternUnknown>()}),
    value: () => ({mock: createMockDataFn(patternUnknown), runType: getRunType(patternUnknown)}),
    options: MEMBERS,
  },
  contains_day: {
    title: 'a date by day',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsDay>(), runType: getRunType<ContainsDay>()}),
    value: () => ({mock: createMockDataFn(containsDay), runType: getRunType(containsDay)}),
    options: LISTS,
  },
  named_days: {
    title: 'names that are days',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedDays>(), runType: getRunType<NamedDays>()}),
    value: () => ({mock: createMockDataFn(namedDays), runType: getRunType(namedDays)}),
    options: LISTS,
  },
  pattern_template: {
    title: 'a template keyed record under a pattern',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternTemplate>(undefined, SEEDED),
      runType: getRunType<PatternTemplate>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternTemplate, SEEDED),
      runType: getRunType(patternTemplate),
    }),
    options: LISTS,
  },
  named_closed: {
    title: 'a closed record with names',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<NamedClosed>(undefined, SEEDED),
      runType: getRunType<NamedClosed>(),
    }),
    value: () => ({mock: createMockDataFn(namedClosed, SEEDED), runType: getRunType(namedClosed)}),
    options: LISTS,
  },
  contains_template_record: {
    title: 'a record of template keys in unknown',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<ContainsTemplateRecord>(),
      runType: getRunType<ContainsTemplateRecord>(),
    }),
    value: () => ({mock: createMockDataFn(containsTemplateRecord), runType: getRunType(containsTemplateRecord)}),
    options: LISTS,
  },
  pattern_slot_options: {
    title: 'slots with options of their own under a pattern',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<PatternSlotOptions>(undefined, SEEDED),
      runType: getRunType<PatternSlotOptions>(),
    }),
    value: () => ({
      mock: createMockDataFn(patternSlotOptions, SEEDED),
      runType: getRunType(patternSlotOptions),
    }),
    options: [{tupleOptions: [shortText, longText]}],
  },
  named_class: {
    title: 'a class under names',
    kind: 'class',
    static: () => ({mock: createMockDataFn<NamedClass>(), runType: getRunType<NamedClass>()}),
    value: () => ({mock: createMockDataFn(namedClass), runType: getRunType(namedClass)}),
    options: MEMBERS,
  },
};

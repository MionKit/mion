// Rules on types scriptc refuses in a test file, so no native suite reads them.

import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS, NON_DATA, runTypeOf} from '../../util/generatedMockCase.ts';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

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
export const RULES_NODE: Record<string, GeneratedMockCase> = {
  pattern_method: {
    title: 'a method under a pattern',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternMethod>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<PatternMethod>()),
    }),
    value: () => ({mock: createMockDataFn(patternMethod, {mock: {seed: 1}}), runType: runTypeOf(getRunTypeId(patternMethod))}),
    options: [...MEMBERS, ...NON_DATA],
    jsOnly: true,
  },
  named_method: {
    title: 'a method the names refuse',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedMethod>(), runType: runTypeOf(getRunTypeId<NamedMethod>())}),
    value: () => ({mock: createMockDataFn(namedMethod), runType: runTypeOf(getRunTypeId(namedMethod))}),
    options: [...MEMBERS, ...NON_DATA],
    jsOnly: true,
  },
  pattern_symbol: {
    title: 'a symbol key beside a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternSymbol>(), runType: runTypeOf(getRunTypeId<PatternSymbol>())}),
    value: () => ({mock: createMockDataFn(patternSymbol), runType: runTypeOf(getRunTypeId(patternSymbol))}),
    options: MEMBERS,
  },
  pattern_readonly: {
    title: 'a readonly key under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternReadonly>(), runType: runTypeOf(getRunTypeId<PatternReadonly>())}),
    value: () => ({mock: createMockDataFn(patternReadonly), runType: runTypeOf(getRunTypeId(patternReadonly))}),
    options: MEMBERS,
  },
  pattern_order: {
    title: 'number-like keys in JavaScript order',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternOrder>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<PatternOrder>()),
    }),
    value: () => ({mock: createMockDataFn(patternOrder, {mock: {seed: 1}}), runType: runTypeOf(getRunTypeId(patternOrder))}),
    options: MEMBERS,
  },
  named_order: {
    title: 'names over number-like keys',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedOrder>(), runType: runTypeOf(getRunTypeId<NamedOrder>())}),
    value: () => ({mock: createMockDataFn(namedOrder), runType: runTypeOf(getRunTypeId(namedOrder))}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_inherited: {
    title: 'an inherited name under a pattern',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternInherited>(), runType: runTypeOf(getRunTypeId<PatternInherited>())}),
    value: () => ({mock: createMockDataFn(patternInherited), runType: runTypeOf(getRunTypeId(patternInherited))}),
    options: MEMBERS,
  },
  pattern_proto: {
    title: 'a key JavaScript keeps for itself',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternProto>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<PatternProto>()),
    }),
    value: () => ({mock: createMockDataFn(patternProto, {mock: {seed: 1}}), runType: runTypeOf(getRunTypeId(patternProto))}),
    options: MEMBERS,
  },
  named_rest_first: {
    title: 'a list whose rest is refused before fixed slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedRestFirst>(), runType: runTypeOf(getRunTypeId<NamedRestFirst>())}),
    value: () => ({mock: createMockDataFn(namedRestFirst), runType: runTypeOf(getRunTypeId(namedRestFirst))}),
    options: LISTS,
  },
  pattern_slot_optional: {
    title: 'an optional slot under a pattern',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternSlotOptional>(), runType: runTypeOf(getRunTypeId<PatternSlotOptional>())}),
    value: () => ({mock: createMockDataFn(patternSlotOptional), runType: runTypeOf(getRunTypeId(patternSlotOptional))}),
    options: [...MEMBERS, ...LISTS],
  },
  pattern_slot_clash: {
    title: 'an optional slot no value fits',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<PatternSlotClash>(), runType: runTypeOf(getRunTypeId<PatternSlotClash>())}),
    value: () => ({mock: createMockDataFn(patternSlotClash), runType: runTypeOf(getRunTypeId(patternSlotClash))}),
    options: MEMBERS,
  },
  named_slots: {
    title: 'only optional slots with names',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<NamedSlots>(), runType: runTypeOf(getRunTypeId<NamedSlots>())}),
    value: () => ({mock: createMockDataFn(namedSlots), runType: runTypeOf(getRunTypeId(namedSlots))}),
    options: MEMBERS,
  },
  tuple_optional_contains: {
    title: 'a tuple of optional slots that may match',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<TupleOptionalContains>(), runType: runTypeOf(getRunTypeId<TupleOptionalContains>())}),
    value: () => ({mock: createMockDataFn(tupleOptionalContains), runType: runTypeOf(getRunTypeId(tupleOptionalContains))}),
    options: MEMBERS,
  },
  contains_other_set: {
    title: 'a Set of another type',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsOtherSet>(), runType: runTypeOf(getRunTypeId<ContainsOtherSet>())}),
    value: () => ({mock: createMockDataFn(containsOtherSet), runType: runTypeOf(getRunTypeId(containsOtherSet))}),
    options: LISTS,
    jsOnly: true,
  },
  set_inner: {
    title: 'a Set of objects that clash inside',
    kind: 'class',
    static: () => ({mock: createMockDataFn<SetInner>(), runType: runTypeOf(getRunTypeId<SetInner>())}),
    value: () => ({mock: createMockDataFn(setInner), runType: runTypeOf(getRunTypeId(setInner))}),
    options: [...MEMBERS, ...LISTS],
    jsOnly: true,
  },
  contains_any: {
    title: 'any and unknown',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsAny>(), runType: runTypeOf(getRunTypeId<ContainsAny>())}),
    value: () => ({mock: createMockDataFn(containsAny), runType: runTypeOf(getRunTypeId(containsAny))}),
    options: LISTS,
  },
  contains_record: {
    title: 'unknown that contains a record',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsRecord>(), runType: runTypeOf(getRunTypeId<ContainsRecord>())}),
    value: () => ({mock: createMockDataFn(containsRecord), runType: runTypeOf(getRunTypeId(containsRecord))}),
    options: LISTS,
  },
  contains_unknown: {
    title: 'a child that takes anything',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsUnknown>(), runType: runTypeOf(getRunTypeId<ContainsUnknown>())}),
    value: () => ({mock: createMockDataFn(containsUnknown), runType: runTypeOf(getRunTypeId(containsUnknown))}),
    options: LISTS,
  },
  map_unknown: {
    title: 'a Map pair with an unknown half',
    kind: 'class',
    static: () => ({mock: createMockDataFn<MapUnknown>(), runType: runTypeOf(getRunTypeId<MapUnknown>())}),
    value: () => ({mock: createMockDataFn(mapUnknown), runType: runTypeOf(getRunTypeId(mapUnknown))}),
    options: [...MEMBERS, ...LISTS],
    jsOnly: true,
    slow: true,
  },
  rule_fallback: {
    title: 'a union with a fallback arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<RuleFallback>(), runType: runTypeOf(getRunTypeId<RuleFallback>())}),
    value: () => ({mock: createMockDataFn(ruleFallback), runType: runTypeOf(getRunTypeId(ruleFallback))}),
  },
  pattern_unknown: {
    title: 'a pattern that takes anything',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<PatternUnknown>(), runType: runTypeOf(getRunTypeId<PatternUnknown>())}),
    value: () => ({mock: createMockDataFn(patternUnknown), runType: runTypeOf(getRunTypeId(patternUnknown))}),
    options: MEMBERS,
  },
  contains_day: {
    title: 'a date by day',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ContainsDay>(), runType: runTypeOf(getRunTypeId<ContainsDay>())}),
    value: () => ({mock: createMockDataFn(containsDay), runType: runTypeOf(getRunTypeId(containsDay))}),
    options: LISTS,
  },
  named_days: {
    title: 'names that are days',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NamedDays>(), runType: runTypeOf(getRunTypeId<NamedDays>())}),
    value: () => ({mock: createMockDataFn(namedDays), runType: runTypeOf(getRunTypeId(namedDays))}),
    options: LISTS,
  },
  pattern_template: {
    title: 'a template keyed record under a pattern',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<PatternTemplate>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<PatternTemplate>()),
    }),
    value: () => ({
      mock: createMockDataFn(patternTemplate, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId(patternTemplate)),
    }),
    options: LISTS,
  },
  named_closed: {
    title: 'a closed record with names',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<NamedClosed>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<NamedClosed>()),
    }),
    value: () => ({mock: createMockDataFn(namedClosed, {mock: {seed: 1}}), runType: runTypeOf(getRunTypeId(namedClosed))}),
    options: LISTS,
  },
  contains_template_record: {
    title: 'a record of template keys in unknown',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<ContainsTemplateRecord>(),
      runType: runTypeOf(getRunTypeId<ContainsTemplateRecord>()),
    }),
    value: () => ({mock: createMockDataFn(containsTemplateRecord), runType: runTypeOf(getRunTypeId(containsTemplateRecord))}),
    options: LISTS,
  },
  pattern_slot_options: {
    title: 'slots with options of their own under a pattern',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<PatternSlotOptions>(undefined, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId<PatternSlotOptions>()),
    }),
    value: () => ({
      mock: createMockDataFn(patternSlotOptions, {mock: {seed: 1}}),
      runType: runTypeOf(getRunTypeId(patternSlotOptions)),
    }),
    options: [{tupleOptions: [shortText, longText]}],
  },
  named_class: {
    title: 'a class under names',
    kind: 'class',
    static: () => ({mock: createMockDataFn<NamedClass>(), runType: runTypeOf(getRunTypeId<NamedClass>())}),
    value: () => ({mock: createMockDataFn(namedClass), runType: runTypeOf(getRunTypeId(namedClass))}),
    options: [...MEMBERS, ...NON_DATA],
    jsOnly: true,
  },
};

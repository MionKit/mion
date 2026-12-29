// Under object and key rules, on every base that takes them, a mock passes its own validator or throws.

import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import; a value import must register format mocks first (AGENTS.md).
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const DRAWS = 60;

function expectSound(mock: () => unknown, isValid: (value: unknown) => boolean): void {
  for (let i = 0; i < DRAWS; i++) expect(isValid(mock())).toBe(true);
}

class KeyRulesBox {
  constructor(
    public a: string,
    public b?: number
  ) {}
}
class KeyRulesDates {
  constructor(public at: Date) {}
}

type CountedTuple = TF.FormattedObject<[string, number?, boolean?], {minProperties: 1; maxProperties: 2}>;
type OneListedKey = TF.FormattedObject<KeyRulesBox, {closed: ['a']}>;
type OneKeyClass = TF.FormattedObject<KeyRulesBox, {maxProperties: 1}>;
type CountedObject = TF.FormattedObject<object, {minProperties: 6; maxProperties: 7}>;
type ClosedArray = TF.FormattedObject<string[], {closed: ['0', '1']}>;

describe('mocks under object rules', () => {
  it('array, tuple, class and object (static)', () => {
    expectSound(createMockDataFn<ClosedArray>(), createValidateFn<ClosedArray>());
    expectSound(createMockDataFn<CountedTuple>(), createValidateFn<CountedTuple>());
    expectSound(createMockDataFn<OneListedKey>(), createValidateFn<OneListedKey>());
    expectSound(createMockDataFn<OneKeyClass>(), createValidateFn<OneKeyClass>());
    expectSound(createMockDataFn<CountedObject>(), createValidateFn<CountedObject>());
  });

  it('array, tuple, class and object (value)', () => {
    const list = ['a', 'b'] as ClosedArray;
    const tuple = ['a'] as CountedTuple;
    const box = new KeyRulesBox('x') as OneListedKey;
    const oneKey = new KeyRulesBox('x') as OneKeyClass;
    const bare = {a: 1} as CountedObject;
    expectSound(createMockDataFn(list), createValidateFn(list));
    expectSound(createMockDataFn(tuple), createValidateFn(tuple));
    expectSound(createMockDataFn(box), createValidateFn(box));
    expectSound(createMockDataFn(oneKey), createValidateFn(oneKey));
    expectSound(createMockDataFn(bare), createValidateFn(bare));
  });
});

type FirstIsNumber = {patternProperties: {'^0$': number}};
type PatternArray = TF.FormattedObject<unknown[], FirstIsNumber>;
type PatternTuple = TF.FormattedObject<[unknown, string], FirstIsNumber>;
type PatternRestTuple = TF.FormattedObject<[string, ...unknown[]], {patternProperties: {'^1$': number}}>;
type PatternObject = TF.FormattedObject<object, {patternProperties: {'^a': number}}>;
type PatternClass = TF.FormattedObject<KeyRulesBox, {patternProperties: {'^a': unknown}}>;
type PatternDates = TF.FormattedObject<KeyRulesDates, {patternProperties: {'^at$': Date}}>;
type PatternRecord = TF.FormattedObject<Record<string, string>, {patternProperties: {'^a': unknown}}>;

describe('mocks under patternProperties', () => {
  it('array, tuple and object (static)', () => {
    expectSound(createMockDataFn<PatternArray>(), createValidateFn<PatternArray>());
    expectSound(createMockDataFn<PatternTuple>(), createValidateFn<PatternTuple>());
    expectSound(createMockDataFn<PatternRestTuple>(), createValidateFn<PatternRestTuple>());
    expectSound(createMockDataFn<PatternObject>(), createValidateFn<PatternObject>());
  });

  it('array, tuple and object (value)', () => {
    const list = [1] as PatternArray;
    const tuple = [1, 'a'] as PatternTuple;
    const rest = ['a', 1] as PatternRestTuple;
    const bare = {a: 1} as PatternObject;
    expectSound(createMockDataFn(list), createValidateFn(list));
    expectSound(createMockDataFn(tuple), createValidateFn(tuple));
    expectSound(createMockDataFn(rest), createValidateFn(rest));
    expectSound(createMockDataFn(bare), createValidateFn(bare));
  });

  it('a matching key keeps its declared type too (static)', () => {
    expectSound(createMockDataFn<PatternClass>(), createValidateFn<PatternClass>());
    expectSound(createMockDataFn<PatternDates>(), createValidateFn<PatternDates>());
    expectSound(createMockDataFn<PatternRecord>(), createValidateFn<PatternRecord>());
  });

  it('a matching key keeps its declared type too (value)', () => {
    const box = new KeyRulesBox('x') as PatternClass;
    const dates = new KeyRulesDates(new Date(0)) as PatternDates;
    const record = {a: 'x'} as PatternRecord;
    expectSound(createMockDataFn(box), createValidateFn(box));
    expectSound(createMockDataFn(dates), createValidateFn(dates));
    expectSound(createMockDataFn(record), createValidateFn(record));
  });
});

type OneCharKeys = {propertyNames: TF.String<{maxLength: 1}>};
type NamedArray = TF.FormattedObject<string[], OneCharKeys>;
type NamedTuple = TF.FormattedObject<[string, ...string[]], OneCharKeys>;
type NamedObject = TF.FormattedObject<object, OneCharKeys>;
type NamedOptional = TF.FormattedObject<{a: string; long?: number}, OneCharKeys>;

describe('mocks under propertyNames', () => {
  it('array, tuple, object and an optional property (static)', () => {
    expectSound(createMockDataFn<NamedArray>(), createValidateFn<NamedArray>());
    expectSound(createMockDataFn<NamedTuple>(), createValidateFn<NamedTuple>());
    expectSound(createMockDataFn<NamedObject>(), createValidateFn<NamedObject>());
    expectSound(createMockDataFn<NamedOptional>(), createValidateFn<NamedOptional>());
  });

  it('array, tuple, object and an optional property (value)', () => {
    const list = ['a'] as NamedArray;
    const tuple = ['a'] as NamedTuple;
    const bare = {a: 1} as NamedObject;
    const optional = {a: 'x'} as NamedOptional;
    expectSound(createMockDataFn(list), createValidateFn(list));
    expectSound(createMockDataFn(tuple), createValidateFn(tuple));
    expectSound(createMockDataFn(bare), createValidateFn(bare));
    expectSound(createMockDataFn(optional), createValidateFn(optional));
  });
});

type NoIndexFits = {propertyNames: TF.String<{minLength: 2}>};
type EmptyArrayOnly = TF.FormattedObject<string[], NoIndexFits>;
type ImpossibleTuple = TF.FormattedObject<[string], NoIndexFits>;
type ImpossibleSlot = TF.FormattedObject<[string], FirstIsNumber>;
type ImpossibleName = TF.FormattedObject<{a: string}, NoIndexFits>;

describe('mocks under key rules no value can meet', () => {
  it('an array falls back to empty (static)', () => {
    expect(createMockDataFn<EmptyArrayOnly>()()).toEqual([]);
  });

  it('an array falls back to empty (value)', () => {
    const list = [] as unknown as EmptyArrayOnly;
    expect(createMockDataFn(list)()).toEqual([]);
  });

  it('a required slot or property throws (static)', () => {
    expect(() => createMockDataFn<ImpossibleTuple>()()).toThrow(/closed or propertyNames refuses/);
    expect(() => createMockDataFn<ImpossibleSlot>()()).toThrow(/fits patternProperties and its own type/);
    expect(() => createMockDataFn<ImpossibleName>()()).toThrow(/closed or propertyNames refuses/);
  });

  it('a required slot or property throws (value)', () => {
    const tuple = ['a'] as unknown as ImpossibleTuple;
    const slot = ['a'] as unknown as ImpossibleSlot;
    const named = {a: 'x'} as unknown as ImpossibleName;
    expect(() => createMockDataFn(tuple)()).toThrow(/closed or propertyNames refuses/);
    expect(() => createMockDataFn(slot)()).toThrow(/fits patternProperties and its own type/);
    expect(() => createMockDataFn(named)()).toThrow(/closed or propertyNames refuses/);
  });
});

type Under<Pattern extends string, Value> = {patternProperties: {[K in Pattern]: Value}};
type NoFourth = TF.FormattedObject<string[], Under<'^3$', never>>;
type NoNames = TF.FormattedObject<object, {propertyNames: never}>;
type NoNewNames = TF.FormattedObject<{a: string}, {closed: ['a']; patternProperties: {'^x': number}}>;
type TemplateNames = TF.FormattedObject<{xa: string}, {propertyNames: `x${string}`}>;
type NumericNames = TF.FormattedObject<string[], {propertyNames: `${number}`}>;
type FormattedValue = TF.FormattedObject<{addr: TF.IP}, Under<'^a', string>>;
type TwoPatterns = TF.FormattedObject<{ab: unknown}, {patternProperties: {'^a': unknown; b$: number}}>;
type RuledInside = TF.FormattedObject<{list: PatternArray}, Under<'^l', unknown[]>>;
type PlainSibling = TF.FormattedObject<[string], NoIndexFits> | number;

describe('mocks under rarer key rules', () => {
  it('pass their own validator (static)', () => {
    expectSound(createMockDataFn<NoFourth>(), createValidateFn<NoFourth>());
    expectSound(createMockDataFn<NoNames>(), createValidateFn<NoNames>());
    expectSound(createMockDataFn<NoNewNames>(), createValidateFn<NoNewNames>());
    expectSound(createMockDataFn<TemplateNames>(), createValidateFn<TemplateNames>());
    expectSound(createMockDataFn<NumericNames>(), createValidateFn<NumericNames>());
    expectSound(createMockDataFn<FormattedValue>(), createValidateFn<FormattedValue>());
    expectSound(createMockDataFn<TwoPatterns>(), createValidateFn<TwoPatterns>());
    expectSound(createMockDataFn<RuledInside>(), createValidateFn<RuledInside>());
    expectSound(createMockDataFn<PlainSibling>(), createValidateFn<PlainSibling>());
  });

  it('pass their own validator (value)', () => {
    const noFourth = ['a'] as unknown as NoFourth;
    const noNames = {} as NoNames;
    const noNewNames = {a: 'x'} as NoNewNames;
    const templateNames = {xa: 'x'} as TemplateNames;
    const numericNames = ['a'] as unknown as NumericNames;
    const formattedValue = {addr: '1.1.1.1'} as FormattedValue;
    const twoPatterns = {ab: 1} as TwoPatterns;
    const ruledInside = {list: [1]} as unknown as RuledInside;
    const plainSibling = 1 as PlainSibling;
    expectSound(createMockDataFn(noFourth), createValidateFn(noFourth));
    expectSound(createMockDataFn(noNames), createValidateFn(noNames));
    expectSound(createMockDataFn(noNewNames), createValidateFn(noNewNames));
    expectSound(createMockDataFn(templateNames), createValidateFn(templateNames));
    expectSound(createMockDataFn(numericNames), createValidateFn(numericNames));
    expectSound(createMockDataFn(formattedValue), createValidateFn(formattedValue));
    expectSound(createMockDataFn(twoPatterns), createValidateFn(twoPatterns));
    expectSound(createMockDataFn(ruledInside), createValidateFn(ruledInside));
    expectSound(createMockDataFn(plainSibling), createValidateFn(plainSibling));
  });
});

type WithNumber = TF.FormattedArray<unknown[], {contains: number}>;
type NumberAfterText = TF.FormattedObject<WithNumber, Under<'^0$', string>>;
type UniqueWithRule = TF.FormattedObject<
  TF.FormattedArray<(1 | 2 | 'x')[], {uniqueItems: true; contains: 'x'}>,
  Under<'^2$', number>
>;

describe('mocks under key rules beside contains and uniqueItems', () => {
  it('put each value where the rules allow it (static)', () => {
    expectSound(createMockDataFn<NumberAfterText>(), createValidateFn<NumberAfterText>());
    expectSound(createMockDataFn<UniqueWithRule>(), createValidateFn<UniqueWithRule>());
  });

  it('put each value where the rules allow it (value)', () => {
    const numberAfterText = ['a', 1] as unknown as NumberAfterText;
    const uniqueWithRule = ['x', 1, 2] as unknown as UniqueWithRule;
    expectSound(createMockDataFn(numberAfterText), createValidateFn(numberAfterText));
    expectSound(createMockDataFn(uniqueWithRule), createValidateFn(uniqueWithRule));
  });
});

type RuledRecord = TF.FormattedObject<{a: unknown; b?: unknown}, {patternProperties: {'^[ab]$': number}}>;
type RuledItems = TF.FormattedObject<unknown[], {patternProperties: {'^1$': number}}>;

describe('`values` under patternProperties', () => {
  const options = {values: {a: () => 5}, mock: {optionalProbability: 0}};

  it('supply a property and an item that fit the rule (static)', () => {
    expect(createMockDataFn<RuledRecord>(undefined, options)()).toEqual({a: 5});
    expect(createMockDataFn<RuledItems>(undefined, {values: {items: () => 5, length: 3}})()).toEqual([5, 5, 5]);
  });

  it('supply a property and an item that fit the rule (value)', () => {
    const record = {a: 1} as RuledRecord;
    const items = [1] as RuledItems;
    expect(createMockDataFn(record, options)()).toEqual({a: 5});
    expect(createMockDataFn(items, {values: {items: () => 5, length: 3}})()).toEqual([5, 5, 5]);
  });

  it('ask a field once, and settings draw until the rule takes them', () => {
    let calls = 0;
    createMockDataFn<RuledRecord>(undefined, {values: {a: () => ++calls}})();
    expect(calls).toBe(1);
    type Even = TF.FormattedObject<{n: number}, {patternProperties: {'^n$': TF.Number<{multipleOf: 2}>}}>;
    for (let i = 0; i < DRAWS; i++) {
      const {n} = createMockDataFn<Even>()({values: {n: {min: 1, max: 4}}});
      expect(n === 2 || n === 4).toBe(true);
    }
  });
});

describe('an answer for one field never gets round a contradiction', () => {
  type Property = TF.FormattedObject<{a: string}, {patternProperties: {'^a$': number}}>;
  type Slot = TF.FormattedObject<[string], {patternProperties: {'^0$': number}}>;
  type Name = TF.FormattedObject<{a: string}, {propertyNames: TF.String<{minLength: 2}>}>;
  type Refused = TF.FormattedObject<{a?: string; b: string}, {closed: ['b']}>;
  type NeverMember = {a: never; b: string};
  type NoText = TF.FormattedArray<string[], {contains: number}>;
  type NoTextSet = TF.FormattedSet<Set<string>, {contains: number}>;
  type NoPair = TF.FormattedMap<Map<string, number>, {contains: [number, unknown]}>;
  type TwoOnly = TF.FormattedArray<(1 | 2)[], {minItems: 3; uniqueItems: true}>;
  const none = 'that fits patternProperties and its own type';

  it('static createMockDataFn<T>()', () => {
    expect(() => createMockDataFn<Property>()({values: {a: () => 'x'}})).toThrow(`property 'a' ${none}`);
    expect(() => createMockDataFn<Slot>()({values: [() => 'x']})).toThrow(`index 0 ${none}`);
    expect(() => createMockDataFn<Name>()({values: {a: () => 'x'}})).toThrow("propertyNames refuses property 'a').");
    expect(() => createMockDataFn<Refused>()({values: {a: () => 'x'}})).toThrow("propertyNames refuses property 'a').");
    expect(() => createMockDataFn<NeverMember>()({values: {a: () => 'x'} as never})).toThrow('Cannot mock never type');
    expect(() => createMockDataFn<NoText>()({values: {items: () => 'x'}})).toThrow('are contradictory');
    expect(() => createMockDataFn<NoTextSet>()({values: {items: () => 'x'}})).toThrow('are contradictory');
    expect(() => createMockDataFn<NoPair>()({values: {keys: () => 'x'}})).toThrow('are contradictory');
    expect(() => createMockDataFn<{list: TwoOnly}>()({values: {list: () => [1, 2]}})).toThrow('candidates all failed');
  });

  it('value createMockDataFn(value)', () => {
    const property = {a: 'x'} as unknown as Property;
    const slot = ['x'] as unknown as Slot;
    const list = ['x'] as unknown as NoText;
    expect(() => createMockDataFn(property)({values: {a: () => 'x'}})).toThrow(`property 'a' ${none}`);
    expect(() => createMockDataFn(slot)({values: [() => 'x']})).toThrow(`index 0 ${none}`);
    expect(() => createMockDataFn(list)({values: {items: () => 'x'}})).toThrow('are contradictory');
  });

  it('an optional field a rule refuses is left out when nobody names it', () => {
    expect(createMockDataFn<Refused>()({mock: {optionalProbability: 1}, values: {b: () => 'x'}})).toEqual({b: 'x'});
  });
});

type PartialCounted = Partial<TF.FormattedObject<{a: number; b: number}, {minProperties: 1}>>;
type EmptyCounted = TF.FormattedObject<{}, {minProperties: 6; maxProperties: 7}>;
type EmptyNamed = TF.FormattedObject<{}, {minProperties: 2; propertyNames: TF.String<{maxLength: 1}>}>;
type EmptyClosed = TF.FormattedObject<{}, {closed: ['a']}>;
type EmptyPattern = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': number}}>;
interface ExtendedCounted extends TF.FormattedObject<{a?: number}, {minProperties: 1}> {
  b?: number;
}

describe('mocks under rules on a mapped type, an interface and {}', () => {
  it('pass their own validator (static)', () => {
    expectSound(createMockDataFn<PartialCounted>(), createValidateFn<PartialCounted>());
    expectSound(createMockDataFn<EmptyCounted>(), createValidateFn<EmptyCounted>());
    expectSound(createMockDataFn<EmptyNamed>(), createValidateFn<EmptyNamed>());
    expectSound(createMockDataFn<EmptyClosed>(), createValidateFn<EmptyClosed>());
    expectSound(createMockDataFn<EmptyPattern>(), createValidateFn<EmptyPattern>());
    expectSound(createMockDataFn<ExtendedCounted>(), createValidateFn<ExtendedCounted>());
  });

  it('pass their own validator (value)', () => {
    const partialCounted = {a: 1} as PartialCounted;
    const emptyCounted = {a: 1} as EmptyCounted;
    const emptyNamed = {a: 1} as EmptyNamed;
    const emptyClosed = {a: 1} as EmptyClosed;
    const emptyPattern = {a: 1} as EmptyPattern;
    const extendedCounted = {a: 1} as ExtendedCounted;
    expectSound(createMockDataFn(partialCounted), createValidateFn(partialCounted));
    expectSound(createMockDataFn(emptyCounted), createValidateFn(emptyCounted));
    expectSound(createMockDataFn(emptyNamed), createValidateFn(emptyNamed));
    expectSound(createMockDataFn(emptyClosed), createValidateFn(emptyClosed));
    expectSound(createMockDataFn(emptyPattern), createValidateFn(emptyPattern));
    expectSound(createMockDataFn(extendedCounted), createValidateFn(extendedCounted));
  });
});

it('a record inside itself keeps the shrunk size beside a field that `values` names', () => {
  type Json = string | TF.FormattedObject<{[key: string]: Json}, {minProperties: 5}>;
  type Holder = {id: number; json: Json};
  const mock = createMockDataFn<Holder>(undefined, {values: {id: () => 1}});
  expectSound(mock, createValidateFn<Holder>());
});

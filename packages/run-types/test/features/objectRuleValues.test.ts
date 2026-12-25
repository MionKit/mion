// Covers class, array, tuple, mapped type, interface and `{}`; the build errors for other types are pinned by refused_rules_test.go.

import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createJsonEncoderFn, createParseFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

class RuledBox {
  constructor(
    public a: number,
    public b?: number,
    public n?: unknown,
    public long?: number
  ) {}
}

class RuledPair {
  constructor(
    public d: number,
    public e?: number
  ) {}
}
class RuledCrate {
  constructor(public c: boolean) {}
}

type MinClass = TF.FormattedObject<RuledBox, {minProperties: 2}>;
type MaxClass = TF.FormattedObject<RuledBox, {maxProperties: 1}>;
type ClosedClass = TF.FormattedObject<RuledBox, {closed: ['a', 'b']}>;
type PatternClass = TF.FormattedObject<RuledBox, {patternProperties: {'^n': number}}>;
type NamesClass = TF.FormattedObject<RuledBox, {propertyNames: TF.String<{maxLength: 1}>}>;
type MinArray = TF.FormattedObject<unknown[], {minProperties: 2}>;
type MaxArray = TF.FormattedObject<unknown[], {maxProperties: 1}>;
type ClosedArray = TF.FormattedObject<unknown[], {closed: ['0']}>;
type PatternArray = TF.FormattedObject<unknown[], {patternProperties: {'^0$': number}}>;
type NamesArray = TF.FormattedObject<unknown[], {propertyNames: TF.String<{maxLength: 1}>}>;
type MinTuple = TF.FormattedObject<[unknown, unknown?], {minProperties: 2}>;
type MaxTuple = TF.FormattedObject<[unknown, unknown?], {maxProperties: 1}>;
type ClosedTuple = TF.FormattedObject<[unknown, unknown?], {closed: ['0']}>;
type PatternTuple = TF.FormattedObject<[unknown, unknown?], {patternProperties: {'^0$': number}}>;
type NamesTuple = TF.FormattedObject<[unknown, ...unknown[]], {propertyNames: TF.String<{maxLength: 1}>}>;
type EitherClass = TF.FormattedObject<RuledPair, {minProperties: 2}> | TF.FormattedObject<RuledCrate, {maxProperties: 1}>;

function expectRule(
  isValid: (value: unknown) => boolean,
  getErrors: (value: unknown) => {format?: {name?: string}}[],
  parse: (value: unknown) => unknown,
  good: unknown,
  bad: unknown,
  formatName: string
): void {
  expect(isValid(good)).toBe(true);
  expect(getErrors(good)).toEqual([]);
  expect(parse(good)).toEqual(good);
  expect(isValid(bad)).toBe(false);
  expect(getErrors(bad).some((error) => error.format?.name === formatName)).toBe(true);
  expect(() => parse(bad)).toThrow();
}

describe('object rules on a class, an array and a tuple', () => {
  it('class (static)', () => {
    expectRule(
      createValidateFn<MinClass>(),
      createGetValidationErrorsFn<MinClass>(),
      createParseFn<MinClass>(),
      {a: 1, b: 2},
      {a: 1},
      'formattedObject'
    );
    expectRule(
      createValidateFn<MaxClass>(),
      createGetValidationErrorsFn<MaxClass>(),
      createParseFn<MaxClass>(),
      {a: 1},
      {a: 1, b: 2},
      'formattedObject'
    );
    expectRule(
      createValidateFn<ClosedClass>(),
      createGetValidationErrorsFn<ClosedClass>(),
      createParseFn<ClosedClass>(),
      {a: 1, b: 2},
      {a: 1, long: 1},
      'formattedObject'
    );
    expectRule(
      createValidateFn<PatternClass>(),
      createGetValidationErrorsFn<PatternClass>(),
      createParseFn<PatternClass>(),
      {a: 1, n: 1},
      {a: 1, n: 'x'},
      'patternProperties'
    );
    expectRule(
      createValidateFn<NamesClass>(),
      createGetValidationErrorsFn<NamesClass>(),
      createParseFn<NamesClass>(),
      {a: 1},
      {a: 1, long: 1},
      'propertyNames'
    );
  });

  it('class (value)', () => {
    const minClass = new RuledBox(1) as MinClass;
    expectRule(
      createValidateFn(minClass),
      createGetValidationErrorsFn(minClass),
      createParseFn(minClass),
      {a: 1, b: 2},
      {a: 1},
      'formattedObject'
    );
    const maxClass = new RuledBox(1) as MaxClass;
    expectRule(
      createValidateFn(maxClass),
      createGetValidationErrorsFn(maxClass),
      createParseFn(maxClass),
      {a: 1},
      {a: 1, b: 2},
      'formattedObject'
    );
    const closedClass = new RuledBox(1) as ClosedClass;
    expectRule(
      createValidateFn(closedClass),
      createGetValidationErrorsFn(closedClass),
      createParseFn(closedClass),
      {a: 1, b: 2},
      {a: 1, long: 1},
      'formattedObject'
    );
    const patternClass = new RuledBox(1) as PatternClass;
    expectRule(
      createValidateFn(patternClass),
      createGetValidationErrorsFn(patternClass),
      createParseFn(patternClass),
      {a: 1, n: 1},
      {a: 1, n: 'x'},
      'patternProperties'
    );
    const namesClass = new RuledBox(1) as NamesClass;
    expectRule(
      createValidateFn(namesClass),
      createGetValidationErrorsFn(namesClass),
      createParseFn(namesClass),
      {a: 1},
      {a: 1, long: 1},
      'propertyNames'
    );
  });

  it('array (static)', () => {
    expectRule(
      createValidateFn<MinArray>(),
      createGetValidationErrorsFn<MinArray>(),
      createParseFn<MinArray>(),
      [1, 2],
      [1],
      'formattedObject'
    );
    expectRule(
      createValidateFn<MaxArray>(),
      createGetValidationErrorsFn<MaxArray>(),
      createParseFn<MaxArray>(),
      [1],
      [1, 2],
      'formattedObject'
    );
    expectRule(
      createValidateFn<ClosedArray>(),
      createGetValidationErrorsFn<ClosedArray>(),
      createParseFn<ClosedArray>(),
      [1],
      [1, 2],
      'formattedObject'
    );
    expectRule(
      createValidateFn<PatternArray>(),
      createGetValidationErrorsFn<PatternArray>(),
      createParseFn<PatternArray>(),
      [1, 'x'],
      ['x'],
      'patternProperties'
    );
    expectRule(
      createValidateFn<NamesArray>(),
      createGetValidationErrorsFn<NamesArray>(),
      createParseFn<NamesArray>(),
      [1],
      Array.from({length: 11}, () => 1),
      'propertyNames'
    );
  });

  it('array (value)', () => {
    const minArray = [1] as unknown as MinArray;
    expectRule(
      createValidateFn(minArray),
      createGetValidationErrorsFn(minArray),
      createParseFn(minArray),
      [1, 2],
      [1],
      'formattedObject'
    );
    const maxArray = [1] as unknown as MaxArray;
    expectRule(
      createValidateFn(maxArray),
      createGetValidationErrorsFn(maxArray),
      createParseFn(maxArray),
      [1],
      [1, 2],
      'formattedObject'
    );
    const closedArray = [1] as unknown as ClosedArray;
    expectRule(
      createValidateFn(closedArray),
      createGetValidationErrorsFn(closedArray),
      createParseFn(closedArray),
      [1],
      [1, 2],
      'formattedObject'
    );
    const patternArray = [1] as unknown as PatternArray;
    expectRule(
      createValidateFn(patternArray),
      createGetValidationErrorsFn(patternArray),
      createParseFn(patternArray),
      [1, 'x'],
      ['x'],
      'patternProperties'
    );
    const namesArray = [1] as unknown as NamesArray;
    expectRule(
      createValidateFn(namesArray),
      createGetValidationErrorsFn(namesArray),
      createParseFn(namesArray),
      [1],
      Array.from({length: 11}, () => 1),
      'propertyNames'
    );
  });

  it('tuple (static)', () => {
    expectRule(
      createValidateFn<MinTuple>(),
      createGetValidationErrorsFn<MinTuple>(),
      createParseFn<MinTuple>(),
      [1, 2],
      [1],
      'formattedObject'
    );
    expectRule(
      createValidateFn<MaxTuple>(),
      createGetValidationErrorsFn<MaxTuple>(),
      createParseFn<MaxTuple>(),
      [1],
      [1, 2],
      'formattedObject'
    );
    expectRule(
      createValidateFn<ClosedTuple>(),
      createGetValidationErrorsFn<ClosedTuple>(),
      createParseFn<ClosedTuple>(),
      [1],
      [1, 2],
      'formattedObject'
    );
    expectRule(
      createValidateFn<PatternTuple>(),
      createGetValidationErrorsFn<PatternTuple>(),
      createParseFn<PatternTuple>(),
      [1, 'x'],
      ['x'],
      'patternProperties'
    );
    expectRule(
      createValidateFn<NamesTuple>(),
      createGetValidationErrorsFn<NamesTuple>(),
      createParseFn<NamesTuple>(),
      [1],
      Array.from({length: 11}, () => 1),
      'propertyNames'
    );
  });

  it('tuple (value)', () => {
    const minTuple = [1] as unknown as MinTuple;
    expectRule(
      createValidateFn(minTuple),
      createGetValidationErrorsFn(minTuple),
      createParseFn(minTuple),
      [1, 2],
      [1],
      'formattedObject'
    );
    const maxTuple = [1] as unknown as MaxTuple;
    expectRule(
      createValidateFn(maxTuple),
      createGetValidationErrorsFn(maxTuple),
      createParseFn(maxTuple),
      [1],
      [1, 2],
      'formattedObject'
    );
    const closedTuple = [1] as unknown as ClosedTuple;
    expectRule(
      createValidateFn(closedTuple),
      createGetValidationErrorsFn(closedTuple),
      createParseFn(closedTuple),
      [1],
      [1, 2],
      'formattedObject'
    );
    const patternTuple = [1] as unknown as PatternTuple;
    expectRule(
      createValidateFn(patternTuple),
      createGetValidationErrorsFn(patternTuple),
      createParseFn(patternTuple),
      [1, 'x'],
      ['x'],
      'patternProperties'
    );
    const namesTuple = [1] as unknown as NamesTuple;
    expectRule(
      createValidateFn(namesTuple),
      createGetValidationErrorsFn(namesTuple),
      createParseFn(namesTuple),
      [1],
      Array.from({length: 11}, () => 1),
      'propertyNames'
    );
  });

  it('the errors name what was expected (static)', () => {
    expect(createGetValidationErrorsFn<MinArray>()([1])[0]?.expected).toBe('array');
    expect(createGetValidationErrorsFn<MinTuple>()([1])[0]?.expected).toBe('array');
    expect(createGetValidationErrorsFn<MinClass>()({a: 1})[0]?.expected).toBe('object');
  });

  it('the errors name what was expected (value)', () => {
    const minArray = [1] as unknown as MinArray;
    const minTuple = [1] as unknown as MinTuple;
    const minClass = new RuledBox(1) as MinClass;
    expect(createGetValidationErrorsFn(minArray)([1])[0]?.expected).toBe('array');
    expect(createGetValidationErrorsFn(minTuple)([1])[0]?.expected).toBe('array');
    expect(createGetValidationErrorsFn(minClass)({a: 1})[0]?.expected).toBe('object');
  });

  // Classes in a union travel as `[index, value]`.
  it('a class inside a union parses by its own rule (static)', () => {
    const parse = createParseFn<EitherClass>();
    const encode = createJsonEncoderFn<EitherClass>();
    const pair = JSON.parse(encode(new RuledPair(1, 2) as EitherClass)!) as unknown[];
    const crate = JSON.parse(encode(new RuledCrate(true) as EitherClass)!) as unknown[];
    expect(() => parse([pair[0], {d: 1}])).toThrow();
    expect(parse(pair)).toEqual({d: 1, e: 2});
    expect(parse(crate)).toEqual({c: true});
  });

  it('a class inside a union parses by its own rule (value)', () => {
    const either = new RuledPair(1, 2) as EitherClass;
    const parse = createParseFn(either);
    const encode = createJsonEncoderFn(either);
    const pair = JSON.parse(encode(new RuledPair(1, 2) as EitherClass)!) as unknown[];
    const crate = JSON.parse(encode(new RuledCrate(true) as EitherClass)!) as unknown[];
    expect(() => parse([pair[0], {d: 1}])).toThrow();
    expect(parse(pair)).toEqual({d: 1, e: 2});
    expect(parse(crate)).toEqual({c: true});
  });
});

type ReadonlyMin = Readonly<TF.FormattedObject<{a?: number; b?: number}, {minProperties: 1}>>;
type PartialMin = Partial<TF.FormattedObject<{a: number; b: number}, {minProperties: 1}>>;
type OmitMin = Omit<TF.FormattedObject<{a?: number; b?: number; c: number}, {minProperties: 1}>, 'c'>;
type PartialPattern = Partial<TF.FormattedObject<{a: unknown; b: unknown}, {patternProperties: {'^a': number}}>>;
type PartialNames = Partial<TF.FormattedObject<{a: number; long: number}, {propertyNames: TF.String<{maxLength: 1}>}>>;
type EmptyBoth = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': number}}>;
interface ExtendedMin extends TF.FormattedObject<{a?: number}, {minProperties: 1}> {
  b?: number;
}
type EmptyMin = TF.FormattedObject<{}, {minProperties: 1}>;
type NamedUser = TF.FormattedObject<{a: string}, {propertyNames: TF.String<{maxLength: 1}>}>;
type TouchedUser = {[K in keyof NamedUser]: boolean};

describe('object rules on a mapped type, an interface and {}', () => {
  it('keeps the rules (static)', () => {
    expectRule(
      createValidateFn<ReadonlyMin>(),
      createGetValidationErrorsFn<ReadonlyMin>(),
      createParseFn<ReadonlyMin>(),
      {a: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<PartialMin>(),
      createGetValidationErrorsFn<PartialMin>(),
      createParseFn<PartialMin>(),
      {b: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<OmitMin>(),
      createGetValidationErrorsFn<OmitMin>(),
      createParseFn<OmitMin>(),
      {b: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<PartialPattern>(),
      createGetValidationErrorsFn<PartialPattern>(),
      createParseFn<PartialPattern>(),
      {a: 1, b: 'x'},
      {a: 'x'},
      'patternProperties'
    );
    expectRule(
      createValidateFn<PartialNames>(),
      createGetValidationErrorsFn<PartialNames>(),
      createParseFn<PartialNames>(),
      {a: 1},
      {long: 1},
      'propertyNames'
    );
    expectRule(
      createValidateFn<EmptyBoth>(),
      createGetValidationErrorsFn<EmptyBoth>(),
      createParseFn<EmptyBoth>(),
      {a: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn<EmptyBoth>(),
      createGetValidationErrorsFn<EmptyBoth>(),
      createParseFn<EmptyBoth>(),
      {a: 1},
      {a: 'x'},
      'patternProperties'
    );
    expectRule(
      createValidateFn<ExtendedMin>(),
      createGetValidationErrorsFn<ExtendedMin>(),
      createParseFn<ExtendedMin>(),
      {b: 1},
      {},
      'formattedObject'
    );
  });

  it('keeps the rules (value)', () => {
    const readonlyMin: ReadonlyMin = {a: 1};
    expectRule(
      createValidateFn(readonlyMin),
      createGetValidationErrorsFn(readonlyMin),
      createParseFn(readonlyMin),
      {a: 1},
      {},
      'formattedObject'
    );
    const partialMin: PartialMin = {a: 1};
    expectRule(
      createValidateFn(partialMin),
      createGetValidationErrorsFn(partialMin),
      createParseFn(partialMin),
      {b: 1},
      {},
      'formattedObject'
    );
    const omitMin: OmitMin = {a: 1};
    expectRule(
      createValidateFn(omitMin),
      createGetValidationErrorsFn(omitMin),
      createParseFn(omitMin),
      {b: 1},
      {},
      'formattedObject'
    );
    const partialPattern: PartialPattern = {a: 1};
    expectRule(
      createValidateFn(partialPattern),
      createGetValidationErrorsFn(partialPattern),
      createParseFn(partialPattern),
      {a: 1, b: 'x'},
      {a: 'x'},
      'patternProperties'
    );
    const partialNames: PartialNames = {a: 1};
    expectRule(
      createValidateFn(partialNames),
      createGetValidationErrorsFn(partialNames),
      createParseFn(partialNames),
      {a: 1},
      {long: 1},
      'propertyNames'
    );
    const emptyBoth = {a: 1} as EmptyBoth;
    expectRule(
      createValidateFn(emptyBoth),
      createGetValidationErrorsFn(emptyBoth),
      createParseFn(emptyBoth),
      {a: 1},
      {},
      'formattedObject'
    );
    expectRule(
      createValidateFn(emptyBoth),
      createGetValidationErrorsFn(emptyBoth),
      createParseFn(emptyBoth),
      {a: 1},
      {a: 'x'},
      'patternProperties'
    );
    const extendedMin: ExtendedMin = {a: 1};
    expectRule(
      createValidateFn(extendedMin),
      createGetValidationErrorsFn(extendedMin),
      createParseFn(extendedMin),
      {b: 1},
      {},
      'formattedObject'
    );
  });

  // The default parse drops undeclared keys, so the build refuses it here: refused_rules_test.go.
  it('a {} that needs a key (static)', () => {
    expectRule(
      createValidateFn<EmptyMin>(),
      createGetValidationErrorsFn<EmptyMin>(),
      createParseFn<EmptyMin>(undefined, {strategy: 'mutate'}),
      {x: 1},
      {},
      'formattedObject'
    );
  });

  it('a {} that needs a key (value)', () => {
    const emptyMin = {x: 1} as EmptyMin;
    expectRule(
      createValidateFn(emptyMin),
      createGetValidationErrorsFn(emptyMin),
      createParseFn(emptyMin, {strategy: 'mutate'}),
      {x: 1},
      {},
      'formattedObject'
    );
  });

  it('a mapped type that replaces the values leaves no rule on the keys (static)', () => {
    expect(createValidateFn<TouchedUser>()({a: true})).toBe(true);
    expect(createValidateFn<TouchedUser>()({a: 'x'})).toBe(false);
  });

  it('a mapped type that replaces the values leaves no rule on the keys (value)', () => {
    const touched = {a: true} as TouchedUser;
    expect(createValidateFn(touched)({a: true})).toBe(true);
    expect(createValidateFn(touched)({a: 'x'})).toBe(false);
  });
});

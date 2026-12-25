// Every object rule on a class, an array and a tuple refuses a value, in the validator, its errors and parse.
// The build errors for the other types are pinned by the Go test over the same rules.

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

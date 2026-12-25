// A JSON Schema document read by a standard validator (Ajv) against the type's own validator: the document accepts all
// the encoder writes, and refuses what the validator refuses when it says the type in full.

import {describe, expect, test} from 'vitest';
import {Ajv2020} from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonSchemaFn, createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
import * as RT from '@mionjs/run-types/builders';

const ajv = new Ajv2020({strict: false, multipleOfPrecision: 12});
(addFormats as unknown as (instance: Ajv2020) => void)(ajv);

type Doc = Record<string, unknown>;

/** Every wire value gets one verdict, from the document and from decoding then validating. **/
function expectSameVerdicts(
  doc: Doc,
  decode: (json: string) => unknown,
  validate: (value: unknown) => boolean,
  wires: {good: unknown[]; bad: unknown[]}
): void {
  const accepts = ajv.compile(doc);
  const verdict = (wire: unknown) => {
    try {
      return validate(decode(JSON.stringify(wire)));
    } catch {
      return false;
    }
  };
  for (const [expected, list] of [
    [true, wires.good],
    [false, wires.bad],
  ] as const) {
    for (const wire of list) {
      const shown = `${JSON.stringify(wire)} against ${JSON.stringify(doc)}`;
      expect(verdict(wire), `validator on ${shown}`).toBe(expected);
      expect(accepts(wire), `document on ${shown}`).toBe(expected);
    }
  }
}

/** The open document and the one paired with the `clone` encoder both accept what that encoder writes. **/
function expectAcceptsEncoded<T>(
  toDoc: (options?: {libraryOptions: {encoderStrategy: string}}) => Doc,
  encode: (value: T) => string | undefined,
  values: T[]
): void {
  for (const doc of [toDoc(), toDoc({libraryOptions: {encoderStrategy: 'clone'}})]) {
    const accepts = ajv.compile(doc);
    for (const value of values) {
      const wire = encode(value)!;
      expect(accepts(JSON.parse(wire)), `${wire} against ${JSON.stringify(doc)}`).toBe(true);
    }
  }
}

enum Level {
  Low,
  High = 2,
  Named = 'named',
}

describe('a document says what the validator checks', () => {
  test('enum values', () => {
    const wires = {good: [0, 2, 'named'], bad: [1, 'Low', null]};
    expectSameVerdicts(createJsonSchemaFn<Level>()(), createJsonDecoderFn<Level>(), createValidateFn<Level>(), wires);
    const level: Level = Level.High as Level;
    expect(createJsonSchemaFn(level)()).toEqual(createJsonSchemaFn<Level>()());
  });

  test('bare object counts, keys and items', () => {
    type Filled = TF.FormattedObject<object, {minProperties: 1; maxProperties: 2}>;
    const wires = {good: [{a: 1}, [1], [1, 2]], bad: [{}, [], {a: 1, b: 2, c: 3}, [1, 2, 3], 'x', null]};
    expectSameVerdicts(createJsonSchemaFn<Filled>()(), createJsonDecoderFn<Filled>(), createValidateFn<Filled>(), wires);
    const filled = {a: 1} as unknown as Filled;
    expect(createJsonSchemaFn(filled)()).toEqual(createJsonSchemaFn<Filled>()());
  });

  test('number keys', () => {
    type Scores = {name: string; [id: number]: string | number};
    const wires = {
      good: [{name: 'a'}, {name: 'a', 1: 2, '-1': 'x', '1.5': 3}],
      bad: [{}, {name: 'a', 1: true}, {name: 'a', other: 1}, {name: 'a', '01': 1}],
    };
    expectSameVerdicts(createJsonSchemaFn<Scores>()(), createJsonDecoderFn<Scores>(), createValidateFn<Scores>(), wires);
    const scores: Scores = {name: 'a'};
    expect(createJsonSchemaFn(scores)()).toEqual(createJsonSchemaFn<Scores>()());
  });

  test('template keys', () => {
    type Headers = {[key: `x-${string}`]: string; [key: `n${number}`]: number};
    const wires = {good: [{}, {'x-a': 'b', n1: 2}], bad: [{'x-a': 1}, {n1: 'a'}, {other: 'a'}, {nope: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Headers>()(), createJsonDecoderFn<Headers>(), createValidateFn<Headers>(), wires);
    const headers: Headers = {'x-a': 'b'};
    expect(createJsonSchemaFn(headers)()).toEqual(createJsonSchemaFn<Headers>()());
  });

  test('a string key takes what the narrower keys leave', () => {
    type Mixed = {[key: string]: string | number; [key: number]: number};
    const wires = {good: [{}, {a: 'x', b: 1, 1: 2}], bad: [{1: 'x'}, {a: true}]};
    expectSameVerdicts(createJsonSchemaFn<Mixed>()(), createJsonDecoderFn<Mixed>(), createValidateFn<Mixed>(), wires);
    const mixed: Mixed = {};
    expect(createJsonSchemaFn(mixed)()).toEqual(createJsonSchemaFn<Mixed>()());
  });

  test('closed keys with patterns, declared or not', () => {
    const closed = RT.object({a: TF.string()}, {
      patternProperties: {'^x_': TF.string()},
      closed: ['a'],
      closedPatterns: ['^x_'],
    } as const);
    const wires = {
      good: [{a: '1'}, {a: '1', x_1: 'a'}],
      bad: [
        {a: '1', b: 1},
        {a: '1', x_1: 1},
      ],
    };
    expectSameVerdicts(createJsonSchemaFn(closed)(), createJsonDecoderFn(closed), createValidateFn(closed), wires);
    type Extra = TF.FormattedObject<{a: string}, {closed: ['a', 'b']; closedPatterns: ['^y']}>;
    const extraWires = {good: [{a: '1'}, {a: '1', b: 2, y1: 3}], bad: [{a: '1', c: 1}]};
    // Not decoded: the decoder drops the keys the closed list is about.
    expectSameVerdicts(createJsonSchemaFn<Extra>()(), JSON.parse, createValidateFn<Extra>(), extraWires);
    type Sealed = TF.FormattedObject<Record<string, number>, {closed: []}>;
    const sealedWires = {good: [{}], bad: [{a: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Sealed>()(), createJsonDecoderFn<Sealed>(), createValidateFn<Sealed>(), sealedWires);
  });

  test('stacked contains and propertyNames', () => {
    type Both = TF.FormattedArray<string[], {contains: 'a'}> & TF.FormattedArray<string[], {contains: 'b'}>;
    const wires = {good: [['a', 'b', 'c']], bad: [['a'], ['b'], []]};
    expectSameVerdicts(createJsonSchemaFn<Both>()(), createJsonDecoderFn<Both>(), createValidateFn<Both>(), wires);
    type Named = TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{minLength: 2}>}> &
      TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{maxLength: 3}>}>;
    const namedWires = {good: [{}, {ab: 1, abc: 2}], bad: [{a: 1}, {abcd: 1}]};
    expectSameVerdicts(createJsonSchemaFn<Named>()(), createJsonDecoderFn<Named>(), createValidateFn<Named>(), namedWires);
  });

  test('a branded type keeps its base check', () => {
    type UserId = string & {readonly __brand: 'UserId'};
    const wires = {good: ['a'], bad: [1, null]};
    expectSameVerdicts(createJsonSchemaFn<UserId>()(), createJsonDecoderFn<UserId>(), createValidateFn<UserId>(), wires);
    const userId = 'a' as UserId;
    expect(createJsonSchemaFn(userId)()).toEqual(createJsonSchemaFn<UserId>()());
  });

  test('a union arm or member that is never sent', () => {
    type Marked = {when: Date | symbol; tag: symbol; run: () => void; codes: symbol[]; note: string};
    const wires = {good: [{when: '2020-01-01T00:00:00.000Z', note: 'x'}], bad: [{when: 1, note: 'x'}, {note: 'x'}]};
    expectSameVerdicts(createJsonSchemaFn<Marked>()(), createJsonDecoderFn<Marked>(), createValidateFn<Marked>(), wires);
    const encode = createJsonEncoderFn<Marked>();
    const marked: Marked = {when: new Date(0), tag: Symbol('t'), run: () => {}, codes: [], note: 'x'};
    expectAcceptsEncoded<Marked>(createJsonSchemaFn<Marked>(), encode, [marked]);
    expect(createJsonSchemaFn(marked)()).toEqual(createJsonSchemaFn<Marked>()());
  });
});

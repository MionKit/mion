import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonParseFn,
  createParseFn,
  isParseValidationError,
  PARSE_VALIDATION_ERROR_PREFIX,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {shapeSample, validShapeJson, wrongShapeCases, type Shape, type WrongShapeCase} from './wrongShapeCases.ts';

function caught(fn: () => unknown): unknown {
  try {
    fn();
  } catch (err) {
    return err;
  }
  return undefined;
}

function expectShapeError(err: unknown, testCase: WrongShapeCase): void {
  expect(isParseValidationError(err)).toBe(true);
  expect((err as Error).message).toBe(
    `${PARSE_VALIDATION_ERROR_PREFIX}: expected ${testCase.expected} at ${testCase.path}, got ${testCase.got}`
  );
}

describe('wrong-shape JSON: a short parse error with expected, path and got', () => {
  const parseStatic = createJsonParseFn<Shape>();
  const parseReflect = createJsonParseFn(shapeSample);
  const decodeStatic = createJsonDecoderFn<Shape>();
  const decodeReflect = createJsonDecoderFn(shapeSample);

  it('parses and decodes the valid wire (static and reflection)', () => {
    for (const fn of [parseStatic, parseReflect, decodeStatic, decodeReflect]) {
      expect(fn(validShapeJson)).toEqual(shapeSample);
    }
  });

  for (const testCase of wrongShapeCases) {
    it(`createJsonParseFn: ${testCase.name} (static and reflection)`, () => {
      expectShapeError(
        caught(() => parseStatic(testCase.json)),
        testCase
      );
      expectShapeError(
        caught(() => parseReflect(testCase.json)),
        testCase
      );
    });

    it(`createJsonDecoderFn: ${testCase.name} (static and reflection)`, () => {
      for (const decode of [decodeStatic, decodeReflect]) {
        const err = caught(() => decode(testCase.json));
        // A Node decoder checks only what it converts; native checks the whole wire, so it always throws.
        if (testCase.nodeDecoderThrows || err !== undefined) expectShapeError(err, testCase);
      }
    });
  }

  it('createParseFn reports the same fields on an already parsed value (static and reflection)', () => {
    const parseValueStatic = createParseFn<Shape>();
    const parseValueReflect = createParseFn(shapeSample);
    for (const testCase of wrongShapeCases) {
      const value: unknown = JSON.parse(testCase.json);
      expectShapeError(
        caught(() => parseValueStatic(value)),
        testCase
      );
      expectShapeError(
        caught(() => parseValueReflect(value)),
        testCase
      );
    }
  });

  it('a decoder keeps a TypeError its typed body raises itself: an invalid URL string', () => {
    const decodeUrl = createJsonDecoderFn<{home: URL}>();
    const err = caught(() => decodeUrl('{"home":"not a url"}'));
    expect(err instanceof TypeError).toBe(true);
    expect(isParseValidationError(err)).toBe(false);
  });

  it('a nested named type prefixes its path with where its parent read it', () => {
    interface Leaf {
      n: number;
    }
    interface Tree {
      leaves: Leaf[];
      byName: Map<string, Leaf>;
    }
    const parse = createJsonParseFn<Tree>();
    const atArray = caught(() => parse('{"leaves":[{"n":1},{"n":"2"}],"byName":[]}'));
    expect((atArray as Error).message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: expected number at $.leaves[1].n, got string`);
    const atMap = caught(() => parse('{"leaves":[],"byName":[["a",{"n":null}]]}'));
    expect((atMap as Error).message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: expected number at $.byName[0][1].n, got null`);
  });

  it('a value the parser just built keeps its wire path (static and reflection)', () => {
    interface Built {
      few: TF.FormattedArray<Date[], {maxItems: 1}>;
      late: TF.Date<{min: '2020-01-01T00:00:00Z'}>;
      extra: TF.FormattedObject<Record<string, unknown>, {patternProperties: {'^o_': Record<string, number>}}>;
    }
    const at = '2026-01-01T00:00:00.000Z';
    const sample: Built = {few: [new Date(at)], late: new Date(at), extra: {o_1: {a: 1}}};
    const parseStatic = createJsonParseFn<Built>();
    const parseReflect = createJsonParseFn(sample);
    for (const parse of [parseStatic, parseReflect]) {
      expect(parse(`{"few":["${at}"],"late":"${at}","extra":{"o_1":{"a":1}}}`)).toEqual(sample);
      for (const [json, message] of [
        [`{"few":["${at}","${at}"],"late":"${at}","extra":{}}`, 'expected formattedArray at $.few, got array'],
        ['{"few":[],"late":"2019-01-01T00:00:00.000Z","extra":{}}', 'expected nativeDate at $.late, got object'],
        [`{"few":[],"late":"${at}","extra":{"o_1":5}}`, 'expected object at $.extra.o_1, got number'],
      ]) {
        expect((caught(() => parse(json!)) as Error).message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: ${message}`);
      }
    }
  });
});

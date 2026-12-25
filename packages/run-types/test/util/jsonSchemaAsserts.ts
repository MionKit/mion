// Checks a JSON Schema document with Ajv, a standard validator.

import {expect} from 'vitest';
import {Ajv2020} from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';
import type {JsonEncoderFn, JsonSchemaFn} from '@mionjs/run-types';

// Ajv divides a fractional `multipleOf` step exactly, where the validator allows for rounding.
export const ajv = new Ajv2020({strict: false, multipleOfPrecision: 12});
(addFormats as unknown as (instance: Ajv2020) => void)(ajv);

export type Doc = Record<string, unknown>;

/** Every wire value gets one verdict, from the document and from decoding then validating. **/
export function expectSameVerdicts(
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
export function expectAcceptsEncoded<T>(toDoc: JsonSchemaFn, encode: JsonEncoderFn<T>, values: T[]): void {
  for (const doc of [toDoc(), toDoc({libraryOptions: {encoderStrategy: 'clone'}})]) {
    const accepts = ajv.compile(doc);
    for (const value of values) {
      const wire = encode(value)!;
      expect(accepts(JSON.parse(wire)), `${wire} against ${JSON.stringify(doc)}`).toBe(true);
    }
  }
}

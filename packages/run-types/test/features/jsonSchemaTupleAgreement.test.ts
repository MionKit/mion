// A tuple's JSON Schema document read by a standard validator (Ajv) against what the encoder writes, in both tuple wires:
// this file runs with fixedTuples off and on.

import {describe, expect, test} from 'vitest';
import {createJsonEncoderFn, createJsonSchemaFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
import {ajv, expectAcceptsEncoded} from '../util/jsonSchemaAsserts.ts';

describe('a tuple document accepts what the encoder writes', () => {
  test('optional and rest items', () => {
    type Entry = [id: number, note?: string, ...when: Date[]];
    const entries: Entry[] = [[1], [1, 'a'], [1, 'a', new Date(0), new Date(1)], [1, undefined, new Date(0)]];
    expectAcceptsEncoded(createJsonSchemaFn<Entry>(), createJsonEncoderFn<Entry>(), entries);
    expect(createJsonSchemaFn(entries[0])()).toEqual(createJsonSchemaFn<Entry>()());
    const accepts = ajv.compile(createJsonSchemaFn<Entry>()());
    const wire = createJsonEncoderFn<Entry>()([1])!;
    expect(accepts(JSON.parse(wire.replace('1', '"1"'))), wire).toBe(false);
  });

  test('object items, closed for the clone encoder', () => {
    type Pair = [{a: number}, {b: string}?];
    const pairs: Pair[] = [[{a: 1}], [{a: 1}, {b: 'x'}], [{a: 1}, undefined]];
    expectAcceptsEncoded(createJsonSchemaFn<Pair>(), createJsonEncoderFn<Pair>(), pairs);
    expect(createJsonSchemaFn(pairs[0])()).toEqual(createJsonSchemaFn<Pair>()());
  });

  test('a count or a contains rule on a tuple', () => {
    type Counted = TF.FormattedArray<[string, (string | undefined)?, ...string[]], {minItems: 2; contains: 'a'}>;
    const counted = [
      ['a', 'b'],
      ['x', 'y', 'a'],
    ] as unknown as Counted[];
    expectAcceptsEncoded(createJsonSchemaFn<Counted>(), createJsonEncoderFn<Counted>(), counted);
    expect(createJsonSchemaFn(counted[0])()).toEqual(createJsonSchemaFn<Counted>()());
  });
});

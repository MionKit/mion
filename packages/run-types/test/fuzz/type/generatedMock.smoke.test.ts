// Which mock answers `createMockDataFn<T>()` in the type fuzz fixture, over fixed shapes so it does not depend on the draw.

import {describe, expect, it} from 'vitest';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {compileType, openClient} from './typeFuzzHarness.ts';
import type {GeneratedType, TypeShape} from '../core/typeGen.ts';

const root = (shape: TypeShape): GeneratedType => ({decls: [], root: shape});

const NUMBER: TypeShape = {kind: 'number'};
const STRING: TypeShape = {kind: 'string'};
const BOOLEAN: TypeShape = {kind: 'boolean'};
const OBJECT: TypeShape = {
  kind: 'object',
  props: [
    {name: 'a', optional: false, readonly: false, method: false, shape: STRING},
    {name: 'b', optional: true, readonly: false, method: false, shape: NUMBER},
  ],
};

const GENERATED: Record<string, GeneratedType> = {
  string: root({kind: 'string'}),
  literal: root({kind: 'literal', value: 'on'}),
  enum: {
    decls: [
      {
        kind: 'enum',
        name: 'Level',
        members: [
          {name: 'Low', value: 1},
          {name: 'High', value: 'high'},
        ],
      },
    ],
    root: {kind: 'ref', name: 'Level'},
  },
  'string[]': root({kind: 'array', elem: STRING}),
  'string[][]': root({kind: 'array', elem: {kind: 'array', elem: STRING}}),
  '[number, string?]': root({kind: 'tuple', elems: [NUMBER, STRING], optionalFrom: 1}),
  '[number, ...string[]]': root({kind: 'tuple', elems: [NUMBER], rest: STRING}),
  '{a: string; b?: number}': root(OBJECT),
  '{a: string; b?: number}[]': root({kind: 'array', elem: OBJECT}),
  '{a: string; [k: string]: string}': root({
    kind: 'object',
    props: [{name: 'a', optional: false, readonly: false, method: false, shape: STRING}],
    index: STRING,
    indexKey: ['string'],
  }),
  'Record<string, number>': root({kind: 'record', value: NUMBER}),
  'a named array in a tuple': {
    decls: [{kind: 'type', name: 'Row', shape: {kind: 'array', elem: STRING}}],
    root: {
      kind: 'tuple',
      elems: [
        {kind: 'ref', name: 'Row'},
        {kind: 'ref', name: 'Row'},
      ],
    },
  },
};

const WALKED: Record<string, GeneratedType> = {
  'Date[]': root({kind: 'array', elem: {kind: 'date'}}),
  'a formatted string': root({kind: 'format', name: 'maxLen8'}),
};

describe('the mock of the type fuzz fixture', () => {
  runIfBinary(it)(
    'runs the generated function for the kinds that have one, else the walker',
    async () => {
      const client = openClient();
      try {
        for (const [title, gen] of Object.entries(GENERATED)) {
          const {wired, generatedMock} = await compileType(client, gen);
          wired.mock!();
          wired.mockFull!();
          expect(generatedMock, title).toEqual({runs: 2});
        }
        for (const [title, gen] of Object.entries(WALKED)) {
          const {wired, generatedMock} = await compileType(client, gen);
          expect(wired.mock!(), title).toBeDefined();
          expect(generatedMock, title).toBeUndefined();
        }
      } finally {
        client.close();
      }
    },
    60_000
  );
});

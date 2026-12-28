// Which mock answers `createMockDataFn<T>()` in the type fuzz fixture, over fixed shapes so it does not depend on the draw.

import {describe, expect, it} from 'vitest';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {compileType, openClient} from './typeFuzzHarness.ts';
import type {Decl, GeneratedType, TypeShape} from '../core/typeGen.ts';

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

const required = (name: string, shape: TypeShape) => ({name, optional: false, readonly: false, method: false, shape});
const maybe = (name: string, shape: TypeShape) => ({...required(name, shape), optional: true});
const TEXT_OR_NUMBER: TypeShape = {kind: 'union', members: [STRING, NUMBER]};
const OBJECTS: TypeShape = {kind: 'union', members: [OBJECT, {kind: 'object', props: [required('on', BOOLEAN)]}]};

const GENERATED: Record<string, GeneratedType> = {
  string: root({kind: 'string'}),
  'a formatted string': root({kind: 'format', name: 'maxLen8'}),
  'a date text': root({kind: 'format', name: 'date'}),
  'a list of a date-time text': root({kind: 'array', elem: {kind: 'format', name: 'dateTime'}}),
  'a list of a pattern': root({kind: 'array', elem: {kind: 'format', name: 'emailish'}}),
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
  'string | number': root(TEXT_OR_NUMBER),
  'Date[]': root({kind: 'array', elem: {kind: 'date'}}),
  'Date | string': root({kind: 'union', members: [{kind: 'date'}, STRING]}),
  'Date | (() => string)': root({kind: 'union', members: [{kind: 'date'}, {kind: 'function', params: [], ret: STRING}]}),
  'Map<string, Set<number>>': root({kind: 'map', key: STRING, value: {kind: 'set', elem: NUMBER}}),
  '{later: Promise<number>; pattern: RegExp; bytes?: ArrayBuffer}': root({
    kind: 'object',
    props: [
      required('later', {kind: 'promise', value: NUMBER}),
      required('pattern', {kind: 'regexp'}),
      maybe('bytes', {kind: 'arraybuffer'}),
    ],
  }),
  'a class with a date': {
    decls: [{kind: 'class', name: 'Visit', props: [required('at', {kind: 'date'})]}],
    root: {kind: 'ref', name: 'Visit'},
  },
  '{a: string; b?: number} | {on: boolean}': root(OBJECTS),
  "{kind: 'on'; a: string} | {kind: 'off'}": root({
    kind: 'union',
    members: [
      {kind: 'object', props: [required('kind', {kind: 'literal', value: 'on'}), required('a', STRING)]},
      {kind: 'object', props: [required('kind', {kind: 'literal', value: 'off'})]},
    ],
  }),
  '{u: string | number; o: {a: string; b?: number} | {on: boolean}}': root({
    kind: 'object',
    props: [required('u', TEXT_OR_NUMBER), required('o', OBJECTS)],
  }),
  '{a: string; [k: string]: string | number}': root({
    kind: 'object',
    props: [required('a', STRING)],
    index: TEXT_OR_NUMBER,
    indexKey: ['string'],
  }),
};

const type = (name: string, shape: TypeShape): Decl => ({kind: 'type', name, shape});
const ref = (name: string): TypeShape => ({kind: 'ref', name});
const LOOPS: Record<string, GeneratedType> = {
  'Tree: {v: string; next?: Tree}': {
    decls: [type('Tree', {kind: 'object', props: [required('v', STRING), maybe('next', ref('Tree'))]})],
    root: ref('Tree'),
  },
  'A: {b?: B}, B: {a: A[]}': {
    decls: [
      type('A', {kind: 'object', props: [maybe('b', ref('B'))]}),
      type('B', {kind: 'object', props: [required('a', {kind: 'array', elem: ref('A')})]}),
    ],
    root: ref('A'),
  },
  'Log: {at: a date text; next?: Log}': {
    decls: [type('Log', {kind: 'object', props: [required('at', {kind: 'format', name: 'date'}), maybe('next', ref('Log'))]})],
    root: ref('Log'),
  },
  'J: string | J[] | {[key: string]: J}': {
    decls: [
      type('J', {
        kind: 'union',
        members: [STRING, {kind: 'array', elem: ref('J')}, {kind: 'object', props: [], index: ref('J'), indexKey: ['string']}],
      }),
    ],
    root: ref('J'),
  },
};

// Its rules have no generated mock.
const FEW: TypeShape = {kind: 'array', elem: STRING, structural: {maxItems: 2}};
const WALKED: Record<string, GeneratedType> = {
  'a list of a short list': root({kind: 'array', elem: FEW}),
  'a short list': root(FEW),
  'a loop that holds a short list': {
    decls: [type('Log', {kind: 'object', props: [required('at', FEW), maybe('next', ref('Log'))]})],
    root: ref('Log'),
  },
};

describe('the mock of the type fuzz fixture', () => {
  runIfBinary(it)(
    'runs the generated function for the kinds that have one, else the walker',
    async () => {
      const client = openClient();
      try {
        for (const [title, gen] of Object.entries({...GENERATED, ...LOOPS})) {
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

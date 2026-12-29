// Which mock answers `createMockDataFn<T>()` in the type fuzz fixture, over fixed shapes so it does not depend on the draw.

import {describe, expect, it} from 'vitest';
import {getRunType, type RunType} from '@mionjs/run-types';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {compileType, openClient} from './typeFuzzHarness.ts';
import {ALL_FORMAT_LEAVES, DATA_GEN_OPTIONS, genType, type Decl, type GeneratedType, type TypeShape} from '../core/typeGen.ts';
import {withSeededRandom} from '../core/seededRng.ts';
import {checkSameValues} from '../../util/sameValues.ts';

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
  'a named generator': root({kind: 'format', name: 'cityName'}),
  'a generator in a union': root({kind: 'union', members: [{kind: 'format', name: 'cityName'}, NUMBER]}),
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
  'a short list of different texts': root({kind: 'array', elem: STRING, structural: {maxItems: 2, uniqueItems: true}}),
  'a short Set': root({kind: 'set', elem: STRING, structural: {maxItems: 2}}),
  'a short Map': root({kind: 'map', key: STRING, value: NUMBER, structural: {minItems: 1, maxItems: 2}}),
  'a record of one or two keys': root({kind: 'record', value: NUMBER, structural: {minProperties: 1, maxProperties: 2}}),
  'a short list with a rule for some items': root({
    kind: 'array',
    elem: TEXT_OR_NUMBER,
    structural: {maxItems: 3, contains: {min: 1, max: 2}},
  }),
  'a short Map with a rule for some entries': root({
    kind: 'map',
    key: STRING,
    value: TEXT_OR_NUMBER,
    structural: {maxItems: 3, contains: {min: 1}},
  }),
  'a record with a rule for some keys': root({kind: 'record', value: TEXT_OR_NUMBER, structural: {patternProps: true}}),
  'a record with short names': root({kind: 'record', value: NUMBER, structural: {propNames: true}}),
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

// A member with an empty name has no generated mock.
const HOLDER: TypeShape = {kind: 'object', props: [required('', NUMBER)]};
const WALKED: Record<string, GeneratedType> = {
  'a list of an object with an empty name': root({kind: 'array', elem: HOLDER}),
  'an object with an empty name': root(HOLDER),
  'a loop that holds an object with an empty name': {
    decls: [type('Log', {kind: 'object', props: [required('at', HOLDER), maybe('next', ref('Log'))]})],
    root: ref('Log'),
  },
};

// No value fits it. A declaration, not a leaf of the pool, which would make every type that draws it throw.
const NEVER: TypeShape = {kind: 'ref', name: 'NeverFits'};
const NEVER_DECL =
  "type NeverFits = import('@mionjs/run-types/formats').String<{generator: 'city'; pattern: {source: '^[0-9]+!$'}}>;";

/** NeverFits inside `depth` random wrappers. **/
function buried(depth: number): TypeShape {
  if (depth === 0) return NEVER;
  const inner = buried(depth - 1);
  const wraps: TypeShape[] = [
    {kind: 'object', props: [required('n', NUMBER), required('deep', inner)]},
    {kind: 'object', props: [maybe('deep', inner)]},
    {kind: 'tuple', elems: [STRING, inner]},
    {kind: 'array', elem: inner},
    {kind: 'union', members: [inner, BOOLEAN]},
  ];
  return wraps[Math.floor(Math.random() * wraps.length)]!;
}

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

  runIfBinary(it)(
    'goes to the same next arm as the walker when a generator finds no value, wherever it is',
    async () => {
      const client = openClient();
      let throws = 0;
      try {
        const never = await compileType(client, {decls: [], root: NEVER}, {name: 'DataOnly', decl: NEVER_DECL});
        const neverType = getRunType(undefined, never.reflectionIds.type as never) as RunType;
        const alone = await checkSameValues(neverType, {title: never.source, seeds: [1], calls: 5});
        expect([alone.generated, alone.difference, alone.throws]).toEqual([true, undefined, 5]);
        for (let seed = 1; seed <= 40; seed++) {
          const gen = withSeededRandom(seed, () => {
            const other = genType({
              ...DATA_GEN_OPTIONS,
              named: false,
              formatLeafPool: ALL_FORMAT_LEAVES,
            });
            return {decls: other.decls, root: {kind: 'union', members: [buried(seed % 4), other.root]} as TypeShape};
          });
          const {reflectionIds, source, evalError, resolverError} = await compileType(client, gen, {
            name: 'DataOnly',
            decl: NEVER_DECL,
          });
          expect(evalError ?? resolverError, source).toBeUndefined();
          const runType = getRunType(undefined, reflectionIds.type as never) as RunType;
          const report = await checkSameValues(runType, {title: source, seeds: [1, 2, 3, 4]});
          expect(report.difference, source).toBeUndefined();
          expect(report.generated, source).toBe(true);
          throws += report.throws;
        }
      } finally {
        client.close();
      }
      expect(throws).toBeLessThan(200);
    },
    60_000
  );
});

// G5 regression: a Map / Set whose value type holds a union of object members. The flat-union encoder envelopes
// object members `[-1, …]`, so `isJsonCompatible` must call such a union non-compatible, or the Map/Set clone-encode
// fast path (`Array.from(v)`) skips the envelope the decoder still unwraps (a bad union index / a dropped value).
import {describe, it, expect} from 'vitest';
import {openClient, compileType, hasBinary} from './typeFuzzHarness.ts';
import {typecheckGeneratedType} from './tsValidate.ts';
import type {GeneratedType, TypeShape} from '../core/typeGen.ts';

function lit(value: string): TypeShape {
  return {kind: 'literal', value};
}
function tagged(tag: string): TypeShape {
  return {kind: 'object', props: [{name: 'kind', optional: false, readonly: false, method: false, shape: lit(tag)}]};
}
const union2: TypeShape = {kind: 'union', members: [tagged('t0'), tagged('t1')]};

const cases: {title: string; root: TypeShape; value: () => unknown; expected: () => unknown}[] = [
  {
    title: 'Map<string, union>',
    root: {kind: 'map', key: {kind: 'string'}, value: union2},
    value: () => new Map([['a', {kind: 't1'}]]),
    expected: () => new Map([['a', {kind: 't1'}]]),
  },
  {
    title: 'Set<union>',
    root: {kind: 'set', elem: union2},
    value: () => new Set([{kind: 't0'}, {kind: 't1'}]),
    expected: () => new Set([{kind: 't0'}, {kind: 't1'}]),
  },
  {
    title: 'Set<Map<string, Record<string, union>>>',
    root: {
      kind: 'set',
      elem: {kind: 'map', key: {kind: 'string'}, value: {kind: 'record', value: union2}},
    },
    value: () => new Set([new Map([['x', {a: {kind: 't1'}, b: {kind: 't0'}}]])]),
    expected: () => new Set([new Map([['x', {a: {kind: 't1'}, b: {kind: 't0'}}]])]),
  },
];

describe('Map/Set value-type containing a union of object members', () => {
  for (const {title, root, value, expected} of cases) {
    (hasBinary() ? it : it.skip)(`round-trips the envelope on the JSON wire: ${title}`, () => {
      const gen: GeneratedType = {decls: [], root};
      expect(typecheckGeneratedType(gen), `${title} must be valid TypeScript`).toEqual([]);
      const client = openClient();
      return compileType(client, gen)
        .then((compiled) => {
          expect(compiled.resolverError, compiled.resolverError).toBeUndefined();
          expect(compiled.evalError, compiled.evalError).toBeUndefined();
          const {jsonEncode, jsonDecode} = compiled.wired;
          // JSON wire must round-trip (used to throw on a bad union index).
          expect(jsonDecode!(jsonEncode!(value())!)).toEqual(expected());
        })
        .finally(() => client.close());
    });
  }
});

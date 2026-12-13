// TE6 over a fixed corpus: the wire each keyed encoder writes type-checks against the W_ the typed emit prints.
// To check one more type, add a row: its type, its decls, and values that reach each branch of its wire.
import {describe, expect, it} from 'vitest';
import {hasBinary} from './typeFuzzHarness.ts';
import {checkWireShapes, type WireShapeCase} from './wireShapeOracle.ts';

const date = new Date('2026-01-02T03:04:05.000Z');

const CORPUS: (WireShapeCase & {noScriptc?: true})[] = [
  {name: 'scalars', type: '{s: string; n: number; b: boolean; z: null}', values: () => [{s: 'a', n: 1, b: true, z: null}]},
  {
    name: 'bigint and date',
    type: '{big: bigint; d: Date; u: URL}',
    values: () => [{big: 1n, d: date, u: new URL('https://a.b/')}],
  },
  {name: 'optional keys', type: '{a?: string; b?: number}', values: () => [{}, {a: 'x'}, {a: 'x', b: 2}]},
  {name: 'readonly', type: '{readonly a: readonly string[]}', values: () => [{a: ['x']}]},
  {name: 'undefined array', type: 'undefined[]', values: () => [[undefined, undefined], []]},
  {name: 'void in an object', type: '{v: void; w: number}', values: () => [{v: undefined, w: 1}]},
  {
    name: 'required unknown and any',
    type: '{k: unknown; a: any}',
    values: () => [
      {k: undefined, a: undefined},
      {k: 1, a: 'x'},
    ],
  },
  {name: 'unknown array', type: 'unknown[]', values: () => [[undefined, 1, 'x']]},
  {name: 'tuple with undefined', type: '[undefined, string]', values: () => [[undefined, 'x']]},
  // A Date in each tuple: an all-JSON tuple has a noop encoder, which names no W_.
  {
    name: 'optional tuple',
    type: '[Date, string?, boolean?]',
    values: () => [[date], [date, 'x'], [date, 'x', true], [date, undefined, true]],
  },
  {name: 'rest tuple', type: '[Date, ...string[]]', values: () => [[date], [date, 'a', 'b']]},
  {
    name: 'middle rest tuple',
    type: '[Date, ...string[], number]',
    values: () => [
      [date, 1],
      [date, 'a', 'b', 2],
    ],
    noScriptc: true,
  },
  {
    name: 'set and map',
    type: '{s: Set<string>; m: Map<string, Date>}',
    values: () => [{s: new Set(['a']), m: new Map([['k', date]])}],
  },
  {name: 'set of undefined', type: 'Set<undefined>', values: () => [new Set([undefined])]},
  {name: 'map to undefined', type: 'Map<string, undefined>', values: () => [new Map([['k', undefined]])]},
  {name: 'record', type: 'Record<string, number>', values: () => [{}, {a: 1}]},
  {name: 'index with props', type: '{id: number; [k: string]: number}', values: () => [{id: 1, x: 2}]},
  {name: 'scalar union', type: 'string | number', values: () => ['x', 1]},
  {name: 'union with undefined', type: '{u: string | undefined}', values: () => [{u: 'x'}, {u: undefined}]},
  {name: 'array of union with undefined', type: '(string | undefined)[]', values: () => [['x', undefined]]},
  {name: 'date union', type: 'Date | string', values: () => [date, 'x']},
  {name: 'object union', type: '{a: string} | {b: number}', values: () => [{a: 'x'}, {b: 1}]},
  {
    name: 'discriminated union',
    type: "{kind: 'a'; a: Date} | {kind: 'b'; b: bigint}",
    values: () => [
      {kind: 'a', a: date},
      {kind: 'b', b: 2n},
    ],
  },
  {
    name: 'literals',
    type: "{l: 'x' | 1 | true; big: 5n}",
    values: () => [
      {l: 'x', big: 5n},
      {l: 1, big: 5n},
    ],
  },
  {name: 'enum', decls: 'enum E {A = 1, B = "b"}', type: '{e: E}', values: () => [{e: 1}, {e: 'b'}]},
  {
    name: 'class',
    decls: 'class P {x = 1; d = new Date(0); m(): number { return 1; }}',
    type: 'P',
    values: () => [{x: 2, d: date}],
  },
  {
    // JSON.stringify writes private and protected fields, so the encoders do and W_ has them; `#c` is not written.
    name: 'private and protected fields',
    decls: "class Q {private a = 1; protected b = 'x'; #c = 2; d = new Date(0); read(): number { return this.#c; }}",
    type: 'Q',
    values: () => [{a: 1, b: 'x', d: date}],
  },
  {
    name: 'recursive',
    decls: 'interface Node {v: number; next?: Node}',
    type: 'Node',
    values: () => [{v: 1}, {v: 1, next: {v: 2}}],
  },
  {name: 'non-data member dropped', type: '{a: number; f: () => void; s?: symbol}', values: () => [{a: 1, f: () => undefined}]},
  {name: 'optional RegExp dropped', type: '{a: number; r?: RegExp}', values: () => [{a: 1, r: /x/}, {a: 1}]},
  {
    name: 'non-enumerable member of a union arm',
    type: "{kind: 'a';\n/** @nonEnumerable */\nhidden?: string} | {kind: 'b'; n: Date}",
    values: () => [{kind: 'a', hidden: 'h'}, {kind: 'a'}, {kind: 'b', n: date}],
  },
  {
    // TypeScript refuses an object literal without the key against `toString?: string`, so only present values.
    name: 'Object.prototype names',
    type: '{toString?: string; valueOf?: Date; a: number}',
    values: () => [{toString: 's', valueOf: date, a: 1}],
  },
  {name: 'nested arrays', type: '{grid: (number | null)[][]}', values: () => [{grid: [[1, null], []]}]},
];

describe('fuzz / wire shape — the encoded wire type-checks against W_', () => {
  const register = hasBinary() ? it : it.skip;

  for (const target of [undefined, 'scriptc'] as const) {
    register(
      `${target ?? 'ts'}: every corpus wire is a W_`,
      async () => {
        // scriptc refuses `any`, `unknown` and a rest before the last slot: nothing typed to check there.
        const cases = target ? CORPUS.filter((row) => !row.noScriptc && !/\b(any|unknown)\b/.test(row.type)) : CORPUS;
        const result = await checkWireShapes(cases, target);
        expect(result.errors).toEqual([]);
        // Anti-vacuity: at least one wire per row.
        expect(result.wires).toBeGreaterThanOrEqual(cases.length);
      },
      300_000
    );
  }

  register(
    'negative control: a wire of the wrong shape fails the check',
    async () => {
      const result = await checkWireShapes([
        {name: 'wrong kind', type: '{a: Date}', values: () => [{a: date}], extraWires: ['{"a":1}']},
        {name: 'extra key', type: '{a: Date}', values: () => [{a: date}], extraWires: ['{"a":"x","b":2}']},
        {name: 'null slot', type: '[Date]', values: () => [[date]], extraWires: ['[null]']},
      ]);
      expect(result.errors.map((line) => line.split(':')[0]).sort()).toEqual(['extra key', 'null slot', 'wrong kind']);
    },
    120_000
  );
});

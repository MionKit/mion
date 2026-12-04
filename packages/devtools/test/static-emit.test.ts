// `mion compile --emit-mode static` over the REAL marker package: every case, in both call shapes, answers like the
// emitMode both build, the tree type-checks under the strictest tsconfig, and no module or case file holds an untyped
// word, a registry read or a cast outside the allowed forms.
import {afterAll, beforeAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {hasBinary} from './helpers/inline.ts';
import {strictestTypeCheck} from './helpers/typedEmit.ts';
import {
  compileStatic,
  rewrittenBindings,
  runProject,
  staticModuleViolations,
  tsFilesUnder,
  tupleWire,
  withTupleWire,
  writeStaticProject,
  type StaticCase,
} from './helpers/staticEmit.ts';

const CASES: StaticCase[] = [
  {
    name: 'object',
    source: `interface Address {street: string; zip: number}
export interface T {
  name: string; age?: number; born: Date; big: bigint; tags: string[]; address: Address;
  scores: Record<string, number>; lookup: Map<string, Date>; seen: Set<number>; ok: boolean; nothing: null;
}`,
    valid: `[
  {name: 'a', born: new Date(0), big: 1n, tags: ['x'], address: {street: 's', zip: 1}, scores: {m: 1},
   lookup: new Map([['k', new Date(1)]]), seen: new Set([1, 2]), ok: true, nothing: null},
  {name: 'b', age: 3, born: new Date(5), big: -20n, tags: [], address: {street: '', zip: 0}, scores: {},
   lookup: new Map(), seen: new Set(), ok: false, nothing: null},
]`,
    invalid: `[{name: 1}, null, 'x', {name: 'a', born: 'no', big: 1n, tags: [], address: {street: 's', zip: 1}, scores: {},
   lookup: new Map(), seen: new Set(), ok: true, nothing: null}]`,
    wrongDocs: ['"text"', '[1,2]', '{"name":1}'],
  },
  {
    name: 'tagged',
    source: `export type T = {kind: 'circle'; r: number} | {kind: 'square'; side: number; at: Date};`,
    valid: `[{kind: 'circle', r: 1}, {kind: 'square', side: 2, at: new Date(7)}]`,
    invalid: `[{kind: 'circle', side: 1}, {kind: 'tri'}, 3]`,
    wrongDocs: ['{"kind":"tri"}', '7', '[]'],
    keepUnknownKeys: true,
  },
  {
    name: 'keyed',
    source: `export type T = {a: string} | {b: number; when: Date};`,
    valid: `[{a: 'x'}, {b: 1, when: new Date(3)}]`,
    invalid: `[{a: 1}, {b: 'x'}, {}]`,
    wrongDocs: ['{"c":1}', '"a"'],
    keepUnknownKeys: true,
  },
  {
    name: 'primitives',
    source: `export type T = string | number | Date | bigint | null;`,
    valid: `['s', 1, new Date(9), 5n, null]`,
    invalid: `[true, {}, [1], undefined]`,
    wrongDocs: ['true', '{"x":1}', '[9,1]'],
  },
  {
    name: 'arrayArm',
    source: `export type T = Date[] | number;`,
    valid: `[[new Date(1), new Date(2)], 4, []]`,
    invalid: `[['x'], 'y', [1]]`,
    wrongDocs: ['"q"', '{"a":1}'],
  },
  {
    name: 'mapOrSet',
    source: `export type T = Map<string, number> | Set<string>;`,
    valid: `[new Map([['a', 1]]), new Set(['x'])]`,
    invalid: `[new Map([['a', 'b']]), new Set([1]), {}]`,
    wrongDocs: ['{"a":1}', '"m"'],
  },
  {
    name: 'maybe',
    source: `export interface T {v: string | undefined; w?: Date; n: number | undefined}`,
    valid: `[{v: 'a', n: 1}, {v: undefined, w: new Date(2), n: undefined}]`,
    invalid: `[{v: 1, n: 1}, {v: 'a', w: 'x', n: 1}]`,
    wrongDocs: ['{"v":3}', '"text"'],
  },
  {
    name: 'nestedUnion',
    source: `export interface T {item: {kind: 'a'; d: Date} | {kind: 'b'; big: bigint} | string; list: (number | Date)[]}`,
    valid: `[{item: {kind: 'a', d: new Date(1)}, list: [1, new Date(2)]}, {item: 'x', list: []}, {item: {kind: 'b', big: 3n}, list: [4]}]`,
    invalid: `[{item: 3, list: []}, {item: {kind: 'a', d: 1}, list: []}, {item: 'x', list: ['s']}]`,
    wrongDocs: ['{"item":3,"list":[]}', '{"item":"x","list":"no"}'],
    keepUnknownKeys: true,
  },
  {
    name: 'tree',
    source: `export interface T {value: string; children: T[]; at?: Date}`,
    valid: `[{value: 'a', children: [{value: 'b', children: [], at: new Date(4)}]}, {value: 'c', children: []}]`,
    invalid: `[{value: 'a', children: [{value: 1, children: []}]}, {value: 'a'}]`,
    wrongDocs: ['{"value":"a","children":[{"value":2,"children":[]}]}'],
  },
  {
    name: 'tuple',
    source: `export type T = [string, number, Date];`,
    valid: `[['a', 1, new Date(1)], ['', -1, new Date(0)]]`,
    invalid: `[['a', 1], ['a', 'b', new Date(1)], 'a']`,
    wrongDocs: ['["a",1]', '{"0":"a"}'],
  },
  {
    name: 'literals',
    source: `export type T = {mode: 'a' | 'b' | 3; flag: true | null; list: readonly ('x' | 'y')[]};`,
    valid: `[{mode: 'a', flag: true, list: ['x']}, {mode: 3, flag: null, list: []}]`,
    invalid: `[{mode: 'c', flag: true, list: []}, {mode: 'a', flag: false, list: []}, {mode: 'a', flag: true, list: ['z']}]`,
    wrongDocs: ['{"mode":"c","flag":true,"list":[]}'],
  },
  {
    name: 'formats',
    source: `import type {String as FString} from '@mionjs/run-types/formats';
export interface T {name: FString<{maxLength: 5; trim: true}>; code: FString<{minLength: 2}>}`,
    valid: `[{name: 'ann', code: 'ab'}, {name: ' bo ', code: 'xyz'}]`,
    invalid: `[{name: 'toolongname', code: 'ab'}, {name: 'a', code: 'x'}]`,
    wrongDocs: ['{"name":1,"code":"ab"}'],
  },
  {
    name: 'formatItems',
    source: `import type {String as FString} from '@mionjs/run-types/formats';
export interface T {list: FString<{trim: true; maxLength: 4}>[]}`,
    valid: `[{list: ['ab', 'cd']}, {list: []}]`,
    invalid: `[{list: ['toolong']}, {list: [1]}]`,
    wrongDocs: ['{"list":1}'],
  },
  {
    name: 'nullItems',
    source: `export interface T {list: (Date | null)[]; m: Map<string, Map<string, Date>>; s: Set<{a: number}>}`,
    valid: `[{list: [null, new Date(1)], m: new Map([['x', new Map([['y', new Date(2)]])]]), s: new Set([{a: 1}])}]`,
    invalid: `[{list: [1], m: new Map(), s: new Set()}]`,
    wrongDocs: ['{"list":1}'],
  },
  {
    name: 'brands',
    source: `export type Id = string & {__brand: 'id'};
export type Kg = number & {__unit: 'kg'};
export interface T {id: Id; weights: Record<string, Kg>; at: Date}`,
    valid: `[{id: 'a' as never, weights: {x: 1 as never}, at: new Date(0)}]`,
    invalid: `[{id: 1, weights: {}, at: new Date(0)}]`,
    wrongDocs: ['{"id":1}'],
  },
  {
    name: 'brandRoot',
    source: `export type T = number & {__unit: 'kg'}`,
    valid: `[1 as never]`,
    invalid: `['x']`,
    wrongDocs: ['"x"'],
  },
  {
    name: 'undefinedValues',
    source: `export interface T {gone: Record<string, undefined>; n: number}`,
    valid: `[{gone: {a: undefined}, n: 1}, {gone: {}, n: 2}]`,
    invalid: `[{gone: {a: 1}, n: 1}]`,
    wrongDocs: ['{"gone":1,"n":1}'],
  },
  {
    name: 'readonlyMembers',
    source: `export interface T {readonly list: readonly Date[]; readonly m: ReadonlyMap<string, number>; readonly s: ReadonlySet<bigint>}`,
    valid: `[{list: [new Date(1)], m: new Map([['a', 1]]), s: new Set([1n])}]`,
    invalid: `[{list: [1], m: new Map(), s: new Set()}]`,
    wrongDocs: ['{"list":1}'],
  },
  {
    name: 'nestedTuples',
    source: `export type T = {pairs: [string, Date][]; opt?: [number, bigint]};`,
    valid: `[{pairs: [['a', new Date(1)]]}, {pairs: [], opt: [1, 2n]}]`,
    invalid: `[{pairs: [['a', 1]]}]`,
    wrongDocs: ['{"pairs":[[1]]}'],
  },
  {
    name: 'optionalUndefined',
    source: `export interface T {u?: Date | undefined; n: number}`,
    valid: `[{n: 1}, {u: undefined, n: 2}, {u: new Date(3), n: 3}]`,
    invalid: `[{u: 1, n: 1}, {}]`,
    wrongDocs: ['{"u":1,"n":1}'],
  },
];

// A static validator takes the typed value only. STRICT_SOURCE is built; strictCheck is written next to its output
// after the build, never built, as `unknown` passes the public `(v: unknown) => boolean` the source is checked with.
// The unknown-keys calls pull the key-count pure function and a helper over a mapped list into the scanned tree.
const STRICT_SOURCE = `import {createValidateFn, createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface User {name: string}
declare const sample: User;
export const sampleOk: boolean = createValidateFn<User>()(sample);
interface Box {id: number; item: {kind: 'a'; n: number} | {kind: 'b'; s: string}}
declare const box: Box;
export const boxOk: boolean = createValidateFn<Box>(undefined, {checkUnionUnknowns: true})(box);
interface Nested {id: number; inner: {x: string; list: {y: number}[]}}
declare const nested: Nested;
export const stripped: Nested = createRemoveUnknownKeysFn<Nested>()(nested);
`;

/** Calls the validator STRICT_SOURCE was rewritten to with an `unknown` value, which must be a type error. **/
function strictCheck(builtSource: string): string {
  const name = /sampleOk: boolean = (__rt_\w+)\(/.exec(builtSource)?.[1] ?? '';
  const imported = new RegExp(`import \\{${name}\\} from '[^']+';`).exec(builtSource);
  if (!name || !imported) throw new Error(`no generated validator imported:\n${builtSource}`);
  return `${imported[0]}
declare const loose: unknown;
// @ts-expect-error a static validator refuses a value of type unknown
export const refused: boolean = ${name}(loose);
`;
}

const run = hasBinary() ? describe : describe.skip;

run('mion compile --emit-mode static', () => {
  let base = '';
  let staticDir = '';
  let staticRun: ReturnType<typeof runProject> = {};
  let bothRun: ReturnType<typeof runProject> = {};

  beforeAll(() => {
    base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-static-emit-'));
    staticDir = writeStaticProject(path.join(base, 'static'), CASES);
    fs.writeFileSync(path.join(staticDir, 'src', 'strictSource.ts'), STRICT_SOURCE);
    const bothDir = writeStaticProject(path.join(base, 'both'), CASES);
    const built = compileStatic(staticDir, 'static', 'static-emit');
    expect(built.status, built.report).toBe(0);
    const both = compileStatic(bothDir, 'both', 'static-emit-both');
    expect(both.status, both.report).toBe(0);
    const builtSource = fs.readFileSync(path.join(staticDir, 'dist', 'strictSource.ts'), 'utf8');
    fs.writeFileSync(path.join(staticDir, 'dist', 'strictCheck.ts'), strictCheck(builtSource));
    staticRun = runProject(staticDir, 'ts');
    bothRun = runProject(bothDir, 'js');
  }, 240_000);

  afterAll(() => {
    if (base) fs.rmSync(base, {recursive: true, force: true});
  });

  it('type checks the whole static tree under the strictest tsconfig', () => {
    expect(strictestTypeCheck(staticDir, ['dist', '.mion'])).toBe('');
  });

  it('types a static validator as taking the typed value: an unknown argument is a type error', () => {
    const source = fs.readFileSync(path.join(staticDir, 'dist', 'strictSource.ts'), 'utf8');
    expect(source).toMatch(/export const sampleOk: boolean = __rt_\w+\(sample\);/);
    expect(fs.readFileSync(path.join(staticDir, 'dist', 'strictCheck.ts'), 'utf8')).toMatch(
      /refused: boolean = __rt_\w+\(loose\)/
    );
  });

  it('writes no untyped word, registry read or other cast in a generated module or a case file', () => {
    const generated = tsFilesUnder(path.join(staticDir, '.mion'));
    const cases = tsFilesUnder(path.join(staticDir, 'dist', 'cases'));
    expect(generated.length).toBeGreaterThan(CASES.length);
    expect(staticModuleViolations([...generated, ...cases])).toEqual([]);
  });

  for (const c of CASES) {
    describe(c.name, () => {
      it('static shape: rewrites each call to a bare binding and answers like emitMode both', () => {
        const text = fs.readFileSync(path.join(staticDir, 'dist', 'cases', `${c.name}.ts`), 'utf8');
        const bindings = rewrittenBindings(text);
        expect(bindings.leftover).toEqual([]);
        expect(bindings.static.every((name) => name.startsWith('__rt_'))).toBe(true);
        expect(bindings.static).toHaveLength(c.keepUnknownKeys ? 7 : 8);
        expect(withTupleWire(staticRun[c.name]!.static)).toEqual(bothRun[c.name]!.static);
      });
      it('value shape: names the same modules as the static shape and answers like emitMode both', () => {
        const text = fs.readFileSync(path.join(staticDir, 'dist', 'cases', `${c.name}.ts`), 'utf8');
        const bindings = rewrittenBindings(text);
        expect(bindings.value).toEqual(bindings.static);
        expect(withTupleWire(staticRun[c.name]!.value)).toEqual(bothRun[c.name]!.value);
        expect(staticRun[c.name]!.value).toEqual(staticRun[c.name]!.static);
      });
    });
  }

  it('sends union envelopes as {i, v} and Map entries as {k, v}, where emitMode both sends tuples', () => {
    let objects = 0;
    for (const testCase of CASES) {
      const staticDocs = (staticRun[testCase.name] as {static: {docs: string[]}}).static.docs;
      const bothDocs = (bothRun[testCase.name] as {static: {docs: string[]}}).static.docs;
      staticDocs.forEach((doc, index) => {
        if (doc === bothDocs[index]) return;
        objects++;
        expect(doc, testCase.name).toMatch(/\{"i":"-?\d+","v":|\{"k":/);
        expect(tupleWire(doc), testCase.name).toBe(bothDocs[index]);
      });
    }
    expect(objects).toBeGreaterThan(0);
  });

  it('wrong-layout documents fail decode then validate, in both call shapes', () => {
    for (const c of CASES) {
      const result = staticRun[c.name] as {static: {wrongDocs: boolean[]}; value: {wrongDocs: boolean[]}};
      expect(result.static.wrongDocs, c.name).toEqual(c.wrongDocs.map(() => false));
      expect(result.value.wrongDocs, c.name).toEqual(c.wrongDocs.map(() => false));
    }
  });

  it('getRunTypeId<T>() and getRunTypeId(sample) give the same id', () => {
    for (const c of CASES) {
      const result = staticRun[c.name] as {static: {id: string}; value: {id: string}};
      expect(result.static.id, c.name).toBe(result.value.id);
      expect(result.static.id, c.name).toBe((bothRun[c.name] as {static: {id: string}}).static.id);
    }
  });
});

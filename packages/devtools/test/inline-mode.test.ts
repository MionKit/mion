// Inlining policy, end to end: the DEFAULT name rule (unnamed compounds inline, named types stay external) and the
// name-blind `inlineMode: 'allInternal'`. In both, circular types and a large type one function would write twice stay
// external. This file also MATERIALIZES the inlined factory to prove it validates correctly at runtime.

import {describe, expect, it} from 'vitest';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {ResolverClient} from '../src/core/resolver-client.ts';
import {BARE_CWD, BIN, hasBinary, MARKER_PACKAGE_OVERLAY, TEMPORAL_DTS, evalEntryModules} from './helpers/inline.ts';

const register = hasBinary() ? it : it.skip;

async function withClient<T>(
  inlineMode: 'default' | 'allInternal' | undefined,
  sources: Record<string, string>,
  fn: (client: ResolverClient) => Promise<T>
): Promise<T> {
  const client = new ResolverClient(BIN, BARE_CWD, '', {
    serverMode: true,
    ...(inlineMode ? {inlineMode} : {}),
    emitMode: 'both', // ship the live factory so tests can run the validator
  });
  try {
    await client.setSources({...MARKER_PACKAGE_OVERLAY, 'temporal.d.ts': TEMPORAL_DTS, ...sources});
    return await fn(client);
  } finally {
    client.close();
  }
}

async function valKeysFor(client: ResolverClient, file: string) {
  const scan = await client.scanFiles([file], {includeEntryModules: true});
  const site = scan.sites.find((s) => s.fnId);
  if (!site?.fnId) throw new Error('expected a createValidateFn site');
  const keys = Object.keys(scan.entryModules ?? {}).filter((k) => k.startsWith(site.fnId + '_'));
  return {scan, site, keys};
}

describe('@mionjs/devtools / inlining policy', () => {
  register('DEFAULT: interface A {a: number; b: string[]} emits ONE validation module', async () => {
    // The headline contract: the unnamed string[] member rides the
    // interface's own module as a context fn — no separate array module.
    const code = `import {createValidateFn} from '@mionjs/run-types';
interface A {a: number; b: string[]}
export const isA = createValidateFn<A>();
`;
    await withClient(undefined, {'iface.ts': code}, async (client) => {
      const {scan, keys} = await valKeysFor(client, 'iface.ts');
      expect(keys.length, 'ONE validation module for the whole interface').toBe(1);
      const source = scan.entryModules![keys[0]];
      expect(source, 'string[] loop rides the parent context').toContain('ctxFn0(');
      expect(source, 'no per-call IIFE').not.toContain('(function(){');

      // And the single-module validator behaves at runtime.
      const tuples = evalEntryModules(scan.entryModules!);
      const tuple = tuples[keys[0]] as readonly unknown[];
      const createRTFn = tuple[tuple.length - 1] as (utl: unknown) => (v: unknown) => boolean;
      const isA = createRTFn({});
      expect(isA({a: 1, b: ['x', 'y']})).toBe(true);
      expect(isA({a: 1, b: []})).toBe(true);
      expect(isA({a: 1, b: ['x', 2]})).toBe(false);
      expect(isA({a: 'no', b: ['x']})).toBe(false);
      expect(isA({a: 1})).toBe(false);
    });
  });

  register('DEFAULT reflect: getRunTypeId over the same parent keeps the single-module layout', async () => {
    const code = `import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
type Parent = {tags: string[]};
export const isParent = createValidateFn<Parent>();
const p = {tags: ['a']} as Parent;
export const reflectedId = getRunTypeId(p);
`;
    await withClient(undefined, {'parent-reflect.ts': code}, async (client) => {
      const scan = await client.scanFiles(['parent-reflect.ts'], {includeEntryModules: true});
      const create = scan.sites.find((s) => s.fnId);
      const reflect = scan.sites.find((s) => !s.fnId && s.id);
      if (!create?.fnId || !reflect) throw new Error('expected both marker forms');
      // Both forms resolve the same root type id (form equivalence).
      expect(reflect.id).toBe(create.id);
      const valKeys = Object.keys(scan.entryModules ?? {}).filter((k) => k.startsWith(create.fnId + '_'));
      expect(valKeys).toEqual([`${create.fnId}_${create.id}`]);
    });
  });

  register('DEFAULT: a NAMED alias array stays an external shared module (dedupe)', async () => {
    const code = `import {createValidateFn} from '@mionjs/run-types';
type Tags = string[];
type Parent = {tags: Tags};
export const isParent = createValidateFn<Parent>();
`;
    await withClient(undefined, {'named.ts': code}, async (client) => {
      const {keys} = await valKeysFor(client, 'named.ts');
      expect(keys.length, 'parent + named Tags entry').toBe(2);
    });
  });

  register('allInternal: name-blind — even the NAMED alias array inlines', async () => {
    const code = `import {createValidateFn} from '@mionjs/run-types';
type Tags = string[];
type Parent = {tags: Tags};
export const isParent = createValidateFn<Parent>();
`;
    await withClient('allInternal', {'named-internal.ts': code}, async (client) => {
      const {keys} = await valKeysFor(client, 'named-internal.ts');
      expect(keys.length, 'one module — names ignored under allInternal').toBe(1);
    });
  });

  // Settings of `values` name the first Pair, and none can name the two inside the union.
  register.each([
    ['static', 'export const mock = createMockDataFn<Root>();'],
    ['value', 'declare const root: Root; export const mock = createMockDataFn(root);'],
  ])('allInternal: a tuple with settings shares no helper with the same tuple without them (%s)', async (_shape, site) => {
    const code = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
type Pair = TF.FormattedObject<[string, string | number], {patternProperties: {'^1$': TF.String<{mockSamples: ['k']}>}}>;
type Root = {a: Pair; b: {x: Pair; k: 1} | {y: Pair; k: 2}};
${site}
`;
    await withClient('allInternal', {'pairs.ts': code}, async (client) => {
      const scan = await client.scanFiles(['pairs.ts'], {includeEntryModules: true});
      const mock = Object.values(scan.entryModules ?? {}).find((source) => source.includes("=['mk'")) ?? '';
      const parameters = new Set(
        [...mock.matchAll(/const (refit\d+)=function\(([^)]*)\)/g)].map(([, , names]) => names.split(',').length)
      );
      expect([...parameters].sort(), 'one takes the settings and the drawn item, one neither').toEqual([3, 5]);
    });
  });

  register('DEFAULT: DataOnly<NamedInterface> stays external (the root is brand-named)', async () => {
    // Without the serializer's DataOnly special case, the conditional +
    // key-filtering mapped result is anonymous from the alias check's
    // perspective, so the root entry inlines its entire body — including
    // the nested interface references. With the special case, the root
    // carries TypeName="DataOnly<NamedInterface>", so DefaultIsRTInlined
    // keeps it external and the nested ICircular reference rides its own
    // shared entry.
    const code = `import {createValidateFn, type DataOnly} from '@mionjs/run-types';
interface ICircular {
  name: string;
  child?: ICircular;
}
interface Root {
  isRoot: true;
  child: ICircular;
}
export const isRoot = createValidateFn<DataOnly<Root>>();
`;
    await withClient(undefined, {'dataonly.ts': code}, async (client) => {
      const {scan, keys} = await valKeysFor(client, 'dataonly.ts');
      // Expect at least: one entry for DataOnly<Root>, one for the nested
      // ICircular (both should be external rather than rolled together).
      expect(keys.length, 'root + nested ICircular as separate entries').toBeGreaterThanOrEqual(2);
      // The root entry's typeName slot (FN_TYPE_TUPLE_KEYS index 4) must be
      // the composed "DataOnly<Root>" — proving the alias-clearing case is
      // handled. Without the fix this is the kind-name fallback
      // ("objectLiteral").
      const rootKey = keys.find((k) => k.endsWith('_' + scan.sites[0].id));
      if (!rootKey) throw new Error(`expected a root entry keyed by site id ${scan.sites[0].id}`);
      const rootTuple = scan.entryModules![rootKey] as string;
      expect(rootTuple, 'root entry typeName slot stamps the composed DataOnly label').toContain("'DataOnly<Root>'");
    });
  });

  // Each source uses its types twice at every level, so written out in full they double per level.
  const repeated: Record<string, string> = {
    'a class with 2 fields of itself': `import {createValidateFn, type DataOnly} from '@mionjs/run-types';
declare class C {a: C | null; b: C | null; n: number}
type Root = DataOnly<C>;`,
    'a depth limited type of the user': `import {createValidateFn} from '@mionjs/run-types';
type Below = [never, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11];
type Deep<T, D extends number = 12> = D extends 0 ? T : T extends object ? {[K in keyof T]: Deep<T[K], Below[D]>} : T;
declare class C {a: C | null; b: C | null; n: number}
type Root = Deep<C>;`,
    'a chain of interfaces': `import {createValidateFn} from '@mionjs/run-types';
interface L0 {n: number}
${Array.from({length: 12}, (_unused, level) => `interface L${level + 1} {a: L${level}; b: L${level}}`).join('\n')}
type Root = L12;`,
    'interfaces that all hold each other': `import {createValidateFn} from '@mionjs/run-types';
${Array.from({length: 12}, (_unused, self) => `interface M${self} {n: number; a?: M${(self + 1) % 12} | null; b?: M${(self + 2) % 12} | null; ${Array.from({length: 12}, (_ignored, other) => `r${other}?: M${other};`).join(' ')}}`).join('\n')}
type Root = M0;`,
  };

  // Every level holds the level below in `a` and `b`; the last one is the leaf.
  function nested(depth: number, leaf: unknown): unknown {
    let value = leaf;
    for (let level = 0; level < depth; level++) value = {a: value, b: value, n: level};
    return value;
  }

  type Validator = (value: unknown) => boolean;

  async function answers(inlineMode: 'default' | 'allInternal', source: string): Promise<Record<string, boolean>[]> {
    const code = `${source}
declare const value: Root;
export const isRoot = createValidateFn<Root>();
export const isRootOfValue = createValidateFn(value);
`;
    return withClient(inlineMode, {'repeated.ts': code}, async (client) => {
      const scan = await client.scanFiles(['repeated.ts'], {includeEntryModules: true});
      expect(scan.sites, 'the static and the value-first call').toHaveLength(2);
      const tuples = evalEntryModules(scan.entryModules!);
      const linked: Record<string, {fn?: Validator}> = {};
      const getRT = (key: string) => {
        if (linked[key]) return linked[key];
        const entry: {fn?: Validator} = (linked[key] = {});
        const tuple = tuples[key];
        const createRTFn = tuple[tuple.length - 1] as (utl: unknown) => Validator;
        entry.fn = createRTFn({getRT});
        return entry;
      };
      const leaves: Record<string, unknown> = {
        empty: {},
        number: {n: 1},
        text: {n: 'x'},
        ends: {a: null, b: null, n: 1},
        none: null,
      };
      return scan.sites.map((site) => {
        const isRoot = getRT(`${site.fnId}_${site.id}`).fn!;
        const result: Record<string, boolean> = {};
        for (const [name, leaf] of Object.entries(leaves)) {
          for (let depth = 0; depth < 14; depth++) result[`${name} at ${depth}`] = isRoot(nested(depth, leaf));
        }
        return result;
      });
    });
  }

  for (const [name, source] of Object.entries(repeated)) {
    register(`${name} gives the same answers in both modes`, async () => {
      const [staticForm, valueForm] = await answers('default', source);
      expect(new Set(Object.values(staticForm)), 'accepted and refused values').toEqual(new Set([true, false]));
      expect(valueForm).toEqual(staticForm);
      expect(await answers('allInternal', source)).toEqual([staticForm, staticForm]);
    });
  }
});

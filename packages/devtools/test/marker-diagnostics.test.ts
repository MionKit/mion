// End-to-end acceptance test for marker-scanner diagnostics. Drives the
// Go binary over inline sources, verifying:
//
//   1. response.diagnostics surfaces a marker-calls-function-for-type warning when a marker
//      call's reflect-form value argument is a function-call expression
//      (`createValidateFn(getX())`).
//   2. The diagnostic message names the called function and recommends
//      the static `ReturnType<typeof fn>` idiom.
//   3. Legitimate identifier-argument shapes (`createValidateFn(v)`) do NOT
//      trigger the warning.
//   4. The diagnostic wire format renders via formatTscDiagnostic into
//      `file(line,col): severity CODE: headline` line shape.
//   5. The site is still emitted alongside the diagnostic — the
//      validator works; the warning just nudges the user toward the
//      anti-pattern-free idiom.

import {describe, expect, it} from 'vitest';
import {formatTscDiagnostic} from '../src/index.ts';
import {Family, Level, Severity, type Diagnostic} from '../src/core/protocol.ts';
import {hasBinary, withInlineSources} from './helpers/inline.ts';

function markerDiagsOf(response: {diagnostics?: Diagnostic[]}): Diagnostic[] {
  return (response.diagnostics ?? []).filter((d) => d.family === Family.Marker);
}

describe('@mionjs/devtools / marker diagnostics', () => {
  const register = hasBinary() ? it : it.skip;

  register('warns when reflect-form arg is a function call (createValidateFn)', async () => {
    const sources = {
      'fn-call.ts': `import {createValidateFn} from '@mionjs/run-types';
function makeUser(): {id: number; name: string} {
  return {id: 1, name: 'john'};
}
export const _ = createValidateFn(makeUser());
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response);
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].code).toBe('marker-calls-function-for-type');
      expect(diagnostics[0].severity).toBe(Severity.Warning);
      // Args carry the dynamic identifier (function name); the catalog
      // template substitutes it into the headline and detail.
      expect(diagnostics[0].args).toEqual(['makeUser']);
      // Site still emitted — the validator works, the warning just nudges.
      expect(response.sites.length).toBe(1);
    });
  });

  register('warns for getRunTypeId with a function-call arg too', async () => {
    const sources = {
      'reflect-fn.ts': `import {getRunTypeId} from '@mionjs/run-types';
function getValue(): string { return 'hello'; }
export const _ = getRunTypeId(getValue());
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response);
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].args).toEqual(['getValue']);
    });
  });

  register('warns for method-call arg (PropertyAccess → CallExpression)', async () => {
    const sources = {
      'method-call.ts': `import {createValidateFn} from '@mionjs/run-types';
const state = {
  makeUser(): {id: number} { return {id: 1}; },
};
export const _ = createValidateFn(state.makeUser());
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response);
      expect(diagnostics).toHaveLength(1);
      // The callee is a property access — diagnostic uses the leaf name.
      expect(diagnostics[0].args).toEqual(['makeUser']);
    });
  });

  register('no warning for identifier arg', async () => {
    const sources = {
      'identifier.ts': `import {createValidateFn} from '@mionjs/run-types';
const user: {id: number; name: string} = {id: 1, name: 'john'};
export const _ = createValidateFn(user);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      expect(markerDiagsOf(response)).toEqual([]);
    });
  });

  register('no warning for property-access arg', async () => {
    const sources = {
      'property.ts': `import {createValidateFn} from '@mionjs/run-types';
const outer: {user: {id: number}} = {user: {id: 1}};
export const _ = createValidateFn(outer.user);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      expect(markerDiagsOf(response)).toEqual([]);
    });
  });

  register('no warning for static form even when paired with a call', async () => {
    const sources = {
      'static-return.ts': `import {createValidateFn} from '@mionjs/run-types';
function makeUser(): {id: number} { return {id: 1}; }
export const _ = createValidateFn<ReturnType<typeof makeUser>>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      expect(markerDiagsOf(response)).toEqual([]);
    });
  });

  register('errors with marker-in-generic-function when marker call is inside a generic wrapper', async () => {
    const sources = {
      'free-tparam.ts': `import {getRunTypeId} from '@mionjs/run-types';
export function makeId<T>() {
  return getRunTypeId<T>();
}
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response);
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].code).toBe('marker-in-generic-function');
      // Error severity (not Warning): if the generic wrapper is ever
      // called, getRunTypeId() throws at runtime ("no id injected"). The
      // build halts so the user fixes the structural issue before
      // shipping the wrapper.
      expect(diagnostics[0].severity).toBe(Severity.Error);
      // marker-in-generic-function currently has no dynamic args — the catalog headline
      // names the issue ("generic function ... unresolved") generically.
      expect(diagnostics[0].args).toBeUndefined();
      // No site emitted — the marker can't be injected without a resolved T.
      // The user gets the build-time marker-in-generic-function + the runtime "no id injected"
      // throw when the wrapper is actually called.
      expect(response.sites.length).toBe(0);
    });
  });

  register('does NOT emit marker-in-generic-function when a wrapper forwards its handle (pass-through)', async () => {
    // Regression: the documented wrapper pattern resolves its injected handle by
    // FORWARDING it to a public resolver as the trailing arg. That inner call has
    // its id slot filled, so it is a pass-through — the build must leave it
    // untouched and must NOT flag the wrapper's free T as an unresolved injection
    // (marker-in-generic-function). Only the OUTER concrete-T call is an injection site.
    const sources = {
      'forward.ts': `import {getRunTypeId, type InjectRunTypeId} from '@mionjs/run-types';
export function describeType<T>(id?: InjectRunTypeId<T>): InjectRunTypeId<T> {
  return getRunTypeId<T>(undefined, id);
}
export const d = describeType<{a: number}>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const markerInGenericFunction = markerDiagsOf(response).filter((d) => d.code === 'marker-in-generic-function');
      expect(markerInGenericFunction).toEqual([]);
      // Only the outer describeType<{a: number}>() call is an injection site.
      expect(response.sites.length).toBe(1);
    });
  });

  register('accepts an InjectTypeFnArgs marker with more than three DISTINCT families', async () => {
    // The historical alias capped at three fn keys; a wrapper (mion's route())
    // may name more. Four distinct families must scan clean and inject one
    // handle per family, in declaration order.
    const sources = {
      'four-fn.ts': `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(handler: H, fns?: InjectTypeFnArgs<Parameters<H>, 'validationErrors', 'formatTransform', 'removeUnknownKeys', 'jsonSchema'>) {
  return {handler, fns};
}
export const r = route((ctx: unknown, name: string) => name.length);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      // No duplicate-family error; the four-family marker is a valid site.
      expect(markerDiagsOf(response).filter((d) => d.code === 'marker-duplicate-function-family')).toEqual([]);
      expect(response.sites.length).toBe(1);
      // One injected handle per named family — four, in declaration order.
      expect(response.sites[0].fnIds?.length).toBe(4);
    });
  });

  register(
    'errors with marker-unknown-function-family when an InjectTypeFnArgs marker names a family that does not exist',
    async () => {
      // A marker names each function by its readable name. The short tags that
      // markers used to take name the entries the build EMITS, so one of those
      // resolves to nothing: no compiled entry, and a wrapper left holding an
      // empty slot that only fails once it runs. The build says so instead, and
      // names the family the author meant.
      const sources = {
        'stale-fn.ts': `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(handler: H, fns?: InjectTypeFnArgs<Parameters<H>, 'verr'>) {
  return {handler, fns};
}
export const r = route((ctx: unknown, name: string) => name.length);
`,
      };
      await withInlineSources(sources, async ({client}) => {
        const response = await client.scanFiles(Object.keys(sources));
        const diagnostics = markerDiagsOf(response).filter((d) => d.code === 'marker-unknown-function-family');
        expect(diagnostics).toHaveLength(1);
        // LevelError: nothing was compiled for the slot the marker asked for.
        expect(diagnostics[0].level).toBe(Level.Error);
        // The unknown token, then the did-you-mean naming the family it emits for.
        expect(diagnostics[0].args?.[0]).toBe('verr');
        expect(diagnostics[0].args?.[1]).toContain('validationErrors');
      });
    }
  );

  register('reports marker-unknown-function-family from a multi-slot signature too, and in both call shapes', async () => {
    // The unknown-family check lives in the shared fn resolution, but the two
    // analyze paths reach it separately: a single trailing marker and a
    // multi-slot signature that fills several marker parameters at once. Pin
    // both, in the static and the value-first call shape, so neither path can
    // go quiet on its own.
    const sources = {
      'multi-slot-stale.ts': `import type {InjectRunTypeId, InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
declare function route<H extends Handler>(
  handler: H,
  opts?: {basePath?: string},
  paramsFns?: InjectTypeFnArgs<Parameters<H>, 'validate', 'pjs'>,
  returnFns?: InjectTypeFnArgs<ReturnType<H>, 'validationErrors'>,
  paramsId?: InjectRunTypeId<Parameters<H>>,
): unknown;
export const r = route((ctx: unknown, name: string) => name.length);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response).filter((d) => d.code === 'marker-unknown-function-family');
      // Only the stale slot reports; the two readable ones beside it are fine.
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].args?.[0]).toBe('pjs');
      expect(diagnostics[0].args?.[1]).toContain('prepareForJsonClone');
    });
  });

  register('a stale family name reports the same in the static and value-first shapes', async () => {
    // The marker-coverage rule: a createX site resolves T either from an
    // explicit type argument or from the value it is handed, and the two must
    // behave alike. A stale family name is not a property of the call shape.
    const sources = {
      'shapes.ts': `import type {InjectTypeFnArgs} from '@mionjs/run-types';
declare function createThing<T>(val?: T, id?: InjectTypeFnArgs<T, 'ruk'>): unknown;
export const fromType = createThing<{id: number}>();
const value = {id: 1};
export const fromValue = createThing(value);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response).filter((d) => d.code === 'marker-unknown-function-family');
      // One per call site, and both name the same family.
      expect(diagnostics).toHaveLength(2);
      for (const diagnostic of diagnostics) {
        expect(diagnostic.args?.[0]).toBe('ruk');
        expect(diagnostic.args?.[1]).toContain('removeUnknownKeys');
      }
    });
  });

  register('accepts every readable family name a marker can spell', async () => {
    // The whole public vocabulary in one marker, so a name that stops resolving
    // shows up here rather than as a silently missing function at runtime.
    const sources = {
      'every-fn.ts': `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(
  handler: H,
  fns?: InjectTypeFnArgs<Parameters<H>, 'validate', 'validationErrors', 'removeUnknownKeys', 'jsonSchema', 'formatTransform', 'prepareForJsonClone', 'restoreFromJsonClone'>
) {
  return {handler, fns};
}
export const r = route((ctx: unknown, name: string) => name.length);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      expect(markerDiagsOf(response).filter((d) => d.code === 'marker-unknown-function-family')).toEqual([]);
      expect(response.sites[0].fnIds?.length).toBe(7);
    });
  });

  register('warns with marker-duplicate-function-family when an InjectTypeFnArgs marker repeats a family', async () => {
    const sources = {
      'dup-fn.ts': `import type {InjectTypeFnArgs} from '@mionjs/run-types';
type Handler = (ctx: unknown, ...rest: any[]) => unknown;
function route<H extends Handler>(handler: H, fns?: InjectTypeFnArgs<Parameters<H>, 'formatTransform', 'validationErrors', 'jsonDecoder', 'validationErrors'>) {
  return {handler, fns};
}
export const r = route((ctx: unknown, name: string) => name.length);
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = markerDiagsOf(response).filter((d) => d.code === 'marker-duplicate-function-family');
      expect(diagnostics).toHaveLength(1);
      // LevelWarning: the scan DEDUPES the repeated key and emits the site
      // normally, so what ships is correct and only the source is untidy. It
      // used to halt the build, which the emitted output never justified.
      expect(diagnostics[0].level).toBe(Level.Info);
      // Args carry the FIRST REPEATED family, NOT the first key of the list —
      // pins first-repeated-key reporting rather than first-key.
      expect(diagnostics[0].args).toEqual(['validationErrors']);
      // The site is still emitted with the duplicate removed, which is exactly
      // why this is not an error.
      expect(response.sites.length).toBe(1);
      expect(response.sites[0].fnIds?.length).toBe(3);
    });
  });

  register('formatTscDiagnostic renders marker warnings in tsc line format', async () => {
    const sources = {
      'fmt.ts': `import {createValidateFn} from '@mionjs/run-types';
function makeUser(): {id: number} { return {id: 1}; }
export const _ = createValidateFn(makeUser());
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostic = markerDiagsOf(response)[0];
      expect(diagnostic).toBeDefined();
      const line = formatTscDiagnostic(diagnostic);
      expect(line).toMatch(/^[^(]+\(\d+,\d+\):\s+warning\s+marker-calls-function-for-type:\s+.+$/);
    });
  });

  register('warns with marker-narrowed-value and resolves narrowed type ID (paired with static form)', async () => {
    const sources = {
      'narrowed.ts': `import {getRunTypeId} from '@mionjs/run-types';
type U = Date | number | string;
const v: U = 'hello';
export const narrowedId = getRunTypeId(v);
export const staticNarrowedId = getRunTypeId<string>();
export const staticUnionId = getRunTypeId<U>();
`,
      'controls.ts': `import {getRunTypeId} from '@mionjs/run-types';
type U = Date | number | string;
const asserted = 'hello' as U;
export const assertedId = getRunTypeId(asserted);
declare function pick(): U;
let reassigned: U = 'hello';
reassigned = pick();
export const reassignedId = getRunTypeId(reassigned);
export function fromParam(param: U) {
  return getRunTypeId(param);
}
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const narrowedDiags = markerDiagsOf(response).filter((d) => d.code === 'marker-narrowed-value');
      expect(narrowedDiags).toHaveLength(1);
      expect(narrowedDiags[0].severity).toBe(Severity.Warning);
      expect(narrowedDiags[0].level).toBe(Level.Warning);
      expect(narrowedDiags[0].site.filePath).toBe('narrowed.ts');
      expect(narrowedDiags[0].args?.[0]).toBe('v');
      expect(narrowedDiags[0].args?.[2]).toBe('string');
      const line = formatTscDiagnostic(narrowedDiags[0]);
      expect(line).toMatch(/^[^(]+\(\d+,\d+\):\s+warning\s+marker-narrowed-value:\s+.+$/);

      const narrowedSites = response.sites.filter((s) => s.file === 'narrowed.ts');
      expect(narrowedSites).toHaveLength(3);
      expect(narrowedSites[0].id).toBe(narrowedSites[1].id);
      expect(narrowedSites[0].id).not.toBe(narrowedSites[2].id);

      const unionId = narrowedSites[2].id;
      const controlSites = response.sites.filter((s) => s.file === 'controls.ts');
      expect(controlSites).toHaveLength(3);
      for (const site of controlSites) {
        expect(site.id).toBe(unionId);
      }
    });
  });
});

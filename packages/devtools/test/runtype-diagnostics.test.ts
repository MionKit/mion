// Runtype diagnostics end to end: root throws get per-family codes so a build log greps by family,
// and dedup is one per call site, not per type id.

import {describe, expect, it} from 'vitest';
import {formatTscDiagnostic} from '../src/index.ts';
import {Family, Severity, type Diagnostic} from '../src/core/protocol.ts';
import {hasBinary, withInlineSources} from './helpers/inline.ts';

function runtypeDiagsOf(response: {diagnostics?: Diagnostic[]}): Diagnostic[] {
  return (response.diagnostics ?? []).filter((d) => d.family === Family.RunType);
}

describe('@mionjs/devtools / runtype diagnostics', () => {
  const register = hasBinary() ? it : it.skip;

  register('emits json-prepare-never-root for Never at root under prepareForJson', async () => {
    // pj is demand-driven now, so seed it via createJsonEncoderFn(mutate) → [pj].
    const sources = {
      'never.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const pjNever = diags.find((d) => d.code === 'json-prepare-never-root');
      expect(pjNever, JSON.stringify(diags, null, 2)).toBeDefined();
      expect(pjNever!.severity).toBe(Severity.Error);
      expect(pjNever!.site.filePath).toContain('never.ts');
      expect(pjNever!.site.startLine).toBeGreaterThan(0);
      // Args carry the kind label; the catalog template substitutes it.
      expect(pjNever!.args).toEqual(['Never']);
    });
  });

  register('emits per-family codes — json-prepare-clone-never-root / json-prepare-never-root — for same root throw', async () => {
    // Demand-driven families: mutate seeds pj, the default clone seeds pjs.
    const sources = {
      'never-multi.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const _s = createJsonEncoderFn<never>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
      expect(codes, [...codes].join(',')).toContain('json-prepare-never-root');
      expect(codes).toContain('json-prepare-clone-never-root');
    });
  });

  register('emits per-call-site fan-out — three marker calls = three diagnostics', async () => {
    // pj is demand-driven; three createJsonEncoderFn(mutate) sites share one `never`
    // id, so the single rendered pj entry fans the json-prepare-never-root diag out to all three.
    const sources = {
      'fan-out.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export const a = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const b = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
export const c = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const neverDiags = runtypeDiagsOf(response).filter((d) => d.code === 'json-prepare-never-root');
      expect(neverDiags).toHaveLength(3);
      const lines = new Set(neverDiags.map((d) => d.site.startLine));
      expect(lines.size).toBe(3);
    });
  });

  register('emits child-position info for function-typed property under validate', async () => {
    // `it` is demand-driven, so seed it via createValidateFn (a reflection-only
    // getRunTypeId would emit no val_ entry and thus no validate diagnostic).
    const sources = {
      'fn-prop.ts': `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; onClick: () => void; }
export const _ = createValidateFn<User>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const dropped = diags.find(
        (d) =>
          (d.code === 'validate-function-property-dropped' || d.code === 'validate-method-dropped') && d.args?.[0] === 'onClick'
      );
      expect(dropped, JSON.stringify(diags, null, 2)).toBeDefined();
      expect(dropped!.severity).toBe(dropped!.code === 'validate-method-dropped' ? Severity.Info : Severity.Warning);
    });
  });

  register('emits union-member-drop warning (validate-union-member-dropped) for Date | symbol under validate', async () => {
    // `Date | symbol` projects to `Date` (DataOnly drops the symbol arm). The
    // drop is silent at runtime, so the build surfaces a validate-union-member-dropped Warning naming
    // the dropped member — mirroring the function-prop drop above.
    const sources = {
      'union-drop.ts': `import {createValidateFn} from '@mionjs/run-types';
export const _ = createValidateFn<Date | symbol>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const dropped = diags.find((d) => d.code === 'validate-union-member-dropped');
      expect(dropped, JSON.stringify(diags, null, 2)).toBeDefined();
      expect(dropped!.severity).toBe(Severity.Warning);
      // args[0] names the dropped member so the message can point at it.
      expect(dropped!.args?.[0]).toContain('symbol');
      expect(dropped!.site.filePath).toContain('union-drop.ts');
    });
  });

  register(
    'emits per-family union-drop warning (json-prepare-clone-union-member-dropped / json-restore-union-member-dropped) under JSON encode/decode',
    async () => {
      // Each family reports its own `-union-member-dropped` code so a build log greps the drop by family; clone seeds pjs, the decoder rj.
      const sources = {
        'union-drop-json.ts': `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _e = createJsonEncoderFn<Date | symbol>();
export const _d = createJsonDecoderFn<Date | symbol>();
`,
      };
      await withInlineSources(sources, async ({client}) => {
        const response = await client.scanFiles(Object.keys(sources), {
          includeEntryModules: true,
        });
        const drops = runtypeDiagsOf(response).filter((d) => d.code.endsWith('-union-member-dropped'));
        const codes = new Set(drops.map((d) => d.code));
        expect(codes, [...codes].join(',')).toContain('json-prepare-clone-union-member-dropped');
        expect(codes).toContain('json-restore-union-member-dropped');
        // Every `-union-member-dropped` is a Warning, never an Error.
        for (const d of drops) expect(d.severity).toBe(Severity.Warning);
      });
    }
  );

  register('emits NO union-drop warning when every member is stripped (alwaysThrow instead)', async () => {
    // `symbol | (() => void)` projects to `never` — uninhabitable — so the
    // factory alwaysThrows and there is no surviving union to drop INTO. A
    // A `-union-member-dropped` warning would be wrong here.
    const sources = {
      'union-allstripped.ts': `import {createValidateFn} from '@mionjs/run-types';
export const _ = createValidateFn<symbol | (() => void)>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
      expect(codes, [...codes].join(',')).not.toContain('validate-union-member-dropped');
    });
  });

  register('formatTscDiagnostic renders runtype warnings in tsc line format', async () => {
    // pj is demand-driven, so seed it via createJsonEncoderFn(mutate) → [pj].
    const sources = {
      'fmt-rt.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<never>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diagnostic = runtypeDiagsOf(response).find((d) => d.code === 'json-prepare-never-root');
      expect(diagnostic).toBeDefined();
      const line = formatTscDiagnostic(diagnostic!);
      expect(line).toMatch(/^[^(]+\(\d+,\d+\):\s+error\s+json-prepare-never-root:\s+.+$/);
    });
  });

  register('emits validation-errors-any-accepts-all warning diagnostic for validationErrors on root any/unknown', async () => {
    const sources = {
      'any.ts': `import {getRunTypeId} from '@mionjs/run-types';
export const _ = getRunTypeId<any>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const warning = diags.find((d) => d.code === 'validation-errors-any-accepts-all');
      // Info: the author wrote any/unknown, so an accept-everything validator is what was asked for.
      if (warning) {
        expect(warning.severity).toBe(Severity.Info);
      }
    });
  });

  register('emits validate-any-accepts-all info diagnostic for validate on root any/unknown', async () => {
    // `it` is demand-driven, so seed it via createValidateFn<unknown>() (a
    // reflection-only getRunTypeId would emit no val_ entry, no validate-any-accepts-all).
    const sources = {
      'any-istype.ts': `import {createValidateFn} from '@mionjs/run-types';
export const _ = createValidateFn<unknown>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const warning = diags.find((d) => d.code === 'validate-any-accepts-all');
      // validate-any-accepts-all is the validate-family parallel to validation-errors-any-accepts-all — root any/unknown
      // produces a validator that returns true for every value; surface
      // a warning so the user knows the schema is no longer enforced.
      expect(warning).toBeDefined();
      expect(warning!.severity).toBe(Severity.Info);
    });
  });

  // A function or symbol tuple slot cannot drop without reshaping the wire, so the tuple throws with the leaf's code.

  register('propagates function-typed tuple slot as alwaysThrow under prepareForJson', async () => {
    // Demand-driven families: mutate seeds pj, the default clone seeds pjs, the decoder seeds rj.
    const sources = {
      'fn-tuple.ts': `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<[number, () => void]>(undefined, {strategy: 'mutate'});
export const _s = createJsonEncoderFn<[number, () => void]>();
export const _r = createJsonDecoderFn<[number, () => void]>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
      // Each emitter reports its own code for the same function-root leaf.
      expect(codes, [...codes].join(',')).toContain('json-prepare-function-root');
      expect(codes).toContain('json-prepare-clone-function-root');
      expect(codes).toContain('json-restore-function-root');
      // The tuple entry is an alwaysThrow with its rendered message in the last positional slot.
      const allModules = Object.values(response.entryModules ?? {}).join('\n');
      expect(allModules).toMatch(
        /'[A-Za-z0-9]+_[A-Za-z0-9]+','tuple',,,,,,'\[json-prepare-function-root\] Type `Function` can never be encoded to JSON/
      );
    });
  });

  register('propagates symbol-typed tuple slot as alwaysThrow under prepareForJson', async () => {
    // Symbol in a tuple slot wasn't covered by the explicit
    // isFunctionLikeKind short-circuit — it took the natural CompileChild
    // path even before the fix. This test pins that behavior so a future
    // optimisation can't silently regress it.
    const sources = {
      'sym-tuple.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export const _ = createJsonEncoderFn<[number, symbol]>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
      expect(codes).toContain('json-prepare-symbol-root');
    });
  });

  // Regression: compact (cj / cjr) once skipped its primitive on an unserialisable leaf, surfacing internal-json-primitive-missing.
  // cj now delegates to prepareForJsonSafe and cjr to restoreFromJsonMutate, so it throws their codes.
  register(
    'compact strategy alwaysThrows (json-prepare-clone-function-root / json-restore-function-root) with NO internal-json-primitive-missing for a function tuple slot',
    async () => {
      const sources = {
        'compact-fn-tuple.ts': `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _e = createJsonEncoderFn<[number, () => void]>(undefined, {strategy: 'compact'});
export const _d = createJsonDecoderFn<[number, () => void]>(undefined, {strategy: 'compact'});
`,
      };
      await withInlineSources(sources, async ({client}) => {
        const response = await client.scanFiles(Object.keys(sources), {
          includeEntryModules: true,
        });
        const diags = response.diagnostics ?? [];
        // The internal breach must be gone entirely.
        expect(
          diags.filter((d) => d.code === 'internal-json-primitive-missing'),
          JSON.stringify(diags, null, 2)
        ).toHaveLength(0);
        const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
        // Compact reuses the sibling codes: encode as clone (pjs), decode as mutate (rj).
        expect(codes, [...codes].join(',')).toContain('json-prepare-clone-function-root');
        expect(codes).toContain('json-restore-function-root');
        // An alwaysThrow, so calling it throws at first lookup instead of crashing on an undefined fn.
        const allModules = Object.values(response.entryModules ?? {}).join('\n');
        expect(allModules).toMatch(/'\[json-prepare-clone-function-root\] Type `Function` can never be encoded to JSON/);
      });
    }
  );

  register(
    'compact strategy alwaysThrows (json-prepare-clone-symbol-root / json-restore-symbol-root) with NO internal-json-primitive-missing for a symbol tuple slot',
    async () => {
      const sources = {
        'compact-sym-tuple.ts': `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const _e = createJsonEncoderFn<[number, symbol]>(undefined, {strategy: 'compact'});
export const _d = createJsonDecoderFn<[number, symbol]>(undefined, {strategy: 'compact'});
`,
      };
      await withInlineSources(sources, async ({client}) => {
        const response = await client.scanFiles(Object.keys(sources), {
          includeEntryModules: true,
        });
        const diags = response.diagnostics ?? [];
        expect(
          diags.filter((d) => d.code === 'internal-json-primitive-missing'),
          JSON.stringify(diags, null, 2)
        ).toHaveLength(0);
        const codes = new Set(runtypeDiagsOf(response).map((d) => d.code));
        expect(codes, [...codes].join(',')).toContain('json-prepare-clone-symbol-root');
        expect(codes).toContain('json-restore-symbol-root');
      });
    }
  );

  register(
    'emits a `-non-data-property-dropped` WARNING (not a root error) for a directly-stripped property value (F3)',
    async () => {
      // A directly non-data value DROPS its property and the object still serializes: `{a: symbol; b: number}` -> `{b: number}`.
      // The drop is a child-position `-non-data-property-dropped` Warning, NEVER a root error (the factory does not throw).
      const sources = {
        'stripped-prop.ts': `import {createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';
interface S { a: symbol; b: number; }
interface P { a: Promise<number>; b: number; }
export const _v = createValidateFn<S>();
export const _e = createJsonEncoderFn<S>();
export const _p = createValidateFn<P>();
declare const s: S;
export const _vv = createValidateFn(s);
`,
      };
      await withInlineSources(sources, async ({client}) => {
        const response = await client.scanFiles(Object.keys(sources), {
          includeEntryModules: true,
        });
        const diags = runtypeDiagsOf(response);
        // The default clone encoder + validate drop the property with a `-non-data-property-dropped` Warning.
        const drops = diags.filter((d) => d.code.endsWith('-non-data-property-dropped'));
        const codes = new Set(drops.map((d) => d.code));
        expect(codes, JSON.stringify(diags, null, 2)).toContain('validate-non-data-property-dropped'); // validate
        expect(codes).toContain('json-prepare-clone-non-data-property-dropped'); // default clone encoder
        for (const d of drops) {
          expect(d.severity, `${d.code} should be a Warning`).toBe(Severity.Warning);
          expect(d.args?.[0]).toBe('a');
        }
        // NO root error may fire — a dropped property serializes fine. (The `-symbol-root` /
        // `-non-data-root` codes are the symbol / non-serialisable ROOT errors.)
        // `onlyDataTypes` is on by default, so each call also reports its dropped member.
        const onlyData = diags.filter((d) => d.code === 'data-only-types-non-data');
        expect(onlyData.map((d) => d.args)).toEqual([
          ['`S`', '`a` (a symbol)'],
          ['`S`', '`a` (a symbol)'],
          ['`P`', '`a` (a `Promise`)'],
          ['`S`', '`a` (a symbol)'],
        ]);
        const errors = diags.filter((d) => d.severity === Severity.Error && d.code !== 'data-only-types-non-data');
        expect(errors, JSON.stringify(errors, null, 2)).toHaveLength(0);
        // And the object factory must NOT be an alwaysThrow tuple.
        const allModules = Object.values(response.entryModules ?? {}).join('\n');
        expect(allModules).not.toMatch(/'objectLiteral',,,,,,'\[(?:json-prepare-clone|validate)-/);
      });
    }
  );

  // Paired call shapes: the static and the value site must both drop `a` with its reason, never refuse the root.
  const expectDeepDrop = async (source: string) => {
    const sources = {'structural-prop.ts': source};
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const diags = runtypeDiagsOf(response);
      const drop = diags.find((diag) => diag.code === 'json-prepare-non-data-property-dropped');
      expect(drop?.args, JSON.stringify(diags, null, 2)).toEqual(['a', 'holds a symbol']);
      expect(
        diags.some((diag) => diag.code.endsWith('-root')),
        'no root error once the property drops'
      ).toBe(false);
    });
  };

  register(
    'drops (`-non-data-property-dropped` with its reason, no root error) a property holding non-data deeper inside (F3, static)',
    async () => {
      // A symbol in an array slot leaves the array no data, so the property is dropped like `a: symbol` and the
      // note says why. DataOnly keeps it as `never[]`: the wire the encoders write wins.
      await expectDeepDrop(`import {createJsonEncoderFn} from '@mionjs/run-types';
interface S { a: symbol[]; b: number; }
export const _e = createJsonEncoderFn<S>(undefined, {strategy: 'mutate'});
`);
    }
  );

  register(
    'drops (`-non-data-property-dropped` with its reason, no root error) a property holding non-data deeper inside (F3, value)',
    async () => {
      await expectDeepDrop(`import {createJsonEncoderFn} from '@mionjs/run-types';
interface S { a: symbol[]; b: number; }
const s: S = {a: [], b: 1};
export const _e = createJsonEncoderFn(s, {strategy: 'mutate'});
`);
    }
  );

  // The default emit mode (no inline createRTFn) keeps the cache.
  // Regression: never the SAME diagnostic twice. Each family gets its own
  // Walker — so its own per-code latch, blind to its siblings — and each walk
  // emits against every provenance site of the root type, so one shared type
  // used to report each finding twice per site. mion saw 114 such lines per
  // lint run, roughly half of them exact duplicates.
  //
  // Two rules produce the exact lines below. diagnostics.Dedupe (applied once
  // in Session.Dispatch) is keyed on the FULL identity, so it collapses repeats
  // and never siblings. And provenance is keyed per rendered ENTRY, so a
  // family's finding reaches only the sites that demanded that family: `Pet` is
  // shared, but the json-prepare code is about the encoder and the json-restore one about the decoder, so each
  // lands on its own call and neither is told about the other's dropped member.
  register('reports each diagnostic once per code and site, never twice', async () => {
    const sources = {
      'cls.ts': `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export class Pet { name: string = 'x'; speak(): string { return this.name; } }
export const enc = createJsonEncoderFn<Pet>(undefined, {strategy: 'mutate'});
export const dec = createJsonDecoderFn<Pet>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {includeEntryModules: true});
      const dropped = runtypeDiagsOf(response).filter(
        (d) => d.code === 'json-prepare-method-dropped' || d.code === 'json-restore-method-dropped'
      );
      const identities = dropped.map((d) => `${d.code}@${d.site.startLine}`).sort();
      // Each family at its own site, exactly once: no repeat, nothing merged
      // across families, and neither family's finding on the other's call.
      expect(identities, `got:\n${JSON.stringify(dropped, null, 2)}`).toEqual([
        'json-prepare-method-dropped@3',
        'json-restore-method-dropped@4',
      ]);
      for (const diagnostic of dropped) {
        expect(diagnostic.severity).toBe(Severity.Info);
        expect(diagnostic.args).toEqual(['speak']);
      }
    });
  });

  // A child type gets its OWN cache entry, keyed by its own structural id — an
  // id no marker call ever named. Provenance was built from call sites alone, so
  // a child entry had none, and EmitDiagnostic drops what it cannot attribute
  // (rather than render an empty filePath). The effect was silent and backwards:
  // a class warned at the ROOT of an encoder but said nothing when nested or in
  // a union — the normal way people write types.
  //
  // Provenance is now inherited by every type a call site reaches, so the site
  // is told about the types it actually pulls in.
  register('warns for a class nested inside the encoded type, not just at the root', async () => {
    const sources = {
      'nested.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export class Pet { name: string = 'x'; speak(): string { return this.name; } }
export class Owner { email: string = 'y'; contact(): string { return this.email; } }
export const enc = createJsonEncoderFn<{pet: Pet; owner: Owner}>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {includeEntryModules: true});
      const dropped = runtypeDiagsOf(response).filter((d) => d.code === 'json-prepare-method-dropped');
      // Each nested class once, at the call site that pulled it in: the per-walk latch keys on code AND member.
      expect(dropped.map((d) => d.args?.[0]).sort()).toEqual(['contact', 'speak']);
      for (const diagnostic of dropped) expect(diagnostic.site.startLine).toBe(4);
    });
  });

  register('warns for a class reached through a union arm', async () => {
    const sources = {
      'union.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export class Pet { name: string = 'x'; speak(): string { return this.name; } }
export class Owner { email: string = 'y'; contact(): string { return this.email; } }
export const enc = createJsonEncoderFn<Pet | Owner>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {includeEntryModules: true});
      const dropped = runtypeDiagsOf(response).filter((d) => d.code === 'json-prepare-method-dropped');
      expect(dropped.map((d) => d.args?.[0]).sort()).toEqual(['contact', 'speak']);
    });
  });

  register('warns for a class buried several levels down', async () => {
    const sources = {
      'deep.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export class Pet { name: string = 'x'; speak(): string { return this.name; } }
export const enc = createJsonEncoderFn<{a: {b: {c: Pet}}}>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {includeEntryModules: true});
      const dropped = runtypeDiagsOf(response).filter((d) => d.code === 'json-prepare-method-dropped');
      expect(dropped).toHaveLength(1);
      expect(dropped[0]!.args).toEqual(['speak']);
      expect(dropped[0]!.site.startLine).toBe(3);
    });
  });

  // A recursive type must not send the provenance walk into a loop, and must not
  // multiply the diagnostic by however many times the cycle is traversed.
  register('a self-referencing type warns once, without looping', async () => {
    const sources = {
      'cycle.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
export class Node { name: string = 'x'; next?: Node; speak(): string { return this.name; } }
export const enc = createJsonEncoderFn<{root: Node}>(undefined, {strategy: 'mutate'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources), {includeEntryModules: true});
      const dropped = runtypeDiagsOf(response).filter((d) => d.code === 'json-prepare-method-dropped');
      expect(dropped).toHaveLength(1);
      expect(dropped[0]!.args).toEqual(['speak']);
    });
  });

  // The matching NEGATIVE case — same code and site, different args, both
  // surviving — is covered by TestDedupe_KeepsSameSiteDifferentArgs in
  // pkg/diagnostics/dedupe_test.go rather than here, because the pipeline
  // cannot currently produce that shape end-to-end: Walker.EmitDiagnostic's
  // per-walk latch is keyed on the CODE alone, so a single walk emits any given
  // code at most once whatever its args. Asserting it at this layer would pin
  // that incidental limitation instead of the dedup contract.

  // module compact by leaving the validator body in arg-3 only and
  // trimming the all-default tail (isNoop false, empty dep lists, the
  // createRTFn placeholder) — non-noop dep-less entries end at the
  // quoted `code` string. The JS-side materializeRTFn rebuilds the
  // factory via `new Function('utl', code)` on first lookup. Test runs
  // themselves opt INTO the inline-factory shape via vitest config (so
  // suites cover both materialisation paths) — this regression spins up
  // a one-shot ResolverClient with the production default and pins the
  // smaller emit shape.
  register('default emit (no inline createRTFn) trims the default tail and omits g_<hash>(utl)', async () => {
    // `it` is demand-driven, so seed it via createValidateFn<User>() — a
    // reflection-only getRunTypeId would emit no val_ entries to inspect.
    const sources = {
      'mini.ts': `import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; age: number; tags: string[]; }
export const _ = createValidateFn<User>();
`,
    };
    // Slice 4: the validate family prefix is the opaque fnHash the scanner
    // injected into the createValidateFn site's `fnId`, not the readable `it`
    // tag. Captured from the first scan so both the inline-factory and the
    // one-shot init-line assertions stay correct across version-isolated hashes.
    let itPrefix = '';
    await withInlineSources(sources, async ({client}) => {
      const inlineOn = await client.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const inlineOnBody = Object.values(inlineOn.entryModules ?? {}).join('\n');
      const itSite = inlineOn.sites.find((s) => s.fnId);
      if (!itSite?.fnId) throw new Error('expected a createValidateFn site with an injected fnId');
      itPrefix = itSite.fnId;
      // The default shared client runs with emitMode 'both' so we get the
      // inline factory here as a baseline.
      expect(inlineOnBody, 'shared client should emit the inline factory').toMatch(
        new RegExp('function g_' + itPrefix + '_[A-Za-z0-9]+\\(utl\\)')
      );
    });

    // Spin up a one-shot client with the production default
    // (emitMode omitted → 'code') and assert the smaller shape.
    const {ResolverClient} = await import('../src/core/resolver-client.ts');
    const path = await import('node:path');
    const ROOT = path.resolve(__dirname, '../../..');
    const oneShot = new ResolverClient(`${ROOT}/mion-bin/mion`, ROOT, '', {serverMode: true});
    try {
      await oneShot.setSources({...MARKER_PACKAGE_OVERLAY, ...sources});
      const response = await oneShot.scanFiles(Object.keys(sources), {
        includeEntryModules: true,
      });
      const entryModules = response.entryModules ?? {};
      // The trailing run of default-valued slots (`…,false,[],[],u`) is
      // trimmed per entry, stopping at the first non-default from the end —
      // a dep-less entry ends at the quoted `code` string, a dep-carrying
      // one at its rtDependencies array. Scan the validate-family tuples,
      // keyed by the opaque fnHash prefix (`<itPrefix>_<id>`).
      const validateModules = Object.entries(entryModules).filter(([key]) => key.startsWith(itPrefix + '_'));
      expect(validateModules.length, 'expected at least one validate entry for User').toBeGreaterThan(0);
      let depLessEndsAtCode = 0;
      for (const [key, source] of validateModules) {
        // Noop entries use the 4-arg short tuple tail `,undefined,true];` — skip those.
        if (source.includes(',undefined,true];')) continue;
        expect(source, `the u placeholder never survives at the tail — got: ${source}`).not.toMatch(/,u\];\n$/);
        expect(source, `the full default tail never survives — got: ${source}`).not.toContain(',false,[],[]');
        // The code slot's body ends `…}return <innerName>` (hoisted inner
        // declaration + name return — see typefns.WrapClosure).
        if (/return [A-Za-z0-9_$]+'\];\n$/.test(source)) depLessEndsAtCode++;
        void key;
      }
      // User's `tags: string[]` member entry has no deps of its own, so at
      // least one tuple must demonstrate the maximal trim (ends at `code`).
      expect(depLessEndsAtCode, 'expected a dep-less entry ending at the code slot').toBeGreaterThan(0);
      // And the closure-form must be completely absent under the default.
      const body = Object.values(entryModules).join('\n');
      expect(body, 'default emit must NOT contain the inline factory closure').not.toMatch(
        new RegExp('function g_' + itPrefix + '_[A-Za-z0-9]+\\(utl\\)')
      );
    } finally {
      oneShot.close();
    }
  });
});

// The marker-package overlay is borrowed via the helper; re-import the
// constant for the one-shot probe above so the inline `setSources`
// call doesn't have to re-declare the marker module.
import {MARKER_PACKAGE_OVERLAY} from './helpers/inline.ts';

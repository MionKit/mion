// Cross-bundler proof for the @mionjs/devtools/runtypes/rollup entry. This drives the
// unplugin-generated Rollup plugin's hooks exactly as Rollup invokes them
// (buildStart, transform) and asserts the files-mode chain: buildStart writes
// the cache modules to real files under <genDir>/types, and the marker call is
// rewritten with an injected RELATIVE import pointing at one of those real
// files (no rtmod: specifier, no resolveId/load hooks). Loading that file
// from disk yields the validator generated from the type. Proof that the
// /rollup entry produces a working Rollup plugin off the shared unplugin
// factory. The /vite entry's full real-build coverage lives in build-split +
// build-sourcemap.
import {describe, expect, it} from 'vitest';
import path from 'node:path';
import fs from 'node:fs';
import runtypesRollup from '../src/runtypes/rollup.ts';
import {BIN, callHook, createMarkerProject, hasBinary} from './helpers/inline.ts';

const FIXTURE = `import {createValidateFn} from '@mionjs/run-types';
interface RollupThing {
  rollupProp: string;
}
export const isThing = createValidateFn<RollupThing>();
`;

// unplugin emits each Rollup hook as either a plain function or a { handler }
// object; invoke either form with a Rollup-like plugin context.

describe('rollup build / @mionjs/devtools/runtypes/rollup entry', () => {
  const register = hasBinary() ? it : it.skip;

  register(
    'produces a Rollup plugin whose hooks rewrite markers into real on-disk module imports',
    async () => {
      const FIXTURE_DIR = createMarkerProject('rt-build-rollup-');
      const ENTRY = path.join(FIXTURE_DIR, 'entry.ts');
      const OUT_DIR = path.join(FIXTURE_DIR, '.mion');
      fs.writeFileSync(ENTRY, FIXTURE);

      const plugin = runtypesRollup({binary: BIN, cwd: FIXTURE_DIR, tsconfig: 'tsconfig.json', genDir: OUT_DIR}) as any;
      expect(plugin.name).toBe('@mionjs/devtools');
      const ctx = {
        error(message: string): never {
          throw new Error(message);
        },
        warn(): void {},
      };
      try {
        // buildStart generates the whole program's cache modules to disk.
        await callHook(plugin.buildStart, ctx);

        // transform: the marker call is rewritten to the entry-binding form and
        // a RELATIVE import to a real on-disk module is injected (the same
        // rewrite /vite performs in files-mode — no rtmod: specifier).
        const transformed = (await callHook(plugin.transform, ctx, FIXTURE, ENTRY)) as {code: string} | null;
        expect(transformed).toBeTruthy();
        const code = transformed!.code;
        expect(code, `files-mode must not inject rtmod: imports:\n${code}`).not.toContain('rtmod:/');
        const match = code.match(/from '(\.\.?\/[^']+\.js)'/);
        expect(match, `expected an injected relative module import in:\n${code}`).toBeTruthy();
        const specifier = match![1];

        // The injected specifier resolves (relative to the entry file's dir) to
        // a real file that buildStart wrote under <genDir>/types.
        const moduleFile = path.resolve(path.dirname(ENTRY), specifier);
        expect(fs.existsSync(moduleFile), `injected import ${specifier} must point at a written module`).toBe(true);

        // The generated validator references the type's property — proof the
        // rollup entry's buildStart wrote the real, type-derived module to disk.
        const typesDir = path.join(OUT_DIR, 'types');
        const generated = fs
          .readdirSync(typesDir)
          .filter((name) => name.endsWith('.js'))
          .map((name) => fs.readFileSync(path.join(typesDir, name), 'utf8'))
          .join('\n');
        expect(generated).toContain('rollupProp');

        // VCS hygiene: every genDir folder self-documents (a README saying
        // what it is), and the regenerated types/ dir is gitignored.
        expect(fs.readFileSync(path.join(OUT_DIR, 'README.md'), 'utf8')).toContain('genDir');
        expect(fs.readFileSync(path.join(typesDir, 'README.md'), 'utf8')).toContain('regenerated');
        expect(fs.readFileSync(path.join(typesDir, '.gitignore'), 'utf8')).toContain('*');
      } finally {
        try {
          await callHook(plugin.buildEnd, ctx);
        } catch {
          // best-effort teardown
        }
        fs.rmSync(FIXTURE_DIR, {recursive: true, force: true});
      }
    },
    120_000
  );

  register(
    "buildStart writes a router's execution chains to <genDir>/api/chain.json, as mion compile does",
    async () => {
      const FIXTURE_DIR = createMarkerProject('rt-build-rollup-chain-');
      const OUT_DIR = path.join(FIXTURE_DIR, '.mion');
      fs.writeFileSync(path.join(FIXTURE_DIR, 'router.d.ts'), CHAIN_ROUTER_DTS);
      fs.writeFileSync(
        path.join(FIXTURE_DIR, 'server.ts'),
        `import {createMionRouter} from '@mionjs/router';
createMionRouter().initRoutes({hello: {type: 1 as const, handler: (ctx: unknown): string => 'hi'}});
`
      );
      const plugin = runtypesRollup({binary: BIN, cwd: FIXTURE_DIR, tsconfig: 'tsconfig.json', genDir: OUT_DIR}) as any;
      const ctx = {
        error(message: string): never {
          throw new Error(message);
        },
        warn(): void {},
      };
      try {
        await callHook(plugin.buildStart, ctx);
        const chain = JSON.parse(fs.readFileSync(path.join(OUT_DIR, 'api', 'chain.json'), 'utf8'));
        expect(chain.routers[0].routes.hello.methods).toEqual(['mionDeserializeRequest', 'hello', 'mionSerializeResponse']);
      } finally {
        try {
          await callHook(plugin.buildEnd, ctx);
        } catch {
          // best-effort teardown
        }
        fs.rmSync(FIXTURE_DIR, {recursive: true, force: true});
      }
    },
    120_000
  );
});

/** The few router types the build reads a chain from. */
const CHAIN_ROUTER_DTS = `declare module '@mionjs/router' {
  type Handler = (...args: any[]) => any;
  type ChainApi<R> = {
    [K in keyof R]: R[K] extends {type: infer T; handler: infer H extends Handler}
      ? {type: T; handler: H; options: {alwaysRun: false}; onDemand: false; types?: {params: []; return: ReturnType<H>; headers: never; isAsync: false}}
      : ChainApi<R[K]>;
  };
  export interface ChainTypes<R> {readonly routes?: ChainApi<R>; readonly router?: {}; readonly shared?: never}
  export interface MionRouter {
    initRoutes<R>(routes: R, buildVersion?: string, chainTypes?: ChainTypes<R>): void;
  }
  export function createMionRouter(): MionRouter;
}
`;

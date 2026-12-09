// typia's MODERN tsgo build (replaces the legacy Vite + @ryoppippi/unplugin-typia
// path, which is archived and has no tsgo support).
//
// The project runs on tsgo (typescript-go, published as `typescript` 7), and typia's
// tsgo path is the `samchon/ttsc` toolchain: typia ships a Go-native transform that
// plugs into ttsc. Bundlers bypass the `ttsc` CLI, so we drive the same transform
// through `@ttsc/unplugin` — its esbuild adapter applies typia's tsgo transform
// during the esbuild pass, then esbuild bundles everything to ONE runnable
// `dist/run.mjs` (ESM, node22) that the bench runner executes directly.
//
// Plugin discovery: `@ttsc/unplugin` compiles the tsconfig its `project` option names and hands back only that
// project's OWN files. The `../../shared` harness is type-checked but never emitted, so the wrapper below leaves it to
// esbuild's TypeScript loader (it holds no typia call). Without `project`, the adapter picks each FILE's nearest
// tsconfig.json, and the shared files have none.
//
// ttsc resolves the `typescript` package from this dir (TypeScript 7 ships the native
// compiler as `@typescript/typescript-<platform>`); the `@typescript/native-preview`
// package is no longer part of this lane. The first build compiles typia's native
// plugin once with the Go toolchain bundled in `@ttsc/<platform>` (no system Go, no
// download) and caches it under node_modules/.cache/ttsc/plugins/; the image bakes
// that cache at build time (container/website/Containerfile), so a bench build never
// pays the compile. The four pins in _deps/competitors/typia/package.json (typia,
// ttsc, @ttsc/unplugin, typescript) move TOGETHER: typia declares the ttsc range it
// works with, @ttsc/unplugin peers its exact ttsc line, and a typia dev build once
// mapped `./lib/internal/*` exports to files it did not ship.
//
// ── Why the predicate-strip wrapper below ────────────────────────────────────
// typia's tsgo transform replaces `createIs<T>()` with an IIFE whose returned
// validator carries a TS type-predicate annotation, e.g. `(input): input is T =>`.
// That annotation is pure TYPE syntax (no runtime meaning) and `@ttsc/unplugin`
// hands it to esbuild with `loader: 'ts'` for esbuild to strip. esbuild's
// lightweight TS parser strips almost all of them — but it has a real gap: a
// predicate whose union contains a PARENTHESIZED arm (typia emits this for
// subset-related unions, e.g. `input is SmallObj | (LargeObj)`) makes esbuild
// throw `Unexpected ":"`. So we wrap the unplugin's onLoad and surgically remove
// the `: input is <type> =>` return annotations before esbuild parses; the
// runtime validator bodies are untouched.
import {build} from 'esbuild';
import ttscEsbuild from '@ttsc/unplugin/esbuild';
import path from 'node:path';
import {fileURLToPath, pathToFileURL} from 'node:url';
import {stripReturnPredicates} from './strip-predicates.mjs';
import {checkTypiaBuildCache, clearTypiaBuildHash, writeTypiaBuildHash} from './build-cache.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));

// Wrap @ttsc/unplugin's esbuild adapter: run the typia transform, then strip the
// type-predicate annotations from whatever it returns so esbuild can parse it.
export const typiaTsgo = (tsconfig) => {
  // @ttsc/unplugin's option is `project` (the tsconfig whose program it compiles);
  // pointing it at a probe-including config puts the probe in the program so the
  // transform emits output for it (otherwise: "ttsc transform did not return output").
  const inner = ttscEsbuild(tsconfig ? {project: tsconfig} : undefined);
  // ttsc emits only the project's own files; anything outside (../../shared) is
  // handed back to esbuild untouched (see the header).
  const projectDir = tsconfig ? path.dirname(path.resolve(tsconfig)) : here;
  return {
    name: 'typia-tsgo',
    setup(esbuildApi) {
      const registerOnLoad = esbuildApi.onLoad.bind(esbuildApi);
      esbuildApi.onLoad = (options, callback) =>
        registerOnLoad(options, async (args) => {
          if (!args.path.startsWith(projectDir + path.sep)) return undefined;
          const result = await callback(args);
          if (result && typeof result.contents === 'string' && result.contents.includes(': input is ')) {
            return {...result, contents: stripReturnPredicates(result.contents)};
          }
          return result;
        });
      return inner.setup(esbuildApi);
    },
  };
};

// Build ONE probe entry, in-memory (write: false) for timing — the compile-time
// benchmark imports this. `transform: false` builds WITHOUT the typia transform (plain
// esbuild bundle, the no-transform baseline); `project` points ttsc at a tsconfig whose
// program includes the probe (else the transform returns nothing for it).
export async function buildProbe(entry, project, {transform = true} = {}) {
  await build({
    entryPoints: [entry],
    bundle: true,
    write: false,
    format: 'esm',
    platform: 'node',
    target: 'node22',
    minify: false,
    logLevel: 'silent',
    ...(project ? {tsconfig: project} : {}),
    plugins: transform ? [typiaTsgo(project)] : [],
  });
}

// Guarded so importing buildProbe from benchmarks does not trigger a suite build.
const isMain = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
if (isMain) {
  const force = process.argv.includes('--force') || process.env.MION_VALIDATION_BENCH_NO_CACHE === '1';
  const cache = checkTypiaBuildCache(here, {force});
  if (cache.hit) {
    console.log(`typia: dist/ up to date (${cache.hash.slice(0, 12)}), skipping build`);
  } else {
    clearTypiaBuildHash(here);
    const shared = {
      bundle: true,
      format: 'esm',
      platform: 'node',
      target: 'node22',
      minify: false,
      plugins: [typiaTsgo(path.join(here, 'tsconfig.json'))],
    };
    await build({...shared, entryPoints: [path.join(here, 'main.ts')], outfile: path.join(here, 'dist', 'run.mjs')});
    await build({...shared, entryPoints: [path.join(here, 'parseMain.ts')], outfile: path.join(here, 'dist', 'parse.mjs')});
    writeTypiaBuildHash(here, cache.hash);
  }
}

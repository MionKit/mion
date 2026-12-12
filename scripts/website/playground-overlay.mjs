// Builds the mion source overlay the playground resolver type-checks user
// snippets against: a `{ virtualPath -> content }` map staging the REAL package
// sources onto the resolver's virtual disk as a `node_modules/@mionjs/run-types/`
// tree. The scoped name MUST match marker.DefaultModule ("@mionjs/run-types") or
// the resolver's marker scanner won't recognize the injection markers (empty
// entryModules → the playground's cache column renders nothing).
//
// Single source of truth for two consumers (they MUST produce byte-identical
// overlays, or the browser playground and the Node tests would diverge):
//   - container/website/site-layers/mion-io/scripts/build-playground.mjs writes it to
//     runtypes-sources.json for the browser to fetch.
//   - packages/run-types/test/playground/nodeResolver.ts builds it in-memory
//     and injects it via setRuntypesPackageSources().
//
// Ported from the former packages/runtypes-playground/src/core/runtypesPackageSources.ts
// glob (query:'?raw'). A CUSTOM minimal package.json points the exports DIRECTLY
// at the `.ts` sources (unconditional), so bare bundler resolution +
// allowImportingTsExtensions finds them without a `source` custom condition.

import {readdirSync, readFileSync, statSync, writeFileSync} from 'node:fs';
import {dirname, join, relative, sep} from 'node:path';

// Repo-relative; build-playground.mjs rebuilds the overlay when any of these changes.
export const OVERLAY_INPUTS = ['packages/run-types/src', 'packages/run-types/package.json', 'scripts/website/playground-overlay.mjs'];

function walkTsFiles(dir) {
  const out = [];
  for (const entry of readdirSync(dir)) {
    const abs = join(dir, entry);
    if (statSync(abs).isDirectory()) {
      out.push(...walkTsFiles(abs));
    } else if (entry.endsWith('.ts') && !/\.(test|spec)\.ts$/.test(entry)) {
      out.push(abs);
    }
  }
  return out;
}

// Paths are POSIX-slashed so the overlay is identical on every OS.
export function buildRuntypesOverlay(srcDir) {
  const out = {};
  for (const abs of walkTsFiles(srcDir)) {
    const rel = relative(srcDir, abs).split(sep).join('/');
    out[`node_modules/@mionjs/run-types/src/${rel}`] = readFileSync(abs, 'utf8');
  }
  // A subpath with no `source` condition drops out of the JSON; packageOverlay.test.ts catches it.
  const {name, exports, imports} = JSON.parse(readFileSync(join(dirname(srcDir), 'package.json'), 'utf8'));
  const sourceExports = Object.fromEntries(Object.entries(exports).map(([subpath, target]) => [subpath, target.source]));
  const sourceImports = Object.fromEntries(Object.entries(imports ?? {}).map(([alias, target]) => [alias, target.source]));
  out['node_modules/@mionjs/run-types/package.json'] = JSON.stringify(
    {name, version: '0.0.0', exports: sourceExports, imports: sourceImports},
    null,
    2
  );
  return out;
}

// CLI: `node scripts/website/playground-overlay.mjs <srcDir> <outFile>` writes the
// overlay JSON that container/website/site-layers/mion-io/scripts/build-playground.mjs serves to the
// browser. Run directly; the export above is what the Node playground tests import.
if (import.meta.main) {
  const [srcDir, outFile] = process.argv.slice(2);
  if (!srcDir || !outFile) {
    console.error('usage: node scripts/website/playground-overlay.mjs <srcDir> <outFile>');
    process.exit(2);
  }
  writeFileSync(outFile, JSON.stringify(buildRuntypesOverlay(srcDir)));
  console.error(`==> wrote mion source overlay -> ${outFile}`);
}

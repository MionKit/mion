// Post-build: copies each src/**/*.ts beside its dist .js. A package.json `"scriptc": {"source": true}` makes scriptc
// compile that TypeScript instead of the shipped JavaScript, which it reads as untyped. Declarations sit in dist/types/,
// so no `.d.ts` import resolves to a copied `.ts`. The copies stay un-hollowed: scriptc builds the full bodies.

import {cpSync, existsSync, readdirSync} from 'node:fs';
import {join, relative} from 'node:path';

const SKIPPED = /\.(spec|test|d)\.ts$/;

export function shipTsSources(srcDir, distDir) {
  if (!existsSync(distDir)) throw new Error(`ship-ts-sources: ${distDir} is missing, build the package first`);
  const copied = [];
  for (const entry of readdirSync(srcDir, {recursive: true, withFileTypes: true})) {
    if (!entry.isFile() || !entry.name.endsWith('.ts') || SKIPPED.test(entry.name)) continue;
    const from = join(entry.parentPath, entry.name);
    const rel = relative(srcDir, from);
    cpSync(from, join(distDir, rel));
    copied.push(rel);
  }
  return copied.sort();
}

if (import.meta.main) {
  const copied = shipTsSources('src', 'dist');
  console.log(`ship-ts-sources: copied ${copied.length} TypeScript source(s) beside dist`);
}

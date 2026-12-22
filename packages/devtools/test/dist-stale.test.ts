// scripts/core/build.mjs decides from file times whether a package's dist needs a rebuild.
import {mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {expect, it} from 'vitest';
// @ts-expect-error plain ESM dev script, no types
import {distIsStale} from '../../../scripts/core/build.mjs';

it('a dist is stale once its src or a compiler file that writes into it is newer', () => {
  const dir = mkdtempSync(join(tmpdir(), 'mion-dist-stale-'));
  try {
    const written = (file: string, seconds: number) => {
      const full = join(dir, file);
      mkdirSync(join(full, '..'), {recursive: true});
      writeFileSync(full, '');
      utimesSync(full, seconds, seconds);
      return full;
    };
    const sentinel = written('dist/index.d.ts', 200);
    const src = written('src/index.ts', 100);
    const writer = written('writer.go', 100);
    const stale = (compilerSources: string[]) => distIsStale(join(dir, 'dist'), join(dir, 'src'), [sentinel], compilerSources);
    expect(stale([writer])).toBe(false);
    utimesSync(writer, 300, 300);
    expect(stale([writer])).toBe(true);
    expect(stale([])).toBe(false);
    utimesSync(src, 300, 300);
    expect(stale([])).toBe(true);
  } finally {
    rmSync(dir, {recursive: true, force: true});
  }
});

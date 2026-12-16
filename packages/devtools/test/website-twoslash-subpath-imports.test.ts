import {mkdirSync, mkdtempSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join, relative, resolve} from 'node:path';
import {afterAll, describe, expect, it} from 'vitest';
import {
  resolveSubpathImports,
  subpathImports,
  // @ts-expect-error untyped .js (the site's tsconfig only exists in its image)
} from '../../../container/website/site-layers/shared/server/utils/subpath-imports.js';

const REPO_ROOT = resolve(import.meta.dirname, '../../..');

describe('website twoslash: `#name` subpath imports', () => {
  const fixture = mkdtempSync(join(tmpdir(), 'twoslash-imports-'));
  afterAll(() => rmSync(fixture, {recursive: true, force: true}));

  it("maps run-types' #collection-brand to its dist declaration, inside the mounted dist folder", () => {
    const pkgDir = join(REPO_ROOT, 'packages/run-types');
    const target = subpathImports(pkgDir).get('#collection-brand');
    expect(target).toBe(join(pkgDir, 'dist/formats/collectionBrand.d.ts'));
    expect(relative(join(pkgDir, 'dist'), target!).startsWith('..')).toBe(false);
  });

  it('rewrites a declaration file import to the relative path of its target', () => {
    mkdirSync(join(fixture, 'dist/formats'), {recursive: true});
    writeFileSync(
      join(fixture, 'package.json'),
      JSON.stringify({
        imports: {
          '#brand': {types: {scriptc: './src/brand.scriptc.ts', default: './dist/formats/brand.d.ts'}},
          '#util': {types: './dist/util.d.ts'},
          '#source-only': {types: './src/only.ts'},
        },
      })
    );
    const imports = subpathImports(fixture);
    expect([...imports.keys()].sort()).toEqual(['#brand', '#util']);
    const dts = join(fixture, 'dist/formats/structural.d.ts');
    const content = [
      "import type { Brand } from '#brand';",
      'export type U = import("#util").U;',
      "import type { X } from '#unknown';",
    ].join('\n');
    expect(resolveSubpathImports(content, dts, imports)).toBe(
      [
        "import type { Brand } from './brand';",
        'export type U = import("../util").U;',
        "import type { X } from '#unknown';",
      ].join('\n')
    );
  });

  it('leaves a package without imports untouched', () => {
    const bare = join(fixture, 'bare');
    mkdirSync(bare);
    writeFileSync(join(bare, 'package.json'), '{}');
    const content = "import type { B } from '#brand';";
    expect(resolveSubpathImports(content, join(bare, 'index.d.ts'), subpathImports(bare))).toBe(content);
  });
});

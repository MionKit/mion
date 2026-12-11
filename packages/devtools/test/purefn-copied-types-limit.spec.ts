// A pure fn whose typed module copies more than 20 types fails `mion compile`; the comment above it is the exception.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {BIN, hasBinary} from './helpers/inline.ts';

const register = hasBinary() ? it : it.skip;

const TSCONFIG = JSON.stringify({
  compilerOptions: {
    target: 'ES2022',
    module: 'ESNext',
    moduleResolution: 'Bundler',
    lib: ['ES2023'],
    types: [],
    rootDir: 'src',
    outDir: 'dist',
    strict: true,
    skipLibCheck: true,
    allowImportingTsExtensions: true,
    rewriteRelativeImportExtensions: true,
  },
  include: ['src'],
});

// T1 names T2 ... names T21: 21 copies for one pure fn.
const TYPES_TS = Array.from(
  {length: 21},
  (_, i) => `export interface T${i + 1} { next: ${i < 20 ? `T${i + 2}` : 'string'}; }`
).join('\n');

function mainTs(comment: string): string {
  return `import {registerPureFn} from '@mionjs/run-types/runtime';
import type {T1} from './types.ts';
${comment}
export const walk = registerPureFn((value: T1): boolean => value !== undefined);
`;
}

function compile(comment: string): {status: number; output: string} {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-copied-types-'));
  try {
    const project = path.join(base, 'app');
    fs.mkdirSync(path.join(project, 'src'), {recursive: true});
    fs.writeFileSync(
      path.join(project, 'package.json'),
      JSON.stringify({name: '@acme/copied-types', private: true, type: 'module'})
    );
    fs.writeFileSync(path.join(project, 'tsconfig.json'), TSCONFIG);
    const scope = path.join(project, 'node_modules', '@mionjs');
    fs.mkdirSync(scope, {recursive: true});
    fs.symlinkSync(path.resolve(__dirname, '../../run-types'), path.join(scope, 'run-types'), 'dir');
    fs.writeFileSync(path.join(project, 'src', 'types.ts'), TYPES_TS);
    fs.writeFileSync(path.join(project, 'src', 'main.ts'), mainTs(comment));
    const args = [
      'compile',
      '--cwd',
      project,
      '--tsconfig',
      'tsconfig.json',
      '--gen-dir',
      path.join(project, '.mion'),
      '--emit-mode',
      'ts',
    ];
    const run = spawnSync(BIN, args, {encoding: 'utf8', maxBuffer: 32 * 1024 * 1024});
    return {status: run.status ?? -1, output: `${run.stdout}${run.stderr}`};
  } finally {
    fs.rmSync(base, {recursive: true, force: true});
  }
}

describe('purefn-too-many-copied-types', () => {
  register('fails the typed build, names the count and the first types', () => {
    const {status, output} = compile('');
    expect(status, output).not.toBe(0);
    expect(output).toContain('purefn-too-many-copied-types');
    expect(output).toContain('T1, T2, T3, T4, T5 and 16 more');
  });

  register('builds with @mion-expect-error or @mion-downgrade-error above the registration', () => {
    for (const directive of ['@mion-expect-error', '@mion-downgrade-error']) {
      const {status, output} = compile(`// ${directive} purefn-too-many-copied-types`);
      expect(status, `${directive}\n${output}`).toBe(0);
    }
  });
});

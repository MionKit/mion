// Cross-file contracts between .github/workflows/container-images.yml and scripts/container/image.mjs.

import {describe, it, expect} from 'vitest';
import {existsSync, readFileSync} from 'node:fs';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
// @ts-expect-error — plain .mjs repo script, no types.
import {ALL_TARGETS, planTargets} from '../../../scripts/container/image.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const workflow = readFileSync(join(REPO_ROOT, '.github/workflows/container-images.yml'), 'utf8');

function imageInputOptions(source: string): string[] {
  const block = /\bimage:\n[\s\S]*?\boptions:\n((?: {10}- .+\n)+)/.exec(source)?.[1] ?? '';
  return block
    .trim()
    .split('\n')
    .map((line) => line.replace(/^ *- /, '').trim());
}

describe('container-images workflow contracts', () => {
  it('workflow_dispatch image choices match ALL_TARGETS in scripts/container/image.mjs', () => {
    expect(imageInputOptions(workflow)).toEqual(['all', ...ALL_TARGETS]);
  });

  it('planTargets returns all targets with valid context dirs and 16-hex deps hashes', () => {
    const planned = planTargets('all') as Array<{
      target: string;
      repo: string;
      dir: string;
      remoteImage: string;
      depsHash: string;
    }>;
    expect(planned.map((item) => item.target)).toEqual(ALL_TARGETS);
    for (const item of planned) {
      expect(item.repo.length).toBeGreaterThan(0);
      expect(item.remoteImage).toMatch(new RegExp(`/${item.repo}:latest$`));
      expect(item.depsHash).toMatch(/^[0-9a-f]{16}$/);
      expect(existsSync(join(REPO_ROOT, item.dir, 'Containerfile'))).toBe(true);
    }
  });

  it('planTargets filters to a single target when named', () => {
    const planned = planTargets('e2e') as Array<{target: string; repo: string}>;
    expect(planned).toHaveLength(1);
    expect(planned[0]).toMatchObject({target: 'e2e', repo: 'tsrt-e2e'});
  });
});

// test:ci is the OOM fallback (.agents/docs/testing.md); its groups must cover every project in vitest.config.ts.

import {describe, it, expect} from 'vitest';
import {readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve, dirname, join} from 'node:path';
// @ts-expect-error — a plain .mjs repo script, no types.
import {BATCHES, batchDrift, projectConfigPaths, projectName, readProjectNames} from '../../../scripts/core/test-batches.mjs';
import buildGateConfig from '../vitest.build-gate.config.ts';
import coreConfig from '../vitest.core.config.ts';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const read = (relative: string): string => readFileSync(join(REPO_ROOT, relative), 'utf8');

type Drift = {missing: string[]; unknown: string[]; duplicate: string[]};
type Batch = {name: string; projects: string[]};
const batches = BATCHES as Batch[];
const drift = (projects: string[], groups: Batch[] = batches): Drift => batchDrift(projects, groups) as Drift;

describe('the batches cover every vitest project', () => {
  it('has no drift against the real vitest.config.ts', () => {
    expect(drift(readProjectNames() as string[])).toEqual({missing: [], unknown: [], duplicate: []});
  });

  it('runs every project the root config declares', () => {
    const declared = projectConfigPaths(read('vitest.config.ts')) as string[];
    const batched = batches.flatMap((batch) => batch.projects);
    // The count is the part that rotted: 16 batched against 21 declared.
    expect(batched).toHaveLength(declared.length);
    // The five that were missing, named so a reader sees which coverage this buys.
    expect(batched).toEqual(
      expect.arrayContaining(['runtypes', 'devtools-core', 'playground', '@mionjs/go-be-sidecar', 'mock-format-isolation'])
    );
  });

  // build-gate.test.ts can replace mion-bin/mion under live resolvers, so only `test:build-gate` runs it.
  it('keeps the build-gate test out of every root project', () => {
    expect(coreConfig.test?.exclude).toEqual(expect.arrayContaining(buildGateConfig.test?.include ?? []));
    expect(projectConfigPaths(read('vitest.config.ts'))).not.toContain('packages/devtools/vitest.build-gate.config.ts');
  });

  it('addresses projects by a name each project config actually declares', () => {
    for (const path of projectConfigPaths(read('vitest.config.ts')) as string[]) {
      expect(projectName(read(path)), `${path} declares no vitest project name`).toBeTruthy();
    }
  });
});

describe('the drift gate catches a batch list going stale', () => {
  // THE regression: a project added to vitest.config.ts and to no batch. Silent
  // before, and the reason test:ci proved nothing about half the repo.
  it('fails when a new project is added to the config but to no batch', () => {
    const withNewProject = [...(readProjectNames() as string[]), 'brand-new-project'];
    expect(drift(withNewProject).missing).toEqual(['brand-new-project']);
  });

  it('fails when a batch names a project the config does not define', () => {
    expect(drift(['runtypes'], [{name: 'one', projects: ['runtypes', 'ghost']}]).unknown).toEqual(['ghost']);
  });

  it('fails when two batches name the same project', () => {
    const twice = [
      {name: 'one', projects: ['runtypes']},
      {name: 'two', projects: ['runtypes']},
    ];
    expect(drift(['runtypes'], twice).duplicate).toEqual(['runtypes']);
  });

  it('passes only on an exact cover', () => {
    expect(drift(['a', 'b'], [{name: 'one', projects: ['b', 'a']}])).toEqual({missing: [], unknown: [], duplicate: []});
  });
});

// test:ci is the OOM fallback (.agents/docs/testing.md); its groups must cover every project in vitest.config.ts.

import {describe, it, expect} from 'vitest';
import {readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve, dirname, join} from 'node:path';
// @ts-expect-error — a plain .mjs repo script, no types.
import {BATCHES, batchDrift, projectConfigPaths, projectName, readProjectNames} from '../../../scripts/core/test-batches.mjs';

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

describe('the wiring still points at the batch script', () => {
  const packageJson = JSON.parse(read('package.json')) as {scripts: Record<string, string>};

  it('test:ci runs the batch script rather than a hand-written vitest line', () => {
    expect(packageJson.scripts['test:ci']).toBe('node scripts/miondevx.mjs core test-batches');
    expect(packageJson.scripts['check:test-batches']).toBe('node scripts/miondevx.mjs core test-batches --check');
  });

  it('ci.yml runs the drift gate', () => {
    expect(read('.github/workflows/ci.yml')).toContain('pnpm run check:test-batches');
  });

  it('miondevx dispatches core test-batches', () => {
    expect(read('scripts/miondevx.mjs')).toContain("if (sub === 'test-batches')");
  });
});

// Vitest's 10 s default cannot hold a project that compiles, builds or spawns a process under batch contention.
// type-budget's hook: 4.6 s alone, 10.6 s inside the mion-rest batch, where it failed a run that changed nothing near it.
const HEAVY_TIMEOUT_FLOOR = 30_000;

/** Projects whose tests or hooks compile, build, or spawn the resolver or workerd. **/
const HEAVY_PROJECTS = [
  'runtypes',
  'runtypes-ts',
  'runtypes-fixed-tuples',
  'playground',
  'type-budget',
  'drizzle-example-app',
  'devtools-core',
  'devtools',
  'drizzle-pg',
  'drizzle-mysql',
  'drizzle-sqlite',
  'platform-cloudflare',
] as const;

/** The rest: in-memory fixtures or an in-process server, or their own inline timeout on the hook. **/
const LIGHT_PROJECTS = [
  '@mionjs/go-be-sidecar',
  'mock-format-isolation',
  'core',
  'core-fixed-tuples',
  'router',
  'router-fixed-tuples',
  'test-router-fuzz',
  'test-router-fuzz-fixed-tuples',
  'client',
  'client-bundled',
  'client-fixed-tuples',
  'platform-aws',
  'platform-gcloud',
  'platform-node',
  'platform-vercel',
  'platform-uws',
  'bin-uws',
  'drizzle-root',
] as const;

/** undefined means the project takes vitest's default. **/
const declaredTimeout = (text: string, key: 'testTimeout' | 'hookTimeout'): number | undefined => {
  const match = new RegExp(`${key}:\\s*([0-9_]+)`).exec(text);
  return match ? Number(match[1].replace(/_/g, '')) : undefined;
};

/** Every project name mapped to the config text that declares it. **/
const projectConfigs = (): Map<string, string> => {
  const byName = new Map<string, string>();
  for (const path of projectConfigPaths(read('vitest.config.ts')) as string[]) {
    const text = read(path);
    byName.set(projectName(text) as string, text);
  }
  return byName;
};

describe('the compile and resolver projects raise their own timeouts', () => {
  it('gives every heavy project both a testTimeout and a hookTimeout above the floor', () => {
    const configs = projectConfigs();
    for (const project of HEAVY_PROJECTS) {
      const text = configs.get(project);
      expect(text, `${project} is no longer a vitest project`).toBeTruthy();
      for (const key of ['testTimeout', 'hookTimeout'] as const) {
        const value = declaredTimeout(text as string, key);
        expect(value, `${project} declares no ${key}, so it runs on vitest's 10s default`).toBeDefined();
        expect(value, `${project}'s ${key} is below the floor`).toBeGreaterThanOrEqual(HEAVY_TIMEOUT_FLOOR);
      }
    }
  });

  // Pins the regression shape: a new project arriving on the default passes alone, fails only in a batch.
  it('classifies every project the root config declares, exactly once', () => {
    const classified = [...HEAVY_PROJECTS, ...LIGHT_PROJECTS];
    const declared = [...projectConfigs().keys()];
    expect([...new Set(classified)]).toHaveLength(classified.length);
    expect(classified.slice().sort()).toEqual(declared.slice().sort());
  });
});

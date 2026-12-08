// Contract tests for the fuzz lanes and their budget tiers.
//
// The lane list lives in ONE place — the `FUZZ` registry in scripts/miondevx.mjs —
// and everything else derives from it or is pinned to it here:
//   - release-gate.yml and fuzz-soak.yml derive their soak matrices at runtime
//     via `miondevx core fuzz-lanes` (pinned: the emitter's output matches the
//     registry, and both workflows actually invoke it into a fromJSON matrix).
//   - fuzz-soak.yml's `lane` dispatch options are the one copy that can never
//     be derived (GitHub resolves choice options before any job runs), so that
//     list is pinned equal to the registry.
//   - ci.yml runs every lane on every PR at its QUICK budget; the lane names,
//     env values and the sweep's exclude list there are pinned to the
//     registry's `quick` blocks so the per-PR tier cannot silently drift.
//
// Why so paranoid: both failure shapes have already happened. A dead
// `jsonschema` lane sat in the gate's matrix after the suite was removed and
// broke the first round of the v0.12.0 release, and `roundtrip` / `size` /
// `nondata` had registered soak env vars with no registry entry to set them,
// so those budgets were unreachable for months.

import {describe, it, expect} from 'vitest';
import {spawnSync} from 'node:child_process';
import {readFileSync, readdirSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve, dirname, join} from 'node:path';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const read = (relative: string): string => readFileSync(join(REPO_ROOT, relative), 'utf8');

const miondevx = read('scripts/miondevx.mjs');
const releaseGate = read('.github/workflows/release-gate.yml');
const fuzzSoak = read('.github/workflows/fuzz-soak.yml');
const ci = read('.github/workflows/ci.yml');

// The registry keeps one entry per line for this parser's sake.
type Lane = {
  patterns: string[];
  hasGoTest: boolean;
  quick: Record<string, string>;
  soak: Record<string, string>;
  soakWorkflow?: string;
};
const registry = ((): Record<string, Lane> => {
  const start = miondevx.indexOf('const FUZZ = {');
  const block = miondevx.slice(start, miondevx.indexOf('\n};', start));
  const lanes: Record<string, Lane> = {};
  for (const [, lane, body] of block.matchAll(/^ {2}(\w+): \{(.*)$/gm)) {
    const tier = (name: string): Record<string, string> => {
      const match = new RegExp(`\\b${name}: \\{([^}]*)\\}`).exec(body);
      return match ? Object.fromEntries([...match[1].matchAll(/(\w+): '([^']*)'/g)].map(([, k, v]) => [k, v])) : {};
    };
    const patterns = [...(/\bpatterns: \[([^\]]*)\]/.exec(body)?.[1] ?? '').matchAll(/'([^']*)'/g)].map(([, p]) => p);
    const soakWorkflow = /\bsoakWorkflow: '([^']*)'/.exec(body)?.[1];
    lanes[lane] = {patterns, hasGoTest: /\bgoTest: \[/.test(body), quick: tier('quick'), soak: tier('soak'), soakWorkflow};
  }
  return lanes;
})();

const soakLanes = Object.keys(registry)
  .filter((lane) => Object.keys(registry[lane].soak).length > 0)
  .sort();
// A lane with a soak workflow of its own soaks there, never in the shared matrices.
const ownWorkflowLanes = soakLanes.filter((lane) => registry[lane].soakWorkflow);
const matrixLanes = soakLanes.filter((lane) => !registry[lane].soakWorkflow);
// The scheduling split the budgets encode: time-boxed lanes (a *_SOAK_MS wall
// clock — must never share CPU) vs count-based lanes (fixed coverage).
const timeBoxedLanes = soakLanes.filter((lane) => Object.keys(registry[lane].soak).some((k) => k.endsWith('_SOAK_MS'))).sort();
const countBasedLanes = soakLanes.filter((lane) => !timeBoxedLanes.includes(lane)).sort();

// A workflow list written as a YAML block sequence (only the dispatch options
// remain in that shape — the matrices are derived at runtime).
const yamlLaneBlock = (source: string, after: string): string[] => {
  const at = source.indexOf(after);
  const rest = source.slice(at + after.length);
  const lines = rest.split('\n').slice(1);
  const lanes: string[] = [];
  for (const line of lines) {
    const item = /^\s*- ([a-z0-9]+)\s*$/.exec(line);
    if (!item) break;
    lanes.push(item[1]);
  }
  return lanes.sort();
};
const dispatchOptions = yamlLaneBlock(fuzzSoak, '\n        options:').filter((lane) => lane !== 'all');

describe('the lane list has one source of truth: the miondevx FUZZ registry', () => {
  it('the registry actually yields soak lanes', () => {
    // Guards the parser itself: a rewritten registry that stops matching would
    // otherwise make every comparison below trivially pass on empty lists.
    expect(soakLanes.length).toBeGreaterThan(5);
    expect(soakLanes).toContain('convert');
    expect(timeBoxedLanes.length).toBeGreaterThan(2);
    expect(countBasedLanes.length).toBeGreaterThan(2);
  });

  it('`miondevx core fuzz-lanes` emits exactly the soak lanes without a workflow of their own (the matrix source)', () => {
    const emitted = spawnSync('node', ['scripts/miondevx.mjs', 'core', 'fuzz-lanes'], {
      cwd: REPO_ROOT,
      encoding: 'utf8',
      timeout: 30_000,
    });
    expect(emitted.status).toBe(0);
    expect((JSON.parse(emitted.stdout) as string[]).sort()).toEqual(matrixLanes);
  });

  it('`miondevx core fuzz-lanes --all` emits every soak lane (fuzz-soak.yml `all`)', () => {
    const emitted = spawnSync('node', ['scripts/miondevx.mjs', 'core', 'fuzz-lanes', '--all'], {
      cwd: REPO_ROOT,
      encoding: 'utf8',
      timeout: 30_000,
    });
    expect(emitted.status).toBe(0);
    expect((JSON.parse(emitted.stdout) as string[]).sort()).toEqual(soakLanes);
  });

  it('fuzz-soak.yml offers exactly the soak lanes as dispatch choices (the one underivable copy)', () => {
    expect(dispatchOptions).toEqual(soakLanes);
  });

  it('a lane with its own soak workflow has that workflow and the release gate calls it', () => {
    expect(ownWorkflowLanes.length).toBeGreaterThan(0);
    for (const lane of ownWorkflowLanes) {
      const workflow = registry[lane].soakWorkflow;
      expect(releaseGate).toContain(`uses: ./.github/workflows/${workflow}`);
      expect(read(`.github/workflows/${workflow}`)).toContain(`miondevx core fuzz ${lane} --soak`);
    }
  });
});

describe('every soak lane carries a quick budget (the per-PR tier)', () => {
  it('quick and soak cover the same lanes', () => {
    const quickLanes = Object.keys(registry)
      .filter((lane) => Object.keys(registry[lane].quick).length > 0)
      .sort();
    expect(quickLanes).toEqual(soakLanes);
  });

  for (const lane of soakLanes) {
    it(`${lane}: quick stays below its soak budget`, () => {
      const {quick, soak} = registry[lane];
      const shared = Object.keys(quick).filter((k) => k in soak);
      expect(shared.length).toBeGreaterThan(0);
      for (const k of shared) expect(Number(quick[k])).toBeLessThanOrEqual(Number(soak[k]));
      expect(shared.some((k) => Number(quick[k]) < Number(soak[k]))).toBe(true);
    });
  }
});

describe('ci.yml partitions time-boxed and count-based fuzz lanes cleanly', () => {
  const ciJob = (name: string): string => {
    const start = ci.indexOf(`\n  ${name}:\n`);
    expect(start, `ci.yml has no job '${name}'`).toBeGreaterThan(-1);
    const next = ci.slice(start + 1).search(/\n {2}[\w-]+:\n/);
    return next === -1 ? ci.slice(start) : ci.slice(start, start + 1 + next);
  };

  it('js-fuzz-timeboxed runs exactly the time-boxed lanes at --quick', () => {
    const command = /pnpm miondevx core fuzz ([a-z0-9 ]+) --quick/.exec(ciJob('js-fuzz-timeboxed'));
    expect(command, 'ci.yml has no `miondevx core fuzz … --quick` invocation').not.toBeNull();
    expect(command![1].trim().split(' ').sort()).toEqual(timeBoxedLanes);
  });

  it("the fuzz sweep excludes exactly the time-boxed lanes' files (nothing double-runs)", () => {
    const excluded = /--exclude '\*\*\/test\/fuzz\/\{([^}]*)\}\.integration\.test\.ts'/.exec(ciJob('js-fuzz-sweep'));
    expect(excluded, 'ci.yml sweep no longer excludes time-boxed lane files').not.toBeNull();
    const stems = excluded![1].split(',');
    expect(stems).toHaveLength(timeBoxedLanes.length);
    for (const lane of timeBoxedLanes) {
      const stem = registry[lane].patterns[0].replace(/\.integration$/, '');
      expect(stems.some((s) => s.includes(stem))).toBe(true);
    }
  });

  it("the sweep pins the count-based JS lanes' quick env values to the registry", () => {
    const sweep = ciJob('js-fuzz-sweep');
    const jsCountLanes = countBasedLanes.filter((lane) => !registry[lane].hasGoTest);
    expect(jsCountLanes.length).toBeGreaterThan(0);
    for (const lane of jsCountLanes) {
      for (const [k, v] of Object.entries(registry[lane].quick)) expect(sweep, `${lane} ${k}`).toContain(`${k}: '${v}'`);
    }
  });

  it("the Go suite pins the Go lanes' quick budgets to the registry", () => {
    const goSuite = ciJob('go-suite');
    const goLanes = Object.keys(registry).filter(
      (lane) => registry[lane].hasGoTest && Object.keys(registry[lane].quick).length > 0
    );
    expect(goLanes.length).toBeGreaterThan(0);
    for (const lane of goLanes) {
      for (const [k, v] of Object.entries(registry[lane].quick)) expect(goSuite, `${lane} ${k}`).toContain(`${k}: '${v}'`);
    }
  });
});

describe('a pnpm-free job can actually start', () => {
  const workflowsDir = join(REPO_ROOT, '.github/workflows');
  const workflows = readdirSync(workflowsDir).filter((file) => file.endsWith('.yml'));

  const jobsOf = (source: string): Array<{name: string; body: string}> => {
    const at = source.indexOf('\njobs:\n');
    if (at === -1) return [];
    const lines = source.slice(at + '\njobs:\n'.length).split('\n');
    const jobs: Array<{name: string; body: string}> = [];
    for (const line of lines) {
      const header = /^ {2}([\w-]+):\s*$/.exec(line);
      if (header) jobs.push({name: header[1], body: ''});
      else if (jobs.length > 0) jobs[jobs.length - 1].body += line + '\n';
    }
    return jobs;
  };

  const pnpmFreeJobs = workflows.flatMap((file) =>
    jobsOf(read(`.github/workflows/${file}`))
      .filter((job) => job.body.includes('actions/setup-node@'))
      .filter((job) => job.body.includes('actions/checkout@'))
      .filter((job) => !job.body.includes('pnpm/action-setup@') && !job.body.includes('.github/actions/bootstrap'))
      .map((job) => ({file, ...job}))
  );

  it('every pnpm-free job opts out of the pnpm cache', () => {
    expect(pnpmFreeJobs.length).toBeGreaterThan(0);
    for (const job of pnpmFreeJobs) {
      expect(job.body, `${job.file}:${job.name}`).toContain('package-manager-cache: false');
    }
  });
});

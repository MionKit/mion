// Pins the fuzz lane registry in scripts/miondevx.mjs against the emitter, fuzz-soak.yml's
// underivable dispatch choices, own-workflow lanes, and ci.yml's quick-budget partition.

import {describe, it, expect} from 'vitest';
import {spawnSync} from 'node:child_process';
import {readFileSync, readdirSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve, dirname, join} from 'node:path';
import {timeBoxedLanes} from '../../../scripts/lib/fuzz-schedule.mjs';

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
// The CI split: lanes counted by their own *_ROUNDS knob run per lane in js-fuzz-lanes;
// the MION_FUZZ_ITER lanes ride the sweep and the Go suite.
const roundsLanes = soakLanes.filter((lane) => Object.keys(registry[lane].quick).some((k) => k.endsWith('_ROUNDS'))).sort();
const iterLanes = soakLanes.filter((lane) => !roundsLanes.includes(lane)).sort();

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
    // Guards the parser: an unmatched registry would make every comparison below pass on empty lists.
    expect(soakLanes.length).toBeGreaterThan(5);
    expect(soakLanes).toContain('convert');
    expect(roundsLanes.length).toBeGreaterThan(2);
    expect(iterLanes.length).toBeGreaterThan(2);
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

describe('every soak lane carries a quick budget, and every quick budget is a count', () => {
  it('quick and soak cover the same lanes', () => {
    const quickLanes = Object.keys(registry)
      .filter((lane) => Object.keys(registry[lane].quick).length > 0)
      .sort();
    expect(quickLanes).toEqual(soakLanes);
  });

  for (const lane of soakLanes) {
    it(`${lane}: quick reads no wall clock`, () => {
      const keys = Object.keys(registry[lane].quick);
      expect(keys.length).toBeGreaterThan(0);
      for (const k of keys) expect(k).toMatch(/^MION_FUZZ_(\w+_ROUNDS|ITER)$/);
      for (const v of Object.values(registry[lane].quick)) expect(Number(v)).toBeGreaterThan(0);
    });
  }

  for (const lane of iterLanes) {
    it(`${lane}: quick count stays below its soak count`, () => {
      const {quick, soak} = registry[lane];
      expect(Number(quick.MION_FUZZ_ITER)).toBeLessThan(Number(soak.MION_FUZZ_ITER));
    });
  }
});

describe('ci.yml partitions the per-lane and the sweep fuzz lanes cleanly', () => {
  const ciJob = (name: string): string => {
    const start = ci.indexOf(`\n  ${name}:\n`);
    expect(start, `ci.yml has no job '${name}'`).toBeGreaterThan(-1);
    const next = ci.slice(start + 1).search(/\n {2}[\w-]+:\n/);
    return next === -1 ? ci.slice(start) : ci.slice(start, start + 1 + next);
  };

  it('js-fuzz-lanes runs exactly the *_ROUNDS lanes at --quick', () => {
    const command = /pnpm miondevx core fuzz ([a-z0-9 ]+) --quick/.exec(ciJob('js-fuzz-lanes'));
    expect(command, 'ci.yml has no `miondevx core fuzz … --quick` invocation').not.toBeNull();
    expect(command![1].trim().split(' ').sort()).toEqual(roundsLanes);
    // One file at a time, so no lane's resolver compile timeout sees the other lanes' load.
    expect(ciJob('js-fuzz-lanes')).toContain('--quick --no-file-parallelism');
  });

  it("the fuzz sweep excludes exactly the *_ROUNDS lanes' files (nothing double-runs)", () => {
    const excluded = /--exclude '\*\*\/test\/fuzz\/\{([^}]*)\}\.integration\.test\.ts'/.exec(ciJob('js-fuzz-sweep'));
    expect(excluded, 'ci.yml sweep no longer excludes the per-lane files').not.toBeNull();
    const stems = excluded![1].split(',');
    expect(stems).toHaveLength(roundsLanes.length);
    for (const lane of roundsLanes) {
      const stem = registry[lane].patterns[0].replace(/\.integration$/, '');
      expect(stems.some((s) => s.includes(stem))).toBe(true);
    }
  });

  it("the sweep pins the count-based JS lanes' quick env values to the registry", () => {
    const sweep = ciJob('js-fuzz-sweep');
    const jsCountLanes = iterLanes.filter((lane) => !registry[lane].hasGoTest);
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
      .filter((job) => /(actions|useblacksmith)\/checkout@/.test(job.body))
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

describe('a multi-lane run shares CPU only when no lane runs on a wall clock', () => {
  const lanes = ['types', 'nondata'];

  it('--soak runs time-boxed lanes one at a time', () => {
    expect(timeBoxedLanes(lanes, 'soak', registry, {})).toEqual(lanes);
  });

  it('--quick is a count, so the lanes may share CPU', () => {
    expect(timeBoxedLanes(lanes, 'quick', registry, {})).toEqual([]);
  });

  it('a soak var exported by hand, with no tier, still runs one at a time', () => {
    expect(timeBoxedLanes(lanes, undefined, registry, {MION_FUZZ_TYPES_SOAK_MS: '600000'})).toEqual(['types']);
    expect(timeBoxedLanes(lanes, undefined, registry, {})).toEqual([]);
  });

  it('the MION_FUZZ_ITER lanes are never time-boxed', () => {
    expect(timeBoxedLanes(iterLanes, 'soak', registry, {})).toEqual([]);
  });
});

// Contract and runtime tests for benchmark lanes, results readers, and cross-file wiring.

import {describe, it, expect, beforeAll} from 'vitest';
import {spawnSync} from 'node:child_process';
import {readFileSync, readdirSync, existsSync, mkdtempSync, writeFileSync} from 'node:fs';
import {fileURLToPath, pathToFileURL} from 'node:url';
import {resolve, dirname, join} from 'node:path';
import {tmpdir} from 'node:os';
import {TYPESCRIPT_FLOOR_MAJOR} from '../src/core/typescript-floor.ts';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const BENCH_DIR = join(REPO_ROOT, 'container/benchmarks');
const COMPETITORS = ['mion', 'zod', 'typebox', 'ajv', 'typia'];

const read = (relative: string): string => readFileSync(join(REPO_ROOT, relative), 'utf8');

const typecostArtifact = (form: string): string =>
  JSON.stringify({
    competitor: form,
    cases: [{key: 'ATOMIC.string', group: 'ATOMIC', name: 'string', instantiations: 12}],
    total: 12,
  });

describe('the shared cases only assert error keys a format can produce', () => {
  const ERROR_KEYS_SRC = join(REPO_ROOT, 'packages/run-types/src/go-generated/formatErrorKeys.generated.ts');
  let errorKeys = new Set<string>();
  beforeAll(async () => {
    const {FORMAT_ERROR_KEYS} = (await import(pathToFileURL(ERROR_KEYS_SRC).href)) as {
      FORMAT_ERROR_KEYS: Record<string, readonly string[]>;
    };
    errorKeys = new Set(Object.values(FORMAT_ERROR_KEYS).flat());
  });

  function tsFiles(dir: string): string[] {
    return readdirSync(dir, {withFileTypes: true}).flatMap((entry) => {
      const full = join(dir, entry.name);
      if (entry.isDirectory()) return tsFiles(full);
      return entry.name.endsWith('.ts') ? [full] : [];
    });
  }

  it('declares expectedFormatErrors only on real error keys', () => {
    expect(errorKeys.size).toBeGreaterThan(0);
    const offenders: string[] = [];
    for (const file of tsFiles(join(BENCH_DIR, 'shared/cases'))) {
      for (const match of readFileSync(file, 'utf8').matchAll(/formatPathTail:\s*'([^']+)'/g)) {
        if (!errorKeys.has(match[1])) offenders.push(`${file.slice(REPO_ROOT.length + 1)}: ${match[1]}`);
      }
    }
    expect(offenders).toEqual([]);
  });
});

describe('the default bench run is a correctness gate', () => {
  it('refuses --only with no competitor list instead of running them all', () => {
    for (const args of [['--only'], ['--only', '--quick']]) {
      const run = spawnSync(process.execPath, [join(REPO_ROOT, 'scripts/miondevx.mjs'), 'bench', ...args], {
        cwd: REPO_ROOT,
        encoding: 'utf8',
      });
      expect(run.status, run.stderr).toBe(2);
      expect(run.stderr).toContain('bench: --only needs a comma list of competitors');
    }
  }, 120_000);

  it('takes --rounds on the bare run and refuses a count that runs no round', () => {
    const bench = (...args: string[]) =>
      spawnSync(process.execPath, [join(REPO_ROOT, 'scripts/miondevx.mjs'), 'bench', ...args], {
        cwd: REPO_ROOT,
        encoding: 'utf8',
      });
    const missing = bench('--rounds');
    expect(missing.status, missing.stderr).toBe(2);
    expect(missing.stderr).toContain('bench: --rounds needs a number');
    for (const args of [
      ['--rounds', '0'],
      ['--quick', '--rounds=2.5'],
    ]) {
      const run = bench(...args);
      expect(run.status, run.stderr).toBe(2);
      expect(run.stderr).toContain('MION_VALIDATION_BENCH_ROUNDS must be a whole number');
    }
  }, 180_000);

  it('runs only the competitors --only names, and refuses an unknown one', async () => {
    // @ts-expect-error plain ESM dev script, no types
    const bench = await import('../../../scripts/website/bench-data/bench.mjs');
    bench.setOnlyCompetitors('zod,ajv');
    expect(bench.competitorList()).toEqual(['zod', 'ajv']);
    expect(() => bench.setOnlyCompetitors('zod,nope')).toThrow(/--only takes a comma list/);
  });
});

describe('aggregate.mjs survives the other artifacts that share results/', () => {
  function runAggregate(files: Record<string, string>): {status: number | null; stdout: string; stderr: string} {
    const dir = mkdtempSync(join(tmpdir(), 'rt-aggregate-'));
    for (const [name, body] of Object.entries(files)) writeFileSync(join(dir, name), body);
    const run = spawnSync(process.execPath, [join(BENCH_DIR, 'aggregate.mjs')], {
      encoding: 'utf8',
      env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: dir},
    });
    return {status: run.status, stdout: run.stdout, stderr: run.stderr};
  }

  const competitorResult = (name: string): string =>
    JSON.stringify({
      competitor: name,
      env: {node: process.version, timeMs: 0, noTiming: true},
      summary: {
        total: 1,
        fail: 0,
        errored: 0,
        validate: {ok: 1, fail: 0, errored: 0, notSupported: 0},
        validationErrors: {ok: 0, fail: 0, errored: 0, notSupported: 1},
      },
      cases: [
        {
          key: 'ATOMIC.string',
          suite: 'validation',
          group: 'ATOMIC',
          name: 'string',
          samplesOverridden: false,
          validate: {status: 'ok', validOpsSec: 1000, invalidOpsSec: 900, mixedOpsSec: 950, detail: null},
          validationErrors: {status: 'not-supported', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: null},
        },
      ],
    });

  it('renders the table instead of crashing on audit / typecost / env artifacts', () => {
    const run = runAggregate({
      'zod.json': competitorResult('zod'),
      'env.json': JSON.stringify({node: process.version}),
      'zod.alignment.json': JSON.stringify({competitor: 'zod', records: []}),
      'alignment-misalignments.json': JSON.stringify({misalignments: []}),
      'zod.typecost.json': typecostArtifact('zod'),
      'mion-type.typecost.json': typecostArtifact('mion-type'),
      'mion.compiletime.json': JSON.stringify({library: 'mion', stripMs: 1}),
    });
    expect(run.stderr).not.toContain('TypeError');
    expect(run.status).toBe(0);
    const headers = run.stdout.split('\n').filter((line) => line.trimStart().startsWith('case'));
    expect(headers.length).toBeGreaterThan(0);
    for (const header of headers) expect(header.match(/zod/g)?.length).toBe(1);
    expect(run.stdout).not.toContain('mion-type');
    expect(run.stdout).toContain('· ATOMIC');
    expect(run.stdout).toContain('zod');
  });

  it('exits non-zero when a competitor accepted invalid data or rejected valid data', () => {
    const failing = JSON.parse(competitorResult('zod'));
    failing.summary.fail = 1;
    failing.cases[0].validate = {...failing.cases[0].validate, status: 'fail', detail: 'invalid[0] accepted'};
    const run = runAggregate({'zod.json': JSON.stringify(failing)});
    expect(run.status).toBe(1);
    expect(run.stdout).toContain('zod / ATOMIC.string [validate]: fail');
  });

  it('names what it skipped, so a malformed competitor file is not dropped in silence', () => {
    const run = runAggregate({'zod.json': competitorResult('zod'), 'ajv.json': '{ not json'});
    expect(run.status).toBe(0);
    expect(run.stdout).toContain('ajv.json');
    expect(run.stdout).toContain('unreadable JSON');
  });
});

describe('gen-docs.mjs reads results/ the same way everywhere', () => {
  const results = (name: string, key: string, suite: string): string =>
    JSON.stringify({
      competitor: name,
      cases: [
        {
          key,
          suite,
          group: key.split('.')[0],
          name: key.split('.')[1],
          validate: {status: 'ok', validOpsSec: 1, invalidOpsSec: 1, mixedOpsSec: 1},
          validationErrors: {status: 'ok', validOpsSec: 1, invalidOpsSec: 1, mixedOpsSec: 1},
        },
      ],
      summary: {total: 1, fail: 0, errored: 0},
    });

  function readResults(dir: string): {competitors: string[]; firstCaseKey: string | null; error?: string} {
    const genDocs = pathToFileURL(join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs')).href;
    const script = `
      const {readCompetitorResults} = await import(${JSON.stringify(genDocs)});
      try {
        const results = readCompetitorResults(process.argv[1]);
        process.stdout.write(JSON.stringify({competitors: results.map((r) => r.competitor), firstCaseKey: results[0]?.cases[0]?.key ?? null}));
      } catch (err) {
        process.stdout.write(JSON.stringify({competitors: [], firstCaseKey: null, error: err.message}));
      }
    `;
    const run = spawnSync(process.execPath, ['--input-type=module', '-e', script, dir], {encoding: 'utf8'});
    expect(run.stderr).not.toContain('TypeError');
    expect(run.status, run.stderr).toBe(0);
    return JSON.parse(run.stdout);
  }

  function resultsDir(files: Record<string, string>): string {
    const dir = mkdtempSync(join(tmpdir(), 'rt-gen-docs-'));
    for (const [name, body] of Object.entries(files)) writeFileSync(join(dir, name), body);
    return dir;
  }

  it('keeps the competitor results and skips every other artifact that shares the dir', () => {
    const dir = resultsDir({
      'zod.json': results('zod', 'ATOMIC.string', 'validation'),
      'env.json': JSON.stringify({node: process.version}),
      'zod.alignment.json': JSON.stringify({competitor: 'zod', records: [], totals: {misalignments: 0}}),
      'alignment-misalignments.json': JSON.stringify({misalignments: []}),
      'mion.compiletime.json': JSON.stringify({library: 'mion', stripMs: 1}),
      'transform-wire.json': JSON.stringify({mode: 'go', samples: []}),
      'zod.spec.json': results('zod', 'JSON_SCHEMA.type', 'validation'),
      'broken.json': '{ not json',
    });
    expect(readResults(dir)).toEqual({competitors: ['zod'], firstCaseKey: 'ATOMIC.string'});
  });

  it('never absorbs a typecost artifact as a competitor', () => {
    const dir = resultsDir({
      'zod.json': results('zod', 'ATOMIC.string', 'validation'),
      'zod.typecost.json': typecostArtifact('zod'),
      'typebox.typecost.json': typecostArtifact('typebox'),
      'mion-type.typecost.json': typecostArtifact('mion-type'),
      'mion-schema.typecost.json': typecostArtifact('mion-schema'),
    });
    expect(readResults(dir)).toEqual({competitors: ['zod'], firstCaseKey: 'ATOMIC.string'});
  });

  it('fails loudly when two files claim the same competitor, instead of duplicating its column', () => {
    const dir = mkdtempSync(join(tmpdir(), 'rt-gen-docs-dup-'));
    writeFileSync(join(dir, 'zod.json'), results('zod', 'ATOMIC.string', 'validation'));
    writeFileSync(join(dir, 'zodcopy.json'), results('zod', 'ATOMIC.number', 'validation'));
    const {competitors, error} = readResults(dir);
    expect(competitors).toEqual([]);
    expect(error).toContain("two results for competitor 'zod'");
    expect(error).toContain('zod.json');
    expect(error).toContain('zodcopy.json');
  });

  it('returns nothing for a lane directory that was never written', () => {
    expect(readResults(join(tmpdir(), 'rt-gen-docs-absent-lane'))).toEqual({competitors: [], firstCaseKey: null});
  });
});

describe('miondevx bench sub-verbs reach bench.mjs', () => {
  const miondevx = read('scripts/miondevx.mjs');
  const bench = read('scripts/website/bench-data/bench.mjs');
  const exposed = [...(/const BENCH_SUB = new Set\(\[([^\]]*)]/.exec(miondevx)?.[1] ?? '').matchAll(/'([^']+)'/g)].map(
    (match) => match[1]
  );
  const dispatched = new Set([...bench.matchAll(/case '([^']+)':/g)].map((match) => match[1]));

  it('every exposed verb has a dispatch case', () => {
    expect(exposed.length).toBeGreaterThan(0);
    expect(exposed.filter((verb) => !dispatched.has(verb))).toEqual([]);
  });

  it('every competitor project lists its own first-party sources, so the gate covers them', () => {
    for (const competitor of COMPETITORS) {
      const dir = join(BENCH_DIR, 'competitors', competitor);
      const {include} = JSON.parse(readFileSync(join(dir, 'tsconfig.json'), 'utf8'));
      const maps = ['cases.ts', 'schemaCases.ts'].filter(
        (file) => existsSync(join(dir, file)) && readFileSync(join(dir, file), 'utf8').includes('CompetitorCases')
      );
      for (const map of maps) expect(include, `${competitor}/tsconfig.json`).toContain(map);
      expect(include).toContain('../../shared');
    }
  });
});

describe('every bench lane that loads the devtools plugin runs a supported TypeScript', () => {
  it.each(['container/benchmarks/_deps/competitors/mion/package.json', 'container/mion-bench/_deps/mion/package.json'])(
    '%s',
    (manifestPath) => {
      const manifest = JSON.parse(read(manifestPath)) as {
        dependencies?: Record<string, string>;
        devDependencies?: Record<string, string>;
      };
      const typescript = manifest.devDependencies?.typescript ?? manifest.dependencies?.typescript ?? '';
      expect(typescript).toMatch(/^\d+\.\d+\.\d+$/);
      expect(Number(typescript.split('.')[0])).toBeGreaterThanOrEqual(TYPESCRIPT_FLOOR_MAJOR);
    }
  );
});

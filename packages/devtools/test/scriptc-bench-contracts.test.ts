import {describe, it, expect} from 'vitest';
import {spawnSync} from 'node:child_process';
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

function makeValidationResult(
  competitor: string,
  cases: {key: string; suite: string; group: string; name: string; status: string; valid: number; invalid: number}[]
) {
  const ok = cases.filter((entry) => entry.status === 'ok').length;
  const notSupported = cases.filter((entry) => entry.status === 'not-supported').length;
  const summary = {ok, fail: 0, errored: 0, notSupported};
  return {
    competitor,
    generatedAt: '2026-12-09T00:00:00.000Z',
    runtime: competitor.includes('scriptc') ? 'scriptc' : 'node',
    skippedGroups: [],
    env: {node: 'v26.0.0', timeMs: 50, noTiming: false},
    cases: cases.map((entry) => ({
      key: entry.key,
      suite: entry.suite,
      group: entry.group,
      name: entry.name,
      samplesOverridden: false,
      validate: {status: entry.status, validOpsSec: entry.valid, invalidOpsSec: entry.invalid, mixedOpsSec: 0, detail: null},
      validationErrors: {
        status: entry.status,
        validOpsSec: Math.round(entry.valid * 0.8),
        invalidOpsSec: Math.round(entry.invalid * 0.5),
        mixedOpsSec: 0,
        detail: null,
      },
    })),
    summary: {total: cases.length, validate: summary, validationErrors: summary, fail: 0, errored: 0},
  };
}

function makeParseResult(
  competitor: string,
  slug: string,
  cases: {key: string; group: string; name: string; status: string; valid: number; invalid: number}[]
) {
  const ok = cases.filter((entry) => entry.status === 'ok').length;
  const notSupported = cases.filter((entry) => entry.status === 'not-supported').length;
  return {
    competitor,
    slug,
    generatedAt: '2026-12-09T00:00:00.000Z',
    runtime: competitor.includes('scriptc') ? 'scriptc' : 'node',
    env: {node: 'v26.0.0', timeMs: 50, noTiming: false},
    cases: cases.map((entry) => ({
      key: entry.key,
      group: entry.group,
      name: entry.name,
      parse: {status: entry.status, validOpsSec: entry.valid, invalidOpsSec: entry.invalid, mixedOpsSec: 0, detail: null},
    })),
    summary: {total: cases.length, parse: {ok, fail: 0, errored: 0, notSupported}, fail: 0, errored: 0},
  };
}

describe('scriptc benchmark contracts', () => {
  it('registers scriptc columns in BENCH_COLUMNS and bench CI lane items', async () => {
    const {BENCH_COLUMNS, BENCH_TARGETS, PARSE_COLUMNS, SCRIPTC_COLUMNS, VALIDATION_COLUMNS, columnProblems} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/columns.mjs')
    )) as {
      BENCH_COLUMNS: Record<string, string[]>;
      BENCH_TARGETS: string[];
      PARSE_COLUMNS: string[];
      SCRIPTC_COLUMNS: string[];
      VALIDATION_COLUMNS: string[];
      columnProblems: (bench: string, cols: string[], opts?: {requireAll?: boolean}) => string[];
    };
    const {LANES} = (await import(path.join(REPO_ROOT, 'scripts/ci/lanes.mjs'))) as {
      LANES: {bench: {items: Record<string, unknown>}};
    };

    expect(BENCH_TARGETS).toContain('mion-scriptc');
    expect(VALIDATION_COLUMNS[0]).toBe('mion (scriptc)');
    expect(PARSE_COLUMNS[0]).toBe('mion (scriptc · parse · clone)');
    expect(PARSE_COLUMNS).not.toContain('mion (scriptc · parse · mutate)');
    expect(BENCH_COLUMNS.scriptc).toEqual(SCRIPTC_COLUMNS);
    expect(BENCH_COLUMNS['scriptc-parse']).toEqual(SCRIPTC_COLUMNS);
    expect(columnProblems('scriptc', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('scriptc-parse', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(LANES.bench.items['mion-scriptc']).toBeDefined();
  });

  it('builds scriptc and scriptc-parse datasets, passes aggregate, and excludes mion (scriptc) from pr-report drift', async () => {
    const {buildScriptcBench} = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs'))) as {
      buildScriptcBench: (opts: {
        resultsDir: string;
        parseResultsDir: string;
        outRoot: string;
        env?: Record<string, unknown>;
      }) => number;
    };
    const {machineDrift} = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/pr-report.mjs'))) as {
      machineDrift: (pr: {cases: Map<string, unknown>}, live: {cases: Map<string, unknown>}) => number;
    };

    const tmp = mkdtempSync(path.join(tmpdir(), 'scriptc-bench-docs-'));
    try {
      const resultsRoot = path.join(tmp, 'results');
      const parseDir = path.join(resultsRoot, 'parse');
      const outRoot = path.join(tmp, 'out');
      mkdirSync(parseDir, {recursive: true});

      writeFileSync(
        path.join(resultsRoot, 'mion-scriptc.json'),
        JSON.stringify(
          makeValidationResult('mion (scriptc)', [
            {
              key: 'REALWORLD.user',
              suite: 'realworld',
              group: 'REALWORLD',
              name: 'user',
              status: 'ok',
              valid: 9_000_000,
              invalid: 12_000_000,
            },
            {
              key: 'ATOMIC.string',
              suite: 'validation',
              group: 'ATOMIC',
              name: 'string',
              status: 'ok',
              valid: 50_000_000,
              invalid: 45_000_000,
            },
          ])
        )
      );
      writeFileSync(
        path.join(resultsRoot, 'mion.json'),
        JSON.stringify(
          makeValidationResult('mion', [
            {
              key: 'REALWORLD.user',
              suite: 'realworld',
              group: 'REALWORLD',
              name: 'user',
              status: 'ok',
              valid: 3_000_000,
              invalid: 4_000_000,
            },
            {
              key: 'ATOMIC.string',
              suite: 'validation',
              group: 'ATOMIC',
              name: 'string',
              status: 'ok',
              valid: 25_000_000,
              invalid: 20_000_000,
            },
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'mion-scriptc-parse-clone.json'),
        JSON.stringify(
          makeParseResult('mion (scriptc · parse · clone)', 'mion-scriptc-parse-clone', [
            {key: 'OBJECTS.simple', group: 'OBJECTS', name: 'simple', status: 'ok', valid: 8_000_000, invalid: 11_000_000},
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'mion-parse-clone.json'),
        JSON.stringify(
          makeParseResult('mion (parse · clone)', 'mion-parse-clone', [
            {key: 'OBJECTS.simple', group: 'OBJECTS', name: 'simple', status: 'ok', valid: 2_500_000, invalid: 4_000_000},
          ])
        )
      );

      const aggVal = spawnSync('node', [path.join(REPO_ROOT, 'container/benchmarks/aggregate.mjs')], {
        env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: resultsRoot},
        encoding: 'utf8',
      });
      expect(aggVal.status, aggVal.stderr || aggVal.stdout).toBe(0);
      expect(aggVal.stdout).toContain('mion (scriptc)');

      const aggParse = spawnSync('node', [path.join(REPO_ROOT, 'container/benchmarks/aggregate.mjs'), '--parse'], {
        env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: resultsRoot},
        encoding: 'utf8',
      });
      expect(aggParse.status, aggParse.stderr || aggParse.stdout).toBe(0);
      expect(aggParse.stdout).toContain('scriptc:p-cln');

      const count = buildScriptcBench({
        resultsDir: resultsRoot,
        parseResultsDir: parseDir,
        outRoot,
        env: {
          generatedAt: '2026-12-09T00:00:00.000Z',
          os: 'linux',
          cpu: 'Test CPU',
          cores: 8,
          node: 'v26.0.0',
          versions: {mion: '0.12.0'},
        },
      });
      expect(count).toBe(3);

      const valIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc', 'index.json'), 'utf8'));
      expect(valIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(valIndex.metrics.map((m: {key: string}) => m.key)).toEqual(['validate', 'validationErrors']);
      expect(valIndex.sections[0].cases[0].results['mion (scriptc)'].validate.valid).toBe(9_000_000);

      const parseIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc-parse', 'index.json'), 'utf8'));
      expect(parseIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(parseIndex.metrics.map((m: {key: string}) => m.key)).toEqual(['parse', 'parseInvalid']);
      expect(parseIndex.sections[0].cases[0].results['mion (scriptc)'].parse.valid).toBe(8_000_000);

      // Drift must only measure non-mion competitors, ignoring mion and mion (scriptc).
      const liveCases = new Map([
        [
          'ATOMIC.string',
          {
            group: 'ATOMIC',
            results: {
              'mion (scriptc)': {validate: {status: 'ok', valid: 100, invalid: 100}},
              mion: {validate: {status: 'ok', valid: 50, invalid: 50}},
              zod: {validate: {status: 'ok', valid: 10, invalid: 10}},
            },
          },
        ],
      ]);
      const prCases = new Map([
        [
          'ATOMIC.string',
          {
            group: 'ATOMIC',
            results: {
              'mion (scriptc)': {validate: {status: 'ok', valid: 500, invalid: 500}},
              mion: {validate: {status: 'ok', valid: 200, invalid: 200}},
              zod: {validate: {status: 'ok', valid: 12, invalid: 12}},
            },
          },
        ],
      ]);
      expect(machineDrift({cases: prCases}, {cases: liveCases})).toBeCloseTo(1.2, 5);
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('compiles and runs a filtered native scriptc parse smoke case end to end', async () => {
    const {buildScriptcParse, runScriptcParse} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/scriptc-bench.mjs')
    )) as {
      buildScriptcParse: (opts?: {caseFilter?: string}) => Promise<unknown>;
      runScriptcParse: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; parse: {status: string; detail: string | null}}[];
        summary: {ok?: number; fail: number; errored: number; parse: {ok: number; fail: number; errored: number}};
      };
    };

    await buildScriptcParse({caseFilter: 'OBJECTS.simple'});
    const res = runScriptcParse({noTiming: true, caseFilter: 'OBJECTS.simple'});
    expect(res.summary.fail).toBe(0);
    expect(res.summary.errored).toBe(0);
    expect(res.cases).toHaveLength(1);
    expect(res.cases[0]?.key).toBe('OBJECTS.simple');
    expect(res.cases[0]?.parse.status).toBe('ok');
  }, 120_000);
});

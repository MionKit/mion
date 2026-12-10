import {describe, it, expect} from 'vitest';
import {spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

function makeSyntheticParseResult(
  competitor: string,
  slug: string,
  cases: {key: string; group: string; name: string; status: string; valid: number; invalid: number}[]
) {
  const ok = cases.filter((entry) => entry.status === 'ok').length;
  const fail = cases.filter((entry) => entry.status === 'fail').length;
  const errored = cases.filter((entry) => entry.status === 'errored').length;
  const notSupported = cases.filter((entry) => entry.status === 'not-supported').length;
  return {
    competitor,
    slug,
    generatedAt: '2026-12-08T00:00:00.000Z',
    runtime: 'node',
    env: {node: 'v26.0.0', timeMs: 50, noTiming: false},
    cases: cases.map((entry) => ({
      key: entry.key,
      group: entry.group,
      name: entry.name,
      parse: {status: entry.status, validOpsSec: entry.valid, invalidOpsSec: entry.invalid, mixedOpsSec: 0, detail: null},
    })),
    summary: {total: cases.length, parse: {ok, fail, errored, notSupported}, fail, errored},
  };
}

describe('parse benchmark contracts', () => {
  it('registers parse columns in BENCH_COLUMNS and validates them', async () => {
    const {BENCH_COLUMNS, PARSE_COLUMNS, columnProblems} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/columns.mjs')
    )) as {
      BENCH_COLUMNS: Record<string, string[]>;
      PARSE_COLUMNS: string[];
      columnProblems: (bench: string, cols: string[], opts?: {requireAll?: boolean}) => string[];
    };

    expect(BENCH_COLUMNS.parse).toEqual(PARSE_COLUMNS);
    expect(PARSE_COLUMNS).toContain('mion (parse · clone)');
    expect(PARSE_COLUMNS).toContain('mion (parse · mutate)');
    expect(PARSE_COLUMNS).toContain('mion (restore + validate · clone)');
    expect(PARSE_COLUMNS).toContain('mion (restore + validate · mutate)');
    expect(PARSE_COLUMNS).toEqual(expect.arrayContaining(['typia', 'typebox', 'ajv', 'zod']));
    expect(columnProblems('parse', PARSE_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('parse', ['mion (parse · clone)', 'unknown-lib'])).toEqual([
      expect.stringContaining("unknown column 'unknown-lib'"),
    ]);
  });

  it('resolves every shared/parse-cases group to a real source file on disk', async () => {
    const {sourceFileIn} = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/sources.mjs'))) as {
      sourceFileIn: (dir: string, group: string) => string;
    };
    const dir = path.join(REPO_ROOT, 'container/benchmarks/shared/parse-cases');
    for (const group of ['REALWORLD', 'OBJECTS', 'UNIONS', 'WIRE_TYPES', 'FORMATS']) {
      const file = sourceFileIn(dir, group);
      expect(existsSync(path.join(dir, file)), `${group} -> ${file}`).toBe(true);
    }
  });

  it('builds parse website bench-data, passes aggregate --parse, and renders via benchAggregate', async () => {
    const {buildParseBench} = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs'))) as {
      buildParseBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
    };
    const {aggregateRows} = (await import(
      path.join(REPO_ROOT, 'container/website/site-layers/shared/app/utils/benchAggregate.js')
    )) as {
      aggregateRows: (
        sections: unknown[],
        competitors: string[],
        metricKey: string,
        lowerBetter?: boolean
      ) => {key: string; values: Record<string, {valid?: number}>}[];
    };

    const tmp = mkdtempSync(path.join(tmpdir(), 'parse-bench-docs-'));
    try {
      const resultsRoot = path.join(tmp, 'results');
      const parseDir = path.join(resultsRoot, 'parse');
      const outRoot = path.join(tmp, 'out');
      mkdirSync(parseDir, {recursive: true});

      writeFileSync(
        path.join(parseDir, 'mion-parse-clone.json'),
        JSON.stringify(
          makeSyntheticParseResult('mion (parse · clone)', 'mion-parse-clone', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 2_500_000, invalid: 4_000_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 1_800_000, invalid: 3_500_000},
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'mion-parse-mutate.json'),
        JSON.stringify(
          makeSyntheticParseResult('mion (parse · mutate)', 'mion-parse-mutate', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 3_200_000, invalid: 4_200_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 2_100_000, invalid: 3_600_000},
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'zod.json'),
        JSON.stringify(
          makeSyntheticParseResult('zod', 'zod', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 400_000, invalid: 200_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 300_000, invalid: 150_000},
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'typia.json'),
        JSON.stringify(
          makeSyntheticParseResult('typia', 'typia', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 2_000_000, invalid: 1_500_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'not-supported', valid: 0, invalid: 0},
          ])
        )
      );

      const aggOk = spawnSync('node', [path.join(REPO_ROOT, 'container/benchmarks/aggregate.mjs'), '--parse'], {
        env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: resultsRoot},
        encoding: 'utf8',
      });
      expect(aggOk.status, aggOk.stderr || aggOk.stdout).toBe(0);
      expect(aggOk.stdout).toContain('PARSE · valid input');
      expect(aggOk.stdout).toContain('PARSE · invalid input fail-fast');

      const count = buildParseBench({
        resultsDir: parseDir,
        outRoot,
        env: {
          generatedAt: '2026-12-08T00:00:00.000Z',
          os: 'linux',
          cpu: 'Test CPU',
          cores: 4,
          node: 'v26.0.0',
          versions: {mion: '0.12.0', zod: '4.6.6', typia: '14.0.6'},
        },
      });
      expect(count).toBe(2);

      const index = JSON.parse(readFileSync(path.join(outRoot, 'parse', 'index.json'), 'utf8'));
      expect(index.bench).toBe('parse');
      expect(index.showInvalid).toBe(true);
      expect(index.metrics.map((metric: {key: string}) => metric.key)).toEqual(['parse', 'parseInvalid']);
      expect(index.competitors).toEqual(['mion (parse · clone)', 'mion (parse · mutate)', 'typia', 'zod']);
      expect(index.versions).toEqual({
        'mion (parse · clone)': '0.12.0',
        'mion (parse · mutate)': '0.12.0',
        typia: '14.0.6',
        zod: '4.6.6',
      });
      expect(index.sections.map((section: {key: string; source: string}) => [section.key, section.source])).toEqual([
        ['REALWORLD', 'container/benchmarks/shared/parse-cases/Realworld.ts'],
        ['WIRE_TYPES', 'container/benchmarks/shared/parse-cases/WireTypes.ts'],
      ]);

      const userCase = index.sections[0].cases[0];
      expect(userCase.results['mion (parse · clone)']).toEqual({
        parse: {valid: 2_500_000, status: 'ok'},
        parseInvalid: {valid: 4_000_000, status: 'ok'},
      });

      const validRows = aggregateRows(index.sections, index.competitors, 'parse', false);
      const invalidRows = aggregateRows(index.sections, index.competitors, 'parseInvalid', false);
      expect(validRows.find((row) => row.key === '__overall__')?.values['mion (parse · clone)']?.valid).toBeGreaterThan(0);
      expect(invalidRows.find((row) => row.key === '__overall__')?.values['mion (parse · clone)']?.valid).toBeGreaterThan(0);

      const detail = JSON.parse(readFileSync(path.join(outRoot, 'parse', 'REALWORLD.user.json'), 'utf8'));
      expect(detail.competitors.length).toBeGreaterThanOrEqual(4);

      writeFileSync(
        path.join(parseDir, 'zod.json'),
        JSON.stringify(
          makeSyntheticParseResult('zod', 'zod', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'fail', valid: 0, invalid: 0},
          ])
        )
      );
      const aggFail = spawnSync('node', [path.join(REPO_ROOT, 'container/benchmarks/aggregate.mjs'), '--parse'], {
        env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: resultsRoot},
        encoding: 'utf8',
      });
      expect(aggFail.status).toBe(1);
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('exercises runParseCompetitor for valid, invalid, mutating, errored, and not-supported cases', async () => {
    const {runParseCompetitor} = (await import(path.join(REPO_ROOT, 'container/benchmarks/shared/harness/parseRunner.ts'))) as {
      runParseCompetitor: (mod: {name: string; slug: string; cases: Record<string, unknown>}) => {
        cases: {key: string; parse: {status: string; detail: string | null}}[];
        summary: {total: number; parse: {ok: number; fail: number; errored: number; notSupported: number}};
      };
    };
    const {NOT_SUPPORTED} = (await import(path.join(REPO_ROOT, 'container/benchmarks/shared/harness/parseTypes.ts'))) as {
      NOT_SUPPORTED: string;
    };

    const prevNoTiming = process.env.MION_VALIDATION_BENCH_NO_TIMING;
    const prevCase = process.env.MION_VALIDATION_BENCH_CASE;
    process.env.MION_VALIDATION_BENCH_NO_TIMING = '1';
    process.env.MION_VALIDATION_BENCH_CASE = 'OBJECTS.';
    try {
      const result = runParseCompetitor({
        name: 'synthetic',
        slug: 'synthetic',
        cases: {
          'OBJECTS.simple': {
            // Verifies cloneWire isolates samples when a parser mutates input in place.
            build: () => (value: unknown) => {
              if (!value || typeof value !== 'object') throw new Error('not object');
              const obj = value as Record<string, unknown>;
              if (typeof obj.id !== 'number' || typeof obj.name !== 'string' || typeof obj.active !== 'boolean') {
                throw new Error('invalid');
              }
              obj.mutatedFlag = true;
              return obj;
            },
            mutates: true,
          },
          'OBJECTS.extra_keys': () => (value: unknown) => {
            if (!value || typeof value !== 'object') throw new Error('not object');
            const obj = value as Record<string, unknown>;
            if (typeof obj.id !== 'number' || typeof obj.name !== 'string' || typeof obj.active !== 'boolean') {
              throw new Error('invalid');
            }
            // Replaces a primitive with a Date (same JSON.stringify shape if ISO string) to guard wireEqual.
            obj.name = new Date('2026-07-01T12:00:00.000Z');
            return obj;
          },
          'OBJECTS.nested': () => {
            throw new Error('builder boom');
          },
          'OBJECTS.optional_fields': () => (value: unknown) => value, // accepts invalid -> fail
          'OBJECTS.record_numbers': NOT_SUPPORTED,
        },
      });
      const byKey = new Map(result.cases.map((entry) => [entry.key, entry.parse]));
      expect(byKey.get('OBJECTS.simple')?.status).toBe('ok');
      expect(byKey.get('OBJECTS.extra_keys')?.status).toBe('fail');
      expect(byKey.get('OBJECTS.extra_keys')?.detail).toContain('valid[0] mutated input despite mutates: false');
      expect(byKey.get('OBJECTS.nested')?.status).toBe('errored');
      expect(byKey.get('OBJECTS.optional_fields')?.status).toBe('fail');
      expect(byKey.get('OBJECTS.record_numbers')?.status).toBe('not-supported');
      expect(result.summary.parse).toEqual({ok: 1, fail: 2, errored: 1, notSupported: 1});

      const invalidMutResult = runParseCompetitor({
        name: 'invalid-mut',
        slug: 'invalid-mut',
        cases: {
          'OBJECTS.record_numbers': () => (value: unknown) => {
            if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('not object');
            const obj = value as Record<string, unknown>;
            for (const v of Object.values(obj)) {
              if (typeof v !== 'number') {
                obj.mutatedBeforeThrow = undefined;
                throw new Error('invalid value');
              }
            }
            return {...obj};
          },
        },
      });
      const invRec = invalidMutResult.cases.find((entry) => entry.key === 'OBJECTS.record_numbers')?.parse;
      expect(invRec?.status).toBe('fail');
      expect(invRec?.detail).toContain('invalid[');
      expect(invRec?.detail).toContain('mutated input despite mutates: false');
    } finally {
      if (prevNoTiming === undefined) delete process.env.MION_VALIDATION_BENCH_NO_TIMING;
      else process.env.MION_VALIDATION_BENCH_NO_TIMING = prevNoTiming;
      if (prevCase === undefined) delete process.env.MION_VALIDATION_BENCH_CASE;
      else process.env.MION_VALIDATION_BENCH_CASE = prevCase;
    }
  });

  it('times both mutating and non-mutating parsers through the unified pool loop with fresh pools', async () => {
    const {runParseCompetitor} = (await import(path.join(REPO_ROOT, 'container/benchmarks/shared/harness/parseRunner.ts'))) as {
      runParseCompetitor: (mod: {name: string; slug: string; cases: Record<string, unknown>}) => {
        cases: {key: string; parse: {status: string; validOpsSec: number; invalidOpsSec: number}}[];
      };
    };

    const prevNoTiming = process.env.MION_VALIDATION_BENCH_NO_TIMING;
    const prevTimeMs = process.env.MION_VALIDATION_BENCH_TIME_MS;
    const prevCase = process.env.MION_VALIDATION_BENCH_CASE;
    delete process.env.MION_VALIDATION_BENCH_NO_TIMING;
    process.env.MION_VALIDATION_BENCH_TIME_MS = '5';
    process.env.MION_VALIDATION_BENCH_CASE = 'OBJECTS.simple';
    try {
      const parseClone = (value: unknown) => {
        if (!value || typeof value !== 'object') throw new Error('not object');
        const obj = value as Record<string, unknown>;
        if (typeof obj.id !== 'number' || typeof obj.name !== 'string' || typeof obj.active !== 'boolean') {
          throw new Error('invalid');
        }
        return {id: obj.id, name: obj.name, active: obj.active};
      };
      let sawAlreadyMutated = false;
      const parseMutate = (value: unknown) => {
        if (!value || typeof value !== 'object') throw new Error('not object');
        const obj = value as Record<string, unknown>;
        if (obj.__seen === true) sawAlreadyMutated = true;
        obj.__seen = true;
        if (typeof obj.id !== 'number' || typeof obj.name !== 'string' || typeof obj.active !== 'boolean') {
          throw new Error('invalid');
        }
        return obj;
      };
      const cloneResult = runParseCompetitor({name: 'c', slug: 'c', cases: {'OBJECTS.simple': () => parseClone}});
      const mutateResult = runParseCompetitor({
        name: 'm',
        slug: 'm',
        cases: {'OBJECTS.simple': {build: () => parseMutate, mutates: true}},
      });
      expect(cloneResult.cases[0]?.parse.status).toBe('ok');
      expect(cloneResult.cases[0]?.parse.validOpsSec).toBeGreaterThan(0);
      expect(cloneResult.cases[0]?.parse.invalidOpsSec).toBeGreaterThan(0);
      expect(mutateResult.cases[0]?.parse.status).toBe('ok');
      expect(mutateResult.cases[0]?.parse.validOpsSec).toBeGreaterThan(0);
      expect(mutateResult.cases[0]?.parse.invalidOpsSec).toBeGreaterThan(0);
      expect(sawAlreadyMutated).toBe(false);
    } finally {
      if (prevNoTiming === undefined) delete process.env.MION_VALIDATION_BENCH_NO_TIMING;
      else process.env.MION_VALIDATION_BENCH_NO_TIMING = prevNoTiming;
      if (prevTimeMs === undefined) delete process.env.MION_VALIDATION_BENCH_TIME_MS;
      else process.env.MION_VALIDATION_BENCH_TIME_MS = prevTimeMs;
      if (prevCase === undefined) delete process.env.MION_VALIDATION_BENCH_CASE;
      else process.env.MION_VALIDATION_BENCH_CASE = prevCase;
    }
  });

  it('registers the parse subcommand in devx-registry', async () => {
    const {needsEngine, lookup} = (await import(path.join(REPO_ROOT, 'scripts/lib/devx-registry.mjs'))) as {
      needsEngine: (area: string, args: string[]) => boolean;
      lookup: (area: string, name: string) => unknown;
    };
    expect(lookup('bench', 'parse')).toBeDefined();
    expect(needsEngine('bench', ['parse', '--quick'])).toBe(true);
  });
});

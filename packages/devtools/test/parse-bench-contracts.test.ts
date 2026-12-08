// Contract tests for the parse benchmark suite: column order, GitHub case source
// resolution, gen-docs buildParseBench output shape (valid + invalid metrics, versions,
// hover detail JSON), and CLI subcommand wiring.
import {describe, it, expect} from 'vitest';
import {existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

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

  it('builds parse website bench-data with valid + invalid metrics, versions, sources, and hover detail', async () => {
    const {buildParseBench} = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs'))) as {
      buildParseBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
    };

    const tmp = mkdtempSync(path.join(tmpdir(), 'parse-bench-docs-'));
    try {
      const resultsDir = path.join(tmp, 'results');
      const outRoot = path.join(tmp, 'out');
      mkdtempSync(path.join(tmp, 'scratch-'));
      // Write synthetic parse results for two Mion variants + zod + typia (with a not-supported wire case).
      const mkResult = (
        competitor: string,
        slug: string,
        cases: {key: string; group: string; name: string; status: string; valid: number; invalid: number}[]
      ) => ({
        competitor,
        slug,
        generatedAt: '2026-12-08T00:00:00.000Z',
        runtime: 'node',
        env: {node: 'v26.0.0', timeMs: 50, noTiming: false},
        cases: cases.map((c) => ({
          key: c.key,
          group: c.group,
          name: c.name,
          parse: {status: c.status, validOpsSec: c.valid, invalidOpsSec: c.invalid, mixedOpsSec: 0, detail: null},
        })),
        summary: {total: cases.length, parse: {ok: cases.length, fail: 0, errored: 0, notSupported: 0}, fail: 0, errored: 0},
      });

      const {mkdirSync} = await import('node:fs');
      mkdirSync(resultsDir, {recursive: true});
      writeFileSync(
        path.join(resultsDir, 'mion-parse-clone.json'),
        JSON.stringify(
          mkResult('mion (parse · clone)', 'mion-parse-clone', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 2_500_000, invalid: 4_000_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 1_800_000, invalid: 3_500_000},
          ])
        )
      );
      writeFileSync(
        path.join(resultsDir, 'mion-parse-mutate.json'),
        JSON.stringify(
          mkResult('mion (parse · mutate)', 'mion-parse-mutate', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 3_200_000, invalid: 4_200_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 2_100_000, invalid: 3_600_000},
          ])
        )
      );
      writeFileSync(
        path.join(resultsDir, 'zod.json'),
        JSON.stringify(
          mkResult('zod', 'zod', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 400_000, invalid: 200_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'ok', valid: 300_000, invalid: 150_000},
          ])
        )
      );
      writeFileSync(
        path.join(resultsDir, 'typia.json'),
        JSON.stringify(
          mkResult('typia', 'typia', [
            {key: 'REALWORLD.user', group: 'REALWORLD', name: 'user', status: 'ok', valid: 2_000_000, invalid: 1_500_000},
            {key: 'WIRE_TYPES.date', group: 'WIRE_TYPES', name: 'date', status: 'not-supported', valid: 0, invalid: 0},
          ])
        )
      );

      const count = buildParseBench({
        resultsDir,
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
      expect(index.metrics.map((m: {key: string}) => m.key)).toEqual(['parse', 'parseInvalid']);
      expect(index.competitors).toEqual(['mion (parse · clone)', 'mion (parse · mutate)', 'typia', 'zod']);
      expect(index.versions).toEqual({
        'mion (parse · clone)': '0.12.0',
        'mion (parse · mutate)': '0.12.0',
        typia: '14.0.6',
        zod: '4.6.6',
      });
      expect(index.sections.map((s: {key: string; source: string}) => [s.key, s.source])).toEqual([
        ['REALWORLD', 'container/benchmarks/shared/parse-cases/Realworld.ts'],
        ['WIRE_TYPES', 'container/benchmarks/shared/parse-cases/WireTypes.ts'],
      ]);

      const userCase = index.sections[0].cases[0];
      expect(userCase.results['mion (parse · clone)']).toEqual({
        parse: {valid: 2_500_000, status: 'ok'},
        parseInvalid: {valid: 4_000_000, status: 'ok'},
      });

      const detail = JSON.parse(readFileSync(path.join(outRoot, 'parse', 'REALWORLD.user.json'), 'utf8'));
      expect(detail.competitors.length).toBeGreaterThanOrEqual(4);
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('wires the parse subcommand in miondevx.mjs and bench.mjs', () => {
    const cli = readFileSync(path.join(REPO_ROOT, 'scripts/miondevx.mjs'), 'utf8');
    const bench = readFileSync(path.join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'), 'utf8');
    expect(cli).toMatch(/BENCH_SUB\s*=\s*new Set\([^)]*'parse'/);
    expect(bench).toContain("case 'parse':");
    expect(bench).toContain('cmdParse(cfg)');
    expect(bench).toContain('aggregate-parse.mjs');
  });
});

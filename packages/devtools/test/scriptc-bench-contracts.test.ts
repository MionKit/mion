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
    generatedAt: '2026-12-10T00:00:00.000Z',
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
    generatedAt: '2026-12-10T00:00:00.000Z',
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
  it('registers typed-validation, parse, and serialization columns without scriptc in unknown-input validation', async () => {
    const {
      BENCH_COLUMNS,
      BENCH_TARGETS,
      PARSE_COLUMNS,
      SCRIPTC_COLUMNS,
      TYPED_VALIDATION_COLUMNS,
      VALIDATION_COLUMNS,
      columnProblems,
    } = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/columns.mjs'))) as {
      BENCH_COLUMNS: Record<string, string[]>;
      BENCH_TARGETS: string[];
      PARSE_COLUMNS: string[];
      SCRIPTC_COLUMNS: string[];
      TYPED_VALIDATION_COLUMNS: string[];
      VALIDATION_COLUMNS: string[];
      columnProblems: (bench: string, cols: string[], opts?: {requireAll?: boolean}) => string[];
    };
    const {LANES} = (await import(path.join(REPO_ROOT, 'scripts/ci/lanes.mjs'))) as {
      LANES: {bench: {items: Record<string, unknown>}};
    };

    expect(BENCH_TARGETS).toContain('mion-scriptc');
    expect(VALIDATION_COLUMNS).not.toContain('mion (scriptc)');
    expect(BENCH_COLUMNS.scriptc).toBeUndefined();
    expect(TYPED_VALIDATION_COLUMNS).toEqual([
      'mion (scriptc, typedInput)',
      'mion (scriptc, unknown)',
      'mion (node, typedInput)',
      'mion (node, unknown)',
    ]);
    expect(BENCH_COLUMNS['typed-validation']).toEqual(TYPED_VALIDATION_COLUMNS);
    expect(PARSE_COLUMNS[0]).toBe('mion (scriptc · parse · clone)');
    expect(PARSE_COLUMNS).not.toContain('mion (scriptc · parse · mutate)');
    expect(BENCH_COLUMNS.serialization[0]).toBe('scriptc (clone)');
    expect(BENCH_COLUMNS['scriptc-parse']).toEqual(SCRIPTC_COLUMNS);
    expect(BENCH_COLUMNS['scriptc-serialization']).toEqual(SCRIPTC_COLUMNS);
    expect(columnProblems('typed-validation', TYPED_VALIDATION_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('scriptc-parse', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('scriptc-serialization', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(LANES.bench.items['mion-scriptc']).toBeDefined();
  });

  it('builds typed-validation, parse, serialization merge, and scriptc summary datasets', async () => {
    const {buildTypedValidationBench, buildParseBench, mergeScriptcSerialization, buildScriptcBench} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs')
    )) as {
      buildTypedValidationBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
      buildParseBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
      mergeScriptcSerialization: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => boolean;
      buildScriptcBench: (opts: {
        parseResultsDir: string;
        serializationResultsDir: string;
        outRoot: string;
        env?: Record<string, unknown>;
      }) => number;
    };

    const tmp = mkdtempSync(path.join(tmpdir(), 'scriptc-bench-docs-'));
    try {
      const resultsRoot = path.join(tmp, 'results');
      const typedValDir = path.join(resultsRoot, 'typed-validation');
      const parseDir = path.join(resultsRoot, 'parse');
      const serResultsDir = path.join(resultsRoot, 'serialization');
      const outRoot = path.join(tmp, 'out');
      const serOutDir = path.join(outRoot, 'serialization');
      mkdirSync(typedValDir, {recursive: true});
      mkdirSync(parseDir, {recursive: true});
      mkdirSync(serResultsDir, {recursive: true});
      mkdirSync(serOutDir, {recursive: true});

      const tvCases = [
        {
          key: 'TYPED_VALIDATION.user_profile',
          suite: 'typed-validation',
          group: 'TYPED_VALIDATION',
          name: 'user_profile',
          status: 'ok',
          valid: 8_000_000,
          invalid: 6_000_000,
        },
      ];
      writeFileSync(
        path.join(typedValDir, 'mion-scriptc-typed-input.json'),
        JSON.stringify(makeValidationResult('mion (scriptc, typedInput)', tvCases))
      );
      writeFileSync(
        path.join(typedValDir, 'mion-scriptc-unknown.json'),
        JSON.stringify(makeValidationResult('mion (scriptc, unknown)', [{...tvCases[0], valid: 900_000, invalid: 1_400_000}]))
      );
      writeFileSync(
        path.join(typedValDir, 'mion-node-typed-input.json'),
        JSON.stringify(makeValidationResult('mion (node, typedInput)', [{...tvCases[0], valid: 7_000_000, invalid: 6_500_000}]))
      );
      writeFileSync(
        path.join(typedValDir, 'mion-node-unknown.json'),
        JSON.stringify(makeValidationResult('mion (node, unknown)', [{...tvCases[0], valid: 7_100_000, invalid: 6_600_000}]))
      );

      writeFileSync(
        path.join(parseDir, 'mion-scriptc-parse-clone.json'),
        JSON.stringify(
          makeParseResult('mion (scriptc · parse · clone)', 'mion-scriptc-parse-clone', [
            {key: 'OBJECTS.simple', group: 'OBJECTS', name: 'simple', status: 'ok', valid: 8_000_000, invalid: 10_000_000},
          ])
        )
      );
      writeFileSync(
        path.join(parseDir, 'mion-parse-clone.json'),
        JSON.stringify(
          makeParseResult('mion (parse · clone)', 'mion-parse-clone', [
            {key: 'OBJECTS.simple', group: 'OBJECTS', name: 'simple', status: 'ok', valid: 2_000_000, invalid: 3_000_000},
          ])
        )
      );

      writeFileSync(
        path.join(serResultsDir, 'mion-scriptc-clone.json'),
        JSON.stringify({
          competitor: 'scriptc (clone)',
          slug: 'mion-scriptc-clone',
          generatedAt: '2026-12-10T00:00:00.000Z',
          runtime: 'scriptc',
          env: {node: 'scriptc 0.5.1', timeMs: 50, noTiming: false},
          cases: [
            {
              key: 'REALWORLD.user',
              group: 'REALWORLD',
              name: 'user',
              serialization: {status: 'ok', encOpsSec: 4_000_000, decOpsSec: 3_500_000, bytes: 120, detail: null},
            },
          ],
          summary: {total: 1, serialization: {ok: 1, fail: 0, errored: 0, notSupported: 0}, fail: 0, errored: 0},
        })
      );
      writeFileSync(
        path.join(serOutDir, 'index.json'),
        JSON.stringify({
          bench: 'serialization',
          label: 'JSON Round Trip',
          competitors: ['clone', 'mutate', 'compact', 'native JSON'],
          bandwidthsMbps: [10, 100],
          defaultBandwidthMbps: 100,
          metrics: [
            {key: 'encdec', label: 'Encode / Decode'},
            {key: 'payload', label: 'Payload size'},
          ],
          sections: [
            {
              key: 'REALWORLD',
              label: 'Realworld',
              source: 'Realworld.ts',
              cases: [
                {
                  key: 'REALWORLD.user',
                  title: 'user',
                  jsonSafe: true,
                  results: {
                    clone: {encdec: {valid: 1_000_000, invalid: 900_000, status: 'ok'}, payload: {valid: 120, status: 'ok'}},
                  },
                },
              ],
            },
          ],
        })
      );
      writeFileSync(
        path.join(serOutDir, 'REALWORLD.user.json'),
        JSON.stringify({competitors: [{name: 'clone', source: 'type User = {}'}]})
      );

      const aggParse = spawnSync('node', [path.join(REPO_ROOT, 'container/benchmarks/aggregate.mjs'), '--parse'], {
        env: {...process.env, MION_VALIDATION_BENCH_RESULTS_DIR: resultsRoot},
        encoding: 'utf8',
      });
      expect(aggParse.status, aggParse.stderr || aggParse.stdout).toBe(0);
      expect(aggParse.stdout).toContain('scriptc:p-cln');

      const env = {
        generatedAt: '2026-12-10T00:00:00.000Z',
        os: 'linux',
        cpu: 'Test CPU',
        cores: 8,
        node: 'v26.0.0',
        versions: {mion: '0.20.0'},
      };
      expect(buildTypedValidationBench({resultsDir: typedValDir, outRoot, env})).toBe(1);
      expect(buildParseBench({resultsDir: parseDir, outRoot, env})).toBe(1);
      expect(mergeScriptcSerialization({resultsDir: serResultsDir, outRoot, env})).toBe(true);
      expect(buildScriptcBench({parseResultsDir: parseDir, serializationResultsDir: serResultsDir, outRoot, env})).toBe(2);

      const tvIndex = JSON.parse(readFileSync(path.join(outRoot, 'typed-validation', 'index.json'), 'utf8'));
      expect(tvIndex.competitors).toEqual([
        'mion (scriptc, typedInput)',
        'mion (scriptc, unknown)',
        'mion (node, typedInput)',
        'mion (node, unknown)',
      ]);
      expect(tvIndex.metrics.map((metric: {key: string}) => metric.key)).toEqual(['validate', 'validationErrors']);
      expect(tvIndex.sections[0].cases[0].results['mion (scriptc, typedInput)'].validate.valid).toBe(8_000_000);

      const parseIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc-parse', 'index.json'), 'utf8'));
      expect(parseIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(parseIndex.sections[0].cases[0].results['mion (scriptc)'].parse.valid).toBe(8_000_000);

      const serIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc-serialization', 'index.json'), 'utf8'));
      expect(serIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(serIndex.sections[0].cases[0].results['mion (scriptc)'].encdec.valid).toBe(4_000_000);
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('reads serialization groups and strips skipped cases', async () => {
    const {readSerializationGroups, stripSkippedCasesFromFile} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/scriptc-bench.mjs')
    )) as {
      readSerializationGroups: () => {group: string; file: string}[];
      stripSkippedCasesFromFile: (file: string, skippedNames: Set<string>) => void;
    };

    const serGroups = readSerializationGroups();
    expect(serGroups.length).toBeGreaterThanOrEqual(16);
    expect(serGroups[0]).toEqual({group: 'REALWORLD', file: 'Realworld.ts'});
    expect(serGroups[serGroups.length - 1]).toEqual({group: 'DATETIME', file: 'DateTime.ts'});

    const tmp = mkdtempSync(path.join(tmpdir(), 'scriptc-strip-'));
    try {
      const file = path.join(tmp, 'sample.ts');
      writeFileSync(
        file,
        `export const GROUP = {\n  url: { getSamples: () => ({ valid: [{ url: 'https://a.test' }], invalid: [1, 'bad'] }) },\n  keep: { getSamples: () => ({ valid: [{ url: 'https://b.test' }], invalid: [null, 42] }) },\n} as const;\n`
      );
      stripSkippedCasesFromFile(file, new Set(['url']));
      const out = readFileSync(file, 'utf8');
      expect(out).not.toContain('https://a.test');
      expect(out).toContain("valid: [{ url: 'https://b.test' }]");
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('compiles and runs filtered typed-validation, parse, and serialization smoke cases end to end', async () => {
    const {
      buildTypedValidation,
      runTypedValidation,
      buildScriptcParse,
      runScriptcParse,
      buildScriptcSerialization,
      runScriptcSerialization,
    } = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/scriptc-bench.mjs'))) as {
      buildTypedValidation: (caseFilter?: string) => Promise<unknown>;
      runTypedValidation: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        results: {competitor: string; cases: {key: string; validate: {status: string}; validationErrors: {status: string}}[]}[];
        errored: number;
      };
      buildScriptcParse: (caseFilter?: string) => Promise<unknown>;
      runScriptcParse: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; parse: {status: string; detail: string | null}}[];
        summary: {fail: number; errored: number};
      };
      buildScriptcSerialization: (caseFilter?: string) => Promise<unknown>;
      runScriptcSerialization: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; serialization: {status: string; bytes: number; detail: string | null}}[];
        summary: {fail: number; errored: number};
      };
    };

    await buildTypedValidation('user_profile');
    const tvRes = runTypedValidation({noTiming: true, caseFilter: 'user_profile'});
    expect(tvRes.errored).toBe(0);
    expect(tvRes.results).toHaveLength(4);
    for (const r of tvRes.results) {
      expect(r.cases).toHaveLength(1);
      expect(r.cases[0]?.key).toBe('TYPED_VALIDATION.user_profile');
      expect(r.cases[0]?.validate.status).toBe('ok');
      expect(r.cases[0]?.validationErrors.status).toBe('ok');
    }

    await buildScriptcParse('OBJECTS.simple');
    const parseRes = runScriptcParse({noTiming: true, caseFilter: 'OBJECTS.simple'});
    expect(parseRes.summary.fail).toBe(0);
    expect(parseRes.summary.errored).toBe(0);
    expect(parseRes.cases).toHaveLength(1);
    expect(parseRes.cases[0]?.parse.status).toBe('ok');

    await buildScriptcSerialization('REALWORLD.user');
    const serRes = runScriptcSerialization({noTiming: true, caseFilter: 'REALWORLD.user'});
    expect(serRes.summary.fail).toBe(0);
    expect(serRes.summary.errored).toBe(0);
    expect(serRes.cases).toHaveLength(1);
    expect(serRes.cases[0]?.serialization.status).toBe('ok');
    expect(serRes.cases[0]?.serialization.bytes).toBeGreaterThan(0);
  }, 120_000);
});

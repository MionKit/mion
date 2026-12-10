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
    expect(BENCH_COLUMNS.serialization[0]).toBe('scriptc (clone)');
    expect(BENCH_COLUMNS.scriptc).toEqual(SCRIPTC_COLUMNS);
    expect(BENCH_COLUMNS['scriptc-parse']).toEqual(SCRIPTC_COLUMNS);
    expect(BENCH_COLUMNS['scriptc-serialization']).toEqual(SCRIPTC_COLUMNS);
    expect(columnProblems('scriptc', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('scriptc-parse', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(columnProblems('scriptc-serialization', SCRIPTC_COLUMNS, {requireAll: true})).toEqual([]);
    expect(LANES.bench.items['mion-scriptc']).toBeDefined();
  });

  it('builds validation, parse, serialization merge, and scriptc summary datasets, passes aggregate, and excludes mion (scriptc) from drift', async () => {
    const {buildValidationBench, buildParseBench, mergeScriptcSerialization, buildScriptcBench} = (await import(
      path.join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs')
    )) as {
      buildValidationBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
      buildParseBench: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => number;
      mergeScriptcSerialization: (opts: {resultsDir: string; outRoot: string; env?: Record<string, unknown>}) => boolean;
      buildScriptcBench: (opts: {
        resultsDir: string;
        parseResultsDir: string;
        serializationResultsDir: string;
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
      const serResultsDir = path.join(resultsRoot, 'serialization');
      const outRoot = path.join(tmp, 'out');
      const serOutDir = path.join(outRoot, 'serialization');
      mkdirSync(parseDir, {recursive: true});
      mkdirSync(serResultsDir, {recursive: true});
      mkdirSync(serOutDir, {recursive: true});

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
      writeFileSync(
        path.join(serOutDir, 'index.json'),
        JSON.stringify({
          bench: 'serialization',
          label: 'Serialization',
          showStrategy: false,
          competitors: ['clone', 'mutate', 'compact', 'native JSON'],
          columnNotes: {clone: {text: 'Default.', detail: 'encode cloneEncoder · decode cloneDecoder'}},
          bandwidthsMbps: [10, 100, 1000],
          defaultBandwidthMbps: 100,
          metrics: [
            {key: 'roundtrip', label: 'Round-trip throughput', unit: 'ops', derived: 'roundtrip'},
            {key: 'encdec', label: 'Encode / Decode throughput', unit: 'ops'},
            {key: 'payload', label: 'Payload size', unit: 'bytes', lowerBetter: true},
          ],
          sections: [
            {
              key: 'REALWORLD',
              label: 'Realworld',
              source: 'packages/run-types/test/suites/serialization/Realworld.ts',
              cases: [
                {
                  key: 'REALWORLD.user',
                  title: 'User',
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
        JSON.stringify({competitors: [{name: 'clone', source: 'createJsonEncoderFn<User>()'}]})
      );
      writeFileSync(
        path.join(serResultsDir, 'mion-scriptc-clone.json'),
        JSON.stringify({
          competitor: 'scriptc (clone)',
          slug: 'mion-scriptc-clone',
          generatedAt: '2026-12-09T00:00:00.000Z',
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

      const env = {
        generatedAt: '2026-12-09T00:00:00.000Z',
        os: 'linux',
        cpu: 'Test CPU',
        cores: 8,
        node: 'v26.0.0',
        versions: {mion: '0.12.0'},
      };
      expect(buildValidationBench({resultsDir: resultsRoot, outRoot, env})).toBe(2);
      expect(buildParseBench({resultsDir: parseDir, outRoot, env})).toBe(1);
      expect(mergeScriptcSerialization({resultsDir: serResultsDir, outRoot, env})).toBe(true);
      expect(mergeScriptcSerialization({resultsDir: serResultsDir, outRoot, env})).toBe(true);
      expect(mergeScriptcSerialization({resultsDir: serResultsDir, outRoot: path.join(tmp, 'empty-out'), env})).toBe(false);
      const nodeOnlyOut = path.join(tmp, 'node-only-out');
      mkdirSync(path.join(nodeOnlyOut, 'serialization'), {recursive: true});
      writeFileSync(
        path.join(nodeOnlyOut, 'serialization', 'index.json'),
        JSON.stringify({bench: 'serialization', competitors: ['clone', 'mutate', 'compact', 'native JSON'], sections: []})
      );
      expect(mergeScriptcSerialization({resultsDir: path.join(tmp, 'no-scriptc'), outRoot: nodeOnlyOut, env})).toBe(true);
      const nodeOnlyIndex = JSON.parse(readFileSync(path.join(nodeOnlyOut, 'serialization', 'index.json'), 'utf8'));
      expect(nodeOnlyIndex.meta.node).toBe('v26.0.0');
      expect(nodeOnlyIndex.competitors).toEqual(['clone', 'mutate', 'compact', 'native JSON']);
      expect(
        buildScriptcBench({
          resultsDir: resultsRoot,
          parseResultsDir: parseDir,
          serializationResultsDir: serResultsDir,
          outRoot,
          env,
        })
      ).toBe(4);

      const fullValIndex = JSON.parse(readFileSync(path.join(outRoot, 'validation', 'index.json'), 'utf8'));
      expect(fullValIndex.competitors).toEqual(['mion (scriptc)', 'mion']);
      expect(fullValIndex.versions['mion (scriptc)']).toBe('0.12.0');
      const fullValDetail = JSON.parse(readFileSync(path.join(outRoot, 'validation', 'ATOMIC.string.json'), 'utf8'));
      expect(fullValDetail.competitors.map((entry: {name: string}) => entry.name)).toEqual(['mion (scriptc)', 'mion']);

      const fullParseIndex = JSON.parse(readFileSync(path.join(outRoot, 'parse', 'index.json'), 'utf8'));
      expect(fullParseIndex.competitors).toEqual(['mion (scriptc · parse · clone)', 'mion (parse · clone)']);
      expect(fullParseIndex.versions['mion (scriptc · parse · clone)']).toBe('0.12.0');
      const fullParseDetail = JSON.parse(readFileSync(path.join(outRoot, 'parse', 'OBJECTS.simple.json'), 'utf8'));
      expect(fullParseDetail.competitors.map((entry: {name: string}) => entry.name)).toContain('mion (scriptc · parse · clone)');

      const mergedSerIndex = JSON.parse(readFileSync(path.join(outRoot, 'serialization', 'index.json'), 'utf8'));
      expect(mergedSerIndex.competitors).toEqual(['scriptc (clone)', 'clone', 'mutate', 'compact', 'native JSON']);
      expect(mergedSerIndex.sections[0].cases[0].results['scriptc (clone)'].encdec.valid).toBe(4_000_000);
      const mergedSerDetail = JSON.parse(readFileSync(path.join(outRoot, 'serialization', 'REALWORLD.user.json'), 'utf8'));
      expect(mergedSerDetail.competitors.map((entry: {name: string}) => entry.name)).toEqual(['scriptc (clone)', 'clone']);

      const valIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc', 'index.json'), 'utf8'));
      expect(valIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(valIndex.metrics.map((metric: {key: string}) => metric.key)).toEqual(['validate', 'validationErrors']);
      expect(valIndex.sections[0].cases[0].results['mion (scriptc)'].validate.valid).toBe(9_000_000);

      const parseIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc-parse', 'index.json'), 'utf8'));
      expect(parseIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(parseIndex.metrics.map((metric: {key: string}) => metric.key)).toEqual(['parse', 'parseInvalid']);
      expect(parseIndex.sections[0].cases[0].results['mion (scriptc)'].parse.valid).toBe(8_000_000);

      const serIndex = JSON.parse(readFileSync(path.join(outRoot, 'scriptc-serialization', 'index.json'), 'utf8'));
      expect(serIndex.competitors).toEqual(['mion (scriptc)', 'mion (node)']);
      expect(serIndex.sections[0].cases[0].results['mion (scriptc)'].encdec.valid).toBe(4_000_000);
      expect(serIndex.sections[0].cases[0].results['mion (node)'].encdec.valid).toBe(1_000_000);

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

  it('routes mion-scriptc as a single scriptc lane in runValidationRounds and accepts --only mion-scriptc', async () => {
    const bench = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'))) as {
      competitorList: () => string[];
      setOnlyCompetitors: (list: string) => void;
      runValidationRounds: (
        competitors: string[],
        opts: {
          runRound: (lane: {competitor: string; runtime: string}, round: number, timeMs: number) => boolean;
          withBun: boolean;
          resultsDir: (runtime: string) => string;
          env: Record<string, string>;
        }
      ) => string[];
    };

    bench.setOnlyCompetitors('mion-scriptc');
    expect(bench.competitorList()).toEqual(['mion-scriptc']);

    const seen: string[] = [];
    const tmp = mkdtempSync(path.join(tmpdir(), 'scriptc-rounds-'));
    try {
      const broken = bench.runValidationRounds(['mion', 'mion-scriptc'], {
        withBun: true,
        resultsDir: () => tmp,
        env: {
          MION_VALIDATION_BENCH_ROUNDS: '1',
          MION_VALIDATION_BENCH_TIME_MS: '10',
          MION_VALIDATION_BENCH_CASE: 'ATOMIC.string',
        },
        runRound: (lane) => {
          seen.push(`${lane.competitor}:${lane.runtime}`);
          return true;
        },
      });
      expect(broken).toEqual([]);
      expect(seen.sort()).toEqual(['mion-scriptc:scriptc', 'mion:bun', 'mion:node']);
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('keeps valid samples typed while wrapping invalid samples as unknown[], reads serialization groups, and strips skipped cases', async () => {
    const {normalizeValidationCaseFile, readSerializationGroups, scriptcValidationSkipReason, stripSkippedCasesFromFile} =
      (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/scriptc-bench.mjs'))) as {
        normalizeValidationCaseFile: (file: string) => void;
        readSerializationGroups: () => {group: string; file: string}[];
        scriptcValidationSkipReason: (key: string) => string | null;
        stripSkippedCasesFromFile: (file: string, skippedNames: Set<string>) => void;
      };

    const serGroups = readSerializationGroups();
    expect(serGroups.length).toBeGreaterThanOrEqual(16);
    expect(serGroups[0]).toEqual({group: 'REALWORLD', file: 'Realworld.ts'});
    expect(serGroups[serGroups.length - 1]).toEqual({group: 'DATETIME', file: 'DateTime.ts'});

    expect(scriptcValidationSkipReason('DATETIME.date')).toBeNull();
    expect(scriptcValidationSkipReason('DATETIME.date_minmax')).toBeNull();
    expect(scriptcValidationSkipReason('DATETIME.instant_min')).toContain('Temporal');
    expect(scriptcValidationSkipReason('CIRCULAR_REFS.linked_list_cycle')).toContain('Cyclic');
    expect(scriptcValidationSkipReason('ATOMIC.string')).toBeNull();

    const tmp = mkdtempSync(path.join(tmpdir(), 'scriptc-strip-'));
    try {
      const file = path.join(tmp, 'sample.ts');
      writeFileSync(
        file,
        `export const GROUP = {\n  url: { getSamples: () => ({ valid: [{ url: 'https://a.test' }], invalid: [1, 'bad'] }) },\n  keep: { getSamples: () => ({ valid: [{ url: 'https://b.test' }], invalid: [null, 42] }) },\n  never: { getSamples: () => ({ valid: [], invalid: [null, 42] }) },\n  shorthand: { getSamples: () => { const valid = [{ ok: true }]; const invalid = [1, 'x']; return { valid, invalid }; } },\n} as const;\n`
      );
      normalizeValidationCaseFile(file);
      const normalized = readFileSync(file, 'utf8');
      expect(normalized).not.toContain('valid: unknown[]');
      expect(normalized).toContain('invalid: __asUnknownArray([null, 42])');
      expect(normalized).toContain('valid: __asUnknownArray([])');
      expect(normalized).toContain('invalid: __asUnknownArray(invalid)');
      expect(normalized).toContain("valid: [{ url: 'https://b.test' }]");

      stripSkippedCasesFromFile(file, new Set(['url']));
      const out = readFileSync(file, 'utf8');
      expect(out).not.toContain('https://a.test');
      expect(out).toContain("valid: [{ url: 'https://b.test' }]");
    } finally {
      rmSync(tmp, {recursive: true, force: true});
    }
  });

  it('compiles and runs filtered native scriptc validation, parse, and serialization smoke cases end to end', async () => {
    const {
      buildScriptcParse,
      runScriptcParse,
      buildScriptcValidation,
      runScriptcValidationRound,
      buildScriptcSerialization,
      runScriptcSerialization,
    } = (await import(path.join(REPO_ROOT, 'scripts/website/bench-data/scriptc-bench.mjs'))) as {
      buildScriptcParse: (caseFilter?: string) => Promise<unknown>;
      runScriptcParse: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; parse: {status: string; detail: string | null}}[];
        summary: {fail: number; errored: number; parse: {ok: number; fail: number; errored: number}};
      };
      buildScriptcValidation: (caseFilter?: string) => Promise<unknown>;
      runScriptcValidationRound: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; validate: {status: string}; validationErrors: {status: string}}[];
        summary: {fail: number; errored: number};
      };
      buildScriptcSerialization: (caseFilter?: string) => Promise<unknown>;
      runScriptcSerialization: (opts?: {noTiming?: boolean; caseFilter?: string}) => {
        cases: {key: string; serialization: {status: string; bytes: number; detail: string | null}}[];
        summary: {fail: number; errored: number};
      };
    };

    await buildScriptcParse('OBJECTS.simple');
    const parseRes = runScriptcParse({noTiming: true, caseFilter: 'OBJECTS.simple'});
    expect(parseRes.summary.fail).toBe(0);
    expect(parseRes.summary.errored).toBe(0);
    expect(parseRes.cases).toHaveLength(1);
    expect(parseRes.cases[0]?.key).toBe('OBJECTS.simple');
    expect(parseRes.cases[0]?.parse.status).toBe('ok');

    await buildScriptcValidation('REALWORLD.user');
    const valRes = runScriptcValidationRound({noTiming: true, caseFilter: 'REALWORLD.user'});
    expect(valRes.summary.fail).toBe(0);
    expect(valRes.summary.errored).toBe(0);
    expect(valRes.cases).toHaveLength(1);
    expect(valRes.cases[0]?.key).toBe('REALWORLD.user');
    expect(valRes.cases[0]?.validate.status).toBe('ok');
    expect(valRes.cases[0]?.validationErrors.status).toBe('ok');

    await buildScriptcSerialization('REALWORLD.user');
    const serRes = runScriptcSerialization({noTiming: true, caseFilter: 'REALWORLD.user'});
    expect(serRes.summary.fail).toBe(0);
    expect(serRes.summary.errored).toBe(0);
    expect(serRes.cases).toHaveLength(1);
    expect(serRes.cases[0]?.key).toBe('REALWORLD.user');
    expect(serRes.cases[0]?.serialization.status).toBe('ok');
    expect(serRes.cases[0]?.serialization.bytes).toBeGreaterThan(0);
  }, 120_000);
});

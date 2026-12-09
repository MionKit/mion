// The benchmark's fairness machinery that runs on the host, from the timing loop to each competitor's settings.
import {describe, expect, it, vi} from 'vitest';
import ts from 'typescript';
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {performance} from 'node:perf_hooks';
// Untyped dev scripts: one directive per import line, so the formatter cannot wrap an import away from its error.
// @ts-expect-error untyped .mjs
import {makeExtractors} from '../../../container/benchmarks/_lib/extract-cases.mjs';
// @ts-expect-error untyped .mjs
import {stripReturnPredicates} from '../../../container/benchmarks/competitors/typia/strip-predicates.mjs';
// @ts-expect-error untyped .mjs
import * as typiaCache from '../../../container/benchmarks/competitors/typia/build-cache.mjs';
const {checkTypiaBuildCache, clearTypiaBuildHash, computeTypiaBuildHash, writeTypiaBuildHash} = typiaCache;

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const read = (relative: string): string => readFileSync(join(REPO_ROOT, relative), 'utf8');
// Loaded by a computed path: the harness pulls in the shared cases, whose Temporal globals this package's tsconfig lacks.
const harness = (file: string) => import(join(REPO_ROOT, 'container/benchmarks/shared/harness', file));

describe('benchOps times batches of many calls', () => {
  // The start read and the first `rounds` loop checks see time 0; every later read sees the window over.
  it.each([1, 2, 50])(
    'reads the clock once per 1000 or more validator calls, and calls the validator on every sample (%i rounds)',
    async (rounds) => {
      // pinned: an empty, 0 or huge ambient window would run zero rounds or never end
      vi.stubEnv('MION_VALIDATION_BENCH_TIME_MS', '100');
      vi.resetModules();
      const {benchOps} = await harness('measure.ts');
      vi.unstubAllEnvs();
      const seen = new Set<unknown>();
      let calls = 0;
      const validator = (value: unknown) => {
        calls++;
        seen.add(value);
        return true;
      };
      let reads = 0;
      // the start read clears `seen`, so it holds only what the timed rounds called
      const clock = vi.spyOn(performance, 'now').mockImplementation(() => {
        if (reads === 0) seen.clear();
        return reads++ <= rounds ? 0 : 1e9;
      });
      const opsPerSec = benchOps(validator, ['a', 'b']);
      clock.mockRestore();
      expect(opsPerSec).toBeGreaterThan(0);
      expect([...seen]).toEqual(['a', 'b']);
      // start + one check per round + the failing check + elapsed
      expect(reads).toBe(rounds + 3);
      // the 2000-call warm-up runs before the clock starts
      expect((calls - 2000) / rounds).toBeGreaterThanOrEqual(1000);
    }
  );

  it('returns 0 for an empty sample list without calling the validator', async () => {
    const {benchOps} = await harness('measure.ts');
    const validator = vi.fn(() => true);
    expect(benchOps(validator, [])).toBe(0);
    expect(validator).not.toHaveBeenCalled();
  });
});

describe('a case with no samples is not-supported, never ok', () => {
  it('skips the builder and reports why', async () => {
    const {runCompetitor} = await harness('runner.ts');
    const builder = vi.fn(() => () => true);
    // ATOMIC.symbol has no samples: mion refuses a bare symbol at the root as non-data
    const result = runCompetitor({name: 'probe', cases: {'ATOMIC.symbol': builder} as never});
    const symbol = result.cases.find((kase: {key: string}) => kase.key === 'ATOMIC.symbol');
    expect(builder).not.toHaveBeenCalled();
    expect(symbol?.validate).toMatchObject({status: 'not-supported', detail: 'the case has no samples'});
  });
});

describe('the case extractor reads each call verbatim', () => {
  const fixture = (): string => {
    const dir = mkdtempSync(join(tmpdir(), 'extract-cases-'));
    const file = join(dir, 'cases.ts');
    writeFileSync(
      file,
      [
        'export const cases: CompetitorCases = {',
        "  'A.typed': {build: () => createValidateFn<{a: string}>(undefined, {checkUnknowns: true})},",
        "  'A.equals': {build: () => { const check = typia.createEquals<{b: number}>(); return (v) => check(v); }},",
        "  'A.builder': {build: () => createValidateFn(RT.object({c: TF.string()}))},",
        "  'A.none': NOT_SUPPORTED,",
        '};',
      ].join('\n')
    );
    return file;
  };

  it('matches any listed call name and keeps its options', () => {
    const {extractTypeForm} = makeExtractors(ts);
    const model = extractTypeForm(fixture(), 'cases', ['createValidateFn', 'typia.createEquals']);
    expect(model.keys).toEqual(['A.typed', 'A.equals', 'A.builder', 'A.none']);
    expect(model.entries['A.typed']).toMatchObject({
      typeText: '{a: string}',
      callText: 'createValidateFn<{a: string}>(undefined, {checkUnknowns: true})',
    });
    expect(model.entries['A.equals'].typeText).toBe('{b: number}');
    // a builder-form call has no type argument: only allowUntyped takes it
    expect(model.entries['A.builder']).toBeUndefined();
  });

  it('takes a builder-form call with allowUntyped, with no type text', () => {
    const {extractTypeForm} = makeExtractors(ts);
    const model = extractTypeForm(fixture(), 'cases', ['createValidateFn'], {allowUntyped: true});
    expect(model.entries['A.builder']).toMatchObject({typeText: null, callText: 'createValidateFn(RT.object({c: TF.string()}))'});
  });
});

describe("typia's predicate strip", () => {
  it('skips a nested function type, so the strip ends at the predicate arrow', () => {
    expect(stripReturnPredicates('const f = (input): input is {cb: () => void; a: Array<number>} => check(input);')).toBe(
      'const f = (input) => check(input);'
    );
  });

  it('consumes a parenthesized union arm whole', () => {
    expect(stripReturnPredicates('x = (input): input is A | (B) => y;')).toBe('x = (input) => y;');
  });
});

describe('the side benches compare the same work', () => {
  const compiletime = read('container/benchmarks/compiletime/compiletime.mjs');
  const typecost = read('container/benchmarks/typecost/typecost.mjs');

  it('compiletime builds both libraries over the cases both support, each call verbatim', () => {
    expect(compiletime).toContain('model.keys.filter((k) => model.entries[k] && other.entries[k])');
    expect(compiletime).toContain('e.callText');
    expect(compiletime).toContain("typia: ['typia.createIs', 'typia.createEquals']");
  });

  it('compiletime fails a build that exits non-zero, and the probe emits so the typia transform runs', () => {
    expect(compiletime).toMatch(/if \(r\.error \|\| r\.status !== 0\)[\s\S]{0,200}throw new Error/);
    expect(compiletime).toContain('noEmit: false');
  });

  it('typecost counts typia STRICT and refuses a baseline that does not compile', () => {
    expect(typecost).toContain("['typia.createIs', 'typia.createEquals']");
    expect(typecost).toMatch(/does not compile/);
    expect(typecost).toContain("'TF.string()'");
  });
});

describe('each competitor runs with the settings that make it do mion work', () => {
  it('typia rejects NaN / Infinity at every number (finite plugin option)', () => {
    const {compilerOptions} = JSON.parse(read('container/benchmarks/competitors/typia/tsconfig.json'));
    expect(compilerOptions.plugins).toContainEqual({transform: 'typia/lib/transform', finite: true});
  });

  it('TypeBox collects every error (no default cap)', () => {
    expect(read('container/benchmarks/competitors/typebox/cases.ts')).toContain('Settings.Set({maxErrors: Infinity});');
  });

  it('ajv keeps its strict defaults, whose strictNumbers rejects NaN / Infinity', () => {
    expect(read('container/benchmarks/competitors/ajv/cases.ts')).not.toMatch(/strict\w*:\s*false/);
  });

  it('the bench table fills a skipped case per metric (bytes are lower-is-better inside an ops bench)', () => {
    expect(read('container/website/site-layers/shared/app/components/content/BenchTable.vue')).toContain(
      'aggregateRows(orderedSections.value, index.value.competitors, metricKey, lowerBetterFor(metricKey))'
    );
  });
});

describe("typia's runtime bundle cache", () => {
  const makeFixture = () => {
    const root = mkdtempSync(join(tmpdir(), 'typia-cache-'));
    const typiaDir = join(root, 'competitors', 'typia');
    const sharedDir = join(root, 'shared', 'cases');
    mkdirSync(typiaDir, {recursive: true});
    mkdirSync(sharedDir, {recursive: true});
    for (const file of [
      'cases.ts',
      'parseCases.ts',
      'main.ts',
      'parseMain.ts',
      'tsconfig.json',
      'esbuild.config.mjs',
      'strip-predicates.mjs',
      'build-cache.mjs',
      'package.json',
    ]) {
      writeFileSync(join(typiaDir, file), `// ${file}\n`);
    }
    writeFileSync(join(root, 'tsconfig.base.json'), '{"compilerOptions":{}}\n');
    writeFileSync(join(sharedDir, 'sample.ts'), 'export const s = 1;\n');
    for (const [pkg, version] of [
      ['typia', '14.0.6'],
      ['ttsc', '0.30.1'],
      ['@ttsc/unplugin', '0.30.1'],
      ['typescript', '7.0.2'],
      ['esbuild', '0.25.12'],
    ]) {
      const pkgDir = join(typiaDir, 'node_modules', ...pkg.split('/'));
      mkdirSync(pkgDir, {recursive: true});
      writeFileSync(join(pkgDir, 'package.json'), JSON.stringify({name: pkg, version}));
    }
    return {root, typiaDir, sharedDir};
  };

  it('hits only when dist outputs and hash match, and honors force bypass', () => {
    const {root, typiaDir} = makeFixture();
    try {
      const first = checkTypiaBuildCache(typiaDir);
      expect(first.hit).toBe(false);
      expect(first.hash).toBe(computeTypiaBuildHash(typiaDir));

      mkdirSync(join(typiaDir, 'dist'), {recursive: true});
      writeFileSync(join(typiaDir, 'dist', 'run.mjs'), 'export {};\n');
      writeTypiaBuildHash(typiaDir, first.hash);
      // parse.mjs is still missing -> must remain a miss
      expect(checkTypiaBuildCache(typiaDir).hit).toBe(false);

      writeFileSync(join(typiaDir, 'dist', 'parse.mjs'), 'export {};\n');
      expect(checkTypiaBuildCache(typiaDir)).toEqual({hit: true, hash: first.hash});
      expect(checkTypiaBuildCache(typiaDir, {force: true})).toEqual({hit: false, hash: first.hash});

      clearTypiaBuildHash(typiaDir);
      expect(checkTypiaBuildCache(typiaDir)).toEqual({hit: false, hash: first.hash});
    } finally {
      rmSync(root, {recursive: true, force: true});
    }
  });

  it('invalidates when inputs, shared files, tsconfig.base.json, or typia/ttsc versions change', () => {
    const {root, typiaDir, sharedDir} = makeFixture();
    try {
      const baseHash = computeTypiaBuildHash(typiaDir);
      mkdirSync(join(typiaDir, 'dist'), {recursive: true});
      writeFileSync(join(typiaDir, 'dist', 'run.mjs'), 'export {};\n');
      writeFileSync(join(typiaDir, 'dist', 'parse.mjs'), 'export {};\n');
      writeTypiaBuildHash(typiaDir, baseHash);
      expect(checkTypiaBuildCache(typiaDir).hit).toBe(true);

      const mutations: Array<() => void> = [
        () => writeFileSync(join(typiaDir, 'cases.ts'), '// changed\n'),
        () => writeFileSync(join(sharedDir, 'sample.ts'), 'export const s = 2;\n'),
        () => writeFileSync(join(root, 'tsconfig.base.json'), '{"compilerOptions":{"strict":true}}\n'),
        () =>
          writeFileSync(
            join(typiaDir, 'node_modules', 'typia', 'package.json'),
            JSON.stringify({name: 'typia', version: '14.0.7'})
          ),
        () =>
          writeFileSync(
            join(typiaDir, 'node_modules', 'ttsc', 'package.json'),
            JSON.stringify({name: 'ttsc', version: '0.30.2'})
          ),
      ];
      let prev = baseHash;
      for (const mutate of mutations) {
        mutate();
        const next = checkTypiaBuildCache(typiaDir);
        expect(next.hit).toBe(false);
        expect(next.hash).not.toBe(prev);
        writeTypiaBuildHash(typiaDir, next.hash);
        expect(checkTypiaBuildCache(typiaDir).hit).toBe(true);
        prev = next.hash;
      }
    } finally {
      rmSync(root, {recursive: true, force: true});
    }
  });

  it('keeps compiletime benchmarks uncached', () => {
    const compiletime = read('container/benchmarks/compiletime/compiletime.mjs');
    expect(compiletime).not.toContain('build-cache');
    expect(compiletime).not.toContain('checkTypiaBuildCache');
  });
});

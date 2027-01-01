// Phase 2 end-to-end: generate random TYPES across the widest space (classes,
// functions, symbols, index signatures, native builtins, intersections,
// circular interfaces, any/unknown/never, …) and drive each through the real
// resolver → plugin → runtime pipeline, checking the resolver/emit robustness
// oracles (TR1–TR4) on every type and the value oracles (O1–O7) on the
// serialisable subset.
//
// Needs the Go binary (spawned by the runner's ResolverClient); skipped when it
// isn't built. The runner owns the resolver process and restarts it if a
// pathological type ever wedges it.

import {describe, it, expect} from 'vitest';
import {ALL_FORMAT_LEAVES} from '../core/typeGen.ts';
import {hasBinary} from './typeFuzzHarness.ts';
import {replayTypeFuzzSeeds, runTypeFuzz, runTypeFuzzBudgeted} from './typeFuzzRunner.ts';
import {budgetTestTimeout, laneBudget, pathologyReport} from '../core/soakBudget.ts';
import {entrySeed, MOCK_FLOOR, INVALID_MOCK_FLOOR, SUPPRESSION_CEILING, STRONG_ORACLE_FLOOR} from '../core/fuzzPolicy.ts';
import {renderCrashes} from '../core/crashGuard.ts';

// A class naming itself 7 times: DataOnly<T> over it ran past the resolver's 10 s limit (TR1).
const PINNED_SEEDS = [1059719272];

// The pinned seeds above keep the default pool, or they would draw other types.
const GEN = {formatLeafPool: ALL_FORMAT_LEAVES};

describe('fuzz / type-generation — oracle sweep over generated types', () => {
  const register = hasBinary() ? it : it.skip;

  register(
    'finds no oracle violations across a batch of generated types',
    async () => {
      const report = await runTypeFuzz({seed: entrySeed('types'), iterations: 100, gen: GEN});
      if (report.violations.length > 0 || report.crashes.length > 0) {
        const summary = report.violations
          .slice(0, 25)
          .map((v) => `  [${v.oracle}/${v.phase}] ${v.target} (seed=${v.seed}): ${v.message}\n      ${v.value}`)
          .join('\n');
        throw new Error(
          `${report.violations.length} oracle violation(s) + ${report.crashes.length} crash(es) over ${report.runs} generated types:\n${summary}` +
            (report.violations.length > 25 ? `\n  …and ${report.violations.length - 25} more` : '') +
            (report.crashes.length > 0 ? `\n${renderCrashes(report.crashes)}` : '')
        );
      }
      expect(report.runs).toBe(100);
      // The TS-validity gate discards violations for a generated type that does
      // not compile. Sound in principle, but it must never be able to swallow
      // the whole lane: a generator regression emitting mostly-invalid
      // TypeScript would turn this test green and silent. Observed rate is 0.
      expect(
        report.skippedInvalidTypes,
        `the TS-validity gate suppressed ${report.skippedInvalidTypes}/${report.runs} runs — a generator regression can hide every violation behind it`
      ).toBeLessThanOrEqual(Math.ceil(report.runs * SUPPRESSION_CEILING));
      // Anti-vacuity: `runs` only proves the loop turned. A lane whose generator
      // regressed into producing only robustness-probed types would still hit
      // 100 runs while asserting almost nothing, so require that a real share of
      // them reached the STRONG oracles.
      expect(
        report.strongOracleRuns,
        `only ${report.strongOracleRuns}/${report.runs} generated types reached the strong oracles — the lane is close to vacuous`
      ).toBeGreaterThanOrEqual(Math.ceil(report.runs * STRONG_ORACLE_FLOOR));
      expect(
        report.checkedMocks,
        `the mocks of only ${report.checkedMocks} of ${report.runs - report.refusedMocks} types were checked`
      ).toBeGreaterThanOrEqual(Math.ceil((report.runs - report.refusedMocks) * MOCK_FLOOR));
      expect(report.invalidMocks, `invalid mocks checked of ${report.runs}`).toBeGreaterThanOrEqual(
        Math.ceil(report.runs * INVALID_MOCK_FLOOR)
      );
    },
    120_000
  );

  register(
    'mocks collection and object rules',
    async () => {
      const gen = {...GEN, countRules: true};
      const report = await runTypeFuzz({seed: entrySeed('types'), iterations: 100, gen, valueSource: 'mock'});
      // The other oracles expect the shape's own generated values.
      const found = report.violations.filter((v) => v.oracle.startsWith('GM') || v.oracle.startsWith('TR') || v.oracle === 'O1');
      expect(found.map((v) => `[${v.oracle}] ${v.target} (seed=${v.seed}): ${v.message}`)).toEqual([]);
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.skippedInvalidTypes).toBeLessThanOrEqual(Math.ceil(report.runs * SUPPRESSION_CEILING));
      // 14 to 23 of 100 over eight seeds.
      expect(report.checkedRuledMocks, `with rules of ${report.runs}`).toBeGreaterThanOrEqual(Math.ceil(report.runs * 0.1));
      expect(report.checkedMocks).toBeGreaterThanOrEqual(Math.ceil((report.runs - report.refusedMocks) * MOCK_FLOOR));
    },
    120_000
  );

  register(
    'mocks records keyed by a format',
    async () => {
      const gen = {...GEN, keyFormats: true};
      const report = await runTypeFuzz({seed: entrySeed('types'), iterations: 100, gen, valueSource: 'mock'});
      // GM6 holds T against DataOnly<T>, which no key format changes.
      const found = report.violations.filter((v) => ['GM1', 'GM2', 'O1'].includes(v.oracle) || v.oracle.startsWith('TR'));
      expect(found.map((v) => `[${v.oracle}] ${v.target} (seed=${v.seed}): ${v.message}`)).toEqual([]);
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.skippedInvalidTypes).toBeLessThanOrEqual(Math.ceil(report.runs * SUPPRESSION_CEILING));
      expect(report.checkedMocks).toBeGreaterThanOrEqual(Math.ceil((report.runs - report.refusedMocks) * MOCK_FLOOR));
    },
    120_000
  );

  register(
    'mocks a type that holds itself',
    async () => {
      const report = await runTypeFuzz({seed: entrySeed('types'), iterations: 100, gen: GEN, onlyLoops: true});
      expect(report.violations.map((v) => `[${v.oracle}] ${v.target} (seed=${v.seed}): ${v.message}`)).toEqual([]);
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.skippedInvalidTypes).toBeLessThanOrEqual(Math.ceil(report.runs * SUPPRESSION_CEILING));
      expect(report.checkedLoopMocks, `checked of ${report.runs}`).toBeGreaterThan(0);
    },
    120_000
  );

  register(
    'every pinned seed passes every oracle',
    async () => {
      const violations = await replayTypeFuzzSeeds(PINNED_SEEDS);
      expect(violations.map((violation) => `[${violation.oracle}] ${violation.target}: ${violation.message}`)).toEqual([]);
    },
    60_000
  );

  // ROUNDS is the --quick tier, SOAK_MS the opt-in soak.
  const budget = laneBudget('MION_FUZZ_TYPES_ROUNDS', 'MION_FUZZ_TYPES_SOAK_MS');
  it.runIf(budget !== undefined)(
    'budgeted run — generate types continuously and log all findings',
    async () => {
      const report = await runTypeFuzzBudgeted(budget!, {seed: entrySeed('types'), gen: GEN}, (v) => {
        console.error(`[type-fuzz][${v.oracle}/${v.phase}] ${v.target} (seed=${v.seed}): ${v.message}\n    ${v.value}`);
      });
      console.error(
        `[type-fuzz] soak finished: ${report.runs} types, ${report.checkedMocks} with mocks, ${report.checkedLoopMocks} of a type that holds itself, ${report.invalidMocks} with invalid mocks, ${report.violations.length} violation(s), ${report.skippedInvalidTypes} invalid-TS false positive(s) filtered`
      );
      expect(pathologyReport(report.slowestIterationMs, report.slowestIterationRound)).toBeNull();
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.violations).toHaveLength(0);
    },
    budgetTestTimeout(budget)
  );
});

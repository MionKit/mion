// Random serialisable types round-tripped through every JSON strategy, checked by roundtripOracle.
// Skipped when the Go binary is not built; the runner restarts the resolver if a pathological type wedges it.

import {describe, it, expect} from 'vitest';
import {hasBinary} from './roundtripHarness.ts';
import {runRoundtripFuzz, runRoundtripFuzzBudgeted} from './roundtripRunner.ts';
import {budgetTestTimeout, laneBudget, pathologyReport} from '../core/soakBudget.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {renderCrashes} from '../core/crashGuard.ts';

describe('fuzz / all-strategy round-trip — every codec agrees over generated types', () => {
  const register = hasBinary() ? it : it.skip;

  for (const fixedTuples of [false, true]) {
    register(
      `finds no oracle violations across a batch of generated types${fixedTuples ? ', with fixedTuples' : ''}`,
      async () => {
        const report = await runRoundtripFuzz({seed: entrySeed('roundtrip'), iterations: 100, fixedTuples});
        if (report.violations.length > 0 || report.crashes.length > 0) {
          const summary = report.violations
            .slice(0, 25)
            .map((v) => `  [${v.oracle}/${v.lane}] ${v.target} (seed=${v.seed}): ${v.message}\n      ${v.value}`)
            .join('\n');
          throw new Error(
            `${report.violations.length} oracle violation(s) + ${report.crashes.length} crash(es) over ${report.runs} generated types ` +
              `(${report.checked} checked, ${report.skipped} skipped, ${report.skippedInvalidTypes} invalid-TS filtered):\n${summary}` +
              (report.violations.length > 25 ? `\n  …and ${report.violations.length - 25} more` : '') +
              (report.crashes.length > 0 ? `\n${renderCrashes(report.crashes)}` : '')
          );
        }
        expect(report.runs).toBe(100);
        // A run that skipped every type would pass vacuously.
        expect(report.checked).toBeGreaterThan(0);
      },
      180_000
    );
  }

  // A member index, or the format of a key, picks what a value is: every codec must still agree on it.
  for (const [name, gen, iterations] of [
    ['unions whose members write the same JSON kind', {collidingUnions: true}, 30],
    ['unions whose members share keys', {sharedKeyUnions: true}, 60],
    ['records keyed by a format', {keyFormats: true}, 30],
  ] as const)
    register(
      `finds no oracle violations over ${name}`,
      async () => {
        const report = await runRoundtripFuzz({seed: entrySeed('roundtrip'), iterations, gen});
        if (report.violations.length > 0 || report.crashes.length > 0) {
          const summary = report.violations
            .slice(0, 25)
            .map((v) => `  [${v.oracle}/${v.lane}] ${v.target} (seed=${v.seed}): ${v.message}\n      ${v.value}`)
            .join('\n');
          throw new Error(
            `${report.violations.length} oracle violation(s) + ${report.crashes.length} crash(es) over ${report.runs} types:\n${summary}` +
              (report.crashes.length > 0 ? `\n${renderCrashes(report.crashes)}` : '')
          );
        }
        expect(report.checked).toBeGreaterThan(0);
      },
      180_000
    );

  // ROUNDS is the --quick tier, SOAK_MS the opt-in soak.
  const budget = laneBudget('MION_FUZZ_ROUNDTRIP_ROUNDS', 'MION_FUZZ_ROUNDTRIP_SOAK_MS');
  it.runIf(budget !== undefined)(
    'budgeted run — round-trip generated types continuously and log all findings',
    async () => {
      const report = await runRoundtripFuzzBudgeted(budget!, {seed: entrySeed('roundtrip')}, (v) => {
        console.error(`[roundtrip-fuzz][${v.oracle}/${v.lane}] ${v.target} (seed=${v.seed}): ${v.message}\n    ${v.value}`);
      });
      console.error(
        `[roundtrip-fuzz] soak finished: ${report.runs} types, ${report.checked} checked, ` +
          `${report.violations.length} violation(s), ${report.skippedInvalidTypes} invalid-TS false positive(s) filtered`
      );
      expect(pathologyReport(report.slowestIterationMs, report.slowestIterationRound)).toBeNull();
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.violations).toHaveLength(0);
    },
    budgetTestTimeout(budget)
  );
});

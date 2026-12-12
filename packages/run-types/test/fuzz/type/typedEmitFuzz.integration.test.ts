import {describe, expect, it} from 'vitest';
import {hasBinary} from './typeFuzzHarness.ts';
import {runTypedEmitFuzz, type TypedEmitReport} from './typedEmitFuzz.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {soakTestTimeout} from '../core/soakBudget.ts';
import {renderCrashes} from '../core/crashGuard.ts';

const soakMs = Number(process.env.MION_FUZZ_TYPEDEMIT_SOAK_MS ?? 0);
const replaySeeds = (process.env.MION_FUZZ_TYPEDEMIT_TYPE_SEEDS ?? '').split(',').filter(Boolean).map(Number);
// Type seeds a 10 minute soak found failing tsc strictest or strip parity, one per class.
const REGRESSION_TYPE_SEEDS = [2147590778, 2682728202, 2822485226, 3927834291, 816231472, 1346312334, 811108967];

function expectClean(report: TypedEmitReport, seeded: boolean): void {
  const summary = report.violations
    .slice(0, 20)
    .map((v) => `  [${v.oracle}] ${v.target} (seed=${v.seed}): ${v.message}`)
    .join('\n');
  if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
  expect(
    report.violations,
    `${report.violations.length} violation(s) over ${report.runs} types (entry seed ${report.seed}):\n${summary}`
  ).toEqual([]);
  // Anti-vacuity: fail if nothing was compared. A few picked type seeds need not reach a round trip.
  expect(report.typedModules).toBeGreaterThan(report.runs);
  if (!seeded) return;
  expect(report.roundTrips).toBeGreaterThan(0);
  expect(report.wrongShapes).toBeGreaterThan(0);
}

describe('fuzz / typed emit — emitMode ts against emitMode both', () => {
  const register = hasBinary() ? it : it.skip;

  for (const target of [undefined, 'scriptc'] as const) {
    register(
      target
        ? 'scriptc typed modules type-check strictly and round-trip like emitMode both'
        : 'typed modules strip to emitMode both and type-check strictly',
      async () => {
        const typeSeeds = replaySeeds.length > 0 ? replaySeeds : undefined;
        const report = await runTypedEmitFuzz({
          seed: entrySeed('typedemit'),
          ...(soakMs > 0 ? {durationMs: soakMs} : {iterations: 30}),
          ...(target ? {target} : {}),
          ...(typeSeeds ? {typeSeeds} : {}),
        });
        expectClean(report, !typeSeeds);
      },
      soakMs > 0 ? soakTestTimeout(soakMs) : 300_000
    );
  }

  (replaySeeds.length > 0 ? it.skip : register)(
    'typed modules of the regression type seeds type-check strictly',
    async () => {
      const report = await runTypedEmitFuzz({typeSeeds: REGRESSION_TYPE_SEEDS});
      expect(report.runs).toBe(REGRESSION_TYPE_SEEDS.length);
      expectClean(report, false);
    },
    300_000
  );
});

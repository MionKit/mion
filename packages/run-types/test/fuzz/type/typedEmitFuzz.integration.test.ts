import {describe, expect, it} from 'vitest';
import {hasBinary} from './typeFuzzHarness.ts';
import {runTypedEmitFuzz, type TypedEmitReport} from './typedEmitFuzz.ts';
import {entrySeed, walkedMockCeiling} from '../core/fuzzPolicy.ts';
import {budgetTestTimeout, laneBudget} from '../core/soakBudget.ts';
import {ignoreOrphanRejections} from '../../util/sameValues.ts';
import {renderCrashes} from '../core/crashGuard.ts';

// ROUNDS is the --quick tier, SOAK_MS the opt-in soak.
const budget = laneBudget('MION_FUZZ_TYPEDEMIT_ROUNDS', 'MION_FUZZ_TYPEDEMIT_SOAK_MS') ?? {rounds: 30};
const replayTexts = (process.env.MION_FUZZ_TYPEDEMIT_TYPE_SEEDS ?? '').split(',').filter(Boolean);
const badSeed = replayTexts.find((text) => !Number.isInteger(Number(text)));
if (badSeed !== undefined) throw new Error(`MION_FUZZ_TYPEDEMIT_TYPE_SEEDS: '${badSeed}' is not an integer type seed`);
const replaySeeds = replayTexts.map(Number);
// Type seeds a soak found failing, one per class, on the target that showed it.
const REGRESSION_TYPE_SEEDS = {
  // 22152 and 78004 mock a promise of never.
  plain: [
    22152, 78004, 2147590778, 2682728202, 2822485226, 3927834291, 816231472, 1346312334, 811108967, 1585653162, 2612879686,
    4040791915, 3543627980, 3083348506, 4283264673, 1622558721, 55006043, 1105768676, 3832495641, 3236139858, 1090507512,
    3532202153,
  ],
  // 2779306519 round-trips: a scriptc build is slow, so the time box alone may reach no type that does.
  scriptc: [
    380676616, 2779306519, 592529975, 2655303015, 3240879017, 2166861301, 3785786686, 1857628881, 2248658555, 3862794638,
    4204958243,
  ],
} as const;
// How many of those leave their mock to the walker. More is a mock the generator lost, fewer one it gained.
const REGRESSION_WALKED_TYPES = {plain: 6, scriptc: 7};

// JSON drops promises, so nobody awaits a mocked one.
ignoreOrphanRejections();

function expectClean(report: TypedEmitReport): void {
  const summary = report.violations
    .slice(0, 20)
    .map((v) => `  [${v.oracle}] ${v.target} (seed=${v.seed}): ${v.message}`)
    .join('\n');
  if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
  expect(
    report.violations,
    `${report.violations.length} violation(s) over ${report.runs} types (entry seed ${report.seed}):\n${summary}`
  ).toEqual([]);
  // Anti-vacuity: fail if nothing was compared.
  expect(report.typedModules).toBeGreaterThan(report.runs);
}

describe('fuzz / typed emit — emitMode ts against emitMode both', () => {
  const register = hasBinary() ? it : it.skip;

  for (const target of [undefined, 'scriptc'] as const) {
    register(
      target
        ? 'scriptc typed modules type-check strictly and round-trip like emitMode both'
        : 'typed modules strip to emitMode both and type-check strictly',
      async () => {
        if (replaySeeds.length > 0) {
          expectClean(await runTypedEmitFuzz({typeSeeds: replaySeeds, ...(target ? {target} : {})}));
          return;
        }
        const typeSeeds = REGRESSION_TYPE_SEEDS[target ?? 'plain'];
        const report = await runTypedEmitFuzz({
          seed: entrySeed('typedemit'),
          typeSeeds,
          ...('rounds' in budget ? {iterations: budget.rounds} : budget),
          ...(target ? {target} : {}),
        });
        expect(report.pinnedRuns).toBe(typeSeeds.length);
        expect(report.pinnedWalkedTypes).toBe(REGRESSION_WALKED_TYPES[target ?? 'plain']);
        expectClean(report);
        expect(report.roundTrips).toBeGreaterThan(0);
        expect(report.wrongShapes).toBeGreaterThan(0);
        expect(report.compactRoundTrips).toBeGreaterThan(0);
        // Only plain output is compared with JavaScript, so only there a walked mock goes unchecked.
        if (!target) {
          const randomTypes = report.runs - report.pinnedRuns;
          expect(report.walkedTypes - report.pinnedWalkedTypes).toBeLessThanOrEqual(walkedMockCeiling(randomTypes));
        }
      },
      budgetTestTimeout(budget)
    );
  }
});

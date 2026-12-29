// Phase 2 driver — generate random TYPES across the widest space (typeGen.ts),
// run each through the real pipeline (typeFuzzHarness.compileType), and check
// oracles whose tier is chosen from the RESOLVER'S OWN diagnostics:
//
//   Tier A — resolver/emit robustness (TR1–TR4), checked on EVERY type:
//     TR1 no resolver crash
//     TR2 every createX<T>() resolved to a site (15 fn + 2 reflection)
//     TR3 every emitted module is valid JS (evaluates) + the reflection graph
//         knots (no dangling ref)
//     TR4 a CLEAN type (no Error diagnostics) wires every factory without
//         throwing  (a non-serialisable type is allowed to degrade to
//         alwaysThrow — that's the contract, not a bug)
//
//   Generated mocks, on every type the build served one for:
//     GM1 a drawn createMockDataFn<T>() ran it, not the walker
//     GM2 it gives the walker's values from the walker's draws
//     GM3 it throws at the depth limit when no finite value fits the type, and never when each part has one
//     GM4 an `invalid` mock fails T's validator, and one seed gives it again
//
//   Tier B — behaviour, tier chosen from diagnostics:
//     • clean + serialisable  → strong value oracles O1–O7 (O2 only when
//       nothing is dropped, i.e. no warnings)
//     • everything else (Error diagnostics, or a non-value-generable type)
//       → robustness probe: validate / getValidationErrors must return sanely
//       or throw an ERROR (never a non-Error, never crash the process)
//
// Each iteration seeds the type AND its value stream from one number, so a
// reported violation replays exactly.

import {inspect} from 'node:util';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {type CrashRecord} from '../core/crashGuard.ts';
import {
  genType,
  describeType,
  genHasStructuralParams,
  isRecursive,
  DEFAULT_GEN_OPTIONS,
  type GeneratedType,
  type GenOptions,
} from '../core/typeGen.ts';
import {genValidValue, validValue, corruptValue, valueOracleSafe} from '../value/shapeValue.ts';
import {getRunType} from '@mionjs/run-types';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {
  checkDataOnlyAnswers,
  checkDataOnlyMembers,
  checkDataOnlyRoot,
  dataOnlyView,
  heldNonDataGaps,
  deref,
  mutationsOf,
  runVerdict,
} from './dataOnlyOracle.ts';
import {compileType, openClient, renderFixture, FN_KEYS, type CompiledType, type WiredFns} from './typeFuzzHarness.ts';
import {isValidTypeScript} from './tsValidate.ts';
import {randomJunk} from '../value/fuzzRunner.ts';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';
import {isImpossible} from '../../../src/mocking/childMatch.ts';
import {isRecursive as isLoopNode, mockedParts, mockSteps} from '../../../src/mocking/recursion.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {compactNullRisk} from '../roundtrip/roundtripOracle.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import {valuesOf} from '../../util/valuesOf.ts';
import {
  checkDropNoted,
  checkReportedThrows,
  checkThrowReported,
  classifyThrow,
  controlledCode,
  copyTree,
  droppedPaths,
  isDropNote,
  type DiagContext,
  type ThrowOutcome,
} from './diagOracle.ts';
import {
  checkCrossWire,
  checkErrorsAgree,
  checkInvalidRejected,
  checkJsonStable,
  checkValidAccepted,
  checkValidateTotal,
  snapshot,
  type FuzzTarget,
  type Violation,
} from '../value/fuzzOracle.ts';
import {compileGuard, raceCompile, type CompileGuard, type LaneBudget} from '../core/soakBudget.ts';

/** Where the behaviour tier sources its conforming value: the abstract-shape
 *  generator (`shapeValue.ts`, the WILD lane) or the REAL product mock
 *  (`createMockDataFn` with nonDataTypes on, the DataOnly non-data lane). **/
export type ValueSource = 'shape' | 'mock';

const EXPECTED_FN_SITES = FN_KEYS.length;
const EXPECTED_REFLECTION_SITES = 2;

export interface TypeFuzzOptions {
  seed?: number;
  iterations?: number;
  gen?: Partial<GenOptions>;
  /** `'shape'` (the default) is the WILD lane; `'mock'` is the DataOnly non-data lane, tiered by diagnostics. **/
  valueSource?: ValueSource;
  /** Draws only types that hold themselves: about one in ten of all, too few to count on. **/
  onlyLoops?: boolean;
}

export interface TypeFuzzReport {
  runs: number;
  /** Types that reached the value tier or the mock lane's serialize tier.
   *  With `runs` alone, a generator that makes only robustness-probed types would pass as green. **/
  strongOracleRuns: number;
  /** The types whose drawn mock ran the generated function. **/
  generatedMockRuns: number;
  /** The types whose generated mock was compared with the walker. **/
  comparedMocks: number;
  /** Of those, the types that are an array or a tuple. **/
  comparedListMocks: number;
  /** Of those, the types with a count or unique items somewhere inside. **/
  comparedRuledMocks: number;
  /** Of those, the types that hold themselves, compared with `maxMockRecursion: 1` too. **/
  comparedLoopMocks: number;
  /** Of those, the types with a part no finite value fits: their mocks may throw at the depth limit. **/
  endlessMocks: number;
  /** Types whose `invalid` mocks were given to their validator. **/
  invalidMocks: number;
  iterations: number;
  seed: number;
  violations: Violation[];
  /** Hard failures caught by the crash guard (core/crashGuard.ts), each with its replay seed. **/
  crashes: CrashRecord[];
  /** Types whose violations were dropped as invalid TypeScript; see the end of fuzzOneType. **/
  skippedInvalidTypes: number;
  /** Duration runs only, for the soak pathology tripwire (SOAK_ITERATION_CEILING_MS); the round is zero-based. **/
  slowestIterationMs?: number;
  slowestIterationRound?: number;
}

interface FuzzStats {
  skippedInvalidTypes: number;
  strongOracleRuns: number;
  generatedMockRuns: number;
  comparedMocks: number;
  comparedListMocks: number;
  comparedRuledMocks: number;
  comparedLoopMocks: number;
  endlessMocks: number;
  invalidMocks: number;
}

const newStats = (): FuzzStats => ({
  skippedInvalidTypes: 0,
  strongOracleRuns: 0,
  generatedMockRuns: 0,
  comparedMocks: 0,
  comparedListMocks: 0,
  comparedRuledMocks: 0,
  comparedLoopMocks: 0,
  endlessMocks: 0,
  invalidMocks: 0,
});

const DEFAULT_ITERATIONS = 60;
// Owns the inline-server resolver and can restart it after a hang (a single
// unanswered request wedges the whole request queue, so we kill + respawn).
class ClientHolder {
  private client: ResolverClient | null = null;
  constructor(readonly guard: CompileGuard = compileGuard()) {}
  get(): ResolverClient {
    if (!this.client) this.client = openClient();
    return this.client;
  }
  restart(): void {
    try {
      this.client?.close();
    } catch {
      /* already dead */
    }
    this.client = openClient();
  }
  close(): void {
    try {
      this.client?.close();
    } catch {
      /* already dead */
    }
    this.client = null;
  }
}

export async function runTypeFuzz(options: TypeFuzzOptions = {}): Promise<TypeFuzzReport> {
  const iterations = options.iterations ?? DEFAULT_ITERATIONS;
  const gen: GenOptions = {...DEFAULT_GEN_OPTIONS, ...options.gen};
  const valueSource = options.valueSource ?? 'shape';
  const violations: Violation[] = [];
  const stats = newStats();
  const holder = new ClientHolder();
  try {
    const loop = await runFuzzLoop<Violation>({seed: options.seed, defaultSeed: 0x7ee5, rounds: iterations}, (round) =>
      round.run('type', round.round, async (iterSeed) => {
        const seed = options.onlyLoops ? loopSeed(iterSeed, gen) : iterSeed;
        try {
          await fuzzOneType(holder, seed, gen, valueSource, violations, stats);
        } catch (error) {
          // The report prints iterSeed, which makes another type.
          if (seed !== iterSeed)
            throw new Error(`type seed ${seed}: ${error instanceof Error ? error.message : error}`, {cause: error});
          throw error;
        }
      })
    );
    return {runs: loop.runs, iterations, seed: loop.seed, violations, crashes: loop.crashes, ...stats};
  } finally {
    holder.close();
  }
}

/** Replays exact per-type seeds, the ones a report prints, without the loop's seed derivation. **/
export async function replayTypeFuzzSeeds(seeds: number[], options: TypeFuzzOptions = {}): Promise<Violation[]> {
  const gen: GenOptions = {...DEFAULT_GEN_OPTIONS, ...options.gen};
  const violations: Violation[] = [];
  const stats = newStats();
  const holder = new ClientHolder();
  try {
    for (const seed of seeds) await fuzzOneType(holder, seed, gen, options.valueSource ?? 'shape', violations, stats);
    return violations;
  } finally {
    holder.close();
  }
}

export async function runTypeFuzzBudgeted(
  budget: LaneBudget,
  options: TypeFuzzOptions = {},
  onViolation?: (v: Violation) => void
): Promise<TypeFuzzReport> {
  const gen: GenOptions = {...DEFAULT_GEN_OPTIONS, ...options.gen};
  const valueSource = options.valueSource ?? 'shape';
  const violations: Violation[] = [];
  const stats = newStats();
  const holder = new ClientHolder(compileGuard(budget));
  try {
    const loop = await runFuzzLoop<Violation>({seed: options.seed, ...budget, violations, onViolation}, (round) =>
      round.run('type', round.round, (iterSeed) => fuzzOneType(holder, iterSeed, gen, valueSource, violations, stats, true))
    );
    return {
      runs: loop.runs,
      iterations: loop.rounds,
      seed: loop.seed,
      violations,
      crashes: loop.crashes,
      ...stats,
      slowestIterationMs: loop.slowestIterationMs,
      slowestIterationRound: loop.slowestIterationRound,
    };
  } finally {
    holder.close();
  }
}

function loopSeed(seed: number, gen: GenOptions): number {
  for (let i = 0; i < 1000; i++) {
    const next = i ? mixSeed(seed, 'loop', i) : seed;
    if (isRecursive(withSeededRandom(next, () => genType(gen)))) return next;
  }
  throw new Error('no type that holds itself in 1000 draws');
}

async function fuzzOneType(
  holder: ClientHolder,
  seed: number,
  gen: GenOptions,
  valueSource: ValueSource,
  out: Violation[],
  stats: FuzzStats,
  /** Prints the walker comparison of every type, not only the differences. **/
  printComparisons = false
): Promise<void> {
  const generated = withSeededRandom(seed, () => genType(gen));
  const before = out.length;
  const compiled = await compileWithTimeout(holder, generated, seed, out);
  if (compiled) {
    checkResolverTier(compiled, seed, out);
    await checkGeneratedMock(compiled, seed, out, stats, printComparisons);
    checkInvalidMock(compiled, seed, out, stats);
    withSeededRandom(mixSeed(seed, 'value', 0), () => checkBehaviourTier(compiled, seed, out, valueSource, stats));
  }
  // tsgo makes a RunType for invalid input too, where any behaviour is allowed: a violation on such a type is dropped.
  // Checked only when one fired; if the check itself throws, the violation stays.
  if (out.length > before) {
    let valid = true;
    try {
      valid = isValidTypeScript(generated);
    } catch {
      valid = true;
    }
    if (!valid) {
      out.length = before;
      stats.skippedInvalidTypes++;
    }
  }
}

// A soak records a slow compile as TR1; a count run's hang throws out of raceCompile.
async function compileWithTimeout(
  holder: ClientHolder,
  gen: GeneratedType,
  seed: number,
  out: Violation[]
): Promise<CompiledType | null> {
  const result = await raceCompile(compileType(holder.get(), gen), holder.guard, () => holder.restart());
  if (result !== 'timeout') return result;
  out.push({
    oracle: 'TR1',
    target: describeType(gen),
    seed,
    phase: 'compile',
    message: `resolver did not respond within ${holder.guard.timeoutMs}ms (possible pathological type / hang)`,
    value: snapshot(renderFixture(gen)),
  });
  return null;
}

// --- Tier A: resolver / emit robustness ---
function checkResolverTier(compiled: CompiledType, seed: number, out: Violation[]): void {
  const base = {target: compiled.title, seed, phase: 'compile' as const, value: snapshot(compiled.source)};

  if (compiled.resolverError) {
    out.push({oracle: 'TR1', message: `resolver crashed on a generated type: ${compiled.resolverError}`, ...base});
    return;
  }
  if (compiled.fnSiteCount !== EXPECTED_FN_SITES || compiled.reflectionSiteCount !== EXPECTED_REFLECTION_SITES) {
    out.push({
      oracle: 'TR2',
      message: `site coverage mismatch: ${compiled.fnSiteCount} fn + ${compiled.reflectionSiteCount} reflection (want ${EXPECTED_FN_SITES} + ${EXPECTED_REFLECTION_SITES})`,
      ...base,
    });
  }
  if (compiled.evalError) {
    out.push({
      oracle: 'TR3',
      message: `emitted module failed to evaluate (invalid JS or dangling ref): ${compiled.evalError}`,
      ...base,
    });
    return;
  }
  if (compiled.entryModuleCount === 0) {
    out.push({oracle: 'TR3', message: 'no entry modules emitted for a type with call sites', ...base});
  }
  // TR4: every factory must wire, or fail with the controlled alwaysThrow (`[CODE] ...`) of a non-serialisable type.
  for (const key of FN_KEYS) {
    const err = compiled.wireErrors[key];
    // An uncontrolled failure is a bug: a TypeError from the runtime, or a malformed factory.
    if (err && !controlledCode(err)) {
      out.push({oracle: 'TR4', message: `factory ${key} failed to wire with an uncontrolled error: ${err}`, ...base});
    }
  }
}

const COMPARED_SEEDS = 3;
const COMPARED_CALLS = 3;
const COMPARED_VALUES = 4;
const COMPARED_OPTIONS = [{nonDataTypes: true}, {}];
// Small: a type that must hold itself five times gives five times more objects at each visit.
const LOOP_OPTIONS = [
  {nonDataTypes: true, maxMockRecursion: 3, maxRandomItemsLength: 2},
  {maxMockRecursion: 2, maxRandomItemsLength: 4},
  {maxMockRecursion: 1},
];
const VALUES_OPTIONS = [{nonDataTypes: true}, {maxMockRecursion: 2}].map((options) => ({...options, maxRandomItemsLength: 4}));

// Runs on recursive types too, which the behaviour tier skips.
async function checkGeneratedMock(
  compiled: CompiledType,
  seed: number,
  out: Violation[],
  stats: FuzzStats,
  print: boolean
): Promise<void> {
  const typeId = compiled.reflectionIds.type;
  if (!compiled.generatedMock || !typeId) return;
  const runType = getRunType(undefined, typeId as never) as RunType;
  const seeds = Array.from({length: COMPARED_SEEDS}, (_, i) => mixSeed(seed, 'same-values', i));
  let compared = true;
  const loops = isRecursive(compiled.gen);
  const endless = loops && holdsEndless(runType);
  const addDifference = (report: {difference?: string; line: string}) => {
    if (!report.difference) return;
    out.push({
      oracle: 'GM2',
      target: compiled.title,
      seed,
      phase: 'valid',
      message: report.line,
      value: snapshot(compiled.source),
    });
  };
  for (const options of loops ? LOOP_OPTIONS : COMPARED_OPTIONS) {
    const title = `${compiled.title} ${JSON.stringify(options)}`;
    const report = await checkSameValues(runType, {title, seeds, calls: COMPARED_CALLS, options});
    if (print) console.error(`[same-values] ${report.line}`);
    compared &&= report.generated;
    const calls = report.seeds * report.calls;
    // A `nonDataTypes` mock may end in an arm the count of levels leaves out.
    const mustThrow = !options.nonDataTypes && mockSteps(runType) === Infinity;
    const failed = report.throws + report.rejects;
    if (report.generated && (endless ? mustThrow && failed < calls : report.pastLimit > 0))
      out.push({
        oracle: 'GM3',
        target: compiled.title,
        seed,
        phase: 'valid',
        message: `${failed} of ${calls} mocks threw or rejected, ${report.pastLimit} at the depth limit; ${endless ? 'all' : 'none'} should: ${title}`,
        value: snapshot(compiled.source),
      });
    addDifference(report);
  }
  // createMockDataFn throws for an impossible type before it asks either side.
  const withValues = isImpossible(runType) ? 0 : COMPARED_VALUES;
  for (let i = 0; i < withValues; i++) {
    const values = valuesOf(runType, mixSeed(seed, 'values', i));
    const title = `${compiled.title} with values ${inspect(values, {depth: 8, breakLength: Infinity})}`;
    const options = VALUES_OPTIONS[loops ? 1 : i % 2];
    const report = await checkSameValues(runType, {title, seeds: [seeds[0]], calls: COMPARED_CALLS, options, values});
    if (print) console.error(`[same-values] ${report.line}`);
    addDifference(report);
  }
  if (!compared) return;
  stats.comparedMocks++;
  if (genHasStructuralParams(compiled.gen)) stats.comparedRuledMocks++;
  if (loops) stats.comparedLoopMocks++;
  if (endless) stats.endlessMocks++;
  if (runType.kind === RunTypeKind.array || runType.kind === RunTypeKind.tuple) stats.comparedListMocks++;
}

const INVALID_SEEDS = 3;
const INVALID_LEAF_PROBABILITIES = [0.85, 1];
const ONE_OF_EACH_KIND: readonly unknown[] = [undefined, null, true, 1, 1n, 'text', [], {}, Symbol('any')];

function checkInvalidMock(compiled: CompiledType, seed: number, out: Violation[], stats: FuzzStats): void {
  const {validate, mockWith} = compiled.wired;
  // `any` and `unknown` refuse nothing.
  if (!validate || !mockWith || ONE_OF_EACH_KIND.every((value) => validate(value))) return;
  const report = (message: string, value: unknown) =>
    out.push({oracle: 'GM4', target: compiled.title, seed, phase: 'invalid', message, value: snapshot(value)});
  let checked = false;
  for (let i = 0; i < INVALID_SEEDS; i++) {
    const valid = {seed: mixSeed(seed, 'invalid-mock', i), maxRandomItemsLength: 4};
    try {
      mockWith(valid);
    } catch {
      // No value to break; GM2 and GM3 judge the throw.
      continue;
    }
    checked = true;
    for (const invalidLeafProbability of INVALID_LEAF_PROBABILITIES) {
      const invalid = {...valid, invalid: true, invalidLeafProbability};
      const broken = mockWith(invalid);
      const title = JSON.stringify(invalid);
      if (validate(broken)) report(`the validator accepts an invalid mock: ${title}`, broken);
      if (snapshot(mockWith(invalid)) !== snapshot(broken)) report(`one seed gave two invalid mocks: ${title}`, broken);
    }
  }
  if (checked) stats.invalidMocks++;
}

/** A mock can reach a looping type no finite value fits. **/
function holdsEndless(root: RunType): boolean {
  const seen = new Set<RunType>([root]);
  for (const node of seen) {
    if (isLoopNode(node) && mockSteps(node) === Infinity) return true;
    for (const part of mockedParts(node)) seen.add(part);
  }
  return false;
}

function checkGeneratedMockRan(compiled: CompiledType, seed: number, out: Violation[], stats: FuzzStats): void {
  if (!compiled.generatedMock) return;
  if (compiled.generatedMock.runs > 0) {
    stats.generatedMockRuns++;
    return;
  }
  const typeId = compiled.reflectionIds.type;
  // Such a mock throws before either side answers.
  if (typeId && isImpossible(getRunType(undefined, typeId as never) as RunType)) return;
  out.push({
    oracle: 'GM1',
    target: compiled.title,
    seed,
    phase: 'valid',
    message: compiled.wired.mock
      ? 'the build served a generated mock, but the walker answered createMockDataFn<T>()'
      : `the build served a generated mock, but createMockDataFn<T>() threw: ${compiled.wireErrors.mock}`,
    value: snapshot(compiled.source),
  });
}

// --- Tier B: behaviour ---
function checkBehaviourTier(
  compiled: CompiledType,
  seed: number,
  out: Violation[],
  valueSource: ValueSource,
  stats: FuzzStats
): void {
  if (compiled.resolverError || compiled.evalError) return;
  // A mock of such a type can be invalid (`{next: Self}` has no finite value), which every check here would report.
  if (isRecursive(compiled.gen)) return;
  // Values come from the real product mock, the serialize/fail tier from the resolver's own diagnostics.
  if (valueSource === 'mock') {
    // One draw for every check: a mock can be slow.
    const drawn = drawMock(compiled.wired.mock);
    checkGeneratedMockRan(compiled, seed, out, stats);
    checkMockBehaviour(compiled, drawn, seed, out, stats);
    checkDiagnosticTruth(compiled, drawn, seed, out);
    for (const violation of dataOnlyViolations(compiled, seed, drawn)) out.push(violation);
    return;
  }
  const serialisable = valueOracleSafe(compiled.gen);
  const target = asFuzzTarget(compiled);

  if (serialisable && target) {
    // A floored recursive value may not fully conform, so a strong oracle could report a false O1.
    const {value, floored} = genValidValue(compiled.gen);
    if (floored) runRobustnessProbe(compiled, seed, out);
    else {
      stats.strongOracleRuns++;
      runValueOracles(compiled, target, value, seed, out);
    }
  } else {
    runRobustnessProbe(compiled, seed, out);
  }
}

// Strong/medium value oracles over a conforming value. O2 (corruption) is only
// sound when nothing is dropped (no warnings) — a corrupted dropped member would
// still validate.
function runValueOracles(compiled: CompiledType, target: FuzzTarget, valid: unknown, seed: number, out: Violation[]): void {
  const validCtx = {seed, phase: 'valid' as const};
  push(out, checkValidAccepted(target, valid, validCtx));
  push(out, checkValidateTotal(target, valid, validCtx));
  push(out, checkErrorsAgree(target, valid, validCtx));
  push(out, checkJsonStable(target, valid, validCtx));

  if (compiled.warningDiagnostics.length === 0) {
    const corrupted = corruptValue(compiled.gen, valid);
    if (corrupted) {
      const invalidCtx = {seed, phase: 'invalid' as const};
      push(out, checkInvalidRejected(target, corrupted.value, invalidCtx));
      push(out, checkValidateTotal(target, corrupted.value, invalidCtx));
      push(out, checkErrorsAgree(target, corrupted.value, invalidCtx));
    }
  }

  const junk = randomJunk(0);
  const junkCtx = {seed, phase: 'junk' as const};
  push(out, checkValidateTotal(target, junk, junkCtx));
  push(out, checkErrorsAgree(target, junk, junkCtx));
}

// For non-serialisable / error-diagnostic types we can't assert acceptance, but
// the runtime must still be ROBUST: a wired validate / getValidationErrors must
// return a sane shape or throw an ERROR — never a non-Error, never hang/crash.
function runRobustnessProbe(compiled: CompiledType, seed: number, out: Violation[]): void {
  const base = {target: compiled.title, seed, phase: 'junk' as const, value: snapshot(compiled.source)};
  const samples: unknown[] = [randomJunk(0), randomJunk(0), {}, [], null, undefined, 'x', 42];
  const {validate, getValidationErrors} = compiled.wired;

  for (const sample of samples) {
    if (validate) {
      try {
        const r = validate(sample);
        if (typeof r !== 'boolean')
          out.push({
            oracle: 'O3',
            message: `validate returned a non-boolean (${typeof r}) on a wild type`,
            ...base,
            value: snapshot(sample),
          });
      } catch (err) {
        if (!(err instanceof Error))
          out.push({
            oracle: 'O3',
            message: `validate threw a non-Error (${typeof err}) on a wild type`,
            ...base,
            value: snapshot(sample),
          });
      }
    }
    if (getValidationErrors) {
      try {
        const r = getValidationErrors(sample);
        if (!Array.isArray(r))
          out.push({
            oracle: 'O4',
            message: `getValidationErrors returned a non-array (${typeof r}) on a wild type`,
            ...base,
            value: snapshot(sample),
          });
      } catch (err) {
        if (!(err instanceof Error))
          out.push({
            oracle: 'O4',
            message: `getValidationErrors threw a non-Error (${typeof err}) on a wild type`,
            ...base,
            value: snapshot(sample),
          });
      }
    }
  }
}

// --- Tier B (mock lane): values from the REAL createMockDataFn (nonDataTypes on).
// Serialize-vs-fail comes from the encoders, not diagnostics: the resolver also reports Errors inside DROPPED subtrees.
/** A mock value, or none when the mock is missing or cannot build one (a stray `never` deep inside a shell). **/
interface DrawnMock {
  value?: unknown;
  hasValue: boolean;
}

function drawMock(mock: (() => unknown) | undefined): DrawnMock {
  if (!mock) return {hasValue: false};
  try {
    return {value: mock(), hasValue: true};
  } catch {
    return {hasValue: false};
  }
}

function checkMockBehaviour(compiled: CompiledType, drawn: DrawnMock, seed: number, out: Violation[], stats: FuzzStats): void {
  const target = asFuzzTarget(compiled);
  if (!target || !drawn.hasValue) {
    // A factory failed to wire (TR4 polices that it was controlled) or no value exists: robustness only.
    runRobustnessProbe(compiled, seed, out);
    return;
  }
  const value = drawn.value;
  const base = {target: compiled.title, seed, phase: 'valid' as const, value: snapshot(value)};

  const serialized = probeStrategies(target, value, base, out);
  // Both encoders always throw: D1 checks that each throw is a code reported at its own site.
  if (!serialized) return;

  // Serialize tier — the stripped members are dropped; the round-trips must be
  // wire-stable and the two wires must agree on the decoded value.
  const ctx = {seed, phase: 'valid' as const};
  stats.strongOracleRuns++;
  push(out, checkValidAccepted(target, value, ctx)); // O1 — mock conforms
  push(out, checkValidateTotal(target, value, ctx)); // O3
  push(out, checkErrorsAgree(target, value, ctx)); // O4
  push(out, checkJsonStable(target, value, ctx)); // O5 + O7 (JSON wire-stable)
  // O12: compact collapses a present `null` optional to absent by design.
  if (!compactNullRisk(compiled.gen)) push(out, checkCrossWire(target, value, ctx));
  // O2: with nothing dropped at the validate site, a corrupted value must be refused, as on the wild lane.
  const dropNoted = [...codesAtSite(compiled, 'validate')].some(isDropNote);
  const corrupted = dropNoted ? undefined : corruptValue(compiled.gen, value);
  if (corrupted) push(out, checkInvalidRejected(target, corrupted.value, {seed, phase: 'invalid'}));
}

type ViolationBase = Omit<Violation, 'oracle' | 'message'>;

/** O7 + O14: whether both encoders serialized, or undefined when they disagree (O14 pushed). **/
export function probeStrategies(target: FuzzTarget, value: unknown, base: ViolationBase, out: Violation[]): boolean | undefined {
  const json = probeEncode(target.jsonEncode as (value: unknown) => unknown, value);
  const compact = probeEncode(target.compactEncode as (value: unknown) => unknown, value);
  if (json.uncontrolled) out.push({oracle: 'O7', message: `jsonEncode threw an uncontrolled error: ${json.error}`, ...base});
  if (compact.uncontrolled)
    out.push({oracle: 'O7', message: `compactEncode threw an uncontrolled error: ${compact.error}`, ...base});
  if (json.ok === compact.ok) return json.ok;
  out.push({
    oracle: 'O14',
    message: `serialization strategies disagree: jsonEncode ${json.ok ? 'serialized' : 'alwaysThrew'} but compactEncode ${compact.ok ? 'serialized' : 'alwaysThrew'}`,
    ...base,
  });
  return undefined;
}

interface EncodeProbe {
  ok: boolean;
  uncontrolled: boolean;
  error?: string;
}

// Run an encoder once: ok when it returns, controlled-throw when it alwaysThrows
// a `[CODE]` error, uncontrolled when it throws anything else (a bug).
function probeEncode(fn: (v: unknown) => unknown, value: unknown): EncodeProbe {
  try {
    fn(value);
    return {ok: true, uncontrolled: false};
  } catch (err) {
    const controlled = err instanceof Error && controlledCode(err.message) !== undefined;
    return {ok: false, uncontrolled: !controlled, error: err instanceof Error ? err.message : String(err)};
  }
}

function asFuzzTarget(compiled: CompiledType): FuzzTarget | null {
  const w = compiled.wired;
  if (!w.validate || !w.getValidationErrors || !w.jsonEncode || !w.jsonDecode || !w.compactEncode || !w.compactDecode)
    return null;
  return {
    title: compiled.title,
    schema: {kind: 0} as RunType,
    mock: () => validValue(compiled.gen),
    validate: w.validate,
    getValidationErrors: w.getValidationErrors,
    jsonEncode: w.jsonEncode,
    jsonDecode: w.jsonDecode,
    compactEncode: w.compactEncode,
    compactDecode: w.compactDecode,
  };
}

function push(out: Violation[], violation: Violation | null): void {
  if (violation) out.push(violation);
}

// --- D1–D3: the diagnostics at each call site match what that function does when it runs ---
function codesAtSite(compiled: CompiledType, key: keyof WiredFns): Set<string> {
  const line = compiled.siteLines[key];
  return new Set(
    compiled.diagnostics.filter((diagnostic) => diagnostic.site.startLine === line).map((diagnostic) => diagnostic.code)
  );
}

// Covers building and one run on `value`; TR4 already reports a wire error with no code.
function runOnce(compiled: CompiledType, key: keyof WiredFns, value: unknown, hasValue: boolean): ThrowOutcome {
  const wireError = compiled.wireErrors[key];
  if (wireError) return {thrownCode: controlledCode(wireError)};
  const fn = compiled.wired[key] as ((input: unknown) => unknown) | undefined;
  if (!fn || !hasValue) return {};
  try {
    fn(copyTree(value));
  } catch (err) {
    const outcome = classifyThrow(err);
    // A decoder given the raw value instead of wire data may fail anyhow; the round trip checks it on real data.
    return DECODE_KEYS.has(key) ? {thrownCode: outcome.thrownCode} : outcome;
  }
  return {};
}

const ROUND_TRIPS: [keyof WiredFns, keyof WiredFns | undefined][] = [
  ['jsonEncode', 'jsonDecode'],
  ['compactEncode', 'compactDecode'],
  ['mutateEncode', 'mutateDecode'],
  ['removeUnknownKeys', undefined],
  ['removeUnknownKeysShared', undefined],
  ['removeUnknownKeysRefuse', undefined],
];
const DECODE_KEYS = new Set<keyof WiredFns | undefined>([
  ...ROUND_TRIPS.map(([, decodeKey]) => decodeKey),
  ...FN_KEYS.filter((key) => key.startsWith('parse') || key.startsWith('jsonParse')),
]);

// A non-data value makes its entry throw when the function is created, never on a later call, so one run settles D2.
function checkDiagnosticTruth(compiled: CompiledType, drawn: DrawnMock, seed: number, out: Violation[]): void {
  if (compiled.resolverError || compiled.evalError || isRecursive(compiled.gen)) return;
  const ctx = {target: compiled.title, seed, source: compiled.source};
  const {value, hasValue} = drawn;
  for (const key of FN_KEYS) {
    if (compiled.siteLines[key] === undefined) continue;
    const outcome = {key, codesAtSite: codesAtSite(compiled, key), ...runOnce(compiled, key, value, hasValue)};
    push(out, checkThrowReported(outcome, ctx));
    push(out, checkReportedThrows(outcome, ctx));
  }
  if (!hasValue) return;
  checkRoundTripDrops(compiled, value, ctx, out);
  // A second draw with every optional member present, to check the ones the first draw left out.
  const full = drawMock(compiled.wired.mockFull);
  if (full.hasValue) checkRoundTripDrops(compiled, full.value, ctx, out);
}

function checkRoundTripDrops(compiled: CompiledType, value: unknown, ctx: DiagContext, out: Violation[]): void {
  roundTrips: for (const [encodeKey, decodeKey] of ROUND_TRIPS) {
    const steps = decodeKey ? [encodeKey, decodeKey] : [encodeKey];
    const input = copyTree(value);
    let output = copyTree(value);
    for (const stepKey of steps) {
      const step = compiled.wired[stepKey] as ((input: unknown) => unknown) | undefined;
      if (!step) continue roundTrips;
      try {
        output = step(output);
      } catch (err) {
        // A decoder runs on real wire data only here, so this is D1's one look at it.
        push(out, checkThrowReported({key: stepKey, codesAtSite: codesAtSite(compiled, stepKey), ...classifyThrow(err)}, ctx));
        continue roundTrips;
      }
    }
    const codes = new Set([...codesAtSite(compiled, encodeKey), ...(decodeKey ? codesAtSite(compiled, decodeKey) : [])]);
    push(out, checkDropNoted(encodeKey, droppedPaths(input, output, encodeKey === 'compactEncode'), codes, ctx));
  }
}

// --- D4: DataOnly<T> and the Go side's non-data decision agree ---
export function dataOnlyViolations(compiled: CompiledType, seed: number, drawn = drawMock(compiled.wired.mock)): Violation[] {
  const {type: typeId, dataOnly: dataOnlyId} = compiled.reflectionIds;
  if (compiled.resolverError || compiled.evalError || isRecursive(compiled.gen) || !typeId || !dataOnlyId) return [];
  // A lost site (TR2) would wire the surviving `val` site by order and blame DataOnly.
  if (compiled.fnSiteCount !== FN_KEYS.length) return [];
  const ctx = {target: compiled.title, seed, source: compiled.source};
  const resolve = (node: RunType) => getRTUtils().getRunType(node.id as string) as RunType | undefined;
  const typeRoot = getRunType(undefined, typeId as never) as RunType;
  const dataOnlyRoot = getRunType(undefined, dataOnlyId as never) as RunType;
  const derefKind = (node: RunType) => deref(node, resolve)?.kind as number;
  const value = drawn.value;
  const validate = compiled.wired.validate as ((input: unknown) => unknown) | undefined;
  const typeThrows = compiled.wireErrors.validate !== undefined || runVerdict(validate, value) === 'throws';
  const root = checkDataOnlyRoot(derefKind(typeRoot), derefKind(dataOnlyRoot), typeThrows, ctx);
  if (root) return [root];
  // A throwing T has no data validator to compare, and DataOnly keeps a propagating slot T refuses (`{a: symbol[]}`).
  if (typeThrows || derefKind(dataOnlyRoot) === RunTypeKind.never) return [];
  // Known gap (dataOnlyOracle.ts header): the members check skips only gap paths, the answers check any type holding one.
  const gaps = heldNonDataGaps(typeRoot, resolve);
  const out: Violation[] = [];
  const validateDataOnly = compiled.wired.validateDataOnly as ((input: unknown) => unknown) | undefined;
  const samples = [{label: 'mock', value}, ...mutationsOf(value)];
  if (gaps.length === 0)
    push(
      out,
      checkDataOnlyAnswers(
        samples,
        (sample) => runVerdict(validate, sample),
        (sample) => runVerdict(validateDataOnly, sample),
        ctx,
        (sample) => dataOnlyView(sample, typeRoot, dataOnlyRoot, resolve)
      )
    );
  push(out, checkDataOnlyMembers(typeRoot, dataOnlyRoot, resolve, ctx, gaps));
  return out;
}

// emitMode 'ts' fuzz lane: TE1 checks strip parity with 'both' and empty t/ + w/ modules,
// TE3 type-checks all emitted modules under strictest tsconfig, TE4 checks clone round-trip parity with 'both',
// TE5 checks the JSON parse and decode fns on wire with one spot of the wrong kind (wrongShapeOracle.ts).
// `target: 'scriptc'` runs only TE3-TE5, against a fixed-tuples 'both' twin: its bodies differ from JS on purpose.

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {isDeepStrictEqual} from 'node:util';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';
import {mulberry32, withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {type CrashRecord} from '../core/crashGuard.ts';
import {genType, DEFAULT_GEN_OPTIONS, type GenOptions} from '../core/typeGen.ts';
import {compileType, generateModules, openClient, renderFixture} from './typeFuzzHarness.ts';
import {evalEntryModules} from '../../../../devtools/test/helpers/inline.ts';
import {
  stripParityViolation,
  stripTypeScript,
  strictestTypeCheck,
  typeModuleViolation,
} from '../../../../devtools/test/helpers/typedEmit.ts';
import {mutateWireKind, wrongShapeViolation} from './wrongShapeOracle.ts';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';

export interface TypedEmitViolation {
  oracle: 'TE1' | 'TE3' | 'TE4' | 'TE5';
  seed: number;
  target: string;
  message: string;
}

export interface TypedEmitReport {
  seed: number;
  runs: number;
  violations: TypedEmitViolation[];
  crashes: CrashRecord[];
  /** Anti-vacuity count of typed modules TE1 compared. **/
  typedModules: number;
  /** Rounds that ran a `typeSeeds` seed. **/
  pinnedRuns: number;
  /** Anti-vacuity count of TE4 round trips compared. **/
  roundTrips: number;
  /** Anti-vacuity count of TE5 wrong-shape wires parsed. **/
  wrongShapes: number;
}

export interface TypedEmitOptions {
  seed?: number;
  iterations?: number;
  durationMs?: number;
  gen?: GenOptions;
  target?: 'scriptc';
  /** Runs these type seeds first, one round each. Alone, they are the whole run; with `iterations` or `durationMs`,
   *  random rounds follow, and the time box covers both. **/
  typeSeeds?: readonly number[];
}

const PACKAGE_ROOT = path.resolve(__dirname, '../../..');
const SAMPLES_PER_TYPE = 5;

/** Rewrites a served module's virtual specifiers to the on-disk `.ts` layout under one run dir. **/
function onDisk(name: string, source: string): string {
  return source.replace(/from 'rtmod:\/([^']+)\.js'/g, (_match, target: string) => {
    let relative = path.posix.relative(path.posix.dirname(name), target);
    if (!relative.startsWith('.')) relative = `./${relative}`;
    return `from '${relative}.ts'`;
  });
}

export async function runTypedEmitFuzz(options: TypedEmitOptions = {}): Promise<TypedEmitReport> {
  const gen: GenOptions = {...DEFAULT_GEN_OPTIONS, ...options.gen};
  const violations: TypedEmitViolation[] = [];
  const counts = {typedModules: 0, roundTrips: 0, wrongShapes: 0};
  const runDir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-'));
  const scope = path.join(runDir, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
  const scriptc = options.target === 'scriptc';
  const both = openClient('both', scriptc);
  const typed = openClient('ts', scriptc, options.target);
  try {
    const started = Date.now();
    const typeSeeds = options.typeSeeds ?? [];
    const runType = (seed: number) => fuzzOneType(both, typed, seed, gen, runDir, violations, counts, scriptc);
    const pinned = await runFuzzLoop<TypedEmitViolation>(
      {seed: options.seed, defaultSeed: 0x75ed, rounds: typeSeeds.length, violations},
      (round) => round.run('typed', round.round, () => runType(typeSeeds[round.round]!))
    );
    const pinnedOnly = typeSeeds.length > 0 && options.iterations === undefined && options.durationMs === undefined;
    // Random types keep at least a quarter of the time box the pinned seeds spent first.
    const durationMs =
      options.durationMs === undefined
        ? undefined
        : Math.max(options.durationMs - (Date.now() - started), options.durationMs / 4);
    const loop = await runFuzzLoop<TypedEmitViolation>(
      {
        seed: options.seed,
        defaultSeed: 0x75ed,
        ...(pinnedOnly ? {rounds: 0} : durationMs === undefined ? {rounds: options.iterations ?? 30} : {durationMs}),
        violations,
      },
      (round) => round.run('typed', round.round, runType)
    );
    const output = strictestTypeCheck(runDir, ['seed-*/**/*.ts']);
    for (const line of output.split('\n').filter((entry) => /error TS\d+/.test(entry))) {
      const seed = Number(/seed-(\d+)/.exec(line)?.[1] ?? 0);
      violations.push({oracle: 'TE3', seed, target: line.split('(')[0] ?? line, message: line});
    }
    return {
      seed: loop.seed,
      runs: pinned.runs + loop.runs,
      pinnedRuns: pinned.runs,
      violations,
      crashes: [...pinned.crashes, ...loop.crashes],
      ...counts,
    };
  } finally {
    both.close();
    typed.close();
    fs.rmSync(runDir, {recursive: true, force: true});
  }
}

/** A mocked promise of `never` rejects; JSON drops promises, so nothing awaits it and its rejection is muted. **/
function silencePromises(value: unknown, seen = new Set<object>()): unknown {
  if (typeof value !== 'object' || value === null || seen.has(value)) return value;
  seen.add(value);
  if (value instanceof Promise) {
    value.catch(() => undefined);
    return value;
  }
  const entries =
    value instanceof Map ? [...value.keys(), ...value.values()] : value instanceof Set ? value : Object.values(value);
  for (const entry of entries) silencePromises(entry, seen);
  return value;
}

type CallResult<T> = {ok: true; value: T} | {ok: false; error: string};

function callSafe<T>(fn: () => T): CallResult<T> {
  try {
    return {ok: true, value: fn()};
  } catch (err) {
    return {ok: false, error: err instanceof Error ? err.message : String(err)};
  }
}

async function fuzzOneType(
  bothClient: ResolverClient,
  typedClient: ResolverClient,
  seed: number,
  gen: GenOptions,
  runDir: string,
  out: TypedEmitViolation[],
  counts: {typedModules: number; roundTrips: number; wrongShapes: number},
  scriptc: boolean
): Promise<void> {
  const generated = withSeededRandom(seed, () => genType(gen));
  const compiled = await compileType(bothClient, generated);
  if (compiled.resolverError || compiled.evalError) return;
  // scriptc refuses `strategy: 'mutate'` by design, and its error would skip the whole type.
  const fixture = scriptc ? renderFixture(generated).replace(/^.*strategy: 'mutate'.*\n/gm, '') : renderFixture(generated);
  const {modules: typedModules, errors} = await generateModules(typedClient, fixture);
  // The scriptc target refuses some types the plain build takes (`any`, `unknown`): nothing typed to compare.
  if (scriptc && errors.length > 0 && errors.every((error) => error.code.startsWith('marker-scriptc-'))) return;
  const seedDir = path.join(runDir, `seed-${seed}`);
  const strippedModules: Record<string, string> = {};
  for (const [name, typedModule] of Object.entries(typedModules)) {
    const file = path.join(seedDir, `${name}.ts`);
    fs.mkdirSync(path.dirname(file), {recursive: true});
    fs.writeFileSync(file, onDisk(name, typedModule));
    counts.typedModules++;
    if (name.startsWith('t/') || name.startsWith('w/')) {
      const violation = typeModuleViolation(name, typedModule);
      if (violation) out.push({oracle: 'TE1', seed, target: name, message: violation});
      continue;
    }
    strippedModules[name] = stripTypeScript(typedModule)
      .replace(/^import type [^\n]*\n/gm, '')
      .replace(/export const (__rt_[\w$]+)\s*=/g, 'export const $1=');
    if (scriptc) continue;
    const twin = compiled.entryModules[name];
    const violation = twin === undefined ? `${name}: no emitMode both twin` : stripParityViolation(name, typedModule, twin);
    if (violation) out.push({oracle: 'TE1', seed, target: name, message: violation});
  }

  const encKey = compiled.fnCacheKeys.jsonEncode;
  const decKey = compiled.fnCacheKeys.jsonDecode;
  const bothEncode = compiled.wired.jsonEncode;
  const bothDecode = compiled.wired.jsonDecode;
  const mock = compiled.wired.mock;
  // The round trip calls no removeUnknownKeys, so that family's refusals do not block it.
  const blocking = compiled.errorDiagnostics.filter((diagnostic) => !diagnostic.code.startsWith('unknown-keys-'));
  if (blocking.length > 0 || !encKey || !decKey || !bothEncode || !bothDecode || !mock) return;

  const typedTuples = evalEntryModules(strippedModules);
  const encTuple = typedTuples[encKey];
  const decTuple = typedTuples[decKey];
  if (!encTuple || !decTuple) {
    out.push({oracle: 'TE4', seed, target: compiled.title, message: `missing typed tuple for ${encKey} / ${decKey}`});
    return;
  }
  const typedEncode = createJsonEncoderFn(undefined, undefined, encTuple as never);
  const typedDecode = createJsonDecoderFn(undefined, undefined, decTuple as never);
  const parseKey = compiled.fnCacheKeys.jsonParseClone;
  const parseTuple = parseKey ? typedTuples[parseKey] : undefined;
  const bothParse = compiled.wired.jsonParseClone;
  const typedParse = parseTuple ? createJsonParseFn(undefined, undefined, parseTuple as never) : undefined;
  const mutationRng = mulberry32(seed ^ 0x5e7a);

  const samples: unknown[] = [];
  for (let i = 0; i < SAMPLES_PER_TYPE; i++) {
    try {
      samples.push(silencePromises(withSeededRandom((seed ^ 0x51a7) + i, () => mock())));
    } catch {
      return;
    }
  }
  for (let i = 0; i < samples.length; i++) {
    const sample = samples[i];
    const bothWire = callSafe(() => bothEncode(sample));
    const typedWire = callSafe(() => typedEncode(sample as never));
    if (bothWire.ok !== typedWire.ok || (bothWire.ok && typedWire.ok && bothWire.value !== typedWire.value)) {
      out.push({
        oracle: 'TE4',
        seed,
        target: `${compiled.title}[${i}]`,
        message: `encode mismatch: both=${JSON.stringify(bothWire)} vs ts=${JSON.stringify(typedWire)}`,
      });
      continue;
    }
    if (!bothWire.ok || !typedWire.ok || typeof bothWire.value !== 'string' || typeof typedWire.value !== 'string') continue;
    const wire = bothWire.value;
    const bothOut = callSafe(() => bothDecode(wire));
    const typedOut = callSafe(() => typedDecode(wire));
    if (bothOut.ok !== typedOut.ok || (bothOut.ok && typedOut.ok && !isDeepStrictEqual(typedOut.value, bothOut.value))) {
      out.push({
        oracle: 'TE4',
        seed,
        target: `${compiled.title}[${i}]`,
        message: `decode mismatch on wire ${wire.slice(0, 120)}`,
      });
      continue;
    }
    counts.roundTrips++;
    if (!bothParse || !typedParse) continue;
    // Valid wire must parse; only a required unknown key holding undefined may fail, as JSON drops the key.
    const clean = callSafe(() => bothParse(wire));
    if (!clean.ok) {
      if (!clean.error.endsWith(', got undefined'))
        out.push({oracle: 'TE5', seed, target: `${compiled.title}[${i}]`, message: `valid wire refused: ${clean.error}`});
      continue;
    }
    const mutated = mutateWireKind(wire, mutationRng);
    if (!mutated) continue;
    const bothViolation = wrongShapeViolation(bothParse, mutated.wire, mutated.path);
    const typedViolation = wrongShapeViolation(typedParse, mutated.wire, mutated.path);
    const bothParsed = callSafe(() => bothParse(mutated.wire));
    const typedParsed = callSafe(() => typedParse(mutated.wire));
    const same = bothParsed.ok ? typedParsed.ok : !typedParsed.ok && typedParsed.error === bothParsed.error;
    const disagree = same
      ? null
      : `ts and both disagree: both=${JSON.stringify(bothParsed)} vs ts=${JSON.stringify(typedParsed)}`;
    // A decoder checks only what it converts, so it may return; when it throws, it is the same parse error.
    const decodeViolation =
      wrongShapeViolation(bothDecode, mutated.wire, mutated.path) ?? wrongShapeViolation(typedDecode, mutated.wire, mutated.path);
    const violation = bothViolation ?? typedViolation ?? disagree ?? (decodeViolation && `decoder ${decodeViolation}`);
    if (violation) out.push({oracle: 'TE5', seed, target: `${compiled.title}[${i}] at ${mutated.path}`, message: violation});
    counts.wrongShapes++;
  }
}

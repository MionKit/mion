// emitMode 'ts' fuzz lane: TE1 checks strip parity with 'both' and empty t/ + w/ modules,
// TE3 type-checks all emitted modules under strictest tsconfig, TE4 checks clone round-trip parity with 'both',
// TE7 checks compact encode, decode and parse parity with 'both' and that compact round-trips like clone,
// TE5 checks the JSON parse and decode fns on wire with one spot of the wrong kind (wrongShapeOracle.ts),
// TE6 type-checks each keyed encoder's wire against the type's W_ and each compact one against C_ (wireShapeOracle.ts).
// `target: 'scriptc'` runs only TE3-TE5 and TE7, against a fixed-tuples 'both' twin: its bodies differ from JS on purpose.

import fs from 'node:fs';
import path from 'node:path';
import {isDeepStrictEqual} from 'node:util';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';
import {mulberry32, withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {type CrashRecord} from '../core/crashGuard.ts';
import {genType, DEFAULT_GEN_OPTIONS, type GenOptions} from '../core/typeGen.ts';
import {
  compileType,
  generateModules,
  makeTypeCheckDir,
  openClient,
  renderFixture,
  writeTypedModule,
  type CompiledType,
} from './typeFuzzHarness.ts';
import {evalEntryModules, type EntryTuple} from '../../../../devtools/test/helpers/inline.ts';
import {stripParityViolation, strictestTypeCheck, typeModuleViolation} from '../../../../devtools/test/helpers/typedEmit.ts';
import {mutateWireKind, wrongShapeViolation} from './wrongShapeOracle.ts';
import {namedWireType, wireOfDocument, wireShapeFile, wireShapeOracleOf} from './wireShapeOracle.ts';
import {isMissingTuple} from '../../../src/runtypes/entryTuple.ts';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';

export interface TypedEmitViolation {
  oracle: 'TE1' | 'TE3' | 'TE4' | 'TE5' | 'TE6' | 'TE7';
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
  /** Anti-vacuity count of TE6 wires written for the type check. **/
  wireShapes: number;
  /** Anti-vacuity count of TE7 compact round trips compared. **/
  compactRoundTrips: number;
  /** Types whose mock TypeScript output leaves to the walker, of all runs: TE1 compares no mock of theirs. **/
  walkedTypes: number;
  /** The `walkedTypes` among the pinned runs. **/
  pinnedWalkedTypes: number;
}

export interface TypedEmitOptions {
  seed?: number;
  iterations?: number;
  durationMs?: number;
  gen?: GenOptions;
  target?: 'scriptc';
  /** Run first, one round each: alone, the whole run; else random rounds follow and `durationMs` covers both. **/
  typeSeeds?: readonly number[];
}

const SAMPLES_PER_TYPE = 5;

export async function runTypedEmitFuzz(options: TypedEmitOptions = {}): Promise<TypedEmitReport> {
  const gen: GenOptions = {...DEFAULT_GEN_OPTIONS, ...options.gen};
  const violations: TypedEmitViolation[] = [];
  const counts = {typedModules: 0, roundTrips: 0, wrongShapes: 0, wireShapes: 0, compactRoundTrips: 0, walkedTypes: 0};
  const runDir = makeTypeCheckDir('rt-typed-emit-');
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
    const pinnedWalkedTypes = counts.walkedTypes;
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
      violations.push({oracle: wireShapeOracleOf(line), seed, target: line.split('(')[0] ?? line, message: line});
    }
    return {
      seed: loop.seed,
      runs: pinned.runs + loop.runs,
      pinnedRuns: pinned.runs,
      pinnedWalkedTypes,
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

type CallResult<T> = {ok: true; value: T} | {ok: false; error: string};

/**
 * JSON has no `undefined`: a key holding it (or a missing required `unknown` key) leaves the clone wire or reads back
 * `undefined`, while the compact array keeps the slot as `null`.
 **/
function jsonNullish(value: unknown): unknown {
  if (value === undefined) return null;
  if (Array.isArray(value)) return value.map(jsonNullish);
  if (value instanceof Map) return new Map([...value].map(([key, item]) => [jsonNullish(key), jsonNullish(item)]));
  if (value instanceof Set) return new Set([...value].map(jsonNullish));
  if (typeof value !== 'object' || value === null || Object.getPrototypeOf(value) !== Object.prototype) return value;
  return Object.fromEntries(Object.entries(value).flatMap(([key, item]) => (item == null ? [] : [[key, jsonNullish(item)]])));
}

/** A round-trip result for a violation message. **/
function show(result: CallResult<unknown>): string {
  if (!result.ok) return `throws ${result.error.slice(0, 120)}`;
  const text = JSON.stringify(result.value, (_, value: unknown) =>
    value instanceof Map
      ? {Map: [...value]}
      : value instanceof Set
        ? {Set: [...value]}
        : typeof value === 'bigint'
          ? `${value}n`
          : value
  );
  return (text ?? String(result.value)).slice(0, 160);
}

function callSafe<T>(fn: () => T): CallResult<T> {
  try {
    return {ok: true, value: fn()};
  } catch (err) {
    return {ok: false, error: err instanceof Error ? err.message : String(err)};
  }
}

/** The mock functions the build left out. **/
function emptyMocks(modules: Record<string, string>): string[] {
  const tuples = evalEntryModules(modules);
  return Object.keys(modules).filter((name) => name.startsWith('HITP_') && isMissingTuple(tuples[name]));
}

async function fuzzOneType(
  bothClient: ResolverClient,
  typedClient: ResolverClient,
  seed: number,
  gen: GenOptions,
  runDir: string,
  out: TypedEmitViolation[],
  counts: Omit<TypedEmitReport, 'seed' | 'runs' | 'pinnedRuns' | 'pinnedWalkedTypes' | 'violations' | 'crashes'>,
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
  const parity: TypedEmitViolation[] = [];
  for (const [name, typedModule] of Object.entries(typedModules)) {
    const stripped = writeTypedModule(seedDir, name, typedModule);
    counts.typedModules++;
    if (stripped === null) {
      const violation = typeModuleViolation(name, typedModule);
      if (violation) out.push({oracle: 'TE1', seed, target: name, message: violation});
      continue;
    }
    strippedModules[name] = stripped;
    if (scriptc) continue;
    const twin = compiled.entryModules[name];
    const violation = twin === undefined ? `${name}: no emitMode both twin` : stripParityViolation(name, typedModule, twin);
    if (violation) parity.push({oracle: 'TE1', seed, target: name, message: violation});
  }
  // TypeScript output leaves some mocks to the walker: that module is empty, and the graph's module lists it earlier.
  const walked = emptyMocks(strippedModules);
  if (walked.length > 0) counts.walkedTypes++;
  const isListedEarlier = (name: string) =>
    walked.length > 0 &&
    name.startsWith('rt/') &&
    stripParityViolation(name, typedModules[name]!, compiled.entryModules[name] ?? '', true) === null;
  out.push(...parity.filter(({target}) => !walked.includes(target) && !isListedEarlier(target)));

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
  const mutateEncode = compiled.wired.mutateEncode;

  const wireType = namedWireType(encKey, typedModules[encKey]);
  const drawSample = (i: number) => withSeededRandom((seed ^ 0x51a7) + i, () => mock());
  const samples: unknown[] = [];
  for (let i = 0; i < SAMPLES_PER_TYPE; i++) {
    try {
      samples.push(drawSample(i));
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
    // A noop encoder names no W_: nothing typed to check.
    const wires = wireType ? [wire] : [];
    // The mutate encoder rewrites its input: it gets its own copy of the sample, drawn again from the same seed.
    const mutated = wires.length > 0 && mutateEncode && callSafe(() => mutateEncode(drawSample(i)));
    if (mutated && mutated.ok && typeof mutated.value === 'string') wires.push(mutated.value);
    for (const [k, text] of wires.entries()) {
      fs.writeFileSync(
        path.join(seedDir, `wire-${i}-${k}.ts`),
        wireShapeFile(encKey, wireOfDocument(typedModules[encKey], text))
      );
      counts.wireShapes++;
    }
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
    const clean = callSafe(() => bothParse(wire));
    if (!clean.ok) {
      out.push({oracle: 'TE5', seed, target: `${compiled.title}[${i}]`, message: `valid wire refused: ${clean.error}`});
      continue;
    }
    const wrong = mutateWireKind(wire, mutationRng);
    if (!wrong) continue;
    const bothViolation = wrongShapeViolation(bothParse, wrong.wire, wrong.path, wrong.lastList);
    const typedViolation = wrongShapeViolation(typedParse, wrong.wire, wrong.path, wrong.lastList);
    const bothParsed = callSafe(() => bothParse(wrong.wire));
    const typedParsed = callSafe(() => typedParse(wrong.wire));
    const same = bothParsed.ok ? typedParsed.ok : !typedParsed.ok && typedParsed.error === bothParsed.error;
    const disagree = same
      ? null
      : `ts and both disagree: both=${JSON.stringify(bothParsed)} vs ts=${JSON.stringify(typedParsed)}`;
    // A decoder checks only what it converts, so it may return; when it throws, it is the same parse error.
    const decodeViolation =
      wrongShapeViolation(bothDecode, wrong.wire, wrong.path, wrong.lastList) ??
      wrongShapeViolation(typedDecode, wrong.wire, wrong.path, wrong.lastList);
    const violation = bothViolation ?? typedViolation ?? disagree ?? (decodeViolation && `decoder ${decodeViolation}`);
    if (violation) out.push({oracle: 'TE5', seed, target: `${compiled.title}[${i}] at ${wrong.path}`, message: violation});
    counts.wrongShapes++;
  }
  compactParity(compiled, typedModules, typedTuples, samples, seedDir, seed, out, counts);
}

/** TE7: the typed compact functions agree with 'both', and a compact round trip lands where the clone one does. **/
function compactParity(
  compiled: CompiledType,
  typedModules: Record<string, string>,
  typedTuples: Record<string, EntryTuple>,
  samples: readonly unknown[],
  seedDir: string,
  seed: number,
  out: TypedEmitViolation[],
  counts: Pick<TypedEmitReport, 'compactRoundTrips' | 'wireShapes'>
): void {
  const {compactEncode, compactDecode, jsonParseCompact, jsonEncode, jsonDecode} = compiled.wired;
  const encKey = compiled.fnCacheKeys.compactEncode ?? '';
  const wireType = encKey ? namedWireType(encKey, typedModules[encKey], 'C') : null;
  const encTuple = typedTuples[encKey];
  const decTuple = typedTuples[compiled.fnCacheKeys.compactDecode ?? ''];
  if (!compactEncode || !compactDecode || !jsonEncode || !jsonDecode) return;
  if (!encTuple || !decTuple) {
    out.push({oracle: 'TE7', seed, target: compiled.title, message: `missing typed compact tuple for ${encKey}`});
    return;
  }
  const typedEncode = createJsonEncoderFn(undefined, undefined, encTuple as never);
  const typedDecode = createJsonDecoderFn(undefined, undefined, decTuple as never);
  const parseTuple = typedTuples[compiled.fnCacheKeys.jsonParseCompact ?? ''];
  const typedParse = parseTuple ? createJsonParseFn(undefined, undefined, parseTuple as never) : undefined;
  const same = (left: CallResult<unknown>, right: CallResult<unknown>) =>
    left.ok ? right.ok && isDeepStrictEqual(left.value, right.value) : !right.ok && left.error === right.error;
  for (const [i, sample] of samples.entries()) {
    const target = `${compiled.title}[${i}] compact`;
    const wire = callSafe(() => compactEncode(sample));
    const typedWire = callSafe(() => typedEncode(sample as never));
    if (!same(wire, typedWire)) {
      out.push({oracle: 'TE7', seed, target, message: `encode: both=${JSON.stringify(wire)} vs ts=${JSON.stringify(typedWire)}`});
      continue;
    }
    if (!wire.ok || typeof wire.value !== 'string') continue;
    const text = wire.value;
    if (wireType) {
      fs.writeFileSync(
        path.join(seedDir, `wire-c-${i}-0.ts`),
        wireShapeFile(encKey, wireOfDocument(typedModules[encKey], text), 'C')
      );
      counts.wireShapes++;
    }
    const decoded = callSafe(() => compactDecode(text));
    if (
      !same(
        decoded,
        callSafe(() => typedDecode(text))
      )
    ) {
      out.push({oracle: 'TE7', seed, target, message: `decode mismatch on wire ${text.slice(0, 120)}`});
      continue;
    }
    if (
      jsonParseCompact &&
      typedParse &&
      !same(
        callSafe(() => jsonParseCompact(text)),
        callSafe(() => typedParse(text))
      )
    ) {
      out.push({oracle: 'TE7', seed, target, message: `parse mismatch on wire ${text.slice(0, 120)}`});
      continue;
    }
    const clone = callSafe(() => {
      const cloneWire = jsonEncode(sample);
      return typeof cloneWire === 'string' ? jsonDecode(cloneWire) : cloneWire;
    });
    const nullish = (result: CallResult<unknown>) => (result.ok ? {ok: true as const, value: jsonNullish(result.value)} : result);
    if (!same(nullish(decoded), nullish(clone))) {
      out.push({
        oracle: 'TE7',
        seed,
        target,
        message: `round trip differs from clone on wire ${text.slice(0, 120)}: compact=${show(decoded)} clone=${show(clone)}`,
      });
      continue;
    }
    counts.compactRoundTrips++;
  }
}

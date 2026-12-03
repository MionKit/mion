// The emitMode 'ts' lane: each generated type compiles as emitMode 'both' and as typed `.ts` modules. TE1 strip parity:
// each typed module minus its types IS its 'both' twin, code string included, and a type module strips to nothing.
// TE2 same verdict: the typed root validator, built from its own typed factory, answers as the 'both' one on valid
// values and their one-spot corruptions. TE3 strict types: one tsc run at the end finds zero errors in every typed
// module under the strictest consumer tsconfig. TE1 and TE2 run per type.
//
// The JSON wire modules (`w/<id>.ts`, `W_<id>` exact and `WP_<id>` parse form) answer to WT1-WT8, see the oracles
// below. Two rounds of three draw a data type with a mixed union root and the no-parse-form mark; the third the wild
// space, both with the mixed union flavour.

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {type CrashRecord} from '../core/crashGuard.ts';
import {
  anyShape,
  genType,
  isRecursive,
  DATA_GEN_OPTIONS,
  DEFAULT_GEN_OPTIONS,
  MIXED_CASES,
  type GenOptions,
  type GeneratedType,
  type NoParseForm,
} from '../core/typeGen.ts';
import {genValidValue, corruptValue, valueOracleSafe} from '../value/shapeValue.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {compileType, generateModules, openClient, renderFixture, type CompiledType} from './typeFuzzHarness.ts';
import {evalEntryModules} from '../../../../devtools/test/helpers/inline.ts';
import {
  isTypeOnlyModule,
  stripParityViolation,
  stripTypeScript,
  strictestTypeCheck,
  typeModuleViolation,
} from '../../../../devtools/test/helpers/typedEmit.ts';
import {parseWireModule, readWireModule, typedKeywords, type RawWireModule} from '../../../../devtools/test/helpers/wireTypes.ts';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';

export type TypedEmitOracle = 'TE1' | 'TE2' | 'TE3' | 'WT1' | 'WT2' | 'WT3' | 'WT4' | 'WT5' | 'WT6' | 'WT7' | 'WT8';

export interface TypedEmitViolation {
  oracle: TypedEmitOracle;
  seed: number;
  target: string;
  message: string;
}

/** Anti-vacuity counts of the wire rules: each must be above zero after a run. **/
export interface WireCounts {
  /** `w/` modules WT1 and WT7 read. **/
  wireModules: number;
  /** Encoder documents WT2 typed and WT4 round tripped. **/
  documents: number;
  /** Types WT3 assigned exact to parse. **/
  exactToParse: number;
  /** Types WT6 printed twice. **/
  reprints: number;
  /** Rounds whose root wire is an `[index, value]` envelope. **/
  envelopes: number;
  /** Rounds whose root envelope carries two array payloads that the parse form merges. **/
  mergedArrays: number;
  /** Rounds holding a tuple with optional slots and no rest (P4), or with a rest slot (P5), that got a parse form. **/
  p4Tuples: number;
  p5Tuples: number;
  /** Marked rounds per reason, each checked by WT8. **/
  untyped: number;
  overlap: number;
}

export interface TypedEmitReport {
  seed: number;
  runs: number;
  violations: TypedEmitViolation[];
  crashes: CrashRecord[];
  /** Typed modules TE1 compared, the lane's anti-vacuity count. **/
  typedModules: number;
  /** Types whose validator TE2 compared on real values. **/
  verdictRuns: number;
  wire: WireCounts;
}

export interface TypedEmitOptions {
  seed?: number;
  iterations?: number;
  durationMs?: number;
  gen?: GenOptions;
}

type Counts = {typedModules: number; verdictRuns: number; wire: WireCounts};

const PACKAGE_ROOT = path.resolve(__dirname, '../../..');
const VALUES_PER_TYPE = 5;
// The createRTFn slot of a type-fn tuple (FN_TYPE_TUPLE_KEYS in src/runtypes/entryTuple.ts).
const CREATE_RT_FN_SLOT = 9;
const WIRE_DIR = 'w/';
// The marked rounds: data only, so the mark sees every member that reaches the wire. Each starts its root union from
// the next hard case, so a short run still draws each case the counts need.
const markedGen = (mixedCase: number): GenOptions => ({
  ...DATA_GEN_OPTIONS,
  mixedUnions: true,
  markNoParseForm: true,
  unionRoot: true,
  mixedCase,
});

/** TE2's rule: the typed validator answers every value exactly as the trusted one; null when it does. **/
export function verdictViolation(
  typed: (value: unknown) => boolean,
  trusted: (value: unknown) => boolean,
  values: unknown[]
): string | null {
  for (const value of values) {
    const want = trusted(value);
    const got = typed(value);
    if (got !== want) return `typed validator says ${got}, emitMode both says ${want}, for ${describe(value)}`;
  }
  return null;
}

/** WT2's check file: every document typed as `W_<id>`, and as `WP_<id>` when there is one. tsc reports a misfit. **/
export function wireCheckFile(id: string, documents: readonly string[], hasParseForm: boolean): string {
  const names = hasParseForm ? `W_${id}, WP_${id}` : `W_${id}`;
  const lines = [`import type {${names}} from './w/${id}.ts';`];
  documents.forEach((doc, i) => {
    lines.push(`export const w${i}: W_${id} = ${doc};`);
    if (hasParseForm) lines.push(`export const p${i}: WP_${id} = ${doc};`);
  });
  return lines.join('\n') + '\n';
}

/** WT3's check file: the exact wire assigns to the parse form. **/
export function exactToParseFile(id: string): string {
  return `import type {W_${id}, WP_${id}} from './w/${id}.ts';\ndeclare const w: W_${id};\nexport const p: WP_${id} = w;\n`;
}

/** WT4's rule: decoding a document and encoding the value again gives the same document. **/
export function roundTripViolation(
  document: string,
  decode: (json: string) => unknown,
  encode: (value: unknown) => unknown
): string | null {
  let again: unknown;
  try {
    again = encode(decode(document));
  } catch (err) {
    return `decode then encode throws ${(err as Error).message} for ${document.slice(0, 200)}`;
  }
  return again === document ? null : `${document.slice(0, 200)} re-encodes to ${String(again).slice(0, 200)}`;
}

/** WT5's rule: the ts build writes the same function modules as the both build, by name and count. **/
export function moduleSetViolation(typedNames: readonly string[], bothNames: readonly string[]): string | null {
  const typed = new Set(typedNames.filter((name) => !isTypeOnlyModule(name)));
  const both = new Set(bothNames);
  const missing = [...both].filter((name) => !typed.has(name));
  const extra = [...typed].filter((name) => !both.has(name));
  if (!missing.length && !extra.length) return null;
  return `ts build misses [${missing.join(', ')}] and adds [${extra.join(', ')}] against emitMode both`;
}

/** WT6's rule: a second print of the same type writes the same wire modules, by name and text. **/
export function reprintViolation(first: Record<string, string>, second: Record<string, string>): string | null {
  for (const name of new Set([...Object.keys(first), ...Object.keys(second)])) {
    if (first[name] === undefined || second[name] === undefined) return `${name} is printed only once of two prints`;
    if (first[name] !== second[name]) return `${name} prints differently the second time`;
  }
  return null;
}

/** WT7's rule: no `any` at all, no `unknown` in `WP_`, `unknown` in `W_` only where the source wrote it. **/
export function untypedViolation(module: Pick<RawWireModule, 'W' | 'WP'>, sourceUntyped: boolean): string | null {
  const exact = typedKeywords(`type X = ${module.W};`);
  if (exact.includes('any')) return `W_ says any: ${module.W}`;
  if (exact.includes('unknown') && !sourceUntyped) return `W_ says unknown, the source wrote no any or unknown: ${module.W}`;
  if (module.WP !== null && typedKeywords(`type X = ${module.WP};`).length) return `WP_ is not fully typed: ${module.WP}`;
  return null;
}

/** WT8's rule: the root has a parse form exactly when the generator left it unmarked. **/
export function markViolation(mark: NoParseForm | undefined, hasParseForm: boolean): string | null {
  if (mark && hasParseForm) return `marked ${mark}, but the printer wrote a parse form`;
  if (!mark && !hasParseForm) return 'unmarked, but the printer wrote no parse form';
  return null;
}

/** The payloads of a text's top level `[index, value]` arms. **/
export function envelopePayloads(text: string): string[] {
  return splitTopLevel(text)
    .map((arm) => /^\[-?\d+, ([\s\S]*)\]$/.exec(arm)?.[1])
    .filter((payload): payload is string => payload !== undefined);
}

function splitTopLevel(text: string): string[] {
  const arms: string[] = [];
  let depth = 0;
  let start = 0;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '[' || ch === '{' || ch === '(') depth++;
    else if (ch === ']' || ch === '}' || ch === ')') depth--;
    else if (ch === "'") i = closingQuote(text, i);
    else if (depth === 0 && text.startsWith(' | ', i)) {
      arms.push(text.slice(start, i));
      start = i + 3;
    }
  }
  arms.push(text.slice(start));
  return arms;
}

/** The index of the quote closing the string literal opened at `open`, past any escaped quote; the end when none. **/
function closingQuote(text: string, open: number): number {
  for (let i = open + 1; i < text.length; i++) {
    if (text[i] === '\\') i++;
    else if (text[i] === "'") return i;
  }
  return text.length;
}

function describe(value: unknown): string {
  try {
    return JSON.stringify(value, (_key, item) => (typeof item === 'bigint' ? `${item}n` : item))?.slice(0, 200) ?? String(value);
  } catch {
    return String(value);
  }
}

/** Rewrites a served module's virtual specifiers to the on-disk `.ts` layout under one run dir. **/
function onDisk(name: string, source: string): string {
  return source.replace(/from 'rtmod:\/([^']+)\.js'/g, (_match, target: string) => {
    let relative = path.posix.relative(path.posix.dirname(name), target);
    if (!relative.startsWith('.')) relative = `./${relative}`;
    return `from '${relative}.ts'`;
  });
}

function emptyWireCounts(): WireCounts {
  return {
    wireModules: 0,
    documents: 0,
    exactToParse: 0,
    reprints: 0,
    envelopes: 0,
    mergedArrays: 0,
    p4Tuples: 0,
    p5Tuples: 0,
    untyped: 0,
    overlap: 0,
  };
}

export async function runTypedEmitFuzz(options: TypedEmitOptions = {}): Promise<TypedEmitReport> {
  const wild: GenOptions = {...DEFAULT_GEN_OPTIONS, mixedUnions: true, ...options.gen};
  const violations: TypedEmitViolation[] = [];
  const counts: Counts = {typedModules: 0, verdictRuns: 0, wire: emptyWireCounts()};
  const runDir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-emit-'));
  const scope = path.join(runDir, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
  const both = openClient('both');
  const typed = openClient('ts');
  try {
    const loop = await runFuzzLoop<TypedEmitViolation>(
      {
        seed: options.seed,
        defaultSeed: 0x75ed,
        ...(options.durationMs === undefined ? {rounds: options.iterations ?? 30} : {durationMs: options.durationMs}),
        violations,
      },
      (round) => {
        const marked = round.round % 3 !== 2;
        const gen = marked ? markedGen((round.round - Math.floor(round.round / 3)) % MIXED_CASES.length) : wild;
        return round.run('typed', round.round, (seed) => fuzzOneType(both, typed, seed, gen, runDir, violations, counts));
      }
    );
    // TE3: one strict type check over every module the run wrote; WT2 and WT3 are its check files.
    const output = strictestTypeCheck(runDir, ['seed-*/**/*.ts']);
    for (const line of output.split('\n').filter((entry) => /error TS\d+/.test(entry))) {
      const seed = Number(/seed-(\d+)/.exec(line)?.[1] ?? 0);
      const oracle = /\/wt2\.ts/.test(line) ? 'WT2' : /\/wt3\.ts/.test(line) ? 'WT3' : 'TE3';
      violations.push({oracle, seed, target: line.split('(')[0] ?? line, message: line});
    }
    return {seed: loop.seed, runs: loop.runs, violations, crashes: loop.crashes, ...counts};
  } finally {
    both.close();
    typed.close();
    fs.rmSync(runDir, {recursive: true, force: true});
  }
}

async function fuzzOneType(
  bothClient: ResolverClient,
  typedClient: ResolverClient,
  seed: number,
  gen: GenOptions,
  runDir: string,
  out: TypedEmitViolation[],
  counts: Counts
): Promise<void> {
  const generated = withSeededRandom(seed, () => genType(gen));
  const compiled = await compileType(bothClient, generated);
  if (compiled.resolverError || compiled.evalError) return;
  const source = renderFixture(generated);
  const typedModules = await generateModules(typedClient, source);
  const seedDir = path.join(runDir, `seed-${seed}`);
  for (const [name, typedModule] of Object.entries(typedModules)) {
    const file = path.join(seedDir, `${name}.ts`);
    fs.mkdirSync(path.dirname(file), {recursive: true});
    fs.writeFileSync(file, onDisk(name, typedModule));
    counts.typedModules++;
    if (isTypeOnlyModule(name)) {
      const violation = typeModuleViolation(name, typedModule);
      if (violation) out.push({oracle: name.startsWith(WIRE_DIR) ? 'WT1' : 'TE1', seed, target: name, message: violation});
      continue;
    }
    const twin = compiled.entryModules[name];
    const violation = twin === undefined ? `${name}: no emitMode both twin` : stripParityViolation(name, typedModule, twin);
    if (violation) out.push({oracle: 'TE1', seed, target: name, message: violation});
  }
  const moduleSet = moduleSetViolation(Object.keys(typedModules), Object.keys(compiled.entryModules));
  if (moduleSet) out.push({oracle: 'WT5', seed, target: 'modules', message: moduleSet});
  await checkWire(typedClient, seed, generated, gen, compiled, source, typedModules, seedDir, out, counts.wire);
  checkVerdict(seed, generated, compiled, typedModules, out, counts);
}

/** TE2 over the typed root validator. **/
function checkVerdict(
  seed: number,
  generated: GeneratedType,
  compiled: CompiledType,
  typedModules: Record<string, string>,
  out: TypedEmitViolation[],
  counts: Counts
): void {
  const trusted = compiled.wired.validate;
  const key = compiled.fnCacheKeys.validate;
  if (!trusted || !key || !typedModules[key] || !valueOracleSafe(generated) || isRecursive(generated)) return;
  // The typed root factory, materialised against the registry the 'both' compile linked its dependencies into.
  // Stripping leaves blanks where the `: any` export annotation was; the evaluator reads `export const X=`.
  const runnable = stripTypeScript(typedModules[key]).replace(/^(export const __rt_[\w$]+)\s+=/gm, '$1=');
  const tuple = evalEntryModules({[key]: runnable})[key];
  const factory = tuple?.[CREATE_RT_FN_SLOT];
  if (typeof factory !== 'function') return;
  const typedValidate = factory(getRTUtils()) as (value: unknown) => boolean;
  const values = withSeededRandom(mixSeed(seed, 'value', 0), () => {
    const drawn: unknown[] = [];
    for (let i = 0; i < VALUES_PER_TYPE; i++) {
      const valid = genValidValue(generated).value;
      drawn.push(valid);
      const corrupted = corruptValue(generated, valid);
      if (corrupted) drawn.push(corrupted.value);
    }
    return drawn;
  });
  counts.verdictRuns++;
  const violation = verdictViolation(typedValidate, trusted, values);
  if (violation) out.push({oracle: 'TE2', seed, target: key, message: violation});
}

/** WT2-WT8 over the round's wire modules; WT2 and WT3 write check files the end of run tsc reads. **/
async function checkWire(
  typedClient: ResolverClient,
  seed: number,
  generated: GeneratedType,
  gen: GenOptions,
  compiled: CompiledType,
  source: string,
  typedModules: Record<string, string>,
  seedDir: string,
  out: TypedEmitViolation[],
  counts: WireCounts
): Promise<void> {
  const wireTexts = Object.fromEntries(Object.entries(typedModules).filter(([name]) => name.startsWith(WIRE_DIR)));
  const sourceUntyped = anyShape(generated, (shape) => shape.kind === 'any' || shape.kind === 'unknown');
  const wire: Record<string, RawWireModule> = {};
  for (const [name, text] of Object.entries(wireTexts)) {
    const id = name.slice(WIRE_DIR.length);
    counts.wireModules++;
    try {
      wire[id] = parseWireModule(id, text);
    } catch (err) {
      out.push({oracle: 'WT7', seed, target: name, message: (err as Error).message});
      continue;
    }
    const violation = untypedViolation(wire[id], sourceUntyped);
    if (violation) out.push({oracle: 'WT7', seed, target: name, message: violation});
  }

  // WT6: the same type again, behind a comment so nothing a cache keys on the text can answer for the printer.
  const again = await generateModules(typedClient, `// again\n${source}`);
  const reprinted = Object.fromEntries(Object.entries(again).filter(([name]) => name.startsWith(WIRE_DIR)));
  counts.reprints++;
  const reprint = reprintViolation(wireTexts, reprinted);
  if (reprint) out.push({oracle: 'WT6', seed, target: 'wire', message: reprint});

  const rootId = compiled.reflectionIds.type;
  const root = rootId === undefined ? undefined : wire[rootId];
  const marked = gen.markNoParseForm === true;
  if (!root || rootId === undefined) {
    // A data type always has an exact wire; a wild one may hold a function where no member drops it.
    if (marked)
      out.push({oracle: 'WT7', seed, target: `w/${rootId}`, message: 'the printer wrote no exact wire for a data type'});
    return;
  }
  const hasParseForm = root.WP !== null;
  if (marked) {
    if (generated.noParseForm) counts[generated.noParseForm]++;
    const violation = markViolation(generated.noParseForm, hasParseForm);
    if (violation) out.push({oracle: 'WT8', seed, target: `w/${rootId}`, message: violation});
  }
  countShapes(seedDir, rootId, generated, hasParseForm, counts);
  if (hasParseForm && !anyShape(generated, (shape) => shape.kind === 'tuple' && (shape.optional ?? 0) > 0)) {
    // TypeScript assigns no optional tuple slot to a union of fixed lengths or to an item array; WT2 covers those.
    fs.writeFileSync(path.join(seedDir, 'wt3.ts'), exactToParseFile(rootId));
    counts.exactToParse++;
  }

  const {jsonEncode, jsonDecode, mutateEncode, mutateDecode} = compiled.wired;
  if (!jsonEncode || !jsonDecode || !mutateEncode || !mutateDecode || !valueOracleSafe(generated) || isRecursive(generated))
    return;
  const documents = new Set<string>();
  for (let i = 0; i < VALUES_PER_TYPE; i++) {
    // Mutate rewrites the value it encodes, so each encoder gets its own draw of the same value.
    const draw = () => withSeededRandom(mixSeed(seed, 'wire', i), () => genValidValue(generated).value);
    const pipelines = [
      ['clone', jsonEncode, jsonDecode],
      ['mutate', mutateEncode, mutateDecode],
    ] as const;
    for (const [strategy, encode, decode] of pipelines) {
      let document: string;
      try {
        document = encode(draw()) as string;
      } catch (err) {
        out.push({oracle: 'WT4', seed, target: strategy, message: `encoding a valid value throws ${(err as Error).message}`});
        continue;
      }
      documents.add(document);
      const violation = roundTripViolation(document, decode as (json: string) => unknown, encode as (value: unknown) => unknown);
      if (violation) out.push({oracle: 'WT4', seed, target: strategy, message: violation});
    }
  }
  counts.documents += documents.size;
  const check = wireCheckFile(rootId, [...documents], hasParseForm);
  const words = typedKeywords(check);
  if (words.length) out.push({oracle: 'WT7', seed, target: 'wt2.ts', message: `the check file says ${words.join(', ')}`});
  fs.writeFileSync(path.join(seedDir, 'wt2.ts'), check);
}

/** The anti-vacuity counts read off the root wire and the generated shape. **/
function countShapes(seedDir: string, rootId: string, generated: GeneratedType, hasParseForm: boolean, counts: WireCounts): void {
  const readable = readWireModule(seedDir, rootId);
  const payloads = envelopePayloads(readable?.W ?? '');
  if (payloads.length) counts.envelopes++;
  const arrays = payloads.filter((payload) => payload.endsWith('[]') || payload.startsWith('['));
  if (hasParseForm && arrays.length > 1) counts.mergedArrays++;
  if (!hasParseForm) return;
  if (anyShape(generated, (shape) => shape.kind === 'tuple' && (shape.optional ?? 0) > 0 && !shape.rest)) counts.p4Tuples++;
  if (anyShape(generated, (shape) => shape.kind === 'tuple' && shape.rest !== undefined)) counts.p5Tuples++;
}

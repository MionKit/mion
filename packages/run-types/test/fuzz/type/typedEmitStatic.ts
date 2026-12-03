// The emitMode 'static' rules of the typed emit lane. Each round compiles the type a third time as plain typed
// functions, held against the 'both' build of the same round:
// SE1 static shape: no `any`, `unknown`, `try` or other cast in any static module (one parser pass at the end).
// SE2 same verdict and SE4 same errors as the 'both' validator on valid values and their one-spot corruptions.
// SE3 strict types: the end of run tsc reads the static tree too.
// SE5 same document as the 'both' clone encoder, a static `{i, v}` envelope and `{k, v}` Map entry read as tuples. SE6 a static
// document decodes and re-encodes the same, and a corrupted one decodes then validates as 'both' says. SE7 the 'both' and 'ts' builds print the same with the static one beside.
// SE8 a second static print is the same. SE9 a static build refuses exactly the types the generator marks.

import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {isRecursive, staticRefusals, STATIC_REFUSAL_CODES, type GeneratedType, type StaticRefusal} from '../core/typeGen.ts';
import {genValidValue, corruptValue, valueOracleSafe} from '../value/shapeValue.ts';
import {generateModules, renderStaticFixture, scanStatic, STATIC_FNS, type CompiledType} from './typeFuzzHarness.ts';
import {Severity} from '../../../../devtools/src/core/protocol.ts';
import {tupleWire} from '../../../../devtools/test/helpers/staticEmit.ts';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';

export type StaticOracle = 'SE1' | 'SE2' | 'SE3' | 'SE4' | 'SE5' | 'SE6' | 'SE7' | 'SE8' | 'SE9';

export interface StaticViolation {
  oracle: StaticOracle;
  seed: number;
  target: string;
  message: string;
}

/** Anti-vacuity counts of the static rules: each must be above zero after a run. **/
export function emptyStaticCounts() {
  return {
    /** Rounds whose static build held the type and ran on values (SE2, SE4, SE5, SE6). **/
    valueRuns: 0,
    /** Rounds whose static decoder reads an `{i, v}` envelope. **/
    envelopes: 0,
    /** Rounds whose static text tells object members apart with an `in` guard. **/
    inGuards: 0,
    /** Marked rounds per refusal, each checked by SE9. **/
    classInstance: 0,
    untyped: 0,
    tupleLayout: 0,
    overlap: 0,
    mixedKeys: 0,
  };
}

export type StaticCounts = ReturnType<typeof emptyStaticCounts>;

/** The static functions of one build, as the lane calls them. **/
export interface StaticFns {
  validate: (value: unknown) => boolean;
  getValidationErrors: (value: unknown) => unknown;
  jsonEncode: (value: unknown) => unknown;
  jsonDecode: (json: string) => unknown;
}

/** The trusted functions of the 'both' build. **/
type TrustedFns = Required<Pick<CompiledType['wired'], 'validate' | 'getValidationErrors' | 'jsonEncode' | 'jsonDecode'>>;

const STATIC_DIR = 'static';
const STATIC_FAMILIES = Object.keys(STATIC_FNS) as (keyof typeof STATIC_FNS)[];
const VALUES_PER_TYPE = 5;
const ENVELOPE_READ = /\b\w+\.i === '-?\d+'/;
const IN_GUARD = /(['"])(?:(?!\1).)*\1 in \w/;

const REFUSAL_CODES: readonly string[] = Object.values(STATIC_REFUSAL_CODES);

/** SE9's rule: an unmarked type builds; a marked one reports its first mark's code, and any other code it reports is a
 *  static refusal too (a refused member can leave its union with members no test tells apart). **/
export function staticMarkViolation(marks: readonly StaticRefusal[], codes: readonly string[]): string | null {
  if (!marks.length) return codes.length ? `unmarked, but the static build reports ${codes.join(', ')}` : null;
  if (!codes.includes(STATIC_REFUSAL_CODES[marks[0]!]))
    return `marked ${marks[0]}, but the static build reports [${codes.join(', ')}]`;
  const extra = codes.filter((code) => !REFUSAL_CODES.includes(code));
  return extra.length ? `marked [${marks.join(', ')}], but the static build also reports ${extra.join(', ')}` : null;
}

/** SE4's rule: the static error list equals the trusted one for every value. **/
export function errorsViolation(
  fn: (value: unknown) => unknown,
  trusted: (value: unknown) => unknown,
  values: unknown[]
): string | null {
  for (const value of values) {
    const want = describe(trusted(value));
    const got = describe(fn(value));
    if (got !== want) return `static errors ${got}, emitMode both ${want}, for ${describe(value)}`;
  }
  return null;
}

/** SE5's rule: the static clone encoder writes the trusted document for every value. **/
export function documentViolation(
  fn: (value: unknown) => unknown,
  trusted: (value: unknown) => unknown,
  values: unknown[]
): string | null {
  for (const value of values) {
    const want = trusted(value);
    let got: unknown;
    try {
      got = fn(value);
    } catch (err) {
      return `static encoder throws ${(err as Error).message} for ${describe(value)}`;
    }
    if (typeof got === 'string') got = tupleWire(got);
    if (!sameDocument(got, want))
      return `static document ${String(got).slice(0, 200)}, emitMode both ${String(want).slice(0, 200)}`;
  }
  return null;
}

/** SE6's second half: a document decoded then validated gives the trusted verdict; a throw counts as false. **/
export function decodeVerdictViolation(
  fns: Pick<StaticFns, 'validate' | 'jsonDecode'>,
  trusted: Pick<StaticFns, 'validate' | 'jsonDecode'>,
  documents: readonly string[]
): string | null {
  const verdict = (side: Pick<StaticFns, 'validate' | 'jsonDecode'>, document: string) => {
    try {
      return side.validate(side.jsonDecode(document));
    } catch {
      return false;
    }
  };
  for (const document of documents) {
    const want = verdict(trusted, document);
    const got = verdict(fns, document);
    if (got !== want) return `decode then validate says ${got}, emitMode both says ${want}, for ${document.slice(0, 200)}`;
  }
  return null;
}

/** SE7's and SE8's rule: a build printed again prints the same modules, by name and text. **/
export function samePrintViolation(label: string, before: Record<string, string>, after: Record<string, string>): string | null {
  for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
    if (before[name] === undefined || after[name] === undefined) return `${label} ${name} is printed by one of two prints`;
    if (before[name] !== after[name]) return `${label} ${name} prints differently the second time`;
  }
  return null;
}

function describe(value: unknown): string {
  try {
    return JSON.stringify(value, (_key, item) => (typeof item === 'bigint' ? `${item}n` : item))?.slice(0, 300) ?? String(value);
  } catch {
    return String(value);
  }
}

/** Rewrites a served module's virtual specifiers to the on-disk `.ts` layout. **/
export function onDisk(name: string, source: string): string {
  return source.replace(/from 'rtmod:\/([^']+)\.js'/g, (_match, target: string) => {
    let relative = path.posix.relative(path.posix.dirname(name), target);
    if (!relative.startsWith('.')) relative = `./${relative}`;
    return `from '${relative}.ts'`;
  });
}

export interface StaticRound {
  staticClient: ResolverClient;
  bothClient: ResolverClient;
  typedClient: ResolverClient;
  seed: number;
  generated: GeneratedType;
  marked: boolean;
  compiled: CompiledType;
  typedModules: Record<string, string>;
  seedDir: string;
  out: StaticViolation[];
  counts: StaticCounts;
}

/** SE2 and SE4 to SE9 for one round; the static files it writes are read by SE1 and SE3 at the end of the run. **/
export async function checkStatic(round: StaticRound): Promise<void> {
  const {seed, generated, marked, compiled, seedDir, out, counts} = round;
  const push = (oracle: StaticOracle, target: string, message: string | null) => {
    if (message) out.push({oracle, seed, target, message});
  };
  const source = renderStaticFixture(generated);
  const built = await scanStatic(round.staticClient, source);
  const codes = [...new Set(built.diagnostics.filter((d) => d.severity === Severity.Error).map((d) => d.code))].sort();
  // A refused build writes nothing: SE1 and SE3 read the builds a user could ship.
  const dir = path.join(seedDir, STATIC_DIR);
  for (const [name, text] of codes.length ? [] : Object.entries(built.modules)) {
    const file = path.join(dir, `${name}.ts`);
    fs.mkdirSync(path.dirname(file), {recursive: true});
    fs.writeFileSync(file, onDisk(name, text));
  }

  // SE7: the other two builds again, now that the static one ran.
  push(
    'SE7',
    'both',
    samePrintViolation('both', compiled.entryModules, await generateModules(round.bothClient, compiled.source))
  );
  push('SE7', 'ts', samePrintViolation('ts', round.typedModules, await generateModules(round.typedClient, compiled.source)));
  // SE8: the static build again, with a comment after the code so no text keyed cache answers for the printer and every
  // site keeps its line.
  const again = await scanStatic(round.staticClient, `${source}// again\n`);
  push('SE8', 'static', samePrintViolation('static', built.modules, again.modules));

  const text = Object.values(built.modules).join('\n');
  if (ENVELOPE_READ.test(text)) counts.envelopes++;
  if (IN_GUARD.test(text)) counts.inGuards++;
  if (!marked) return;

  // SE9 over the marked data rounds.
  const marks = staticRefusals(generated);
  for (const mark of marks) counts[mark]++;
  push('SE9', 'static', staticMarkViolation(marks, codes));
  if (marks.length) {
    // The both fixture calls more families; only the ones a static build has must pass.
    const lines = new Set(STATIC_FAMILIES.map((family) => compiled.siteLines[family]));
    const bothCodes = compiled.errorDiagnostics.filter((d) => lines.has(d.site.startLine)).map((d) => d.code);
    push('SE9', 'both', bothCodes.length ? `marked ${marks[0]}, and the both build fails too: ${bothCodes.join(', ')}` : null);
    return;
  }

  const trusted = compiled.wired as TrustedFns;
  if (!trusted.validate || !trusted.getValidationErrors || !trusted.jsonEncode || !trusted.jsonDecode) return;
  if (!valueOracleSafe(generated) || isRecursive(generated) || codes.length) return;
  const fns = await loadStaticFns(dir, built.modules, compiled.reflectionIds.type);
  if (!fns) {
    push('SE2', 'static', 'the static build holds the type but wrote no root function module');
    return;
  }
  const valid: unknown[] = [];
  const corrupted: unknown[] = [];
  withSeededRandom(mixSeed(seed, 'static', 0), () => {
    for (let i = 0; i < VALUES_PER_TYPE; i++) {
      const value = genValidValue(generated).value;
      valid.push(value);
      const bad = corruptValue(generated, value);
      if (bad) corrupted.push(bad.value);
    }
  });
  counts.valueRuns++;
  const all = [...valid, ...corrupted];
  push('SE2', 'validate', staticVerdictViolation(fns.validate, trusted.validate, all));
  push('SE4', 'getValidationErrors', errorsViolation(fns.getValidationErrors, trusted.getValidationErrors, all));
  push('SE5', 'jsonEncode', documentViolation(fns.jsonEncode, trusted.jsonEncode, valid));
  for (const value of valid) {
    const document = fns.jsonEncode(value) as string;
    push('SE6', 'jsonDecode', staticRoundTripViolation(document, fns));
  }
  // The static encoder writes the corrupted documents: the 'both' decoder reads its `{i, v}` envelopes too.
  const corruptDocs: string[] = [];
  for (const value of corrupted) {
    try {
      const document = fns.jsonEncode(value);
      if (typeof document === 'string') corruptDocs.push(document);
    } catch {
      // The static encoder refuses the value: no document to hold the decoders to.
    }
  }
  push('SE6', 'jsonDecode', decodeVerdictViolation(fns, trusted, corruptDocs));
}

/** SE2's rule: the static validator answers every value as the trusted one. **/
export function staticVerdictViolation(
  fn: (value: unknown) => boolean,
  trusted: (value: unknown) => boolean,
  values: unknown[]
): string | null {
  for (const value of values) {
    const want = trusted(value);
    const got = fn(value);
    if (got !== want) return `static validator says ${got}, emitMode both says ${want}, for ${describe(value)}`;
  }
  return null;
}

/** SE6's first half: a document the trusted encoder wrote decodes and re-encodes to itself. **/
export function staticRoundTripViolation(document: string, fns: Pick<StaticFns, 'jsonEncode' | 'jsonDecode'>): string | null {
  let again: unknown;
  try {
    again = fns.jsonEncode(fns.jsonDecode(document));
  } catch (err) {
    return `static decode then encode throws ${(err as Error).message} for ${document.slice(0, 200)}`;
  }
  return sameDocument(again, document) ? null : `${document.slice(0, 200)} re-encodes to ${String(again).slice(0, 200)}`;
}

/** Key order is not data: a static encoder writes required keys before optional ones, the other modes sort them. **/
export function sameDocument(got: unknown, want: unknown): boolean {
  if (got === want) return true;
  if (typeof got !== 'string' || typeof want !== 'string') return false;
  const sorted = (_key: string, item: unknown) =>
    item && typeof item === 'object' && !Array.isArray(item)
      ? Object.fromEntries(Object.entries(item).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)))
      : item;
  try {
    return JSON.stringify(JSON.parse(got, sorted)) === JSON.stringify(JSON.parse(want, sorted));
  } catch {
    return false;
  }
}

/** Imports the root function of each family from the files the round wrote. **/
async function loadStaticFns(
  dir: string,
  modules: Record<string, string>,
  rootId: string | undefined
): Promise<StaticFns | null> {
  if (rootId === undefined) return null;
  const fns: Partial<StaticFns> = {};
  for (const [family, fnId] of Object.entries(STATIC_FNS) as [keyof StaticFns, string][]) {
    const name = `${fnId}_${rootId}`;
    if (modules[name] === undefined) return null;
    const loaded = (await import(pathToFileURL(path.join(dir, `${name}.ts`)).href)) as Record<string, never>;
    fns[family] = loaded[`__rt_${name}`];
  }
  return fns as StaticFns;
}

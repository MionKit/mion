// Builds and reads the emitMode 'ts' wire modules (`.mion/types/w/<id>.ts`) for wire-types.test.ts: one project with
// one file per case in both call shapes, one compile, one node run for the real encoder documents, and the check
// files that paste those documents as literals typed `W_<id>` / `WP_<id>`.
import fs from 'node:fs';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import ts from 'typescript';
import {runCli, type CliResult} from './cliCrash.ts';

export interface WireCase {
  /** File stem: lowercase letters, digits and `_`. **/
  name: string;
  /** Declarations ending in `export type T = …`. **/
  source: string;
  /** A TS array literal of `T` values; the first one also drives the value call shape. **/
  samples: string;
  /** The printed `W_<id>` text: a referenced named type is spelled `W_<TypeName>`, an unnamed one inlined. **/
  W: string;
  /** The printed `WP_<id>` text, `null` when the type has no parse form. **/
  WP: string | null;
  /** TS literals that must not type check as `W_<id>`. **/
  bad: string[];
  /** The `W_` text of each named type the case references, by type name. **/
  refs?: Record<string, string>;
  /** The source wrote `any` / `unknown`, so `W_` may say `unknown`. **/
  untyped?: boolean;
  /** JSON documents the decoder must refuse: it throws, or `validate` rejects what it returns. **/
  refuse?: string[];
}

export type CallShape = 'static' | 'value';
export const CALL_SHAPES: readonly CallShape[] = ['static', 'value'];

export interface ShapeResult {
  id: string;
  clone: string[];
  mutate: string[];
  /** Per sample: clone then mutate decode of its own document matches the sample. **/
  roundTrip: boolean[];
  /** Per `refuse` document. **/
  refused: boolean[];
}

export type WireRun = Record<string, Record<CallShape, ShapeResult>>;

const TSCONFIG = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler", "lib": ["ES2023", "DOM"], "types": [],
    "rootDir": "src", "outDir": "dist", "strict": true, "skipLibCheck": true,
    "allowImportingTsExtensions": true, "rewriteRelativeImportExtensions": true
  },
  "include": ["src"]
}
`;

// Compares a decoded value with its sample by data: a class instance and a plain object with the same keys match.
const RUNNER_TS = `declare const process: {stdout: {write(text: string): void}};
type Fn = (v: any) => any;
function canon(v: unknown): unknown {
  if (typeof v === 'bigint') return v.toString() + 'n';
  if (v instanceof Date) return 'date:' + v.toISOString();
  if (v instanceof URL) return 'url:' + v.href;
  if (v instanceof Map) return ['map', [...v].map(([k, x]) => [canon(k), canon(x)])];
  if (v instanceof Set) return ['set', [...v].map(canon)];
  if (Array.isArray(v)) return v.map(canon);
  if (v && typeof v === 'object') {
    const out: Record<string, unknown> = {};
    for (const key of Object.keys(v).sort()) {
      const x = (v as Record<string, unknown>)[key];
      if (typeof x !== 'function' && typeof x !== 'symbol' && !(x instanceof RegExp) && !(x instanceof Promise)) out[key] = canon(x);
    }
    return out;
  }
  return v;
}
export function run(samples: readonly unknown[], refuse: readonly string[], id: string, encodeClone: Fn, encodeMutate: Fn,
  decodeClone: Fn, decodeMutate: Fn, validate: Fn) {
  const clone = samples.map((v) => encodeClone(v) as string);
  const mutate = samples.map((v) => encodeMutate(structuredCloneLoose(v)) as string);
  const roundTrip = samples.map((v, i) => {
    const want = JSON.stringify(canon(v));
    return JSON.stringify(canon(decodeClone(clone[i]))) === want && JSON.stringify(canon(decodeMutate(mutate[i]))) === want;
  });
  const refused = refuse.map((doc) => [decodeClone, decodeMutate].every((decode) => {
    try {
      return validate(decode(doc)) === false;
    } catch {
      return true;
    }
  }));
  return {id, clone, mutate, roundTrip, refused};
}
// The mutate encoder may write into its input: hand it a shallow copy of each level it can copy.
function structuredCloneLoose(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(structuredCloneLoose);
  if (v && typeof v === 'object' && Object.getPrototypeOf(v) === Object.prototype) {
    const out: Record<string, unknown> = {};
    for (const key of Object.keys(v)) out[key] = structuredCloneLoose((v as Record<string, unknown>)[key]);
    return out;
  }
  return v;
}
export function print(results: unknown): void {
  process.stdout.write('<<RT>>' + JSON.stringify(results) + '<<RT>>');
}
`;

function caseModule(c: WireCase): string {
  const refuse = JSON.stringify(c.refuse ?? []);
  return `import {createJsonEncoderFn, createJsonDecoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {run} from '../runner.ts';
${c.source}
const samples: T[] = ${c.samples};
const first: T = samples[0]!;
export const result = {
  static: run(samples, ${refuse}, getRunTypeId<T>(), createJsonEncoderFn<T>(undefined, {strategy: 'clone'}),
    createJsonEncoderFn<T>(undefined, {strategy: 'mutate'}), createJsonDecoderFn<T>(),
    createJsonDecoderFn<T>(undefined, {strategy: 'mutate'}), createValidateFn<T>()),
  value: run(samples, ${refuse}, getRunTypeId(first), createJsonEncoderFn(first, {strategy: 'clone'}),
    createJsonEncoderFn(first, {strategy: 'mutate'}), createJsonDecoderFn(first),
    createJsonDecoderFn(first, {strategy: 'mutate'}), createValidateFn(first)),
};
`;
}

/** Writes the project: one module per case, the runner, a main that prints every result, and `extra` files as is. **/
export function writeWireProject(base: string, cases: readonly WireCase[], extra: Record<string, string> = {}): string {
  const project = path.join(base, 'app');
  fs.mkdirSync(path.join(project, 'src', 'cases'), {recursive: true});
  fs.writeFileSync(path.join(project, 'package.json'), JSON.stringify({name: '@acme/wire-app', private: true, type: 'module'}));
  fs.writeFileSync(path.join(project, 'tsconfig.json'), TSCONFIG);
  const scope = path.join(project, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(path.resolve(__dirname, '../../../run-types'), path.join(scope, 'run-types'), 'dir');
  fs.writeFileSync(path.join(project, 'src', 'runner.ts'), RUNNER_TS);
  for (const c of cases) fs.writeFileSync(path.join(project, 'src', 'cases', `${c.name}.ts`), caseModule(c));
  for (const [name, text] of Object.entries(extra)) fs.writeFileSync(path.join(project, 'src', name), text);
  const imports = cases.map((c) => `import {result as ${c.name}} from './cases/${c.name}.ts';`).join('\n');
  fs.writeFileSync(
    path.join(project, 'src', 'main.ts'),
    `import {print} from './runner.ts';\n${imports}\nprint({${cases.map((c) => c.name).join(', ')}});\n`
  );
  return project;
}

export function compileProject(project: string, mode: 'ts' | 'both', genDir: string, label: string): CliResult {
  return runCli(['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--emit-mode', mode], {label});
}

/** Writes the project, builds it in emitMode both (beside it, under `base/both`) and ts, and runs it. **/
export function buildWireFixture(
  base: string,
  cases: readonly WireCase[],
  extra: Record<string, string> = {}
): {project: string; typesDir: string; run: WireRun} {
  const project = writeWireProject(base, cases, extra);
  const both = compileProject(project, 'both', path.join(base, 'both'), 'wire-types-both');
  if (both.status !== 0) throw new Error(both.report);
  fs.rmSync(path.join(project, 'dist'), {recursive: true, force: true});
  const typed = compileProject(project, 'ts', path.join(project, '.mion'), 'wire-types-ts');
  if (typed.status !== 0) throw new Error(typed.report);
  return {project, typesDir: path.join(project, '.mion', 'types'), run: runWireProject(project)};
}

/** Runs the compiled tree under plain node (type stripping) and returns what main printed. **/
export function runWireProject(project: string): WireRun {
  const stdout = execFileSync(process.execPath, [path.join(project, 'dist', 'main.ts')], {cwd: project, encoding: 'utf8'});
  const payload = /<<RT>>(.*)<<RT>>/s.exec(stdout);
  if (!payload) throw new Error(`no result printed:\n${stdout}`);
  return JSON.parse(payload[1]) as WireRun;
}

export interface WireModule {
  /** The module's own text. **/
  text: string;
  /** The type name its doc line gives, or ''. **/
  typeName: string;
  W: string;
  /** Null when `WP_` is not exported; the `W_` text when `WP_` is an alias of it. **/
  WP: string | null;
}

export interface RawWireModule {
  text: string;
  typeName: string;
  W: string;
  WP: string | null;
}

function readRaw(typesDir: string, id: string): RawWireModule | undefined {
  const file = path.join(typesDir, 'w', `${id}.ts`);
  if (!fs.existsSync(file)) return undefined;
  return parseWireModule(id, fs.readFileSync(file, 'utf8'));
}

/** The type name and the `W_` / `WP_` texts of one wire module's source, refs left as they are. **/
export function parseWireModule(id: string, text: string): RawWireModule {
  const exported = (prefix: string): string | undefined =>
    new RegExp(`^export type ${prefix}${escapeRegExp(id)} = (.*);$`, 'm').exec(text)?.[1];
  const w = exported('W_');
  if (w === undefined) throw new Error(`w/${id}.ts exports no W_${id}:\n${text}`);
  const wp = exported('WP_');
  return {
    text,
    typeName: /\(([^)]*)\) \*\//.exec(text)?.[1] ?? '',
    W: w,
    WP: wp === undefined ? null : wp === `W_${id}` ? w : wp,
  };
}

/** Reads `w/<id>.ts`, spelling a referenced named wire by its type name. Undefined when the module is not written. **/
export function readWireModule(typesDir: string, id: string): WireModule | undefined {
  const raw = readRaw(typesDir, id);
  if (!raw) return undefined;
  return {...raw, W: readable(typesDir, raw.W), WP: raw.WP === null ? null : readable(typesDir, raw.WP)};
}

/** Spells a referenced named wire `W_<TypeName>` and inlines an unnamed one, in parentheses before `[]`. **/
function readable(typesDir: string, text: string): string {
  return text.replace(/\b(WP?_)([A-Za-z0-9_-]+)\b(?=(\[\])?)/g, (match, prefix: string, id: string, array?: string) => {
    const raw = readRaw(typesDir, id);
    if (!raw) return match;
    if (raw.typeName) return `${prefix}${raw.typeName}`;
    const inlined = readable(typesDir, prefix === 'W_' ? raw.W : (raw.WP ?? match));
    return array && hasTopLevelUnion(inlined) ? `(${inlined})` : inlined;
  });
}

function hasTopLevelUnion(text: string): boolean {
  let depth = 0;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '[' || ch === '{' || ch === '(') depth++;
    else if (ch === ']' || ch === '}' || ch === ')') depth--;
    else if (depth === 0 && text.startsWith(' | ', i)) return true;
  }
  return false;
}

/** The wire module whose doc line names `typeName`. **/
export function namedWireModule(typesDir: string, typeName: string): WireModule | undefined {
  for (const file of fs.readdirSync(path.join(typesDir, 'w'))) {
    const id = file.replace(/\.ts$/, '');
    if (readRaw(typesDir, id)?.typeName === typeName) return readWireModule(typesDir, id);
  }
  return undefined;
}

function escapeRegExp(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** The check file for one case and call shape: every real document as `W_` and `WP_`, every bad one as `W_`. **/
export function checkFile(id: string, result: ShapeResult, c: WireCase, hasParseForm: boolean): string {
  const names = hasParseForm ? `W_${id}, WP_${id}` : `W_${id}`;
  const lines = [`import type {${names}} from '../.mion/types/w/${id}.ts';`];
  const documents = [...result.clone, ...result.mutate];
  documents.forEach((doc, i) => {
    lines.push(`export const doc${i}: W_${id} = ${doc};`);
    if (hasParseForm) lines.push(`export const parse${i}: WP_${id} = ${doc};`);
  });
  c.bad.forEach((doc, i) => {
    lines.push('// @ts-expect-error a document the encoder never writes');
    lines.push(`export const bad${i}: W_${id} = ${doc};`);
  });
  return lines.join('\n') + '\n';
}

/** The tsc lines that name `file`. **/
export function errorsIn(tscOutput: string, file: string): string[] {
  return tscOutput.split('\n').filter((line) => line.startsWith(file));
}

/** Every `any` / `unknown` keyword in a TypeScript text. **/
export function typedKeywords(text: string): string[] {
  const source = ts.createSourceFile('x.ts', text, ts.ScriptTarget.Latest, false, ts.ScriptKind.TS);
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (node.kind === ts.SyntaxKind.AnyKeyword) found.push('any');
    if (node.kind === ts.SyntaxKind.UnknownKeyword) found.push('unknown');
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

// emitMode 'static' test kit: a project of case files built in static and in both mode, run under plain node, and the
// parser check every generated module and case file must pass (no untyped word, no registry, only the allowed casts).
import fs from 'node:fs';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import {createRequire} from 'node:module';
import {runCli, type CliResult} from './cliCrash.ts';

const require = createRequire(import.meta.url);
const ts = require('typescript') as typeof import('typescript');

const TSCONFIG = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler", "lib": ["ES2023"], "types": [],
    "rootDir": "src", "outDir": "dist", "strict": true, "skipLibCheck": true,
    "allowImportingTsExtensions": true, "rewriteRelativeImportExtensions": true
  },
  "include": ["src"]
}
`;

export interface StaticCase {
  /** File name and result key. **/
  name: string;
  /** Source that declares `type T` (and whatever it needs), written at the top of the case file. **/
  source: string;
  /** A `T[]` array literal; the first item feeds the value call shape. **/
  valid: string;
  /** An array literal of values that are not `T`. **/
  invalid: string;
  /** JSON documents that are not the wire layout of T. **/
  wrongDocs: readonly string[];
  /** removeUnknownKeys refuses a union with object members in every mode: the case passes an identity instead. **/
  keepUnknownKeys?: boolean;
}

/** The factories each case calls in both call shapes, by result key. **/
const FACTORIES: Record<string, string> = {
  v: 'createValidateFn',
  e: 'createGetValidationErrorsFn',
  enc: 'createJsonEncoderFn',
  dec: 'createJsonDecoderFn',
  prep: 'createPrepareForJsonFn',
  rest: 'createRestoreFromJsonFn',
  ruk: 'createRemoveUnknownKeysFn',
  fmt: 'createFormatTransformFn',
};

// The harness: it feeds bad values to typed functions, so it is exempt from the keyword ban (it is not built code).
const RUNNER_TS = `declare const process: {stdout: {write(text: string): void}};

export interface Fns<T> {
  id: string;
  v: (v: T) => boolean;
  e: (v: T) => readonly unknown[];
  enc: (v: T) => string | undefined;
  dec: (s: string) => T;
  prep: (v: T) => unknown;
  rest: (w: never) => T;
  ruk: (v: T) => T;
  fmt: (v: T) => unknown;
}

/** A JSON-safe picture of any value, keeping what JSON would lose (Date, bigint, Map, Set, undefined). **/
export function show(x: unknown): unknown {
  if (x === undefined) return {$undefined: true};
  if (typeof x === 'bigint') return {$bigint: String(x)};
  if (x instanceof Date) return {$date: Number.isNaN(x.getTime()) ? 'invalid' : x.toISOString()};
  if (x instanceof Map) return {$map: [...x].map(([k, v]) => [show(k), show(v)])};
  if (x instanceof Set) return {$set: [...x].map(show)};
  if (Array.isArray(x)) return x.map(show);
  if (x !== null && typeof x === 'object') return Object.fromEntries(Object.entries(x).map(([k, v]) => [k, show(v)]));
  return x;
}

function attempt(fn: () => unknown): unknown {
  try {
    return show(fn());
  } catch (err) {
    return {$threw: err instanceof Error ? err.name : 'error'};
  }
}

function withExtra(x: unknown): unknown {
  const plain = x !== null && typeof x === 'object' && Object.getPrototypeOf(x) === Object.prototype;
  return plain ? {...(x as object), $extra: 1} : x;
}

export function run<T>(fns: Fns<T>, valid: readonly T[], invalid: readonly unknown[], wrongDocs: readonly string[]): unknown {
  const all = [...valid, ...invalid] as T[];
  const docs = valid.map((x) => fns.enc(x) ?? '');
  return {
    id: fns.id,
    verdicts: all.map((x) => fns.v(x)),
    errors: all.map((x) => show(fns.e(x))),
    docs,
    decoded: docs.map((d) => attempt(() => fns.dec(d))),
    prepared: valid.map((x) => JSON.stringify(fns.prep(x))),
    restored: valid.map((x) => attempt(() => fns.rest(JSON.parse(JSON.stringify(fns.prep(x))) as never))),
    stripped: valid.map((x) => attempt(() => fns.ruk(withExtra(x) as T))),
    formatted: valid.map((x) => attempt(() => fns.fmt(x))),
    wrongDocs: wrongDocs.map((d) => {
      try {
        return fns.v(fns.dec(d));
      } catch {
        return false;
      }
    }),
  };
}

export interface Results {
  static: unknown;
  value: unknown;
}

export function print(results: unknown): void {
  process.stdout.write('<<RT>>' + JSON.stringify(results) + '<<RT>>');
}
`;

/** A static build's JSON text in the tuple forms other builds send: `{i, v}` envelopes and `{k, v}` Map entries. **/
export function tupleWire(text: string): string {
  const isEntry = (item: unknown) =>
    item !== null &&
    typeof item === 'object' &&
    !Array.isArray(item) &&
    'k' in item &&
    Object.keys(item).every((key) => key === 'k' || key === 'v');
  const walk = (value: unknown): unknown => {
    if (Array.isArray(value)) {
      if (value.length !== 0 && value.every(isEntry))
        return value.map((entry: {k: unknown; v?: unknown}) => [walk(entry.k), walk(entry.v)]);
      return value.map(walk);
    }
    if (value === null || typeof value !== 'object') return value;
    const keys = Object.keys(value);
    const {i, v} = value as {i?: unknown; v?: unknown};
    if (keys.length === 2 && typeof i === 'string' && /^-?\d+$/.test(i) && 'v' in value) return [Number(i), walk(v)];
    return Object.fromEntries(Object.entries(value).map(([k, item]) => [k, walk(item)]));
  };
  return text === '' ? text : JSON.stringify(walk(JSON.parse(text)));
}

/** A run's results with its JSON texts in the tuple forms, to compare a static run with an emitMode both run. **/
export function withTupleWire(results: unknown): unknown {
  const {docs, prepared, ...rest} = results as {docs: string[]; prepared: string[]};
  return {...rest, docs: docs.map(tupleWire), prepared: prepared.map(tupleWire)};
}

function shapeFns(c: StaticCase, shape: 'static' | 'value'): string {
  const call = (factory: string): string => (shape === 'static' ? `${factory}<T>()` : `${factory}(first)`);
  const rows = Object.entries(FACTORIES).map(([key, factory]) =>
    key === 'ruk' && c.keepUnknownKeys ? 'ruk: (x: T): T => x' : `${key}: ${call(factory)}`
  );
  const id = shape === 'static' ? 'getRunTypeId<T>()' : 'getRunTypeId(first)';
  return `{id: ${id}, ${rows.join(', ')}}`;
}

function caseModule(c: StaticCase): string {
  const used = Object.entries(FACTORIES)
    .filter(([key]) => !(key === 'ruk' && c.keepUnknownKeys))
    .map(([, factory]) => factory);
  return `import {${[...used, 'getRunTypeId'].join(', ')}} from '@mionjs/run-types';
import {run, type Results} from '../runner.ts';
${c.source}
const valid: T[] = ${c.valid};
// A value of T itself: \`valid[0]!\` would drop a \`null\` member from the inferred type.
function pick(list: readonly T[]): T {
  for (const item of list) return item;
  throw new Error('no valid sample');
}
// Exported: once the value shape is rewritten to bare bindings, nothing else reads it.
export const first: T = pick(valid);
const invalid = ${c.invalid};
const wrongDocs = ${JSON.stringify(c.wrongDocs)};
export const result: Results = {
  static: run(${shapeFns(c, 'static')}, valid, invalid, wrongDocs),
  value: run(${shapeFns(c, 'value')}, valid, invalid, wrongDocs),
};
`;
}

/** Writes the project: one module per case, the runner and a main that prints every result. **/
export function writeStaticProject(dir: string, cases: readonly StaticCase[]): string {
  fs.mkdirSync(path.join(dir, 'src', 'cases'), {recursive: true});
  fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({name: '@acme/static-app', private: true, type: 'module'}));
  fs.writeFileSync(path.join(dir, 'tsconfig.json'), TSCONFIG);
  const scope = path.join(dir, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(path.resolve(__dirname, '../../../run-types'), path.join(scope, 'run-types'), 'dir');
  fs.writeFileSync(path.join(dir, 'src', 'runner.ts'), RUNNER_TS);
  for (const c of cases) fs.writeFileSync(path.join(dir, 'src', 'cases', `${c.name}.ts`), caseModule(c));
  const imports = cases.map(({name}) => `import {result as ${name}} from './cases/${name}.ts';`).join('\n');
  const names = cases.map(({name}) => name).join(', ');
  fs.writeFileSync(path.join(dir, 'src', 'main.ts'), `import {print} from './runner.ts';\n${imports}\nprint({${names}});\n`);
  return dir;
}

export function compileStatic(project: string, mode: 'static' | 'both' | 'ts', label: string): CliResult {
  const genDir = path.join(project, '.mion');
  return runCli(['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--emit-mode', mode], {label});
}

/** Runs `dist/main.<ext>` under plain node (type stripping for `.ts`) and returns what main printed. **/
export function runProject(project: string, ext: 'ts' | 'js'): Record<string, {static: unknown; value: unknown}> {
  const stdout = execFileSync(process.execPath, [path.join(project, 'dist', `main.${ext}`)], {cwd: project, encoding: 'utf8'});
  const payload = /<<RT>>(.*)<<RT>>/s.exec(stdout);
  if (!payload) throw new Error(`no result printed:\n${stdout}`);
  return JSON.parse(payload[1]) as Record<string, {static: unknown; value: unknown}>;
}

/** The `__rt_` names each call shape of a rewritten case file binds, in call order, or the leftover factory calls. **/
export function rewrittenBindings(text: string): {static: string[]; value: string[]; leftover: string[]} {
  const at = text.indexOf('value: run(');
  const names = (part: string): string[] => [...part.matchAll(/\b(?:v|e|enc|dec|prep|rest|ruk|fmt): (\w+)/g)].map((m) => m[1]!);
  const leftover = [...text.matchAll(/\b(create\w+Fn|getRunTypeId)\s*[<(]/g)].map((m) => m[1]!);
  return {static: names(text.slice(text.indexOf('static: run('), at)), value: names(text.slice(at)), leftover};
}

/** A pure fn helper module, under `pf/` of a static tree. **/
function isPureFnModule(file: string): boolean {
  return file.split(path.sep).includes('pf');
}

function isImportedName(sf: import('typescript').SourceFile, name: string): boolean {
  for (const stmt of sf.statements) {
    if (!ts.isImportDeclaration(stmt) || !stmt.importClause) continue;
    const clause = stmt.importClause;
    if (clause.name?.text === name) return true;
    const bindings = clause.namedBindings;
    if (bindings && ts.isNamespaceImport(bindings) && bindings.name.text === name) return true;
    if (bindings && ts.isNamedImports(bindings) && bindings.elements.some((el) => el.name.text === name)) return true;
  }
  return false;
}

function isAllowedCast(node: import('typescript').AsExpression): boolean {
  const target = node.type;
  if (target.kind === ts.SyntaxKind.NeverKeyword) return true;
  if (ts.isTupleTypeNode(target)) return true;
  return (
    ts.isTypeReferenceNode(target) &&
    ts.isIdentifier(target.typeName) &&
    target.typeName.text.startsWith('WP_') &&
    isJsonParse(node.expression)
  );
}

function isJsonParse(node: import('typescript').Node): boolean {
  return (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    ts.isIdentifier(node.expression.expression) &&
    node.expression.expression.text === 'JSON' &&
    node.expression.name.text === 'parse'
  );
}

function hasLooseTupleElement(type: import('typescript').TypeNode | undefined): boolean {
  if (!type) return false;
  if (ts.isTupleTypeNode(type))
    return type.elements.some(
      (el) =>
        ts.isOptionalTypeNode(el) ||
        ts.isRestTypeNode(el) ||
        (ts.isNamedTupleMember(el) && (!!el.questionToken || !!el.dotDotDotToken))
    );
  return false;
}

/**
 * Every rule a static module or a case file breaks, by file. The program gives `for in` and `Object.keys` the
 * declared type of their operand: listing keys of a type with named keys is a runtime-typed read.
 */
export function staticModuleViolations(files: readonly string[]): string[] {
  const program = ts.createProgram(files, {
    target: ts.ScriptTarget.ES2022,
    module: ts.ModuleKind.ESNext,
    moduleResolution: ts.ModuleResolutionKind.Bundler,
    allowImportingTsExtensions: true,
    noEmit: true,
    strict: true,
    skipLibCheck: true,
    types: [],
  });
  const checker = program.getTypeChecker();
  const out: string[] = [];
  const namedKeys = (node: import('typescript').Expression): boolean =>
    checker.getTypeAtLocation(node).getProperties().length > 0;
  for (const file of files) {
    const sf = program.getSourceFile(file);
    if (!sf) {
      out.push(`${file}: not parsed`);
      continue;
    }
    const fail = (node: import('typescript').Node, why: string): void => {
      const {line} = sf.getLineAndCharacterOfPosition(node.getStart(sf));
      out.push(
        `${path.basename(path.dirname(file))}/${path.basename(file)}:${line + 1}: ${why}: ${node.getText(sf).slice(0, 80)}`
      );
    };
    const visit = (node: import('typescript').Node): void => {
      if (node.kind === ts.SyntaxKind.AnyKeyword) fail(node, 'any keyword');
      if (node.kind === ts.SyntaxKind.UnknownKeyword) fail(node, 'unknown keyword');
      // A pure fn helper may catch (`new RegExp` throws): scriptc compiles `try` natively, pinned in static-emit-scriptc.
      if (ts.isTryStatement(node) && !isPureFnModule(file)) fail(node, 'try statement');
      if (ts.isIdentifier(node) && node.text === 'utl') fail(node, 'registry handle utl');
      if (ts.isPropertyAccessExpression(node)) {
        const name = node.name.text;
        if (name === 'getRT' || name === 'getPureFn' || name === 'usePureFn') fail(node, 'registry read');
        if (name === 'fn' && ts.isIdentifier(node.expression) && isImportedName(sf, node.expression.text))
          fail(node, 'fn call on an import');
      }
      if ((ts.isParameter(node) || ts.isVariableDeclaration(node)) && hasLooseTupleElement(node.type))
        fail(node, 'optional or rest tuple slot');
      if (ts.isFunctionLike(node) && hasLooseTupleElement(node.type)) fail(node, 'optional or rest tuple slot in a return type');
      if (ts.isVariableStatement(node) && node.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword)) {
        for (const decl of node.declarationList.declarations) {
          if (decl.initializer && ts.isArrayLiteralExpression(decl.initializer)) fail(decl, 'exported array literal');
        }
      }
      if (ts.isAsExpression(node) && !isAllowedCast(node)) fail(node, 'cast outside the allowed forms');
      if (isJsonParse(node) && !(ts.isAsExpression(node.parent) && isAllowedCast(node.parent)))
        fail(node, 'JSON.parse without as WP_');
      if (ts.isForInStatement(node) && namedKeys(node.expression)) fail(node, 'for in over named keys');
      if (
        ts.isCallExpression(node) &&
        ts.isPropertyAccessExpression(node.expression) &&
        ts.isIdentifier(node.expression.expression) &&
        node.expression.expression.text === 'Object' &&
        node.expression.name.text === 'keys' &&
        node.arguments[0] &&
        namedKeys(node.arguments[0])
      ) {
        fail(node, 'Object.keys over named keys');
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return out;
}

/** Every `.ts` file under dir outside node_modules, sorted, absolute. **/
export function tsFilesUnder(dir: string): string[] {
  if (!fs.existsSync(dir)) return [];
  return (fs.readdirSync(dir, {recursive: true}) as string[])
    .filter((name) => name.endsWith('.ts') && !name.split(path.sep).includes('node_modules'))
    .map((name) => path.join(dir, name))
    .sort();
}

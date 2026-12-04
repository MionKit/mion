// The shared suites in emitMode static: each suite file keeps only the thunks a static build has, compiles in a static
// resolver session, and each case's static functions answer as the same case's normal ones on its own samples. A type
// a static build refuses is pinned with its code; the written files pass the SE1 shape scan, strict tsc and the lean
// check (every file and export reached from a root).
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import ts from 'typescript';
import {afterAll, beforeAll, describe, expect, it} from 'vitest';
import {hasBinary, MARKER_PACKAGE_OVERLAY, TEMPORAL_DTS} from '../../../../devtools/test/helpers/inline.ts';
import {staticModuleViolations, tsFilesUnder, tupleWire} from '../../../../devtools/test/helpers/staticEmit.ts';
import {strictestTypeCheck} from '../../../../devtools/test/helpers/typedEmit.ts';
import {Severity, type Diagnostic, type Site} from '../../../../devtools/src/core/protocol.ts';
import {openClient} from '../../fuzz/type/typeFuzzHarness.ts';
import {onDisk} from '../../fuzz/type/typedEmitStatic.ts';
import type {ValidationCase} from '../validation/types.ts';
import type {SerializationCase} from '../serialization/types.ts';
import type {CircularGuardSerializationCase, CircularGuardValidationCase} from '../../util/circularGuardAsserts.ts';

const PACKAGE_ROOT = path.resolve(__dirname, '../../..');
const REPO_ROOT = path.resolve(PACKAGE_ROOT, '../..');

/** The thunks a static build has, by suite kind; every other thunk of a case is blanked before the build. **/
const STATIC_THUNKS = {
  validation: ['validate', 'getValidationErrors'],
  serialization: ['cloneEncoder', 'cloneDecoder'],
} as const;

type SuiteKind = keyof typeof STATIC_THUNKS;
type Thunk = (typeof STATIC_THUNKS)[SuiteKind][number];
type StaticFn = (...args: never[]) => unknown;

/** One suite file run in static mode: its source path from the package root and its case table. **/
export interface StaticSuiteFile {
  kind: SuiteKind;
  /** The suite module, e.g. `test/suites/validation/Atomic.ts`. **/
  file: string;
  cases: Record<string, ValidationCase | CircularGuardValidationCase | SerializationCase | CircularGuardSerializationCase>;
}

/** One case's static build: its functions, or the refusal codes the build reported. **/
interface BuiltCase {
  fns: Partial<Record<Thunk, StaticFn>>;
  codes: string[];
}

/** One suite file's static build: its cases, refusals outside any case, and the root module of each site. **/
interface SuiteBuild {
  built: Record<string, BuiltCase>;
  stray: string[];
  roots: string[];
}

/** A pruned suite source: the text, and each kept thunk's case and span. **/
interface PrunedSuite {
  text: string;
  thunks: {caseKey: string; thunk: Thunk; start: number; end: number; startLine: number; endLine: number}[];
}

/** Blanks every case thunk a static build has no form for, and every thunk of a dropped case, keeping data thunks. **/
export function pruneSuite(
  source: string,
  kind: SuiteKind,
  caseKeys: readonly string[],
  drop: ReadonlySet<string> = new Set()
): PrunedSuite {
  const file = ts.createSourceFile('suite.ts', source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const keep: readonly string[] = STATIC_THUNKS[kind];
  const wanted = new Set(caseKeys);
  const edits: {start: number; end: number}[] = [];
  const found: {caseKey: string; thunk: Thunk; node: ts.Node}[] = [];
  const visitCase = (caseKey: string, literal: ts.ObjectLiteralExpression) => {
    for (const member of literal.properties) {
      if (!ts.isPropertyAssignment(member) || !member.name) continue;
      const name = member.name.getText(file);
      const init = member.initializer;
      if (!ts.isArrowFunction(init) && !ts.isFunctionExpression(init)) continue;
      if (keep.includes(name) && !drop.has(caseKey)) found.push({caseKey, thunk: name as Thunk, node: init});
      else if (!isDataThunk(init, file)) edits.push({start: init.getStart(file), end: init.getEnd()});
    }
  };
  const visit = (node: ts.Node): void => {
    if (ts.isPropertyAssignment(node) && ts.isObjectLiteralExpression(node.initializer)) {
      const key = node.name.getText(file).replace(/^['"]|['"]$/g, '');
      if (wanted.has(key) && node.initializer.properties.some((p) => p.name?.getText(file) === 'title')) {
        visitCase(key, node.initializer);
        return;
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  let text = source;
  for (const edit of edits.sort((a, b) => b.start - a.start))
    text = text.slice(0, edit.start) + '(() => null as never)' + text.slice(edit.end);
  // Spans are read again from the pruned text, where sites are reported.
  const pruned = ts.createSourceFile('suite.ts', text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const thunks: PrunedSuite['thunks'] = [];
  const shift = (pos: number) =>
    pos - edits.filter((edit) => edit.end <= pos).reduce((sum, e) => sum + (e.end - e.start - 21), 0);
  for (const {caseKey, thunk, node} of found) {
    const start = shift(node.getStart(file));
    const end = shift(node.getEnd());
    thunks.push({
      caseKey,
      thunk,
      start,
      end,
      startLine: pruned.getLineAndCharacterOfPosition(start).line + 1,
      endLine: pruned.getLineAndCharacterOfPosition(end).line + 1,
    });
  }
  return {text, thunks};
}

/** A data thunk builds sample values, no function: a call to a `create…Fn` or a wrapper marks a function thunk. **/
function isDataThunk(node: ts.Node, file: ts.SourceFile): boolean {
  const text = node.getText(file);
  return !/\b(create\w+Fn|deserialize\w+|createStandardSchema|createMockDataFn|override\w+)\s*[<(]/.test(text);
}

/** The relative import closure of a file, by repo-relative path, read from disk. **/
function importClosure(entry: string, into: Record<string, string>): void {
  const queue = [entry];
  while (queue.length) {
    const abs = queue.pop()!;
    const key = path.relative(REPO_ROOT, abs);
    if (into[key] !== undefined) continue;
    const text = fs.readFileSync(abs, 'utf8');
    into[key] = text;
    for (const match of text.matchAll(/(?:from|import)\s+['"](\.{1,2}\/[^'"]+)['"]/g))
      queue.push(path.resolve(path.dirname(abs), match[1]!));
  }
}

/** UTF-8 byte offset of each char offset: sites report byte positions. **/
function charOffset(text: string, bytePos: number): number {
  return Buffer.from(text, 'utf8').subarray(0, bytePos).toString('utf8').length;
}

/** Builds one suite file in static mode, its dropped cases left out, and writes its modules under dir. **/
async function buildSuite(
  client: ReturnType<typeof openClient>,
  suite: StaticSuiteFile,
  dir: string,
  drop: ReadonlySet<string>
): Promise<SuiteBuild> {
  const abs = path.join(PACKAGE_ROOT, suite.file);
  const pruned = pruneSuite(fs.readFileSync(abs, 'utf8'), suite.kind, Object.keys(suite.cases), drop);
  const sources: Record<string, string> = {...MARKER_PACKAGE_OVERLAY, 'temporal.d.ts': TEMPORAL_DTS};
  importClosure(abs, sources);
  const key = path.relative(REPO_ROOT, abs);
  sources[key] = pruned.text;
  await client.setSources(sources);
  const resp = await client.scanFiles([key], {includeEntryModules: true});
  const modules = resp.entryModules ?? {};
  for (const [name, text] of Object.entries(modules)) {
    const out = path.join(dir, `${name}.ts`);
    fs.mkdirSync(path.dirname(out), {recursive: true});
    fs.writeFileSync(out, onDisk(name, text));
  }
  const built: Record<string, BuiltCase> = {};
  for (const caseKey of Object.keys(suite.cases)) built[caseKey] = {fns: {}, codes: []};
  const stray: string[] = [];
  const roots: string[] = [];
  const caseAt = (line: number) => pruned.thunks.find((t) => line >= t.startLine && line <= t.endLine);
  for (const diag of (resp.diagnostics ?? []) as Diagnostic[]) {
    if (diag.severity !== Severity.Error) continue;
    const at = caseAt(diag.site.startLine);
    if (at) built[at.caseKey]!.codes.push(diag.code);
    else stray.push(`${diag.code} at line ${diag.site.startLine}: ${(diag.args ?? []).join(', ')}`);
  }
  for (const site of resp.sites as Site[]) {
    const pos = charOffset(pruned.text, site.pos);
    const at = pruned.thunks.find((t) => pos >= t.start && pos <= t.end);
    if (!at || !site.fnId) continue;
    const name = `${site.fnId}_${site.id}`;
    if (modules[name] === undefined) continue;
    roots.push(`${name}.ts`);
    const loaded = (await import(pathToFileURL(path.join(dir, `${name}.ts`)).href)) as Record<string, StaticFn>;
    built[at.caseKey]!.fns[at.thunk] = loaded[`__rt_${name}`];
  }
  for (const entry of Object.values(built)) entry.codes = [...new Set(entry.codes)].sort();
  return {built, stray, roots};
}

/** A thunk's function, or why there is none: `'not-supported'` or a thunk that throws. **/
function normalFn(caseValue: StaticSuiteFile['cases'][string], thunk: Thunk): StaticFn | 'none' {
  const value = (caseValue as unknown as Record<string, unknown>)[thunk];
  if (typeof value !== 'function') return 'none';
  return (value as () => StaticFn)();
}

function show(value: unknown): string {
  try {
    return (
      JSON.stringify(value, (_key, item) =>
        typeof item === 'bigint'
          ? `${item}n`
          : item instanceof Map
            ? {map: [...item]}
            : item instanceof Set
              ? {set: [...item]}
              : item
      )?.slice(0, 300) ?? String(value)
    );
  } catch {
    return String(value);
  }
}

/** Calls fn, a throw read as its message. **/
function attempt(fn: () => unknown): {value?: unknown; threw?: string} {
  try {
    return {value: fn()};
  } catch (err) {
    return {threw: (err as Error).message};
  }
}

/** Every case of one suite file against its static build; `refused` pins each refused case's codes. **/
function checkCase(suite: StaticSuiteFile, caseKey: string, built: BuiltCase): void {
  const caseValue = suite.cases[caseKey]!;
  if (suite.kind === 'validation') {
    const c = caseValue as ValidationCase | CircularGuardValidationCase;
    // A circular guard case checks one value, a cyclic graph or its acyclic control.
    const values = 'getSamples' in c ? [...c.getSamples().valid, ...c.getSamples().invalid] : [c.getValue()];
    const validate = normalFn(c, 'validate');
    if (validate !== 'none') {
      const fn = built.fns.validate as (value: unknown) => boolean;
      expect(fn, 'no static validate').toBeTypeOf('function');
      for (const value of values) expect(fn(value), `validate ${show(value)}`).toBe((validate as (v: unknown) => boolean)(value));
    }
    const errors = normalFn(c, 'getValidationErrors');
    if (errors !== 'none') {
      const fn = built.fns.getValidationErrors as (value: unknown) => unknown;
      expect(fn, 'no static getValidationErrors').toBeTypeOf('function');
      for (const value of values) expect(fn(value), `errors ${show(value)}`).toEqual((errors as (v: unknown) => unknown)(value));
    }
    return;
  }
  const c = caseValue as SerializationCase;
  const encode = normalFn(c, 'cloneEncoder') as (value: unknown) => string;
  const decode = normalFn(c, 'cloneDecoder') as (json: string) => unknown;
  const staticEncode = built.fns.cloneEncoder as (value: unknown) => string;
  const staticDecode = built.fns.cloneDecoder as (json: string) => unknown;
  expect(staticEncode, 'no static encoder').toBeTypeOf('function');
  expect(staticDecode, 'no static decoder').toBeTypeOf('function');
  for (const value of c.getTestData().values) {
    const want = attempt(() => encode(value));
    const got = attempt(() => staticEncode(value));
    expect(got.threw !== undefined, `encoder throws for ${show(value)}: ${got.threw} / ${want.threw}`).toBe(
      want.threw !== undefined
    );
    if (want.threw !== undefined) continue;
    const document = got.value as string;
    expect(tupleWire(document), `document of ${show(value)}`).toEqual(tupleWire(want.value as string));
    const wantValue = attempt(() => decode(want.value as string));
    const gotValue = attempt(() => staticDecode(document));
    expect(gotValue.threw, `decoder throws for ${document}`).toBe(wantValue.threw);
    expect(gotValue.value, `decoded ${document}`).toEqual(wantValue.value);
  }
}

/** Every written file reached from a root by imports, every export imported, read in its own file, or a root. **/
export function leanViolations(dir: string, roots: readonly string[]): string[] {
  const files = tsFilesUnder(dir).map((file) => path.relative(dir, file));
  const imports = new Map<string, Set<string>>();
  const seen = new Set<string>();
  const queue = [...roots];
  while (queue.length) {
    const file = queue.pop()!;
    if (seen.has(file)) continue;
    seen.add(file);
    const text = fs.readFileSync(path.join(dir, file), 'utf8');
    for (const match of text.matchAll(/import (?:type )?\{([^}]*)\} from '(\.[^']+)'/g)) {
      const target = path.normalize(path.join(path.dirname(file), match[2]!));
      const names = imports.get(target) ?? new Set<string>();
      for (const name of match[1]!.split(',')) names.add(name.trim().split(/\s+as\s+/)[0]!);
      imports.set(target, names);
      queue.push(target);
    }
  }
  const out: string[] = [];
  for (const file of files) {
    if (!seen.has(file)) {
      out.push(`${file}: no root reaches it`);
      continue;
    }
    if (roots.includes(file)) continue;
    const text = fs.readFileSync(path.join(dir, file), 'utf8');
    for (const match of text.matchAll(/export (?:type|function|const|interface) ([\w$]+)/g)) {
      const usedHere = text.split(new RegExp(`\\b${match[1]!.replace(/\$/g, '\\$')}\\b`)).length > 2;
      if (!imports.get(file)?.has(match[1]!) && !usedHere) out.push(`${file}: ${match[1]} is exported, no module imports it`);
    }
  }
  return out;
}

/** A category's switches: jsonChecks false leaves its serialization suites unbuilt, each shown as a skipped test. **/
export interface StaticSuiteOpts {
  jsonChecks?: boolean;
}

/** Registers one category: each suite file's cases in static mode, then the shape, type and lean checks. **/
export function describeStaticSuites(
  title: string,
  allSuites: readonly StaticSuiteFile[],
  refused: Record<string, string[]>,
  {jsonChecks = true}: StaticSuiteOpts = {}
): void {
  const suites = allSuites.filter((suite) => jsonChecks || suite.kind !== 'serialization');
  const suffix = jsonChecks ? '' : ' (encode / decode checks off)';
  (hasBinary() ? describe : describe.skip)(`static / ${title}${suffix}`, () => {
    for (const suite of allSuites) {
      if (!suites.includes(suite)) it.skip(`${suite.file}: encode / decode checks off`, () => {});
    }
    if (suites.length === 0) return;

    const runDir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-static-suite-'));
    const builds: Record<string, SuiteBuild> = {};
    let client: ReturnType<typeof openClient> | undefined;

    beforeAll(async () => {
      const scope = path.join(runDir, 'node_modules', '@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
      client = openClient('static');
      for (const suite of suites) {
        // The first build finds the refused cases; the second, without them, is the build a user could ship.
        const first = await buildSuite(client, suite, path.join(runDir, 'refused', suite.file.replace(/\W/g, '_')), new Set());
        const drop = new Set(Object.keys(first.built).filter((caseKey) => first.built[caseKey]!.codes.length));
        const shipped = await buildSuite(client, suite, path.join(runDir, 'shipped', suite.file.replace(/\W/g, '_')), drop);
        for (const caseKey of drop) shipped.built[caseKey] = first.built[caseKey]!;
        builds[suite.file] = shipped;
      }
      fs.rmSync(path.join(runDir, 'refused'), {recursive: true, force: true});
    }, 300_000);

    afterAll(() => {
      client?.close();
      fs.rmSync(runDir, {recursive: true, force: true});
    });

    for (const suite of suites) {
      describe(suite.file, () => {
        it('no refusal outside a case', () => expect(builds[suite.file]!.stray).toEqual([]));
        for (const caseKey of Object.keys(suite.cases)) {
          const pinned = refused[`${suite.file}#${caseKey}`];
          const label = pinned ? `${caseKey} (refused: ${pinned.join(', ')})` : caseKey;
          it(label, () => {
            const built = builds[suite.file]!.built[caseKey]!;
            if (pinned) {
              expect(built.codes).toEqual(pinned);
              return;
            }
            expect(built.codes, 'static refusals').toEqual([]);
            checkCase(suite, caseKey, built);
          });
        }
      });
    }

    it('every written module passes the SE1 shape scan', () => {
      const files = tsFilesUnder(path.join(runDir, 'shipped'));
      expect(staticModuleViolations(files)).toEqual([]);
    });

    it('every written module type-checks strictly', () => {
      // A category whose every case is refused ships no module, and tsc takes no empty input.
      if (tsFilesUnder(path.join(runDir, 'shipped')).length === 0) return;
      const output = strictestTypeCheck(runDir, ['shipped/**/*.ts']);
      expect(output.split('\n').filter((line) => /error TS\d+/.test(line))).toEqual([]);
    });

    it('every written file and export is reached from a requested function', () => {
      const out: string[] = [];
      for (const suite of suites) {
        const dir = path.join(runDir, 'shipped', suite.file.replace(/\W/g, '_'));
        out.push(...leanViolations(dir, builds[suite.file]!.roots).map((line) => `${suite.file}: ${line}`));
      }
      expect(out).toEqual([]);
    });
  });
}

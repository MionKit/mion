// `miondevx core behaviour-compare` end to end on a few types.
import {describe, expect, it} from 'vitest';
import {spawnSync} from 'node:child_process';
import {appendFileSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
// @ts-expect-error untyped .mjs
import {checkBehaviour, compareBehaviour} from '../../../scripts/core/behaviour-compare.mjs';
// @ts-expect-error untyped .mjs
import {NoBaseError} from '../../../scripts/lib/mion-binaries.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const HEAD_BIN = join(REPO_ROOT, 'mion-bin/mion');
const TARGET = 'template';
const TYPES = [TARGET, 'temporal_root', 'object_keyword'];

interface Difference {
  type: string;
  sites: {site: string; variants: string[]; example?: {input: string; base: string; head: string}}[];
}

type Edit = (dir: string) => void;
type Result = {differences: Difference[]; exitCode: number; line: string};
const OPTIONS = {variants: ['functions'], types: 1, only: TYPES};

/** The base is the untouched head binary; `edit` changes what the other side's compile wrote. **/
const compareWith = (edit?: Edit): Promise<Result> =>
  compareBehaviour({...OPTIONS, base: {name: 'base', bin: HEAD_BIN}, head: {name: 'head', bin: HEAD_BIN, edit}});

/** Wraps every function of the target type: `body` answers for `fn` called with `input`. **/
const wrapAll =
  (body: string): Edit =>
  (dir) =>
    appendFileSync(
      join(dir, 'out', `${TARGET}.js`),
      `\nsites.forEach((build, at) => (sites[at] = () => { const fn = build(); return Object.defineProperty((input) => { ${body} }, 'name', {value: fn.name}); }));\n`
    );

const parse = (file: string): ts.SourceFile =>
  ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
const print = (source: ts.SourceFile): string => ts.createPrinter({removeComments: true}).printFile(source);

/** The generated file of one factory call of the target type, found through the call's own import. **/
function generatedFile(dir: string, factory: string): string {
  const module = join(dir, 'out', `${TARGET}.js`);
  const source = parse(module);
  const imports = new Map<string, string>();
  let entry: string | undefined;
  const visit = (node: ts.Node): void => {
    if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier)) {
      const names = node.importClause?.namedBindings;
      if (names && ts.isNamedImports(names))
        for (const {name} of names.elements) imports.set(name.text, node.moduleSpecifier.text);
    }
    if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === factory) {
      const last = node.arguments[node.arguments.length - 1];
      if (last && ts.isIdentifier(last)) entry ??= last.text;
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return resolve(dirname(module), imports.get(entry!)!);
}

function changeFirst(file: string, change: (node: ts.Node) => ts.Node | undefined): void {
  let changed = false;
  const {transformed} = ts.transform(parse(file), [
    (context) => (source) => {
      const visit = (node: ts.Node): ts.Node => {
        const replaced = changed ? undefined : change(node);
        if (!replaced) return ts.visitEachChild(node, visit, context);
        changed = true;
        return replaced;
      };
      return ts.visitNode(source, visit) as ts.SourceFile;
    },
  ]);
  expect(changed).toBe(true);
  writeFileSync(file, print(transformed[0] as ts.SourceFile));
}

const {factory} = ts;
const siteOf = (difference: Difference | undefined, site: string) => difference?.sites.find((entry) => entry.site === site);

describe('behaviour-compare command', () => {
  it('finds a flipped check in a validator, and names the type, the function and the value', async () => {
    const flip = (node: ts.Node): ts.Node | undefined =>
      ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsEqualsEqualsToken
        ? factory.createBinaryExpression(node.left, ts.SyntaxKind.ExclamationEqualsEqualsToken, node.right)
        : undefined;
    const result = await compareWith((dir) => changeFirst(generatedFile(dir, 'createValidateFn'), flip));
    expect(result.exitCode).toBe(1);
    expect(result.differences.map(({type}) => type)).toEqual([TARGET]);
    const validate = siteOf(result.differences[0], 'validate');
    expect(validate?.variants).toEqual(['functions']);
    expect(validate?.example?.base).not.toBe(validate?.example?.head);
    expect(validate?.example?.input).toEqual(expect.any(String));
  }, 60_000);

  it('finds a changed error path in a parser', async () => {
    const rename = (node: ts.Node): ts.Node | undefined =>
      ts.isStringLiteral(node) && node.text.startsWith('$.') ? factory.createStringLiteral('$.planted') : undefined;
    const result = await compareWith((dir) => changeFirst(generatedFile(dir, 'createParseFn'), rename));
    expect(result.exitCode).toBe(1);
    expect(result.differences.map(({type}) => type)).toEqual([TARGET]);
    expect(siteOf(result.differences[0], 'parse:clone')?.example?.head).toContain('$.planted');
  }, 60_000);

  it.each([
    ['a key written into the input', 'if (input?.constructor === Object) input.planted = 1; return fn(input);', 'input now'],
    ['a copy returned for the input', 'const out = fn(input); return out === input && out?.id ? {...out} : out;', 'user-'],
    ['a key left on every object', 'Object.prototype.planted = 1; return fn(input);', 'planted'],
  ])(
    'finds %s',
    async (_name, body, shown) => {
      const {exitCode, differences} = await compareWith(wrapAll(body));
      expect(exitCode).toBe(1);
      expect(differences.map(({type}) => type)).toEqual([TARGET]);
      expect(differences[0].sites.some(({example}) => example?.head.includes(shown))).toBe(true);
    },
    60_000
  );

  it('finds the same functions printed another way to be the same', async () => {
    let reprinted = 0;
    const result = await compareWith((dir) => {
      const types = join(dir, 'gen/types');
      for (const name of readdirSync(types).filter((name) => name.endsWith('.js'))) {
        const file = join(types, name);
        const text = print(parse(file));
        if (text !== readFileSync(file, 'utf8')) reprinted++;
        writeFileSync(file, text);
      }
    });
    expect(reprinted).toBeGreaterThan(50);
    expect(result.differences).toEqual([]);
    expect(result.exitCode).toBe(0);
  }, 60_000);
});

describe('behaviour-compare when a side does not work', () => {
  const breakModule: Edit = (dir) => appendFileSync(join(dir, 'out', `${TARGET}.js`), "\nthrow new Error('planted');\n");
  const check = (options: object): Promise<Result> =>
    checkBehaviour({...OPTIONS, only: [TARGET], head: {name: 'head', bin: HEAD_BIN}, ...options});
  const noBase = () => {
    throw new NoBaseError('base pins another compiler');
  };
  /** Not a compiler, so it writes no module. **/
  const brokenBase = () => ({name: 'base', bin: process.execPath});

  it.each([
    ['cannot be built', noBase, 'base pins another compiler'],
    ['does not run', brokenBase, 'base: compiling functions'],
  ])(
    'a base that %s fails, and passes when the change is meant and the head works alone',
    async (_name, findBase, reason) => {
      await expect(check({findBase})).rejects.toThrow(reason);
      const {exitCode, line} = await check({findBase, accepted: true});
      expect(exitCode).toBe(0);
      expect(line).toMatch(/^NOT COMPARED: base.*The head alone: SAME/s);
    },
    60_000
  );

  it('a head that does not run fails, also when the change is meant', async () => {
    const head = {name: 'head', bin: HEAD_BIN, edit: breakModule};
    const base = {name: 'base', bin: HEAD_BIN};
    const planted = `1 types did not run, first ${TARGET}: Error: planted`;
    await expect(check({head, accepted: true, findBase: () => base})).rejects.toThrow(`head: functions: ${planted}`);
    // Broken the same way on both sides, and with no base at all.
    await expect(check({head, accepted: true, findBase: () => ({...base, edit: breakModule})})).rejects.toThrow('head: ');
    await expect(check({head, accepted: true, findBase: noBase})).rejects.toThrow(planted);
  }, 60_000);

  it('a function that takes all memory names its type, and how to run that type again', async () => {
    const grow = wrapAll('const kept = []; for (;;) kept.push(new Array(1e6).fill(input));');
    const run = compareWith(grow);
    await expect(run).rejects.toThrow(/head: running functions used more than \d+ MB of memory at template\ntype T = /);
    await expect(run).rejects.toThrow(`--types 1 --type ${TARGET}`);
  }, 60_000);

  it('a base module that does not run is a difference with its reason', async () => {
    const {exitCode, differences} = await check({findBase: () => ({name: 'base', bin: HEAD_BIN, edit: breakModule})});
    expect(exitCode).toBe(1);
    expect(siteOf(differences[0], 'running the module')?.example?.base).toContain('Error: planted');
  }, 60_000);
});

describe('behaviour-compare flags', () => {
  const command = (...args: string[]) =>
    spawnSync(process.execPath, ['scripts/core/behaviour-compare.mjs', ...args], {cwd: REPO_ROOT, encoding: 'utf8'});

  it('finds head against head the same', () => {
    const dir = mkdtempSync(join(tmpdir(), 'behaviour-summary-'));
    try {
      const summary = join(dir, 'summary.md');
      // t0 is drawn at random, t4 is one that holds itself; the TypeScript variant takes another way into Node.
      const run = command(
        '--self-check',
        '--variant',
        'ts',
        '--types',
        '5',
        '--type',
        't0',
        '--type',
        't4',
        '--summary',
        summary
      );
      expect(run.status, run.stdout + run.stderr).toBe(0);
      expect(run.stdout).toContain('SAME (self-check: head against head): 2 types');
      expect(readFileSync(summary, 'utf8')).toMatch(/^### behaviour-compare\n\nSAME/);
      expect(command('--base', 'no-such-ref', '--summary', summary).status).toBe(2);
      expect(readFileSync(summary, 'utf8')).toContain('TOOL ERROR: git merge-base no-such-ref');
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  }, 60_000);

  it.each([['--variant', 'nope'], ['--types', '0'], ['--jobs', 'x'], ['--self-check', '--type', 'nope'], ['stray']])(
    '%s %s %s is one usage line, exit 2, which never means DIFFERENT',
    (...args) => {
      const run = command(...args);
      expect(run.status).toBe(2);
      expect(run.stderr).toMatch(/^behaviour-compare: .+\. Flags: --base <ref>, .*--list\n$/);
    }
  );
});

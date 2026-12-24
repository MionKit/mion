// `miondevx core behaviour-compare` end to end on three types: head against head is the same, a change planted in the
// generated functions is found and named, and the same functions printed another way are the same.
import {describe, expect, it} from 'vitest';
import {spawnSync} from 'node:child_process';
import {readFileSync, readdirSync, writeFileSync} from 'node:fs';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
// @ts-expect-error untyped .mjs
import {compareBehaviour} from '../../../scripts/core/behaviour-compare.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const HEAD_BIN = join(REPO_ROOT, 'mion-bin/mion');
const TARGET = 'template';
const TYPES = [TARGET, 'temporal_root', 'object_keyword'];

interface Difference {
  type: string;
  sites: {site: string; variants: string[]; example?: {input: string; base: string; head: string}}[];
}

/** The base is the untouched head binary; `edit` changes what the other side's compile wrote. **/
const compareWith = (edit?: (dir: string) => void): Promise<{differences: Difference[]; exitCode: number; line: string}> =>
  compareBehaviour({
    sides: [
      {name: 'base', bin: HEAD_BIN},
      {name: 'head', bin: HEAD_BIN, edit},
    ],
    variants: ['functions'],
    types: 1,
    only: TYPES,
  });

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

/** Replaces the first node `change` answers for, and says so when there is none. **/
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

describe('behaviour-compare flags', () => {
  const command = (...args: string[]) =>
    spawnSync(process.execPath, ['scripts/core/behaviour-compare.mjs', ...args], {cwd: REPO_ROOT, encoding: 'utf8'});

  it('finds head against head the same', () => {
    const run = command('--self-check', '--variant', 'code', '--type', TARGET);
    expect(run.status, run.stdout + run.stderr).toBe(0);
    expect(run.stdout).toContain('SAME (self-check: head against head)');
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

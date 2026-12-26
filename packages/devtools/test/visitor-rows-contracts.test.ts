// Every TS walk named `...Visitor` has a row test: a `describe('<name> every kind has a row', ...)` somewhere under
// packages/*/src or packages/*/test, or an entry in the exemption list below with what the walk is. Typecheck
// already fails a walk that misses a kind; a row test is what catches a kind given the wrong answer.
// One-node helpers that list every kind under another name (`kindMatchesValue`, `negativeFor`, the runtime mock
// generator's) are not `...Visitor`s, so this test does not require rows for them.

import {describe, it, expect} from 'vitest';
import ts from 'typescript';
import {readdirSync, readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {dirname, join, relative, resolve} from 'node:path';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const ROW_SUFFIX = ' every kind has a row';
const SKIPPED_DIRS = new Set(['node_modules', 'dist', 'go-generated', 'third_party']);

interface Exemption {
  file: string;
  name: string;
  reason: string;
}

const EXEMPT: readonly Exemption[] = [
  {
    file: 'packages/run-types/src/mocking/mockType.ts',
    name: 'mockVisitor',
    reason: 'runtime mock generator, replaced by generated mocks',
  },
  {
    file: 'packages/run-types/src/mocking/childMatch.ts',
    name: 'childMatchVisitor',
    reason: 'runtime mock generator, replaced by generated mocks',
  },
  {
    file: 'packages/private-examples/src/guide/runtype-walk.ts',
    name: 'describeVisitor',
    reason: 'docs sample in a package with no test runner; typecheck proves every kind is listed',
  },
];

interface SourceFacts {
  /** Every named function (declarations and `const` function values, closures included), by name. */
  functions: Map<string, string[]>;
  /** The walk name each row `describe` names, with its file. */
  rows: {name: string; file: string}[];
}

/** Reads function names and row `describe` titles from TS sources through the TypeScript parser. */
function collectFacts(sources: readonly {file: string; text: string}[]): SourceFacts {
  const functions = new Map<string, string[]>();
  const rows: {name: string; file: string}[] = [];
  const addFunction = (name: string, file: string) => functions.set(name, [...(functions.get(name) ?? []), file]);
  for (const {file, text} of sources) {
    const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
    const visit = (node: ts.Node): void => {
      if (ts.isFunctionDeclaration(node) && node.name) addFunction(node.name.text, file);
      if (
        ts.isVariableDeclaration(node) &&
        ts.isIdentifier(node.name) &&
        node.initializer &&
        (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer))
      )
        addFunction(node.name.text, file);
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === 'describe') {
        const [title] = node.arguments;
        if (title && ts.isStringLiteralLike(title) && title.text.endsWith(ROW_SUFFIX))
          rows.push({name: title.text.slice(0, -ROW_SUFFIX.length), file});
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  }
  return {functions, rows};
}

/** Every broken link between visitors, row tests and exemptions. */
function visitorRowProblems(facts: SourceFacts, exempt: readonly Exemption[]): string[] {
  const problems: string[] = [];
  const rowNames = new Set(facts.rows.map((row) => row.name));
  for (const [name, files] of facts.functions) {
    if (!name.endsWith('Visitor')) continue;
    for (const file of files) {
      const isExempt = exempt.some((entry) => entry.name === name && entry.file === file);
      if (!isExempt && !rowNames.has(name)) problems.push(`${file}: ${name} has no '${name}${ROW_SUFFIX}' describe`);
    }
  }
  for (const row of facts.rows)
    if (!facts.functions.has(row.name)) problems.push(`${row.file}: the row describe names ${row.name}, which does not exist`);
  for (const entry of exempt) {
    if (!(facts.functions.get(entry.name) ?? []).includes(entry.file))
      problems.push(`exemption ${entry.name} (${entry.file}) names a function that does not exist: remove the entry`);
    if (rowNames.has(entry.name)) problems.push(`exemption ${entry.name} also has a row describe: keep one`);
    if (entry.reason.trim() === '') problems.push(`exemption ${entry.name} gives no reason`);
  }
  return problems;
}

function packageSources(): {file: string; text: string}[] {
  const out: {file: string; text: string}[] = [];
  const walk = (dir: string): void => {
    for (const entry of readdirSync(dir, {withFileTypes: true})) {
      if (entry.name.startsWith('.') || SKIPPED_DIRS.has(entry.name)) continue;
      const full = join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else if (entry.name.endsWith('.ts') && !entry.name.endsWith('.d.ts'))
        out.push({file: relative(REPO_ROOT, full), text: readFileSync(full, 'utf8')});
    }
  };
  const packagesDir = join(REPO_ROOT, 'packages');
  for (const pkg of readdirSync(packagesDir, {withFileTypes: true})) {
    if (!pkg.isDirectory()) continue;
    for (const part of ['src', 'test']) {
      const dir = join(packagesDir, pkg.name, part);
      try {
        walk(dir);
      } catch (err) {
        if ((err as NodeJS.ErrnoException).code !== 'ENOENT') throw err;
      }
    }
  }
  return out;
}

describe('visitor rows contract', () => {
  it('every TS ...Visitor has a row test or a reasoned exemption, and every row and exemption names a real function', () => {
    expect(visitorRowProblems(collectFacts(packageSources()), EXEMPT)).toEqual([]);
  }, 60_000);

  describe('fails on a broken link', () => {
    const rowFile = (name: string) => ({file: 'r.test.ts', text: `describe('${name}${ROW_SUFFIX}', () => {});`});
    it('a visitor with no row', () => {
      const facts = collectFacts([{file: 'a.ts', text: 'function plantedVisitor() {}\nconst innerVisitor = () => 1;'}]);
      expect(visitorRowProblems(facts, [])).toEqual([
        "a.ts: plantedVisitor has no 'plantedVisitor every kind has a row' describe",
        "a.ts: innerVisitor has no 'innerVisitor every kind has a row' describe",
      ]);
    });
    it('a row naming a missing function', () => {
      expect(visitorRowProblems(collectFacts([rowFile('goneVisitor')]), [])).toEqual([
        'r.test.ts: the row describe names goneVisitor, which does not exist',
      ]);
    });
    it('a stale exemption, and an exempt visitor that also has rows', () => {
      const facts = collectFacts([{file: 'a.ts', text: 'function keptVisitor() {}'}, rowFile('keptVisitor')]);
      const exempt = [
        {file: 'a.ts', name: 'goneVisitor', reason: 'gone'},
        {file: 'a.ts', name: 'keptVisitor', reason: 'kept'},
      ];
      expect(visitorRowProblems(facts, exempt)).toEqual([
        'exemption goneVisitor (a.ts) names a function that does not exist: remove the entry',
        'exemption keptVisitor also has a row describe: keep one',
      ]);
    });
    it('passes a visitor with rows, a helper with rows and a reasoned exemption', () => {
      const facts = collectFacts([
        {file: 'a.ts', text: 'function rowVisitor() {}\nfunction restHelper() {}\nfunction skipVisitor() {}'},
        rowFile('rowVisitor'),
        rowFile('restHelper'),
      ]);
      expect(visitorRowProblems(facts, [{file: 'a.ts', name: 'skipVisitor', reason: 'a sample'}])).toEqual([]);
    });
  });
});

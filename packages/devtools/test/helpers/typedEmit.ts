// The emitMode 'ts' rules both the compile-CLI test and the typed-emit fuzz lane check: strip parity against
// emitMode 'both', and a type check under every strictness flag a consumer may set.
import fs from 'node:fs';
import path from 'node:path';
import {createRequire} from 'node:module';
import * as nodeModule from 'node:module';
import {spawnSync} from 'node:child_process';
import ts from 'typescript';

const require = createRequire(import.meta.url);
const stripTypes = (nodeModule as unknown as {stripTypeScriptTypes: (code: string) => string}).stripTypeScriptTypes;

/** Every strictness flag a consumer may type-check generated modules with; `include` is filled per run. **/
export function strictestTsconfig(include: string[]): string {
  return JSON.stringify({
    compilerOptions: {
      target: 'ES2022',
      module: 'ESNext',
      moduleResolution: 'Bundler',
      // A consumer typing Temporal values has its lib, which the modules of a Temporal type then name.
      lib: ['ES2023', 'DOM', 'ESNext.Temporal'],
      types: [],
      noEmit: true,
      declaration: true,
      skipLibCheck: true,
      strict: true,
      noImplicitAny: true,
      exactOptionalPropertyTypes: true,
      noUncheckedIndexedAccess: true,
      noPropertyAccessFromIndexSignature: true,
      noUnusedLocals: true,
      noUnusedParameters: true,
      verbatimModuleSyntax: true,
      isolatedModules: true,
      isolatedDeclarations: true,
      erasableSyntaxOnly: true,
      allowImportingTsExtensions: true,
    },
    include,
  });
}

/** Runs tsc over `<dir>/tsconfig.strictest.json` (written for include), returning its output: empty when clean. **/
export function strictestTypeCheck(dir: string, include: string[]): string {
  fs.writeFileSync(path.join(dir, 'tsconfig.strictest.json'), strictestTsconfig(include));
  const tsc = spawnSync(process.execPath, [require.resolve('typescript/bin/tsc'), '-p', 'tsconfig.strictest.json'], {
    cwd: dir,
    encoding: 'utf8',
  });
  return (tsc.stdout + tsc.stderr).trim();
}

/** The JavaScript a typed module runs as: Node's type stripping, which keeps every position. **/
export function stripTypeScript(code: string): string {
  return stripTypes(code);
}

const MOCK_SAMPLES = /"mockSamples":\s*\[(?:\s*"(?:[^"\\]|\\.)*"\s*,?)*\s*\]/g;

// Differences by design, none of them logic: `.ts` file names, an unused parameter's `_`, a typed lone arrow parameter,
// the parens a stripped `(v as T)` cast leaves around a name or member path (`(e0.f2).k`, `(v[k0]!.slice(3)).map`).
// Plus one build difference: a sample-less pattern's generated mockSamples pool re-rolls every build.
function normalize(code: string): string {
  // The `_` prefix goes before whitespace does: a space still separates `const _x` into two tokens.
  return code
    .replace(MOCK_SAMPLES, '"mockSamples":[]')
    .replace(/(?<![\w$])_([A-Za-z$])/g, '$1')
    .replace(/\s+/g, '')
    .replace(/\.ts'/g, ".js'")
    .replace(/\(([A-Za-z_$][\w$]*)\)=>/g, '$1=>');
}

// The parens become spaces: one still separates `return (v).k` into two tokens.
function dropCastParens(code: string): string {
  const source = ts.createSourceFile('m.js', code, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const parens = new Set<number>();
  const visit = (node: ts.Node): void => {
    if (ts.isParenthesizedExpression(node) && isMemberPath(node)) {
      parens.add(node.getStart(source));
      parens.add(node.end - 1);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  let out = '';
  for (let at = 0; at < code.length; at++) out += parens.has(at) ? ' ' : code[at];
  return out;
}

// A name, or a member, key or slice read off one: what the emitter casts.
function isMemberPath(node: ts.Expression): boolean {
  if (ts.isIdentifier(node)) return true;
  if (ts.isParenthesizedExpression(node) || ts.isPropertyAccessExpression(node)) return isMemberPath(node.expression);
  if (ts.isElementAccessExpression(node)) {
    const key = node.argumentExpression;
    return (ts.isIdentifier(key) || ts.isNumericLiteral(key) || ts.isStringLiteralLike(key)) && isMemberPath(node.expression);
  }
  return (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    node.arguments.every((argument) => ts.isNumericLiteral(argument)) &&
    isMemberPath(node.expression)
  );
}

// Holes and `undefined` are dropped so a tuple and an object of one entry match; code strings stay byte for byte.
function entryValues(node: ts.Node, source: ts.SourceFile): string {
  if (ts.isArrayLiteralExpression(node) || ts.isObjectLiteralExpression(node)) {
    const items: ts.Node[] = ts.isArrayLiteralExpression(node)
      ? [...node.elements]
      : node.properties.map((member) => (ts.isPropertyAssignment(member) ? member.initializer : member));
    const shipped = items.filter((item) => !ts.isOmittedExpression(item) && item.getText(source) !== 'undefined');
    return '[' + shipped.map((item) => entryValues(item, source)).join(',') + ']';
  }
  if (ts.isStringLiteral(node)) return node.getText(source).replace(MOCK_SAMPLES, '"mockSamples":[]');
  return normalize(node.getText(source));
}

function moduleShape(code: string): string[] {
  const source = ts.createSourceFile('m.js', dropCastParens(code), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  return source.statements.map((statement) => {
    const declaration = ts.isVariableStatement(statement) ? statement.declarationList.declarations[0] : undefined;
    if (!declaration?.initializer || !/^export\s/.test(statement.getText(source))) return normalize(statement.getText(source));
    return `export const ${declaration.name.getText(source)}=${entryValues(declaration.initializer, source)}`;
  });
}

/** Null when the typed module minus its types ships what the emitMode 'both' module does. **/
export function stripParityViolation(name: string, typedModule: string, bothModule: string): string | null {
  const typed = moduleShape(stripTypeScript(typedModule).replace(/^import type [^\n]*\n/gm, ''));
  const both = moduleShape(bothModule);
  const at = typed.findIndex((statement, index) => statement !== both[index]);
  if (at === -1 && typed.length === both.length) return null;
  const index = at === -1 ? typed.length : at;
  const [left, right] = [typed[index] ?? '', both[index] ?? ''];
  let char = 0;
  while (char < left.length && left[char] === right[char]) char++;
  return `${name}: stripped typed module differs from emitMode both in statement ${index} at ${char}\n  ts:   …${left.slice(char, char + 120)}\n  both: …${right.slice(char, char + 120)}`;
}

/** Null when a type module strips to nothing but its doc comment: types cost no runtime byte. **/
export function typeModuleViolation(name: string, typedModule: string): string | null {
  const left = stripTypeScript(typedModule)
    .replace(/\/\*\*.*?\*\//gs, '')
    .trim();
  return left === '' ? null : `${name}: a type module strips to runtime code: ${left.slice(0, 120)}`;
}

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

function parse(name: string, code: string, kind: ts.ScriptKind): ts.SourceFile {
  return ts.createSourceFile(name, code, ts.ScriptTarget.Latest, false, kind);
}

function syntaxError(source: ts.SourceFile): string | undefined {
  const {parseDiagnostics} = source as unknown as {parseDiagnostics: ts.DiagnosticWithLocation[]};
  const [first] = parseDiagnostics;
  return (
    first && `${ts.flattenDiagnosticMessageText(first.messageText, ' ')} at …${source.text.slice(first.start, first.start + 120)}`
  );
}

/** A node's text can only be read with its own file. **/
interface Side {
  source: ts.SourceFile;
  node: ts.Node | undefined;
}

const at = (side: Side, node: ts.Node | undefined): Side => ({source: side.source, node});
const textOf = ({source, node}: Side): string => node?.getText(source) ?? '';

// The parentheses of `(v as T).a` outlive its cast; what real ones group shows in the shape of the tree.
function unwrapped(node: ts.Node | undefined): ts.Node | undefined {
  return node && ts.isParenthesizedExpression(node) ? unwrapped(node.expression) : node;
}

function childrenOf(node: ts.Node): ts.Node[] {
  const children: ts.Node[] = [];
  ts.forEachChild(node, (child) => void children.push(child));
  return children;
}

/** The part of a node that is neither its kind nor a child. **/
function operatorOf(node: ts.Node): number {
  if (ts.isPrefixUnaryExpression(node) || ts.isPostfixUnaryExpression(node)) return node.operator;
  if (ts.isVariableDeclarationList(node)) return node.flags & ts.NodeFlags.BlockScoped;
  // `(a?.b as T).c` throws where `a?.b.c` gives undefined.
  return node.flags & ts.NodeFlags.OptionalChain;
}

/** Typed output puts `_` before an unread name; a code string may differ in its pools. **/
function sameToken(typed: ts.Node, typedText: string, both: ts.Node, bothText: string): boolean {
  if (typedText === bothText) return true;
  if (ts.isIdentifier(typed)) return typedText === `_${bothText}`;
  return ts.isStringLiteral(typed) && ts.isStringLiteral(both) && withoutPools(typed.text) === withoutPools(both.text);
}

/** Every build draws a pattern's samples anew: a run type and a mock function each list them. **/
const isPool = (node: ts.Node): boolean =>
  (ts.isPropertyAssignment(node) || ts.isVariableDeclaration(node)) &&
  (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name)) &&
  /^(mockSamples|pool\d+)$/.test(node.name.text) &&
  !!node.initializer &&
  ts.isArrayLiteralExpression(node.initializer) &&
  node.initializer.elements.every(ts.isStringLiteral);

/** A code string is the same byte for byte, but for its pools. **/
function withoutPools(code: string): string {
  if (!code.includes('mockSamples') && !code.includes('const pool')) return code;
  const source = parse('body.js', `function body(utl){${code}}`, ts.ScriptKind.JS);
  let out = '';
  let from = 0;
  const visit = (node: ts.Node): void => {
    if (!isPool(node)) return ts.forEachChild(node, visit);
    out += source.text.slice(from, node.pos);
    from = node.end;
  };
  visit(source);
  return out + source.text.slice(from);
}

function difference(typed: Side, both: Side): [typed: Side, both: Side] | undefined {
  const [left, right] = [unwrapped(typed.node), unwrapped(both.node)];
  const here: [Side, Side] = [at(typed, left), at(both, right)];
  if (!left || !right) return left === right ? undefined : here;
  if (left.kind !== right.kind || operatorOf(left) !== operatorOf(right)) return here;
  if (isPool(left) && isPool(right)) return undefined;
  if (ts.isToken(left)) return sameToken(left, textOf(here[0]), right, textOf(here[1])) ? undefined : here;
  if (ts.isImportDeclaration(left) && ts.isImportDeclaration(right)) return importDifference(here, left, right);
  return listDifference(here, childrenOf(left), childrenOf(right), difference);
}

function importDifference(here: [Side, Side], left: ts.ImportDeclaration, right: ts.ImportDeclaration) {
  const file = (specifier: ts.Expression) => (ts.isStringLiteral(specifier) ? specifier.text.replace(/\.ts$/, '.js') : '');
  if (file(left.moduleSpecifier) !== file(right.moduleSpecifier)) return here;
  return difference(at(here[0], left.importClause), at(here[1], right.importClause));
}

function listDifference(
  [typed, both]: [Side, Side],
  left: readonly ts.Node[],
  right: readonly ts.Node[],
  compare: typeof difference
): [Side, Side] | undefined {
  for (let i = 0; i < Math.max(left.length, right.length); i++) {
    const found = compare(at(typed, left[i]), at(both, right[i]));
    if (found) return found;
  }
  return undefined;
}

/** Holes and `undefined` are left out, so a tuple and an object of one entry match. **/
function entryValues(node: ts.Node | undefined): ts.Node[] | undefined {
  if (!node || (!ts.isArrayLiteralExpression(node) && !ts.isObjectLiteralExpression(node))) return undefined;
  const items: ts.Node[] = ts.isArrayLiteralExpression(node)
    ? [...node.elements]
    : node.properties.map((member) => (ts.isPropertyAssignment(member) ? member.initializer : member));
  return items.filter((item) => !ts.isOmittedExpression(item) && !(ts.isIdentifier(item) && item.text === 'undefined'));
}

function entryDifference(typed: Side, both: Side): [Side, Side] | undefined {
  const [left, right] = [entryValues(typed.node), entryValues(both.node)];
  return left && right ? listDifference([typed, both], left, right, entryDifference) : difference(typed, both);
}

const exportedConst = (statement: ts.Node): ts.VariableDeclaration | undefined =>
  ts.isVariableStatement(statement) && statement.modifiers?.some((modifier) => modifier.kind === ts.SyntaxKind.ExportKeyword)
    ? statement.declarationList.declarations[0]
    : undefined;

function statementDifference(typed: Side, both: Side): [Side, Side] | undefined {
  const [left, right] = [typed.node && exportedConst(typed.node), both.node && exportedConst(both.node)];
  if (!left?.initializer || !right?.initializer) return difference(typed, both);
  return (
    difference(at(typed, left.name), at(both, right.name)) ??
    entryDifference(at(typed, left.initializer), at(both, right.initializer))
  );
}

function inOneOrder(source: ts.SourceFile): ts.SourceFile {
  let code = '';
  let from = 0;
  const visit = (node: ts.Node): void => {
    if (!ts.isArrayLiteralExpression(node) || !node.elements.every(ts.isIdentifier)) return ts.forEachChild(node, visit);
    const names = node.elements.map((element) => element.getText(source)).sort();
    code += `${source.text.slice(from, node.getStart(source))}[${names.join()}]`;
    from = node.end;
  };
  const nameOf = (statement: ts.Statement): string => {
    if (ts.isImportDeclaration(statement)) return statement.importClause?.getText(source) ?? '';
    return exportedConst(statement)?.name.getText(source) ?? '';
  };
  const statements = source.statements.map((statement) => {
    code = '';
    from = statement.getStart(source);
    visit(statement);
    return {name: nameOf(statement), code: code + source.text.slice(from, statement.end)};
  });
  statements.sort((left, right) => (left.name < right.name ? -1 : left.name > right.name ? 1 : 0));
  return parse(source.fileName, statements.map((statement) => statement.code).join('\n'), ts.ScriptKind.JS);
}

/** Null when the typed module minus its types is the emitMode 'both' program, `anyOrder` for its imports and entries. **/
export function stripParityViolation(name: string, typedModule: string, bothModule: string, anyOrder = false): string | null {
  let both = parse('both.js', bothModule, ts.ScriptKind.JS);
  const broken = syntaxError(parse('typed.ts', typedModule, ts.ScriptKind.TS)) ?? syntaxError(both);
  if (broken) return `${name}: does not parse, so it differs: ${broken}`;
  let typed = parse('typed.js', stripTypeScript(typedModule), ts.ScriptKind.JS);
  if (anyOrder) [typed, both] = [inOneOrder(typed), inOneOrder(both)];
  const found = listDifference(
    [
      {source: typed, node: typed},
      {source: both, node: both},
    ],
    typed.statements,
    both.statements,
    statementDifference
  );
  if (!found) return null;
  const [left, right] = found.map(around);
  return `${name}: typed module differs from emitMode both\n  ts:   ${left}\n  both: ${right}`;
}

function around({source, node}: Side): string {
  if (!node) return '(nothing)';
  const start = node.getStart(source);
  return `…${source.text.slice(Math.max(0, start - 40), start + 120)}`;
}

/** Null when a type module holds types and type imports alone: they cost no runtime byte. **/
export function typeModuleViolation(name: string, typedModule: string): string | null {
  const broken = syntaxError(parse('types.ts', typedModule, ts.ScriptKind.TS));
  if (broken) return `${name}: a type module does not parse: ${broken}`;
  const stripped = parse('types.js', stripTypeScript(typedModule), ts.ScriptKind.JS);
  const [code] = stripped.statements;
  return code ? `${name}: a type module holds runtime code: ${code.getText(stripped).slice(0, 120)}` : null;
}

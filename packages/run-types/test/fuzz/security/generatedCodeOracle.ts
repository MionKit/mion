// The generated-code audit, as oracles: every compiled function body the
// emitters produce is JavaScript text materialized with `new Function`, so the
// hole can sit in the template rather than in any hand-written file. Each
// check below is a pure predicate over one emitted body, so the unit lane can
// prove every one FIRES on deliberately broken output, and both drivers (the
// hand-written nasty corpus in test/features, the generated types in the
// secgen lane) run the same list.
//
//   GC-PARSE    the body compiles as strict-mode JavaScript.
//   GC-TEXT     the body carries no raw control byte or Unicode line
//               terminator (a name or literal never ends a line inside its
//               own string literal; the one quoting helper escapes them).
//   GC-INJECT   a corpus marker planted inside a property name, a literal, an
//               enum member or a key pattern never appears OUTSIDE a string or
//               regex literal: type-derived text stays quoted.
//   GC-REBUILD  every loop that writes wire keys onto a fresh object carries
//               the prototype-name guard, and nothing calls Object.assign.
//   GC-REGEXP   every `new RegExp(` in emitted code takes a build-time
//               double-quoted literal; nothing builds a RegExp from a wire
//               value.
//   GC-GUARD    a JSON decoder converts a wire value only after checking its
//               shape: every `new Date(x)`, `BigInt(x)`, `Temporal.X.from(x)`,
//               `new Map(x)`, `new Set(x)`, `Symbol(x.substring(` and union
//               envelope unwrap `x = x[1]` is preceded by a comparison of
//               `typeof x`, `Array.isArray(x)` or `.test(x)` on the SAME
//               value. The JS twin of the resolver's MustValidateJson
//               table (reflection/must_validate_json.go): validation runs on
//               the restored value, so the decoder is the one check between
//               attacker-controlled JSON and a constructor.
//   GC-IDENTITY the emitted code asks "what is this value?" in exactly three
//               ways: a JavaScript built-in is checked with `instanceof`
//               against the global constructor (Date / RegExp / Map / Set /
//               Temporal.*), a USER class is checked by EXACT constructor
//               against the class-serializer registry lookup
//               (`v?.constructor === cix_<id>.cls`) and by structural shape
//               everywhere else, and nothing ever reads `constructor.name`.
//               `instanceof` against a user class is the one that matters: a
//               subclass instance is also `instanceof` its base, so a union
//               would encode a FatalError under its base's arm.
//   GC-TERSE    body strings are never minified, so the body has no empty
//               statement, raw newline, parentheses inside parentheses,
//               space the parser does not need or `;` right before a `}`.
//
// Every check but GC-PARSE and GC-TEXT asks the parsed body, never its text,
// so a rule holds however the emitters space their code. GC-TERSE's space rule
// takes the literals from the parse, so quoted text is never judged.
//
// Erasable TypeScript only: the secgen lane's runner imports this file
// alongside the other security oracles.

import ts from 'typescript';
// A generated const object with no dependencies of its own.
// GC-IDENTITY derives its Temporal allowlist from it instead of restating the names.
import {RunTypeSubKind} from '../../../src/go-generated/runTypeKind.generated.ts';

export type GeneratedCodeOracleId =
  | 'GC-PARSE'
  | 'GC-TEXT'
  | 'GC-INJECT'
  | 'GC-REBUILD'
  | 'GC-REGEXP'
  | 'GC-GUARD'
  | 'GC-IDENTITY'
  | 'GC-TERSE';

export interface EmittedBody {
  /** The cache key (`<fnHash>_<typeId>`) or the entry-module basename. **/
  key: string;
  /** The family tag the entry was emitted for (`val`, `jdCL`, …). **/
  family: string;
  code: string;
}

export interface GeneratedCodeViolation {
  oracle: GeneratedCodeOracleId;
  key: string;
  family: string;
  message: string;
}

/** The marker the nasty corpus plants inside names and literals. Seeing it in
 *  the code outside a string or regex literal means type-derived text broke
 *  out of its quotes. **/
export const INJECT_MARKER = 'rt_injected_marker';

// Only `__proto__` swaps a prototype when written under a wire key;
// `prototype` and `constructor` land as plain own keys and are carried.
const UNSAFE_KEYS = ['__proto__'];

export function checkGeneratedCode(body: EmittedBody, markers: readonly string[] = [INJECT_MARKER]): GeneratedCodeViolation[] {
  const out: GeneratedCodeViolation[] = [];
  const push = (oracle: GeneratedCodeOracleId, message: string): void => {
    out.push({oracle, key: body.key, family: body.family, message});
  };
  const {code} = body;

  // GC-PARSE
  try {
    // oxlint-disable-next-line typescript/no-implied-eval
    new Function('utl', `'use strict'; ${code}`);
  } catch (err) {
    push('GC-PARSE', `body does not compile: ${err instanceof Error ? err.message : String(err)}`);
    return out; // nothing else is meaningful on text that is not a program
  }

  // GC-TEXT
  for (let i = 0; i < code.length; i++) {
    const c = code.charCodeAt(i);
    if ((c < 0x20 && c !== 0x0a && c !== 0x0d && c !== 0x09) || c === 0x7f || c === 0x2028 || c === 0x2029) {
      push('GC-TEXT', `raw U+${c.toString(16).padStart(4, '0')} at offset ${i}`);
      break;
    }
  }

  // Wrapped, since a body returns its function at the top level.
  const source = ts.createSourceFile('body.js', `function body(utl){${code}}`, ts.ScriptTarget.Latest, false, ts.ScriptKind.JS);
  const nodes = allNodes(source);

  const escaped = markers.find((marker) => isOutsideLiterals(source.text, literalSpans(nodes, source), marker));
  if (escaped) push('GC-INJECT', `the marker '${escaped}' appears outside a string or regex literal`);

  for (const problem of unsafeRebuilds(nodes)) push('GC-REBUILD', problem);

  for (const node of nodes) {
    if (!ts.isNewExpression(node) || pathOf(node.expression) !== 'RegExp') continue;
    const pattern = node.arguments?.[0];
    if (!pattern || !ts.isStringLiteral(pattern) || source.text[pattern.getStart(source)] !== '"')
      push('GC-REGEXP', `a RegExp is built from a non-literal: ${node.getText(source)}`);
  }

  if (JSON_DECODER_FAMILIES.has(body.family))
    for (const call of unguardedTransforms(source)) push('GC-GUARD', `${call} runs on an unchecked wire value`);

  for (const problem of identityProblems(nodes)) push('GC-IDENTITY', problem);

  // GC-TERSE
  const waste = wastefulSyntax(source) ?? wastefulSpacing(source.text, literalSpans(nodes, source));
  if (waste) push('GC-TERSE', waste);

  return out;
}

/** Every node of the body, in source order. **/
function allNodes(source: ts.SourceFile): ts.Node[] {
  const nodes: ts.Node[] = [];
  const visit = (node: ts.Node): void => {
    nodes.push(node);
    ts.forEachChild(node, visit);
  };
  visit(source);
  return nodes;
}

/** Where the string, template and regex literals sit, quotes included and a template's `${}` code left out. **/
function literalSpans(nodes: readonly ts.Node[], source: ts.SourceFile): [start: number, end: number][] {
  return nodes
    .filter((node) => ts.isStringLiteral(node) || ts.isRegularExpressionLiteral(node) || ts.isTemplateLiteralToken(node))
    .map((node) => [node.getStart(source), node.end]);
}

function isOutsideLiterals(text: string, literals: readonly [start: number, end: number][], marker: string): boolean {
  for (let at = text.indexOf(marker); at !== -1; at = text.indexOf(marker, at + 1))
    if (!literals.some(([start, end]) => start <= at && at < end)) return true;
  return false;
}

/** The value an expression reads, spelled one way however the code is: `v`, `v.a`, `v[k0]`, `v["a b"]`; else undefined. **/
function pathOf(node: ts.Node | undefined): string | undefined {
  if (!node) return undefined;
  if (ts.isIdentifier(node)) return node.text;
  if (ts.isParenthesizedExpression(node)) return pathOf(node.expression);
  if (ts.isPropertyAccessExpression(node)) return join(pathOf(node.expression), `.${node.name.text}`);
  if (!ts.isElementAccessExpression(node)) return undefined;
  const key = node.argumentExpression;
  if (ts.isNumericLiteral(key)) return join(pathOf(node.expression), `[${key.text}]`);
  if (ts.isStringLiteralLike(key)) return join(pathOf(node.expression), `[${JSON.stringify(key.text)}]`);
  return ts.isIdentifier(key) ? join(pathOf(node.expression), `[${key.text}]`) : undefined;
}

const join = (path: string | undefined, step: string): string | undefined => (path === undefined ? undefined : path + step);

/** Both sides of a `===` or `!==`. **/
function comparedSides(node: ts.Node): [left: ts.Expression, right: ts.Expression] | undefined {
  if (!ts.isBinaryExpression(node)) return undefined;
  const operator = node.operatorToken.kind;
  const compares = operator === ts.SyntaxKind.EqualsEqualsEqualsToken || operator === ts.SyntaxKind.ExclamationEqualsEqualsToken;
  return compares ? [node.left, node.right] : undefined;
}

function isAssignment(node: ts.Node): node is ts.BinaryExpression {
  return ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsToken;
}

function unsafeRebuilds(nodes: readonly ts.Node[]): string[] {
  const problems: string[] = [];
  for (const node of nodes) {
    if (ts.isCallExpression(node) && pathOf(node.expression) === 'Object.assign')
      problems.push('Object.assign copies inherited-setter keys; use a guarded own-key loop');
    if (!ts.isForInStatement(node) || !ts.isVariableDeclarationList(node.initializer)) continue;
    const key = pathOf(node.initializer.declarations[0]?.name);
    const walked = pathOf(node.expression);
    // A write back onto the object being walked is safe: `for…in` only yields
    // an own `__proto__` key (Object.prototype's is not enumerable), and
    // assigning an own key never reaches the setter. A write onto any OTHER
    // object (a fresh `{}`, a clone) does, so that loop must carry the guard.
    const targets = new Set<string>();
    const guarded = new Set<string>();
    const visit = (inner: ts.Node): void => {
      if (isAssignment(inner) && ts.isElementAccessExpression(inner.left) && pathOf(inner.left.argumentExpression) === key) {
        const target = pathOf(inner.left.expression) ?? '(an expression)';
        if (target !== walked) targets.add(target);
      }
      const [left, right] = comparedSides(inner) ?? [];
      if (left && right && pathOf(left) === key && ts.isStringLiteral(right)) guarded.add(right.text);
      ts.forEachChild(inner, visit);
    };
    visit(node.statement);
    if (targets.size > 0 && !UNSAFE_KEYS.every((name) => guarded.has(name)))
      problems.push(`the loop over '${key}' writes wire keys onto ${[...targets].join(', ')} without the prototype-name guard`);
  }
  return problems;
}

/** The wire value a node turns into something else, undefined for any other node. **/
function transformedValue(node: ts.Node): string | undefined {
  // the union envelope unwrap assigns a value from its own second slot (a tuple member READ is `const x1 = x[1]`)
  if (isAssignment(node)) {
    const path = pathOf(node.left);
    return path !== undefined && pathOf(node.right) === `${path}[1]` ? path : undefined;
  }
  if (!ts.isCallExpression(node) && !ts.isNewExpression(node)) return undefined;
  const [argument] = node.arguments ?? [];
  if (!argument || node.arguments?.length !== 1) return undefined;
  const callee = pathOf(node.expression) ?? '';
  if (ts.isNewExpression(node)) return ['Date', 'URL', 'Map', 'Set'].includes(callee) ? pathOf(argument) : undefined;
  if (callee === 'BigInt' || (callee.startsWith('Temporal.') && callee.endsWith('.from'))) return pathOf(argument);
  if (callee !== 'Symbol' || !ts.isCallExpression(argument) || !ts.isPropertyAccessExpression(argument.expression))
    return undefined;
  return argument.expression.name.text === 'substring' ? pathOf(argument.expression.expression) : undefined;
}

/** The value a node checks the wire shape of (the same predicate as the Go test). **/
function guardedValue(node: ts.Node): string | undefined {
  const [left] = comparedSides(node) ?? [];
  if (left && ts.isTypeOfExpression(left)) return pathOf(left.expression);
  if (!ts.isCallExpression(node) || node.arguments.length !== 1) return undefined;
  const callee = pathOf(node.expression) ?? '';
  return callee === 'Array.isArray' || callee.endsWith('.test') ? pathOf(node.arguments[0]) : undefined;
}

/** A guard counts for what follows it in its own function. **/
function unguardedTransforms(source: ts.SourceFile): string[] {
  const unguarded: string[] = [];
  const visit = (node: ts.Node, outer: Set<string>): void => {
    const guarded = ts.isFunctionLike(node) ? new Set(outer) : outer;
    const transformed = transformedValue(node);
    if (transformed !== undefined && !guarded.has(transformed)) unguarded.push(node.getText(source));
    ts.forEachChild(node, (child) => visit(child, guarded));
    const checked = guardedValue(node);
    if (checked !== undefined) guarded.add(checked);
  };
  visit(source, new Set());
  return unguarded;
}

function identityProblems(nodes: readonly ts.Node[]): string[] {
  const problems: string[] = [];
  const isConstructor = (node: ts.Node): boolean =>
    ts.isParenthesizedExpression(node)
      ? isConstructor(node.expression)
      : ts.isPropertyAccessExpression(node) && node.name.text === 'constructor';
  for (const node of nodes) {
    if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.InstanceOfKeyword) {
      const constructor = pathOf(node.right) ?? '(an expression)';
      if (!BUILTIN_CONSTRUCTORS.has(constructor))
        problems.push(
          `instanceof ${constructor}: only a JavaScript built-in belongs on the right of instanceof — a user class is checked by exact constructor`
        );
    }
    const sides = comparedSides(node);
    if (sides?.some(isConstructor)) {
      const compared = pathOf(sides.find((side) => !isConstructor(side))) ?? '(an expression)';
      if (!CLASS_IDENTITY_LOOKUP.test(compared) && compared !== PLAIN_OBJECT_CONSTRUCTOR)
        problems.push(`.constructor compared with ${compared}: a class arm compares against the registry lookup 'cix_<id>.cls'`);
    }
    if (ts.isPropertyAccessExpression(node) && node.name.text === 'name' && isConstructor(node.expression))
      problems.push('constructor.name is not an identity check — two classes can share a name and a name can be rewritten');
  }
  return problems;
}

function wastefulSyntax(source: ts.SourceFile): string | undefined {
  if (source.getLineStarts().length > 1) return 'a newline';
  const visit = (node: ts.Node): string | undefined => {
    if (ts.isEmptyStatement(node)) return `an empty statement before "${source.text.slice(node.end, node.end + 40)}"`;
    if (ts.isParenthesizedExpression(node) && ts.isParenthesizedExpression(node.expression))
      return `parentheses inside parentheses: ${source.text.slice(node.pos, node.end)}`;
    return ts.forEachChild(node, visit);
  };
  return ts.forEachChild(source, visit);
}

function wastefulSpacing(text: string, literals: readonly [start: number, end: number][]): string | undefined {
  const literalEnds = new Map(literals);
  for (let at = 0; at < text.length; at++) {
    const literalEnd = literalEnds.get(at);
    if (literalEnd !== undefined && literalEnd > at) {
      at = literalEnd - 1;
      continue;
    }
    const near = text.slice(Math.max(0, at - 20), at + 20);
    if (text[at] === ';' && text[at + 1] === '}') return `a \`;\` right before a \`}\`: ${near}`;
    if (/\s/.test(text[at]) && (text[at] !== ' ' || !needsGap(text, at))) return `a space the parser does not need: ${near}`;
  }
  return undefined;
}

/** These take or follow an expression, and a template beside one cannot know it starts or ends with a bracket or a quote. **/
const EXPRESSION_KEYWORDS = new Set('return typeof in of instanceof new throw case void delete else do'.split(' '));
const WORD_OPERATORS = new Set(['in', 'of', 'instanceof']);

/** Without the space the parser reads another token, or a template beside a child could not know. The resolver's tree check has the same rule. **/
function needsGap(text: string, at: number): boolean {
  const left = text[at - 1];
  const right = text[at + 1];
  if (!left || !right) return false;
  let from = at;
  while (from > 0 && WORD_CHARACTER.test(text[from - 1])) from--;
  let to = at + 1;
  while (to < text.length && WORD_CHARACTER.test(text[to])) to++;
  const word = text.slice(from, at);
  const next = text.slice(at + 1, to);
  if (word && next) return true;
  if (EXPRESSION_KEYWORDS.has(word) || WORD_OPERATORS.has(next)) return true;
  if (left === right) return left === '+' || left === '-' || left === '/';
  if (right === '.') return /^\d/.test(word);
  return left === '<' && text.startsWith('!--', at + 1);
}

const WORD_CHARACTER = /[\w$\u0080-\uffff]/;

/** Every constructor an emitted body may name on the right of `instanceof`.
 *  Mirrors the Go emitters: Date / RegExp / URL from the atomic leaf checks, Map /
 *  Set from the iterable arms, the errors a `catch` tells apart, and the Temporal classes from the subkind
 *  table (derived, so a new Temporal type is allowed the day it is added
 *  rather than tripping this rule). **/
const BUILTIN_CONSTRUCTORS = new Set<string>([
  'Date',
  'RegExp',
  'URL',
  'Map',
  'Set',
  'TypeError',
  'RangeError',
  ...Object.keys(RunTypeSubKind)
    .filter((name) => name.startsWith('temporal'))
    .map((name) => `Temporal.${name.slice('temporal'.length)}`),
]);

/** The class-identity lookup a class arm compares against: an epoch-cached
 *  `utl.getClassSerializer(<typeId>, <ClassName>)` record whose `.cls` is the
 *  real constructor. The `cix_` prefix keeps it apart from the `cs_` lookup a
 *  child serialize / deserialize body declares. **/
const CLASS_IDENTITY_LOOKUP = /^cix_[A-Za-z_$][\w$]*\.cls$/;

/** The plain object check of a key count: not a class identity, and a user class can never answer it. **/
const PLAIN_OBJECT_CONSTRUCTOR = 'Object';

/** The family tags whose bodies rebuild values from JSON: restore primitives, composites, and parse families. **/
const JSON_DECODER_FAMILIES = new Set([
  'rj',
  'rjs',
  'cjr',
  'jdCL',
  'jdMU',
  'jdCO',
  'prs',
  'prst',
  'pruk',
  'prm',
  'prmt',
  'prmk',
  'prc',
  'prck',
  'jpCL',
  'jpCLS',
  'jpCLU',
  'jpMU',
  'jpMUS',
  'jpMUU',
  'jpCO',
  'jpCOU',
]);

export function renderGeneratedCodeViolations(violations: GeneratedCodeViolation[]): string {
  return violations.map((v) => `[${v.oracle}] ${v.key} (${v.family}): ${v.message}`).join('\n');
}

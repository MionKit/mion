// Builds run-types suites as scriptc native binaries and checks they pass the same tests as node, by test name.
// Copies live in test/scriptc-suites/ (gitignored, removed unless --keep); `no-run` cases build but report skipped.
import {execFile, execFileSync, spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {
  compareSuite,
  findCoverageProblems,
  formatRunSummary,
  parseNativeResults,
  parseVitestResults,
  summarize,
  summarizeRun,
} from '../lib/scriptc-compare.mjs';

const REPO_ROOT = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '../..');
const PACKAGE_ROOT = path.join(REPO_ROOT, 'packages/run-types');
const TEST_ROOT = path.join(PACKAGE_ROOT, 'test');
const COPY_ROOT = path.join(TEST_ROOT, 'scriptc-suites');
const OUT_DIR = path.join(COPY_ROOT, '.out');
const BIN_DIR = path.join(COPY_ROOT, '.bin');
const BINARY = path.join(REPO_ROOT, 'mion-bin/mion');
const TSCONFIG = path.join(PACKAGE_ROOT, 'tsconfig.scriptc.json');
const VITEST_CONFIG = path.join(PACKAGE_ROOT, 'vitest.ts-emit.config.ts');
const FIXED_TUPLES_VITEST_CONFIG = path.join(PACKAGE_ROOT, 'vitest.fixedTuples.config.ts');
const RUNNER = path.join(TEST_ROOT, 'util/nativeRunner.ts');
const SCRIPTC = path.join(REPO_ROOT, 'node_modules/.bin/scriptc');
const ts = createRequire(import.meta.url)('typescript');

// The covered suites, with the flag counts they pin: a new flag, a stale one or one of the wrong kind fails the run.
// `noRun` counts deserialize-form tests (Atomic: 80 less one `not supported`) plus the forms below.
// Atomic: 3 `Never` reflect forms. Union: 2 method-member mock forms. Object: index-signature, class, callable forms.
// Native: 10 mock forms (the shared bundle reads globalThis.URL).
// `noCompile`: DateTime's 8 Temporal cases; CircularGuard's re-entrant getter case (no `Object.defineProperty`).
const SUITES = [
  {name: 'validation/Atomic', noCompile: 0, noRun: 82},
  {name: 'validation/Array', noCompile: 0, noRun: 72},
  {name: 'validation/Object', noCompile: 0, noRun: 164},
  {name: 'validation/Tuple', noCompile: 0, noRun: 48},
  {name: 'validation/Circular', noCompile: 0, noRun: 28},
  {name: 'validation/Union', noCompile: 0, noRun: 86},
  {name: 'validation/Utility', noCompile: 0, noRun: 80},
  {name: 'validation/TypeMappings', noCompile: 0, noRun: 12},
  {name: 'validation/TemplateLiteral', noCompile: 0, noRun: 28},
  {name: 'validation/Native', noCompile: 0, noRun: 30},
  {name: 'validation/Realworld', noCompile: 0, noRun: 24},
  {name: 'validation/DateTime', noCompile: 96, noRun: 36},
  {name: 'strict-validation/Strict', noCompile: 0, noRun: 0},
  {name: 'validation/CircularGuard', noCompile: 4, noRun: 0},
  {name: 'validation/CircularGuardModes', noCompile: 0, noRun: 0},
  {name: 'parse/Array', noCompile: 0, noRun: 0},
  {name: 'parse/Atomic', noCompile: 1, noRun: 0},
  {name: 'parse/CircularGuard', noCompile: 0, noRun: 5},
  {name: 'parse/DateTime', noCompile: 9, noRun: 1},
  {name: 'parse/Iterables', noCompile: 0, noRun: 1},
  {name: 'parse/JsonParse', noCompile: 0, noRun: 0},
  {name: 'parse/Object', noCompile: 0, noRun: 3},
  {name: 'parse/Plumbing', noCompile: 0, noRun: 0},
  {name: 'parse/Records', noCompile: 0, noRun: 6},
  {name: 'parse/Recursive', noCompile: 0, noRun: 2},
  {name: 'parse/Strategies', noCompile: 0, noRun: 5},
  {name: 'parse/TemplateLiteral', noCompile: 0, noRun: 0},
  {name: 'parse/Tuple', noCompile: 0, noRun: 2},
  {name: 'parse/Union', noCompile: 0, noRun: 3},
  {name: 'serialization/Atomic', noCompile: 6, noRun: 6},
  {name: 'serialization/Arrays', noCompile: 0, noRun: 0},
  {name: 'serialization/Objects', noCompile: 0, noRun: 10},
  {name: 'serialization/Records', noCompile: 0, noRun: 42},
  {name: 'serialization/Tuples', noCompile: 12, noRun: 0},
  {name: 'serialization/CircularRefs', noCompile: 0, noRun: 0},
  {name: 'serialization/Unions', noCompile: 0, noRun: 0},
  {name: 'serialization/DateTime', noCompile: 48, noRun: 0},
  {name: 'serialization/Iterables', noCompile: 6, noRun: 6},
  {name: 'serialization/UtilityTypes', noCompile: 0, noRun: 6},
  {name: 'serialization/TemplateLiterals', noCompile: 0, noRun: 0},
  {name: 'serialization/Functions', noCompile: 0, noRun: 0},
  {name: 'serialization/ExtraParams', noCompile: 0, noRun: 0},
  {name: 'serialization/Others', noCompile: 0, noRun: 5},
  {name: 'serialization/LargeObjects', noCompile: 0, noRun: 0},
  {name: 'serialization/Realworld', noCompile: 0, noRun: 0},
  {name: 'serialization/CircularGuard', noCompile: 1, noRun: 0},
  {name: 'serialization/OptionalUnionEncoding', noCompile: 0, noRun: 0},
  {name: 'serialization/RecordUnionEncoding', noCompile: 0, noRun: 3},
  {name: 'format-validation/NumberFormat', noCompile: 0, noRun: 48},
  {name: 'format-validation/BigintFormat', noCompile: 0, noRun: 32},
  // scriptc 0.5.1 hits SC2009 when one binary lowers >=4 distinct branded Date or tuple-param string formats in return positions.
  {name: 'format-validation/StringFormat', noCompile: 0, noRun: 276, shardBounds: [11, 14, 24, 28, 54, 61]},
  {name: 'format-validation/DateTime', noCompile: 312, noRun: 128, shardBounds: [3]},
  {name: 'format-validation/StructuralFormat', noCompile: 84, noRun: 56},
  {name: 'format-validation/Currency', noCompile: 0, noRun: 12},
  {name: 'format-validation/Realworld', noCompile: 0, noRun: 8},
  {name: 'format-validation/CircularGuard', noCompile: 0, noRun: 0},
  {name: 'format-validation/CollectionBuilders', noCompile: 0, noRun: 0},
  {name: 'format-transform/NumberFormat', noCompile: 0, noRun: 0},
  {name: 'format-transform/BigintFormat', noCompile: 0, noRun: 0},
  {name: 'format-transform/StringFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/NumberFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/BigintFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/StringFormat', noCompile: 0, noRun: 0},
  {name: 'format-serialization/DateTime', noCompile: 36, noRun: 0},
  {name: 'format-serialization/Currency', noCompile: 0, noRun: 0},
  {name: 'format-serialization/Realworld', noCompile: 6, noRun: 0},
  {name: 'format-serialization/CircularGuard', noCompile: 0, noRun: 0},
  {name: 'cloning/Atomic', noCompile: 0, noRun: 0},
  {name: 'cloning/Arrays', noCompile: 0, noRun: 0},
  {name: 'cloning/Objects', noCompile: 0, noRun: 4},
  {name: 'cloning/Records', noCompile: 0, noRun: 0},
  {name: 'cloning/Tuples', noCompile: 1, noRun: 0},
  {name: 'cloning/CircularRefs', noCompile: 0, noRun: 0},
  {name: 'cloning/Unions', noCompile: 0, noRun: 0},
  {name: 'cloning/DateTime', noCompile: 10, noRun: 0},
  {name: 'cloning/Iterables', noCompile: 1, noRun: 0},
  {name: 'cloning/UtilityTypes', noCompile: 0, noRun: 0},
  {name: 'cloning/TemplateLiterals', noCompile: 0, noRun: 0},
  {name: 'cloning/Functions', noCompile: 0, noRun: 0},
  {name: 'cloning/ExtraParams', noCompile: 0, noRun: 0},
  {name: 'cloning/Others', noCompile: 0, noRun: 0},
  {name: 'cloning/LargeObjects', noCompile: 0, noRun: 1},
  {name: 'cloning/Realworld', noCompile: 0, noRun: 0},
  {name: 'overrides/overrides', noCompile: 0, noRun: 2},
  {
    name: 'id-integrity/dataonly',
    noCompile: 41,
    noRun: 0,
    idIntegrity: {
      describe: 'id-integrity / DataOnly — createValidateFn<DataOnly<T>>() validates the same samples as createValidateFn<T>()',
      assertFn: 'assertDataOnlyEquivalence',
      groups: 'validation',
    },
  },
  {name: 'id-integrity/distinctness', noCompile: 0, noRun: 0},
  {
    name: 'id-integrity/serializers',
    noCompile: 19,
    noRun: 9,
    idIntegrity: {
      describe: 'id-integrity / serializers — value-first schema encoder output equals type-first',
      assertFn: 'assertSerializerIdIntegrity',
      groups: 'serialization',
    },
  },
  {
    name: 'id-integrity/validators',
    noCompile: 41,
    noRun: 0,
    idIntegrity: {
      describe: 'id-integrity / validators — value-first schema ↔ type-first resolve one cached factory',
      assertFn: 'assertValidatorIdIntegrity',
      groups: 'validation',
    },
  },
  {name: 'value-first-define/valueFirst', noCompile: 5, noRun: 38},
  {name: 'mocking/isMultipleOf', noCompile: 0, noRun: 0},
  {name: 'mocking/mockCreditCard', noCompile: 0, noRun: 1},
  {name: 'mocking/mockGeneratorNames', noCompile: 1, noRun: 0},
  {name: 'mocking/mockHook', noCompile: 0, noRun: 0},
  {name: 'mocking/mockInvalidDistribution', noCompile: 0, noRun: 0},
  {name: 'mocking/mockInvalid', noCompile: 0, noRun: 0},
  {name: 'mocking/mockSeed', noCompile: 1, noRun: 0},
  {name: 'mocking/perElementOptions', noCompile: 0, noRun: 0},
  {name: 'mocking/respectCollectionKeywords', noCompile: 0, noRun: 0},
];

// Forms flagged `no-run` on every case (scriptc 0.5.1): they rebuild a function from its code string with
// `new Function`, which builds but throws EvalError in a native binary.
const NO_RUN_FORMS = [
  'validate/deserialize-static',
  'validate/deserialize-reflect',
  'getValidationErrors/deserialize-static',
  'getValidationErrors/deserialize-reflect',
];

// Standalone `.test.ts` tests flagged `no-run` for genuine scriptc 0.5.1 limits:
// Record<string, T> segfaults, mutually-recursive / Set<Self> / Map<..., Self> boundary stack overflow,
// per-call closure wrapper identity on non-primitive return types, class/Date/mutate layout conversion on return boundaries.
const NO_RUN_TESTS = {
  'parse/CircularGuard': [
    '=static createParseFn<MutualA>(undefined, {rejectCircularRefs: true})',
    '=parse phase 5: {rejectCircularRefs: true} circular reference guard > mutually recursive cycles (static and reflection) > reflection createParseFn(sample, {rejectCircularRefs: true})',
    '=catches wire Set<SetNode> cycle (static and reflection)',
    '=catches wire Map<string, MapNode> value cycle (static and reflection)',
    '=catches wire Map<MapKeyNode, string> key cycle (static and reflection)',
  ],
  'parse/DateTime': ['=resolves static and reflection Date forms to the same run-type id and compiled fn'],
  'parse/Iterables': [
    '=parse phase 2: Set and Map (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
  ],
  'parse/Object': [
    '=parse phase 3: objects, interfaces, and classes (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=all-optional and empty objects reject non-plain objects (static and reflection)',
    '=classes: DataOnly method/static skipping and custom class serializers (static and reflection)',
  ],
  'parse/Records': [
    '=parse phase 3: records and index signatures (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=Record<string, number> and Record<string, Date> (static)',
    '=Record<string, number> and Record<string, Date> (reflection)',
    '=template-literal index signatures and hybrid declared+index interfaces (static and reflection)',
    '=rejects __proto__ with unsafe property name Error and allows ordinary keys',
    '=FormattedObject bounds and patternProperties over Records (static and reflection)',
  ],
  'parse/Recursive': [
    '=static createParseFn<MutualA>() matches oracle',
    '=parse phase 5: recursive and mutually recursive types > mutually recursive MutualA <-> MutualB (static and reflection) > reflection createParseFn(sample) matches oracle',
  ],
  'parse/Strategies': [
    '=mutates objects and nested containers in place while keeping unknown keys (static & reflection)',
    '=enforces checkUnknowns in mutate mode (static & reflection)',
    '=mutates arrays, maps, sets, and records in place (static & reflection)',
    '=handles recursive types and circular-reference guard in mutate mode',
    '=handles compact discriminated, non-discriminated, enveloped, and index-signature unions + checkUnionUnknowns',
  ],
  'parse/Tuple': [
    '=parse phase 2: tuples (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=mutates tuples in place in mutate mode and matches oracle (static & reflection)',
  ],
  'parse/Union': [
    '=parse phase 4: unions (paired static and reflection) > resolves static and reflection forms to the same run-type id and compiled fn',
    '=checkUnionUnknowns rejects undeclared keys on matched union members (static)',
    '=union try/catch rethrows non-validation decode errors instead of swallowing them (static & reflection)',
  ],
  'serialization/RecordUnionEncoding': [
    '=Record<string, number> | {type, isTypeError} → bare object, never enveloped',
    '=record-union round-trips through the decoder with an identity decode',
    '=Record<string, Date> | {type, isTypeError} KEEPS the envelope (Date needs a transform)',
  ],
  'overrides/overrides': [
    '=JsonValueFns — prepare / restore round-trip the overridden type, clone, mutate and compact',
    '=JsonValueFns — prepare / restore round-trip the overridden type nested in a parent',
  ],
  'mocking/mockCreditCard': ['=the mock generator and the validator read the SAME rules object'],
};

// Standalone `.test.ts` `it(...)` / `test(...)` tests flagged `no-compile` (scriptc 0.5.1: branded URL SC2008, Temporal SC2020).
const NO_COMPILE_TESTS = {
  'parse/Atomic': ['URL format (static & reflection)'],
  'parse/DateTime': [
    'Temporal.Instant (static & reflection)',
    'Temporal.ZonedDateTime (static & reflection)',
    'Temporal.PlainDate (static & reflection)',
    'Temporal.PlainTime (static & reflection)',
    'Temporal.PlainDateTime (static & reflection)',
    'Temporal.PlainYearMonth (static & reflection)',
    'Temporal.PlainMonthDay (static & reflection)',
    'Temporal.Duration (static & reflection)',
    'formatted Temporal.PlainDate min/max (static & reflection)',
  ],
  'mocking/mockGeneratorNames': ['GEN, the Go table and the built-ins name the same generators'],
  'mocking/mockSeed': ['reproduces Temporal values (compared by string — instances are not structurally deep-equal)'],
};

// Feature test files under `packages/run-types/test/features/`.
const FEATURES = [];

// Fixed-tuples pass: built with `mion compile --fixed-tuples --emit-mode ts` and compared against `vitest.fixedTuples.config.ts`.
const FIXED_TUPLES = [];

// Files testing JS-only mechanics that can never run natively (each with its one-line reason).
export const JS_ONLY_FILES = [];

const PACKAGE_JSON = JSON.parse(readFileSync(path.join(PACKAGE_ROOT, 'package.json'), 'utf8'));
const SOURCE_EXPORTS = Object.fromEntries(
  Object.entries(PACKAGE_JSON.exports).map(
    ([subpath, conditions]) => [path.posix.join('@mionjs/run-types', subpath), path.join(PACKAGE_ROOT, conditions.source)]
  )
);

const RUNNER_GLOBALS = new Set(['describe', 'it', 'test', 'expect', 'beforeAll', 'afterAll', 'beforeEach', 'afterEach']);

function relativeSpecifier(fromFile, toFile) {
  const relative = path.relative(path.dirname(fromFile), toFile).split(path.sep).join('/');
  return relative.startsWith('.') ? relative : './' + relative;
}

const copyPathOf = (file) => path.join(COPY_ROOT, path.relative(TEST_ROOT, file));
const isTestFile = (file) => file.startsWith(TEST_ROOT + path.sep) && !file.startsWith(COPY_ROOT + path.sep);

function suiteRelPath(suite) {
  if (suite.relPath) return suite.relPath;
  return suite.kind === 'feature' ? `features/${suite.name}.test.ts` : `suites/${suite.name}.test.ts`;
}

function suiteKey(suite) {
  if (suite.kind === 'fixed-tuples') return `fixed-tuples:${suite.name}`;
  return suite.kind === 'feature' ? `features/${suite.name}` : suite.name;
}

function moduleSpecifiers(sourceFile) {
  const found = [];
  const visit = (node) => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier)
      found.push(node.moduleSpecifier);
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  return found;
}

// Collects Vitest global identifiers referenced in value positions that are not imported from 'vitest' or declared at top level.
function neededRunnerGlobals(sourceFile) {
  const declared = new Set();
  for (const stmt of sourceFile.statements) {
    if (ts.isImportDeclaration(stmt) && stmt.importClause) {
      if (stmt.importClause.name) declared.add(stmt.importClause.name.text);
      const bindings = stmt.importClause.namedBindings;
      if (bindings && ts.isNamedImports(bindings)) {
        for (const el of bindings.elements) declared.add(el.name.text);
      } else if (bindings && ts.isNamespaceImport(bindings)) {
        declared.add(bindings.name.text);
      }
    } else if (ts.isFunctionDeclaration(stmt) && stmt.name) {
      declared.add(stmt.name.text);
    } else if (ts.isVariableStatement(stmt)) {
      for (const decl of stmt.declarationList.declarations) {
        if (ts.isIdentifier(decl.name)) declared.add(decl.name.text);
      }
    }
  }
  const used = new Set();
  const isValueReference = (node) => {
    const parent = node.parent;
    if (!parent) return false;
    if (ts.isPropertyAccessExpression(parent) && parent.name === node) return false;
    if (ts.isPropertyAssignment(parent) && parent.name === node) return false;
    if (ts.isShorthandPropertyAssignment(parent) && parent.name === node) return false;
    if (ts.isBindingElement(parent) && (parent.propertyName === node || parent.name === node)) return false;
    if (ts.isParameter(parent) && parent.name === node) return false;
    if (ts.isVariableDeclaration(parent) && parent.name === node) return false;
    if (ts.isFunctionDeclaration(parent) && parent.name === node) return false;
    if (ts.isMethodDeclaration(parent) && parent.name === node) return false;
    if (ts.isPropertyDeclaration(parent) && parent.name === node) return false;
    if (ts.isPropertySignature(parent) && parent.name === node) return false;
    if (ts.isMethodSignature(parent) && parent.name === node) return false;
    if (ts.isTypeReferenceNode(parent) && parent.typeName === node) return false;
    if (ts.isImportSpecifier(parent) || ts.isExportSpecifier(parent) || ts.isImportClause(parent)) return false;
    if (ts.isLabeledStatement(parent) && parent.label === node) return false;
    return true;
  };
  const visit = (node) => {
    if (ts.isIdentifier(node) && RUNNER_GLOBALS.has(node.text) && !declared.has(node.text) && isValueReference(node)) {
      used.add(node.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  return [...used].sort();
}

// Extracts scriptc skip flags from a case literal; `=` matches exact test names, `$` matches suffixes.
function caseFlag(objectLiteral, mode) {
  const property = (owner, name) =>
    owner.properties.find((prop) => ts.isPropertyAssignment(prop) && prop.name.getText() === name)?.initializer;
  const flag = property(objectLiteral, 'scriptc');
  const title = property(objectLiteral, 'title');
  if (!flag || !ts.isObjectLiteralExpression(flag) || !title || !ts.isStringLiteralLike(title)) return undefined;
  const skip = property(flag, 'skip');
  if (!skip || !ts.isStringLiteralLike(skip)) return undefined;
  const reasonNode = property(flag, 'reason');
  const reason = reasonNode && ts.isStringLiteralLike(reasonNode) ? reasonNode.text : 'unspecified';
  const forms = property(flag, 'forms');
  const formNames = forms && ts.isArrayLiteralExpression(forms) ? forms.elements.map((form) => form.getText().slice(1, -1)) : [];
  let prefixes;
  if (mode === 'cloning') {
    prefixes = [`=clone - ${title.text}`];
  } else if (mode === 'serialization') {
    prefixes = formNames.length ? formNames.map((form) => `=${form} - ${title.text}`) : [`$ - ${title.text}`];
  } else {
    prefixes = formNames.length ? formNames.map((form) => `${title.text} — ${form}`) : [`${title.text} — `];
  }
  return {title: title.text, skip: skip.text, reason, prefixes, hasForms: formNames.length > 0};
}

/** Copies `entry` and every test file it reaches, rewritten for the native build; the `keepTitle` case stays in. */
function copySuite(entry, flags = {noRun: [], noCompile: [], reasons: new Map()}, copied = new Set(), keepTitle = undefined, noCompileTests = undefined) {
  if (copied.has(entry)) return flags;
  copied.add(entry);
  const target = copyPathOf(entry);
  const specifierFor = (specifier) => {
    if (specifier === 'vitest') {
      copySuite(RUNNER, flags, copied, keepTitle);
      return relativeSpecifier(target, copyPathOf(RUNNER));
    }
    if (SOURCE_EXPORTS[specifier]) return relativeSpecifier(target, SOURCE_EXPORTS[specifier]);
    if (!specifier.startsWith('.')) return undefined;
    const file = path.resolve(path.dirname(entry), specifier);
    // A test file is copied next to this one, so its relative specifier stays as written.
    if (isTestFile(file)) return void copySuite(file, flags, copied, keepTitle);
    return relativeSpecifier(target, file);
  };
  const rewritten = rewriteSuiteSource(entry, readFileSync(entry, 'utf8'), specifierFor, keepTitle, noCompileTests);
  flags.noRun.push(...rewritten.noRun);
  flags.noCompile.push(...rewritten.noCompile);
  for (const [prefix, reason] of rewritten.reasons) flags.reasons.set(prefix, reason);
  mkdirSync(path.dirname(target), {recursive: true});
  writeFileSync(target, rewritten.output);
  return flags;
}

/** `specifierFor` returns new specifier text or undefined to keep it; `no-compile` cases but `keepTitle` are cut. */
export function rewriteSuiteSource(fileName, text, specifierFor, keepTitle = undefined, noCompileTests = undefined) {
  const sourceFile = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const edits = [];
  const noRun = [];
  const noCompile = [];
  const reasons = new Map();
  const noCompileSet = noCompileTests?.length ? new Set(noCompileTests) : undefined;
  let hasVitestImport = false;
  for (const literal of moduleSpecifiers(sourceFile)) {
    if (literal.text === 'vitest') hasVitestImport = true;
    const replacement = specifierFor(literal.text);
    if (replacement !== undefined) edits.push({start: literal.getStart() + 1, end: literal.getEnd() - 1, text: replacement});
  }
  const mode = /[\\/]cloning[\\/]/.test(fileName)
    ? 'cloning'
    : /[\\/](?:format-)?serialization[\\/]/.test(fileName)
      ? 'serialization'
      : 'validation';
  const visit = (node) => {
    if (ts.isModuleDeclaration(node) && ts.isStringLiteral(node.name) && node.name.text === 'vitest') {
      edits.push({start: node.getFullStart(), end: node.getEnd(), text: ''});
      return;
    }
    if (
      noCompileSet &&
      ts.isExpressionStatement(node) &&
      ts.isCallExpression(node.expression) &&
      ts.isIdentifier(node.expression.expression) &&
      (node.expression.expression.text === 'it' || node.expression.expression.text === 'test') &&
      node.expression.arguments.length >= 2 &&
      ts.isStringLiteralLike(node.expression.arguments[0])
    ) {
      const title = node.expression.arguments[0].text;
      if (noCompileSet.has(title) && title !== keepTitle) {
        noCompile.push(`=${title}`);
        reasons.set(`=${title}`, 'standalone no-compile test');
        edits.push({start: node.getFullStart(), end: node.getEnd(), text: ''});
        return;
      }
    }
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const flag = caseFlag(prop.initializer, mode);
        if (!flag || flag.title === keepTitle) continue;
        if (flag.skip === 'no-run') {
          noRun.push(...flag.prefixes);
          for (const prefix of flag.prefixes) reasons.set(prefix, flag.reason);
        } else if (flag.skip === 'no-compile') {
          if (flag.hasForms) throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}": no-compile removes the whole case, it takes no forms`);
          noCompile.push(...flag.prefixes);
          for (const prefix of flag.prefixes) reasons.set(prefix, flag.reason);
          const end = text[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
          edits.push({start: prop.getFullStart(), end, text: ''});
        } else throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}" has unknown skip '${flag.skip}'`);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  if (!hasVitestImport && /\.(?:test|spec)\.ts$/.test(fileName)) {
    const globals = neededRunnerGlobals(sourceFile);
    if (globals.length > 0) {
      const runnerSpec = specifierFor('vitest');
      if (runnerSpec) edits.push({start: 0, end: 0, text: `import {${globals.join(', ')}} from '${runnerSpec}';\n`});
    }
  }
  let output = text;
  for (const edit of edits.sort((a, b) => b.start - a.start))
    output = output.slice(0, edit.start) + edit.text + output.slice(edit.end);
  return {output, noRun, noCompile, reasons};
}

// The runner's copy carries the flags: it registers those tests as skipped.
function writeRunnerFlags(noRunEntries, fixedTuples = false) {
  const runnerCopy = copyPathOf(RUNNER);
  const text = readFileSync(runnerCopy, 'utf8');
  const filled = text
    .replace('const NO_RUN_FORMS: string[] = [];', `const NO_RUN_FORMS: string[] = ${JSON.stringify(NO_RUN_FORMS)};`)
    .replace(
      'const NO_RUN_PREFIXES: [string, string[]][] = [];',
      `const NO_RUN_PREFIXES: [string, string[]][] = ${JSON.stringify(noRunEntries)};`
    )
    .replace('const FIXED_TUPLES = false;', `const FIXED_TUPLES = ${fixedTuples ? 'true' : 'false'};`);
  if (filled.split('const NO_RUN_').length !== 3 || (filled === text && (NO_RUN_FORMS.length || noRunEntries.length)))
    throw new Error('scriptc-suites: the flag lists in test/util/nativeRunner.ts moved; update writeRunnerFlags');
  writeFileSync(runnerCopy, filled);
}

// The generated modules import their types from `@mionjs/run-types/runtime`: point the package at the compiled
// copy of src/ in the output, so scriptc reads one copy of every module.
function linkPackage() {
  const exports = Object.fromEntries(
    Object.entries(PACKAGE_JSON.exports).map(([subpath, conditions]) => [subpath, conditions.source])
  );
  writeFileSync(path.join(OUT_DIR, 'package.json'), JSON.stringify({name: PACKAGE_JSON.name, type: 'module', exports}, null, 2));
  mkdirSync(path.join(OUT_DIR, 'node_modules/@mionjs'), {recursive: true});
  symlinkSync('../..', path.join(OUT_DIR, 'node_modules/@mionjs/run-types'));
}

// pnpm 11's `ignoreScripts` leaves scriptc's native compiler uninstalled; its install step only copies files.
function ensureScriptc() {
  const probe = spawnSync(SCRIPTC, ['--version'], {encoding: 'utf8'});
  if (probe.status === 0) return;
  console.log('-> scriptc: installing its native compiler (pnpm rebuild scriptc)');
  execFileSync('pnpm', ['rebuild', 'scriptc'], {cwd: REPO_ROOT, stdio: 'inherit'});
}

function compileCopies(stdout = 'inherit', extraArgs = []) {
  console.log(`-> mion compile --emit-mode ts${extraArgs.length ? ' ' + extraArgs.join(' ') : ''}`);
  const compileArgs = ['compile', '--tsconfig', TSCONFIG, '--emit-mode', 'ts', ...extraArgs, '--gen-dir', path.join(OUT_DIR, '.mion')];
  execFileSync(BINARY, [...compileArgs, '--log-style', 'lines'], {cwd: PACKAGE_ROOT, stdio: ['ignore', stdout, 'pipe']});
}

/** Lists flags a newer scriptc no longer needs: a `no-run` test that passes, a `no-compile` case that builds alone. */
function recheckFlags(suites, tasks, flagsBySuite, noRunBySuite, extraCompileArgs = []) {
  const stale = [];
  const unchecked = [];
  for (const suite of suites) {
    const key = suiteKey(suite);
    const binaries = tasks.filter((task) => task.suite === suite && existsSync(task.binary)).map((task) => task.binary);
    if (binaries.length === 0) continue;
    const native = new Map();
    for (const binary of binaries) {
      const run = spawnSync(binary, ['--run-skipped', '--suite', key], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
      for (const [name, status] of parseNativeResults(run.stdout ?? '')) native.set(name, status);
    }
    for (const name of noRunBySuite.get(key)) {
      if (native.get(name) === 'pass') stale.push(`no-run: ${name}`);
      // A crash ends the binary: the tests after it report nothing.
      else if (!native.has(name)) unchecked.push(`no-run: ${name}`);
    }
  }
  const runnerCopy = copyPathOf(RUNNER);
  for (const suite of suites) {
    const key = suiteKey(suite);
    const entry = path.join(TEST_ROOT, suiteRelPath(suite));
    const noCompileTests = NO_COMPILE_TESTS[key];
    for (const prefix of flagsBySuite.get(key).noCompile) {
      const title = prefix.startsWith('=clone - ')
        ? prefix.slice('=clone - '.length)
        : prefix.startsWith('=')
          ? prefix.slice(1)
          : prefix.startsWith('$ - ')
            ? prefix.slice('$ - '.length)
            : prefix.slice(0, -' — '.length);
      console.log(`-> recheck no-compile: ${key} "${title}"`);
      copySuite(entry, undefined, new Set([RUNNER]), title, noCompileTests);
      // mion compile rejecting the case means the flag is still needed, not that the lane failed.
      try {
        compileCopies('ignore', extraCompileArgs);
      } catch {
        continue;
      }
      const binary = path.join(BIN_DIR, 'recheck');
      const caseEntry = path.join(OUT_DIR, 'test/scriptc-suites', suiteRelPath(suite));
      const build = spawnSync(SCRIPTC, ['build', caseEntry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8'});
      if (build.status === 0) stale.push(`no-compile: ${key} "${title}" builds`);
    }
    if (flagsBySuite.get(key).noCompile.length) copySuite(entry, undefined, new Set([RUNNER]), undefined, noCompileTests);
  }
  // Back to the generated modules of the restored copies, for `--keep`.
  if (suites.some((suite) => flagsBySuite.get(suiteKey(suite)).noCompile.length)) compileCopies('ignore', extraCompileArgs);
  if (!existsSync(runnerCopy)) throw new Error('scriptc-suites: the recheck lost the runner copy');
  if (unchecked.length) console.log(`-> not rechecked, the binary stopped before them:\n  ${unchecked.join('\n  ')}`);
  console.log(stale.length ? `-> flags no longer needed:\n  ${stale.join('\n  ')}` : '-> no flag found stale');
}

function nodeResults(suites, vitestConfig = VITEST_CONFIG) {
  const reportFile = path.join(COPY_ROOT, 'vitest-report.json');
  const files = suites.map((suite) => `test/${suiteRelPath(suite)}`);
  spawnSync(
    'pnpm',
    [
      'exec',
      'vitest',
      'run',
      '--config',
      vitestConfig,
      '--fileParallelism=false',
      '--maxWorkers=1',
      '--reporter=json',
      `--outputFile=${reportFile}`,
      ...files,
    ],
    {cwd: PACKAGE_ROOT, stdio: ['ignore', 'ignore', 'inherit']}
  );
  if (!existsSync(reportFile)) throw new Error('scriptc-suites: vitest wrote no JSON report');
  const report = JSON.parse(readFileSync(reportFile, 'utf8'));
  const byFile = new Map();
  for (const file of report.testResults) byFile.set(path.relative(TEST_ROOT, file.name), {testResults: [file]});
  return byFile;
}

function matchesPattern(leafName, pattern) {
  if (pattern.startsWith('=')) return leafName === pattern.slice(1);
  if (pattern.startsWith('$')) return leafName.endsWith(pattern.slice(1));
  return leafName.startsWith(pattern);
}

function namesFor(node, prefixes) {
  return new Set(
    [...node.keys()].filter((name) =>
      prefixes.some((prefix) => matchesPattern(prefix.includes(' > ') ? name : name.split(' > ').at(-1), prefix))
    )
  );
}

function countReasons(node, prefixes, reasonsMap, defaultReason) {
  const counts = new Map();
  for (const name of node.keys()) {
    const leaf = name.split(' > ').at(-1);
    const matched = prefixes.find((prefix) => matchesPattern(prefix.includes(' > ') ? name : leaf, prefix));
    if (!matched) continue;
    const reason = reasonsMap.get(matched) ?? defaultReason;
    counts.set(reason, (counts.get(reason) ?? 0) + 1);
  }
  return counts;
}

function execAsync(file, args, options) {
  return new Promise((resolve) => {
    execFile(file, args, options, (error, stdout, stderr) => {
      resolve({status: error ? (typeof error.code === 'number' ? error.code : 1) : 0, stdout: stdout ?? '', stderr: stderr ?? ''});
    });
  });
}

async function runPool(items, concurrency, fn) {
  let next = 0;
  const workers = Array.from({length: Math.min(items.length, Math.max(1, concurrency))}, async () => {
    while (next < items.length) {
      const item = items[next++];
      await fn(item);
    }
  });
  await Promise.all(workers);
}

// Each entry is a list of [suiteName, groupName, fileBase, shardBounds?] specs combined into one shard binary
// (or split along shardBounds for StringFormat/DateTime which hit scriptc 0.5.1's per-binary SC2009 limit).
const ID_INTEGRITY_SHARDS = {
  validation: [
    [
      ['validation', 'REALWORLD', 'Realworld'],
      ['validation', 'ATOMIC', 'Atomic'],
      ['validation', 'ARRAY', 'Array'],
      ['validation', 'TUPLE', 'Tuple'],
    ],
    [
      ['validation', 'OBJECT', 'Object'],
      ['validation', 'UNION', 'Union'],
    ],
    [
      ['validation', 'TEMPLATE_LITERAL', 'TemplateLiteral'],
      ['validation', 'NATIVE', 'Native'],
      ['validation', 'CIRCULAR', 'Circular'],
      ['validation', 'UTILITY', 'Utility'],
      ['validation', 'TYPE_MAPPINGS', 'TypeMappings'],
      ['validation', 'DATETIME', 'DateTime'],
    ],
    [
      ['format-validation', 'REALWORLD', 'Realworld'],
      ['format-validation', 'STRUCTURAL_FORMAT', 'StructuralFormat'],
      ['format-validation', 'NUMBER_FORMAT', 'NumberFormat'],
      ['format-validation', 'BIGINT_FORMAT', 'BigintFormat'],
    ],
    [['format-validation', 'STRING_FORMAT', 'StringFormat', [11, 14, 24, 28, 54, 61]]],
    [['format-validation', 'DATETIME', 'DateTime', [3]]],
  ],
  serialization: [
    [
      ['serialization', 'REALWORLD', 'Realworld'],
      ['serialization', 'ATOMIC', 'Atomic'],
      ['serialization', 'ARRAYS', 'Arrays'],
      ['serialization', 'TUPLES', 'Tuples'],
      ['serialization', 'FUNCTIONS', 'Functions'],
    ],
    [['serialization', 'OBJECTS', 'Objects']],
    [
      ['serialization', 'RECORDS', 'Records'],
      ['serialization', 'UNIONS', 'Unions'],
      ['serialization', 'UTILITY_TYPES', 'UtilityTypes'],
    ],
    [
      ['serialization', 'ITERABLES', 'Iterables'],
      ['serialization', 'CIRCULAR_REFS', 'CircularRefs'],
      ['serialization', 'TEMPLATE_LITERALS', 'TemplateLiterals'],
      ['serialization', 'OTHERS', 'Others'],
      ['serialization', 'EXTRA_PARAMS', 'ExtraParams'],
      ['serialization', 'LARGE_OBJECTS', 'LargeObjects'],
      ['serialization', 'DATETIME', 'DateTime'],
    ],
    [
      ['format-serialization', 'REALWORLD', 'Realworld'],
      ['format-serialization', 'STRING_FORMAT', 'StringFormat'],
      ['format-serialization', 'NUMBER_FORMAT', 'NumberFormat'],
      ['format-serialization', 'BIGINT_FORMAT', 'BigintFormat'],
      ['format-serialization', 'DATETIME', 'DateTime'],
    ],
  ],
};

function shardDataFile(dataFile, base, shardBounds, suffix) {
  const dataText = readFileSync(dataFile, 'utf8');
  const sourceFile = ts.createSourceFile(dataFile, dataText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const caseProps = [];
  const visit = (node) => {
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const hasTitle = prop.initializer.properties.some(
          (inner) => ts.isPropertyAssignment(inner) && inner.name.getText() === 'title' && ts.isStringLiteralLike(inner.initializer)
        );
        if (hasTitle) caseProps.push(prop);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  const cuts = [0, ...shardBounds.filter((cut) => cut > 0 && cut < caseProps.length), caseProps.length];
  if (cuts.length <= 2) return [`${base}.ts`];
  const dir = path.dirname(dataFile);
  const names = [];
  for (let shard = 0; shard < cuts.length - 1; shard++) {
    let shardData = dataText;
    for (let i = caseProps.length - 1; i >= 0; i--) {
      if (i >= cuts[shard] && i < cuts[shard + 1]) continue;
      const prop = caseProps[i];
      const end = dataText[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
      shardData = shardData.slice(0, prop.getFullStart()) + shardData.slice(end);
    }
    const shardDataName = `${base}.${suffix}${shard}.ts`;
    writeFileSync(path.join(dir, shardDataName), shardData);
    names.push(shardDataName);
  }
  return names;
}

// Shards a suite along `shardBounds` (or per table batch for `idIntegrity`) to stay under scriptc 0.5.1's per-binary limits.
function shardEntries(suite) {
  const rel = suiteRelPath(suite);
  const entry = path.join(OUT_DIR, 'test/scriptc-suites', rel);
  const binary = path.join(BIN_DIR, suiteKey(suite).replaceAll(/[/:]/g, '-'));
  if (suite.idIntegrity) {
    const {describe: desc, assertFn, groups} = suite.idIntegrity;
    const outSuitesDir = path.join(OUT_DIR, 'test/scriptc-suites/suites');
    const idDir = path.dirname(entry);
    const base = path.basename(suite.name);
    const tasks = [];
    let shardIndex = 0;
    const caseType = groups === 'serialization' ? 'SerializationCase' : 'ValidationCase';
    const caseTypeFile = groups === 'serialization' ? '../serialization/types.ts' : '../validation/types.ts';
    const writeShard = (items) => {
      const shardEntry = path.join(idDir, `${base}.__shard${shardIndex}.test.ts`);
      const imports = items
        .map(({suiteName, groupName, dataName}, idx) => `import {${groupName} as G${idx}} from '../${suiteName}/${dataName}';`)
        .join('\n');
      const loops = items
        .map(
          ({suiteName, groupName}, idx) =>
            `  const c${idx}: Record<string, ${caseType}> = G${idx};\n` +
            `  for (const c of Object.values(c${idx})) it(\`${suiteName} / ${groupName} — \${c.title}\`, () => ${assertFn}(c));`
        )
        .join('\n');
      const code =
        `import {describe, it} from '../../util/nativeRunner.ts';\n` +
        `${imports}\n` +
        `import type {${caseType}} from '${caseTypeFile}';\n` +
        `import {${assertFn}} from '../../util/idIntegrityAsserts.ts';\n` +
        `describe(${JSON.stringify(desc)}, () => {\n${loops}\n});\n`;
      writeFileSync(shardEntry, code);
      tasks.push({suite, entry: shardEntry, binary: `${binary}__shard${shardIndex}`});
      shardIndex++;
    };
    for (const batch of ID_INTEGRITY_SHARDS[groups]) {
      if (batch.length === 1 && batch[0][3]?.length) {
        const [suiteName, groupName, fileBase, bounds] = batch[0];
        const dataFile = path.join(outSuitesDir, suiteName, `${fileBase}.ts`);
        const dataNames = shardDataFile(dataFile, fileBase, bounds, `__id_${base}_`);
        for (const dataName of dataNames) writeShard([{suiteName, groupName, dataName}]);
      } else {
        writeShard(batch.map(([suiteName, groupName, fileBase]) => ({suiteName, groupName, dataName: `${fileBase}.ts`})));
      }
    }
    return tasks;
  }
  if (!suite.shardBounds?.length) return [{suite, entry, binary}];
  const dataFile = path.join(OUT_DIR, 'test/scriptc-suites', rel.replace(/\.test\.ts$/, '.ts'));
  const testText = readFileSync(entry, 'utf8');
  const base = path.basename(suite.name);
  const dir = path.dirname(dataFile);
  const dataNames = shardDataFile(dataFile, base, suite.shardBounds, '__shard');
  if (dataNames.length <= 1) return [{suite, entry, binary}];
  return dataNames.map((shardDataName, shard) => {
    const shardEntry = path.join(dir, `${base}.__shard${shard}.test.ts`);
    writeFileSync(shardEntry, testText.replaceAll(`./${base}.ts`, `./${shardDataName}`));
    return {suite, entry: shardEntry, binary: `${binary}__shard${shard}`};
  });
}

function walkTestFiles(dir, prefix = '') {
  const found = [];
  for (const entry of readdirSync(dir, {withFileTypes: true})) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) found.push(...walkTestFiles(path.join(dir, entry.name), rel));
    else if (/\.(?:test|spec)\.ts$/.test(entry.name)) found.push(rel);
  }
  return found.sort();
}

async function runPass({suites, label, vitestConfig, extraCompileArgs, fixedTuples, recheck, summaryEntries}) {
  rmSync(COPY_ROOT, {recursive: true, force: true});
  const flagsBySuite = new Map();
  const noRunEntries = [];
  for (const suite of suites) {
    const key = suiteKey(suite);
    const flags = copySuite(
      path.join(TEST_ROOT, suiteRelPath(suite)),
      undefined,
      undefined,
      undefined,
      NO_COMPILE_TESTS[key]
    );
    if (suite.idIntegrity) {
      const mapTitle = (prefix) =>
        prefix.startsWith('$ - ')
          ? prefix.slice('$ - '.length)
          : prefix.endsWith(' — ')
            ? prefix.slice(0, -' — '.length)
            : prefix;
      const mappedNoCompile = [];
      const mappedNoRun = [];
      const mappedReasons = new Map();
      for (const prefix of flags.noCompile) {
        const pattern = `$ — ${mapTitle(prefix)}`;
        mappedNoCompile.push(pattern);
        if (flags.reasons.has(prefix)) mappedReasons.set(pattern, flags.reasons.get(prefix));
      }
      if (suite.idIntegrity.groups === 'serialization') {
        for (const prefix of flags.noRun) {
          if (!prefix.startsWith('$ - ')) continue;
          const pattern = `$ — ${mapTitle(prefix)}`;
          mappedNoRun.push(pattern);
          if (flags.reasons.has(prefix)) mappedReasons.set(pattern, flags.reasons.get(prefix));
        }
      }
      flags.noCompile = [...new Set(mappedNoCompile)];
      flags.noRun = [...new Set(mappedNoRun)];
      flags.reasons = mappedReasons;
    }
    if (NO_RUN_TESTS[key]) flags.noRun.push(...NO_RUN_TESTS[key]);
    flagsBySuite.set(key, flags);
    if (flags.noRun.length) noRunEntries.push([key, flags.noRun]);
  }
  writeRunnerFlags(noRunEntries, fixedTuples);
  compileCopies('inherit', extraCompileArgs);
  linkPackage();
  mkdirSync(BIN_DIR, {recursive: true});
  const nativeBySuite = new Map(suites.map((suite) => [suiteKey(suite), new Map()]));
  const noRunBySuite = new Map();
  const suiteKeysInPass = new Set(suites.map(suiteKey));
  const sourceMetaByKey = new Map();
  for (const [groups, batches] of Object.entries(ID_INTEGRITY_SHARDS)) {
    for (const batch of batches) {
      for (const [suiteName, groupName, fileBase] of batch) {
        sourceMetaByKey.set(`${suiteName}/${fileBase}`, {groups, suiteName, groupName, fileBase});
      }
    }
  }
  const piggybackByGroups = new Map();
  const piggybackedKeys = new Set();
  for (const suite of suites) {
    if (!suite.idIntegrity) continue;
    const {groups} = suite.idIntegrity;
    const allSourcesPresent = ID_INTEGRITY_SHARDS[groups].every((batch) =>
      batch.every(([suiteName, , fileBase]) => suiteKeysInPass.has(`${suiteName}/${fileBase}`))
    );
    if (!allSourcesPresent) continue;
    piggybackedKeys.add(suiteKey(suite));
    const list = piggybackByGroups.get(groups) ?? [];
    list.push(suite);
    piggybackByGroups.set(groups, list);
  }
  const tasks = suites.flatMap((suite) => (piggybackedKeys.has(suiteKey(suite)) ? [] : shardEntries(suite)));
  for (const task of tasks) {
    const meta = sourceMetaByKey.get(suiteKey(task.suite));
    const piggybacks = meta ? piggybackByGroups.get(meta.groups) : undefined;
    if (!piggybacks?.length) continue;
    task.piggyback = piggybacks;
    const entryText = readFileSync(task.entry, 'utf8');
    const dataMatch = entryText.match(new RegExp(`from '\\./(${meta.fileBase}(?:\\.__shard\\d+)?\\.ts)'`));
    const dataName = dataMatch ? dataMatch[1] : `${meta.fileBase}.ts`;
    const caseType = meta.groups === 'serialization' ? 'SerializationCase' : 'ValidationCase';
    const caseTypeFile = meta.groups === 'serialization' ? '../serialization/types.ts' : '../validation/types.ts';
    const assertFns = [...new Set(piggybacks.map((p) => p.idIntegrity.assertFn))].join(', ');
    const blocks = piggybacks
      .map(
        (p) =>
          `describe(${JSON.stringify(p.idIntegrity.describe)}, () => {\n` +
          `  for (const c of Object.values(__idCases)) it(\`${meta.suiteName} / ${meta.groupName} — \${c.title}\`, () => ${p.idIntegrity.assertFn}(c));\n` +
          `});`
      )
      .join('\n');
    const appendix =
      `\nimport {${meta.groupName} as __idGroup} from './${dataName}';\n` +
      `import type {${caseType} as __IdCase} from '${caseTypeFile}';\n` +
      `import {${assertFns}} from '../../util/idIntegrityAsserts.ts';\n` +
      `const __idCases: Record<string, __IdCase> = __idGroup;\n` +
      `${blocks}\n`;
    writeFileSync(task.entry, entryText + appendix);
  }
  const concurrency = availableParallelism();
  let failed = false;
  console.log(
    `-> scriptc build + run [${label}] (${suites.length} entries, ${tasks.length} binaries, concurrency ${Math.min(tasks.length, concurrency)})`
  );
  await runPool(tasks, concurrency, async ({suite, entry, binary, piggyback}) => {
    const key = suiteKey(suite);
    const build = await execAsync(SCRIPTC, ['build', entry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
    if (build.status !== 0) {
      console.error(`scriptc-suites: scriptc build failed for ${key}\n${build.stdout}${build.stderr}`);
      failed = true;
      return;
    }
    const suiteArg = piggyback?.length ? [key, ...piggyback.map(suiteKey)].join(',') : key;
    const run = await execAsync(binary, ['--suite', suiteArg], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
    const merged = nativeBySuite.get(key);
    for (const [name, status] of parseNativeResults(run.stdout)) {
      const target = piggyback?.find((p) => name.startsWith(p.idIntegrity.describe + ' > '));
      if (target) nativeBySuite.get(suiteKey(target)).set(name, status);
      else merged.set(name, status);
    }
  });
  if (failed) throw new Error(`scriptc-suites: build failed [${label}]`);
  console.log(`-> vitest (${label})`);
  const nodeByFile = nodeResults(suites, vitestConfig);
  for (const suite of suites) {
    const key = suiteKey(suite);
    const rel = suiteRelPath(suite);
    const node = parseVitestResults(nodeByFile.get(rel) ?? {testResults: []});
    const native = nativeBySuite.get(key);
    const copied = flagsBySuite.get(key);
    const deserializeNoRun = [...node.keys()].filter((name) => NO_RUN_FORMS.some((form) => name.endsWith(' — ' + form)));
    const noRun = new Set([...deserializeNoRun, ...namesFor(node, copied.noRun)]);
    const unmatched = [...copied.noRun, ...copied.noCompile].filter((prefix) => namesFor(node, [prefix]).size === 0);
    noRunBySuite.set(key, noRun);
    const flags = {noRun, noCompile: namesFor(node, copied.noCompile), unmatched, expected: suite};
    const problems = compareSuite({node, native, flags});
    const totals = summarize({node, native, flags});
    const noRunReasons = countReasons(node, copied.noRun, copied.reasons, 'scriptc runtime limit');
    if (deserializeNoRun.length) {
      noRunReasons.set('new Function (deserialize form)', (noRunReasons.get('new Function (deserialize form)') ?? 0) + deserializeNoRun.length);
    }
    const noCompileReasons = countReasons(node, copied.noCompile, copied.reasons, 'scriptc compile limit');
    summaryEntries.push({kind: suite.kind ?? 'suite', totals, noRunReasons, noCompileReasons});
    console.log(
      `-> ${key}: ${totals.total} tests, ${totals.passed} passed in the binary, ` +
        `${totals.skipped} skipped at run time (no-run), ${totals.leftOut} left out of the build (no-compile)`
    );
    if (problems.length > 0) {
      failed = true;
      console.error(`scriptc-suites: ${key} differs between node and the binary:\n  ${problems.join('\n  ')}`);
    }
  }
  if (recheck) recheckFlags(suites, tasks, flagsBySuite, noRunBySuite, extraCompileArgs);
  return failed;
}

async function main() {
  const args = process.argv.slice(2);
  const keep = args.includes('--keep');
  const recheck = args.includes('--recheck-flags');
  const only = args.includes('--suite') ? args[args.indexOf('--suite') + 1] : '';
  const allDefault = [
    ...SUITES.map((s) => ({...s, kind: 'suite'})),
    ...FEATURES.map((f) => ({...f, kind: 'feature'})),
  ];
  const allFixedTuples = FIXED_TUPLES.map((f) => ({...f, kind: 'fixed-tuples'}));
  const allKeys = [...allDefault, ...allFixedTuples].map(suiteKey);
  if (args.includes('--suite') && !only) {
    console.error(`scriptc-suites: --suite needs a name. Try: ${allKeys.slice(0, 10).join(' | ')} ...`);
    process.exit(2);
  }
  const filters = only ? only.split(',').filter(Boolean) : [];
  const matchesFilter = (entry) => {
    if (filters.length === 0) return true;
    const key = suiteKey(entry);
    return filters.some((f) => (f.endsWith('/') || f.endsWith(':') ? key.startsWith(f) : key === f));
  };
  const suites = allDefault.filter(matchesFilter);
  const fixedSuites = allFixedTuples.filter(matchesFilter);
  if (suites.length === 0 && fixedSuites.length === 0) {
    console.error(`scriptc-suites: unknown --suite '${only}'.`);
    process.exit(2);
  }
  if (!existsSync(BINARY)) {
    console.error('scriptc-suites: mion-bin/mion is missing — run `pnpm miondevx core build` first.');
    process.exit(1);
  }
  if (!only) {
    const diskFiles = walkTestFiles(path.join(TEST_ROOT, 'suites'), 'suites');
    const coveredFiles = [...allDefault, ...allFixedTuples].map(suiteRelPath);
    const coverageProblems = findCoverageProblems({diskFiles, coveredFiles, jsOnlyEntries: JS_ONLY_FILES});
    if (coverageProblems.length > 0) {
      console.error(`scriptc-suites: test file coverage check failed:\n  ${coverageProblems.join('\n  ')}`);
      process.exit(1);
    }
  }
  let failed = false;
  const summaryEntries = [];
  try {
    ensureScriptc();
    if (suites.length > 0) {
      const passFailed = await runPass({
        suites,
        label: 'runtypes-ts',
        vitestConfig: VITEST_CONFIG,
        extraCompileArgs: [],
        fixedTuples: false,
        recheck,
        summaryEntries,
      });
      if (passFailed) failed = true;
    }
    if (fixedSuites.length > 0) {
      const passFailed = await runPass({
        suites: fixedSuites,
        label: 'runtypes-fixed-tuples',
        vitestConfig: FIXED_TUPLES_VITEST_CONFIG,
        extraCompileArgs: ['--fixed-tuples'],
        fixedTuples: true,
        recheck,
        summaryEntries,
      });
      if (passFailed) failed = true;
    }
    console.log(formatRunSummary(summarizeRun({entries: summaryEntries, jsOnlyCount: JS_ONLY_FILES.length})));
  } catch (error) {
    failed = true;
    if (!(error && typeof error === 'object' && 'status' in error)) console.error(String(error?.message ?? error));
    else if (error.stderr) console.error(String(error.stderr));
  } finally {
    if (keep) console.log(`-> --keep: left ${path.relative(REPO_ROOT, COPY_ROOT)} in place`);
    else rmSync(COPY_ROOT, {recursive: true, force: true});
  }
  if (failed) process.exitCode = 1;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await main();

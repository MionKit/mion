// Builds run-types suites as scriptc native binaries and checks they pass the same tests as node, by test name.
// Copies live in test/scriptc-suites/ (gitignored, removed unless --keep); `no-run` cases build but report skipped.
import {execFile, execFileSync, spawnSync} from 'node:child_process';
import {existsSync, mkdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {compareSuite, parseNativeResults, parseVitestResults, summarize} from '../lib/scriptc-compare.mjs';

const REPO_ROOT = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '../..');
const PACKAGE_ROOT = path.join(REPO_ROOT, 'packages/run-types');
const TEST_ROOT = path.join(PACKAGE_ROOT, 'test');
const COPY_ROOT = path.join(TEST_ROOT, 'scriptc-suites');
const OUT_DIR = path.join(COPY_ROOT, '.out');
const BIN_DIR = path.join(COPY_ROOT, '.bin');
const BINARY = path.join(REPO_ROOT, 'mion-bin/mion');
const TSCONFIG = path.join(PACKAGE_ROOT, 'tsconfig.scriptc.json');
const VITEST_CONFIG = path.join(PACKAGE_ROOT, 'vitest.ts-emit.config.ts');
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
};

// Standalone `.test.ts` `it(...)` tests flagged `no-compile` (scriptc 0.5.1: branded URL SC2008, Temporal SC2020).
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
};

const PACKAGE_JSON = JSON.parse(readFileSync(path.join(PACKAGE_ROOT, 'package.json'), 'utf8'));
const SOURCE_EXPORTS = Object.fromEntries(
  Object.entries(PACKAGE_JSON.exports).map(
    ([subpath, conditions]) => [path.posix.join('@mionjs/run-types', subpath), path.join(PACKAGE_ROOT, conditions.source)]
  )
);

function relativeSpecifier(fromFile, toFile) {
  const relative = path.relative(path.dirname(fromFile), toFile).split(path.sep).join('/');
  return relative.startsWith('.') ? relative : './' + relative;
}

const copyPathOf = (file) => path.join(COPY_ROOT, path.relative(TEST_ROOT, file));
const isTestFile = (file) => file.startsWith(TEST_ROOT + path.sep) && !file.startsWith(COPY_ROOT + path.sep);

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

// Extracts scriptc skip flags from a case literal; `=` matches exact test names, `$` matches suffixes.
function caseFlag(objectLiteral, isSerialization) {
  const property = (owner, name) =>
    owner.properties.find((prop) => ts.isPropertyAssignment(prop) && prop.name.getText() === name)?.initializer;
  const flag = property(objectLiteral, 'scriptc');
  const title = property(objectLiteral, 'title');
  if (!flag || !ts.isObjectLiteralExpression(flag) || !title || !ts.isStringLiteralLike(title)) return undefined;
  const skip = property(flag, 'skip');
  if (!skip || !ts.isStringLiteralLike(skip)) return undefined;
  const forms = property(flag, 'forms');
  const formNames = forms && ts.isArrayLiteralExpression(forms) ? forms.elements.map((form) => form.getText().slice(1, -1)) : [];
  const prefixes = isSerialization
    ? formNames.length
      ? formNames.map((form) => `=${form} - ${title.text}`)
      : [`$ - ${title.text}`]
    : formNames.length
      ? formNames.map((form) => `${title.text} — ${form}`)
      : [`${title.text} — `];
  return {title: title.text, skip: skip.text, prefixes, hasForms: formNames.length > 0};
}

/** Copies `entry` and every test file it reaches, rewritten for the native build; the `keepTitle` case stays in. */
function copySuite(entry, flags = {noRun: [], noCompile: []}, copied = new Set(), keepTitle = undefined, noCompileTests = undefined) {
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
  const noCompileSet = noCompileTests?.length ? new Set(noCompileTests) : undefined;
  for (const literal of moduleSpecifiers(sourceFile)) {
    const replacement = specifierFor(literal.text);
    if (replacement !== undefined) edits.push({start: literal.getStart() + 1, end: literal.getEnd() - 1, text: replacement});
  }
  const isSerialization =
    fileName.includes(`${path.sep}serialization${path.sep}`) ||
    fileName.includes('/serialization/') ||
    fileName.includes(`${path.sep}format-serialization${path.sep}`) ||
    fileName.includes('/format-serialization/');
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
      node.expression.expression.text === 'it' &&
      node.expression.arguments.length >= 2 &&
      ts.isStringLiteralLike(node.expression.arguments[0])
    ) {
      const title = node.expression.arguments[0].text;
      if (noCompileSet.has(title) && title !== keepTitle) {
        noCompile.push(`=${title}`);
        edits.push({start: node.getFullStart(), end: node.getEnd(), text: ''});
        return;
      }
    }
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const flag = caseFlag(prop.initializer, isSerialization);
        if (!flag || flag.title === keepTitle) continue;
        if (flag.skip === 'no-run') noRun.push(...flag.prefixes);
        else if (flag.skip === 'no-compile') {
          if (flag.hasForms) throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}": no-compile removes the whole case, it takes no forms`);
          noCompile.push(...flag.prefixes);
          const end = text[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
          edits.push({start: prop.getFullStart(), end, text: ''});
        } else throw new Error(`scriptc-suites: ${fileName}: case "${flag.title}" has unknown skip '${flag.skip}'`);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  let output = text;
  for (const edit of edits.sort((a, b) => b.start - a.start))
    output = output.slice(0, edit.start) + edit.text + output.slice(edit.end);
  return {output, noRun, noCompile};
}

// The runner's copy carries the flags: it registers those tests as skipped.
function writeRunnerFlags(noRunPrefixes) {
  const runnerCopy = copyPathOf(RUNNER);
  const text = readFileSync(runnerCopy, 'utf8');
  const filled = text
    .replace('const NO_RUN_FORMS: string[] = [];', `const NO_RUN_FORMS: string[] = ${JSON.stringify(NO_RUN_FORMS)};`)
    .replace('const NO_RUN_PREFIXES: string[] = [];', `const NO_RUN_PREFIXES: string[] = ${JSON.stringify(noRunPrefixes)};`);
  if (filled.split('const NO_RUN_').length !== 3 || (filled === text && (NO_RUN_FORMS.length || noRunPrefixes.length)))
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

function compileCopies(stdout = 'inherit') {
  console.log('-> mion compile --emit-mode ts');
  const compileArgs = ['compile', '--tsconfig', TSCONFIG, '--emit-mode', 'ts', '--gen-dir', path.join(OUT_DIR, '.mion')];
  execFileSync(BINARY, [...compileArgs, '--log-style', 'lines'], {cwd: PACKAGE_ROOT, stdio: ['ignore', stdout, 'pipe']});
}

/** Lists flags a newer scriptc no longer needs: a `no-run` test that passes, a `no-compile` case that builds alone. */
function recheckFlags(suites, flagsBySuite, noRunBySuite) {
  const stale = [];
  const unchecked = [];
  for (const suite of suites) {
    const binary = path.join(BIN_DIR, suite.name.replaceAll('/', '-'));
    if (!existsSync(binary)) continue;
    const run = spawnSync(binary, ['--run-skipped'], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
    const native = parseNativeResults(run.stdout ?? '');
    for (const name of noRunBySuite.get(suite.name)) {
      if (native.get(name) === 'pass') stale.push(`no-run: ${name}`);
      // A crash ends the binary: the tests after it report nothing.
      else if (!native.has(name)) unchecked.push(`no-run: ${name}`);
    }
  }
  const runnerCopy = copyPathOf(RUNNER);
  for (const suite of suites) {
    const entry = path.join(TEST_ROOT, 'suites', `${suite.name}.test.ts`);
    const noCompileTests = NO_COMPILE_TESTS[suite.name];
    for (const prefix of flagsBySuite.get(suite.name).noCompile) {
      const title = prefix.startsWith('=')
        ? prefix.slice(1)
        : prefix.startsWith('$ - ')
          ? prefix.slice('$ - '.length)
          : prefix.slice(0, -' — '.length);
      console.log(`-> recheck no-compile: ${suite.name} "${title}"`);
      copySuite(entry, undefined, new Set([RUNNER]), title, noCompileTests);
      // mion compile rejecting the case means the flag is still needed, not that the lane failed.
      try {
        compileCopies('ignore');
      } catch {
        continue;
      }
      const binary = path.join(BIN_DIR, 'recheck');
      const caseEntry = path.join(OUT_DIR, 'test/scriptc-suites/suites', `${suite.name}.test.ts`);
      const build = spawnSync(SCRIPTC, ['build', caseEntry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8'});
      if (build.status === 0) stale.push(`no-compile: ${suite.name} "${title}" builds`);
    }
    if (flagsBySuite.get(suite.name).noCompile.length) copySuite(entry, undefined, new Set([RUNNER]), undefined, noCompileTests);
  }
  // Back to the generated modules of the restored copies, for `--keep`.
  if (suites.some((suite) => flagsBySuite.get(suite.name).noCompile.length)) compileCopies('ignore');
  if (!existsSync(runnerCopy)) throw new Error('scriptc-suites: the recheck lost the runner copy');
  if (unchecked.length) console.log(`-> not rechecked, the binary stopped before them:\n  ${unchecked.join('\n  ')}`);
  console.log(stale.length ? `-> flags no longer needed:\n  ${stale.join('\n  ')}` : '-> no flag found stale');
}

function nodeResults(suites) {
  const reportFile = path.join(COPY_ROOT, 'vitest-report.json');
  const files = suites.map((suite) => `test/suites/${suite.name}.test.ts`);
  spawnSync(
    'pnpm',
    ['exec', 'vitest', 'run', '--config', VITEST_CONFIG, '--reporter=json', `--outputFile=${reportFile}`, ...files],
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

// Splits a compiled suite's exported case table into disjoint shards along `shardBounds` cut points so
// scriptc 0.5.1's per-binary branded-type lowering limit does not force working cases to be skipped.
function shardEntries(suite) {
  const entry = path.join(OUT_DIR, 'test/scriptc-suites/suites', `${suite.name}.test.ts`);
  const binary = path.join(BIN_DIR, suite.name.replaceAll('/', '-'));
  if (!suite.shardBounds?.length) return [{suite, entry, binary}];
  const dataFile = path.join(OUT_DIR, 'test/scriptc-suites/suites', `${suite.name}.ts`);
  const dataText = readFileSync(dataFile, 'utf8');
  const testText = readFileSync(entry, 'utf8');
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
  const cuts = [0, ...suite.shardBounds.filter((cut) => cut > 0 && cut < caseProps.length), caseProps.length];
  if (cuts.length <= 2) return [{suite, entry, binary}];
  const base = path.basename(suite.name);
  const dir = path.dirname(dataFile);
  const tasks = [];
  for (let shard = 0; shard < cuts.length - 1; shard++) {
    const keep = new Set(caseProps.slice(cuts[shard], cuts[shard + 1]));
    const edits = [];
    for (const prop of caseProps) {
      if (keep.has(prop)) continue;
      const end = dataText[prop.getEnd()] === ',' ? prop.getEnd() + 1 : prop.getEnd();
      edits.push({start: prop.getFullStart(), end, text: ''});
    }
    let shardData = dataText;
    for (const edit of edits.sort((a, b) => b.start - a.start))
      shardData = shardData.slice(0, edit.start) + edit.text + shardData.slice(edit.end);
    const shardDataName = `${base}.__shard${shard}.ts`;
    writeFileSync(path.join(dir, shardDataName), shardData);
    const shardEntry = path.join(dir, `${base}.__shard${shard}.test.ts`);
    writeFileSync(shardEntry, testText.replaceAll(`./${base}.ts`, `./${shardDataName}`));
    tasks.push({suite, entry: shardEntry, binary: `${binary}__shard${shard}`});
  }
  return tasks;
}

async function main() {
  const args = process.argv.slice(2);
  const keep = args.includes('--keep');
  const recheck = args.includes('--recheck-flags');
  const only = args.includes('--suite') ? args[args.indexOf('--suite') + 1] : '';
  if (args.includes('--suite') && !only) {
    console.error(`scriptc-suites: --suite needs a name. Try: ${SUITES.map((s) => s.name).join(' | ')}`);
    process.exit(2);
  }
  const suites = only ? SUITES.filter((suite) => (only.endsWith('/') ? suite.name.startsWith(only) : suite.name === only)) : SUITES;
  if (suites.length === 0) {
    console.error(`scriptc-suites: unknown --suite '${only}'. Try: ${SUITES.map((s) => s.name).join(' | ')}`);
    process.exit(2);
  }
  if (!existsSync(BINARY)) {
    console.error('scriptc-suites: mion-bin/mion is missing — run `pnpm miondevx core build` first.');
    process.exit(1);
  }
  let failed = false;
  try {
    ensureScriptc();
    rmSync(COPY_ROOT, {recursive: true, force: true});
    const flagsBySuite = new Map();
    const noRunPrefixes = [];
    for (const suite of suites) {
      const flags = copySuite(
        path.join(TEST_ROOT, 'suites', `${suite.name}.test.ts`),
        undefined,
        undefined,
        undefined,
        NO_COMPILE_TESTS[suite.name]
      );
      if (NO_RUN_TESTS[suite.name]) flags.noRun.push(...NO_RUN_TESTS[suite.name]);
      flagsBySuite.set(suite.name, flags);
      noRunPrefixes.push(...flags.noRun);
    }
    writeRunnerFlags(noRunPrefixes);
    compileCopies();
    linkPackage();
    mkdirSync(BIN_DIR, {recursive: true});
    const nativeBySuite = new Map(suites.map((suite) => [suite.name, new Map()]));
    const noRunBySuite = new Map();
    const tasks = suites.flatMap((suite) => shardEntries(suite));
    const concurrency = availableParallelism();
    console.log(`-> scriptc build + run (${suites.length} suites, ${tasks.length} binaries, concurrency ${Math.min(tasks.length, concurrency)})`);
    await runPool(tasks, concurrency, async ({suite, entry, binary}) => {
      const build = await execAsync(SCRIPTC, ['build', entry, '-o', binary], {cwd: OUT_DIR, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
      if (build.status !== 0) {
        console.error(`scriptc-suites: scriptc build failed for ${suite.name}\n${build.stdout}${build.stderr}`);
        failed = true;
        return;
      }
      const run = await execAsync(binary, [], {encoding: 'utf8', maxBuffer: 256 * 1024 * 1024});
      const merged = nativeBySuite.get(suite.name);
      for (const [name, status] of parseNativeResults(run.stdout)) merged.set(name, status);
    });
    if (failed) throw new Error('scriptc-suites: build failed');
    console.log('-> vitest (runtypes-ts)');
    const nodeByFile = nodeResults(suites);
    for (const suite of suites) {
      const node = parseVitestResults(nodeByFile.get(`suites/${suite.name}.test.ts`) ?? {testResults: []});
      const native = nativeBySuite.get(suite.name);
      const copied = flagsBySuite.get(suite.name);
      const noRun = new Set([
        ...[...node.keys()].filter((name) => NO_RUN_FORMS.some((form) => name.endsWith(' — ' + form))),
        ...namesFor(node, copied.noRun),
      ]);
      const unmatched = [...copied.noRun, ...copied.noCompile].filter((prefix) => namesFor(node, [prefix]).size === 0);
      noRunBySuite.set(suite.name, noRun);
      const flags = {noRun, noCompile: namesFor(node, copied.noCompile), unmatched, expected: suite};
      const problems = compareSuite({node, native, flags});
      const totals = summarize({node, native, flags});
      console.log(
        `-> ${suite.name}: ${totals.total} tests, ${totals.passed} passed in the binary, ` +
          `${totals.skipped} skipped at run time (no-run), ${totals.leftOut} left out of the build (no-compile)`
      );
      if (problems.length > 0) {
        failed = true;
        console.error(`scriptc-suites: ${suite.name} differs between node and the binary:\n  ${problems.join('\n  ')}`);
      }
    }
    if (recheck) recheckFlags(suites, flagsBySuite, noRunBySuite);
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

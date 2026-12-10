// Builds and runs native scriptc validation and parse (clone-only) benchmarks.
import {spawnSync} from 'node:child_process';
import {cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import ts from 'typescript';
import {REPO_ROOT} from '../../lib/env.mjs';
import {ensureScriptc, execAsync, runPool, SCRIPTC_BIN} from '../../lib/scriptc.mjs';
import {validationRoundFile} from './validation-rounds.mjs';

const BENCH_DIR = path.join(REPO_ROOT, 'container/benchmarks');
const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.join(BENCH_DIR, 'results');
const SCRIPTC_DIR = path.join(BENCH_DIR, 'scriptc');
const DIST_DIR = path.join(SCRIPTC_DIR, 'dist');
const MION_BIN = path.join(REPO_ROOT, 'mion-bin/mion');
const RUN_TYPES_PKG = path.join(REPO_ROOT, 'packages/run-types');
const RUN_TYPES_PKG_JSON = JSON.parse(readFileSync(path.join(RUN_TYPES_PKG, 'package.json'), 'utf8'));
const SERIALIZATION_SUITE_DIR = path.join(RUN_TYPES_PKG, 'test/suites/serialization');

const SCRIPTC_VALIDATION_COMPETITOR = 'mion (scriptc)';
const SCRIPTC_VALIDATION_SLUG = 'mion-scriptc';
const SCRIPTC_PARSE_COMPETITOR = 'mion (scriptc · parse · clone)';
const SCRIPTC_PARSE_SLUG = 'mion-scriptc-parse-clone';
const SCRIPTC_SERIALIZATION_COMPETITOR = 'scriptc (clone)';
const SCRIPTC_SERIALIZATION_SLUG = 'mion-scriptc-clone';

// Ordered groups in packages/run-types/test/suites/serialization/index.ts.
const SERIALIZATION_GROUPS = [
  {group: 'REALWORLD', file: 'Realworld.ts'},
  {group: 'ATOMIC', file: 'Atomic.ts'},
  {group: 'ARRAYS', file: 'Arrays.ts'},
  {group: 'OBJECTS', file: 'Objects.ts'},
  {group: 'RECORDS', file: 'Records.ts'},
  {group: 'TUPLES', file: 'Tuples.ts'},
  {group: 'FUNCTIONS', file: 'Functions.ts'},
  {group: 'UTILITY_TYPES', file: 'UtilityTypes.ts'},
  {group: 'UNIONS', file: 'Unions.ts'},
  {group: 'ITERABLES', file: 'Iterables.ts'},
  {group: 'CIRCULAR_REFS', file: 'CircularRefs.ts'},
  {group: 'TEMPLATE_LITERALS', file: 'TemplateLiterals.ts'},
  {group: 'OTHERS', file: 'Others.ts'},
  {group: 'EXTRA_PARAMS', file: 'ExtraParams.ts'},
  {group: 'LARGE_OBJECTS', file: 'LargeObjects.ts'},
  {group: 'DATETIME', file: 'DateTime.ts'},
];

// Recorded as not-supported in merged JSON so slowest-participant fairness applies.
const SCRIPTC_VALIDATION_SKIPS = new Map([
  ['ATOMIC.symbol', 'Symbol not supported in scriptc 0.5.1'],
  ['NATIVE.map_string_number', 'Map<string, number> -> Map<unknown, unknown> not supported in scriptc 0.5.1 (SC1090)'],
  ['NATIVE.promise_string', 'Promise in unknown[] not supported in scriptc 0.5.1 (SC2009)'],
  ['NATIVE.awaited_promise', 'Promise.resolve in sample array not supported in scriptc 0.5.1 (SC2009)'],
  ['TUPLE.full_mion_tuple', 'Heterogeneous 6-element tuple sample array union not supported in scriptc 0.5.1 (SC2003)'],
  ['TUPLE.tuple_multiple_trailing_optionals', 'Heterogeneous optional tuple sample array union not supported in scriptc 0.5.1 (SC2003)'],
  ['UNION.circular_union', 'Self-referential heterogeneous union sample array not supported in scriptc 0.5.1 (SC2009)'],
  ['OBJECT.rpc_error_class', 'Function-local generic class not supported in scriptc 0.5.1 (SC1090)'],
]);

export function scriptcValidationSkipReason(key) {
  const direct = SCRIPTC_VALIDATION_SKIPS.get(key);
  if (direct) return direct;
  if (key.startsWith('DATETIME.') && !/^DATETIME\.date($|_)/.test(key)) return 'Temporal not supported in scriptc 0.5.1';
  if (key.startsWith('CIRCULAR_REFS.')) return 'Cyclic sample construction via `any` mutation not supported in scriptc 0.5.1 (SC1090)';
  return null;
}

const SCRIPTC_PARSE_SKIPS = new Map([
  ['WIRE_TYPES.temporal_instant', 'Temporal not supported in scriptc 0.5.1'],
  ['WIRE_TYPES.url', 'URL not supported in scriptc 0.5.1'],
]);

function linkRunTypesPackage(dir, selfName = false) {
  const exportsMap = {};
  for (const [subpath, conditions] of Object.entries(RUN_TYPES_PKG_JSON.exports)) {
    const sourceRel = typeof conditions === 'string' ? conditions : conditions.source;
    if (sourceRel) exportsMap[subpath] = sourceRel;
  }
  if (selfName) {
    // scriptc resolves bare `@mionjs/run-types/*` imports through self-name references in outDir/package.json.
    const srcLink = path.join(dir, 'run-types-src');
    if (!existsSync(srcLink)) symlinkSync(path.join(RUN_TYPES_PKG, 'src'), srcLink);
    const selfExports = {};
    for (const [subpath, sourceRel] of Object.entries(exportsMap)) {
      selfExports[subpath] = sourceRel.replace(/^\.\/src\//, './run-types-src/');
    }
    writeFileSync(path.join(dir, 'package.json'), JSON.stringify({name: RUN_TYPES_PKG_JSON.name, type: 'module', exports: selfExports}, null, 2));
  }
  const pkgDir = path.join(dir, 'node_modules/@mionjs/run-types');
  rmSync(pkgDir, {recursive: true, force: true});
  mkdirSync(pkgDir, {recursive: true});
  writeFileSync(path.join(pkgDir, 'package.json'), JSON.stringify({name: RUN_TYPES_PKG_JSON.name, type: 'module', exports: exportsMap}, null, 2));
  symlinkSync(path.join(RUN_TYPES_PKG, 'src'), path.join(pkgDir, 'src'));
  const typesDest = path.join(dir, 'node_modules/@types');
  if (!existsSync(typesDest)) symlinkSync(path.join(REPO_ROOT, 'node_modules/@types'), typesDest);
}

function parseObjectLiteralProperties(file, varName) {
  const src = readFileSync(file, 'utf8');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  let declStart = 0;
  let obj = null;
  for (const stmt of sf.statements) {
    if (!ts.isVariableStatement(stmt)) continue;
    for (const decl of stmt.declarationList.declarations) {
      if (ts.isIdentifier(decl.name) && decl.name.text === varName && decl.initializer && ts.isObjectLiteralExpression(decl.initializer)) {
        declStart = stmt.getStart(sf);
        obj = decl.initializer;
      }
    }
  }
  if (!obj) throw new Error(`scriptc-bench: could not find ${varName} in ${file}`);
  const header = src.slice(0, declStart);
  const entries = [];
  for (const prop of obj.properties) {
    if (!ts.isPropertyAssignment(prop)) continue;
    const key = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
    if (!key) continue;
    entries.push({key, text: prop.initializer.getText(sf)});
  }
  return {header, entries};
}

// AST-level removal so nested sample keys with the same name stay untouched.
export function stripSkippedCasesFromFile(file, skippedNames) {
  if (skippedNames.size === 0) return;
  const src = readFileSync(file, 'utf8');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const removals = [];
  for (const stmt of sf.statements) {
    if (!ts.isVariableStatement(stmt)) continue;
    for (const decl of stmt.declarationList.declarations) {
      if (!decl.initializer) continue;
      let init = decl.initializer;
      while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
      if (!init || !ts.isObjectLiteralExpression(init)) continue;
      for (const prop of init.properties) {
        if (!ts.isPropertyAssignment(prop)) continue;
        const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
        if (name && skippedNames.has(name)) {
          let end = prop.getEnd();
          while (end < src.length && (src[end] === ' ' || src[end] === '\t')) end++;
          if (src[end] === ',') end++;
          removals.push([prop.getFullStart(), end]);
        }
      }
    }
  }
  if (removals.length === 0) return;
  removals.sort((a, b) => b[0] - a[0]);
  let out = src;
  for (const [start, end] of removals) out = out.slice(0, start) + out.slice(end);
  writeFileSync(file, out);
}

function collectSharedCaseMeta(casesDir) {
  const meta = [];
  const visit = (dir, suite) => {
    for (const entry of readdirSync(dir, {withFileTypes: true}).sort((a, b) => a.name.localeCompare(b.name))) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === 'json-schema') continue;
        visit(full, entry.name);
        continue;
      }
      if (!entry.name.endsWith('.ts') || entry.name === 'types.ts' || (entry.name === 'index.ts' && suite !== 'realworld' && suite !== 'strict')) continue;
      const src = readFileSync(full, 'utf8');
      const sf = ts.createSourceFile(full, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
      for (const stmt of sf.statements) {
        if (!ts.isVariableStatement(stmt)) continue;
        for (const decl of stmt.declarationList.declarations) {
          if (!ts.isIdentifier(decl.name) || !decl.initializer) continue;
          let init = decl.initializer;
          while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
          if (!init || !ts.isObjectLiteralExpression(init)) continue;
          const group = decl.name.text;
          const relFile = path.relative(casesDir, full).split(path.sep).join('/');
          for (const prop of init.properties) {
            if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
            const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
            if (!name) continue;
            meta.push({key: `${group}.${name}`, suite, group, name, relFile});
          }
        }
      }
    }
  };
  visit(casesDir, '');
  return meta;
}

function parseEntryParts(text) {
  const sf = ts.createSourceFile('entry.ts', `const _ = ${text};`, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const stmt = sf.statements[0];
  if (!ts.isVariableStatement(stmt)) return {build: null, buildErrors: null};
  const init = stmt.declarationList.declarations[0]?.initializer;
  if (!init || ts.isIdentifier(init)) return {build: null, buildErrors: null};
  if (ts.isArrowFunction(init) || ts.isFunctionExpression(init)) return {build: init.getText(sf), buildErrors: null};
  if (ts.isObjectLiteralExpression(init)) {
    let build = null;
    let buildErrors = null;
    for (const prop of init.properties) {
      if (!ts.isPropertyAssignment(prop)) continue;
      const name = ts.isIdentifier(prop.name) || ts.isStringLiteralLike(prop.name) ? prop.name.text : null;
      if (name === 'build' && !ts.isIdentifier(prop.initializer)) build = prop.initializer.getText(sf);
      if (name === 'buildErrors' && !ts.isIdentifier(prop.initializer)) buildErrors = prop.initializer.getText(sf);
    }
    return {build, buildErrors};
  }
  return {build: null, buildErrors: null};
}

function bumpSummary(summary, status) {
  if (status === 'ok') summary.ok++;
  else if (status === 'fail') summary.fail++;
  else if (status === 'errored') summary.errored++;
  else summary.notSupported++;
}

function notSupportedMetric(detail = null) {
  return {status: 'not-supported', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail};
}

function prepareStage(mode) {
  const scriptcVersion = ensureScriptc();
  const stageDir = path.join(DIST_DIR, mode);
  const srcDir = path.join(stageDir, 'src');
  const outDir = path.join(stageDir, '.out');
  const binDir = path.join(stageDir, '.bin');
  rmSync(stageDir, {recursive: true, force: true});
  mkdirSync(srcDir, {recursive: true});
  cpSync(path.join(SCRIPTC_DIR, 'harness.ts'), path.join(srcDir, 'harness.ts'));
  return {scriptcVersion, stageDir, srcDir, outDir, binDir};
}

function stripSkippedCases(casesRoot, sharedMeta, isSkipped) {
  const skippedByFile = new Map();
  for (const item of sharedMeta) {
    if (!isSkipped(item.key)) continue;
    if (!skippedByFile.has(item.relFile)) skippedByFile.set(item.relFile, new Set());
    skippedByFile.get(item.relFile).add(item.name);
  }
  for (const [relFile, names] of skippedByFile) {
    stripSkippedCasesFromFile(path.join(casesRoot, relFile), names);
  }
}

async function finalizeStage(stageDir, outDir, binDir, shards, manifest) {
  const tsconfig = {
    compilerOptions: {
      target: 'ESNext',
      module: 'ESNext',
      moduleResolution: 'bundler',
      strict: true,
      skipLibCheck: true,
      types: ['node'],
      rewriteRelativeImportExtensions: true,
      noEmit: false,
      rootDir: '.',
      outDir: path.relative(stageDir, outDir),
    },
    include: ['src/**/*'],
  };
  writeFileSync(path.join(stageDir, 'tsconfig.json'), JSON.stringify(tsconfig, null, 2));
  linkRunTypesPackage(stageDir);
  const compile = spawnSync(
    MION_BIN,
    [
      'compile',
      '--tsconfig',
      path.join(stageDir, 'tsconfig.json'),
      '--emit-mode',
      'ts',
      '--fixed-tuples',
      '--gen-dir',
      path.join(outDir, '.mion'),
      '--log-style',
      'lines',
    ],
    {cwd: stageDir, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024}
  );
  if (compile.status !== 0) {
    throw new Error(`scriptc-bench: mion compile failed:\n${compile.stdout}\n${compile.stderr}`);
  }
  linkRunTypesPackage(outDir, true);
  mkdirSync(binDir, {recursive: true});
  const concurrency = Math.max(1, Math.min(4, availableParallelism()));
  const failures = [];
  await runPool(shards, concurrency, async (shard) => {
    const entry = path.join(outDir, 'src', shard.entryFile);
    const bin = path.join(binDir, shard.id);
    const build = await execAsync(SCRIPTC_BIN, ['build', entry, '-o', bin], {
      cwd: outDir,
      encoding: 'utf8',
      maxBuffer: 64 * 1024 * 1024,
    });
    if (build.status !== 0) failures.push({id: shard.id, output: `${build.stdout}\n${build.stderr}`.trim()});
  });
  if (failures.length > 0) {
    const summary = failures.map((failure) => `--- shard ${failure.id} ---\n${failure.output}`).join('\n');
    throw new Error(`scriptc-bench: scriptc build failed for ${failures.length} shard(s):\n${summary}`);
  }
  writeFileSync(path.join(stageDir, 'manifest.json'), JSON.stringify(manifest, null, 2));
  return manifest;
}

function runShards(mode, {timeMs, noTiming, caseFilter}) {
  const stageDir = path.join(DIST_DIR, mode);
  const binDir = path.join(stageDir, '.bin');
  const manifest = JSON.parse(readFileSync(path.join(stageDir, 'manifest.json'), 'utf8'));
  const args = ['--time-ms', String(timeMs)];
  if (noTiming) args.push('--no-timing');
  if (caseFilter) args.push('--case', caseFilter);
  const measured = new Map();
  for (const shard of manifest.shards) {
    const bin = path.join(binDir, shard.id);
    const run = spawnSync(bin, args, {encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
    if (run.status !== 0) {
      throw new Error(`scriptc-bench: ${mode} shard ${shard.id} exited ${run.status}:\n${run.stdout}\n${run.stderr}`);
    }
    for (const line of run.stdout.split('\n')) {
      if (!line.startsWith('@@scriptc-bench\t')) continue;
      const parsed = JSON.parse(line.slice('@@scriptc-bench\t'.length));
      measured.set(parsed.key, parsed);
    }
  }
  return {manifest, measured};
}

export async function buildScriptcParse(caseFilter = '') {
  const {scriptcVersion, stageDir, srcDir, outDir, binDir} = prepareStage('parse');
  const parseCasesDir = path.join(srcDir, 'parse-cases');
  cpSync(path.join(BENCH_DIR, 'shared/parse-cases'), parseCasesDir, {recursive: true});
  cpSync(path.join(BENCH_DIR, 'shared/cases/types.ts'), path.join(srcDir, 'cases/types.ts'));
  cpSync(path.join(BENCH_DIR, 'shared/cases/realworld/index.ts'), path.join(srcDir, 'cases/realworld/index.ts'));

  const sharedMeta = collectSharedCaseMeta(parseCasesDir);
  stripSkippedCases(parseCasesDir, sharedMeta, (key) => SCRIPTC_PARSE_SKIPS.has(key));

  const {header, entries} = parseObjectLiteralProperties(path.join(BENCH_DIR, 'competitors/mion/parseCases.ts'), 'parseCloneCases');
  const entryMap = new Map(entries.map((entry) => [entry.key, entry.text]));
  const cleanedHeader = header
    .replaceAll('../../shared/parse-cases/', './parse-cases/')
    .replace(/^import type \{ParseCompetitorCases.*$/gm, '')
    .replace(/function twoPass[\s\S]*?\n\}\n/m, '');

  const byGroup = new Map();
  for (const item of sharedMeta) {
    if (SCRIPTC_PARSE_SKIPS.has(item.key)) continue;
    if (caseFilter && !item.key.toLowerCase().includes(caseFilter.toLowerCase())) continue;
    if (!byGroup.has(item.group)) byGroup.set(item.group, []);
    byGroup.get(item.group).push(item);
  }

  const shards = [];
  for (const [group, items] of byGroup) {
    const id = `parse-${group.toLowerCase()}`;
    const entryFile = `${id}.ts`;
    const lines = [
      `import '@mionjs/run-types/formats';`,
      `import type {SharedParseCase} from './parse-cases/types.ts';`,
      `import {keepSinksAlive, parseBenchConfig, runParseCase} from './harness.ts';`,
      `import {${group}} from './parse-cases/${items[0].relFile}';`,
      cleanedHeader,
      `const config = parseBenchConfig();`,
      `const groupCases: Record<string, SharedParseCase> = ${group};`,
    ];
    for (const item of items) {
      const expr = entryMap.get(item.key);
      if (!expr || expr === 'NOT_SUPPORTED') continue;
      lines.push(
        `runParseCase(${JSON.stringify(item.key)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => groupCases[${JSON.stringify(item.name)}].getSamples(), groupCases[${JSON.stringify(item.name)}].verifyDecoded, ${expr}, config);`
      );
    }
    lines.push(`if (keepSinksAlive() < 0) console.log('');`);
    writeFileSync(path.join(srcDir, entryFile), lines.join('\n') + '\n');
    shards.push({id, entryFile, group});
  }

  return finalizeStage(stageDir, outDir, binDir, shards, {
    scriptcVersion,
    shards,
    allCases: sharedMeta.map(({key, group, name}) => ({key, group, name})),
  });
}

export function runScriptcParse({timeMs = 50, noTiming = false, caseFilter = '', resultsDir = path.join(RESULTS_DIR, 'parse')} = {}) {
  const {manifest, measured} = runShards('parse', {timeMs, noTiming, caseFilter});
  const cases = [];
  const summary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const filterLower = caseFilter.toLowerCase();
  for (const item of manifest.allCases) {
    if (filterLower && !item.key.toLowerCase().includes(filterLower)) continue;
    const rec = measured.get(item.key) ?? {
      key: item.key,
      group: item.group,
      name: item.name,
      parse: notSupportedMetric(SCRIPTC_PARSE_SKIPS.get(item.key) ?? null),
    };
    bumpSummary(summary, rec.parse.status);
    cases.push(rec);
  }
  const result = {
    competitor: SCRIPTC_PARSE_COMPETITOR,
    slug: SCRIPTC_PARSE_SLUG,
    generatedAt: new Date().toISOString(),
    runtime: 'scriptc',
    env: {node: `scriptc ${manifest.scriptcVersion}`, timeMs, noTiming},
    cases,
    summary: {total: cases.length, parse: summary, fail: summary.fail, errored: summary.errored},
  };
  if (!caseFilter) {
    mkdirSync(resultsDir, {recursive: true});
    writeFileSync(path.join(resultsDir, `${SCRIPTC_PARSE_SLUG}.json`), JSON.stringify(result, null, 2) + '\n');
  }
  return result;
}

// Wraps only `invalid` arrays in `__asUnknownArray(...)` so `valid` samples stay typed structs instead of dynamic `any`.
export function normalizeValidationCaseFile(file) {
  const raw = readFileSync(file, 'utf8').replaceAll('as never', 'as any');
  const sf = ts.createSourceFile(file, raw, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const replacements = [];

  const wrapInvalidInReturn = (expr) => {
    let target = expr;
    while (target && ts.isParenthesizedExpression(target)) target = target.expression;
    if (!target || !ts.isObjectLiteralExpression(target)) return;
    for (const prop of target.properties) {
      if (!ts.isPropertyAssignment(prop)) continue;
      const name = ts.isIdentifier(prop.name) || ts.isStringLiteralLike(prop.name) ? prop.name.text : null;
      if (name !== 'invalid') continue;
      const init = prop.initializer;
      const start = init.getStart(sf);
      const end = init.getEnd();
      replacements.push({start, end, text: `__asUnknownArray(${raw.slice(start, end)})`});
    }
  };

  const visit = (node) => {
    if (ts.isPropertyAssignment(node) || ts.isMethodDeclaration(node)) {
      const name = ts.isIdentifier(node.name) || ts.isStringLiteralLike(node.name) ? node.name.text : null;
      if (name === 'getSamples') {
        const fn = ts.isPropertyAssignment(node) ? node.initializer : node;
        if (fn && (ts.isArrowFunction(fn) || ts.isFunctionExpression(fn) || ts.isMethodDeclaration(fn)) && fn.body) {
          if (ts.isBlock(fn.body)) {
            for (const stmt of fn.body.statements) {
              if (ts.isReturnStatement(stmt) && stmt.expression) wrapInvalidInReturn(stmt.expression);
            }
          } else {
            wrapInvalidInReturn(fn.body);
          }
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);

  if (replacements.length === 0) {
    if (raw !== readFileSync(file, 'utf8')) writeFileSync(file, raw);
    return;
  }
  replacements.sort((a, b) => b.start - a.start);
  let out = raw;
  for (const rep of replacements) out = out.slice(0, rep.start) + rep.text + out.slice(rep.end);
  out = `function __asUnknownArray(items: unknown[]): unknown[] {\n  return items;\n}\n${out}`;
  writeFileSync(file, out);
}

export async function buildScriptcValidation(caseFilter = '') {
  const {scriptcVersion, stageDir, srcDir, outDir, binDir} = prepareStage('validation');
  const casesDir = path.join(srcDir, 'cases');
  cpSync(path.join(BENCH_DIR, 'shared/cases'), casesDir, {recursive: true});

  const typesFile = path.join(casesDir, 'types.ts');
  if (existsSync(typesFile)) {
    writeFileSync(
      typesFile,
      readFileSync(typesFile, 'utf8').replace(
        'getSamples: () => {valid: unknown[]; invalid: unknown[]};',
        'getSamples: () => {valid: readonly unknown[]; invalid: readonly unknown[]};'
      )
    );
  }

  const normalizeStagedCases = (dir) => {
    for (const entry of readdirSync(dir, {withFileTypes: true})) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) normalizeStagedCases(full);
      else if (entry.name.endsWith('.ts') && entry.name !== 'types.ts') normalizeValidationCaseFile(full);
    }
  };
  normalizeStagedCases(casesDir);

  const sharedMeta = collectSharedCaseMeta(casesDir);
  stripSkippedCases(casesDir, sharedMeta, (key) => Boolean(scriptcValidationSkipReason(key)));

  const {header, entries} = parseObjectLiteralProperties(path.join(BENCH_DIR, 'competitors/mion/cases.ts'), 'cases');
  const entryMap = new Map(entries.map((entry) => [entry.key, entry.text]));
  const cleanedHeader = header.replace(/^import \{NOT_SUPPORTED.*$/gm, '').replace(/^import type \* as TFT.*$/gm, '');

  const byFile = new Map();
  for (const item of sharedMeta) {
    if (scriptcValidationSkipReason(item.key)) continue;
    if (caseFilter && !item.key.toLowerCase().includes(caseFilter.toLowerCase())) continue;
    const expr = entryMap.get(item.key);
    if (!expr || expr === 'NOT_SUPPORTED') continue;
    const fileKey = `${item.suite}/${item.group}`;
    if (!byFile.has(fileKey)) byFile.set(fileKey, []);
    byFile.get(fileKey).push(item);
  }

  const shards = [];
  for (const [fileKey, items] of byFile) {
    const group = items[0].group;
    const chunkSize = group === 'STRING_FORMAT' ? 12 : group === 'OBJECT' ? 16 : 100;
    for (let offset = 0; offset < items.length; offset += chunkSize) {
      const slice = items.slice(offset, offset + chunkSize);
      const id = `val-${fileKey.replace(/[^a-zA-Z0-9]+/g, '-').toLowerCase()}-${Math.floor(offset / chunkSize)}`;
      const entryFile = `${id}.ts`;
      const lines = [
        `import '@mionjs/run-types/formats';`,
        `import {keepSinksAlive, parseBenchConfig, runValidationCase} from './harness.ts';`,
        `import {${group}} from './cases/${slice[0].relFile}';`,
        cleanedHeader,
        `const config = parseBenchConfig();`,
      ];
      for (const item of slice) {
        const parts = parseEntryParts(entryMap.get(item.key));
        lines.push(
          `runValidationCase(${JSON.stringify(item.key)}, ${JSON.stringify(item.suite)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => ${group}[${JSON.stringify(item.name)}].getSamples(), ${parts.build ?? 'null'}, ${parts.buildErrors ?? 'null'}, config);`
        );
      }
      lines.push(`if (keepSinksAlive() < 0) console.log('');`);
      writeFileSync(path.join(srcDir, entryFile), lines.join('\n') + '\n');
      shards.push({id, entryFile, fileKey});
    }
  }

  return finalizeStage(stageDir, outDir, binDir, shards, {
    scriptcVersion,
    shards,
    allCases: sharedMeta.map(({key, suite, group, name}) => ({key, suite, group, name})),
  });
}

export function runScriptcValidationRound({round, timeMs = 50, noTiming = false, caseFilter = '', resultsDir = RESULTS_DIR} = {}) {
  const {manifest, measured} = runShards('validation', {timeMs, noTiming, caseFilter});
  const cases = [];
  const validateSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const errorsSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const filterLower = caseFilter.toLowerCase();
  for (const item of manifest.allCases) {
    if (filterLower && !item.key.toLowerCase().includes(filterLower)) continue;
    const reason = scriptcValidationSkipReason(item.key);
    const rec = measured.get(item.key) ?? {
      key: item.key,
      suite: item.suite,
      group: item.group,
      name: item.name,
      samplesOverridden: false,
      validate: notSupportedMetric(reason),
      validationErrors: notSupportedMetric(reason),
    };
    bumpSummary(validateSummary, rec.validate.status);
    bumpSummary(errorsSummary, rec.validationErrors.status);
    cases.push(rec);
  }
  const result = {
    competitor: SCRIPTC_VALIDATION_COMPETITOR,
    generatedAt: new Date().toISOString(),
    runtime: 'scriptc',
    skippedGroups: [],
    env: {node: `scriptc ${manifest.scriptcVersion}`, timeMs, noTiming, ...(round ? {round} : {})},
    cases,
    summary: {
      total: cases.length,
      validate: validateSummary,
      validationErrors: errorsSummary,
      fail: validateSummary.fail + errorsSummary.fail,
      errored: validateSummary.errored + errorsSummary.errored,
    },
  };
  if (!caseFilter) {
    const dest = round ? validationRoundFile(resultsDir, SCRIPTC_VALIDATION_SLUG, round) : path.join(resultsDir, `${SCRIPTC_VALIDATION_SLUG}.json`);
    mkdirSync(path.dirname(dest), {recursive: true});
    writeFileSync(dest, JSON.stringify(result, null, 2) + '\n');
  }
  return result;
}

const UNUSED_SERIALIZATION_THUNKS = new Set([
  'mutateEncoder',
  'mutateDecoder',
  'compactEncoder',
  'compactDecoder',
  'schemaEncoder',
  'schemaDecoder',
]);

function readSerializationGroupMeta(file, group) {
  const src = readFileSync(file, 'utf8');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const cases = [];
  for (const stmt of sf.statements) {
    if (!ts.isVariableStatement(stmt)) continue;
    for (const decl of stmt.declarationList.declarations) {
      if (!ts.isIdentifier(decl.name) || decl.name.text !== group || !decl.initializer) continue;
      let init = decl.initializer;
      while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
      if (!init || !ts.isObjectLiteralExpression(init)) continue;
      for (const prop of init.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
        if (!name) continue;
        let factoryThrows = false;
        let skipReason = null;
        let hasStringifyData = false;
        for (const member of prop.initializer.properties) {
          if (!ts.isPropertyAssignment(member) && !ts.isMethodDeclaration(member)) continue;
          const mname = ts.isIdentifier(member.name) || ts.isStringLiteralLike(member.name) ? member.name.text : null;
          if (mname === 'factoryThrows' && ts.isPropertyAssignment(member)) {
            factoryThrows = member.initializer.kind === ts.SyntaxKind.TrueKeyword;
          } else if (mname === 'getTestDataForStringify') {
            hasStringifyData = true;
          } else if (mname === 'scriptc' && ts.isPropertyAssignment(member) && ts.isObjectLiteralExpression(member.initializer)) {
            for (const sp of member.initializer.properties) {
              if (!ts.isPropertyAssignment(sp)) continue;
              const sname = ts.isIdentifier(sp.name) || ts.isStringLiteralLike(sp.name) ? sp.name.text : null;
              if (sname === 'reason' && ts.isStringLiteralLike(sp.initializer)) skipReason = sp.initializer.text;
              else if (sname === 'skip' && !skipReason && ts.isStringLiteralLike(sp.initializer)) skipReason = `scriptc ${sp.initializer.text}`;
            }
          }
        }
        cases.push({key: `${group}.${name}`, group, name, factoryThrows, skipReason, hasStringifyData});
      }
    }
  }
  return cases;
}

// Strips skipped cases and non-clone thunks so scriptc compiles only cloneEncoder + cloneDecoder.
function prepareSerializationGroupFile(file, group, skippedNames) {
  const src = readFileSync(file, 'utf8').replaceAll('as never', 'as any');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const removals = [];
  const removeProp = (prop) => {
    let end = prop.getEnd();
    while (end < src.length && (src[end] === ' ' || src[end] === '\t')) end++;
    if (src[end] === ',') end++;
    removals.push([prop.getFullStart(), end]);
  };
  for (const stmt of sf.statements) {
    if (!ts.isVariableStatement(stmt)) continue;
    for (const decl of stmt.declarationList.declarations) {
      if (!ts.isIdentifier(decl.name) || decl.name.text !== group || !decl.initializer) continue;
      let init = decl.initializer;
      while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
      if (!init || !ts.isObjectLiteralExpression(init)) continue;
      for (const prop of init.properties) {
        if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
        const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
        if (!name) continue;
        if (skippedNames.has(name)) {
          removeProp(prop);
          continue;
        }
        for (const member of prop.initializer.properties) {
          if (!ts.isPropertyAssignment(member) && !ts.isMethodDeclaration(member)) continue;
          const mname = ts.isIdentifier(member.name) || ts.isStringLiteralLike(member.name) ? member.name.text : null;
          if (mname && UNUSED_SERIALIZATION_THUNKS.has(mname)) removeProp(member);
        }
      }
    }
  }
  removals.sort((a, b) => b[0] - a[0]);
  let out = src;
  for (const [start, end] of removals) out = out.slice(0, start) + out.slice(end);
  writeFileSync(file, out);
}

export async function buildScriptcSerialization(caseFilter = '') {
  const {scriptcVersion, stageDir, srcDir, outDir, binDir} = prepareStage('serialization');
  const suiteDir = path.join(srcDir, 'serialization');
  mkdirSync(suiteDir, {recursive: true});

  writeFileSync(
    path.join(suiteDir, 'types.ts'),
    [
      `import type {JsonDecoderFn, JsonEncoderFn} from '@mionjs/run-types';`,
      `export interface ScriptcSkip { skip: 'no-compile' | 'no-run'; reason: string; version: string; }`,
      `export type SchemaThunk<F> = (() => F) | 'not-supported';`,
      `export interface SerializationCase {`,
      `  title: string;`,
      `  description?: string;`,
      `  serializeNotes?: string | string[];`,
      `  cloneEncoder: () => JsonEncoderFn;`,
      `  mutateEncoder?: () => JsonEncoderFn;`,
      `  compactEncoder?: () => JsonEncoderFn;`,
      `  cloneDecoder: () => JsonDecoderFn;`,
      `  mutateDecoder?: () => JsonDecoderFn;`,
      `  compactDecoder?: () => JsonDecoderFn;`,
      `  getTestData: () => {values: readonly unknown[]; deserializedValues?: readonly unknown[]};`,
      `  getTestDataForStringify?: () => {values: readonly unknown[]; deserializedValues?: readonly unknown[]};`,
      `  roundTripBestEffort?: boolean;`,
      `  idDivergent?: boolean;`,
      `  factoryThrows?: boolean;`,
      `  jsonStringifyThrows?: boolean;`,
      `  schemaEncoder?: SchemaThunk<JsonEncoderFn>;`,
      `  schemaDecoder?: SchemaThunk<JsonDecoderFn>;`,
      `  scriptc?: ScriptcSkip;`,
      `}`,
      ``,
    ].join('\n')
  );

  const allCases = [];
  const shards = [];
  const filterLower = caseFilter.toLowerCase();

  for (const {group, file} of SERIALIZATION_GROUPS) {
    const srcFile = path.join(SERIALIZATION_SUITE_DIR, file);
    const destFile = path.join(suiteDir, file);
    cpSync(srcFile, destFile);
    const meta = readSerializationGroupMeta(destFile, group);
    const skippedNames = new Set();
    const active = [];
    for (const item of meta) {
      if (item.factoryThrows) {
        skippedNames.add(item.name);
        continue;
      }
      allCases.push({key: item.key, group: item.group, name: item.name, skipReason: item.skipReason});
      if (item.skipReason) {
        skippedNames.add(item.name);
        continue;
      }
      if (filterLower && !item.key.toLowerCase().includes(filterLower)) {
        skippedNames.add(item.name);
        continue;
      }
      active.push(item);
    }
    if (active.length === 0) {
      rmSync(destFile, {force: true});
      continue;
    }
    prepareSerializationGroupFile(destFile, group, skippedNames);
    const id = `ser-${group.toLowerCase()}`;
    const entryFile = `${id}.ts`;
    const lines = [
      `import '@mionjs/run-types/formats';`,
      `import {keepSinksAlive, parseBenchConfig, runSerializationCase} from './harness.ts';`,
      `import {${group}} from './serialization/${file}';`,
      `const config = parseBenchConfig();`,
    ];
    for (const item of active) {
      const dataProp = item.hasStringifyData ? 'getTestDataForStringify' : 'getTestData';
      lines.push(
        `runSerializationCase(${JSON.stringify(item.key)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => ${group}[${JSON.stringify(item.name)}].${dataProp}().values, ${group}[${JSON.stringify(item.name)}].cloneEncoder, ${group}[${JSON.stringify(item.name)}].cloneDecoder, config);`
      );
    }
    lines.push(`if (keepSinksAlive() < 0) console.log('');`);
    writeFileSync(path.join(srcDir, entryFile), lines.join('\n') + '\n');
    shards.push({id, entryFile, group});
  }

  return finalizeStage(stageDir, outDir, binDir, shards, {
    scriptcVersion,
    shards,
    allCases,
  });
}

export function runScriptcSerialization({
  timeMs = 50,
  noTiming = false,
  caseFilter = '',
  resultsDir = path.join(RESULTS_DIR, 'serialization'),
} = {}) {
  const {manifest, measured} = runShards('serialization', {timeMs, noTiming, caseFilter});
  const cases = [];
  const summary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const filterLower = caseFilter.toLowerCase();
  for (const item of manifest.allCases) {
    if (filterLower && !item.key.toLowerCase().includes(filterLower)) continue;
    const rec = measured.get(item.key) ?? {
      key: item.key,
      group: item.group,
      name: item.name,
      serialization: {status: 'not-supported', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: item.skipReason ?? null},
    };
    bumpSummary(summary, rec.serialization.status);
    cases.push(rec);
  }
  const result = {
    competitor: SCRIPTC_SERIALIZATION_COMPETITOR,
    slug: SCRIPTC_SERIALIZATION_SLUG,
    generatedAt: new Date().toISOString(),
    runtime: 'scriptc',
    env: {node: `scriptc ${manifest.scriptcVersion}`, timeMs, noTiming},
    cases,
    summary: {total: cases.length, serialization: summary, fail: summary.fail, errored: summary.errored},
  };
  if (!caseFilter) {
    mkdirSync(resultsDir, {recursive: true});
    writeFileSync(path.join(resultsDir, `${SCRIPTC_SERIALIZATION_SLUG}.json`), JSON.stringify(result, null, 2) + '\n');
  }
  return result;
}

if (import.meta.main) {
  const cmd = process.argv[2];
  const timeMs = Number(process.env.MION_VALIDATION_BENCH_TIME_MS ?? 50);
  const noTiming = process.env.MION_VALIDATION_BENCH_NO_TIMING === '1';
  const caseFilter = process.env.MION_VALIDATION_BENCH_CASE ?? '';
  const round = process.env.MION_VALIDATION_BENCH_ROUND ? Number(process.env.MION_VALIDATION_BENCH_ROUND) : undefined;
  if (!Number.isFinite(timeMs) || timeMs <= 0) {
    console.error(`scriptc-bench: MION_VALIDATION_BENCH_TIME_MS must be a positive number; got '${process.env.MION_VALIDATION_BENCH_TIME_MS}'`);
    process.exit(2);
  }
  if (round !== undefined && (!Number.isInteger(round) || round < 1)) {
    console.error(`scriptc-bench: MION_VALIDATION_BENCH_ROUND must be a positive integer; got '${process.env.MION_VALIDATION_BENCH_ROUND}'`);
    process.exit(2);
  }
  try {
    if (cmd === 'build-validation') {
      await buildScriptcValidation(caseFilter);
    } else if (cmd === 'run-validation') {
      const res = runScriptcValidationRound({round, timeMs, noTiming, caseFilter});
      process.exit(res.summary.errored > 0 ? 1 : 0);
    } else if (cmd === 'build-parse') {
      await buildScriptcParse(caseFilter);
    } else if (cmd === 'run-parse') {
      const res = runScriptcParse({timeMs, noTiming, caseFilter});
      process.exit(res.summary.errored > 0 ? 1 : 0);
    } else if (cmd === 'build-serialization') {
      await buildScriptcSerialization(caseFilter);
    } else if (cmd === 'run-serialization') {
      const res = runScriptcSerialization({timeMs, noTiming, caseFilter});
      process.exit(res.summary.errored > 0 ? 1 : 0);
    } else {
      console.error('usage: scriptc-bench.mjs <build-validation|run-validation|build-parse|run-parse|build-serialization|run-serialization>');
      process.exit(2);
    }
  } catch (err) {
    console.error(err instanceof Error ? err.message : String(err));
    process.exit(1);
  }
}

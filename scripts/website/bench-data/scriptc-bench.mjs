import {spawnSync} from 'node:child_process';
import {cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import ts from 'typescript';
import {REPO_ROOT} from '../../lib/env.mjs';
import {ensureScriptc, execAsync, runPool, SCRIPTC_BIN, strictPinProblem} from '../../lib/scriptc.mjs';

const BENCH_DIR = path.join(REPO_ROOT, 'container/benchmarks');
const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.join(BENCH_DIR, 'results');
const SCRIPTC_DIR = path.join(BENCH_DIR, 'scriptc');
const DIST_DIR = path.join(SCRIPTC_DIR, 'dist');
const MION_BIN = path.join(REPO_ROOT, 'mion-bin/mion');
const RUN_TYPES_PKG = path.join(REPO_ROOT, 'packages/run-types');
const RUN_TYPES_PKG_JSON = JSON.parse(readFileSync(path.join(RUN_TYPES_PKG, 'package.json'), 'utf8'));
const SERIALIZATION_SUITE_DIR = path.join(RUN_TYPES_PKG, 'test/suites/serialization');

const SCRIPTC_PARSE_COMPETITOR = 'mion (scriptc · parse · clone)';
const SCRIPTC_PARSE_SLUG = 'mion-scriptc-parse-clone';
const SCRIPTC_SERIALIZATION_COMPETITOR = 'scriptc (clone)';
const SCRIPTC_SERIALIZATION_SLUG = 'mion-scriptc-clone';

const TYPED_VALIDATION_CASES = [
  {name: 'user_profile', type: 'UserProfile'},
  {name: 'nested_order', type: 'Order'},
  {name: 'api_request', type: 'ApiRequest'},
  {name: 'payment', type: 'Payment'},
  {name: 'batch_payload', type: 'BatchPayload'},
  {name: 'telemetry', type: 'Telemetry'},
];

export function readSerializationGroups() {
  const src = readFileSync(path.join(SERIALIZATION_SUITE_DIR, 'index.ts'), 'utf8');
  const imports = new Map([...src.matchAll(/import \{(\w+)\} from '\.\/([^']+)';/g)].map(([, group, file]) => [group, file]));
  const spec = src.match(/export const SERIALIZATION_SPEC = \{([\s\S]*?)\}/)?.[1] ?? '';
  return [...spec.matchAll(/\b([A-Z_]+)\b/g)]
    .map(([, group]) => ({group, file: imports.get(group)}))
    .filter((entry) => Boolean(entry.file));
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
  // The `scriptc` condition swaps in the unbranded collection types.
  const importsMap = Object.fromEntries(
    Object.entries(RUN_TYPES_PKG_JSON.imports).map(([alias, conditions]) => [alias, conditions.scriptc ?? conditions.source])
  );
  if (selfName) {
    // scriptc resolves bare `@mionjs/run-types/*` imports through self-name references in outDir/package.json.
    const srcLink = path.join(dir, 'run-types-src');
    if (!existsSync(srcLink)) symlinkSync(path.join(RUN_TYPES_PKG, 'src'), srcLink);
    const toSelf = (map) =>
      Object.fromEntries(Object.entries(map).map(([key, sourceRel]) => [key, sourceRel.replace(/^\.\/src\//, './run-types-src/')]));
    writeFileSync(
      path.join(dir, 'package.json'),
      JSON.stringify({name: RUN_TYPES_PKG_JSON.name, type: 'module', exports: toSelf(exportsMap), imports: toSelf(importsMap)}, null, 2)
    );
  }
  const pkgDir = path.join(dir, 'node_modules/@mionjs/run-types');
  rmSync(pkgDir, {recursive: true, force: true});
  mkdirSync(pkgDir, {recursive: true});
  writeFileSync(
    path.join(pkgDir, 'package.json'),
    JSON.stringify({name: RUN_TYPES_PKG_JSON.name, type: 'module', exports: exportsMap, imports: importsMap}, null, 2)
  );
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
            const hasVerifyDecoded = prop.initializer.properties.some(
              (member) =>
                (ts.isPropertyAssignment(member) || ts.isMethodDeclaration(member)) &&
                (ts.isIdentifier(member.name) || ts.isStringLiteralLike(member.name)) &&
                member.name.text === 'verifyDecoded'
            );
            meta.push({key: `${group}.${name}`, suite, group, name, relFile, hasVerifyDecoded});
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

async function finalizeStage(stageDir, outDir, binDir, shards, manifest, caseFilter = '') {
  const targetScriptc = shards.length > 0 && shards.every((shard) => shard.strict);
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
      // The staged run-types suites hold non-data members on purpose, to time how they are skipped.
      plugins: [{name: 'mion', onlyDataTypes: false}],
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
      ...(targetScriptc ? ['--target', 'scriptc'] : []),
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
    const options = {cwd: outDir, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024};
    if (shard.strict) {
      const strictArgs = ['build', '--strict', '--tier', 'static-only', '--print', 'diagnostics', entry, '-o', bin];
      const strict = await execAsync(SCRIPTC_BIN, strictArgs, options);
      const problem = strictPinProblem(shard.strictDiagnostics ?? {}, strict, caseFilter !== '');
      if (problem) {
        failures.push({id: shard.id, output: problem});
        return;
      }
      if (strict.status === 0) return;
      // Pinned findings only: the default build runs those functions on scriptc's dynamic tier.
      console.log(`-> ${shard.id}: strict build fails within its pin, built without --strict`);
    }
    const build = await execAsync(SCRIPTC_BIN, ['build', entry, '-o', bin], options);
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
      `import {keepSinksAlive, parseBenchConfig, runParseCase} from './harness.ts';`,
      `import {${group}} from './parse-cases/${items[0].relFile}';`,
      cleanedHeader,
      `const config = parseBenchConfig();`,
    ];
    for (const item of items) {
      const expr = entryMap.get(item.key);
      if (!expr || expr === 'NOT_SUPPORTED') continue;
      const verifyExpr = item.hasVerifyDecoded ? `${group}[${JSON.stringify(item.name)}].verifyDecoded` : 'undefined';
      lines.push(
        `runParseCase(${JSON.stringify(item.key)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => ${group}[${JSON.stringify(item.name)}].getSamples(), ${verifyExpr}, ${expr}, config);`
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

export async function buildTypedValidation(caseFilter = '') {
  const {scriptcVersion, stageDir, srcDir, outDir, binDir} = prepareStage('typed-validation');
  const casesDir = path.join(srcDir, 'typed-validation-cases');
  cpSync(path.join(BENCH_DIR, 'scriptc/typed-validation-cases'), casesDir, {recursive: true});

  const active = TYPED_VALIDATION_CASES.filter(
    (entry) => !caseFilter || `TYPED_VALIDATION.${entry.name}`.toLowerCase().includes(caseFilter.toLowerCase())
  );
  const typeImports = [...new Set(active.map((entry) => `type ${entry.type}`))].join(', ');
  const entryFile = 'typed-validation.ts';
  const lines = [
    `import '@mionjs/run-types/formats';`,
    `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';`,
    `import {keepSinksAlive, parseBenchConfig, runTypedValidationCase} from './harness.ts';`,
    `import {TYPED_VALIDATION${typeImports ? `, ${typeImports}` : ''}} from './typed-validation-cases/index.ts';`,
    `const config = parseBenchConfig();`,
  ];
  for (const item of active) {
    const key = `TYPED_VALIDATION.${item.name}`;
    lines.push(
      `runTypedValidationCase<${item.type}>(${JSON.stringify(key)}, 'TYPED_VALIDATION', ${JSON.stringify(item.name)}, () => TYPED_VALIDATION[${JSON.stringify(item.name)}].getSamples(), () => createValidateFn<${item.type}>(undefined, {typedInput: true}), () => { const fn = createGetValidationErrorsFn<${item.type}>(undefined, {typedInput: true}); return (v: ${item.type}) => fn(v).length === 0; }, () => createValidateFn<${item.type}>(), () => { const fn = createGetValidationErrorsFn<${item.type}>(); return (v: unknown) => fn(v).length === 0; }, config);`
    );
  }
  lines.push(`if (keepSinksAlive() < 0) console.log('');`);
  writeFileSync(path.join(srcDir, entryFile), lines.join('\n') + '\n');
  const shards = [{id: 'typed-validation', entryFile, group: 'TYPED_VALIDATION'}];

  return finalizeStage(stageDir, outDir, binDir, shards, {
    scriptcVersion,
    shards,
    allCases: TYPED_VALIDATION_CASES.map(({name}) => ({
      key: `TYPED_VALIDATION.${name}`,
      suite: 'typed-validation',
      group: 'TYPED_VALIDATION',
      name,
    })),
  });
}

function parseTypedValidationOutput(stdout) {
  const measured = new Map();
  for (const line of stdout.split('\n')) {
    if (!line.startsWith('@@scriptc-bench\t')) continue;
    const parsed = JSON.parse(line.slice('@@scriptc-bench\t'.length));
    measured.set(parsed.key, parsed);
  }
  return measured;
}

function buildTypedValidationResult({competitor, slug, runtime, envNode, manifest, measured, mode, timeMs, noTiming, caseFilter}) {
  const cases = [];
  const validateSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const errorsSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  const filterLower = caseFilter.toLowerCase();
  for (const item of manifest.allCases) {
    if (filterLower && !item.key.toLowerCase().includes(filterLower)) continue;
    const rec = measured.get(item.key);
    const metrics = rec?.[mode] ?? {validate: notSupportedMetric(), validationErrors: notSupportedMetric()};
    bumpSummary(validateSummary, metrics.validate.status);
    bumpSummary(errorsSummary, metrics.validationErrors.status);
    cases.push({
      key: item.key,
      suite: item.suite,
      group: item.group,
      name: item.name,
      samplesOverridden: false,
      validate: metrics.validate,
      validationErrors: metrics.validationErrors,
    });
  }
  return {
    competitor,
    slug,
    generatedAt: new Date().toISOString(),
    runtime,
    skippedGroups: [],
    env: {node: envNode, timeMs, noTiming},
    cases,
    summary: {
      total: cases.length,
      validate: validateSummary,
      validationErrors: errorsSummary,
      fail: validateSummary.fail + errorsSummary.fail,
      errored: validateSummary.errored + errorsSummary.errored,
    },
  };
}

export function runTypedValidation({
  timeMs = 50,
  noTiming = false,
  caseFilter = '',
  resultsDir = path.join(RESULTS_DIR, 'typed-validation'),
} = {}) {
  const stageDir = path.join(DIST_DIR, 'typed-validation');
  const outDir = path.join(stageDir, '.out');
  const binDir = path.join(stageDir, '.bin');
  const manifest = JSON.parse(readFileSync(path.join(stageDir, 'manifest.json'), 'utf8'));
  const args = ['--time-ms', String(timeMs)];
  if (noTiming) args.push('--no-timing');
  if (caseFilter) args.push('--case', caseFilter);

  const shard = manifest.shards[0];
  const scriptcRun = spawnSync(path.join(binDir, shard.id), args, {encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
  if (scriptcRun.status !== 0) {
    throw new Error(`scriptc-bench: typed-validation scriptc exited ${scriptcRun.status}:\n${scriptcRun.stdout}\n${scriptcRun.stderr}`);
  }
  const scriptcMeasured = parseTypedValidationOutput(scriptcRun.stdout);

  const nodeDir = path.join(stageDir, '.out-node');
  rmSync(nodeDir, {recursive: true, force: true});
  cpSync(outDir, nodeDir, {recursive: true, verbatimSymlinks: true});
  const distLink = path.join(nodeDir, 'run-types-dist');
  if (!existsSync(distLink)) symlinkSync(path.join(RUN_TYPES_PKG, 'dist'), distLink);
  const nodeExports = {};
  for (const [subpath, conditions] of Object.entries(RUN_TYPES_PKG_JSON.exports)) {
    const distRel = typeof conditions === 'string' ? conditions : conditions.default;
    if (distRel) nodeExports[subpath] = distRel.replace(/^\.\/dist\//, './run-types-dist/');
  }
  writeFileSync(path.join(nodeDir, 'package.json'), JSON.stringify({name: RUN_TYPES_PKG_JSON.name, type: 'module', exports: nodeExports}, null, 2));

  const nodeEntry = path.join(nodeDir, 'src', shard.entryFile);
  const nodeRun = spawnSync(process.execPath, [nodeEntry, ...args], {cwd: nodeDir, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
  if (nodeRun.status !== 0) {
    throw new Error(`scriptc-bench: typed-validation node exited ${nodeRun.status}:\n${nodeRun.stdout}\n${nodeRun.stderr}`);
  }
  const nodeMeasured = parseTypedValidationOutput(nodeRun.stdout);

  const results = [
    buildTypedValidationResult({
      competitor: 'mion (scriptc, typedInput)',
      slug: 'mion-scriptc-typed-input',
      runtime: 'scriptc',
      envNode: `scriptc ${manifest.scriptcVersion}`,
      manifest,
      measured: scriptcMeasured,
      mode: 'typed',
      timeMs,
      noTiming,
      caseFilter,
    }),
    buildTypedValidationResult({
      competitor: 'mion (scriptc, unknown)',
      slug: 'mion-scriptc-unknown',
      runtime: 'scriptc',
      envNode: `scriptc ${manifest.scriptcVersion}`,
      manifest,
      measured: scriptcMeasured,
      mode: 'unknown',
      timeMs,
      noTiming,
      caseFilter,
    }),
    buildTypedValidationResult({
      competitor: 'mion (node, typedInput)',
      slug: 'mion-node-typed-input',
      runtime: 'node',
      envNode: process.version,
      manifest,
      measured: nodeMeasured,
      mode: 'typed',
      timeMs,
      noTiming,
      caseFilter,
    }),
    buildTypedValidationResult({
      competitor: 'mion (node, unknown)',
      slug: 'mion-node-unknown',
      runtime: 'node',
      envNode: process.version,
      manifest,
      measured: nodeMeasured,
      mode: 'unknown',
      timeMs,
      noTiming,
      caseFilter,
    }),
  ];

  if (!caseFilter) {
    mkdirSync(resultsDir, {recursive: true});
    for (const result of results) {
      writeFileSync(path.join(resultsDir, `${result.slug}.json`), JSON.stringify(result, null, 2) + '\n');
    }
  }
  const errored = results.reduce((sum, r) => sum + r.summary.errored + r.summary.fail, 0);
  return {results, errored};
}

const UNUSED_SERIALIZATION_THUNKS = new Set([
  'mutateEncoder',
  'mutateDecoder',
  'compactEncoder',
  'compactDecoder',
  'schemaEncoder',
  'schemaDecoder',
]);

/** `defineXCase<T>({...})` with one object-literal argument, else null. */
function defineCaseCall(node) {
  if (!ts.isCallExpression(node) || !ts.isIdentifier(node.expression)) return null;
  if (!/^define\w*Case$/.test(node.expression.text) || node.arguments.length !== 1) return null;
  return ts.isObjectLiteralExpression(node.arguments[0]) ? node : null;
}

function stageSerializationGroupFile(srcFile, destFile, group, filterLower) {
  // The staged copy runs without the vitest helpers: drop their imports, box `untyped(x)` as `(<any>x)`.
  const src = readFileSync(srcFile, 'utf8')
    .replaceAll('as never', 'as any')
    .replace(/^import \{[^}]*\} from '\.\.\/\.\.\/util\/(?:serializationAsserts|untyped)\.ts';\n/gm, '')
    .replace(/\buntyped\(/g, '(<any>');
  const sf = ts.createSourceFile(srcFile, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const allCases = [];
  const active = [];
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
      // The table type names the run objects; the staged table holds the raw cases, so let TS infer it.
      if (decl.type) removals.push([decl.name.getEnd(), decl.type.getEnd()]);
      let init = decl.initializer;
      while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
      if (!init || !ts.isObjectLiteralExpression(init)) continue;
      for (const prop of init.properties) {
        if (!ts.isPropertyAssignment(prop)) continue;
        const caseCall = defineCaseCall(prop.initializer);
        const caseObj = caseCall ? caseCall.arguments[0] : prop.initializer;
        if (!ts.isObjectLiteralExpression(caseObj)) continue;
        const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
        if (!name) continue;
        let factoryThrows = false;
        let skipKind = null;
        let skipReason = null;
        let skipForms = null;
        let hasStringifyData = false;
        const unusedMembers = [];
        for (const member of caseObj.properties) {
          if (!ts.isPropertyAssignment(member) && !ts.isMethodDeclaration(member)) continue;
          const mname = ts.isIdentifier(member.name) || ts.isStringLiteralLike(member.name) ? member.name.text : null;
          if (mname && UNUSED_SERIALIZATION_THUNKS.has(mname)) unusedMembers.push(member);
          else if (mname === 'factoryThrows' && ts.isPropertyAssignment(member)) {
            factoryThrows = member.initializer.kind === ts.SyntaxKind.TrueKeyword;
          } else if (mname === 'getTestDataForStringify') {
            hasStringifyData = true;
          } else if (mname === 'scriptc' && ts.isPropertyAssignment(member) && ts.isObjectLiteralExpression(member.initializer)) {
            for (const sp of member.initializer.properties) {
              if (!ts.isPropertyAssignment(sp)) continue;
              const sname = ts.isIdentifier(sp.name) || ts.isStringLiteralLike(sp.name) ? sp.name.text : null;
              if (sname === 'skip' && ts.isStringLiteralLike(sp.initializer)) skipKind = sp.initializer.text;
              else if (sname === 'reason' && ts.isStringLiteralLike(sp.initializer)) skipReason = sp.initializer.text;
              else if (sname === 'forms' && ts.isArrayLiteralExpression(sp.initializer)) {
                skipForms = sp.initializer.elements.filter(ts.isStringLiteralLike).map((el) => el.text);
              }
            }
          }
        }
        if (factoryThrows) {
          removeProp(prop);
          continue;
        }
        const appliesToClone =
          skipKind !== null && (skipKind !== 'no-run' || skipForms === null || skipForms.includes('clone - clone'));
        const effectiveSkipReason = appliesToClone ? (skipReason ?? `scriptc ${skipKind}`) : null;
        const key = `${group}.${name}`;
        allCases.push({key, group, name, skipReason: effectiveSkipReason});
        if (effectiveSkipReason || (filterLower && !key.toLowerCase().includes(filterLower))) {
          removeProp(prop);
          continue;
        }
        for (const member of unusedMembers) removeProp(member);
        if (caseCall) {
          removals.push([caseCall.getStart(), caseObj.getStart()]);
          removals.push([caseObj.getEnd(), caseCall.getEnd()]);
        }
        active.push({key, group, name, hasStringifyData});
      }
    }
  }

  if (active.length > 0) {
    removals.sort((a, b) => b[0] - a[0]);
    let out = src;
    for (const [start, end] of removals) out = out.slice(0, start) + out.slice(end);
    if (group === 'REALWORLD') {
      // Cold startup object-property arrows (called once before timing) emit fn.adapt thunks in scriptc 0.5.1.
      out = out.replace(
        /^(\s*(?:cloneEncoder|cloneDecoder|getTestData):\s*\(\)\s*=>.*)$/gm,
        '$1 // scriptc-allow SC6107'
      );
    }
    writeFileSync(destFile, out);
  }
  return {allCases, active};
}

export async function buildScriptcSerialization(caseFilter = '') {
  const {scriptcVersion, stageDir, srcDir, outDir, binDir} = prepareStage('serialization');
  const suiteDir = path.join(srcDir, 'serialization');
  mkdirSync(suiteDir, {recursive: true});

  const patchedTypes = readFileSync(path.join(SERIALIZATION_SUITE_DIR, 'types.ts'), 'utf8')
    .replace(
      /import type \{ScriptcSkip\} from [^;]+;/,
      `export interface ScriptcSkip { skip: 'no-compile' | 'no-run'; reason: string; version: string; forms?: readonly string[]; }`
    )
    .replace(/\b((?:mutate|compact|schema)(?:Encoder|Decoder)):/g, '$1?:')
    .replaceAll('unknown[]', 'readonly unknown[]');
  writeFileSync(path.join(suiteDir, 'types.ts'), patchedTypes);

  const allCases = [];
  const shards = [];
  const filterLower = caseFilter.toLowerCase();

  for (const {group, file} of readSerializationGroups()) {
    const srcFile = path.join(SERIALIZATION_SUITE_DIR, file);
    const destFile = path.join(suiteDir, file);
    const {allCases: groupCases, active} = stageSerializationGroupFile(srcFile, destFile, group, filterLower);
    allCases.push(...groupCases);
    if (active.length === 0) continue;
    const id = `ser-${group.toLowerCase()}`;
    const entryFile = `${id}.ts`;
    const isStrictShard = group === 'REALWORLD';
    const lines = [
      `import '@mionjs/run-types/formats';`,
      `import {keepSinksAlive, parseBenchConfig, runSerializationCase} from './harness.ts';`,
      `import {${group}} from './serialization/${file}';`,
      `const config = parseBenchConfig();`,
    ];
    for (const item of active) {
      const dataProp = item.hasStringifyData ? 'getTestDataForStringify' : 'getTestData';
      const entry = `${group}[${JSON.stringify(item.name)}]`;
      // REALWORLD stays strictly typed end-to-end; legacy suite fixtures widen/have extra props so box them as <unknown>.
      const call = isStrictShard
        ? `runSerializationCase(${JSON.stringify(item.key)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => ${entry}.${dataProp}().values, () => ${entry}.cloneEncoder(), () => ${entry}.cloneDecoder(), config);`
        : `runSerializationCase<unknown, unknown>(${JSON.stringify(item.key)}, ${JSON.stringify(item.group)}, ${JSON.stringify(item.name)}, () => ${entry}.${dataProp}().values, () => ${entry}.cloneEncoder() as any, () => ${entry}.cloneDecoder() as any, config);`;
      lines.push(call);
    }
    lines.push(`if (keepSinksAlive() < 0) console.log('');`);
    writeFileSync(path.join(srcDir, entryFile), lines.join('\n') + '\n');
    // Strict findings of the full REALWORLD shard; the JSON decoders read typed, so only one dynamic function is left.
    const strictDiagnostics = isStrictShard ? {SC6107: 1} : undefined;
    shards.push({id, entryFile, group, strict: isStrictShard, strictDiagnostics});
  }

  return finalizeStage(
    stageDir,
    outDir,
    binDir,
    shards,
    {
      scriptcVersion,
      shards,
      allCases,
    },
    caseFilter
  );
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
    if (cmd === 'build-typed-validation') {
      await buildTypedValidation(caseFilter);
    } else if (cmd === 'run-typed-validation') {
      const res = runTypedValidation({timeMs, noTiming, caseFilter});
      process.exit(res.errored > 0 ? 1 : 0);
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
      console.error('usage: scriptc-bench.mjs <build-typed-validation|run-typed-validation|build-parse|run-parse|build-serialization|run-serialization>');
      process.exit(2);
    }
  } catch (err) {
    console.error(err instanceof Error ? err.message : String(err));
    process.exit(1);
  }
}

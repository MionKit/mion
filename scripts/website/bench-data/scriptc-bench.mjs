// Native scriptc benchmark builder and runner for validation (is-valid + get-errors) and parse (clone only).
import {execFile, execFileSync, spawnSync} from 'node:child_process';
import {cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync} from 'node:fs';
import {availableParallelism} from 'node:os';
import path from 'node:path';
import ts from 'typescript';
import {REPO_ROOT} from '../../lib/env.mjs';
import {validationRoundFile} from './validation-rounds.mjs';

const BENCH_DIR = path.join(REPO_ROOT, 'container/benchmarks');
const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.join(BENCH_DIR, 'results');
const SCRIPTC_DIR = path.join(BENCH_DIR, 'scriptc');
const DIST_DIR = path.join(SCRIPTC_DIR, 'dist');
const MION_BIN = path.join(REPO_ROOT, 'mion-bin/mion');
const SCRIPTC_BIN = path.join(REPO_ROOT, 'node_modules/.bin/scriptc');
const RUN_TYPES_PKG = path.join(REPO_ROOT, 'packages/run-types');
const RUN_TYPES_PKG_JSON = JSON.parse(readFileSync(path.join(RUN_TYPES_PKG, 'package.json'), 'utf8'));

export const SCRIPTC_VALIDATION_COMPETITOR = 'mion (scriptc)';
export const SCRIPTC_VALIDATION_SLUG = 'mion-scriptc';
export const SCRIPTC_PARSE_COMPETITOR = 'mion (scriptc · parse · clone)';
export const SCRIPTC_PARSE_SLUG = 'mion-scriptc-parse-clone';

// Cases skipped under scriptc 0.5.1 (recorded as not-supported in the merged JSON so slowest-participant fairness applies).
export const SCRIPTC_VALIDATION_SKIPS = new Map([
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

export const SCRIPTC_PARSE_SKIPS = new Map([
  ['WIRE_TYPES.temporal_instant', 'Temporal not supported in scriptc 0.5.1'],
  ['WIRE_TYPES.url', 'URL not supported in scriptc 0.5.1'],
]);

function execAsync(file, args, options) {
  return new Promise((resolve) => {
    execFile(file, args, options, (error, stdout, stderr) => {
      resolve({
        status: error ? (typeof error.code === 'number' ? error.code : 1) : 0,
        stdout: stdout ?? '',
        stderr: stderr || error?.message || '',
      });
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

// pnpm 11's ignoreScripts leaves scriptc's native compiler uninstalled until rebuilt once.
export function ensureScriptc() {
  const probe = spawnSync(SCRIPTC_BIN, ['--version'], {encoding: 'utf8'});
  if (probe.status === 0) return probe.stdout.trim();
  console.log('-> scriptc: installing its native compiler (pnpm rebuild scriptc)');
  execFileSync('pnpm', ['rebuild', 'scriptc'], {cwd: REPO_ROOT, stdio: 'inherit'});
  const retry = spawnSync(SCRIPTC_BIN, ['--version'], {encoding: 'utf8'});
  if (retry.status !== 0) throw new Error(`scriptc-bench: scriptc unavailable: ${retry.stderr || retry.stdout}`);
  return retry.stdout.trim();
}

function linkRunTypesPackage(dir, {selfName = false} = {}) {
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

// Removes skipped case properties from a staged shared-cases file so scriptc never sees unsupported globals.
function stripSkippedCasesFromFile(file, skippedNames) {
  if (skippedNames.size === 0) return;
  const src = readFileSync(file, 'utf8');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const removals = [];
  const visit = (node) => {
    if (ts.isObjectLiteralExpression(node)) {
      for (const prop of node.properties) {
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
    ts.forEachChild(node, visit);
  };
  visit(sf);
  if (removals.length === 0) return;
  removals.sort((a, b) => b[0] - a[0]);
  let out = src;
  for (const [start, end] of removals) out = out.slice(0, start) + out.slice(end);
  writeFileSync(file, out);
}

// Collects all case keys and group/file mappings from shared/cases or shared/parse-cases.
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

function writeStagingTsconfig(stageDir, outDir) {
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
}

function compileWithMion(stageDir, outDir) {
  linkRunTypesPackage(stageDir);
  const res = spawnSync(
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
  if (res.status !== 0) {
    throw new Error(`scriptc-bench: mion compile failed:\n${res.stdout}\n${res.stderr}`);
  }
}

async function buildShards(outDir, binDir, shards) {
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
    if (build.status !== 0) {
      failures.push({id: shard.id, output: `${build.stdout}\n${build.stderr}`.trim()});
    }
  });
  if (failures.length > 0) {
    const summary = failures.map((f) => `--- shard ${f.id} ---\n${f.output}`).join('\n');
    throw new Error(`scriptc-bench: scriptc build failed for ${failures.length} shard(s):\n${summary}`);
  }
}

// ── Parse benchmark (clone only) ──────────────────────────────────────────────

export async function buildScriptcParse({caseFilter = ''} = {}) {
  const scriptcVersion = ensureScriptc();
  const stageDir = path.join(DIST_DIR, 'parse');
  const srcDir = path.join(stageDir, 'src');
  const outDir = path.join(stageDir, '.out');
  const binDir = path.join(stageDir, '.bin');
  rmSync(stageDir, {recursive: true, force: true});
  mkdirSync(srcDir, {recursive: true});

  cpSync(path.join(BENCH_DIR, 'shared/parse-cases'), path.join(srcDir, 'parse-cases'), {recursive: true});
  cpSync(path.join(BENCH_DIR, 'shared/cases/types.ts'), path.join(srcDir, 'cases/types.ts'));
  cpSync(path.join(BENCH_DIR, 'shared/cases/realworld/index.ts'), path.join(srcDir, 'cases/realworld/index.ts'));
  cpSync(path.join(SCRIPTC_DIR, 'harness.ts'), path.join(srcDir, 'harness.ts'));

  const sharedMeta = collectSharedCaseMeta(path.join(srcDir, 'parse-cases'));
  const skippedByFile = new Map();
  for (const item of sharedMeta) {
    if (!SCRIPTC_PARSE_SKIPS.has(item.key)) continue;
    if (!skippedByFile.has(item.relFile)) skippedByFile.set(item.relFile, new Set());
    skippedByFile.get(item.relFile).add(item.name);
  }
  for (const [relFile, names] of skippedByFile) {
    stripSkippedCasesFromFile(path.join(srcDir, 'parse-cases', relFile), names);
  }

  const {header, entries} = parseObjectLiteralProperties(path.join(BENCH_DIR, 'competitors/mion/parseCases.ts'), 'parseCloneCases');
  const entryMap = new Map(entries.map((entry) => [entry.key, entry.text]));

  // Rewrite imports in header for staged src/ directory and drop unused parseTypes import.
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
    const relFile = items[0].relFile;
    const lines = [
      `import '@mionjs/run-types/formats';`,
      `import type {SharedParseCase} from './parse-cases/types.ts';`,
      `import {keepSinksAlive, parseBenchConfig, runParseCase} from './harness.ts';`,
      `import {${group}} from './parse-cases/${relFile}';`,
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

  writeStagingTsconfig(stageDir, outDir);
  compileWithMion(stageDir, outDir);
  linkRunTypesPackage(outDir, {selfName: true});
  await buildShards(outDir, binDir, shards);

  const manifest = {scriptcVersion, shards, allCases: sharedMeta.map(({key, group, name}) => ({key, group, name}))};
  writeFileSync(path.join(stageDir, 'manifest.json'), JSON.stringify(manifest, null, 2));
  return manifest;
}

export function runScriptcParse({timeMs = 50, noTiming = false, caseFilter = '', resultsDir = path.join(RESULTS_DIR, 'parse')} = {}) {
  const stageDir = path.join(DIST_DIR, 'parse');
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
      throw new Error(`scriptc-bench: parse shard ${shard.id} exited ${run.status}:\n${run.stdout}\n${run.stderr}`);
    }
    for (const line of run.stdout.split('\n')) {
      if (!line.startsWith('@@scriptc-bench\t')) continue;
      const parsed = JSON.parse(line.slice('@@scriptc-bench\t'.length));
      measured.set(parsed.key, parsed);
    }
  }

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

// ── Validation benchmark (validate + validationErrors) ────────────────────────

// Group-aware shard size: keeps total binaries small while staying under scriptc 0.5.1's SC2009 limit on branded formats.
function shardSizeForGroup(group) {
  if (group === 'STRING_FORMAT') return 12;
  if (group === 'OBJECT') return 16;
  return 100;
}

export async function buildScriptcValidation({caseFilter = ''} = {}) {
  const scriptcVersion = ensureScriptc();
  const stageDir = path.join(DIST_DIR, 'validation');
  const srcDir = path.join(stageDir, 'src');
  const outDir = path.join(stageDir, '.out');
  const binDir = path.join(stageDir, '.bin');
  rmSync(stageDir, {recursive: true, force: true});
  mkdirSync(srcDir, {recursive: true});

  cpSync(path.join(BENCH_DIR, 'shared/cases'), path.join(srcDir, 'cases'), {recursive: true});
  cpSync(path.join(SCRIPTC_DIR, 'harness.ts'), path.join(srcDir, 'harness.ts'));

  // scriptc 0.5.1 rejects `as never` (SC2001) and huge inferred heterogeneous sample array unions (SC2003/SC2009).
  const normalizeStagedCases = (dir) => {
    for (const entry of readdirSync(dir, {withFileTypes: true})) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) normalizeStagedCases(full);
      else if (entry.name.endsWith('.ts') && entry.name !== 'types.ts') {
        const text = readFileSync(full, 'utf8');
        const next = text
          .replaceAll('as never', 'as any')
          .replaceAll('getSamples: () =>', 'getSamples: (): {valid: unknown[]; invalid: unknown[]} =>');
        if (next !== text) writeFileSync(full, next);
      }
    }
  };
  normalizeStagedCases(path.join(srcDir, 'cases'));

  const sharedMeta = collectSharedCaseMeta(path.join(srcDir, 'cases'));
  const skippedByFile = new Map();
  for (const item of sharedMeta) {
    if (!scriptcValidationSkipReason(item.key)) continue;
    if (!skippedByFile.has(item.relFile)) skippedByFile.set(item.relFile, new Set());
    skippedByFile.get(item.relFile).add(item.name);
  }
  for (const [relFile, names] of skippedByFile) {
    stripSkippedCasesFromFile(path.join(srcDir, 'cases', relFile), names);
  }

  const {header, entries} = parseObjectLiteralProperties(path.join(BENCH_DIR, 'competitors/mion/cases.ts'), 'cases');
  const entryMap = new Map(entries.map((entry) => [entry.key, entry.text]));

  const cleanedHeader = header
    .replace(/^import \{NOT_SUPPORTED.*$/gm, '')
    .replace(/^import type \* as TFT.*$/gm, '');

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
    const chunkSize = shardSizeForGroup(items[0].group);
    for (let offset = 0; offset < items.length; offset += chunkSize) {
      const slice = items.slice(offset, offset + chunkSize);
      const partIdx = Math.floor(offset / chunkSize);
      const id = `val-${fileKey.replace(/[^a-zA-Z0-9]+/g, '-').toLowerCase()}-${partIdx}`;
      const entryFile = `${id}.ts`;
      const relFile = slice[0].relFile;
      const group = slice[0].group;
      const lines = [
        `import '@mionjs/run-types/formats';`,
        `import {keepSinksAlive, parseBenchConfig, runValidationCase} from './harness.ts';`,
        `import {${group}} from './cases/${relFile}';`,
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

  writeStagingTsconfig(stageDir, outDir);
  compileWithMion(stageDir, outDir);
  linkRunTypesPackage(outDir, {selfName: true});
  await buildShards(outDir, binDir, shards);

  const manifest = {scriptcVersion, shards, allCases: sharedMeta.map(({key, suite, group, name}) => ({key, suite, group, name}))};
  writeFileSync(path.join(stageDir, 'manifest.json'), JSON.stringify(manifest, null, 2));
  return manifest;
}

export function runScriptcValidationRound({round, timeMs = 50, noTiming = false, caseFilter = '', resultsDir = RESULTS_DIR} = {}) {
  const stageDir = path.join(DIST_DIR, 'validation');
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
      throw new Error(`scriptc-bench: validation shard ${shard.id} exited ${run.status}:\n${run.stdout}\n${run.stderr}`);
    }
    for (const line of run.stdout.split('\n')) {
      if (!line.startsWith('@@scriptc-bench\t')) continue;
      const parsed = JSON.parse(line.slice('@@scriptc-bench\t'.length));
      measured.set(parsed.key, parsed);
    }
  }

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

if (import.meta.main) {
  const cmd = process.argv[2];
  const timeMs = Number(process.env.MION_VALIDATION_BENCH_TIME_MS ?? 50);
  const noTiming = process.env.MION_VALIDATION_BENCH_NO_TIMING === '1';
  const caseFilter = process.env.MION_VALIDATION_BENCH_CASE ?? '';
  const round = process.env.MION_VALIDATION_BENCH_ROUND ? Number(process.env.MION_VALIDATION_BENCH_ROUND) : undefined;
  try {
    if (cmd === 'build-validation') {
      await buildScriptcValidation({caseFilter});
    } else if (cmd === 'run-validation') {
      const res = runScriptcValidationRound({round, timeMs, noTiming, caseFilter});
      process.exit(res.summary.errored > 0 ? 1 : 0);
    } else if (cmd === 'build-parse') {
      await buildScriptcParse({caseFilter});
    } else if (cmd === 'run-parse') {
      const res = runScriptcParse({timeMs, noTiming, caseFilter});
      process.exit(res.summary.errored > 0 ? 1 : 0);
    } else {
      console.error(`usage: scriptc-bench.mjs <build-validation|run-validation|build-parse|run-parse>`);
      process.exit(2);
    }
  } catch (err) {
    console.error(err instanceof Error ? err.message : String(err));
    process.exit(1);
  }
}

#!/usr/bin/env node
// Transforms the benchmark harness output into website-consumable JSON under
// container/website/site-layers/mion-io/public/bench-data/<bench>/:
//
//   index.json              — { bench, label, unit, metricLabel, competitors[],
//                              sections: [{ key, label, cases: [{ key, title,
//                              results: { [competitor]: { validateOpsSec?, status? } } }] }] }
//   <case>.json             — { competitors: [{ name, source }] }   (lazy hover)
//
// Two benches:
//   validation — runtime throughput from container/benchmarks/results/<competitor>.json, both
//                metrics (each page picks one). unit = ops/sec, higher is better.
//   typecost   — TypeScript type-instantiation count per form from
//                container/benchmarks/results/<form>.typecost.json. unit = count, LOWER is
//                better.
//
// Per-case competitor source is lifted straight from each competitors/<lib>/cases.ts
// object literal (balanced-delimiter scan, no TS dep) so the hover shows the real
// schema/validator each library authors for that case.

import fs from 'node:fs';
import path from 'node:path';
import url from 'node:url';
import ts from 'typescript';
import {loadEnv} from '../../lib/env.mjs';
import {readCompetitorResults as readResultsDir} from '../../../container/benchmarks/_lib/read-results.mjs';
import {BENCH_COLUMNS, columnProblems} from './columns.mjs';
import {sourceFileIn} from './sources.mjs';

// A dataset's columns must be a subset of its list in columns.mjs, no name twice:
// a result file left behind by an older run (a renamed competitor, a typecost form)
// must fail here, not ship as an empty column. Missing columns are the deploy
// gate's call (check-static.mjs), so a partial local run still renders.
function assertColumns(bench, columns) {
  const problems = columnProblems(bench, columns);
  if (problems.length === 0) return;
  throw new Error(`gen-docs: dataset '${bench}' has bad columns: ${problems.join('; ')}. A stale file in ${RESULTS_DIR}? Delete it and rerun.`);
}

loadEnv(); // load .env (dev) so MION_VALIDATION_BENCH_* knobs apply when run directly

const HERE = path.dirname(url.fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(HERE, '..', '..', '..');
const BENCH_DIR = path.join(REPO_ROOT, 'container/benchmarks');
const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.join(BENCH_DIR, 'results');
const COMPETITORS_DIR = path.join(BENCH_DIR, 'competitors');
const OUT_ROOT = path.join(REPO_ROOT, 'container/website/site-layers/mion-io/public/bench-data');

const orderBy = (list) => (a, b) => (list.indexOf(a) + 1 || 99) - (list.indexOf(b) + 1 || 99) || a.localeCompare(b);
const order = orderBy(BENCH_COLUMNS.validation);

// Run environment (os / cpu / library versions) captured by container/benchmarks/capture-env.mjs.
// Optional — absent until a benchmark run (or `bench:capture-env`) writes results/env.json.
const ENV = (() => {
  try {
    return JSON.parse(fs.readFileSync(path.join(RESULTS_DIR, 'env.json'), 'utf8'));
  } catch {
    return null;
  }
})();

function metaBlock(withTypescript = false, env = ENV) {
  if (!env) return undefined;
  const meta = {generatedAt: env.generatedAt, os: env.os, cpu: env.cpu, cores: env.cores, node: env.node};
  if (withTypescript && env.typescript) meta.typescript = env.typescript;
  return meta;
}

// Groups whose title-cased name would not say what the section measures.
const SECTION_LABELS = {STRICT: 'Strict (no unknown keys)'};

function sectionLabel(group) {
  if (SECTION_LABELS[group]) return SECTION_LABELS[group];
  return group
    .toLowerCase()
    .split('_')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ');
}

function safeKey(key) {
  return String(key).replace(/[^A-Za-z0-9_.-]/g, '_');
}

// Project one harness MetricResult onto the docs shape: valid (accept), invalid
// (reject), and mixed (interleaved) ops/sec. `mixed` uses the harness's measured
// `mixedOpsSec` when present; older result files predate it, so we derive it as
// the harmonic mean of valid + invalid — the exact throughput of a 1:1
// interleaved stream (modulo branch-prediction effects a real run also captures).
function toMetric(m) {
  let mixed = typeof m.mixedOpsSec === 'number' && m.mixedOpsSec > 0 ? m.mixedOpsSec : 0;
  if (mixed === 0 && m.validOpsSec > 0 && m.invalidOpsSec > 0) {
    mixed = 2 / (1 / m.validOpsSec + 1 / m.invalidOpsSec);
  }
  return {valid: m.validOpsSec, invalid: m.invalidOpsSec, mixed, status: m.status};
}

// ── competitor source extraction ────────────────────────────────────────────
// Parse `export const cases … = { 'KEY': <entry>, … }` with the TypeScript
// compiler API and return Map(caseKey → {validate?, validationErrors?}) — the
// per-metric builder bodies, so the docs hover can show ONLY the function the
// page measures (the cheap `build` is-valid check, or the `buildErrors` report).
// Each competitor's cases are authored as self-contained per-metric builders, so
// the body shown is copy-paste runnable. The AST parse is robust against regex
// literals, template `${}`, comments and nesting that trip a char scanner.

// Dedent a block's inner text to its minimum indentation.
function dedent(text) {
  const lines = text
    .replace(/^\r?\n/, '')
    .replace(/\s+$/, '')
    .split('\n');
  let min = Infinity;
  for (const line of lines) if (line.trim()) min = Math.min(min, line.match(/^\s*/)[0].length);
  if (!Number.isFinite(min)) min = 0;
  return lines.map((line) => line.slice(min)).join('\n');
}

// The readable "code inside the function" of a builder thunk: a block's inner
// statements (dedented) or an expression body verbatim.
function builderBody(node, sf) {
  if (node && (ts.isArrowFunction(node) || ts.isFunctionExpression(node))) {
    const body = node.body;
    if (ts.isBlock(body)) {
      const full = body.getText(sf);
      return dedent(full.slice(full.indexOf('{') + 1, full.lastIndexOf('}')));
    }
    return body.getText(sf);
  }
  return node ? node.getText(sf).trim() : '';
}

export function extractCaseSources(file, varName = 'cases') {
  const out = new Map();
  if (!fs.existsSync(file)) return out;
  const src = fs.readFileSync(file, 'utf8');
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  let obj = null;
  for (const stmt of sf.statements) {
    if (!ts.isVariableStatement(stmt)) continue;
    for (const decl of stmt.declarationList.declarations) {
      if (
        ts.isIdentifier(decl.name) &&
        decl.name.text === varName &&
        decl.initializer &&
        ts.isObjectLiteralExpression(decl.initializer)
      ) {
        obj = decl.initializer;
      }
    }
  }
  if (!obj) return out;
  for (const prop of obj.properties) {
    if (!ts.isPropertyAssignment(prop)) continue;
    const name = prop.name;
    const key = ts.isStringLiteralLike(name) ? name.text : ts.isIdentifier(name) ? name.text : null;
    if (key == null) continue;
    const init = prop.initializer;
    const sources = {};
    if (ts.isObjectLiteralExpression(init)) {
      for (const member of init.properties) {
        if (!ts.isPropertyAssignment(member)) continue;
        const mname =
          ts.isStringLiteralLike(member.name) || ts.isIdentifier(member.name) ? member.name.text : member.name.getText(sf);
        if (mname === 'build') sources.validate = builderBody(member.initializer, sf);
        else if (mname === 'buildErrors') sources.validationErrors = builderBody(member.initializer, sf);
      }
    } else if (ts.isArrowFunction(init) || ts.isFunctionExpression(init)) {
      sources.validate = builderBody(init, sf); // bare builder (schemaCases / shorthand) = validate only
    }
    // NOT_SUPPORTED (identifier) and shapes with neither metric → skip.
    if (sources.validate || sources.validationErrors) out.set(key, sources);
  }
  return out;
}

// ── shared sample extraction ──────────────────────────────────────────────────
// The valid/invalid sample arrays are SHARED across every competitor (one
// getSamples thunk per case, authored in shared/cases/**). Parse each group file's
// exported object literal and map caseKey (GROUP.name) → {valid, invalid} array
// text, so the correctness + validation hovers can show the exact data each
// validator ran against — the data-side companion to the per-competitor source.
const SHARED_CASES_DIR = path.join(BENCH_DIR, 'shared/cases');
const SHARED_CASES_REPO_DIR = 'container/benchmarks/shared/cases';

// Where a section's cases are authored, repo-relative, for the chart's GitHub link.
// One dir per suite ('validation', 'format-validation', 'realworld', 'strict'), which
// is what every result row names, so the file is resolved rather than guessed.
function caseSource(suite, group) {
  if (suite === 'typed-validation') {
    const dir = path.join(BENCH_DIR, 'shared/typed-validation-cases');
    return path.posix.join('container/benchmarks/shared/typed-validation-cases', sourceFileIn(dir, group));
  }
  return path.posix.join(SHARED_CASES_REPO_DIR, suite, sourceFileIn(path.join(SHARED_CASES_DIR, suite), group));
}

/** The four suites the shared cases are split across, in the order sections list them. */
const CASE_SUITES = ['validation', 'format-validation', 'realworld', 'strict'];

// Where a group's cases live when the ROW does not name its suite (typecost measures
// every case in one pass and records only the group). Undefined when more than one
// suite declares the group: typecost's DATETIME section holds the date cases of both
// the validation and the format suites, and JSON_SCHEMA likewise, so there is no one
// file to link and those two sections ship without a link rather than a wrong one.
function uniqueCaseSource(group) {
  const found = [];
  for (const suite of CASE_SUITES) {
    try {
      found.push(caseSource(suite, group));
    } catch {
      // this suite does not declare the group
    }
  }
  return found.length === 1 ? found[0] : undefined;
}

// Tidy a sample array literal for display: keep the authored line breaks (so inline
// `//` comments stay on their own line and `//` inside a URL string is never mangled)
// but strip the source's deep indentation, re-indenting continuation lines by two.
// A one-line array in the source stays one line.
function tidyArrayText(text) {
  const lines = text.split('\n');
  if (lines.length <= 1) return text.trim();
  const rest = lines.slice(1);
  let min = Infinity;
  for (const line of rest) if (line.trim()) min = Math.min(min, line.match(/^\s*/)[0].length);
  if (!Number.isFinite(min)) min = 0;
  return [lines[0].trimEnd(), ...rest.map((line) => (line.trim() ? '  ' + line.slice(min).trimEnd() : ''))].join('\n');
}

// The object literal a getSamples thunk returns: `() => ({…})`, the same with
// parens, or a block body whose `return {…}` we follow. null when the body isn't a
// plain object literal (defensive — every shared case returns one).
function returnedObjectLiteral(fn) {
  if (!fn) return null;
  const isFnLike = ts.isArrowFunction(fn) || ts.isFunctionExpression(fn) || ts.isMethodDeclaration(fn);
  if (!isFnLike || !fn.body) return null;
  let expr = null;
  if (ts.isBlock(fn.body)) {
    for (const stmt of fn.body.statements) if (ts.isReturnStatement(stmt) && stmt.expression) expr = stmt.expression;
  } else {
    expr = fn.body;
  }
  while (expr && ts.isParenthesizedExpression(expr)) expr = expr.expression;
  return expr && ts.isObjectLiteralExpression(expr) ? expr : null;
}

// The `valid` / `invalid` array text off a returned samples object literal.
function sampleArrayText(obj, name, sf) {
  for (const prop of obj.properties) {
    if (!ts.isPropertyAssignment(prop)) continue;
    const key = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
    if (key === name) return tidyArrayText(prop.initializer.getText(sf));
  }
  return null;
}

// Walk shared/cases/** and map every case (GROUP.name) → {valid, invalid} text.
// The group const name (ATOMIC, OBJECT, STRING_FORMAT, REALWORLD, …) matches the
// caseKey prefix the audit + results use, so the keys line up 1:1.
function buildSampleMap() {
  const map = new Map();
  const visit = (dir) => {
    for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        visit(full);
        continue;
      }
      if (!entry.name.endsWith('.ts') || entry.name === 'types.ts') continue;
      const src = fs.readFileSync(full, 'utf8');
      const sf = ts.createSourceFile(full, src, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
      for (const stmt of sf.statements) {
        if (!ts.isVariableStatement(stmt)) continue;
        for (const decl of stmt.declarationList.declarations) {
          if (!ts.isIdentifier(decl.name) || !decl.initializer) continue;
          // `export const GROUP = {…} as const satisfies …` — unwrap as/satisfies. The
          // re-export index files (`{ATOMIC, ARRAY, …}`) carry only identifiers → skip.
          let init = decl.initializer;
          while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
          if (!init || !ts.isObjectLiteralExpression(init)) continue;
          const group = decl.name.text;
          for (const prop of init.properties) {
            if (!ts.isPropertyAssignment(prop) || !ts.isObjectLiteralExpression(prop.initializer)) continue;
            const name = ts.isStringLiteralLike(prop.name) || ts.isIdentifier(prop.name) ? prop.name.text : null;
            if (!name) continue;
            let getSamples = null;
            for (const member of prop.initializer.properties) {
              const mname =
                (ts.isPropertyAssignment(member) || ts.isMethodDeclaration(member)) &&
                (ts.isIdentifier(member.name) || ts.isStringLiteralLike(member.name))
                  ? member.name.text
                  : null;
              if (mname !== 'getSamples') continue;
              getSamples = ts.isPropertyAssignment(member) ? member.initializer : member;
            }
            const obj = returnedObjectLiteral(getSamples);
            if (!obj) continue;
            const valid = sampleArrayText(obj, 'valid', sf);
            const invalid = sampleArrayText(obj, 'invalid', sf);
            if (valid != null && invalid != null) map.set(`${group}.${name}`, {valid, invalid});
          }
        }
      }
    }
  };
  if (fs.existsSync(SHARED_CASES_DIR)) visit(SHARED_CASES_DIR);
  return map;
}

// Memoized — parsed once, read by the validation + alignment builders.
let _sampleMap = null;
function sampleMap() {
  return (_sampleMap ??= buildSampleMap());
}

// The tested-data block as one highlightable TS snippet: comment-labelled valid /
// invalid sample arrays. Routed through the same Shiki pipeline as the source columns
// (runtime /api/highlight in dev, baked by embed-panel-highlights for the static deploy).
function samplesCodeFor(key) {
  const samp = sampleMap().get(key);
  if (!samp) return undefined;
  // Trailing `;` on each array so the prettier pre-format reads them as two separate
  // statements — without it `[a]\n[b]` parses as array indexing (`[a][b]`).
  return `// valid\n${samp.valid};\n\n// invalid\n${samp.invalid};`;
}

// ── reading a results directory ──────────────────────────────────────────────
// The reader lives in container/benchmarks/_lib/read-results.mjs so this and the
// container-side aggregate.mjs share ONE definition of "is this a competitor result".
// They used to carry a copy each, and the same bug landed in both: the typecost lane
// writes `{competitor, cases, total}`, so a shape test on those two fields absorbed
// `<form>.typecost.json` as a sixth competitor. See that module for the full story.
//
// Wrapped (not just re-exported) so the "what was skipped" note keeps going to stderr
// the way every other gen-docs diagnostic does. The bench-lane contract tests import the
// reader through this entry point.
export function readCompetitorResults(dir) {
  return readResultsDir(dir, (message) => process.stderr.write(`note: gen-docs ${message}\n`));
}

// competitor name → (case key → case), the lookup every bench table reads from.
const byCompetitor = (results) => new Map(results.map((r) => [r.competitor, new Map(r.cases.map((c) => [c.key, c]))]));

// ── runtime (validation) bench ───────────────────────────────────────────────
// Split by row.suite, not section: DATETIME lives in both validation and format-validation.
export function buildValidationBench({resultsDir = RESULTS_DIR, outRoot = OUT_ROOT, env = ENV} = {}) {
  const results = readCompetitorResults(resultsDir);
  if (results.length === 0) {
    process.stderr.write(`skip validation bench: no competitor results in ${resultsDir} (run \`pnpm miondevx bench\` first)\n`);
    return 0;
  }
  const competitors = results.map((r) => r.competitor).sort(order);
  assertColumns('validation', competitors);
  const byComp = byCompetitor(results);
  // case list = the longest competitor's cases (preserves suite/group/name order).
  const rows = results.reduce((longest, r) => (r.cases.length > longest.length ? r.cases : longest), []);

  const sources = new Map();
  for (const comp of competitors) {
    sources.set(comp, extractCaseSources(path.join(COMPETITORS_DIR, comp, 'cases.ts')));
  }

  const isFormat = (row) => row.suite === 'format-validation';
  const core = emitValidationBench('validation', 'Validation', rows.filter((row) => !isFormat(row)), competitors, byComp, sources, {outRoot, env});
  const formats = emitValidationBench('validation-formats', 'Validation Formats', rows.filter(isFormat), competitors, byComp, sources, {outRoot, env});
  return core + formats;
}

const VALIDATION_METRICS = [
  {key: 'validate', label: 'Is valid', metricLabel: 'Is valid: a true/false check (ops/sec, higher is better)'},
  {key: 'validationErrors', label: 'Get errors', metricLabel: 'Get errors: the full list of errors (ops/sec, higher is better)'},
];

// Both the is-valid and get-errors metrics ship in every bench; the page picks one.
function emitValidationBench(
  outName,
  label,
  rows,
  competitors,
  byComp,
  sources,
  {outRoot = OUT_ROOT, env = ENV, metrics = VALIDATION_METRICS} = {}
) {
  const sectionMap = new Map(); // group → {key,label,cases[]}
  const outDir = path.join(outRoot, outName);
  fs.rmSync(outDir, {recursive: true, force: true});
  fs.mkdirSync(outDir, {recursive: true});

  for (const row of rows) {
    // DATETIME mixes JS Date / date-string cases (date, date_*) with Temporal ones: one section each.
    let group = row.group;
    if (group === 'DATETIME') {
      const casePart = row.key.slice(row.group.length + 1);
      group = /^date($|_)/.test(casePart) ? 'DATE' : 'TEMPORAL';
    }
    // row.group, not group: DATE and TEMPORAL both link the one DATETIME file they were split out of.
    if (!sectionMap.has(group))
      sectionMap.set(group, {key: group, label: sectionLabel(group), source: caseSource(row.suite, row.group), cases: []});
    const resultsForCase = {};
    const detailComps = [];
    for (const comp of competitors) {
      const c = byComp.get(comp)?.get(row.key);
      const metricResult = {};
      if (c?.validate) metricResult.validate = toMetric(c.validate);
      if (c?.validationErrors) metricResult.validationErrors = toMetric(c.validationErrors);
      if (Object.keys(metricResult).length > 0) resultsForCase[comp] = metricResult;
      // Per-metric source so the hover shows ONLY the function this page measures.
      const caseSources = sources.get(comp)?.get(row.key);
      if (caseSources) detailComps.push({name: comp, sources: caseSources});
    }
    sectionMap.get(group).cases.push({key: safeKey(row.key), title: row.name, results: resultsForCase});
    // samples are shared across competitors → one block per case (absent key omitted).
    fs.writeFileSync(path.join(outDir, `${safeKey(row.key)}.json`), JSON.stringify({competitors: detailComps, samplesCode: samplesCodeFor(row.key)}));
  }

  const versions = env?.versions ? {...env.versions} : undefined;
  if (versions?.mion) {
    for (const comp of competitors) if (comp.startsWith('mion')) versions[comp] = versions.mion;
  }

  const index = {
    bench: outName,
    label,
    unit: 'ops',
    showInvalid: true,
    hasSamples: true,
    metrics,
    competitors,
    versions,
    meta: env ? {generatedAt: env.generatedAt, os: env.os, cpu: env.cpu, cores: env.cores, node: env.node} : undefined,
    sections: [...sectionMap.values()],
  };
  fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  return rows.length;
}

// ── typecost bench ───────────────────────────────────────────────────────────
// Forms (not runtime competitors): each measures TypeScript type-instantiation
// count per case (lower is better). Source for the hover comes from each form's
// authoring file, resolved against COMPETITORS_DIR — so `srcFile` is a path
// relative to container/benchmarks/competitors/, NOT an npm specifier (the two
// mion rows used to name `@mionjs/run-types/…`, which resolves to a
// directory that does not exist; extractCaseSources returns empty for a missing
// file, so both columns shipped with no hover source at all).
//
// AJV has no row here, and that asymmetry is the page's point: it validates a
// JSON Schema document but recovers NO static type from it, so there is no
// type cost to measure.
const TYPECOST_FORMS = [
  {id: 'mion-type', label: 'mion (type)', srcFile: 'mion/cases.ts', srcVar: 'cases'},
  {id: 'mion-schema', label: 'mion (builder)', srcFile: 'mion/schemaCases.ts', srcVar: 'schemaCases'},
  {id: 'typia', label: 'typia', srcFile: 'typia/cases.ts', srcVar: 'cases'},
  {id: 'typebox', label: 'typebox', srcFile: 'typebox/cases.ts', srcVar: 'cases'},
  {id: 'zod', label: 'zod', srcFile: 'zod/cases.ts', srcVar: 'cases'},
];

assertColumns('typecost', TYPECOST_FORMS.map((form) => form.label));

function buildTypecostBench() {
  const byForm = new Map(); // id → Map(key → instantiations)
  const meta = new Map(); // key → {group, name}
  const orderedKeys = [];
  for (const form of TYPECOST_FORMS) {
    const file = path.join(RESULTS_DIR, `${form.id}.typecost.json`);
    if (!fs.existsSync(file)) {
      byForm.set(form.id, new Map());
      continue;
    }
    const d = JSON.parse(fs.readFileSync(file, 'utf8'));
    const m = new Map();
    for (const c of d.cases) {
      m.set(c.key, c.instantiations);
      if (!meta.has(c.key)) {
        meta.set(c.key, {group: c.group, name: c.name});
        orderedKeys.push(c.key);
      }
    }
    byForm.set(form.id, m);
  }
  if (orderedKeys.length === 0) {
    process.stderr.write(`skip typecost bench: no results/*.typecost.json in ${RESULTS_DIR} (run \`pnpm miondevx bench typecost\`)\n`);
    return 0;
  }

  // Every declared form stays a column, data or not: a vanished column reads as removed on purpose, not "no data".
  const forms = TYPECOST_FORMS;
  const sources = new Map(forms.map((f) => [f.id, extractCaseSources(path.join(COMPETITORS_DIR, f.srcFile), f.srcVar)]));

  const outDir = path.join(OUT_ROOT, 'typecost');
  fs.rmSync(outDir, {recursive: true, force: true});
  fs.mkdirSync(outDir, {recursive: true});

  const sectionMap = new Map();
  for (const key of orderedKeys) {
    const {group, name} = meta.get(key);
    if (!sectionMap.has(group)) sectionMap.set(group, {key: group, label: sectionLabel(group), source: uniqueCaseSource(group), cases: []});
    const results = {};
    const detailComps = [];
    for (const form of forms) {
      const inst = byForm.get(form.id).get(key);
      // Single metric, single path — typecost has no valid/invalid split.
      if (inst !== undefined) results[form.label] = {typecost: {valid: inst, status: 'ok'}};
      // Sources are read per FORM, not per cell, so an unmeasured form could otherwise show a hover body under n-a.
      if (inst === undefined) continue;
      const caseSources = sources.get(form.id)?.get(key);
      const source = caseSources?.validate;
      if (source) detailComps.push({name: form.label, source});
    }
    sectionMap.get(group).cases.push({key: safeKey(key), title: name, results});
    fs.writeFileSync(path.join(outDir, `${safeKey(key)}.json`), JSON.stringify({competitors: detailComps}));
  }

  const FORM_LIB = {
    'mion-type': 'mion',
    'mion-schema': 'mion',
    typia: 'typia',
    typebox: 'typebox',
    zod: 'zod',
  };
  const versions = {};
  for (const form of forms) {
    const version = ENV?.versions?.[FORM_LIB[form.id]];
    if (version) versions[form.label] = version;
  }

  const index = {
    bench: 'typecost',
    label: 'Type Cost',
    unit: 'count',
    showInvalid: false,
    metrics: [{key: 'typecost', label: 'Type cost', metricLabel: 'TypeScript type instantiations — lower is better'}],
    competitors: forms.map((f) => f.label),
    versions,
    meta: metaBlock(true),
    sections: [...sectionMap.values()],
  };
  fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  return orderedKeys.length;
}

// ── alignment (correctness) bench ────────────────────────────────────────────
// Cross-library correctness: for every case, how many shared samples each competitor
// disagrees with mion on (0 = fully aligned). Reads the alignment audit's
// joined output (container/benchmarks/results/alignment-misalignments.json, produced by
// `pnpm miondevx bench audit`). Reuses the SAME competitor table as the speed pages:
// unit = count so 0 is the best (green) value and divergences ramp toward red; n-a =
// the competitor doesn't support the case. The per-case hover shows each library's
// authored schema, exactly like the validation pages.
function buildAlignmentBench() {
  const file = path.join(RESULTS_DIR, 'alignment-misalignments.json');
  if (!fs.existsSync(file)) {
    process.stderr.write(`skip alignment bench: no ${file} (run \`pnpm miondevx bench audit\`)\n`);
    return 0;
  }
  const audit = JSON.parse(fs.readFileSync(file, 'utf8'));
  const competitors = [...(audit.competitors ?? [])].sort(order);
  assertColumns('alignment', competitors);
  const coverage = audit.coverage ?? {};

  // Per-case disagreement DATA (not just counts): the exact sample value each
  // competitor diverged on, from the audit records. Deduped per value repr — the
  // audit logs each value once per run pass, so reprs repeat — which lines the count
  // up with the table cell. Every divergence today is "competitor accepts a value
  // mion rejects", but we bucket by the competitor's verdict so the display
  // stays correct if a future audit ever records the reverse.
  const divByCase = new Map(); // caseKey → Map(comp → {accepts:Set, rejects:Set})
  for (const rec of audit.records ?? []) {
    if (!divByCase.has(rec.caseKey)) divByCase.set(rec.caseKey, new Map());
    const perComp = divByCase.get(rec.caseKey);
    if (!perComp.has(rec.competitor)) perComp.set(rec.competitor, {accepts: new Set(), rejects: new Set()});
    (rec.got ? perComp.get(rec.competitor).accepts : perComp.get(rec.competitor).rejects).add(rec.sampleValueRepr);
  }

  // Case universe + metadata from the union of every competitor's coverage; the
  // per-(case,competitor) divergence count comes from the same coverage entries.
  const caseMeta = new Map(); // caseKey → {suite, group, name}
  const byCaseComp = new Map(); // caseKey → Map(comp → divergences)
  for (const comp of competitors) {
    for (const entry of coverage[comp] ?? []) {
      if (!caseMeta.has(entry.caseKey)) caseMeta.set(entry.caseKey, {suite: entry.suite, group: entry.group, name: entry.name});
      if (!byCaseComp.has(entry.caseKey)) byCaseComp.set(entry.caseKey, new Map());
      byCaseComp.get(entry.caseKey).set(comp, entry.divergences);
    }
  }
  if (caseMeta.size === 0) {
    process.stderr.write(`skip alignment bench: no coverage in ${file}\n`);
    return 0;
  }

  const sources = new Map();
  for (const comp of competitors) sources.set(comp, extractCaseSources(path.join(COMPETITORS_DIR, comp, 'cases.ts')));

  const outDir = path.join(OUT_ROOT, 'alignment');
  fs.rmSync(outDir, {recursive: true, force: true});
  fs.mkdirSync(outDir, {recursive: true});

  const sectionMap = new Map();
  for (const [caseKey, meta] of caseMeta) {
    // Mirror the validation pages' DATETIME split so the sections line up.
    let group = meta.group;
    if (group === 'DATETIME') {
      const casePart = caseKey.slice(meta.group.length + 1);
      group = /^date($|_)/.test(casePart) ? 'DATE' : 'TEMPORAL';
    }
    if (!sectionMap.has(group)) sectionMap.set(group, {key: group, label: sectionLabel(group), cases: []});
    const resultsForCase = {};
    const detailComps = [];
    for (const comp of competitors) {
      const divergences = byCaseComp.get(caseKey)?.get(comp);
      // A competitor that ran the case gets a count (0 = aligned); one that didn't is
      // absent → n-a. lowerBetter (count) makes 0 the best, divergences ramp to red.
      if (divergences !== undefined) resultsForCase[comp] = {divergence: {valid: divergences, status: 'ok'}};
      const caseSources = sources.get(comp)?.get(caseKey);
      if (caseSources) detailComps.push({name: comp, sources: caseSources});
    }
    sectionMap.get(group).cases.push({key: safeKey(caseKey), title: meta.name, results: resultsForCase});
    // Disagreements: per competitor, the exact deduped values it diverged on. Present
    // only on rows that actually disagree (so the hover shows it just for those).
    const perComp = divByCase.get(caseKey);
    const disagreements = [];
    if (perComp) {
      for (const comp of competitors) {
        const buckets = perComp.get(comp);
        if (!buckets) continue;
        const accepts = [...buckets.accepts];
        const rejects = [...buckets.rejects];
        if (accepts.length || rejects.length) disagreements.push({competitor: comp, accepts, rejects});
      }
    }
    // samples are shared across competitors → one block per case (absent key omitted).
    fs.writeFileSync(
      path.join(outDir, `${safeKey(caseKey)}.json`),
      JSON.stringify({competitors: detailComps, samplesCode: samplesCodeFor(caseKey), disagreements: disagreements.length ? disagreements : undefined})
    );
  }

  const index = {
    bench: 'alignment',
    label: 'Correctness',
    unit: 'count',
    showInvalid: false,
    hasSamples: true,
    metrics: [
      {
        key: 'divergence',
        label: 'Divergences from mion',
        metricLabel: 'samples each library treats differently than mion',
        lowerBetter: true,
        cellHint: 'samples the library accepts that mion rejects (0 = fully aligned)',
      },
    ],
    competitors,
    versions: ENV?.versions,
    meta: metaBlock(),
    sections: [...sectionMap.values()],
  };
  fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  return caseMeta.size;
}

// ── compile-time bench ───────────────────────────────────────────────────────
// Build-time cost of the two transform-based libraries, from
// container/benchmarks/results/{mion,typia}.compiletime.json. The whole suite is
// compiled as ONE file, on tsgo. The two libraries sit SIDE BY SIDE as columns; the rows
// break the cost down: the three measured tiers (strip = transpile only, typecheck =
// --noEmit, full = transform + emit the validators) plus the two derived costs that fall
// out of them (type-checking = typecheck − strip; transform + emit = full − typecheck).
// unit = 'count' so the ms render bare; the geomean summary is hidden (the rows are not
// comparable to each other).
const COMPILETIME_LIBS = ['mion', 'typia'];

function buildCompiletimeBench() {
  const data = {};
  const competitors = [];
  const versions = {};
  for (const lib of COMPILETIME_LIBS) {
    const file = path.join(RESULTS_DIR, `${lib}.compiletime.json`);
    if (!fs.existsSync(file)) continue;
    data[lib] = JSON.parse(fs.readFileSync(file, 'utf8'));
    competitors.push(lib);
    if (ENV?.versions?.[lib]) versions[lib] = ENV.versions[lib];
  }
  if (competitors.length === 0) {
    process.stderr.write(
      `skip compiletime bench: no results/{mion,typia}.compiletime.json in ${RESULTS_DIR} (run \`pnpm miondevx bench compiletime\`)\n`
    );
    return 0;
  }

  const outDir = path.join(OUT_ROOT, 'compiletime');
  fs.rmSync(outDir, {recursive: true, force: true});
  fs.mkdirSync(outDir, {recursive: true});

  // Transposed layout: the columns are build stages and the rows are the libraries, so
  // mion and typia sit one per row. "tsgo compile" is the reference: a normal tsgo
  // type-check that emits, no validators. "full runtypes" is the build that transforms +
  // emits the validators. "typecheck+full runtypes" is each toolchain's REAL total to
  // type-check AND emit validators: mion runs tsgo (compile) + the vite RT plugin
  // (build) as two passes, so tsgo-compile + full; typia's ttsc type-checks AS it
  // transforms, so its full already includes the compile (no second compile added).
  // "transform cost" = full - tsgo-compile, clamped at 0. (A strip / no-check floor was
  // dropped: type-checking this suite is within the ~100ms tsgo startup/parse noise, so a
  // strip-vs-compile delta was not meaningful.) unit = 'count' renders the ms bare;
  // aggregate + heatmap + strategy tags are off (columns are stages, not competitors).
  const rounded = (n) => Math.round(n * 100) / 100;
  const clamp0 = (n) => Math.max(0, rounded(n));
  const TIERS = [
    ['tsgo compile', (d) => d.typecheck_ms],
    ['full runtypes', (d) => d.full_ms],
    ['typecheck+full runtypes', (d, lib) => (lib === 'typia' ? d.full_ms : d.typecheck_ms + d.full_ms)],
    ['transform cost', (d) => clamp0(d.full_ms - d.typecheck_ms)],
  ];
  const tierLabels = TIERS.map(([label]) => label);
  assertColumns('compiletime', tierLabels);
  // Every declared library is a row, always (same posture as the typecost
  // columns): a lib whose results file is absent — e.g. a quick run narrowed
  // MION_COMPILETIME_COMPETITORS to mion on a fresh .docdata — renders as a
  // row of n/a cells instead of silently dropping out of the comparison.
  const cases = COMPILETIME_LIBS.map((lib) => {
    const results = {};
    if (data[lib]) for (const [label, pick] of TIERS) results[label] = {compiletime: {valid: rounded(pick(data[lib], lib)), status: 'ok'}};
    fs.writeFileSync(path.join(outDir, `${lib}.json`), JSON.stringify({competitors: []}));
    return {key: lib, title: lib, results};
  });

  const typeNote = competitors.map((lib) => `${lib} ${data[lib].types} types`).join(' · ');
  const index = {
    bench: 'compiletime',
    label: 'Compile Time',
    unit: 'count',
    showInvalid: false,
    hideAggregate: true,
    showStrategy: false,
    metrics: [
      {
        key: 'compiletime',
        label: 'Build cost',
        metricLabel: `Whole-suite build ms on tsgo (${typeNote}), lower is better`,
        cellHint: 'whole-suite build time in milliseconds (lower is better)',
        lowerBetter: true,
      },
    ],
    competitors: tierLabels,
    versions: {},
    meta: metaBlock(),
    sections: [{key: 'libs', label: 'Whole suite, on tsgo', cases}],
  };
  fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  return cases.length;
}

export function mergeScriptcSerialization({
  resultsDir = path.join(RESULTS_DIR, 'serialization'),
  outRoot = OUT_ROOT,
  env = ENV,
} = {}) {
  const serDir = path.join(outRoot, 'serialization');
  const indexFile = path.join(serDir, 'index.json');
  if (!fs.existsSync(indexFile)) return false;
  const index = JSON.parse(fs.readFileSync(indexFile, 'utf8'));
  const scriptcFile = path.join(resultsDir, 'mion-scriptc-clone.json');
  let changed = false;

  if (fs.existsSync(scriptcFile)) {
    const scriptcData = JSON.parse(fs.readFileSync(scriptcFile, 'utf8'));
    const byKey = new Map(scriptcData.cases.map((entry) => [safeKey(entry.key), entry.serialization]));
    const col = 'scriptc (clone)';
    if (!index.competitors.includes(col)) index.competitors = [col, ...index.competitors];
    assertColumns('serialization', index.competitors);
    index.columnNotes = {
      ...(index.columnNotes ?? {}),
      [col]: {text: 'Native scriptc binary on the clone strategy.', detail: 'encode cloneEncoder · decode cloneDecoder'},
    };
    for (const section of index.sections) {
      for (const row of section.cases) {
        const m = byKey.get(row.key);
        if (m && m.status === 'ok') {
          row.results[col] = {
            encdec: {valid: m.encOpsSec, invalid: m.decOpsSec, status: 'ok'},
            payload: {valid: m.bytes ?? 0, status: 'ok'},
          };
        }
        const detailFile = path.join(serDir, `${row.key}.json`);
        if (fs.existsSync(detailFile)) {
          const detail = JSON.parse(fs.readFileSync(detailFile, 'utf8'));
          const comps = detail.competitors ?? [];
          if (!comps.some((entry) => entry.name === col)) {
            const cloneEntry = comps.find((entry) => entry.name === 'clone');
            if (cloneEntry) {
              detail.competitors = [{name: col, source: cloneEntry.source}, ...comps];
              fs.writeFileSync(detailFile, JSON.stringify(detail));
            }
          }
        }
      }
    }
    changed = true;
  }

  const meta = metaBlock(false, env);
  if (meta) {
    index.meta = meta;
    changed = true;
  }
  if (changed) fs.writeFileSync(indexFile, JSON.stringify(index));
  return changed;
}

// ── parse bench ──────────────────────────────────────────────────────────────
const PARSE_CASES_DIR = path.join(BENCH_DIR, 'shared/parse-cases');
const PARSE_CASES_REPO_DIR = 'container/benchmarks/shared/parse-cases';
const parseOrder = orderBy(BENCH_COLUMNS.parse);

const PARSE_SOURCE_SPEC = [
  {col: 'mion (scriptc · parse · clone)', file: 'mion/parseCases.ts', varName: 'parseCloneCases'},
  {col: 'mion (parse · clone)', file: 'mion/parseCases.ts', varName: 'parseCloneCases'},
  {col: 'mion (parse · mutate)', file: 'mion/parseCases.ts', varName: 'parseMutateCases'},
  {col: 'mion (restore + validate · clone)', file: 'mion/parseCases.ts', varName: 'restoreValidateCloneCases'},
  {col: 'mion (restore + validate · mutate)', file: 'mion/parseCases.ts', varName: 'restoreValidateMutateCases'},
  {col: 'typia', file: 'typia/parseCases.ts', varName: 'parseCases'},
  {col: 'typebox', file: 'typebox/parseCases.ts', varName: 'parseCases'},
  {col: 'ajv', file: 'ajv/parseCases.ts', varName: 'parseCases'},
  {col: 'zod', file: 'zod/parseCases.ts', varName: 'parseCases'},
];

const PARSE_METRICS = [
  {key: 'parse', label: 'Valid input', metricLabel: 'Valid wire object decoded and validated (ops/sec, higher is better)'},
  {key: 'parseInvalid', label: 'Invalid input', metricLabel: 'Invalid wire input rejected fail-fast (ops/sec, higher is better)'},
];

function emitParseBench(outName, label, rows, competitors, byComp, sources, {outRoot = OUT_ROOT, env = ENV, metrics = PARSE_METRICS} = {}) {
  const outDir = path.join(outRoot, outName);
  fs.rmSync(outDir, {recursive: true, force: true});
  fs.mkdirSync(outDir, {recursive: true});

  const sectionMap = new Map();
  for (const row of rows) {
    if (!sectionMap.has(row.group)) {
      const source = path.posix.join(PARSE_CASES_REPO_DIR, sourceFileIn(PARSE_CASES_DIR, row.group));
      sectionMap.set(row.group, {key: row.group, label: sectionLabel(row.group), source, cases: []});
    }
    const resultsForCase = {};
    const detailComps = [];
    for (const comp of competitors) {
      const c = byComp.get(comp)?.get(row.key);
      if (c?.parse) {
        const m = c.parse;
        resultsForCase[comp] = {
          parse: {valid: m.validOpsSec, status: m.status},
          parseInvalid: {valid: m.invalidOpsSec, status: m.status},
        };
      }
      const src = sources.get(comp)?.get(row.key)?.validate;
      if (src) detailComps.push({name: comp, source: src});
    }
    sectionMap.get(row.group).cases.push({key: safeKey(row.key), title: row.name, results: resultsForCase});
    fs.writeFileSync(path.join(outDir, `${safeKey(row.key)}.json`), JSON.stringify({competitors: detailComps}));
  }

  const versions = {};
  if (env?.versions) {
    for (const comp of competitors) {
      const lib = comp.startsWith('mion') ? 'mion' : comp;
      if (env.versions[lib]) versions[comp] = env.versions[lib];
    }
  }

  const index = {
    bench: outName,
    label,
    unit: 'ops',
    showInvalid: true,
    metrics,
    competitors,
    versions,
    meta: env ? {generatedAt: env.generatedAt, os: env.os, cpu: env.cpu, cores: env.cores, node: env.node} : undefined,
    sections: [...sectionMap.values()],
  };
  fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  return rows.length;
}

export function buildParseBench({resultsDir = path.join(RESULTS_DIR, 'parse'), outRoot = OUT_ROOT, env = ENV} = {}) {
  const results = readCompetitorResults(resultsDir);
  if (results.length === 0) {
    process.stderr.write(`skip parse bench: no results in ${resultsDir} (run \`pnpm miondevx bench parse\` first)\n`);
    return 0;
  }
  const competitors = results.map((r) => r.competitor).sort(parseOrder);
  assertColumns('parse', competitors);
  const byComp = byCompetitor(results);
  const rows = results.reduce((longest, r) => (r.cases.length > longest.length ? r.cases : longest), []);
  const sources = new Map();
  for (const spec of PARSE_SOURCE_SPEC) {
    sources.set(spec.col, extractCaseSources(path.join(COMPETITORS_DIR, spec.file), spec.varName));
  }
  return emitParseBench('parse', 'Parse', rows, competitors, byComp, sources, {outRoot, env});
}

// ── dedicated typed-input validation bench (scriptc vs Node, typedInput vs unknown) ──
export function buildTypedValidationBench({
  resultsDir = path.join(RESULTS_DIR, 'typed-validation'),
  outRoot = OUT_ROOT,
  env = ENV,
} = {}) {
  const results = readCompetitorResults(resultsDir);
  if (results.length === 0) {
    process.stderr.write(`skip typed-validation bench: no results in ${resultsDir} (run \`pnpm miondevx bench typed-validation\` first)\n`);
    return 0;
  }
  const columns = BENCH_COLUMNS['typed-validation'];
  const order = (a, b) => columns.indexOf(a) - columns.indexOf(b);
  const competitors = results.map((r) => r.competitor).sort(order);
  assertColumns('typed-validation', competitors);
  const byComp = byCompetitor(results);
  const rows = results.reduce((longest, r) => (r.cases.length > longest.length ? r.cases : longest), []);
  const sources = new Map();
  return emitValidationBench('typed-validation', 'Typed-Input Validation', rows, competitors, byComp, sources, {
    outRoot,
    env,
    metrics: [
      {key: 'validate', label: 'Is valid', metricLabel: 'Is valid on typed T structs (ops/sec, higher is better)'},
      {key: 'validationErrors', label: 'Get errors', metricLabel: 'Get errors on typed T structs (ops/sec, higher is better)'},
    ],
  });
}

// ── scriptc native-vs-Node summary benches ───────────────────────────────────
export function buildScriptcBench({
  parseResultsDir = path.join(RESULTS_DIR, 'parse'),
  serializationResultsDir = path.join(RESULTS_DIR, 'serialization'),
  outRoot = OUT_ROOT,
  env = ENV,
} = {}) {
  const columns = BENCH_COLUMNS['scriptc-parse'];
  let total = 0;

  const parseResults = readCompetitorResults(parseResultsDir);
  const parseByComp = byCompetitor(parseResults);
  const nativeParse = parseByComp.get('mion (scriptc · parse · clone)');
  const nodeParse = parseByComp.get('mion (parse · clone)');
  if (nativeParse && nodeParse) {
    assertColumns('scriptc-parse', columns);
    const parseRows = parseResults.find((entry) => entry.competitor === 'mion (parse · clone)').cases;
    const parseSources = extractCaseSources(path.join(COMPETITORS_DIR, 'mion/parseCases.ts'), 'parseCloneCases');
    const byComp = new Map([
      ['mion (scriptc)', nativeParse],
      ['mion (node)', nodeParse],
    ]);
    const sources = new Map([
      ['mion (scriptc)', parseSources],
      ['mion (node)', parseSources],
    ]);
    total += emitParseBench('scriptc-parse', 'Native with scriptc (Parse)', parseRows, columns, byComp, sources, {
      outRoot,
      env,
      metrics: [
        {key: 'parse', label: 'Valid input', metricLabel: 'Valid wire object decoded and validated, clone mode (ops/sec, higher is better)'},
        {key: 'parseInvalid', label: 'Invalid input', metricLabel: 'Invalid wire input rejected fail-fast, clone mode (ops/sec, higher is better)'},
      ],
    });
  }

  const serIndexFile = path.join(outRoot, 'serialization', 'index.json');
  const scriptcSerFile = path.join(serializationResultsDir, 'mion-scriptc-clone.json');
  if (fs.existsSync(serIndexFile) && fs.existsSync(scriptcSerFile)) {
    assertColumns('scriptc-serialization', columns);
    const serIndex = JSON.parse(fs.readFileSync(serIndexFile, 'utf8'));
    const scriptcSer = JSON.parse(fs.readFileSync(scriptcSerFile, 'utf8'));
    const byKey = new Map(scriptcSer.cases.map((entry) => [safeKey(entry.key), entry.serialization]));
    const outDir = path.join(outRoot, 'scriptc-serialization');
    fs.rmSync(outDir, {recursive: true, force: true});
    fs.mkdirSync(outDir, {recursive: true});

    const sections = [];
    for (const section of serIndex.sections) {
      const cases = [];
      for (const row of section.cases) {
        const nodeClone = row.results?.clone;
        if (!nodeClone) continue;
        const results = {'mion (node)': nodeClone};
        const nativeMetric = byKey.get(row.key);
        if (nativeMetric && nativeMetric.status === 'ok') {
          results['mion (scriptc)'] = {
            encdec: {valid: nativeMetric.encOpsSec, invalid: nativeMetric.decOpsSec, status: 'ok'},
            payload: {valid: nativeMetric.bytes ?? 0, status: 'ok'},
          };
        }
        cases.push({key: row.key, title: row.title, jsonSafe: row.jsonSafe, results});
        const srcDetailFile = path.join(outRoot, 'serialization', `${row.key}.json`);
        let cloneSource = '';
        if (fs.existsSync(srcDetailFile)) {
          const detail = JSON.parse(fs.readFileSync(srcDetailFile, 'utf8'));
          cloneSource = (detail.competitors ?? []).find((entry) => entry.name === 'clone')?.source ?? '';
        }
        const detailComps = cloneSource
          ? [
              {name: 'mion (scriptc)', source: cloneSource},
              {name: 'mion (node)', source: cloneSource},
            ]
          : [];
        fs.writeFileSync(path.join(outDir, `${row.key}.json`), JSON.stringify({competitors: detailComps}));
        total += 1;
      }
      if (cases.length > 0) sections.push({key: section.key, label: section.label, source: section.source, cases});
    }

    const index = {
      bench: 'scriptc-serialization',
      label: 'Native with scriptc (JSON Round Trip)',
      showStrategy: false,
      competitors: columns,
      bandwidthsMbps: serIndex.bandwidthsMbps,
      defaultBandwidthMbps: serIndex.defaultBandwidthMbps,
      metrics: serIndex.metrics,
      meta: metaBlock(false, env) ?? serIndex.meta,
      sections,
    };
    fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify(index));
  }

  return total;
}

if (process.argv[1] && process.argv[1].endsWith('gen-docs.mjs')) {
  const v = buildValidationBench();
  process.stdout.write(`validation bench: ${v} cases → container/website/site-layers/mion-io/public/bench-data/validation/\n`);
  const p = buildParseBench();
  process.stdout.write(`parse bench: ${p} cases → container/website/site-layers/mion-io/public/bench-data/parse/\n`);
  const mergeNote = mergeScriptcSerialization() ? 'merged + stamped' : 'skipped (no serialization/index.json yet)';
  process.stdout.write(`serialization bench: ${mergeNote} → container/website/site-layers/mion-io/public/bench-data/serialization/index.json\n`);
  const tv = buildTypedValidationBench();
  process.stdout.write(`typed-validation bench: ${tv} cases → container/website/site-layers/mion-io/public/bench-data/typed-validation/\n`);
  const s = buildScriptcBench();
  process.stdout.write(`scriptc bench: ${s} cases → container/website/site-layers/mion-io/public/bench-data/scriptc-{parse,serialization}/\n`);
  const t = buildTypecostBench();
  process.stdout.write(`typecost bench: ${t} cases → container/website/site-layers/mion-io/public/bench-data/typecost/\n`);
  const c = buildCompiletimeBench();
  process.stdout.write(`compiletime bench: ${c} cases → container/website/site-layers/mion-io/public/bench-data/compiletime/\n`);
  const a = buildAlignmentBench();
  process.stdout.write(`alignment bench: ${a} cases → container/website/site-layers/mion-io/public/bench-data/alignment/\n`);
}

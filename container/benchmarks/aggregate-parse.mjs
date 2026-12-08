// Reads every results/parse/<slug>.json, joins by case key, and prints comparison
// tables for BOTH valid (decode + validate) and invalid (fail-fast reject) parse throughput.
// Exits non-zero if any competitor has a fail or errored case.

import {readdirSync, readFileSync} from 'node:fs';
import path from 'node:path';

const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.resolve(process.cwd(), 'results');
const PARSE_DIR = path.join(RESULTS_DIR, 'parse');

const PREFERRED = [
  'mion (parse · clone)',
  'mion (parse · mutate)',
  'mion (restore + validate · clone)',
  'mion (restore + validate · mutate)',
  'typia',
  'typebox',
  'ajv',
  'zod',
];

const COL = 14;
const KEYW = 28;
const padR = (s, n) => (s.length > n ? s.slice(0, n - 1) + '…' : s.padEnd(n));
const padL = (s, n) => s.padStart(n);
const fmt = (n) => (n <= 0 ? '' : n >= 1e6 ? `${(n / 1e6).toFixed(1)}M/s` : n >= 1e3 ? `${(n / 1e3).toFixed(0)}k/s` : `${n.toFixed(0)}/s`);

function loadParseResults(dir) {
  let files;
  try {
    files = readdirSync(dir);
  } catch {
    return [];
  }
  const out = [];
  for (const file of files.filter((f) => /^[^.]+\.json$/.test(f))) {
    try {
      const parsed = JSON.parse(readFileSync(path.join(dir, file), 'utf8'));
      if (typeof parsed?.competitor === 'string' && Array.isArray(parsed.cases) && parsed.summary) out.push(parsed);
    } catch {
      // Ignore unreadable files.
    }
  }
  return out;
}

function shortHeader(name) {
  return name
    .replace('mion (parse · clone)', 'mion:p-clone')
    .replace('mion (parse · mutate)', 'mion:p-mut')
    .replace('mion (restore + validate · clone)', 'mion:rv-cln')
    .replace('mion (restore + validate · mutate)', 'mion:rv-mut');
}

function cell(c, field) {
  if (!c?.parse) return '—';
  const m = c.parse;
  if (m.status === 'not-supported') return '—';
  if (m.status === 'fail') return 'FAIL';
  if (m.status === 'errored') return 'ERROR';
  return fmt(m[field]) || 'ok';
}

function renderSection(title, field, competitors, byKey, rows) {
  console.log(`\n══════ ${title} ══════`);
  console.log(padR('case', KEYW) + competitors.map((c) => padL(shortHeader(c), COL)).join(''));
  console.log('-'.repeat(KEYW + COL * competitors.length));
  let lastGroup = '';
  for (const row of rows) {
    if (row.group !== lastGroup) {
      lastGroup = row.group;
      console.log(`· ${row.group}`);
    }
    let line = padR('  ' + row.name, KEYW);
    for (const name of competitors) line += padL(cell(byKey.get(name)?.get(row.key), field), COL);
    console.log(line);
  }
}

function main() {
  const results = loadParseResults(PARSE_DIR);
  if (results.length === 0) {
    console.error(`aggregate-parse: no results/parse/*.json in ${PARSE_DIR} - run the parse competitors first.`);
    return 1;
  }
  const order = (a, b) => (PREFERRED.indexOf(a) + 1 || 99) - (PREFERRED.indexOf(b) + 1 || 99) || a.localeCompare(b);
  const competitors = results.map((r) => r.competitor).sort(order);
  const byKey = new Map(results.map((r) => [r.competitor, new Map(r.cases.map((c) => [c.key, c]))]));
  const rows = results.reduce((longest, r) => (r.cases.length > longest.length ? r.cases : longest), []);

  console.log('\nParse benchmark (wire object -> decoded + validated value, ops/sec)');
  renderSection('PARSE · valid input (ops/sec)', 'validOpsSec', competitors, byKey, rows);
  renderSection('PARSE · invalid input fail-fast (ops/sec)', 'invalidOpsSec', competitors, byKey, rows);

  console.log('\nCoverage:');
  let failed = 0;
  for (const name of competitors) {
    const r = results.find((x) => x.competitor === name);
    failed += r.summary.fail + r.summary.errored;
    const s = r.summary.parse;
    console.log(`  ${padR(name, 36)} ok=${s.ok}  fail=${s.fail}${s.errored ? `  errored=${s.errored}` : ''}  n/s=${s.notSupported}  / ${r.summary.total}`);
  }

  if (failed > 0) {
    console.log(`\n✗ ${failed} fail/errored parse case(s):`);
    for (const r of results) {
      for (const c of r.cases) {
        if (c.parse.status === 'fail' || c.parse.status === 'errored') {
          console.log(`  ${r.competitor} / ${c.key}: ${c.parse.status}${c.parse.detail ? ` - ${c.parse.detail}` : ''}`);
        }
      }
    }
    return 1;
  }
  console.log('\n✓ every supported parse function passed valid + invalid correctness for all cases.');
  return 0;
}

process.exit(main());

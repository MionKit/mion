// The compare step of scripts/core/scriptc-suites.mjs, kept free of I/O so its unit test can plant every failure.

export const RESULT_PREFIX = '@@scriptc-test';

/** Reads the `@@scriptc-test <status> <name>` lines the native runner prints into a name → status map. */
export function parseNativeResults(output) {
  const results = new Map();
  for (const line of output.split('\n')) {
    if (!line.startsWith(RESULT_PREFIX + '\t')) continue;
    const [, status, name] = line.split('\t');
    results.set(name, status);
  }
  return results;
}

/** Reads vitest's JSON report into a name → status map, names joined the way the native runner joins them. */
export function parseVitestResults(report) {
  const results = new Map();
  for (const file of report.testResults ?? []) {
    for (const test of file.assertionResults ?? []) {
      const name = [...test.ancestorTitles, test.title].join(' > ');
      results.set(name, test.status === 'passed' ? 'pass' : test.status === 'failed' ? 'fail' : 'skip');
    }
  }
  return results;
}

/** `flags`: noRun / noCompile name sets, `unmatched` prefixes naming no node test, `expected` the lane's pinned counts. */
export function compareSuite({node, native, flags}) {
  const problems = [];
  for (const [name, status] of node) {
    // A test node skips by condition (`it.skipIf`) must skip in the binary too.
    if (status === 'skip') {
      const nativeStatus = native.get(name);
      if (nativeStatus !== 'skip') problems.push(`"${name}" is skipped in node but the binary reported ${nativeStatus ?? 'nothing'}`);
      continue;
    }
    if (status !== 'pass') {
      problems.push(`node: "${name}" did not pass (${status})`);
      continue;
    }
    if (flags.noCompile.has(name)) {
      if (native.has(name)) problems.push(`"${name}" is flagged no-compile but is in the binary`);
      continue;
    }
    const nativeStatus = native.get(name);
    if (nativeStatus === undefined) {
      problems.push(`"${name}" passes in node but is missing from the binary`);
    } else if (flags.noRun.has(name)) {
      if (nativeStatus !== 'skip') problems.push(`"${name}" is flagged no-run but the binary reported ${nativeStatus}`);
    } else if (nativeStatus !== 'pass') {
      problems.push(`"${name}" passes in node but ${nativeStatus === 'skip' ? 'was skipped' : 'failed'} in the binary`);
    }
  }
  for (const name of native.keys()) if (!node.has(name)) problems.push(`"${name}" is in the binary but not in node`);
  for (const prefix of flags.unmatched ?? []) problems.push(`the flag "${prefix}" names no node test`);
  if (flags.noRun.size !== flags.expected.noRun)
    problems.push(`${flags.noRun.size} no-run tests, the lane pins ${flags.expected.noRun}`);
  if (flags.noCompile.size !== flags.expected.noCompile)
    problems.push(`${flags.noCompile.size} no-compile tests, the lane pins ${flags.expected.noCompile}`);
  return problems;
}

/** Totals printed per suite. */
export function summarize({node, native, flags}) {
  let passed = 0;
  let skipped = 0;
  for (const status of native.values()) {
    if (status === 'pass') passed++;
    else if (status === 'skip') skipped++;
  }
  return {total: node.size, passed, skipped, leftOut: flags.noCompile.size};
}

/** Verifies every test file on disk is either covered by the lane or listed as JS-only with a reason. */
export function findCoverageProblems({diskFiles, coveredFiles, jsOnlyEntries}) {
  const problems = [];
  const diskSet = new Set(diskFiles);
  const coveredSet = new Set(coveredFiles);
  const jsOnlySet = new Set();
  for (const entry of jsOnlyEntries) {
    if (!entry.reason || !entry.reason.trim()) problems.push(`JS-only entry "${entry.file}" has no reason`);
    if (jsOnlySet.has(entry.file)) problems.push(`JS-only entry "${entry.file}" is listed twice`);
    jsOnlySet.add(entry.file);
    if (!diskSet.has(entry.file)) problems.push(`JS-only entry "${entry.file}" does not exist on disk`);
    if (coveredSet.has(entry.file)) problems.push(`"${entry.file}" is both covered by the lane and on the JS-only list`);
  }
  for (const file of diskFiles) {
    if (!coveredSet.has(file) && !jsOnlySet.has(file)) {
      problems.push(`"${file}" is neither covered by the lane nor on the JS-only list`);
    }
  }
  return problems;
}

/** Aggregates per-suite totals and reason-grouped skip counts for the end-of-run summary. */
export function summarizeRun({entries, jsOnlyCount}) {
  let suites = 0;
  let features = 0;
  let fixedTuples = 0;
  let total = 0;
  let passed = 0;
  let skipped = 0;
  let leftOut = 0;
  const noRunByReason = new Map();
  const noCompileByReason = new Map();
  for (const entry of entries) {
    if (entry.kind === 'fixed-tuples') fixedTuples++;
    else if (entry.kind === 'feature') features++;
    else suites++;
    total += entry.totals.total;
    passed += entry.totals.passed;
    skipped += entry.totals.skipped;
    leftOut += entry.totals.leftOut;
    for (const [reason, count] of entry.noRunReasons ?? []) {
      noRunByReason.set(reason, (noRunByReason.get(reason) ?? 0) + count);
    }
    for (const [reason, count] of entry.noCompileReasons ?? []) {
      noCompileByReason.set(reason, (noCompileByReason.get(reason) ?? 0) + count);
    }
  }
  const sortReasons = (map) => [...map.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  return {
    suites,
    features,
    fixedTuples,
    jsOnly: jsOnlyCount,
    total,
    passed,
    skipped,
    leftOut,
    noRunByReason: sortReasons(noRunByReason),
    noCompileByReason: sortReasons(noCompileByReason),
  };
}

/** Formats the end-of-run summary lines. */
export function formatRunSummary(summary) {
  const lines = [
    `-> summary: ${summary.suites} suites, ${summary.features} feature files` +
      (summary.fixedTuples ? `, ${summary.fixedTuples} fixed-tuples files` : '') +
      `, ${summary.jsOnly} JS-only files`,
    `   tests: ${summary.total} total, ${summary.passed} passed in the binary, ${summary.skipped} no-run, ${summary.leftOut} no-compile`,
  ];
  if (summary.noRunByReason.length) {
    lines.push('   no-run by reason:');
    for (const [reason, count] of summary.noRunByReason) lines.push(`     ${count}\t${reason}`);
  }
  if (summary.noCompileByReason.length) {
    lines.push('   no-compile by reason:');
    for (const [reason, count] of summary.noCompileByReason) lines.push(`     ${count}\t${reason}`);
  }
  return lines.join('\n');
}

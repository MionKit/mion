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
    // A test node skips by condition (`it.skipIf`) is skipped in the binary too, by the same condition.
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

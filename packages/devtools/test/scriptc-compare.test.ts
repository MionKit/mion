// The compare step of the scriptc suites lane (scripts/lib/scriptc-compare.mjs): every way a native run can disagree
// with node is planted once and must be reported, and a clean run reports nothing.
import {describe, expect, it} from 'vitest';
import {
  compareSuite,
  findCoverageProblems,
  formatRunSummary,
  parseNativeResults,
  parseVitestResults,
  summarize,
  summarizeRun,
  // @ts-expect-error untyped .mjs
} from '../../../scripts/lib/scriptc-compare.mjs';

const node = new Map([
  ['Atomic > string', 'pass'],
  ['Atomic > never', 'pass'],
  ['Atomic > regexp', 'pass'],
]);
const flags = (noRun: string[], noCompile: string[], expected = {noRun: noRun.length, noCompile: noCompile.length}) => ({
  noRun: new Set(noRun),
  noCompile: new Set(noCompile),
  expected,
});
const clean = () =>
  new Map([
    ['Atomic > string', 'pass'],
    ['Atomic > never', 'skip'],
  ]);
const cleanFlags = () => flags(['Atomic > never'], ['Atomic > regexp']);

describe('scriptc compare', () => {
  it('reports nothing for a run that matches node and its flags', () => {
    expect(compareSuite({node, native: clean(), flags: cleanFlags()})).toEqual([]);
    expect(summarize({node, native: clean(), flags: cleanFlags()})).toEqual({total: 3, passed: 1, skipped: 1, leftOut: 1});
  });

  it('reports a test that fails in the binary', () => {
    const native = clean().set('Atomic > string', 'fail');
    expect(compareSuite({node, native, flags: cleanFlags()})).toEqual([
      '"Atomic > string" passes in node but failed in the binary',
    ]);
  });

  it('reports an unflagged test the binary skipped, and one it lacks', () => {
    expect(compareSuite({node, native: clean().set('Atomic > string', 'skip'), flags: cleanFlags()})).toEqual([
      '"Atomic > string" passes in node but was skipped in the binary',
    ]);
    const native = clean();
    native.delete('Atomic > string');
    expect(compareSuite({node, native, flags: cleanFlags()})).toEqual([
      '"Atomic > string" passes in node but is missing from the binary',
    ]);
  });

  it('reports a test only the binary has', () => {
    expect(compareSuite({node, native: clean().set('Atomic > extra', 'pass'), flags: cleanFlags()})).toEqual([
      '"Atomic > extra" is in the binary but not in node',
    ]);
  });

  it('reports a no-run test missing from the binary or not skipped there', () => {
    const missing = clean();
    missing.delete('Atomic > never');
    expect(compareSuite({node, native: missing, flags: cleanFlags()})).toEqual([
      '"Atomic > never" passes in node but is missing from the binary',
    ]);
    expect(compareSuite({node, native: clean().set('Atomic > never', 'pass'), flags: cleanFlags()})).toEqual([
      '"Atomic > never" is flagged no-run but the binary reported pass',
    ]);
  });

  it('reports a no-compile test the binary still has', () => {
    expect(compareSuite({node, native: clean().set('Atomic > regexp', 'pass'), flags: cleanFlags()})).toEqual([
      '"Atomic > regexp" is flagged no-compile but is in the binary',
    ]);
  });

  it('reports a wrong count of either flag kind, and a flag naming no test', () => {
    expect(
      compareSuite({node, native: clean(), flags: flags(['Atomic > never'], ['Atomic > regexp'], {noRun: 2, noCompile: 0})})
    ).toEqual(['1 no-run tests, the lane pins 2', '1 no-compile tests, the lane pins 0']);
    const stale = {...cleanFlags(), unmatched: ['gone']};
    expect(compareSuite({node, native: clean(), flags: stale})).toEqual(['the flag "gone" names no node test']);
  });

  it('accepts a test both sides skip by condition, and reports one only node skips', () => {
    const skippedInNode = new Map(node).set('Atomic > skipIf', 'skip');
    expect(compareSuite({node: skippedInNode, native: clean().set('Atomic > skipIf', 'skip'), flags: cleanFlags()})).toEqual([]);
    expect(compareSuite({node: skippedInNode, native: clean().set('Atomic > skipIf', 'pass'), flags: cleanFlags()})).toEqual([
      '"Atomic > skipIf" is skipped in node but the binary reported pass',
    ]);
    expect(compareSuite({node: skippedInNode, native: clean(), flags: cleanFlags()})).toEqual([
      '"Atomic > skipIf" is skipped in node but the binary reported nothing',
    ]);
  });

  it('leaves non-strict tests to the plain pass and pins their count', () => {
    const split = {...cleanFlags(), nonStrict: new Set(['Atomic > string']), expected: {noRun: 1, noCompile: 1, nonStrict: 1}};
    const strictRun = new Map([['Atomic > never', 'skip']]);
    expect(compareSuite({node, native: strictRun, flags: split})).toEqual([]);
    expect(compareSuite({node, native: new Map(strictRun).set('Atomic > string', 'pass'), flags: split})).toEqual([
      '"Atomic > string" runs in the plain pass but the binary reported pass',
    ]);
    const plainFlags = {noRun: new Set(), noCompile: new Set(), nonStrict: new Set(['Atomic > string']), plainOfStrict: true};
    const plainRun = new Map([
      ['Atomic > string', 'pass'],
      ['Atomic > never', 'skip'],
      ['Atomic > regexp', 'skip'],
    ]);
    expect(
      compareSuite({node, native: plainRun, flags: {...plainFlags, expected: {noRun: 0, noCompile: 0, nonStrict: 1}}})
    ).toEqual([]);
    expect(
      compareSuite({
        node,
        native: new Map(plainRun).set('Atomic > never', 'pass'),
        flags: {...plainFlags, expected: {noRun: 0, noCompile: 0, nonStrict: 2}},
      })
    ).toEqual(['"Atomic > never" runs in the strict pass but the binary reported pass', '1 non-strict tests, the lane pins 2']);
  });

  it('runs every test of an untypedPlain suite in its plain pass', () => {
    const plainFlags = {...cleanFlags(), nonStrict: new Set(['Atomic > string']), plainOfStrict: true, untypedPlain: true};
    const expected = {noRun: 1, noCompile: 1, nonStrict: 1};
    expect(compareSuite({node, native: clean(), flags: {...plainFlags, expected}})).toEqual([]);
    expect(
      compareSuite({node, native: new Map(clean()).set('Atomic > string', 'fail'), flags: {...plainFlags, expected}})
    ).toEqual(['"Atomic > string" passes in node but failed in the binary']);
  });

  it('reports a test that fails in node', () => {
    expect(compareSuite({node: new Map(node).set('Atomic > string', 'fail'), native: clean(), flags: cleanFlags()})).toEqual([
      'node: "Atomic > string" did not pass (fail)',
    ]);
  });

  it('reads both result formats into names joined the same way', () => {
    const native = parseNativeResults('noise\n@@scriptc-test\tpass\tAtomic > string\n@@scriptc-test\tskip\tAtomic > never\n');
    const vitest = parseVitestResults({
      testResults: [
        {
          assertionResults: [
            {ancestorTitles: ['Atomic'], title: 'string', status: 'passed'},
            {ancestorTitles: ['Atomic'], title: 'never', status: 'skipped'},
          ],
        },
      ],
    });
    expect([...native]).toEqual([...vitest]);
  });

  it('enforces that every test file is covered or listed as JS-only with a reason', () => {
    const cleanCheck = findCoverageProblems({
      diskFiles: ['suites/a.test.ts', 'features/b.test.ts', 'features/c.test.ts'],
      coveredFiles: ['suites/a.test.ts', 'features/b.test.ts'],
      jsOnlyEntries: [{file: 'features/c.test.ts', reason: 'uses new Function'}],
    });
    expect(cleanCheck).toEqual([]);

    const badCheck = findCoverageProblems({
      diskFiles: ['suites/a.test.ts', 'features/missing.test.ts', 'features/both.test.ts'],
      coveredFiles: ['suites/a.test.ts', 'features/both.test.ts'],
      jsOnlyEntries: [
        {file: 'features/both.test.ts', reason: 'dup'},
        {file: 'features/ghost.test.ts', reason: ''},
      ],
    });
    expect(badCheck).toEqual([
      '"features/both.test.ts" is both covered by the lane and on the JS-only list',
      'JS-only entry "features/ghost.test.ts" has no reason',
      'JS-only entry "features/ghost.test.ts" does not exist on disk',
      '"features/missing.test.ts" is neither covered by the lane nor on the JS-only list',
    ]);
  });

  it('aggregates and formats end-of-run summary counts grouped by reason', () => {
    const summary = summarizeRun({
      entries: [
        {
          totals: {total: 10, passed: 7, skipped: 2, leftOut: 1},
          noRunReasons: new Map([['new Function', 2]]),
          noCompileReasons: new Map([['Temporal', 1]]),
        },
        {
          totals: {total: 5, passed: 4, skipped: 1, leftOut: 0},
          noRunReasons: new Map([['new Function', 1]]),
          noCompileReasons: new Map(),
        },
      ],
      jsOnlyCount: 4,
    });
    expect(summary).toEqual({
      suites: 2,
      jsOnly: 4,
      total: 15,
      passed: 11,
      skipped: 3,
      leftOut: 1,
      noRunByReason: [['new Function', 3]],
      noCompileByReason: [['Temporal', 1]],
    });
    const text = formatRunSummary(summary);
    expect(text).toContain('2 suites, 4 JS-only files');
    expect(text).toContain('15 total, 11 passed in the binary, 3 no-run, 1 no-compile');
    expect(text).toContain('3\tnew Function');
    expect(text).toContain('1\tTemporal');
  });
});

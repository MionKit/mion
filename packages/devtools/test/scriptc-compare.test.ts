// The compare step of the scriptc suites lane (scripts/lib/scriptc-compare.mjs): every way a native run can disagree
// with node is planted once and must be reported, and a clean run reports nothing.
import {describe, expect, it} from 'vitest';
// @ts-expect-error untyped .mjs
import {compareSuite, parseNativeResults, parseVitestResults, summarize} from '../../../scripts/lib/scriptc-compare.mjs';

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
});

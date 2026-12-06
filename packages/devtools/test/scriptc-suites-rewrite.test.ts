// The suite rewrite of the scriptc suites lane (scripts/core/scriptc-suites.mjs): imports are repointed, a
// `no-compile` case is removed whole, and every flag reports the test-name starts it covers.
import {describe, expect, it} from 'vitest';
// @ts-expect-error untyped .mjs
import {rewriteSuiteSource} from '../../../scripts/core/scriptc-suites.mjs';

const SUITE = `import {it} from 'vitest';
import {x} from '@mionjs/run-types';
import {y} from './local.ts';
export const cases = {
  kept: {title: 'Kept', validate: () => 1},
  gone: {
    title: 'Gone',
    scriptc: {skip: 'no-compile', reason: 'r', version: '0.5.1'},
    validate: () => 2,
  },
  partial: {title: 'Partial', scriptc: {skip: 'no-run', forms: ['mockType/static', 'validate/reflect'], reason: 'r', version: '0.5.1'}},
  whole: {title: 'Whole', scriptc: {skip: 'no-run', reason: 'r', version: '0.5.1'}},
  last: {title: 'Last', scriptc: {skip: 'no-compile', reason: 'r', version: '0.5.1'}}
};
`;

const specifierFor = (specifier: string) =>
  ({vitest: '../util/nativeRunner.ts', '@mionjs/run-types': '../../src/index.ts'})[specifier];

describe('scriptc suites rewrite', () => {
  it('repoints imports, removes no-compile cases and reports each flag', () => {
    const {output, noRun, noCompile} = rewriteSuiteSource('suite.ts', SUITE, specifierFor);
    // Removing the last case leaves the comma before it, which is still valid.
    expect(output).toBe(`import {it} from '../util/nativeRunner.ts';
import {x} from '../../src/index.ts';
import {y} from './local.ts';
export const cases = {
  kept: {title: 'Kept', validate: () => 1},
  partial: {title: 'Partial', scriptc: {skip: 'no-run', forms: ['mockType/static', 'validate/reflect'], reason: 'r', version: '0.5.1'}},
  whole: {title: 'Whole', scriptc: {skip: 'no-run', reason: 'r', version: '0.5.1'}},
};
`);
    expect(noRun).toEqual(['Partial — mockType/static', 'Partial — validate/reflect', 'Whole — ']);
    expect(noCompile).toEqual(['Gone — ', 'Last — ']);
  });

  it('keeps the no-compile case it is told to keep, for --recheck-flags', () => {
    const {output, noCompile} = rewriteSuiteSource('suite.ts', SUITE, specifierFor, 'Gone');
    expect(output).toContain("title: 'Gone'");
    expect(output).not.toContain("title: 'Last'");
    expect(noCompile).toEqual(['Last — ']);
  });

  it('rejects a no-compile flag with forms and an unknown skip', () => {
    const withForms = `const c = {a: {title: 'A', scriptc: {skip: 'no-compile', forms: ['validate/static']}}};`;
    expect(() => rewriteSuiteSource('s.ts', withForms, specifierFor)).toThrow('no-compile removes the whole case');
    const unknown = `const c = {a: {title: 'A', scriptc: {skip: 'later'}}};`;
    expect(() => rewriteSuiteSource('s.ts', unknown, specifierFor)).toThrow("unknown skip 'later'");
  });
});

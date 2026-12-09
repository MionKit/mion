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

  it('cuts standalone it(...) tests listed in noCompileTests and respects keepTitle', () => {
    const standalone = `import {describe, it} from 'vitest';
describe('s', () => {
  it('keep me', () => {});
  it('cut one', () => {});
  it('cut two', () => {});
});
`;
    const cut = rewriteSuiteSource('standalone.test.ts', standalone, specifierFor, undefined, ['cut one', 'cut two']);
    expect(cut.output).toContain("it('keep me'");
    expect(cut.output).not.toContain("it('cut one'");
    expect(cut.output).not.toContain("it('cut two'");
    expect(cut.noCompile).toEqual(['=cut one', '=cut two']);

    const kept = rewriteSuiteSource('standalone.test.ts', standalone, specifierFor, 'cut one', ['cut one', 'cut two']);
    expect(kept.output).toContain("it('cut one'");
    expect(kept.output).not.toContain("it('cut two'");
    expect(kept.noCompile).toEqual(['=cut two']);
  });

  it('injects nativeRunner imports for test files using vitest globals without importing vitest', () => {
    const globalsOnly = `describe('g', () => {
  beforeEach(() => {});
  it('works', () => {
    expect(1).toBe(1);
  });
});
`;
    const rewritten = rewriteSuiteSource('features/sample.test.ts', globalsOnly, specifierFor);
    expect(rewritten.output.startsWith("import {beforeEach, describe, expect, it} from '../util/nativeRunner.ts';\n")).toBe(true);
    // Does not inject when vitest is already imported, or for non-test helper files.
    const alreadyImported = `import {describe, it} from 'vitest';\ndescribe('a', () => { it('b', () => {}); });\n`;
    expect(rewriteSuiteSource('features/a.test.ts', alreadyImported, specifierFor).output).not.toContain('beforeEach');
    expect(rewriteSuiteSource('features/helper.ts', globalsOnly, specifierFor).output).toBe(globalsOnly);
  });

  it('extracts cloning case flags with exact clone prefix', () => {
    const cloning = `export const CASES = {
  a: {title: 'Box', scriptc: {skip: 'no-run', reason: 'class limit', version: '0.5.1'}},
  b: {title: 'Temp', scriptc: {skip: 'no-compile', reason: 'Temporal', version: '0.5.1'}},
};
`;
    const rewritten = rewriteSuiteSource('suites/cloning/Objects.ts', cloning, specifierFor);
    expect(rewritten.noRun).toEqual(['=clone - Box']);
    expect(rewritten.noCompile).toEqual(['=clone - Temp']);
    expect(rewritten.reasons.get('=clone - Box')).toBe('class limit');
  });
});

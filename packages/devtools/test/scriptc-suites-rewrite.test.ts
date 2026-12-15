// The suite rewrite of the scriptc suites lane (scripts/core/scriptc-suites.mjs): imports are repointed, a
// `no-compile` case is removed whole, and every flag reports the test-name starts it covers.
import {describe, expect, it} from 'vitest';
// @ts-expect-error untyped .mjs
import {rewriteSuiteSource, untypeValidatorInput} from '../../../scripts/core/scriptc-suites.mjs';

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

  it('injects setCurrentSuite after imports when suiteScope is given', () => {
    const standalone = `import {describe, it} from 'vitest';
import {x} from '@mionjs/run-types';
describe('s', () => {
  it('ok', () => expect(x).toBeDefined());
});
`;
    const scoped = rewriteSuiteSource('features/demo.test.ts', standalone, specifierFor, undefined, [], {
      runnerSpec: '../util/nativeRunner.ts',
      suiteKey: 'features/demo',
    });
    expect(scoped.output).toBe(`import {describe, it} from '../util/nativeRunner.ts';
import {x} from '../../src/index.ts';
import {setCurrentSuite as __mionSetSuite} from "../util/nativeRunner.ts";
__mionSetSuite("features/demo");

describe('s', () => {
  it('ok', () => expect(x).toBeDefined());
});
`);
  });
  it('cuts a non-strict case and stubs the no-run thunks only in a strict copy, and reports the case either way', () => {
    const suite = `export const cases = {
  kept: {title: 'Kept', validate: () => 1, deserializeValidate: () => 2},
  loose: {
    title: 'Loose',
    scriptc: {skip: 'non-strict', reason: 'marker-scriptc-any-or-unknown', version: '0.5.1'},
    validate: () => 3,
  },
};
`;
    const strict = rewriteSuiteSource('suites/validation/Atomic.ts', suite, specifierFor, undefined, undefined, undefined, true);
    expect(strict.output).toBe(`export const cases = {
  kept: {title: 'Kept', validate: () => 1, deserializeValidate: () => { throw new Error('not built under --strict'); }},
};
`);
    expect(strict.nonStrict).toEqual(['Loose — ']);
    expect(strict.reasons.get('Loose — ')).toBe('marker-scriptc-any-or-unknown');

    const plain = rewriteSuiteSource('suites/validation/Atomic.ts', suite, specifierFor);
    expect(plain.output).toBe(suite);
    expect(plain.nonStrict).toEqual(['Loose — ']);
  });

  it('rejects a non-strict flag with forms', () => {
    const withForms = `const c = {a: {title: 'A', scriptc: {skip: 'non-strict', forms: ['validate/static']}}};`;
    expect(() => rewriteSuiteSource('s.ts', withForms, specifierFor)).toThrow('non-strict covers the whole case');
  });

  it('leaves the mutate forms of a serialization suite to the plain pass', () => {
    const suite = `export const cases = {a: {title: 'A', encoder: () => 1, mutateEncoder: () => 2, mutateDecoder: () => 3}};
`;
    const strict = rewriteSuiteSource(
      'suites/serialization/Atomic.ts',
      suite,
      specifierFor,
      undefined,
      undefined,
      undefined,
      true
    );
    expect(strict.output)
      .toBe(`export const cases = {a: {title: 'A', encoder: () => 1, mutateEncoder: () => { throw new Error('not built under --strict'); }, mutateDecoder: () => { throw new Error('not built under --strict'); }}};
`);
    expect(rewriteSuiteSource('suites/serialization/Atomic.ts', suite, specifierFor).output).toBe(suite);
    const testFile = rewriteSuiteSource('suites/serialization/Atomic.test.ts', '', specifierFor);
    expect(testFile.nonStrict).toEqual(['mutate - mutate - ', 'mutate - clone - ', 'clone - mutate - ']);
    expect(testFile.reasons.get('mutate - clone - ')).toBe('marker-scriptc-mutate-strategy');
  });

  it('cuts a standalone non-strict test only in a strict copy', () => {
    const standalone = `import {it} from 'vitest';
it('typed', () => {});
it('email', () => {});
`;
    const listed = [{reason: 'tuple-branded-string-members', titles: ['email']}];
    const strict = rewriteSuiteSource(
      'parse/Atomic.test.ts',
      standalone,
      specifierFor,
      undefined,
      undefined,
      undefined,
      true,
      listed
    );
    expect(strict.output).not.toContain("it('email'");
    expect(strict.output).toContain("it('typed'");
    expect(strict.nonStrict).toEqual(['=email']);
    expect(strict.reasons.get('=email')).toBe('tuple-branded-string-members');
    const plain = rewriteSuiteSource(
      'parse/Atomic.test.ts',
      standalone,
      specifierFor,
      undefined,
      undefined,
      undefined,
      false,
      listed
    );
    expect(plain.output).toContain("it('email'");
    expect(plain.nonStrict).toEqual(['=email']);
  });

  it('gives validators unknown input on the plain pass of an untypedPlain suite', () => {
    const typed = [
      'export type ValidationInput<T> = T;',
      'createValidateFn<bigint>(undefined, {typedInput: true});',
      "createValidateFn<number>(undefined, {typedInput: true, numberMode: 'typeof'});",
    ].join('\n');
    expect(untypeValidatorInput(typed).split('\n')).toEqual([
      'export type ValidationInput<T> = T | unknown;',
      'createValidateFn<bigint>(undefined, {typedInput: false});',
      "createValidateFn<number>(undefined, {typedInput: false, numberMode: 'typeof'});",
    ]);
  });
});

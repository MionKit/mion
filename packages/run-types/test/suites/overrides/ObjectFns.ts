// Override fixture for removeUnknownKeys and formatTransform, which the other suites do not cover standalone.
// Their distinct signatures do not fit OverrideCase, hence their own registrar (called from overrides.test.ts).

import {it, expect} from 'vitest';
import {createRemoveUnknownKeysFn, overrideRemoveUnknownKeys, overrideFormatTransform} from '@mionjs/run-types';
import {rewriteFn} from '../../util/rewriteFn.ts';

type CesTarget = {readonly __brand: 'cesOverride'; a: number};
// Each override returns a valid value with a marker `a`: a native build checks the types at a static call.
overrideRemoveUnknownKeys<CesTarget>((value) => ({...value, a: 99}));

type FmtTarget = {readonly __brand: 'fmtOverride'; a: number};
overrideFormatTransform<FmtTarget>((value) => ({...value, a: 42}));

/** Registers the two object-family it()s (call inside a describe). */
export function registerObjectFnsCase(): void {
  it('ObjectFns — removeUnknownKeys', () => {
    expect(createRemoveUnknownKeysFn<CesTarget>()({__brand: 'cesOverride', a: 1}).a).toBe(99);
  });

  it('ObjectFns — removeUnknownKeys override applies under both sharedValues modes', () => {
    const value: CesTarget = {__brand: 'cesOverride', a: 1};
    expect(createRemoveUnknownKeysFn<CesTarget>(undefined, {sharedValues: 'share'})(value).a).toBe(99);
    expect(createRemoveUnknownKeysFn<CesTarget>(undefined, {sharedValues: 'refuse'})(value).a).toBe(99);
    expect(createRemoveUnknownKeysFn(value, {sharedValues: 'share'})(value).a).toBe(99);
    expect(createRemoveUnknownKeysFn(value, {sharedValues: 'refuse'})(value).a).toBe(99);
  });

  it('ObjectFns — formatTransform', () => {
    expect(rewriteFn<FmtTarget>()({__brand: 'fmtOverride', a: 1}).a).toBe(42);
  });
}

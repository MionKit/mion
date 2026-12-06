// Enforced by `typecheck:test` (vitest erases types); the runtime `it` keeps the file in the suite.
// A plain mock of a non-data root or array item returns undefined, so its declared return must allow it.

import {describe, it, expectTypeOf} from 'vitest';
import type {MockTypeFn} from '@mionjs/run-types/mocking';

describe('MockTypeFn return type', () => {
  it('allows undefined for a RegExp or function root', () => {
    expectTypeOf<ReturnType<MockTypeFn<RegExp>>>().toEqualTypeOf<RegExp | undefined>();
    expectTypeOf<ReturnType<MockTypeFn<() => void>>>().toEqualTypeOf<(() => void) | undefined>();
  });
  it('allows undefined for a RegExp or function array item', () => {
    expectTypeOf<ReturnType<MockTypeFn<RegExp[]>>>().toEqualTypeOf<(RegExp | undefined)[]>();
    expectTypeOf<ReturnType<MockTypeFn<[string, () => void]>>>().toEqualTypeOf<[string, (() => void) | undefined]>();
  });
  it('keeps a data root as is', () => {
    expectTypeOf<ReturnType<MockTypeFn<string[]>>>().toEqualTypeOf<string[]>();
    expectTypeOf<ReturnType<MockTypeFn<{a: string}>>>().toEqualTypeOf<{a: string}>();
    expectTypeOf<ReturnType<MockTypeFn<string | RegExp>>>().toEqualTypeOf<string | RegExp | undefined>();
  });
});

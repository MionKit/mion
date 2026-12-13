// `dataOnlyDepth` on the factories: the `D` type argument sets how deep the returned `DataOnly<T, D>` strips non-data,
// and the option must agree with it. The `Expect` aliases run in `typecheck:test`; the `it` keeps the file in the suite.

import {describe, it, expect} from 'vitest';
import {
  createValidateFn,
  createParseFn,
  createJsonParseFn,
  createJsonDecoderFn,
  createRestoreFromJsonFn,
  createStandardSchema,
  type DataOnly,
} from '@mionjs/run-types';

type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
type Expect<T extends true> = T;

type Twelve = {l1: {l2: {l3: {l4: {l5: {l6: {l7: {l8: {l9: {l10: {l11: {f: () => void; n: number}}}}}}}}}}}};
type Bottom<T> = T extends {l1: {l2: {l3: {l4: {l5: {l6: {l7: {l8: {l9: {l10: {l11: infer B}}}}}}}}}}} ? B : never;

type Guarded<F> = F extends ((value: unknown) => value is infer V) ? V : never;

// The default 12 keeps a member 12 levels down; asking for 14 strips it, on every DataOnly-returning factory.
type _validateDefault = Expect<Equal<Bottom<Guarded<ReturnType<typeof createValidateFn<Twelve>>>>, {f: () => void; n: number}>>;
type _validate14 = Expect<Equal<Bottom<Guarded<ReturnType<typeof createValidateFn<Twelve, 14>>>>, {n: number}>>;
type _parse14 = Expect<Equal<Bottom<ReturnType<ReturnType<typeof createParseFn<Twelve, 14>>>>, {n: number}>>;
type _jsonParse14 = Expect<Equal<Bottom<ReturnType<ReturnType<typeof createJsonParseFn<Twelve, 14>>>>, {n: number}>>;
type _decoder14 = Expect<Equal<Bottom<ReturnType<ReturnType<typeof createJsonDecoderFn<Twelve, 14>>>>, {n: number}>>;
type _restore14 = Expect<Equal<Bottom<ReturnType<ReturnType<typeof createRestoreFromJsonFn<Twelve, 14>>>>, {n: number}>>;
type _schema14 = Expect<
  Equal<Bottom<NonNullable<ReturnType<typeof createStandardSchema<Twelve, 14>>['~standard']['types']>['output']>, {n: number}>
>;

interface User {
  name: string;
}

describe('dataOnlyDepth option', () => {
  it('binds the return type to the depth the call names', () => {
    // Value-first infers D from the option.
    const fromValue = createValidateFn({name: 'a'} as User, {dataOnlyDepth: 14});
    type _fromValue = Expect<Equal<typeof fromValue, (value: unknown) => value is DataOnly<User, 14>>>;
    const both = createValidateFn<User, 14>(undefined, {dataOnlyDepth: 14});
    const typeOnly = createValidateFn<User, 14>();
    // An explicit `T` leaves D at 12, so an option that disagrees is a type error.
    // @ts-expect-error 14 is not assignable to 12
    const mismatch = createValidateFn<User>(undefined, {dataOnlyDepth: 14});
    expect([fromValue, both, typeOnly, mismatch].every((fn) => fn({name: 'a'}))).toBe(true);
  });
});

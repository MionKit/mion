// Explicit FE coverage for the DataOnly union-member drop contract: a union
// member that DataOnly strips (symbol / function / Promise / non-serializable /
// never) is DROPPED, so the union validates and serializes as its data members
// (was: whole-union alwaysThrow). An all-stripped union (DataOnly = never) and
// other collapse-to-never/empty positions still throw. Drives the full
// vite-plugin pipeline, complementing the Go emitter tests in
// pkg/cachegen/typefunctions/union_dataonly_test.go.
//
// The collapse cases below also guard against a fixed facts-cache poisoning bug
// (isJsonCompatible on an unresolved Map/Set inner ref) that corrupted unrelated
// merged-prop unions in the same scan — see json_compat.go's isJsonCompatible.

import {describe, test, expect} from 'vitest';
import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';

// A NAMED all-stripped union — externalized as its own cache entry (the name
// rule), so it is reached through the walker's dispatch gate rather than being
// inlined into its parent. Both members DataOnly-strip (non-serializable
// natives), so the union projects to `never`. See the gate-elision regression
// test at the bottom of the collapse suite.
type NativeUnion = ArrayBuffer | SharedArrayBuffer;
interface HasNativeUnion {
  x: NativeUnion;
  y: number;
}

// No member declares `f0` as data: a RegExp tuple in one, a typed array in the other.
type NonDataF0 = {kind: 't0'; f0: [null, number, RegExp, void]; f1?: any} | {kind: 't1'; f0: Uint8Array};

// The dropped function arm shares `f0` with a surviving `f0?: string`.
type Reduced = {kind: 't0'; f1: string} | {kind: 't1'; f0?: string} | {kind: 't2'; f0: () => number};

describe('DataOnly union-member drop', () => {
  test('Date | symbol — symbol arm dropped, validates as Date', () => {
    const isit = createValidateFn<Date | symbol>();
    expect(isit(new Date())).toBe(true);
    expect(isit(Symbol('x'))).toBe(false);
    expect(isit(123)).toBe(false);
  });

  test('Date | symbol — JSON round-trips the surviving Date', () => {
    const d = new Date('2020-01-01T00:00:00.000Z');
    expect(createJsonDecoderFn<Date | symbol>()(createJsonEncoderFn<Date | symbol>()(d) as string)).toEqual(d);
  });

  test('string | bigint | symbol — drops symbol, keeps string | bigint', () => {
    const isit = createValidateFn<string | bigint | symbol>();
    expect(isit('hello')).toBe(true);
    expect(isit(5n)).toBe(true);
    expect(isit(Symbol('x'))).toBe(false);
    const enc = createJsonEncoderFn<string | bigint | symbol>();
    const dec = createJsonDecoderFn<string | bigint | symbol>();
    expect(dec(enc('hello') as string)).toEqual('hello');
    expect(dec(enc(5n) as string)).toEqual(5n);
  });

  test('getValidationErrors reports the surviving-union shape, not a throw', () => {
    const errs = createGetValidationErrorsFn<Date | symbol>();
    expect(errs(new Date())).toEqual([]);
    expect(errs(Symbol('x')).length).toBeGreaterThan(0);
  });

  test('(Date | symbol)[] — element union drops symbol, round-trips Date[]', () => {
    const arr = [new Date('2020-01-01T00:00:00.000Z'), new Date('2021-06-15T12:00:00.000Z')];
    const enc = createJsonEncoderFn<(Date | symbol)[]>();
    const dec = createJsonDecoderFn<(Date | symbol)[]>();
    expect(dec(enc(arr) as string)).toEqual(arr);
  });

  test('json twin drops the member symmetrically', () => {
    const enc = createJsonEncoderFn<Reduced>();
    const dec = createJsonDecoderFn<Reduced>();
    const back = dec(enc({kind: 't2', f0: () => 1})!);
    expect(back).toEqual({kind: 't2'});
  });
});

describe('DataOnly collapse-to-never / empty still throws', () => {
  test('all members of a union stripped (DataOnly = never)', () => {
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<symbol | (() => void)>()).toThrow(/validate-all-members-skipped-root/);
    // @mion-downgrade-error json-prepare-clone-all-members-skipped-root
    expect(() => createJsonEncoderFn<symbol | (() => void)>()).toThrow(/json-prepare-clone-all-members-skipped-root/);
  });

  test('array / tuple / Map / Set whose element collapses to never', () => {
    // @mion-downgrade-error json-prepare-clone-symbol-root
    expect(() => createJsonEncoderFn<symbol[]>()).toThrow();
    // @mion-downgrade-error json-prepare-clone-symbol-root
    expect(() => createJsonEncoderFn<[string, symbol]>()).toThrow();
    // @mion-downgrade-error json-prepare-clone-symbol-root
    expect(() => createJsonEncoderFn<Map<string, symbol>>()).toThrow();
    // @mion-downgrade-error json-prepare-clone-symbol-root
    expect(() => createJsonEncoderFn<Set<symbol>>()).toThrow();
  });

  // Dropped as DataOnly drops any never-valued property; the gate-elision bug once wrote it as `{"x":{},"y":1}`.
  test('all-stripped union at a nested externalized property is dropped, never written as {}', () => {
    const value = {x: new ArrayBuffer(4), y: 1} as HasNativeUnion;
    const encodeMutate = createJsonEncoderFn<HasNativeUnion>(undefined, {strategy: 'mutate'});
    const encodeClone = createJsonEncoderFn<HasNativeUnion>();
    const encodeCompact = createJsonEncoderFn<HasNativeUnion>(undefined, {strategy: 'compact'});
    expect(encodeMutate({...value})).toBe('{"y":1}');
    expect(encodeClone(value)).toBe('{"y":1}');
    expect(encodeCompact(value)).not.toContain('{}');
    expect(createJsonDecoderFn<HasNativeUnion>()(encodeClone(value)!)).toEqual({y: 1});
  });

  test('a union property no member declares as data is left out by the mutate encoder too', () => {
    const encodeMutate = createJsonEncoderFn<NonDataF0>(undefined, {strategy: 'mutate'});
    const encodeClone = createJsonEncoderFn<NonDataF0>();
    const decode = createJsonDecoderFn<NonDataF0>();
    const t0 = (): NonDataF0 => ({kind: 't0', f0: [null, 1, /x/, undefined], f1: 0.1});
    const t1 = (): NonDataF0 => ({kind: 't1', f0: new Uint8Array([1])});
    for (const make of [t0, t1]) {
      const wire = encodeMutate(make())!;
      expect(wire).not.toContain('f0');
      expect(wire).toBe(encodeClone(make()));
    }
    expect(decode(encodeMutate(t0())!)).toEqual({kind: 't0', f1: 0.1});
    expect(decode(encodeMutate(t1())!)).toEqual({kind: 't1'});
  });
});

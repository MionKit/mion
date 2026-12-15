// `assertCloneCase` derives every check from the case data: value equality, input untouched, no shared mutable
// reference, root prototype kept. `passThrough` asserts `clone(x) === x` instead, `factoryThrows` the unknown-keys-object-union throw.

import {expect} from 'vitest';
import type {CloningCase, CloningCaseRun} from '../suites/cloning/types.ts';

/** True for object-typed values the clone contract deliberately passes
 *  through by reference: opaque handles the type system gives no declared
 *  shape for (promises, ArrayBuffers and their views, weak collections).
 *  Copying a resource handle would be wrong, so sharing them is the
 *  documented behavior — the freshness walk must not flag them. **/
function isOpaqueHandle(value: object): boolean {
  return (
    value instanceof Promise ||
    value instanceof ArrayBuffer ||
    ArrayBuffer.isView(value) ||
    value instanceof WeakMap ||
    value instanceof WeakSet
  );
}

/** Collects every MUTABLE object reachable from `value` into `out`.
 *  Functions and opaque handles are excluded (pass-through by contract);
 *  everything else object-typed counts — sharing any of them between input
 *  and clone would leak mutations across. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function collectMutableRefs(value: unknown, out: Set<object>, seen: Set<object>): void { // scriptc-allow SC6107
  if (value === null || typeof value !== 'object') return;
  if (seen.has(value)) return;
  seen.add(value);
  if (isOpaqueHandle(value)) return;
  if (value instanceof RegExp) return; // not data — shared by reference, never a fresh copy
  out.add(value);
  if (value instanceof Date) return;
  if (value instanceof Map) {
    for (const [entryKey, entryValue] of value as Map<unknown, unknown>) {
      collectMutableRefs(entryKey, out, seen);
      collectMutableRefs(entryValue, out, seen);
    }
    return;
  }
  if (value instanceof Set) {
    for (const item of value as Set<unknown>) collectMutableRefs(item, out, seen);
    return;
  }
  if (Array.isArray(value)) {
    for (const item of value as unknown[]) collectMutableRefs(item, out, seen);
    return;
  }
  // Plain objects, class instances, Temporal instances (no enumerable own
  // keys — collected as leaves above and terminated here).
  for (const key of Object.keys(value)) {
    collectMutableRefs((value as Record<string, unknown>)[key], out, seen);
  }
}

/** Asserts the clone graph shares no mutable object with the input graph. **/
export function assertNoSharedMutableRefs(input: unknown, out: unknown): void {
  const inputRefs = new Set<object>();
  collectMutableRefs(input, inputRefs, new Set());
  const cloneRefs = new Set<object>();
  collectMutableRefs(out, cloneRefs, new Set());
  for (const ref of cloneRefs) {
    expect(inputRefs.has(ref), 'clone shares a mutable reference with the input').toBe(false);
  }
}

// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function assertSamePrototype(out: object, input: object): void { // scriptc-allow SC6107
  // Booleans, not `toBeInstanceOf(Date)`: a class handed to the runner's untyped param runs dynamic under scriptc.
  if (input instanceof Date) expect(out instanceof Date).toBe(true);
  else if (input instanceof Map) expect(out instanceof Map).toBe(true);
  else if (input instanceof Set) expect(out instanceof Set).toBe(true);
  else if (input instanceof RegExp) expect(out instanceof RegExp).toBe(true);
  else if (Array.isArray(input)) expect(Array.isArray(out)).toBe(true);
  else expect(Object.getPrototypeOf(out) === Object.getPrototypeOf(input)).toBe(true);
}

/** The universal per-case assertion — see the module doc for the checklist. **/
export function assertCloneCase<T>(c: CloningCase<T>): void {
  if (c.factoryThrows) {
    // A try block, not `expect(fn).toThrow`: a function handed to an untyped param runs dynamic under scriptc.
    let message = 'no error';
    try {
      c.clone();
    } catch (error) {
      message = String(error);
    }
    expect(message).toMatch(/unknown-keys-object-union/);
    return;
  }
  const clone = c.clone();
  const {values, expected} = c.getTestData();
  const {values: twins} = c.getTestData();
  for (let index = 0; index < values.length; index++) {
    const input = values[index];
    const out = clone(input);
    expect(out).toEqual(expected ? expected[index] : twins[index]);
    if (c.passThrough) {
      expect(out).toBe(input);
    } else {
      // Non-mutation: the input still equals its untouched twin.
      expect(input).toEqual(twins[index]);
      assertNoSharedMutableRefs(input, out);
      if (out !== null && typeof out === 'object' && input !== null && typeof input === 'object') {
        assertSamePrototype(out, input);
      }
    }
    c.verifyClone?.(out, input);
  }
}

/** Binds the assert while `T` is known, so the table loop needs no erased case type. **/
// With `T` undefined or void, `verifyClone?` makes the bound closure run dynamic (scriptc bug 28 undefined-optional-callback-adapter).
export function defineCloneCase<T>(c: CloningCase<T>): CloningCaseRun {
  return {
    title: c.title,
    scriptc: c.scriptc,
    run: () => {
      assertCloneCase<T>(c);
    },
  };
}

/** `defineCloneCase` for a case whose typed form hits a scriptc bug, named at the call site: the case runs loose, so
 *  the scriptc build still runs it. **/
// oxfmt-ignore
export function defineLooseCloneCase(c: CloningCase<any>): CloningCaseRun { // scriptc-allow SC6107
  return defineCloneCase<any>(c);
}

/** `defineCloneCase` for a `never` case. scriptc never-forwarded-by-generic: a generic cannot forward a `never`-typed
 *  case to another generic, so this one is not generic. **/
export function defineNeverCloneCase(c: CloningCase<never>): CloningCaseRun {
  return {
    title: c.title,
    scriptc: c.scriptc,
    run: () => {
      assertCloneCase<never>(c);
    },
  };
}

/** Cloning-suite case, shaped like the serialization suite's.
 *  Only primitives and opaque values (functions, handles, `any`) pass through; those cases set `passThrough`. **/

import type {RemoveUnknownKeysFn} from '@mionjs/run-types';
import type {ScriptcSkip} from '../validation/types.ts';

/** A data builder whose literal holds index-signature records annotates its return with this: TS widens such an
 *  array literal to a union that no longer fits the record type. **/
export interface CloneData<T> {
  values: T[];
  expected?: T[];
}

export interface CloningCase<T> {
  title: string;
  description?: string;
  scriptc?: ScriptcSkip;

  /** User-facing notes on non-obvious clone behavior — the cloning
   *  counterpart of `validateNotes` / `serializeNotes`: pass-through
   *  categories, union dispatch, prototype preservation, … **/
  cloneNotes?: string | string[];

  /** Inline `() => createRemoveUnknownKeysFn<T>()` so the plugin injects the runtype at the call site. **/
  clone: () => RemoveUnknownKeysFn<T>;

  /** Sample inputs. The builder MUST be deterministic — the asserts call it
   *  twice and use the second graph as an untouched twin to prove the input
   *  was not mutated. Reference-compared pass-through values (functions)
   *  must therefore be module-level consts, not rebuilt per call.
   *
   *  `expected` is set only when the clone differs from the input — an input
   *  carrying undeclared keys that the clone drops. Omitted → the clone must
   *  deep-equal the input. **/
  getTestData: () => CloneData<T>;

  /** Primitives and opaque unshaped values pass through: the identity
   *  assertion flips from "shares nothing mutable" to `clone(x) === x`. **/
  passThrough?: boolean;

  /** The factory is an alwaysThrow (object-bearing unions, unknown-keys-object-union); tests assert the throw when calling the thunk. **/
  factoryThrows?: boolean;

  /** Optional extra assertions for behavior the generic checks can't express
   *  from data alone (a prototype method still working, RegExp lastIndex,
   *  …). Runs once per sample after the generic asserts. **/
  verifyClone?: (out: T, input: T) => void;
}

/** A case with its assert bound while `T` is known: a table of them loops under one type, typed end to end. **/
export interface CloningCaseRun {
  title: string;
  scriptc?: ScriptcSkip;
  run: () => void;
}

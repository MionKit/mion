/* ########
 * 2026 ma-jerez
 * Author: Ma-jerez
 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Per-type custom function overrides — `overrideX<T>(pureFn)` registers a custom PURE function for
// one specific T, so every `createX<T>()` call site for that T returns it instead of the Go-emitted
// structural body. This is the WRITE side of the same `(family, typeId)` routing `createX` reads:
// same `InjectTypeFnArgs<T, fnKey>` marker, same family. The pure-fn body is hashed (a "cfn") and
// folded into T's type id, so the override propagates to every containing type and no
// `<fnHash>_<typeId>` key is ever reused with a different body. The `fn` MUST type-check against the
// family's compiled signature for T, the SAME signature the emitter uses internally (e.g. the
// validation-errors override receives `(value, path, errors)`).

import {isEntryTuple, initFromTuple} from './runtypes/entryTuple.ts';
import type {InjectTypeFnArgs, PureFunction} from './markers.ts';
import type {DataOnly} from './runtypes/dataOnly.ts';
import type {
  ValidateFn,
  GetValidationErrorsFn,
  RemoveUnknownKeysFn,
  JsonEncoderFn,
  JsonDecoderFn,
  ParseFn,
} from './createRTFunctions.ts';

/** Shared runtime body for every overrideX twin. The override is a compile-time declaration: the
 *  plugin injects the cfn-redirect entry tuple at the trailing slot, so registering it (and its cfn
 *  module via the dep closure) is all the runtime does, and `pureFn` is ignored — its body now lives
 *  only in the emitted `cfn::<hash>` module. Without the plugin nothing is injected and the override
 *  cannot take effect, but the matching `createX` still resolves its structural body, so this warns
 *  rather than throws. */
function overrideImpl(_pureFn: unknown, id?: unknown): void {
  if (isEntryTuple(id)) {
    initFromTuple(id);
    return;
  }
  if (typeof console !== 'undefined') {
    console.warn(
      '[mion] overrideX(): no entry injected. The @mionjs/devtools plugin ' +
        'must be active for per-type overrides to take effect.'
    );
  }
}

// The cast restores <T> and the `PureFunction` / `InjectTypeFnArgs` brands the Go scanner reads at call sites.
// Only public operations get a twin: the JSON primitives (pj / pjs / rj / rjs / cj / cjr) are not overridable.

export const overrideValidate = overrideImpl as unknown as <T>(
  fn: PureFunction<ValidateFn<T>>,
  id?: InjectTypeFnArgs<T, 'validate'>
) => void;

export const overrideGetValidationErrors = overrideImpl as unknown as <T>(
  fn: PureFunction<GetValidationErrorsFn>,
  id?: InjectTypeFnArgs<T, 'validationErrors'>
) => void;

export const overrideRemoveUnknownKeys = overrideImpl as unknown as <T>(
  fn: PureFunction<RemoveUnknownKeysFn<T>>,
  id?: InjectTypeFnArgs<T, 'removeUnknownKeys'>
) => void;

/** A format's brand is gone at runtime, so the function takes and returns the plain value. **/
type Unbranded<T> = T extends string
  ? string
  : T extends number
    ? number
    : T extends bigint
      ? bigint
      : T extends boolean
        ? boolean
        : T extends Date
          ? Date
          : T extends ReadonlyMap<infer K, infer V>
            ? T extends Map<any, any>
              ? Map<Unbranded<K>, Unbranded<V>>
              : ReadonlyMap<Unbranded<K>, Unbranded<V>>
            : T extends ReadonlySet<infer E>
              ? T extends Set<any>
                ? Set<Unbranded<E>>
                : ReadonlySet<Unbranded<E>>
              : T extends UnmappedObject
                ? T
                : T extends readonly (infer E)[]
                  ? {[K in keyof T]: 0} extends readonly unknown[] // no list for a branded one
                    ? {[K in keyof T]: Unbranded<T[K]>}
                    : Unbranded<E>[]
                  : T extends object
                    ? {[K in keyof T]: Unbranded<T[K]>}
                    : T;

/** A function, or a native object: `Temporal` values and typed arrays name themselves. **/
type UnmappedObject = ((...args: never) => unknown) | URL | RegExp | {readonly [Symbol.toStringTag]: string};

/** Replaces the rewrite of `T` in parse, in mocks and in the value a client sends. In parse, the fields of an
 *  object are rewritten before it runs. **/
export const overrideFormatTransform = overrideImpl as unknown as <T>(
  fn: PureFunction<(value: Unbranded<T>) => Unbranded<T>>,
  id?: InjectTypeFnArgs<T, 'formatTransform'>
) => void;

export const overrideJsonEncoder = overrideImpl as unknown as <T>(
  fn: PureFunction<JsonEncoderFn<T>>,
  id?: InjectTypeFnArgs<T, 'jsonEncoder'>
) => void;

export const overrideJsonDecoder = overrideImpl as unknown as <T>(
  fn: PureFunction<JsonDecoderFn<DataOnly<T>>>,
  id?: InjectTypeFnArgs<T, 'jsonDecoder'>
) => void;

export const overrideParse = overrideImpl as unknown as <T>(
  fn: PureFunction<ParseFn<T>>,
  id?: InjectTypeFnArgs<T, 'parseClone'>
) => void;

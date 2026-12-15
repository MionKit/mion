/* ########
 * 2024 ma-jerez
 * Author: Ma-jerez

 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */
// ⚠️ `rtUtils` is the runtime SERVICE object handed to every emitted factory (`utl`): caches, registries, the
// class-serializer lookup, the circular-reference guard. It is NOT a bag of helpers — a pure function (one that
// only looks at its arguments) belongs inline in the generated code, or under `pure-fns/` reached through
// `getPureFn`. Anything added here bloats the surface every generated module closes over.
import type {
  AnyFn,
  CompiledTypeFn,
  TypesFunctionsCache,
  PureFunctionsCache,
  CompiledPureFunction,
  PureFunction,
  RunType,
  InitializedTypeFn,
  Mutable,
} from './types.ts';
import {
  getClassSerializer as getClassSerializerImpl,
  deserializeClass as deserializeClassImpl,
  classSerializerEpoch as classSerializerEpochImpl,
} from './classSerializerRegistry.ts';
import {CircularReferenceError} from './circular.ts';
import {atPath, invalidShape, isParseValidationError, kindOf, parseError} from './parseError.ts';
import type {JsonKind} from './types.ts';
import type {CircularPath} from './circular.ts';
import type {ClassSerializerEntry} from './classSerializerRegistry.ts';
import type {DataOnly} from './dataOnly.ts';
import type {CompTimeArgs} from '../markers.ts';
import type {PureFnId} from './pureFn.ts';

/** Shape of rtUtils. Must be defined as a type — `typeof rtUtils` breaks reflection. */
export type RTUtils = typeof rtUtils;

/** Runtime guard for the RUN-TYPE overload shared by every `createXxx` factory: the run-type a builder returns
 *  carries both a string `id` and a `kind`. Plain reflected values (the value/static form) don't carry `kind`,
 *  so they fall through to the plugin-injected id. **/
export function isRunTypeValue(val: unknown): val is RunType {
  return runTypeIdOf(val) !== undefined;
}

/** The id of a run-type value, `undefined` for any other value. **/
// oxfmt-ignore
export function runTypeIdOf(val: unknown): string | undefined { // scriptc-allow SC6107
  if (typeof val !== 'object' || val === null) return undefined;
  // A builder's stand-in carries an empty id. Read as a record: a scriptc build checks a `RunType` cast.
  const id = (val as Record<string, unknown>).id;
  return typeof id === 'string' && id !== '' && 'kind' in val ? id : undefined;
}

// Removal leaves an `undefined` slot (a delete would turn the object into a slow dictionary).
const rtFnsCache: Record<string, CompiledTypeFn | undefined> = {};
const pureFnsCache: PureFunctionsCache = {};
const runTypesCache: Record<string, RunType | undefined> = {};

// Memo for findRTForType, negative results included (`null` = scanned, no entry). Cleared whenever rtFnsCache
// mutates, so a hit is always as fresh as a scan. Without it the O(cache) scan runs per format-annotated MOCK
// NODE (~10^5 for one generated value), which turned a 35ms fuzz-soak iteration into 300+ seconds.
const findRTForTypeMemo = new Map<string, CompiledTypeFn | null>();

// oxfmt-ignore
const rtUtils = { // scriptc-allow SC6107
  addToRTCache(comp: CompiledTypeFn) {
    rtFnsCache[comp.rtFnHash] = comp;
    findRTForTypeMemo.clear();
  },
  removeFromRTCache(comp: CompiledTypeFn) {
    if (!rtFnsCache[comp.rtFnHash]) return;
    rtFnsCache[comp.rtFnHash] = undefined;
    findRTForTypeMemo.clear();
  },
  // Fn types the entry for typed callers (emitMode ts factories); the cache itself is untyped.
  getRT<Fn extends AnyFn = AnyFn>(rtFnHash: string): InitializedTypeFn<Fn> | undefined {
    const entry = rtFnsCache[rtFnHash];
    if (!entry) return undefined;
    return materializeRTFn(entry) as InitializedTypeFn<Fn>;
  },
  // Find a family's compiled entry for a TYPE id without knowing the family's opaque fnHash prefix (cache keys
  // are `<fnHash>_<typeId>`, and the hash folds the binary version, so the runtime can never hardcode it). Cold
  // path (mock generation), but called once per format-annotated node of a generated value, so the repeats must
  // be O(1) — hence the memo.
  findRTForType(familyTag: string, typeId: string): InitializedTypeFn | undefined {
    const memoKey = familyTag + '\u0000' + typeId;
    const hit = findRTForTypeMemo.get(memoKey);
    if (hit !== undefined) {
      if (hit === null) return undefined;
      return materializeRTFn(hit);
    }
    const suffix = '_' + typeId;
    for (const key of Object.keys(rtFnsCache)) {
      if (!key.endsWith(suffix)) continue;
      const entry = rtFnsCache[key];
      if (!entry || entry.familyTag !== familyTag) continue;
      const initialized = materializeRTFn(entry);
      findRTForTypeMemo.set(memoKey, initialized); // scriptc-allow SC6001
      return initialized;
    }
    findRTForTypeMemo.set(memoKey, null);
    return undefined;
  },
  getRTFn(rtFnHash: string): (...args: any[]) => any {
    const entry = rtFnsCache[rtFnHash];
    if (!entry) throw new Error(`RT function not found for rtFnHash ${rtFnHash}`);
    return materializeRTFn(entry).fn;
  },
  hasRTFn(rtFnHash: string) {
    return !!rtFnsCache[rtFnHash];
  },
  addPureFn(id: string, compiledFn: CompiledPureFunction): CompiledPureFunction {
    if (!id) throw new Error('Pure function id must be a non-empty string');
    const key = id;
    // An id is the hash of the body that ships, so one key is one body: a
    // repeat is the same function arriving twice, never a different version.
    const existing = pureFnsCache[key];
    if (existing) return existing;
    pureFnsCache[key] = compiledFn;
    return compiledFn;
  },
  // CompTimeArgs ensures dependencies are tracked inside pure functions
  usePureFn(key: CompTimeArgs<PureFnId>): PureFunction {
    const compiled = pureFnsCache[key];
    if (!compiled) throw new Error(`Pure function not found for key "${key}"`);
    initPureFunction(compiled);
    return compiled.fn;
  },
  // CompTimeArgs ensures dependencies are tracked inside pure functions
  getPureFn<Fn extends PureFunction = PureFunction>(key: CompTimeArgs<PureFnId>): Fn | undefined {
    const compiled = pureFnsCache[key];
    if (!compiled) return;
    initPureFunction(compiled);
    return compiled.fn as Fn | undefined;
  },
  // CompTimeArgs ensures dependencies are tracked inside pure functions
  getCompiledPureFn(key: CompTimeArgs<PureFnId>): CompiledPureFunction | undefined {
    return pureFnsCache[key];
  },
  // CompTimeArgs ensures dependencies are tracked inside pure functions
  hasPureFn(key: CompTimeArgs<PureFnId>): boolean {
    return !!pureFnsCache[key];
  },
  // Runtime-key lookup — the UNTRACKED companion to usePureFn/getPureFn/hasPureFn. The plain `string` param (NOT
  // `CompTimeArgs<string>`) keeps the scanner from demand-checking it, which is the door for a framework
  // dispatching on a pure-fn id received over the WIRE. It drives no purefn-not-registered check
  // and no pure-fn dependency edges; use the CompTimeArgs forms when you want that tracking.
  getPureFnByKey(key: string): PureFunction | undefined {
    const compiled = pureFnsCache[key];
    if (!compiled) return;
    initPureFunction(compiled);
    return compiled.fn;
  },
  // Untracked existence check keyed by a runtime string (see getPureFnByKey).
  hasPureFnByKey(key: string): boolean {
    return !!pureFnsCache[key];
  },
  // Untracked record lookup keyed by a runtime string (see getPureFnByKey). The registration path uses this one:
  // it is handed an id it was called with, so there is no reference for the build to track.
  getCompiledPureFnByKey(key: string): CompiledPureFunction | undefined {
    return pureFnsCache[key];
  },
  addRunType(id: string, runType: RunType): RunType {
    if (!id) throw new Error('Run-type id must be a non-empty string');
    runTypesCache[id] = runType;
    return runType;
  },
  removeRunType(id: string) {
    if (!runTypesCache[id]) return;
    runTypesCache[id] = undefined;
  },
  getRunType(id: string): RunType | undefined {
    return runTypesCache[id];
  },
  useRunType(id: string): RunType {
    const rt = runTypesCache[id];
    if (!rt) throw new Error(`Run-type not found for id "${id}"`);
    return rt;
  },
  hasRunType(id: string): boolean {
    return !!runTypesCache[id];
  },
  // "Does the build know this type at all?" — the degrade-vs-throw signal for a compiled-fn key miss
  // (resolveEntryTupleFn): a known type degrades to the family identity, a wholly unknown id throws. The runtype
  // graph is demand-driven (reflection sites only), so ANY registered fn entry for the id counts as knowledge
  // too; otherwise a createX-only type would flip from degrade to throw depending on whether some unrelated file
  // happens to reflect it. Miss paths only, so the linear key scan needs no memo.
  knowsType(typeId: string): boolean {
    if (runTypesCache[typeId]) return true;
    const suffix = '_' + typeId;
    for (const key of Object.keys(rtFnsCache)) {
      if (key.endsWith(suffix) && rtFnsCache[key]) return true;
    }
    return false;
  },
  alwaysThrowFactory(message: string): () => never {
    return () => {
      throw new Error(message);
    };
  },
  // Constructs the CircularReferenceError an armed encoder body throws when its inline guard (findCycle) detects
  // a cycle. Kept on rtUtils so the body — rebuilt via `new Function('utl', code)` — can reach the class.
  circularError(path: CircularPath): CircularReferenceError {
    return new CircularReferenceError(path);
  },
  invalid(expected?: string, path?: string, got?: string): Error {
    return parseError(expected, path, got);
  },
  invalidShape(err: unknown): Error {
    return invalidShape(err);
  },
  atPath(err: unknown, parentPath: string | undefined): unknown {
    return atPath(err, parentPath);
  },
  kindOf(v: unknown): JsonKind {
    return kindOf(v);
  },
  isInvalid(err: unknown): err is Error {
    return isParseValidationError(err);
  },
  // Custom user-class (de)serializer lookup, called by emitted bodies with the class node's `rt.ID` plus its
  // build-time class name: exact instantiation ids match first, then the class-name fallback lane (one
  // registration covers every generic instantiation, since generics are erased at runtime). Without an entry the
  // factory uses its structural fallback. See classSerializerRegistry.ts.
  getClassSerializer(typeId: string, className?: string): ClassSerializerEntry | undefined {
    return getClassSerializerImpl(typeId, className);
  },
  // Registry epoch — emitted bodies cache their getClassSerializer(<id>) result in the closure and re-look-up
  // only when this moves, so the steady-state hot path is one int compare, not a Map lookup.
  csEpoch(): number {
    return classSerializerEpochImpl();
  },
  // Reconstruct a live instance from decoded data: prefers the registered `deserialize`, else auto-instantiates
  // a zero-arg class and sets its declared properties (surfacing data-class-constructor-failed when the bare `new cls()` throws).
  deserializeClass<T>(entry: ClassSerializerEntry<T>, data: DataOnly<T>, keys: readonly string[]): T {
    return deserializeClassImpl(entry, data, keys);
  },
};

export function getRTUtils(): RTUtils {
  return rtUtils;
}

/** Returns the RT and pure-function caches. DO NOT MODIFY — the returned
 *  objects are the originals used by RT functions. */
export function getRTFnCaches() {
  return {
    rtFnsCache: rtFnsCache as Readonly<TypesFunctionsCache>, // scriptc-allow SC6001
    pureFnsCache: pureFnsCache as Readonly<PureFunctionsCache>,
  };
}

/** Lazily materialize a pure function's `.fn` (symmetric with materializeRTFn). In `functions`/`both` mode
 *  `createPureFn` is the embedded closure; in `code` mode (default) it is absent, so it is rebuilt from `code` +
 *  `paramNames` and cached on the entry so the reconstruction runs once. **/
function initPureFunction(compiled: CompiledPureFunction): asserts compiled is CompiledPureFunction & {fn: PureFunction} {
  if (compiled.fn) return;
  let factory = compiled.createPureFn;
  if (!factory) {
    factory = buildOrNameEntry(
      () => buildPureFnFactoryFromCode(compiled.paramNames, compiled.code ?? ''),
      `pure fn "${compiled.id}"`
    );
    (compiled as Mutable<CompiledPureFunction>).createPureFn = factory;
  }
  compiled.fn = runFactory(factory) as PureFunction;
}

// Calls through `unknown`: scriptc reads `(...args: any[]) => any` as taking no arguments and fails at run time.
function runFactory(factory: unknown): unknown {
  return (factory as (utl: RTUtils) => unknown)(rtUtils);
}

/** Rebuilds a pure-fn factory from its serialized `code` body. Forces strict mode so the result matches the
 *  always-strict ESM literal shipped in `functions`/`both` mode. Contrast `buildFactoryFromCode` (type fns): a
 *  pure fn's params are its recorded `paramNames`, not a fixed `utl`. **/
// oxfmt-ignore
export function buildPureFnFactoryFromCode(paramNames: string[], code: string): (rtUtils: RTUtils) => PureFunction { // scriptc-allow SC6107
  // oxlint-disable-next-line typescript/no-implied-eval
  const factory: unknown = new Function(...paramNames, `'use strict'; ${code}`);
  return factory as (rtUtils: RTUtils) => PureFunction;
}

/** Names the code-only entry in the error when the host forbids `new Function` (an EvalError). **/
// oxfmt-ignore
function buildOrNameEntry<F>(build: () => F, label: string): F { // scriptc-allow SC6107
  try {
    return build();
  } catch (error) {
    if (!(error instanceof EvalError)) throw error;
    throw new Error(
      `${error.message}: ${label} has no live function, only a code string. ` +
        `Generated modules built with emitMode 'code' (your app's or a dependency's) ship it that way: search the bundle for that id.`,
      {cause: error}
    );
  }
}

/** Builds a fresh factory closure from a serialized code body. Forces strict mode. **/
// oxfmt-ignore
export function buildFactoryFromCode(code: string): (utl: RTUtils) => (...args: any[]) => any { // scriptc-allow SC6107
  // oxlint-disable-next-line typescript/no-implied-eval
  const factory: unknown = new Function('utl', `'use strict'; ${code}`);
  return factory as (utl: RTUtils) => (...args: any[]) => any;
}

/** Returns the entry's factory body `code`. Present verbatim in `code`/`both` modes; in `functions` mode it is
 *  derived from `createRTFn.toString()` — the factory prints as `function g_<hash>(utl){<body>}`, so the body is
 *  the slice between the first `{` and the last `}`. Memoized onto the entry so the derivation runs once. **/
// oxfmt-ignore
export function entryCode(entry: CompiledTypeFn): string { // scriptc-allow SC6107
  if (entry.code !== undefined) return entry.code;
  if (entry.createRTFn) {
    // Function.prototype.toString.call, not the method: scriptc compiles only this form.
    const src = Function.prototype.toString.call(entry.createRTFn);
    const open = src.indexOf('{');
    const close = src.lastIndexOf('}');
    const derived = open >= 0 && close > open ? src.slice(open + 1, close) : '';
    (entry as Mutable<CompiledTypeFn>).code = derived;
    return derived;
  }
  return '';
}

/** Lazily builds `entry.fn` so cross-cache `getRT()` lookups see all registered entries; noops pre-set `entry.fn`. **/
// oxfmt-ignore
function materializeRTFn(entry: CompiledTypeFn): InitializedTypeFn { // scriptc-allow SC6107
  if (entry.fn) return entry as InitializedTypeFn; // scriptc-allow SC6001
  if (!entry.createRTFn && !entry.code) return entry as InitializedTypeFn; // scriptc-allow SC6001
  // Cycle guard for A -> getRT('B') -> getRT('A'); a placeholder, not undefined, as a scriptc binary checks the cast.
  // Closures read `A.fn` at call time, so they reach the real fn once A's factory returns.
  // A scriptc binary's typed getRT() hands B a copy of A holding this placeholder, so it forwards (typed-entry-copy).
  // oxfmt-ignore
  const placeholder: AnyFn = (...args: unknown[]) => { // scriptc-allow SC6107
    const fn = entry.fn;
    if (!fn || fn === placeholder)
      throw new Error(`compiled fn "${entry.rtFnHash}" (${entry.typeName}) was called while its factory was still running`);
    return fn(...args); // scriptc-allow SC6107
  };
  entry.fn = placeholder;
  try {
    // entryCode === entry.code here, since createRTFn is absent.
    let createRTFn = entry.createRTFn;
    if (!createRTFn) {
      const label = `compiled fn "${entry.rtFnHash}" (${entry.typeName})`;
      createRTFn = buildOrNameEntry(() => buildFactoryFromCode(entryCode(entry)), label); // scriptc-allow SC6107
      entry.createRTFn = createRTFn;
    }
    entry.fn = runFactory(createRTFn) as AnyFn;
  } catch (err) {
    entry.fn = undefined;
    throw err;
  }
  return entry as InitializedTypeFn; // scriptc-allow SC6001
}

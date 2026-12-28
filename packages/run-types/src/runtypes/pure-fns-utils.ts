/* ########
 * 2026 ma-jerez
 * Author: Ma-jerez
 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */
import {registerPureFnFactory} from './pureFn.ts';
import {
  getUnknownKeysFromArrayId,
  countEnumKeysId,
  hasUnknownKeysFromArrayId,
  canonicalJsonId,
  mockIsNewId,
  uniqueArrayItemsId,
  uniqueSetMembersId,
  uniqueMapEntriesId,
  newRunTypeErrId,
} from './pure-fn-ids.generated.ts';
// TYPE-ONLY, so this file stays runtime dependency-free.
// It has to be the real `RTUtils`: the build records a dep through the `CompTimeArgs` brand on `getPureFn`'s first
// parameter, so a hand-rolled local shape with a plain `string` parameter is silently not tracked.
import type {RTUtils} from './rtUtils.ts';
// The real error types: scriptc copies an array whose element type differs, so `_err` would push into a copy.
import type {RTValidationError, RTValidationErrorPathSegment as Segment, TypeFormatError} from '../createRTFunctions.ts';

// Slim local alias for the RT utils surface.
type StrNumber = string | number;

// Ambient declaration: the package's tsconfig sets `types: []`, so Bun's globals aren't visible.
// `Bun` is the one runtime probe the pure-fn purity checker allows (`process` / `globalThis` / `global` are forbidden).
declare const Bun: unknown;

export const getUnknownKeysFromArray = registerPureFnFactory(function () {
  // Stops one key past `max`, so a huge body stays cheap and the extra key tells the caller more were cut.
  // `keys` is `string[]`, the generated key lists' type: scriptc passes them with no copy.
  // Reads keys a struct type cannot declare, so it stays on scriptc's dynamic tier whatever the parameter type.
  // oxfmt-ignore
  return function _getUnknownKeysFromArray(obj: object, keys: string[], max: number): (string | number)[] { // scriptc-allow SC6107
    const unknownKeys: StrNumber[] = [];
    for (const prop in obj) {
      let found = false;
      for (let j = 0; j < keys.length; j++) {
        if (keys[j] === prop) {
          found = true;
          break;
        }
      }
      if (!found) {
        unknownKeys.push(prop as string);
        if (unknownKeys.length > max) break;
      }
    }
    return unknownKeys;
  };
}, getUnknownKeysFromArrayId);

export const countEnumKeys = registerPureFnFactory(function () {
  // Backs the `checkUnknowns` key-count fast path: after validation an all-required object is clean iff its
  // key count equals the declared prop count.
  // Which counter is fastest inverts by engine: for-in on V8 (~19 vs ~25 ns/op), `Object.keys` on JavaScriptCore (~16 vs ~25).
  // The factory runs ONCE at materialisation inside the target runtime, so the engine test is paid once and the counter stays branch-free.
  // The two are NOT interchangeable: for-in also counts INHERITED enumerable properties, so the JSC arm tests the prototype per call.
  // The "is Object.prototype itself clean" half cannot vary per input, so it is hoisted up here.
  // The `!= null` half is for the same equivalence reason, not safety: for-in over null counts 0 where `Object.getPrototypeOf` throws.
  // Together both branches answer identically for EVERY input, and the per-call guard measured free on JSC.
  // Dynamic tier by design, as _getUnknownKeysFromArray.
  if (typeof Bun !== 'undefined' && Object.keys(Object.prototype).length === 0) {
    const objectProto = Object.prototype;
    // oxfmt-ignore
    return function _countEnumKeys(obj: object): number { // scriptc-allow SC6107
      const proto = obj != null ? Object.getPrototypeOf(obj) : undefined;
      if (proto === objectProto || proto === null) return Object.keys(obj).length;
      let count = 0;
      // eslint-disable-next-line @typescript-eslint/no-unused-vars
      for (const _key in obj) count++;
      return count;
    };
  }
  // oxfmt-ignore
  return function _countEnumKeys(obj: object): number { // scriptc-allow SC6107
    let count = 0;
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    for (const _key in obj) count++;
    return count;
  };
}, countEnumKeysId);

export const hasUnknownKeysFromArray = registerPureFnFactory(function () {
  // Dynamic tier by design, as _getUnknownKeysFromArray.
  // oxfmt-ignore
  return function _hasUnknownKeysFromArray(obj: object, keys: string[]): boolean { // scriptc-allow SC6107
    for (const prop in obj) {
      let found = false;
      for (let j = 0; j < keys.length; j++) {
        if (keys[j] === prop) {
          found = true;
          break;
        }
      }
      if (!found) return true;
    }
    return false;
  };
}, hasUnknownKeysFromArrayId);

// ───────────────── uniqueItems: one predicate per collection ─────────────────
// ONE rule (no two entries equal by JSON value) over THREE walks: the collections disagree on what an entry is
// and on what is already unique by construction.
// A function per family rather than one branching walk: an array-only program never ships the Set or Map arm, and none pays a kind test.
// All three share `canonicalJson`, resolved once per module at factory time, so they can never disagree on "equal by value".

export const canonicalJson = registerPureFnFactory(function () {
  // JSON equality as a string key: numbers by mathematical value (0 and -0 collide), objects by unordered key set, arrays by order.
  // The runtime twin the mock walker uses is `canonicalJson` in mocking/structuralFormat.ts; the two MUST agree or mocks drift from validators.
  // A primitive's key carries its `typeof` prefix, so the string '{}' and the value {} are different entries.
  // A Date, Map or Set keys as its JSON wire form: it has no own keys to compare.
  // A property holding `undefined` or non-data is skipped, as JSON skips it; anywhere else non-data keys by reference.
  // `refs` numbers each non-data value per check, so reference identity fits in the string key.
  // Recursion rides a factory-LOCAL const: a factory body is inlined without its lexical environment, so self-naming reads as an outer capture (purefn-reads-outer-variable).
  // Walks any JSON value, so it stays on scriptc's dynamic tier.
  // Runtime non-data list for unknown / any; typed positions are decided at compile time by reflection.NonDataOf.
  // Other platform classes are not listed: they compare by their own fields, as JSON writes them.
  // oxfmt-ignore
  const isOpaque = (value: object): boolean => // scriptc-allow SC6107
    value instanceof RegExp || value instanceof Promise || value instanceof ArrayBuffer || ArrayBuffer.isView(value) ||
    Object.prototype.toString.call(value) === '[object SharedArrayBuffer]';
  // oxfmt-ignore
  const canonical = (value: unknown, refs: Map<unknown, number>): string => { // scriptc-allow SC6107
    const kind = typeof value;
    if (kind === 'function' || kind === 'symbol' || (kind === 'object' && value !== null && isOpaque(value as object))) {
      if (!refs.has(value)) refs.set(value, refs.size);
      return 'ref:' + refs.get(value);
    }
    if (value === null || kind !== 'object') {
      return kind === 'string' ? JSON.stringify(value) : kind + ':' + String(value);
    }
    if (Array.isArray(value)) {
      const items: string[] = [];
      for (const item of value as unknown[]) items.push(canonical(item, refs));
      return '[' + items.join(',') + ']';
    }
    if (value instanceof Date) return canonical(value.toJSON(), refs);
    if (value instanceof Map || value instanceof Set) return canonical(Array.from(value), refs);
    const record = value as Record<string, unknown>;
    const parts: string[] = [];
    for (const key of Object.keys(record).sort()) {
      const field = record[key];
      if (field === undefined) continue;
      const fieldKey = canonical(field, refs);
      if (!fieldKey.startsWith('ref:')) parts.push(JSON.stringify(key) + ':' + fieldKey);
    }
    return '{' + parts.join(',') + '}';
  };
  // oxfmt-ignore
  return function _canonicalJson(value: unknown, refs: Map<unknown, number>): string { // scriptc-allow SC6107
    return canonical(value, refs);
  };
}, canonicalJsonId);

/** One per check: true the first time a value is seen under `uniqueItems` equality. */
export const mockIsNew = registerPureFnFactory(function (utl: RTUtils) {
  const canonicalJsonFn = utl.getPureFn(canonicalJson) as (value: unknown, refs: Map<unknown, number>) => string;
  // oxfmt-ignore
  return function _mock_is_new(): (value: unknown) => boolean { // scriptc-allow SC6107
    const refs = new Map<unknown, number>();
    const seen = new Set<string>();
    return (value: unknown): boolean => { // scriptc-allow SC6107
      const key = canonicalJsonFn(value, refs);
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    };
  };
}, mockIsNewId);

export const uniqueArrayItems = registerPureFnFactory(function (utl: RTUtils) {
  const canonicalJsonFn = utl.getPureFn(canonicalJson) as (value: unknown, refs: Map<unknown, number>) => string;
  // An array compares its ITEMS, and nothing in it is unique by construction.
  // Primitives key a Set directly, since SameValueZero is exactly the partition the canonical form produces, so they build no strings at all.
  // Function and symbol items land there too, which keys them by reference.
  // The two sets stay SEPARATE so a raw string cannot collide with an object's canonical form.
  // oxfmt-ignore
  return function _uniqueArrayItems(arr: readonly unknown[]): boolean { // scriptc-allow SC6107
    const len = arr.length;
    if (len < 2) return true;
    const primitives = new Set<unknown>();
    let objects: Set<string> | null = null;
    let refs: Map<unknown, number> | null = null;
    for (let i = 0; i < len; i++) {
      const item = arr[i];
      if (item === null || typeof item !== 'object') {
        if (primitives.has(item)) return false;
        primitives.add(item);
        continue;
      }
      if (objects === null) objects = new Set<string>();
      if (refs === null) refs = new Map<unknown, number>();
      const key = canonicalJsonFn(item, refs);
      if (objects.has(key)) return false;
      objects.add(key);
    }
    return true;
  };
}, uniqueArrayItemsId);

export const uniqueSetMembers = registerPureFnFactory(function (utl: RTUtils) {
  const canonicalJsonFn = utl.getPureFn(canonicalJson) as (value: unknown, refs: Map<unknown, number>) => string;
  // A Set's primitive members are already unique by construction (SameValueZero), so only object members are canonicalised.
  // That is why `Set<{id: number}>` needs the keyword at all: it may hold two structurally equal objects.
  // `unknown` members: a typed recursive-union Set throws when passed from untyped code (typed-set-recursive-union-from-untyped).
  // oxfmt-ignore
  return function _uniqueSetMembers(set: ReadonlySet<unknown>): boolean { // scriptc-allow SC6107
    let objects: Set<string> | null = null;
    let refs: Map<unknown, number> | null = null;
    for (const member of set) {
      if (member === null || typeof member !== 'object') continue;
      if (objects === null) objects = new Set<string>();
      if (refs === null) refs = new Map<unknown, number>();
      const key = canonicalJsonFn(member, refs);
      if (objects.has(key)) return false;
      objects.add(key);
    }
    return true;
  };
}, uniqueSetMembersId);

export const uniqueMapEntries = registerPureFnFactory(function (utl: RTUtils) {
  const canonicalJsonFn = utl.getPureFn(canonicalJson) as (value: unknown, refs: Map<unknown, number>) => string;
  // A Map compares its ENTRIES, the `[key, value]` PAIRS that are its wire form.
  // A primitive key is unique by construction, so its whole pair is too and is skipped: `Map<string, BigObject>` canonicalises nothing.
  // An object key may repeat by content, so its pair is canonicalised whole: two content-equal keys with DIFFERENT values pass.
  // oxfmt-ignore
  return function _uniqueMapEntries(map: ReadonlyMap<unknown, unknown>): boolean { // scriptc-allow SC6107
    let objects: Set<string> | null = null;
    let refs: Map<unknown, number> | null = null;
    for (const [key, value] of map) {
      if (key === null || typeof key !== 'object') continue;
      if (objects === null) objects = new Set<string>();
      if (refs === null) refs = new Map<unknown, number>();
      const pairKey = canonicalJsonFn([key, value], refs);
      if (objects.has(pairKey)) return false;
      objects.add(pairKey);
    }
    return true;
  };
}, uniqueMapEntriesId);

export const newRunTypeErr = registerPureFnFactory(function () {
  return function _err(
    pλth: readonly Segment[],
    εrr: RTValidationError[],
    expected: string,
    accessPath?: Segment[],
    format?: TypeFormatError
  ): void {
    // A nameless first error marks a list thrown away later (contains, patternProperties, propertyNames): one is enough.
    const first = εrr.length > 0 ? εrr[0] : undefined;
    if (first !== undefined && first.expected === '') {
      if (εrr.length === 1) εrr.push(first);
      return;
    }
    // Every error copies a path as long as its depth: unstopped, a deep or cyclic value fills the heap before the stack.
    if (pλth.length > 100 && pλth.length * εrr.length > 1000000)
      throw new RangeError('Too many validation errors in a value nested this deep');
    // accessPath is a fresh literal per call site evaluation, so it can be handed over when pλth adds nothing; pλth never can.
    const path = accessPath === undefined ? pλth.slice() : pλth.length === 0 ? accessPath : pλth.concat(accessPath);
    const runTypeErr: RTValidationError = format === undefined ? {expected, path} : {expected, path, format};
    εrr.push(runTypeErr);
  };
}, newRunTypeErrId);

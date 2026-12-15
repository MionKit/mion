// Ported verbatim from the reference
// packages/run-types/src/rtCompilers/equalsHelpers.ts. Used by the
// prepareForJson + restoreFromJsonMutate adapter tests to normalise both sides
// of a round-trip comparison before invoking `expect(...).toEqual(...)`.
//
// Two cases motivate this helper:
//
//   1. Class instances vs plain objects — a class instance round-tripped
//      through JSON.stringify + JSON.parse becomes a plain object whose
//      prototype is `Object.prototype`, not the original class. Vitest's
//      `toEqual` distinguishes the two by prototype, even though their
//      enumerable contents match. This helper walks both sides and
//      rebuilds them as plain objects so the prototype mismatch
//      disappears.
//
//   2. Vitest's stricter array comparison vs Jest's:
//        Jest:   [446] equals [446, undefined, undefined, undefined] // true
//        Vitest: [446] equals [446, undefined, undefined, undefined] // false
//      This helper pads the shorter array with undefined values so both
//      sides have the same length, then recurses into each slot.

// Every function here walks values of any shape: no static form, so each stays dynamic on purpose.

/** Recursively normalize actual + expected for `toEqual`. Returns
 *  new plain-object / plain-array structures so prototype mismatches
 *  between class instances and round-tripped JSON disappear; arrays
 *  are padded to the longer side's length so trailing optional
 *  elements compare cleanly. Symbols are reduced to a tagged
 *  description object so two distinct `Symbol(x)` values compare equal
 *  via toEqual (round-trip through JSON destroys symbol identity by
 *  design — only the description survives).
 *
 *  Function-valued properties are stripped from BOTH sides before
 *  comparison. Functions are intrinsically non-JSON-encodable
 *  (`JSON.stringify(fn) === undefined` at root; functions inside
 *  objects are silently dropped). Comparing against the original
 *  unmutated reference would always fail for sample shapes like
 *  `{name: 'x', cb: () => null}` — the round-trip leaves the function
 *  out, the reference still has it. Stripping it on both sides gives
 *  the honest "did the non-function shape survive?" comparison. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
export function normalizeForComparison(actual: any, expected: any): {actual: any; expected: any} { // scriptc-allow SC6101 SC6107
  // Handle symbols — different Symbol instances with the same description
  // are NOT equal under Vitest's toEqual. Round-tripping a symbol through
  // prepareForJson/JSON.parse/restoreFromJsonMutate produces a brand-new
  // symbol; compare by description instead.
  if (typeof actual === 'symbol' || typeof expected === 'symbol') {
    return {
      actual: typeof actual === 'symbol' ? {__symDesc: actual.description ?? ''} : actual,
      expected: typeof expected === 'symbol' ? {__symDesc: expected.description ?? ''} : expected,
    };
  }
  // Temporal instances have no enumerable own keys (data lives in internal
  // slots / prototype getters), so the object branch below would reduce both
  // sides to `{}` and pass trivially. Compare by canonical string instead,
  // mirroring the symbol-by-description handling above.
  if (isTemporalInstance(actual) || isTemporalInstance(expected)) {
    return {
      actual: isTemporalInstance(actual) ? {__temporal: actual.toString()} : actual,
      expected: isTemporalInstance(expected) ? {__temporal: expected.toString()} : expected,
    };
  }
  // A URL has no enumerable own keys either: compare by href.
  if (actual instanceof URL || expected instanceof URL) {
    return {
      actual: actual instanceof URL ? {__url: actual.href} : actual,
      expected: expected instanceof URL ? {__url: expected.href} : expected,
    };
  }
  // Map / Set instances have zero enumerable own keys (contents live in
  // internal slots), so the object branch below would collapse both sides to
  // `{}` and pass trivially — masking whether the decoder actually restored
  // the right entries / elements. Normalize each to a tagged, deterministic
  // representation: Map → a sorted array of normalized `[key, value]` entries;
  // Set → a sorted array of normalized elements. The container-kind tag
  // (`__map` / `__set`) keeps a Map from ever comparing equal to a Set or to a
  // plain object, and every key/value/element recurses through
  // `normalizeForComparison` so nested Dates, bigints, Temporals, symbols and
  // class instances are normalized too. The sort makes comparison
  // insertion-order-independent (Map/Set equality is by membership, not order).
  if (actual instanceof Map || expected instanceof Map) {
    return {
      actual: actual instanceof Map ? {__map: normalizeMapEntries(actual)} : actual,
      expected: expected instanceof Map ? {__map: normalizeMapEntries(expected)} : expected,
    };
  }
  if (actual instanceof Set || expected instanceof Set) {
    return {
      actual: actual instanceof Set ? {__set: normalizeSetElements(actual)} : actual,
      expected: expected instanceof Set ? {__set: normalizeSetElements(expected)} : expected,
    };
  }
  // Handle arrays — normalize length to match the longer side.
  if (Array.isArray(actual) && Array.isArray(expected)) {
    const maxLength = Math.max(actual.length, expected.length);
    const normalizedActual = normalizeArrayForComparison(actual, maxLength);
    const normalizedExpected = normalizeArrayForComparison(expected, maxLength);
    const resultActual: any[] = [];
    const resultExpected: any[] = [];
    for (let i = 0; i < maxLength; i++) {
      const normalized = normalizeForComparison(normalizedActual[i], normalizedExpected[i]);
      resultActual.push(normalized.actual);
      resultExpected.push(normalized.expected);
    }
    return {actual: resultActual, expected: resultExpected};
  }
  // Handle nested objects. Function-valued keys (from either side) are
  // filtered out — functions can't JSON-serialize and serializer emits
  // already skip them, so the only way to compare honestly is to drop
  // them on the reference side too.
  if (actual && expected && typeof actual === 'object' && typeof expected === 'object') {
    // scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
    // oxfmt-ignore
    const actualKeys = Object.keys(actual).filter((k) => typeof actual[k] !== 'function'); // scriptc-allow SC6101 SC6107
    // oxfmt-ignore
    const expectedKeys = Object.keys(expected).filter((k) => typeof expected[k] !== 'function'); // scriptc-allow SC6101 SC6107
    const allKeys = [...new Set([...actualKeys, ...expectedKeys])];
    const resultActual: any = {};
    const resultExpected: any = {};
    for (const key of allKeys) {
      const normalized = normalizeForComparison(actual[key], expected[key]);
      resultActual[key] = normalized.actual;
      resultExpected[key] = normalized.expected;
    }
    return {actual: resultActual, expected: resultExpected};
  }
  // Primitive values — return as-is.
  return {actual, expected};
}

// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function normalizeArrayForComparison(arr: any[], targetLength: number): any[] { // scriptc-allow SC6101 SC6107
  if (arr.length >= targetLength) return arr;
  const out: any[] = arr.slice();
  while (out.length < targetLength) out.push(undefined);
  return out;
}

// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function compareStableKey(left: unknown, right: unknown): number { // scriptc-allow SC6101 SC6107
  const leftKey = stableKey(left);
  const rightKey = stableKey(right);
  return leftKey < rightKey ? -1 : leftKey > rightKey ? 1 : 0;
}

/** Sorts normalized entries so Map equality ignores insertion order. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function normalizeMapEntries(map: Map<unknown, unknown>): Array<[unknown, unknown]> { // scriptc-allow SC6101 SC6107
  const entries: Array<[unknown, unknown]> = [];
  for (const [key, value] of map.entries()) {
    const normKey = normalizeForComparison(key, key).actual;
    const normValue = normalizeForComparison(value, value).actual;
    entries.push([normKey, normValue]);
  }
  return entries.sort(compareStableKey);
}

/** Sorts normalized elements so Set equality ignores insertion order. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function normalizeSetElements(set: Set<unknown>): unknown[] { // scriptc-allow SC6101 SC6107
  const elements: unknown[] = [];
  for (const element of set.values()) elements.push(normalizeForComparison(element, element).actual);
  return elements.sort(compareStableKey);
}

/** Deterministic string key for sorting normalized Map/Set members. Uses
 *  `JSON.stringify` with sorted object keys so structurally-equal members
 *  produce the same key regardless of property insertion order; bigint and
 *  undefined are made stringify-safe. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function stableKey(value: any): string { // scriptc-allow SC6101 SC6107
  // oxfmt-ignore
  return JSON.stringify(value, (_k, v) => { // scriptc-allow SC6101 SC6107
    if (typeof v === 'bigint') return `__bigint:${v.toString()}`;
    if (v === undefined) return '__undefined';
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      const sorted: any = {};
      for (const key of Object.keys(v).sort()) sorted[key] = v[key];
      return sorted;
    }
    return v;
  });
}

/** The serializer mutates `v` in place; without a fresh copy the comparison side sees the mutated shape.
 *  Functions and Promises pass through uncloned: their round-trip tests are gated by `getRoundTripValid` overrides. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
export function deepCloneForRoundTrip(value: any): any { // scriptc-allow SC6101 SC6107
  if (value === null || value === undefined) return value;
  const t = typeof value;
  if (t === 'symbol' || t === 'function') return value;
  if (t !== 'object') return value;
  // Temporal instances are immutable with no enumerable own keys: the generic clone below would flatten them to `{}`.
  if (isTemporalInstance(value)) return value;
  if (value instanceof Date) return new Date(value.getTime());
  if (value instanceof URL) return new URL(value.href);
  if (value instanceof RegExp) return new RegExp(value.source, value.flags);
  if (value instanceof Promise) return value;
  // Binary natives have no enumerable own keys, so the generic clone below would flatten them to `{}`.
  if (value instanceof ArrayBuffer || value instanceof SharedArrayBuffer) return value.slice(0);
  if (value instanceof DataView) return new DataView(value.buffer.slice(0), value.byteOffset, value.byteLength);
  if (ArrayBuffer.isView(value)) return (value as Uint8Array).slice();
  if (value instanceof Map) {
    const out = new Map();
    for (const [k, v] of value.entries()) out.set(deepCloneForRoundTrip(k), deepCloneForRoundTrip(v));
    return out;
  }
  if (value instanceof Set) {
    const out = new Set();
    for (const v of value.values()) out.add(deepCloneForRoundTrip(v));
    return out;
  }
  if (Array.isArray(value)) return value.map(deepCloneForRoundTrip);
  const out: any = {};
  for (const key of Object.keys(value)) {
    const cloned = deepCloneForRoundTrip(value[key]);
    if (key === '__proto__') {
      Object.defineProperty(out, key, {value: cloned, enumerable: true, writable: true, configurable: true});
    } else {
      out[key] = cloned;
    }
  }
  return out;
}

/** True for a TC39 `Temporal.*` instance. Detected via the well-known
 *  `Symbol.toStringTag` (e.g. 'Temporal.PlainDate') so it covers all eight
 *  types without importing the Temporal lib or enumerating them. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
export function isTemporalInstance(value: any): boolean { // scriptc-allow SC6101 SC6107
  if (value === null || typeof value !== 'object') return false;
  const tag = (value as {[Symbol.toStringTag]?: unknown})[Symbol.toStringTag];
  return typeof tag === 'string' && tag.startsWith('Temporal.');
}

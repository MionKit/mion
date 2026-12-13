// Runtime twins of the structural format checks the Go emitters compile (pkg/cachegen/typefunctions/formats/structural),
// so the mock walker can answer them at generation time. The generated VALIDATORS never import this, their checks are compiled.
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';

// 2020-12 JSON equality: numbers by mathematical value (0 and -0 collide), objects by unordered key set, arrays by order.
// Twin of the `canonicalJson` pure fn (runtypes/pure-fns-utils.ts); the two MUST agree or mocks drift from validators.
// `refs` numbers each non-data value, so non-data keys by reference; a property holding `undefined` or non-data is skipped.
export function canonicalJson(value: unknown, refs: Map<unknown, number>): string {
  if (isNonData(value)) {
    let id = refs.get(value);
    if (id === undefined) {
      id = refs.size;
      refs.set(value, id);
    }
    return 'ref:' + id;
  }
  if (value === null || typeof value !== 'object') {
    return typeof value === 'string' ? JSON.stringify(value) : typeof value + ':' + String(value);
  }
  if (Array.isArray(value)) return '[' + value.map((item) => canonicalJson(item, refs)).join(',') + ']';
  if (value instanceof Date) return canonicalJson(value.toJSON(), refs);
  if (value instanceof Map || value instanceof Set) return canonicalJson(Array.from(value), refs);
  const record = value as Record<string, unknown>;
  const parts: string[] = [];
  for (const key of Object.keys(record).sort()) {
    const field = record[key];
    if (field === undefined || isNonData(field)) continue;
    parts.push(JSON.stringify(key) + ':' + canonicalJson(field, refs));
  }
  return '{' + parts.join(',') + '}';
}

// The runtime side of reflection.NonDataOf (ts-go-runtypes/pkg/reflection/nondata.go), as the pure fn has it.
function isNonData(value: unknown): boolean {
  return (
    typeof value === 'function' ||
    typeof value === 'symbol' ||
    value instanceof RegExp ||
    value instanceof Promise ||
    value instanceof ArrayBuffer ||
    ArrayBuffer.isView(value) ||
    Object.prototype.toString.call(value) === '[object SharedArrayBuffer]'
  );
}

/** A `canonicalJson` keyer for one uniqueness check: the same non-data value gets the same key across its calls. */
export function uniqueKeyer(): (value: unknown) => string {
  const refs = new Map<unknown, number>();
  return (value) => canonicalJson(value, refs);
}

export function hasDuplicateItems(items: readonly unknown[]): boolean {
  const keyOf = uniqueKeyer();
  const seen = new Set<string>();
  for (const item of items) {
    const key = keyOf(item);
    if (seen.has(key)) return true;
    seen.add(key);
  }
  return false;
}

export function isStructuralFormat(annotation: FormatAnnotation | undefined): boolean {
  if (annotation === undefined) return false;
  switch (annotation.name) {
    case 'formattedArray':
    case 'formattedObject':
    case 'formattedSet':
    case 'formattedMap':
      return true;
    default:
      return false;
  }
}

// Sets and Maps are walked in place: an array copy of their members makes scriptc refuse to adopt them into a typed Set.
function countAccepted(count: number, params: Record<string, unknown>): boolean {
  if (typeof params.minItems === 'number' && count < params.minItems) return false;
  if (typeof params.maxItems === 'number' && count > params.maxItems) return false;
  return true;
}

function setHasDuplicates(set: ReadonlySet<unknown>): boolean {
  const keyOf = uniqueKeyer();
  const seen = new Set<string>();
  for (const member of set) {
    const key = keyOf(member);
    if (seen.has(key)) return true;
    seen.add(key);
  }
  return false;
}

// Keys each pair as canonicalJson([key, value]) would, so a Map's `uniqueItems` compares whole pairs.
function mapHasDuplicates(map: ReadonlyMap<unknown, unknown>): boolean {
  const keyOf = uniqueKeyer();
  const seen = new Set<string>();
  for (const [entryKey, entryValue] of map) {
    const key = '[' + keyOf(entryKey) + ',' + keyOf(entryValue) + ']';
    if (seen.has(key)) return true;
    seen.add(key);
  }
  return false;
}

/** True when the annotation is absent or non-structural: those families have their own mock paths.
 *  Rejection sampling keeps candidates this ACCEPTS; the child matcher rejects candidates this accepts on the child. **/
export function structuralFormatAccepts(value: unknown, annotation: FormatAnnotation | undefined): boolean {
  if (!annotation) return true;
  const params = (annotation.params ?? {}) as Record<string, unknown>;
  if (annotation.name === 'formattedArray') {
    return (
      Array.isArray(value) && countAccepted(value.length, params) && !(params.uniqueItems === true && hasDuplicateItems(value))
    );
  }
  if (annotation.name === 'formattedSet') {
    return value instanceof Set && countAccepted(value.size, params) && !(params.uniqueItems === true && setHasDuplicates(value));
  }
  if (annotation.name === 'formattedMap') {
    return value instanceof Map && countAccepted(value.size, params) && !(params.uniqueItems === true && mapHasDuplicates(value));
  }
  if (annotation.name === 'formattedObject') {
    if (typeof value !== 'object' || value === null) return false;
    const keys = Object.keys(value as Record<string, unknown>);
    if (typeof params.minProperties === 'number' && keys.length < params.minProperties) return false;
    if (typeof params.maxProperties === 'number' && keys.length > params.maxProperties) return false;
    const closed = params.closed;
    if (Array.isArray(closed)) {
      const patterns = Array.isArray(params.closedPatterns)
        ? (params.closedPatterns as unknown[]).filter((entry): entry is string => typeof entry === 'string')
        : [];
      const allowed = (key: string) =>
        (closed as unknown[]).includes(key) || patterns.some((source) => new RegExp(source).test(key));
      if (!keys.every(allowed)) return false;
    }
    return true;
  }
  return true;
}

// Runtime twins of the structural format checks the Go emitters compile (pkg/cachegen/typefunctions/formats/structural),
// so the mock walker can answer them at generation time. The generated VALIDATORS never import this, their checks are compiled.
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';

// 2020-12 JSON equality: numbers by mathematical value (0 and -0 collide), objects by unordered key set, arrays by order.
// A Date, Map or Set keys as its JSON wire form. Twin of the Go uniqueItemsCheck IIFE; the two MUST agree or mocks drift from validators.
export function canonicalJson(value: unknown): string {
  if (value === null || typeof value !== 'object') {
    return typeof value === 'string' ? JSON.stringify(value) : typeof value + ':' + String(value);
  }
  if (Array.isArray(value)) return '[' + value.map(canonicalJson).join(',') + ']';
  if (value instanceof Date) return canonicalJson(value.toJSON());
  if (value instanceof Map || value instanceof Set) return canonicalJson(Array.from(value));
  const record = value as Record<string, unknown>;
  const keys = Object.keys(record).sort();
  return '{' + keys.map((key) => JSON.stringify(key) + ':' + canonicalJson(record[key])).join(',') + '}';
}

export function hasDuplicateItems(items: readonly unknown[]): boolean {
  const seen = new Set<string>();
  for (const item of items) {
    const key = canonicalJson(item);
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

// An array's items, a Set's members and a Map's `[key, value]` pairs are the same entry list to these
// keywords. A Set or Map is walked in place: an array copy of its members would make scriptc refuse to adopt them into a typed Set.
function countAccepted(count: number, params: Record<string, unknown>): boolean {
  if (typeof params.minItems === 'number' && count < params.minItems) return false;
  if (typeof params.maxItems === 'number' && count > params.maxItems) return false;
  return true;
}

function setHasDuplicates(set: ReadonlySet<unknown>): boolean {
  const seen = new Set<string>();
  for (const member of set) {
    const key = canonicalJson(member);
    if (seen.has(key)) return true;
    seen.add(key);
  }
  return false;
}

// A Map's entries are its `[key, value]` pairs, so `uniqueItems` compares pairs by value (key built as canonicalJson of the pair).
function mapHasDuplicates(map: ReadonlyMap<unknown, unknown>): boolean {
  const seen = new Set<string>();
  for (const [entryKey, entryValue] of map) {
    const key = '[' + canonicalJson(entryKey) + ',' + canonicalJson(entryValue) + ']';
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

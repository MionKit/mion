// Runtime twins of the structural format checks the Go emitters compile (pkg/cachegen/typefunctions/formats/structural),
// so the mock walker can answer them at generation time. The generated VALIDATORS never import this, their checks are compiled.
import type {FormattedCollectionParams} from '../formats/structural.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import type {RunType} from '../runtypes/types.ts';

// 2020-12 JSON equality: numbers by mathematical value (0 and -0 collide), objects by unordered key set, arrays by order.
// Twin of the `canonicalJson` pure fn (runtypes/pure-fns-utils.ts); the two MUST agree or mocks drift from validators.
// Non-data keys by reference via `refs`; a property holding `undefined` or non-data is skipped.
function canonicalJson(value: unknown, refs: Map<unknown, number>): string {
  const kind = typeof value;
  if (kind === 'function' || kind === 'symbol' || (kind === 'object' && value !== null && isOpaque(value as object))) {
    if (!refs.has(value)) refs.set(value, refs.size);
    return 'ref:' + refs.get(value);
  }
  if (value === null || kind !== 'object') return kind === 'string' ? JSON.stringify(value) : kind + ':' + String(value);
  if (Array.isArray(value)) {
    const items: string[] = [];
    for (const item of value as unknown[]) items.push(canonicalJson(item, refs));
    return '[' + items.join(',') + ']';
  }
  if (value instanceof Date) return canonicalJson(value.toJSON(), refs);
  if (value instanceof Map || value instanceof Set) return canonicalJson(Array.from(value), refs);
  const record = value as Record<string, unknown>;
  const parts: string[] = [];
  for (const key of Object.keys(record).sort()) {
    if (record[key] === undefined) continue;
    const fieldKey = canonicalJson(record[key], refs);
    if (!fieldKey.startsWith('ref:')) parts.push(JSON.stringify(key) + ':' + fieldKey);
  }
  return '{' + parts.join(',') + '}';
}

// Opaque non-data objects, as the pure fn has them.
function isOpaque(value: object): boolean {
  return (
    value instanceof RegExp ||
    value instanceof Promise ||
    value instanceof ArrayBuffer ||
    ArrayBuffer.isView(value) ||
    Object.prototype.toString.call(value) === '[object SharedArrayBuffer]'
  );
}

/** One per check: true the first time a value is seen under `uniqueItems` equality. */
export function uniqueTracker(): (value: unknown) => boolean {
  const refs = new Map<unknown, number>();
  const seen = new Set<string>();
  return (value) => {
    const key = canonicalJson(value, refs);
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  };
}

export function hasDuplicateItems(items: readonly unknown[]): boolean {
  const isNew = uniqueTracker();
  return !items.every(isNew);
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
  const isNew = uniqueTracker();
  for (const member of set) if (!isNew(member)) return true;
  return false;
}

// A Map's `uniqueItems` compares whole `[key, value]` pairs.
function mapHasDuplicates(map: ReadonlyMap<unknown, unknown>): boolean {
  const isNew = uniqueTracker();
  for (const entry of map) if (!isNew(entry)) return true;
  return false;
}

export function closedAllowsKey(params: Record<string, unknown>, key: string): boolean {
  if (!Array.isArray(params.closed)) return true;
  const patterns = Array.isArray(params.closedPatterns)
    ? (params.closedPatterns as unknown[]).filter((entry): entry is string => typeof entry === 'string')
    : [];
  return (params.closed as unknown[]).includes(key) || patterns.some((source) => new RegExp(source).test(key));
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
    return keys.every((key) => closedAllowsKey(params, key));
  }
  return true;
}

/** The collection bounds a formattedArray / formattedSet / formattedMap annotation carries. **/
export type ItemBoundsParams = Pick<FormattedCollectionParams, 'minItems' | 'maxItems' | 'uniqueItems'>;

export function structuralParamsOf(runType: RunType, name: string): ItemBoundsParams | undefined {
  const annotation = runType.formatAnnotation;
  if (annotation?.name !== name) return undefined;
  const params = annotation.params;
  const minItems = params?.minItems;
  const maxItems = params?.maxItems;
  const uniqueItems = params?.uniqueItems;
  return {
    minItems: typeof minItems === 'number' ? minItems : undefined,
    maxItems: typeof maxItems === 'number' ? maxItems : undefined,
    uniqueItems: uniqueItems === true ? true : undefined,
  };
}

/* ########
 * 2027 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {ParamsJitFunctions} from '../types/general.types.ts';

/** A deep copy of every object that holds data of its own; a `Date`, a `URL` or a `Temporal` value is shared. */
export function copyData<T>(value: T): T {
  if (typeof value !== 'object' || value === null || ArrayBuffer.isView(value)) return value;
  if (Array.isArray(value)) return value.map(copyData) as T;
  if (value instanceof Map) return new Map([...value].map(copyData)) as T;
  if (value instanceof Set) return new Set([...value].map(copyData)) as T;
  const keys = Object.keys(value);
  if (!keys.length) return value;
  const copy = Object.create(Object.getPrototypeOf(value));
  // defined, not assigned: the key can be `__proto__`, or one that the class has a setter for
  for (const key of keys) {
    Object.defineProperty(copy, key, {value: copyData(value[key]), writable: true, enumerable: true, configurable: true});
  }
  return copy;
}

/** The params as parse would rewrite them, in a copy; the same array when their type rewrites nothing. */
export function rewrittenCopy(params: any[], {formatTransform}: ParamsJitFunctions): any[] {
  return formatTransform ? (formatTransform.fn(copyData(params)) as any[]) : params;
}

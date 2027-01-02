/* ########
 * 2027 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import type {ParamsJitFunctions} from '../types/general.types.ts';

/** A deep copy; a `Date`, a `URL` or a `Temporal` value is shared. An accessor of a class is copied as the value it reads. */
export function copyData<T>(value: T): T {
  if (typeof value !== 'object' || value === null || ArrayBuffer.isView(value)) return value;
  if (Array.isArray(value)) return value.map(copyData) as T;
  if (value instanceof Map) return new Map([...value].map(copyData)) as T;
  if (value instanceof Set) return new Set([...value].map(copyData)) as T;
  const keys = Object.keys(value);
  const isNative = Object.prototype.toString.call(value) !== '[object Object]';
  if (!keys.length && isNative) return value;
  const copy = Object.create(Object.getPrototypeOf(value));
  // a setter may write to the original, or fail on the copy, which has no private fields
  for (let proto = Object.getPrototypeOf(value); proto && proto !== Object.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const [key, member] of Object.entries(Object.getOwnPropertyDescriptors(proto)))
      if (member.get && !Object.hasOwn(copy, key))
        Object.defineProperty(copy, key, {value: copyData((value as any)[key]), writable: true, configurable: true});
  }
  // defined, not assigned: the key can be `__proto__`, or one that the class has a setter for
  for (const key of keys) {
    Object.defineProperty(copy, key, {value: copyData(value[key]), writable: true, enumerable: true, configurable: true});
  }
  return copy;
}

/** Rewrites a copy of the params; the same array when their type rewrites nothing. */
export function rewrittenCopy(params: any[], {formatTransform}: ParamsJitFunctions): any[] {
  return formatTransform ? (formatTransform.fn(copyData(params)) as any[]) : params;
}

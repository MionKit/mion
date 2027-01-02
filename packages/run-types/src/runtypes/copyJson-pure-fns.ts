// Its own module, like the cycle walker: only a parse that asks an `overrideValidate` ships the copy.

import {registerPureFnFactory} from './pureFn.ts';
import {copyJsonId} from './pure-fn-ids.generated.ts';

/** A deep copy of the lists and plain objects of a JSON value; anything else is shared. */
export const copyJson = registerPureFnFactory(function () {
  // A loop, not a recursion: it also walks parts the type does not know, as deep as the sender likes.
  // oxfmt-ignore
  return function _copyJson(value: unknown): unknown { // scriptc-allow SC6107
    const copies = new Map<unknown, unknown>();
    const open: Record<string, unknown>[] = [];
    const copy = (source: unknown): unknown => { // scriptc-allow SC6107
      if (source === null || typeof source !== 'object') return source;
      if (copies.has(source)) return copies.get(source);
      if (!Array.isArray(source)) {
        const proto = Object.getPrototypeOf(source);
        if (proto !== Object.prototype && proto !== null) return source;
      }
      // Both define each key, so `__proto__` stays a plain one.
      const copied = Array.isArray(source) ? source.slice() : {...source};
      copies.set(source, copied);
      open.push(copied as Record<string, unknown>);
      return copied;
    };
    const root = copy(value);
    // `copy` adds to the list while it is read.
    for (const parts of open) for (const key of Object.keys(parts)) parts[key] = copy(parts[key]);
    return root;
  };
}, copyJsonId);

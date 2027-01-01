// The rule for `undefined` in parse: a wire value may read as `undefined` only when the encoder writes it there.
// Checked from the values alone, never from the type or the generated code.

type Obj = Record<string, unknown>;

/** True when every part of `raw` that `restored` reads as `undefined` is nothing, or the `null` in `encoded`. **/
export function undefinedWireHolds(raw: unknown, encoded: unknown, restored: unknown): boolean {
  if (restored === undefined) return raw == null || (Array.isArray(raw) && raw.length === 1 && raw[0] === null);
  return partsHold(raw, encoded, restored);
}

function partsHold(raw: unknown, encoded: unknown, restored: unknown): boolean {
  if (encoded === null) return raw === null;
  if (Array.isArray(raw) && Array.isArray(encoded)) return itemsHold(raw, encoded, restored);
  if (!isObject(raw) || !isObject(encoded)) return true;
  return Object.keys(raw).every((key) => {
    const value = isObject(restored) && Object.hasOwn(restored, key) ? {read: restored[key]} : undefined;
    if (Object.hasOwn(encoded, key)) return partsHold(raw[key], encoded[key], value?.read);
    return !value || value.read !== undefined; // no `value`: an unknown key, dropped
  });
}

function itemsHold(raw: unknown[], encoded: unknown[], restored: unknown): boolean {
  if (raw.length === encoded.length) return raw.every((item, at) => partsHold(item, encoded[at], itemAt(restored, at)));
  // A Set or Map keeps equal items once, so each different item that is not `null` needs its own place.
  const different = new Set(raw.filter((item) => item !== null).map((item) => JSON.stringify(item)));
  return different.size <= encoded.filter((item) => item !== null).length;
}

function itemAt(restored: unknown, at: number): unknown {
  if (restored instanceof Map || restored instanceof Set) return [...restored][at];
  return Array.isArray(restored) ? restored[at] : restored; // else a union's `[index, value]`
}

/** Copies of `wire` with one place, where `sample` holds `undefined`, set to a wrong value or to `null`. **/
export function plantAtUndefined(wire: unknown, sample: unknown): unknown[] {
  const planted: unknown[] = [];
  const visit = (at: unknown, value: unknown, path: (string | number)[]) => {
    if (value === undefined && path.length > 0) {
      for (const bad of [42, {}, null]) planted.push(withValueAt(wire, path, bad));
    } else if (Array.isArray(value) && Array.isArray(at) && at.length === value.length) {
      value.forEach((item, index) => visit(at[index], item, [...path, index]));
    } else if (isObject(value) && isObject(at)) {
      for (const key of Object.keys(value)) visit(at[key], value[key], [...path, key]);
    }
  };
  visit(wire, sample, []);
  return planted;
}

function withValueAt(wire: unknown, path: (string | number)[], value: unknown): unknown {
  const copy = structuredClone(wire);
  const holder = path.slice(0, -1).reduce<unknown>((at, key) => (at as Obj)[key], copy) as Obj;
  Object.defineProperty(holder, path[path.length - 1], {value, enumerable: true, writable: true, configurable: true});
  return copy;
}

function isObject(value: unknown): value is Obj {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

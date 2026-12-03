import type {MethodMetadata} from '@mionjs/core';

/** A static build sends params as an object keyed by position, the rest param as one array: the params list it
 *  stands for, or undefined when the rest key is not an array. A key past the last param is ignored, as a static
 *  build's typed parse never reads it. */
export function paramsFromObject(
  params: object,
  method: Pick<MethodMetadata, 'paramsCount' | 'paramsRest'>
): unknown[] | undefined {
  const count = method.paramsCount ?? 0;
  const byKey = params as Record<string, unknown>;
  const list: unknown[] = [];
  for (let i = 0; i < count; i++) {
    const key = String(i);
    if (!Object.hasOwn(byKey, key)) continue;
    while (list.length < i) list.push(undefined);
    const value = byKey[key];
    if (method.paramsRest && i === count - 1) {
      if (!Array.isArray(value)) return undefined;
      for (const item of value) list.push(item);
    } else {
      list.push(value);
    }
  }
  return list;
}

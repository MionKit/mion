// Counts the keys a function reads from a value.
import {vi} from 'vitest';

let reads = 0;

/** Adds every key read from value, however nested, to the count of `readsOf`. **/
export function counted(value: any): any {
  if (typeof value !== 'object' || value === null) return value;
  return new Proxy(value, {
    get(target, key) {
      reads++;
      return counted(Reflect.get(target, key));
    },
  });
}

/** The decoders and parsers call JSON.parse themselves; `vi.restoreAllMocks()` ends it. **/
export function countJsonReads() {
  const parseJson = JSON.parse;
  vi.spyOn(JSON, 'parse').mockImplementation((text: string) => counted(parseJson(text)));
}

/** Only a wrong value may be refused. **/
export function readsOf(run: () => unknown, mayThrow: boolean): number {
  reads = 0;
  try {
    run();
  } catch (error) {
    if (!mayThrow || !String(error).includes('expected union')) throw error;
  }
  return reads;
}

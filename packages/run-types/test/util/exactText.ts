// Mocked values as text, down to key order, `-0`, shared references and settled promises.

import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import type {MockRandom} from '../../src/mocking/mockRandom.ts';
import {isTemporalInstance} from './equalsHelpers.ts';

export type MockSide = (random: MockRandom, options: MockOptions) => unknown;

export type Outcome = {value: unknown; settled: Settled} | {thrown: string};

/** `position` counts the promises in the order they settled. */
export type Settled = Map<object, {position: number; end: 'resolves to' | 'rejects with'; result: unknown}>;

export async function outcome(side: MockSide, random: MockRandom, options: MockOptions): Promise<Outcome> {
  try {
    const value = side(random, options);
    return {value, settled: await settledPromises(value)};
  } catch (error) {
    return {thrown: error instanceof Error ? error.message : String(error)};
  }
}

/** Waits for every promise in value, and in what those settle with. */
async function settledPromises(value: unknown): Promise<Settled> {
  const settled: Settled = new Map();
  const seen = new Set<object>();
  const waits: Promise<void>[] = [];
  const visit = (node: unknown): void => {
    if (typeof node !== 'object' || node === null || seen.has(node)) return;
    seen.add(node);
    if (node instanceof Promise) {
      const end = (how: 'resolves to' | 'rejects with') => (result: unknown) => {
        settled.set(node, {position: settled.size, end: how, result});
        visit(result);
      };
      waits.push(node.then(end('resolves to'), end('rejects with')));
    } else if (node instanceof Map || node instanceof Set) {
      for (const entry of node instanceof Map ? [...node].flat() : node) visit(entry);
    } else if (!ArrayBuffer.isView(node)) {
      for (const key of Reflect.ownKeys(node)) visit(Reflect.get(node, key));
    }
  };
  visit(value);
  for (let i = 0; i < waits.length; i++) await waits[i];
  return settled;
}

const DURATION_FIELDS = 'years months weeks days hours minutes seconds milliseconds microseconds nanoseconds'.split(' ');

/** The text that holds all of the value; the constructors are compared before. */
export function textOfBuiltin(value: object): string | undefined {
  if (value instanceof RegExp || value instanceof URL) return String(value);
  if (!isTemporalInstance(value)) return undefined;
  // A duration's text writes 1000 milliseconds and 1 second the same.
  return value instanceof Temporal.Duration
    ? `${value} ${JSON.stringify(DURATION_FIELDS.map((field) => Reflect.get(value, field)))}`
    : String(value);
}

export function bytesOf(value: object): Uint8Array | undefined {
  if (ArrayBuffer.isView(value)) return new Uint8Array(value.buffer, value.byteOffset, value.byteLength);
  const isBuffer = value instanceof ArrayBuffer || value instanceof SharedArrayBuffer;
  return isBuffer ? new Uint8Array(value) : undefined;
}

/** The shape of every mocked method or function. */
export function isEmptyFunction(fn: Function): boolean {
  return fn.length === 0 && fn() === undefined;
}

export function show(value: unknown): string {
  if (Object.is(value, -0)) return '-0';
  if (typeof value === 'bigint') return `${value}n`;
  if (typeof value === 'string') return JSON.stringify(value);
  if (typeof value !== 'object' || value === null) return String(value);
  if (value instanceof Date) return `Date ${value.getTime()}`;
  const text = textOfBuiltin(value) ?? bytesOf(value)?.join(', ') ?? (value instanceof Error ? value.message : undefined);
  if (text !== undefined) return `${value.constructor.name} ${text}`;
  return `${value.constructor?.name ?? 'object'} {${Reflect.ownKeys(value).map(String).join(', ')}}`;
}

/** What a mock gave, as text: equal texts are equal values. A symbol or function counts by its name. */
export function exactText(result: Outcome): string {
  if ('thrown' in result) return `throws ${result.thrown}`;
  const seen = new Map<object, number>();
  const textOf = (value: unknown): string => {
    if (typeof value === 'function') return `function ${value.name}`;
    if (typeof value !== 'object' || value === null) return `${typeof value} ${show(value)}`;
    const place = seen.get(value);
    if (place !== undefined) return `#${place}`;
    seen.set(value, seen.size);
    return `${value.constructor?.name} ${insideOf(value)}{${membersOf(value).join(', ')}}`;
  };
  const insideOf = (value: object): string => {
    if (value instanceof Date) return String(value.getTime());
    if (value instanceof Map) return `(${[...value].flat().map(textOf).join(', ')})`;
    if (value instanceof Set) return `(${[...value].map(textOf).join(', ')})`;
    if (Array.isArray(value)) return `(${value.length})`;
    if (value instanceof Promise) {
      const settled = result.settled.get(value);
      return settled ? `${settled.end} ${textOf(settled.result)}` : 'never settles';
    }
    return textOfBuiltin(value) ?? bytesOf(value)?.join() ?? (value instanceof Error ? value.message : '');
  };
  const membersOf = (value: object): string[] => {
    if (ArrayBuffer.isView(value)) return [];
    const members: string[] = [];
    for (const key of Reflect.ownKeys(value)) {
      // An error's stack names the place its constructor ran.
      if ((key === 'stack' && value instanceof Error) || (key === 'length' && Array.isArray(value))) continue;
      members.push(`${typeof key === 'symbol' ? String(key) : show(key)}: ${textOf(Reflect.get(value, key))}`);
    }
    for (const [name, read] of gettersOf(value)) members.push(`get ${name}: ${textOf(read())}`);
    return members;
  };
  return textOf(result.value);
}

/** An instance's getters, inherited too: the only way to see a `#private` value. */
export function gettersOf(value: object): [string, () => unknown][] {
  const getters: [string, () => unknown][] = [];
  if (Object.prototype.toString.call(value) !== '[object Object]') return getters;
  for (let proto = Object.getPrototypeOf(value); proto && proto !== Object.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const [name, {get}] of Object.entries(Object.getOwnPropertyDescriptors(proto))) {
      if (get) getters.push([name, () => get.call(value)]);
    }
  }
  return getters;
}

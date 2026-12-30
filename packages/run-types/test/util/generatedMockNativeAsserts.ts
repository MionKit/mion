// The runner of test/suites/generated-mocks for a native build, which does not wait for async cases.

import {expect, it} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import type {GeneratedMockCase, MockShape} from './generatedMockCase.ts';

const SEEDS = [1, 2, 3, 4, 5];

function textOf(value: unknown): string {
  if (typeof value === 'function') return `function ${textOf(value())}`;
  if (value instanceof Date) return `Date ${value.toJSON()}`;
  if (value instanceof RegExp || value instanceof Promise) return `object ${String(value)}`;
  if (value instanceof Set) return `Set ${textOf([...(value as Set<unknown>)])}`;
  if (value instanceof Map) return `Map ${textOf([...(value as Map<unknown, unknown>)])}`;
  if (typeof value === 'object' && value !== null && !Array.isArray(value)) {
    const members: string[] = [];
    // Sorted: scriptc lists an integer-like key after the declared ones.
    for (const key of Object.keys(value).sort()) members.push(`${key}: ${textOf((value as Record<string, unknown>)[key])}`);
    for (const key of Object.getOwnPropertySymbols(value)) members.push(`${String(key)}: ${textOf(Reflect.get(value, key))}`);
    return `{${members.join(', ')}}`;
  }
  if (!Array.isArray(value)) return `${typeof value} ${String(value)}`;
  const items: string[] = [];
  for (const item of value as unknown[]) items.push(textOf(item));
  return `[${items.join(', ')}]`;
}

/** A value as text, so two symbols of one name count as equal; a throw as its message. */
export function mockedText(mock: () => unknown): string {
  try {
    return textOf(mock());
  } catch (error) {
    return `throws ${(error as Error).message}`;
  }
}

/** The options that give the same mock on Node and in a native program. */
function sharedOptions(testCase: GeneratedMockCase): Partial<MockOptions>[] {
  // Nothing here awaits a mock, and a rejection nobody catches ends the run.
  const settled = (testCase.options ?? []).filter(({promiseReject}) => promiseReject === undefined);
  return [{}, ...settled];
}

/** `digests` are what Node gives. */
export function testGeneratedMocksNative(cases: Record<string, GeneratedMockCase>, digests: Record<string, string>): void {
  for (const [name, testCase] of Object.entries(cases)) {
    it(testCase.title, () => {
      expect(mockDigest(testCase, testCase.static())).toBe(digests[name]);
      expect(mockDigest(testCase, testCase.value())).toBe(digests[`${name}_value`] ?? digests[name]);
    });
  }
}

/** FNV-1a over the UTF-16 units: a native program computes the same. */
export function mockDigest(testCase: GeneratedMockCase, {mock}: MockShape): string {
  let hash = 0x811c9dc5;
  for (const options of sharedOptions(testCase)) {
    for (const seed of SEEDS) {
      const text = mockedText(() => mock({mock: {...options, seed}}));
      for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193);
      // Where one text ends counts too.
      hash = Math.imul(hash ^ 0x1f, 0x01000193);
    }
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

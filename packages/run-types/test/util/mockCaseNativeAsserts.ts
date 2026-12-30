// The runner of test/suites/mock-types for a native build.

import {expect, it} from 'vitest';
import type {MockCase, MockShape} from './mockCase.ts';

const SEEDS = [1, 2, 3, 4, 5];

function textOf(value: unknown): string {
  if (value instanceof Date) return `Date ${value.toJSON()}`;
  if (value instanceof Set) return `Set ${textOf([...(value as Set<unknown>)])}`;
  if (value instanceof Map) return `Map ${textOf([...(value as Map<unknown, unknown>)])}`;
  if (typeof value === 'object' && value !== null && !Array.isArray(value)) {
    const members: string[] = [];
    // Sorted: scriptc lists an integer-like key after the declared ones.
    for (const key of Object.keys(value).sort()) members.push(`${key}: ${textOf((value as Record<string, unknown>)[key])}`);
    return `{${members.join(', ')}}`;
  }
  if (!Array.isArray(value)) return `${typeof value} ${String(value)}`;
  const items: string[] = [];
  for (const item of value as unknown[]) items.push(textOf(item));
  return `[${items.join(', ')}]`;
}

/** A value as text, a throw as its message. */
export function mockedText(mock: () => unknown): string {
  try {
    return textOf(mock());
  } catch (error) {
    return `throws ${(error as Error).message}`;
  }
}

/** `digests` are what Node gives. */
export function testMocksNative(cases: Record<string, MockCase>, digests: Record<string, string>): void {
  for (const [name, testCase] of Object.entries(cases)) {
    it(testCase.title, () => {
      expect(mockDigest(testCase, testCase.static())).toBe(digests[name]);
      expect(mockDigest(testCase, testCase.value())).toBe(digests[`${name}_value`] ?? digests[name]);
    });
  }
}

/** FNV-1a over the UTF-16 units: a native program computes the same. */
export function mockDigest(testCase: MockCase, {mock}: MockShape): string {
  let hash = 0x811c9dc5;
  for (const options of [{}, ...(testCase.options ?? [])]) {
    for (const seed of SEEDS) {
      const text = mockedText(() => mock({mock: {...options, seed}}));
      for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193);
      // Where one text ends counts too.
      hash = Math.imul(hash ^ 0x1f, 0x01000193);
    }
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

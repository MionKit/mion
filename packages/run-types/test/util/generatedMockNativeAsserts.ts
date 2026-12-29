// The runner of test/suites/generated-mocks for a native build, which does not wait for async cases.

import {expect, it} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import type {FrozenRow, GeneratedMockCase, MockShape} from './generatedMockCase.ts';
import {walkedMock} from './walkedMock.ts';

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
export function sharedOptions(testCase: GeneratedMockCase): Partial<MockOptions>[] {
  // Past the end JS gives undefined and a native build throws.
  const inRange = (testCase.options ?? []).filter(({enumIndex}) => enumIndex === undefined || enumIndex < 2);
  // Nothing here awaits a mock, and a rejection nobody catches ends the run.
  const settled = inRange.filter(({promiseReject}) => promiseReject === undefined);
  return [{}, ...settled];
}

/** One test per case: the public function gives the walker's values and the frozen ones, in both call shapes. */
export function testGeneratedMocksNative(cases: Record<string, GeneratedMockCase>, frozen: Record<string, FrozenRow>): void {
  for (const [name, testCase] of Object.entries(cases)) {
    it(testCase.title, () => {
      assertGeneratedMockNative(testCase, testCase.static(), frozen[name]);
      assertGeneratedMockNative(testCase, testCase.value(), frozen[`${name}_value`] ?? frozen[name]);
    });
  }
}

function assertGeneratedMockNative(testCase: GeneratedMockCase, {mock, runType}: MockShape, frozen: FrozenRow): void {
  for (const options of sharedOptions(testCase)) {
    for (const seed of SEEDS) {
      // scriptc loses the default list in the spread of a partial bag.
      const objectList = options.objectList ?? defaultMockOptions.objectList;
      const walked = {...defaultMockOptions, ...options, objectList, random: new MockRandom(seed)};
      expect(mockedText(() => mock({mock: {...options, seed}}))).toBe(mockedText(() => walkedMock(runType, {mock: walked})));
    }
  }
  expect(sharedDigest(testCase, (options, seed) => mock({mock: {...options, seed}}))).toBe(frozen[0]);
}

/** FNV-1a over the UTF-16 units: a native program computes the same. */
export class Digest {
  private hash = 0x811c9dc5;

  add(text: string): void {
    for (let i = 0; i < text.length; i++) this.hash = Math.imul(this.hash ^ text.charCodeAt(i), 0x01000193);
    // Where one text ends counts too.
    this.hash = Math.imul(this.hash ^ 0x1f, 0x01000193);
  }

  text(): string {
    return (this.hash >>> 0).toString(16).padStart(8, '0');
  }
}

/** One digest over the mocks both Node and a native program can make. */
export function sharedDigest(
  testCase: GeneratedMockCase,
  call: (options: Partial<MockOptions>, seed: number) => unknown
): string {
  const digest = new Digest();
  for (const options of sharedOptions(testCase)) {
    for (const seed of SEEDS) digest.add(mockedText(() => call(options, seed)));
  }
  return digest.text();
}

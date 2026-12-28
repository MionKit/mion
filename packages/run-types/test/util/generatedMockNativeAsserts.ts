// The runner of test/suites/generated-mocks for a native build, which does not wait for async cases.

import {expect} from 'vitest';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import type {GeneratedMockCase} from './generatedMockCase.ts';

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

/** The public function gives the walker's values, in both call shapes. */
export function assertGeneratedMockNative(testCase: GeneratedMockCase): void {
  for (const {mock, runType} of [testCase.static(), testCase.value()]) {
    // Past the end JS gives undefined and a native build throws.
    const inRange = (testCase.options ?? []).filter(({enumIndex}) => enumIndex === undefined || enumIndex < 2);
    // Nothing here awaits a mock, and a rejection nobody catches ends the run.
    const settled = inRange.filter(({promiseReject}) => promiseReject === undefined);
    const bags: Partial<MockOptions>[] = [{}, ...settled];
    for (const options of bags) {
      for (const seed of SEEDS) {
        // scriptc loses the default list in the spread of a partial bag.
        const objectList = options.objectList ?? defaultMockOptions.objectList;
        const walked = {...defaultMockOptions, ...options, objectList, random: new MockRandom(seed)};
        expect(mockedText(() => mock({mock: {...options, seed}}))).toBe(
          mockedText(() => mockRunType(runType, {mock: walked}, []))
        );
      }
    }
  }
}

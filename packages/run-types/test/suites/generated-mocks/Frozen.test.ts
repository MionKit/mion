import {afterAll, beforeAll, describe, expect, inject, it, vi} from 'vitest';
import {frozenRows, frozenTable} from '../../util/frozenMocks.ts';
import type {FrozenRow} from '../../util/generatedMockCase.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {ignoreOrphanRejections} from '../../util/sameValues.ts';
import {GENERATED_MOCKS} from './index.ts';

ignoreOrphanRejections();

describe('generated mocks: seeded values stay the same', () => {
  beforeAll(() => void vi.useFakeTimers());
  afterAll(() => void vi.useRealTimers());

  const table: Record<string, Record<string, FrozenRow>> = {};
  for (const [group, cases] of Object.entries(GENERATED_MOCKS)) {
    const rows: Record<string, FrozenRow> = (table[group] = {});
    describe(group, () => {
      for (const [name, testCase] of Object.entries(cases)) {
        // TypeScript output has no generated mock here to compare: the rows stay as they are.
        const kept = testCase.jsOnly && inject('emitsTypes');
        it(testCase.title, async () => void Object.assign(rows, kept ? keptRows(group, name) : await frozenRows(name, testCase)));
      }
    });
  }

  it('match the frozen table', async () => {
    await expect(frozenTable(table)).toMatchFileSnapshot('../../util/frozenMockValues.ts');
    expect(Object.keys(FROZEN_MOCKS)).toEqual(Object.keys(table));
  });
});

function keptRows(group: string, name: string): Record<string, FrozenRow> {
  const names = [name, `${name}_value`].filter((row) => FROZEN_MOCKS[group][row]);
  return Object.fromEntries(names.map((row) => [row, FROZEN_MOCKS[group][row]]));
}

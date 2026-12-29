// Determinism fuzz for seeded mock data: over hundreds of random runtypes, a
// seeded generation must be repeatable (see mockSeedFuzz.ts for the oracle).
// Pure TS over hand-built runtype graphs driven through the walker, so it runs
// in the fuzz UNIT lane (no Go binary).

import {describe, it, expect, vi} from 'vitest';
import {isDeepStrictEqual} from 'node:util';
import {withSeededRandom} from '../core/seededRng.ts';
import {ANSWER, runMockSeedFuzz, generateMock, randomValues} from './mockSeedFuzz.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../../../src/go-generated/runTypeKind.generated.ts';

const K = RunTypeKind;

// A high-entropy runtype (uuid + string + number + Date) — two different seeds
// are astronomically unlikely to collide, so it's a reliable negative control.
const highEntropy = {
  id: 'neg-root',
  kind: K.objectLiteral,
  children: [
    {
      id: 'p-id',
      kind: K.propertySignature,
      name: 'id',
      child: {id: 'c-id', kind: K.string, formatAnnotation: {name: 'uuid', params: {version: '4'}}},
    },
    {id: 'p-name', kind: K.propertySignature, name: 'name', child: {id: 'c-name', kind: K.string}},
    {id: 'p-n', kind: K.propertySignature, name: 'n', child: {id: 'c-n', kind: K.number}},
    {id: 'p-when', kind: K.propertySignature, name: 'when', child: {id: 'c-when', kind: K.class, subKind: RunTypeSubKind.date}},
  ],
} as unknown as RunType;

const list = {id: 'l', kind: K.array, child: {id: 'l-n', kind: K.number}} as unknown as RunType;
const pair = {
  id: 't',
  kind: K.tuple,
  children: [
    {id: 't-0', kind: K.tupleMember, child: {id: 't-s', kind: K.string}},
    {id: 't-1', kind: K.tupleMember, child: {id: 't-n', kind: K.number}},
  ],
} as unknown as RunType;

describe('seeded mock data — determinism fuzz (do-it-twice over random runtypes)', () => {
  it('same seed ⇒ deep-equal mock for every generated runtype', () => {
    const report = runMockSeedFuzz({seed: 0x5eed1234, iterations: 400});
    if (report.violations.length > 0) {
      const v = report.violations[0];
      throw new Error(
        `${report.violations.length} determinism violation(s) over ${report.runs} runs. First: ${v.message} ` +
          `(mockSeed ${v.mockSeed}, replay withSeededRandom(${v.iterSeed})).`
      );
    }
    expect(report.violations).toEqual([]);
    expect(report.runs).toBe(400);
  });

  // A Date built when the module loads repeats inside one process, so only a second load at another time shows it.
  it('same seed ⇒ the same `any` value in a process started later', async () => {
    const loadedAt = async (time: number) => {
      vi.resetModules();
      vi.useFakeTimers({now: time});
      const {anyValuesList} = await import('../../../src/mocking/constants.mock.ts');
      return anyValuesList.filter((value) => value instanceof Date);
    };
    try {
      const dates = await loadedAt(1);
      expect(dates.length).toBeGreaterThan(0);
      expect(await loadedAt(2)).toEqual(dates);
    } finally {
      vi.useRealTimers();
    }
  });

  // Negative control: the oracle's deep-equal detector MUST fire on genuinely
  // different mocks, or a real determinism regression could slip past unseen.
  it('negative control — the determinism check distinguishes different values', () => {
    // Different seeds on a high-entropy type ⇒ different values.
    expect(isDeepStrictEqual(generateMock(highEntropy, 1), generateMock(highEntropy, 2))).toBe(false);
    // Seeded vs no-seed ⇒ different values — the exact failure the oracle guards.
    expect(isDeepStrictEqual(generateMock(highEntropy, 1), generateMock(highEntropy, undefined))).toBe(false);
  });

  it('negative control — a mock drawn without `values`, and one with a wrong answer, break the values rule', () => {
    for (let seed = 1; seed <= 50; seed++) {
      withSeededRandom(seed, () => {
        const {values, holds} = randomValues(highEntropy);
        expect(holds(generateMock(highEntropy, seed, 0.5, values))).toBe(true);
        expect(holds(generateMock(highEntropy, seed))).toBe(false);
        expect(holds({id: {...ANSWER}, name: {...ANSWER}, n: {...ANSWER}, when: {...ANSWER}})).toBe(false);
        for (const type of [list, pair]) {
          const inside = randomValues(type);
          expect(inside.holds(generateMock(type, seed, 0.5, inside.values))).toBe(true);
          expect(inside.holds(generateMock(type, seed))).toBe(false);
          expect(inside.holds([{...ANSWER}, {...ANSWER}])).toBe(false);
        }
      });
    }
  });
});

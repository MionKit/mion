// The single source of randomness for the mock generator: every random draw goes through ONE `MockRandom`
// instance, threaded on the mock options bag so the whole walk shares a single cursor. `new MockRandom()` reads
// the platform source (`Math.random()` / `Date.now()`) live; `new MockRandom(seed)` draws
// from a deterministic PRNG, so the same seed reproduces the same value for every type.
// SOUNDNESS CONTRACT: native mode MUST call the platform source inside the method body and NEVER capture a
// reference at construction, or the fuzz harness (`test/fuzz/core/seededRng.ts`) swapping the global
// `Math.random` is silently defeated and every fuzz suite stops being reproducible.
// DRAW-ORDER DEPENDENCE: seeded output is a function of the exact order of PRNG draws, so reordering the
// `random.*` calls in the walker changes the generated value; test/suites/mocking/mockSeed.test.ts pins it.
// `mulberry32` is the single copy of the algorithm: the fuzz harness imports it from here, since `test/` can
// import from `src/` but not the reverse. `splitmix32` folds the seed before the class draws from it.

import {SEEDED_NOW_MS, anyValuesList, stringCharSet, mockRegExpsList} from './constants.mock.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockBigint, mockBoolean, mockDate, mockInt, mockNumber, mockRegExp, mockString, mockSymbol} from './mockDraw-pure-fns.ts';
import type {
  BigintDraw,
  BooleanDraw,
  DateDraw,
  NumberDraw,
  RegExpDraw,
  StringDraw,
  SymbolDraw,
  TextDraw,
} from './mockDraw-pure-fns.ts';
import {mockUuidV4, mockUuidV7} from './mockFormatDraws-pure-fns.ts';

// splitmix32 folds a raw seed into a well-distributed 32-bit state so small seeds (0, 1, 2, …) still stream well.
function splitmix32(seed: number): number {
  let z = (seed + 0x9e3779b9) | 0;
  z = Math.imul(z ^ (z >>> 16), 0x21f0aaad);
  z = Math.imul(z ^ (z >>> 15), 0x735a2d97);
  return (z ^ (z >>> 15)) >>> 0;
}

// mulberry32 is a 32-bit PRNG returning floats in [0, 1), the same contract as `Math.random`.
// Exported, but not via `index.ts`, so it stays out of the public API: only the fuzz harness reuses this copy.
export function mulberry32(state: number): () => number {
  let current = state >>> 0;
  return function next(): number {
    current = (current + 0x6d2b79f5) | 0;
    let t = Math.imul(current ^ (current >>> 15), 1 | current);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** All mock randomness sits in this one object. A draw is looked up per call: an importer may load before it is registered. **/
export class MockRandom {
  // Undefined in native mode; the presence of a stream is what switches every method to seeded behavior.
  private readonly next: (() => number) | undefined;

  constructor(seed?: number) {
    this.next = seed === undefined ? undefined : mulberry32(splitmix32(seed));
  }

  /** Float in [0, 1); native reads `Math.random()` live, see the soundness contract. **/
  float(): number {
    return this.next ? this.next() : Math.random();
  }

  /** Inclusive random integer in [min, max], 0..10000 by default. **/
  int(min?: number, max?: number): number {
    return (getRTUtils().getPureFn(mockInt) as NumberDraw)(this, min, max);
  }

  /** Pick a random item from a non-empty array. **/
  pick<T>(list: T[]): T {
    return list[this.int(0, list.length - 1)];
  }

  boolean(): boolean {
    return (getRTUtils().getPureFn(mockBoolean) as BooleanDraw)(this);
  }

  bigint(min?: number, max?: number): bigint {
    return (getRTUtils().getPureFn(mockBigint) as BigintDraw)(this, min, max);
  }

  number(min?: number, max?: number): number {
    return (getRTUtils().getPureFn(mockNumber) as NumberDraw)(this, min, max);
  }

  /** `length` defaults to a random 0..30. **/
  string(length?: number, allowedChars: string = stringCharSet, disallowedChars?: string): string {
    return (getRTUtils().getPureFn(mockString) as StringDraw)(this, length, allowedChars, disallowedChars);
  }

  symbol(name?: string, length?: number, charsSet: string = stringCharSet): symbol {
    return (getRTUtils().getPureFn(mockSymbol) as SymbolDraw)(this, name, length, charsSet);
  }

  regExp(list: RegExp[] = mockRegExpsList): RegExp {
    return (getRTUtils().getPureFn(mockRegExp) as RegExpDraw)(this, list);
  }

  /** An omitted `maxDate` defaults to `now()`, which is fixed under a seed. **/
  date(minDate?: Date | number, maxDate?: Date | number): Date {
    return (getRTUtils().getPureFn(mockDate) as DateDraw)(this, minDate, maxDate);
  }

  any(anyList: unknown[] = anyValuesList): unknown {
    return anyList[this.int(0, anyList.length - 1)];
  }

  get isSeeded(): boolean {
    return this.next !== undefined;
  }

  /** Current time in ms; seeded returns a fixed reference instant so time-based defaults don't drift run to run. **/
  now(): number {
    return this.next ? SEEDED_NOW_MS : Date.now();
  }

  uuidV4(): string {
    return (getRTUtils().getPureFn(mockUuidV4) as TextDraw)(this);
  }

  uuidV7(): string {
    return (getRTUtils().getPureFn(mockUuidV7) as TextDraw)(this);
  }
}

/** Native mode holds no state, so one instance is safe to share as the fallback for any mock path whose options
 *  carry no seeded instance (e.g. `mockRunType` called directly in a test). **/
export const nativeMockRandom = new MockRandom();

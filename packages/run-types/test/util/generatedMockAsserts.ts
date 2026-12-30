// The one runner of test/suites/generated-mocks: each case in both call shapes, over seeds and option bags.

import {inspect} from 'node:util';
import {expect, vi} from 'vitest';
import {getRTUtils} from '@mionjs/run-types/runtime';
import {getFnHash} from '../../src/fnHash.ts';
import {SEEDED_NOW_MS} from '../../src/mocking/constants.mock.ts';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase} from './generatedMockCase.ts';

const SEEDS = Array.from({length: 20}, (_, i) => i + 1);
const SLOW_SEEDS = SEEDS.slice(0, 4);
/** Undefined for a type that is never data: its validator throws when it is built. */
export function validatorOf(typeId: string): ((value: unknown) => boolean) | undefined {
  try {
    return getRTUtils().getRT(`${getFnHash('validate')}_${typeId}`)?.fn as (value: unknown) => boolean;
  } catch {
    return undefined;
  }
}

/** Waits for every promise in value, and in what those settle with. True when one rejected. */
export async function settle(value: unknown, seen = new Set<unknown>()): Promise<boolean> {
  if (typeof value !== 'object' || value === null || seen.has(value) || ArrayBuffer.isView(value)) return false;
  seen.add(value);
  if (value instanceof Promise) {
    return value.then(
      (result) => settle(result, seen),
      () => true
    );
  }
  const parts = value instanceof Map ? [...value].flat() : value instanceof Set ? [...value] : [];
  for (const key of Reflect.ownKeys(value)) parts.push(Reflect.get(value, key));
  const rejected = await Promise.all(parts.map((part) => settle(part, seen)));
  return rejected.includes(true);
}

type Outcome = {value: unknown; failed: boolean; text: string};

async function outcome(mock: () => unknown): Promise<Outcome> {
  try {
    const value = mock();
    const failed = await settle(value);
    // The stack of an error names the place that made it.
    return {value, failed, text: failed ? 'rejects' : inspect(value, {depth: Infinity, maxArrayLength: Infinity, getters: true})};
  } catch (error) {
    return {value: undefined, failed: true, text: `throws ${(error as Error).message}`};
  }
}

/** What the options ask for, not the type: a bound or an index out of range, a depth limit, a rejected promise. */
const OPTION_ERROR = /cannot be greater than|must be between 0 and|must be below|maxMockRecursion|allowedChars cannot|^rejects$/;

export async function assertGeneratedMock(testCase: GeneratedMockCase): Promise<void> {
  const {title, throws, refused} = testCase;
  useSeededClock();
  try {
    const found: Found = {errors: [], refusals: []};
    await runShape(testCase, 'static', found);
    await runShape(testCase, 'value', found);
    if (throws) expect(found.errors, `${title} throws`).not.toEqual([]);
    else expect(found.errors, title).toEqual([]);
    if (refused) expect(found.refusals, `${title}: ${refused}`).not.toEqual([]);
    else expect(found.refusals, `${title}: values the validator refuses`).toEqual([]);
  } finally {
    vi.useRealTimers();
    vi.restoreAllMocks();
  }
}

/** A seed draws its times around a fixed one: the validator must read the same clock. */
function useSeededClock(): void {
  vi.useFakeTimers({now: SEEDED_NOW_MS, toFake: ['Date']});
  const now = Temporal.Instant.fromEpochMilliseconds(SEEDED_NOW_MS).toZonedDateTimeISO('UTC');
  vi.spyOn(Temporal.Now, 'instant').mockReturnValue(now.toInstant());
  vi.spyOn(Temporal.Now, 'zonedDateTimeISO').mockReturnValue(now);
  vi.spyOn(Temporal.Now, 'plainDateTimeISO').mockReturnValue(now.toPlainDateTime());
  vi.spyOn(Temporal.Now, 'plainDateISO').mockReturnValue(now.toPlainDate());
  vi.spyOn(Temporal.Now, 'plainTimeISO').mockReturnValue(now.toPlainTime());
}

interface Found {
  /** Mocks that threw or rejected though their options are fine. */
  errors: string[];
  /** Mocked values the validator refuses. */
  refusals: string[];
}

async function runShape({title, kind, slow, options = [], ...shapes}: GeneratedMockCase, name: 'static' | 'value', found: Found) {
  const {mock, runType} = shapes[name]();
  expect(runType.kind, title).toBe(RunTypeKind[kind]);
  const validate = validatorOf(runType.id);
  for (const given of [{}, ...options] as Partial<MockOptions>[]) {
    for (const seed of slow ? SLOW_SEEDS : SEEDS) {
      const at = `${name}, seed ${seed}, ${inspect(given)}`;
      const {value, failed, text} = await outcome(() => mock({mock: {...given, seed}}));
      expect((await outcome(() => mock({mock: {...given, seed}, values: {}}))).text, `${title} (${at}): the same again`).toBe(
        text
      );
      const asked = Object.keys(given).length > 0 && OPTION_ERROR.test(text);
      if (failed && !asked) found.errors.push(`${at}: ${text}`);
      // With `nonDataTypes` a value may hold what the validator refuses.
      if (!failed && validate && !given.nonDataTypes && !validate(value)) found.refusals.push(`${at}: ${text}`);
    }
  }
}

import {expect} from 'vitest';
import {
  isParseValidationError,
  PARSE_VALIDATION_ERROR_PREFIX,
  type ParseFn,
  type RestoreFromJsonFn,
  type ValidateFn,
} from '@mionjs/run-types';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';

export function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, validate: ValidateFn<T>): ParseFn<T> {
  return (input: unknown) => {
    const restored = restore(deepCloneForRoundTrip(input));
    if (!validate(restored)) throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
    return restored;
  };
}

type ParseOutcome = {kind: 'ok'; value: unknown} | {kind: 'validation'} | {kind: 'throw'; ctor: unknown; message: string};

function runParse(fn: (value: unknown) => unknown, input: unknown): ParseOutcome {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (isParseValidationError(err)) return {kind: 'validation'};
    if (err instanceof Error) return {kind: 'throw', ctor: err.constructor, message: err.message};
    return {kind: 'throw', ctor: typeof err, message: String(err)};
  }
}

export function assertParseMatchesOracle<T>(
  parseFn: ParseFn<T>,
  oracleFn: ParseFn<T>,
  input: unknown,
  options?: {allowInputMutation?: boolean}
): void {
  const snapshot = options?.allowInputMutation ? undefined : deepCloneForRoundTrip(input);
  const actual = runParse(parseFn, input);
  const expected = runParse(oracleFn, input);

  if (!options?.allowInputMutation) {
    expect(input).toEqual(snapshot);
  }

  expect(actual.kind).toBe(expected.kind);
  if (actual.kind === 'ok' && expected.kind === 'ok') {
    expect(actual.value).toEqual(expected.value);
  } else if (actual.kind === 'throw' && expected.kind === 'throw') {
    expect(actual.ctor).toBe(expected.ctor);
    expect(actual.message).toBe(expected.message);
  }
}

export function expectValidationError(fn: (v: unknown) => unknown, input: unknown, expected?: string): void {
  try {
    fn(input);
    expect.unreachable(`expected parse validation error (${expected ?? ''}) for ${String(input)}`);
  } catch (err) {
    expect(err).toBeInstanceOf(Error);
    expect(isParseValidationError(err)).toBe(true);
    if (expected !== undefined) {
      expect((err as Error).message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: ${expected}`);
    }
  }
}

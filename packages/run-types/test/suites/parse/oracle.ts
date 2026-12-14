import {expect} from 'vitest';
import {isParseValidationError, PARSE_VALIDATION_ERROR_PREFIX, type ParseFn} from '@mionjs/run-types';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';

// `restore` returns `T`, not `DataOnly<T>`: a mapped type in a generic body does not compile under --strict
// (generic-mapped-type-in-generic-body). Widening it to `unknown` instead turns a native `null` into `undefined`.
export function createReferenceParse<T>(
  restore: (value: unknown) => T,
  validate: (value: unknown) => boolean
): (input: unknown) => T {
  return (input: unknown) => {
    let restored: T;
    try {
      restored = restore(deepCloneForRoundTrip(input));
    } catch (err) {
      // scriptc enforces restore's typed return boundary on invalid inputs before validate can run.
      if (err instanceof TypeError && /^expected /.test(err.message)) {
        throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
      }
      throw err;
    }
    if (!validate(restored)) throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
    return restored;
  };
}

export type ParseOutcome = {kind: 'ok'; value: unknown} | {kind: 'validation'} | {kind: 'throw'; ctor: unknown; message: string};

export function runParse(fn: (value: unknown) => unknown, input: unknown): ParseOutcome {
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
  const snapshot = deepCloneForRoundTrip(input);
  const actual = runParse(parseFn, input);
  const expected = runParse(oracleFn, snapshot);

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

export function expectValidationError<I = unknown>(fn: (v: I) => unknown, input: I, expected?: string): void {
  try {
    fn(input);
    expect.unreachable(`expected parse validation error (${expected ?? ''})`);
  } catch (err) {
    expect(err instanceof Error).toBe(true);
    expect(isParseValidationError(err)).toBe(true);
    const message = (err as Error).message;
    expect(message, 'the parse error has no path').toMatch(/ at \$/);
    if (expected === undefined) return;
    expect(message.startsWith(`${PARSE_VALIDATION_ERROR_PREFIX}: expected ${expected} at `), message).toBe(true);
  }
}

/** The reference parse may reject with no path: on Node its validate sees the whole value, natively its restore may name one. **/
export function expectOracleRejects<I = unknown>(fn: (v: I) => unknown, input: I): void {
  let caught: unknown;
  try {
    fn(input);
  } catch (err) {
    caught = err;
  }
  expect(isParseValidationError(caught), String(caught)).toBe(true);
}

export function expectThrowsTypeError(fn: () => unknown): void {
  let caught: unknown;
  try {
    fn();
    expect.unreachable('expected TypeError');
  } catch (err) {
    caught = err;
  }
  expect(caught instanceof TypeError).toBe(true);
}

export function encodeToWire<T>(encode: (v: T) => string | undefined, value: T): unknown {
  const json = encode(value);
  return json === undefined ? undefined : JSON.parse(json);
}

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

// `name`, not the constructor: a constructor read as a value runs dynamic in scriptc.
export type ParseOutcome<T> = {kind: 'ok'; value: T} | {kind: 'validation'} | {kind: 'throw'; name: string; message: string};

export function runParse<R>(fn: (value: unknown) => R, input: unknown): ParseOutcome<R> {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (isParseValidationError(err)) return {kind: 'validation'};
    if (err instanceof Error) return {kind: 'throw', name: err.name, message: err.message};
    return {kind: 'throw', name: typeof err, message: String(err)};
  }
}

// The parse fns are typed `=> T`, not `ParseFn<T>`: its `DataOnly<T>` return does not compile in a generic body
// (generic-mapped-type-in-generic-body).
export function assertParseMatchesOracle<T>(
  parseFn: (value: unknown) => T,
  oracleFn: (value: unknown) => T,
  input: unknown,
  options?: {allowInputMutation?: boolean}
): void {
  const snapshot = deepCloneForRoundTrip(input);
  const actual = runParse<T>(parseFn, input);
  const expected = runParse<T>(oracleFn, snapshot);

  if (!options?.allowInputMutation) {
    expect(input).toEqual(snapshot);
  }

  expect(actual.kind).toBe(expected.kind);
  if (actual.kind === 'ok' && expected.kind === 'ok') {
    expect(actual.value).toEqual(expected.value);
  } else if (actual.kind === 'throw' && expected.kind === 'throw') {
    expect(actual.name).toBe(expected.name);
    expect(actual.message).toBe(expected.message);
  }
}

// `I` comes from `fn` only: inferring it from `input` narrows a parse fn's `unknown` param, which scriptc adapts dynamically.
// The caught value is kept as `Error | undefined`: an `unknown` one runs the whole helper dynamic in scriptc.
export function expectValidationError<I, R>(fn: (v: I) => R, input: NoInfer<I>, expected?: string): void {
  let caught: Error | undefined;
  try {
    fn(input);
  } catch (err) {
    caught = err instanceof Error ? err : undefined;
  }
  expect(caught instanceof Error, `expected parse validation error (${expected ?? ''})`).toBe(true);
  expect(isParseValidationError(caught)).toBe(true);
  const message = caught?.message ?? '';
  expect(message, 'the parse error has no path').toMatch(/ at \$/);
  if (expected === undefined) return;
  expect(message.startsWith(`${PARSE_VALIDATION_ERROR_PREFIX}: expected ${expected} at `), message).toBe(true);
}

/** The reference parse may reject with no path: on Node its validate sees the whole value, natively its restore may name one. **/
export function expectOracleRejects<I, R>(fn: (v: I) => R, input: NoInfer<I>): void {
  let caught: Error | undefined;
  try {
    fn(input);
  } catch (err) {
    caught = err instanceof Error ? err : undefined;
  }
  expect(isParseValidationError(caught), String(caught)).toBe(true);
}

export function expectThrowsTypeError<R>(fn: () => R): void {
  let caught: Error | undefined;
  try {
    fn();
  } catch (err) {
    caught = err instanceof Error ? err : undefined;
  }
  expect(caught instanceof TypeError, 'expected TypeError').toBe(true);
}

export function encodeToWire<T>(encode: (v: T) => string | undefined, value: T): unknown {
  const json = encode(value);
  return json === undefined ? undefined : JSON.parse(json);
}

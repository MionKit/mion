import {expect} from 'vitest';
import {
  SerializationError,
  ValidationError,
  type GetValidationErrorsFn,
  type ParseFn,
  type RestoreFromJsonFn,
  type RTValidationError,
  type RTValidationErrorPathSegment,
} from '@mionjs/run-types';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';

function valueAtPath(root: unknown, path: readonly RTValidationErrorPathSegment[]): unknown {
  let current: unknown = root;
  for (const segment of path) {
    if (current === null || current === undefined) return undefined;
    if (typeof segment === 'number' || typeof segment === 'string') {
      current = (current as Record<PropertyKey, unknown>)[segment];
    } else if (current instanceof Map) {
      let index = 0;
      let found: unknown = undefined;
      for (const [k, v] of current.entries()) {
        if (index === segment.key) {
          found = segment.failed === 'mapKey' ? k : v;
          break;
        }
        index++;
      }
      current = found;
    } else if (current instanceof Set) {
      let index = 0;
      let found: unknown = undefined;
      for (const item of current.values()) {
        if (index === segment.key) {
          found = item;
          break;
        }
        index++;
      }
      current = found;
    } else {
      return undefined;
    }
  }
  return current;
}

/** True for value/format/unknown-key failures; false for wire/literal/enum mismatches. **/
function isValidationRuleError(error: RTValidationError, restoredValue: unknown): boolean {
  // Format, contains, patternProperties, and propertyNames all attach `format`.
  if (error.format !== undefined) return true;
  // `checkUnknowns` reports undeclared keys as `expected: 'never'`.
  if (error.expected === 'never' && error.path.length > 0) return true;
  // `numberMode` rejects NaN / ±Infinity on an existing number.
  if (error.expected === 'number') return typeof valueAtPath(restoredValue, error.path) === 'number';
  // Pattern mismatch on a string (non-strings fail wire type).
  if (error.expected === 'templateLiteral') return typeof valueAtPath(restoredValue, error.path) === 'string';
  return false;
}

export function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, getErrors: GetValidationErrorsFn): ParseFn<T> {
  return (input: unknown) => {
    const cloned = deepCloneForRoundTrip(input);
    let restored: ReturnType<RestoreFromJsonFn<T>>;
    try {
      restored = restore(cloned);
    } catch (err) {
      if (err instanceof SerializationError) throw err;
      throw new SerializationError([], err instanceof Error ? err.message : String(err));
    }
    const errors = getErrors(restored);
    if (errors.length === 0) return restored;
    const serializationErr = errors.find((err) => !isValidationRuleError(err, restored));
    if (serializationErr) {
      throw new SerializationError(serializationErr.path, serializationErr.expected);
    }
    throw new ValidationError(errors);
  };
}

type ParseOutcome =
  | {kind: 'ok'; value: unknown}
  | {kind: 'serialization'; error: SerializationError}
  | {kind: 'validation'; error: ValidationError};

function runParse(fn: (value: unknown) => unknown, input: unknown): ParseOutcome {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (err instanceof SerializationError) return {kind: 'serialization', error: err};
    if (err instanceof ValidationError) return {kind: 'validation', error: err};
    throw err;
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
  } else if (actual.kind === 'serialization' && expected.kind === 'serialization') {
    expect(actual.error.path).toEqual(expected.error.path);
    expect(actual.error.expected).toBe(expected.error.expected);
  } else if (actual.kind === 'validation' && expected.kind === 'validation') {
    expect(actual.error.errors).toEqual(expected.error.errors);
  }
}

export function expectSerializationError(fn: (v: unknown) => unknown, input: unknown, expected: string): void {
  try {
    fn(input);
    expect.unreachable(`expected SerializationError(${expected}) for ${String(input)}`);
  } catch (err) {
    expect(err).toBeInstanceOf(SerializationError);
    const ser = err as SerializationError;
    expect(ser.path).toEqual([]);
    expect(ser.expected).toBe(expected);
  }
}

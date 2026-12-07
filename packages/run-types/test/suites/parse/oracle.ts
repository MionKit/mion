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
    } else if (Array.isArray(current)) {
      const entry = current[segment.key];
      current =
        segment.failed === 'mapKey' || segment.failed === 'mapValue'
          ? Array.isArray(entry)
            ? entry[segment.failed === 'mapKey' ? 0 : 1]
            : undefined
          : entry;
    } else {
      return undefined;
    }
  }
  return current;
}

/** True for value/format/unknown-key failures; false for wire/literal/enum mismatches. **/
function isValidationRuleError(error: RTValidationError, rawInput: unknown, restoredValue: unknown): boolean {
  // contains, patternProperties, and propertyNames also attach `format`.
  if (error.format !== undefined) return true;
  // `checkUnknowns` reports undeclared keys as `expected: 'never'`.
  if (error.expected === 'never' && error.path.length > 0) return true;
  // `numberMode` rejects NaN / ±Infinity.
  if (error.expected === 'number') return typeof valueAtPath(restoredValue, error.path) === 'number';
  if (error.expected === 'templateLiteral') return typeof valueAtPath(restoredValue, error.path) === 'string';
  // Invalid Date or non-digit bigint.
  if (error.expected === 'date') {
    const restored = valueAtPath(restoredValue, error.path);
    return restored instanceof Date || typeof valueAtPath(rawInput, error.path) === 'string';
  }
  if (error.expected === 'bigint') {
    return typeof valueAtPath(rawInput, error.path) === 'string';
  }
  return false;
}

export function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, getErrors: GetValidationErrorsFn): ParseFn<T> {
  return (input: unknown) => {
    const cloned = deepCloneForRoundTrip(input);
    let restored: ReturnType<RestoreFromJsonFn<T>>;
    try {
      restored = restore(cloned);
    } catch (err) {
      if (err instanceof SerializationError || err instanceof ValidationError) throw err;
      const msg = err instanceof Error ? err.message : String(err);
      if (
        !msg.startsWith('[mion] Can not json decode union:') &&
        (typeof input === 'string' ||
          err instanceof RangeError ||
          (err instanceof TypeError && (err as {code?: string}).code === 'ERR_INVALID_URL'))
      ) {
        throw new ValidationError(msg);
      }
      throw new SerializationError(msg, err);
    }
    const errors = getErrors(restored);
    if (errors.length === 0) return restored;
    const serializationErr = errors.find((err) => !isValidationRuleError(err, input, restored));
    if (serializationErr) {
      throw new SerializationError(serializationErr.expected);
    }
    throw new ValidationError(errors[0]?.expected);
  };
}

type ParseOutcome = {kind: 'ok'; value: unknown} | {kind: 'serialization' | 'validation'};

function runParse(fn: (value: unknown) => unknown, input: unknown): ParseOutcome {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (err instanceof SerializationError) return {kind: 'serialization'};
    if (err instanceof ValidationError) return {kind: 'validation'};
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
  }
}

export function expectSerializationError(fn: (v: unknown) => unknown, input: unknown, expected: string): void {
  try {
    fn(input);
    expect.unreachable(`expected SerializationError(${expected}) for ${String(input)}`);
  } catch (err) {
    expect(err).toBeInstanceOf(SerializationError);
    expect((err as SerializationError).expected).toBe(expected);
  }
}

export function expectValidationError(fn: (v: unknown) => unknown, input: unknown, expected?: string): void {
  try {
    fn(input);
    expect.unreachable(`expected ValidationError(${expected ?? ''}) for ${String(input)}`);
  } catch (err) {
    expect(err).toBeInstanceOf(ValidationError);
    if (expected !== undefined) {
      expect((err as ValidationError).expected).toBe(expected);
    }
  }
}

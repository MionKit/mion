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

/** Deep-clones test inputs before `restore` so the reference oracle never mutates shared fixtures. **/
function cloneInput(value: unknown, seen = new WeakMap<object, unknown>()): unknown {
  if (value === null || typeof value !== 'object') return value;
  if (seen.has(value)) return seen.get(value);
  if (value instanceof Date) return new Date(value.getTime());
  if (value instanceof RegExp) return new RegExp(value.source, value.flags);
  if (Array.isArray(value)) {
    const out: unknown[] = [];
    seen.set(value, out);
    for (let i = 0; i < value.length; i++) out.push(cloneInput(value[i], seen));
    return out;
  }
  if (value instanceof Map) {
    const out = new Map<unknown, unknown>();
    seen.set(value, out);
    for (const [k, v] of value.entries()) out.set(cloneInput(k, seen), cloneInput(v, seen));
    return out;
  }
  if (value instanceof Set) {
    const out = new Set<unknown>();
    seen.set(value, out);
    for (const item of value.values()) out.add(cloneInput(item, seen));
    return out;
  }
  const out: Record<string, unknown> = {};
  seen.set(value, out);
  for (const key of Object.keys(value)) {
    out[key] = cloneInput((value as Record<string, unknown>)[key], seen);
  }
  return out;
}

/** Walks `root` along `path` to inspect the runtime value at a validation-error location. **/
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

/** Returns true when `error` represents a value/format/unknown-key constraint failure rather than a wire/literal/enum mismatch. **/
export function isValidationRuleError(error: RTValidationError, restoredValue: unknown): boolean {
  // Format constraints, contains, patternProperties, and propertyNames all attach `format`.
  if (error.format !== undefined) return true;
  // `checkUnknowns` emits `{expected: 'never'}` on undeclared object properties.
  if (error.expected === 'never' && error.path.length > 0) return true;
  // `numberMode` rejects NaN / ±Infinity when typeof is already 'number'.
  if (error.expected === 'number') return typeof valueAtPath(restoredValue, error.path) === 'number';
  // Template-literal regex mismatch on a value that is already a string.
  if (error.expected === 'templateLiteral') return typeof valueAtPath(restoredValue, error.path) === 'string';
  return false;
}

/** Reference oracle combining `restore` + `getErrors` into the two-category `parse` error contract. **/
export function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, getErrors: GetValidationErrorsFn): ParseFn<T> {
  return (input: unknown) => {
    const cloned = cloneInput(input);
    let restored: ReturnType<RestoreFromJsonFn<T>>;
    try {
      restored = restore(cloned);
    } catch (err) {
      if (err instanceof SerializationError) throw err;
      throw new SerializationError([], err instanceof Error ? err.message : String(err));
    }
    const errors = getErrors(restored);
    if (errors.length === 0) return restored;
    const first = errors[0]!;
    if (!isValidationRuleError(first, restored)) {
      throw new SerializationError(first.path, first.expected);
    }
    throw new ValidationError(errors);
  };
}

type ParseOutcome<T> =
  | {kind: 'ok'; value: T}
  | {kind: 'serialization'; error: SerializationError}
  | {kind: 'validation'; error: ValidationError};

function runParse<T>(fn: ParseFn<T>, input: unknown): ParseOutcome<ReturnType<ParseFn<T>>> {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (err instanceof SerializationError) return {kind: 'serialization', error: err};
    if (err instanceof ValidationError) return {kind: 'validation', error: err};
    throw err;
  }
}

/** Asserts that `parseFn(input)` matches `oracleFn(input)` across valid, SerializationError, and ValidationError outcomes,
 *  and that `parseFn` never mutates `input` under the default `clone` strategy. **/
export function assertParseMatchesOracle<T>(
  parseFn: ParseFn<T>,
  oracleFn: ParseFn<T>,
  input: unknown,
  options?: {allowInputMutation?: boolean}
): void {
  const snapshot = options?.allowInputMutation ? undefined : cloneInput(input);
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

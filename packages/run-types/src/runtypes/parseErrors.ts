// Error classes thrown by the `parse` function family: `SerializationError` fails fast on wire/shape/literal
// mismatches (carrying the failing path + expected token), while `ValidationError` collects format and constraint
// failures in the same `RTValidationError[]` shape `@mionjs/core` and `@mionjs/client` already consume.

import type {RTValidationError, RTValidationErrorPathSegment} from '../createRTFunctions.ts';

function formatPathSegment(segment: RTValidationErrorPathSegment, isFirst: boolean): string {
  if (typeof segment === 'number') return `[${segment}]`;
  if (typeof segment === 'string') return isFirst ? segment : `.${segment}`;
  const label = segment.failed ? `${segment.failed}[${segment.key}]` : `[${segment.key}]`;
  return isFirst ? label : `.${label}`;
}

function formatErrorPath(path: readonly RTValidationErrorPathSegment[]): string {
  if (path.length === 0) return '<root>';
  let out = '';
  for (let i = 0; i < path.length; i++) {
    out += formatPathSegment(path[i]!, i === 0);
  }
  return out;
}

function formatSerializationMessage(path: readonly RTValidationErrorPathSegment[], expected: string): string {
  return `Serialization error at ${formatErrorPath(path)}: expected ${expected}`;
}

function formatValidationMessage(errors: readonly RTValidationError[]): string {
  if (errors.length === 0) return 'Validation failed';
  const first = errors[0]!;
  const suffix = errors.length > 1 ? ` (+${errors.length - 1} more)` : '';
  return `Validation error at ${formatErrorPath(first.path)}: expected ${first.expected}${suffix}`;
}

/** Thrown fail-fast by `parse` on the first wire-type, structural, literal, or enum mismatch. **/
export class SerializationError extends Error {
  readonly path: RTValidationErrorPathSegment[];
  readonly expected: string;

  constructor(path: RTValidationErrorPathSegment[], expected: string) {
    super(formatSerializationMessage(path, expected));
    this.name = 'SerializationError';
    this.path = path;
    this.expected = expected;
  }

  /** Appends a parent key/index while unwinding from a nested `parse` call; reversed once at the root. **/
  pushPath(segment: RTValidationErrorPathSegment): this {
    this.path.push(segment);
    return this;
  }

  /** Reverses the unwound path segments into root-to-leaf order and refreshes `message`. **/
  finalizePath(): this {
    if (this.path.length > 1) this.path.reverse();
    this.message = formatSerializationMessage(this.path, this.expected);
    return this;
  }
}

/** Thrown by `parse` when wire decoding succeeded but one or more value/format constraints failed. **/
export class ValidationError extends Error {
  readonly errors: RTValidationError[];

  constructor(errors: RTValidationError[]) {
    super(formatValidationMessage(errors));
    this.name = 'ValidationError';
    this.errors = errors;
  }
}

// `ValidationError` reuses `RTValidationError[]` so `@mionjs/core` and `@mionjs/client` consume it directly.

import type {RTValidationError, RTValidationErrorPathSegment} from '../createRTFunctions.ts';
import {formatCircularPath} from './circular.ts';

function formatErrorPath(path: readonly RTValidationErrorPathSegment[]): string {
  return formatCircularPath(
    path.map((segment) =>
      typeof segment === 'object' ? (segment.failed ? `${segment.failed}[${segment.key}]` : segment.key) : segment
    )
  );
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

/** Fail-fast error on the first wire, shape, literal, or enum mismatch. **/
export class SerializationError extends Error {
  readonly path: RTValidationErrorPathSegment[];
  readonly expected: string;

  constructor(path: RTValidationErrorPathSegment[], expected: string) {
    super(formatSerializationMessage(path, expected));
    this.name = 'SerializationError';
    this.path = path;
    this.expected = expected;
  }

  /** Pushes parent segments bottom-up during unwind; reversed once by `finalizePath`. **/
  pushPath(segment: RTValidationErrorPathSegment): this {
    this.path.push(segment);
    return this;
  }

  finalizePath(): this {
    if (this.path.length > 1) this.path.reverse();
    this.message = formatSerializationMessage(this.path, this.expected);
    return this;
  }
}

/** Thrown when wire decoding succeeded but value or format constraints failed. **/
export class ValidationError extends Error {
  readonly errors: RTValidationError[];

  constructor(errors: RTValidationError[]) {
    super(formatValidationMessage(errors));
    this.name = 'ValidationError';
    this.errors = errors;
  }
}

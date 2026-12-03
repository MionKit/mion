/* ########
 * 2026 ma-jerez
 * Author: Ma-jerez
 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// The types an `emitMode: 'static'` build's modules import. Types only: a static module calls no run-types code.

export type {
  RTPathSegment,
  RTValidationError,
  RTValidationErrorPathSegment,
  TypeFormatError,
} from '../runtypes/validationErrors.ts';

/** A JSON value, the result type of a static `jsonSchema` function. */
export type JsonSchema = string | number | boolean | null | JsonSchema[] | {[key: string]: JsonSchema};

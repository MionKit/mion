/* ########
 * 2026 ma-jerez
 * Author: Ma-jerez
 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Leaf file, no imports: the static entry re-exports these types and its whole import closure type checks
// under the strictest flags.

/** Path segment for a Map / Set entry. `key` is the entry's iteration index: a Map/Set entry has no
 *  serialisable address of its own (keys/items can be objects, symbols or null), so the position is
 *  the only universal pointer, and a number is what Standard Schema's `getDotPath` can read.
 *  `failed` marks which side of the entry tripped. A valid Standard Schema `PathSegment` (it has
 *  `key: PropertyKey`); the extra `failed` is ignored by spec consumers. **/
export interface RTPathSegment {
  key: number;
  failed?: 'mapKey' | 'mapValue' | 'setKey';
}

/** One segment of a RTValidationError path: an object key (`string`), an array
 *  / tuple index (`number`), or a Map / Set entry (`RTPathSegment`). Every form
 *  is `PropertyKey | {key: PropertyKey}`, so a path is already a valid Standard
 *  Schema `path` with no transformation. **/
export type RTValidationErrorPathSegment = string | number | RTPathSegment;

/** Format-specific error detail attached to a RTValidationError when a TypeFormat constraint
 *  (pattern, length, version, …) fails. `name` is the format name (e.g. 'stringFormat', 'uuid');
 *  `formatPath` locates the failing param; `val` is the param value/marker.
 *
 *  `createGetValidationErrorsFn<T>()` returns the narrowed union for `T` (see `FormatErrorsOf`), so
 *  `switch (format.name)` narrows `errorType` per format; the bare `TypeFormatError` is the wide
 *  shape every consumer accepts. **/
export interface TypeFormatError<Name extends string = string, Mode extends string = string> {
  name: Name;
  val: RTValidationErrorPathSegment | boolean | bigint | (RTValidationErrorPathSegment | boolean | bigint)[];
  formatPath: (string | number)[];
  /** WHICH way the format failed, for a format with more than one (a card number can be the wrong
   *  shape, carry a broken checksum, or belong to a network the field does not take). Formats with a
   *  single failure mode leave it unset. Always a stable string the format documents
   *  (`CreditCardErrorType`, `EmailErrorType`, `DomainErrorType`, `IpErrorType`), so a consumer can
   *  switch on it: `formatPath` locates the failing param, this names the mode. */
  errorType?: Mode;
  /** Echoed from the number format's `isCurrency`, presentation only: a renderer can show the bound as money. */
  isCurrency?: boolean;
}

/** One validation error. `Format` is the typed format detail (see
 *  `FormatErrorsOf<T>`); the bare `RTValidationError` is the wide shape, which
 *  every narrowed one assigns to. **/
export interface RTValidationError<Format extends TypeFormatError = TypeFormatError> {
  path: RTValidationErrorPathSegment[];
  expected: string;
  /** Present when a TypeFormat constraint failed (emitted via formatErr). */
  format?: Format;
}

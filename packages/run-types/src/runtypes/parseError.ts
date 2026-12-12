// The parse error every compiled parser and decoder throws on input that contradicts its type, the same on Node and scriptc.
// A plain Error tagged by its message prefix: `rt-parse-validation-error: expected <type> at <path>, got <kind>`.

export const PARSE_VALIDATION_ERROR_PREFIX = 'rt-parse-validation-error';

/** A JSON value's kind, in the words scriptc's typed `JSON.parse` prints as `got`. **/
export type JsonKind =
  | 'object'
  | 'array'
  | 'string'
  | 'number'
  | 'boolean'
  | 'null'
  | 'undefined'
  | 'bigint'
  | 'symbol'
  | 'function';

export function isParseValidationError(err: unknown): err is Error {
  return err instanceof Error && err.message.startsWith(PARSE_VALIDATION_ERROR_PREFIX);
}

/** The parse error: `expected` names the type at `path`, `got` the value's kind; `cause` keeps scriptc's own error. **/
export function parseError(expected?: string, path?: string, got?: string, cause?: unknown): Error {
  const err = new Error(parseMessage(expected, path, got));
  if (cause !== undefined) err.cause = cause;
  return err;
}

function parseMessage(expected?: string, path?: string, got?: string): string {
  let detail = expected ? `expected ${expected}` : '';
  if (path) detail += `${detail ? ' ' : ''}at ${path}`;
  if (got) detail += `${detail ? ', ' : ''}got ${got}`;
  return detail ? `${PARSE_VALIDATION_ERROR_PREFIX}: ${detail}` : PARSE_VALIDATION_ERROR_PREFIX;
}

export function kindOf(v: unknown): JsonKind {
  if (v === null) return 'null';
  if (Array.isArray(v)) return 'array';
  return typeof v;
}

// scriptc 0.5.1's TypeError text from a typed `JSON.parse(s) as W`; parseFailureFromScriptc pins it against real output.
const SCRIPTC_SHAPE_ERROR = /^expected (.+?) at (\$.*), got ([a-z]+)$/;
const FIXED_LENGTH_ARRAY = /^array of length \d+$/;
// A loose root's checked cast names the decoded type, so a Map or Set slot reads `map<K,V>` / `set<T>`.
const COLLECTION = /^(map|set)<.*>$/;
// The parse error's own message split back into expected / path / got, each optional.
const OWN_MESSAGE = /^rt-parse-validation-error(?:: (?:expected (.+?))?(?: ?at (\$.*?))?(?:,? ?got ([a-z]+))?)?$/;

/** Turns scriptc's typed `JSON.parse` TypeError into the parse error, worded like the Node parser's. **/
export function invalidShape(err: unknown): Error {
  const message = err instanceof Error ? err.message : String(err);
  const match = SCRIPTC_SHAPE_ERROR.exec(message);
  if (!match) return parseError(message, undefined, undefined, err);
  return parseError(nodeExpectedWord(match[1]!), match[2], match[3], err);
}

// scriptc names an optional slot `T | undefined` and a union `a | b`; the Node parser says `T` and `union`.
function nodeExpectedWord(expected: string): string {
  if (FIXED_LENGTH_ARRAY.test(expected)) return 'tuple';
  const collection = COLLECTION.exec(expected);
  if (collection) return collection[1]!;
  const members = expected.split(' | ').filter((member) => member !== 'undefined');
  if (members.length === 0) return 'undefined';
  if (members.length === 1) return members[0]!;
  return 'union';
}

/** Prefixes a nested parse error's path with where its parent read it (unknown: no path), anything else unchanged. **/
export function atPath(err: unknown, parentPath: string | undefined): unknown {
  let parseErr: Error;
  if (isParseValidationError(err)) parseErr = err;
  // Under scriptc a nested typed read throws the raw shape TypeError; other errors (e.g. `new URL`) pass through.
  // `instanceof Error`, not `TypeError`: scriptc types the plain Error check, the subclass one goes dynamic.
  else if (err instanceof Error && SCRIPTC_SHAPE_ERROR.test(err.message)) parseErr = invalidShape(err);
  else return err;
  const match = OWN_MESSAGE.exec(parseErr.message);
  if (!match) return parseErr;
  const path = parentPath === undefined ? undefined : parentPath + (match[2] ?? '$').slice(1);
  // Rewrites the one error in place: a new Error per nesting level would capture a stack trace each time.
  parseErr.message = parseMessage(match[1], path, match[3]);
  return parseErr;
}

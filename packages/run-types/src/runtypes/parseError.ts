// The parse error every compiled parser and decoder throws on input that contradicts its type, the same on Node and scriptc.
// A plain Error tagged by its message prefix: `rt-parse-validation-error: expected <type> at <path>, got <kind>`.

import type {JsonKind} from './types.ts';

export const PARSE_VALIDATION_ERROR_PREFIX = 'rt-parse-validation-error';

export function isParseValidationError(err: unknown): err is Error {
  return err instanceof Error && err.message.startsWith(PARSE_VALIDATION_ERROR_PREFIX);
}

// The latest parse error's parts. An unwind meets the same error at every level, so atPath reads them back instead
// of re-reading a message that grows with the depth. `lastTail` is the path after its `$`.
let lastErr: Error | undefined;
let lastExpected: string | undefined;
let lastTail: string | undefined;
let lastGot: string | undefined;

/** The parse error: `expected` names the type at `path`, `got` the value's kind; `cause` keeps scriptc's own error. **/
export function parseError(expected?: string, path?: string, got?: string, cause?: unknown): Error {
  const err = new Error(parseMessage(expected, path, got));
  if (cause !== undefined) err.cause = cause;
  remember(err, expected, path === undefined ? undefined : path.slice(1), got);
  return err;
}

function remember(err: Error, expected: string | undefined, tail: string | undefined, got: string | undefined): void {
  lastErr = err;
  lastExpected = expected;
  lastTail = tail;
  lastGot = got;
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
// A loose root's checked cast names the decoded type, so a Map or Set slot reads `map<K,V>` / `set<T>`: its wire is an
// array, the word the Node parser uses.
const COLLECTION = /^(map|set)<.*>$/;
// The parse error's own message split back into expected / path / got, each optional.
const OWN_MESSAGE = /^rt-parse-validation-error(?:: (?:expected (.+?))?(?: ?at (\$.*?))?(?:,? ?got ([a-z]+))?)?$/;

/** Turns scriptc's typed `JSON.parse` TypeError into the parse error, worded like the Node parser's. **/
export function invalidShape(err: unknown): Error {
  const message = err instanceof Error ? err.message : String(err);
  const match = SCRIPTC_SHAPE_ERROR.exec(message);
  if (match) return parseError(nodeExpectedWord(match[1]!), match[2], match[3], err);
  // Another wording is kept as it is, so a scriptc text change still reads.
  const unknownShape = new Error(`${PARSE_VALIDATION_ERROR_PREFIX}: ${message}`);
  unknownShape.cause = err;
  remember(unknownShape, undefined, undefined, undefined);
  return unknownShape;
}

// scriptc names an optional slot `T | undefined` and a union `a | b`; the Node parser says `T` and `union`.
function nodeExpectedWord(expected: string): string {
  if (FIXED_LENGTH_ARRAY.test(expected)) return 'tuple';
  if (COLLECTION.test(expected)) return 'array';
  const members = expected.split(' | ').filter((member) => member !== 'undefined');
  if (members.length === 0) return 'undefined';
  if (members.length === 1) return members[0]!;
  return 'union';
}

/** Prefixes a nested parse error's path with where its parent read it, anything else unchanged. A parent with no known
 * path (`undefined`) or a child error with none leaves the error without one. **/
export function atPath(err: unknown, parentPath: string | undefined): unknown {
  if (err !== lastErr) {
    if (isParseValidationError(err)) {
      const match = OWN_MESSAGE.exec(err.message);
      if (!match) return err;
      remember(err, match[1], match[2]?.slice(1), match[3]);
    } else if (err instanceof Error && SCRIPTC_SHAPE_ERROR.test(err.message)) {
      // Under scriptc a nested typed read throws the raw shape TypeError; other errors (e.g. `new URL`) pass through.
      // `instanceof Error`, not `TypeError`: scriptc types the plain Error check, the subclass one goes dynamic.
      invalidShape(err);
    } else return err;
  }
  const parseErr = lastErr!;
  if (lastTail === undefined) return parseErr;
  if (parentPath === undefined) lastTail = undefined;
  else lastTail = parentPath.slice(1) + lastTail;
  // Rewrites the one error in place: a new Error per nesting level would capture a stack trace each time.
  parseErr.message = parseMessage(lastExpected, lastTail === undefined ? undefined : '$' + lastTail, lastGot);
  return parseErr;
}

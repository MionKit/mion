// TE5 wrong-shape rule: a JSON parser given valid wire with one spot turned into another JSON kind either returns or
// throws the parse error at that spot or one of its parents, never another error.
// Two exceptions: text put where a URL fits is the right kind, so `new URL` refuses it with its own error; and a
// fixed-length tuple whose rest list is no list throws the wire form error, which makes an outdated client resend.

import {isParseValidationError} from '@mionjs/run-types';

type Segment = string | number;

/** The parse error's path spelling: `$`, `.key`, `[i]`. **/
export function jsonPath(segments: Segment[]): string {
  return '$' + segments.map((segment) => (typeof segment === 'number' ? `[${segment}]` : `.${segment}`)).join('');
}

function collectSpots(value: unknown, at: Segment[], out: Segment[][]): void {
  out.push(at);
  if (Array.isArray(value)) value.forEach((item, i) => collectSpots(item, [...at, i], out));
  else if (value !== null && typeof value === 'object')
    for (const [key, item] of Object.entries(value)) collectSpots(item, [...at, key], out);
}

const WRONG_TEXT = 'x';

function otherKind(value: unknown): unknown {
  if (typeof value === 'string' || Array.isArray(value)) return 1;
  return WRONG_TEXT;
}

/** `new URL` refused the very text mutateWireKind wrote. **/
function isUrlRefusal(err: unknown): boolean {
  if (!(err instanceof TypeError)) return false;
  const {code, input} = err as {code?: unknown; input?: unknown};
  return code === 'ERR_INVALID_URL' && input === WRONG_TEXT;
}

const TUPLE_WIRE_ERROR = '[mion] Can not json decode tuple: not its fixed-length wire form';

/** Turns one rng-picked spot of a JSON document into another JSON kind; `lastList` when it was a list closing a list, as a rest list does. **/
export function mutateWireKind(wire: string, rng: () => number): {wire: string; path: string; lastList: boolean} | null {
  const root: unknown = JSON.parse(wire);
  const spots: Segment[][] = [];
  collectSpots(root, [], spots);
  const spot = spots[Math.floor(rng() * spots.length)];
  if (!spot) return null;
  if (spot.length === 0) return {wire: JSON.stringify(otherKind(root)), path: '$', lastList: false};
  let parent = root as Record<Segment, unknown>;
  for (const segment of spot.slice(0, -1)) parent = parent[segment] as Record<Segment, unknown>;
  const last = spot[spot.length - 1]!;
  const lastList = Array.isArray(parent) && last === parent.length - 1 && Array.isArray(parent[last]);
  parent[last] = otherKind(parent[last]);
  return {wire: JSON.stringify(root), path: jsonPath(spot), lastList};
}

// The path in `rt-parse-validation-error: expected <type> at <path>, got <kind>`.
// A key may hold a line break, so the path spans lines.
const ERROR_PATH = / at (\$.*?)(?:, got [a-z]+)?$/s;

function isAtOrAbove(errorPath: string, mutatedPath: string): boolean {
  if (errorPath === mutatedPath) return true;
  if (!mutatedPath.startsWith(errorPath)) return false;
  const next = mutatedPath[errorPath.length];
  return next === '.' || next === '[';
}

/** Null when `parse(wire)` returned, or threw the parse error at or above `mutatedPath` or one of the two exceptions. **/
export function wrongShapeViolation(
  parse: (wire: string) => unknown,
  wire: string,
  mutatedPath: string,
  lastList = false
): string | null {
  try {
    parse(wire);
    return null;
  } catch (err) {
    if (isUrlRefusal(err)) return null;
    if (lastList && err instanceof Error && err.message === TUPLE_WIRE_ERROR) return null;
    if (!isParseValidationError(err)) return `threw a non parse error: ${err instanceof Error ? err.message : String(err)}`;
    const errorPath = ERROR_PATH.exec(err.message)?.[1];
    if (errorPath === undefined) return `the parse error has no path: ${err.message}`;
    if (!isAtOrAbove(errorPath, mutatedPath)) return `error path ${errorPath} is not at or above ${mutatedPath}: ${err.message}`;
    return null;
  }
}

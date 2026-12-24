// Puts one object at two places of a value that hold the same type: `shared` at two unrelated places, `cycle` inside
// itself. The value still fits its type, so every function reaches the object twice.

import type {RunType} from '../../../src/runtypes/types.ts';
import type {RTValidationErrorPathSegment} from '../../../src/createRTFunctions.ts';
import {deepCopyValue} from '../cloning/extrasValue.ts';
import {atPath, collectUnknownKeyPositions, type UnknownKeyPosition} from '../value/unknownKeyPositions.ts';

export type Tie = 'shared' | 'cycle';

type Path = readonly RTValidationErrorPathSegment[];

/** Enough for every node of a mock, and a bound on the pairs of a wide one. **/
const MAX_POSITIONS = 60;

const sameSegment = (left: RTValidationErrorPathSegment, right: RTValidationErrorPathSegment): boolean =>
  typeof left === 'object' && typeof right === 'object' ? left.key === right.key && left.failed === right.failed : left === right;

const startsWith = (path: Path, prefix: Path): boolean =>
  prefix.length <= path.length && prefix.every((segment, i) => sameSegment(segment, path[i]));

/** A slot that takes an assignment: a Map or Set entry does not. **/
const isSlot = ({path}: UnknownKeyPosition): boolean => path.length > 0 && typeof path[path.length - 1] !== 'object';

/** A copy of `value` with one tie, or null when no two places hold the same type. **/
export function tieValue(runType: RunType, value: unknown, tie: Tie, rng: () => number): unknown {
  const positions = collectUnknownKeyPositions(runType, value).slice(0, MAX_POSITIONS);
  const pairs: [kept: Path, replaced: Path][] = [];
  for (const kept of positions) {
    for (const replaced of positions) {
      if (kept === replaced || kept.node !== replaced.node || !isSlot(replaced)) continue;
      const inside = startsWith(replaced.path, kept.path);
      if (tie === 'cycle' ? inside : !inside && !startsWith(kept.path, replaced.path)) pairs.push([kept.path, replaced.path]);
    }
  }
  if (pairs.length === 0) return null;
  const [kept, replaced] = pairs[Math.floor(rng() * pairs.length)];
  const copy = deepCopyValue(value);
  const parent = atPath(copy, replaced.slice(0, -1)) as Record<string | number, unknown>;
  parent[replaced[replaced.length - 1] as string | number] = atPath(copy, kept);
  return copy;
}

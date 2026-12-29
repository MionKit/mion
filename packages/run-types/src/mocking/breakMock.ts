// The `invalid` option: puts one wrong value into a finished mock, and the type's own validator says whether it is wrong.

import {isRegisteredInstance} from '../runtypes/classSerializerRegistry.ts';
import type {MockRandom} from './mockRandom.ts';

export type MockCheck = (value: unknown) => boolean;

/** Past this many tries only the whole value is tried again. **/
export const MAX_BREAK_TRIES = 1000;

const OTHER_VALUES: readonly unknown[] = ['rt-invalid', 1234.5, true, {rtInvalid: true}, [], null];

/** `mock` with one place replaced so that `accepts` refuses it; `mock` itself when nothing tried is refused.
 *  `leafProbability` sets how deep the place is: 0 the whole value, 1 a leaf. **/
export function breakMock(mock: unknown, accepts: MockCheck, leafProbability: number, random: MockRandom): unknown {
  const paths: (readonly string[])[] = [];
  const leaves: boolean[] = [];
  listPlaces(mock, [], [], paths, leaves);
  let tries = 0;
  while (paths.length > 0) {
    const lastTry = tries >= MAX_BREAK_TRIES;
    // The whole value is the first place until it was tried.
    if (lastTry && paths[0].length > 0) break;
    const at = lastTry ? 0 : pickPlace(paths, leaves, leafProbability, random);
    const path = paths[at];
    let place = mock;
    for (const key of path) place = (place as Record<string, unknown>)[key];
    const wrongValues: unknown[] = [wrongKind(place), ...OTHER_VALUES];
    const card = typeof place === 'string' ? wrongCard(place) : '';
    if (card !== '' && random.float() < 0.5) wrongValues.unshift(card);
    for (const wrong of wrongValues) {
      const broken = replaceAt(mock, path, 0, wrong);
      tries++;
      if (refuses(accepts, broken)) return broken;
    }
    paths.splice(at, 1);
    leaves.splice(at, 1);
  }
  return mock;
}

/** A value of another kind than `value`. **/
export function wrongKind(value: unknown): unknown {
  if (typeof value === 'number' || typeof value === 'bigint') return 'not-a-number';
  if (typeof value === 'boolean') return 'not-a-boolean';
  if (value === null) return 'not-null';
  if (typeof value !== 'object') return 123;
  return Array.isArray(value) ? 'not-an-array' : 'not-an-object';
}

/** A validator the user wrote may throw on a value it does not expect. **/
function refuses(accepts: MockCheck, value: unknown): boolean {
  try {
    return !accepts(value);
  } catch {
    return true;
  }
}

/** Lists the places of `value`, parents first: the path of each, and whether nothing is listed inside it. **/
function listPlaces(
  value: unknown,
  path: readonly string[],
  parents: readonly unknown[],
  paths: (readonly string[])[],
  leaves: boolean[]
): void {
  const keys = parents.includes(value) ? undefined : openKeys(value);
  paths.push(path);
  leaves.push(keys === undefined);
  if (keys === undefined) return;
  for (const key of keys) {
    listPlaces((value as Record<string, unknown>)[key], [...path, key], [...parents, value], paths, leaves);
  }
}

/** Only lists and plain objects are opened: a Date, Map, buffer, promise or registered class is replaced whole. **/
function openKeys(value: unknown): string[] | undefined {
  if (typeof value !== 'object' || value === null) return undefined;
  if (Array.isArray(value)) return Object.keys(value);
  // Reading the prototype or the constructor instead makes every class of a strict native program untyped.
  if (Object.prototype.toString.call(value) !== '[object Object]' || isRegisteredInstance(value)) return undefined;
  return Object.keys(value);
}

/** Picks a depth, then a place on it. At 0.5 each depth is as likely, below it the shallow ones are, above it the deep ones. **/
export function pickPlace(
  paths: readonly (readonly string[])[],
  leaves: readonly boolean[],
  leafProbability: number,
  random: MockRandom
): number {
  if (leafProbability <= 0) return 0;
  const leafPlaces: number[] = [];
  const placesAtDepth: number[] = [];
  for (let i = 0; i < paths.length; i++) {
    if (leaves[i]) leafPlaces.push(i);
    while (placesAtDepth.length <= paths[i].length) placesAtDepth.push(0);
    placesAtDepth[paths[i].length]++;
  }
  if (leafProbability >= 1) return leafPlaces.length > 0 ? leafPlaces[random.int(0, leafPlaces.length - 1)] : 0;
  const deepest = placesAtDepth.length - 1;
  if (deepest === 0) return 0;
  const weights: number[] = [];
  let total = 0;
  for (const path of paths) {
    const depth = path.length / deepest;
    const weight = ((1 - leafProbability) * (1 - depth) + leafProbability * depth) / placesAtDepth[path.length];
    weights.push(weight);
    total += weight;
  }
  let roll = random.float() * total;
  for (let i = 0; i < weights.length; i++) {
    roll -= weights[i];
    if (roll < 0) return i;
  }
  return weights.length - 1;
}

/** A card number with its last digit changed, which breaks its checksum; '' for any other text. **/
function wrongCard(text: string): string {
  if (!/^[\d -]{12,}$/.test(text)) return '';
  const last = text.search(/\d\D*$/);
  if (last < 0) return '';
  return text.slice(0, last) + String((Number(text[last]) + 1) % 10) + text.slice(last + 1);
}

/** Copies the way to the place, so the mock itself never changes. **/
function replaceAt(value: unknown, path: readonly string[], depth: number, replacement: unknown): unknown {
  if (depth === path.length) return replacement;
  const copy: unknown = Array.isArray(value) ? [...(value as unknown[])] : {...(value as Record<string, unknown>)};
  // Built here: outside-object computed writes make all scriptc class methods dynamic (computed-write-class-dispatch).
  const members = copy as Record<string, unknown>;
  members[path[depth]] = replaceAt(members[path[depth]], path, depth + 1, replacement);
  return copy;
}

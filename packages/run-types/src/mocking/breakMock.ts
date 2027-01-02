// The `invalid` option: puts one wrong value into a finished mock, checked by the type's own validator.

import {isRegisteredInstance} from '../runtypes/classSerializerRegistry.ts';
import type {MockRandom} from './mockRandom.ts';

export type MockCheck = (value: unknown) => boolean;

/** Past this many tries only the whole value is tried. **/
export const MAX_BREAK_TRIES = 1000;

export const OTHER_VALUES: readonly unknown[] = ['rt-invalid', 1234.5, true, {rtInvalid: true}, [], null];

/** Tried last, as the whole value: a union's list or object type may refuse one even when the mock drew another type. **/
export const LAST_VALUES: readonly unknown[] = [[0], ['x'], [null], [[0]], {key: 0}, {key: 'x'}, {key: null}];

/** Throws when nothing tried is refused. `leafProbability`: 0 breaks the whole value, 1 a leaf. **/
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
  for (const wrong of LAST_VALUES) if (refuses(accepts, wrong)) return wrong;
  throw new Error(
    'Cannot make an invalid mock: every value tried is valid for this type, as with `any`, `unknown` or a type for any JSON.'
  );
}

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

/** Parents first, so `value` itself is place 0. An empty list or object is no leaf. **/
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

/** A Date, Map or registered class is not opened, so it is replaced whole. **/
function openKeys(value: unknown): string[] | undefined {
  if (typeof value !== 'object' || value === null) return undefined;
  if (Array.isArray(value)) return Object.keys(value);
  // Reading the prototype or the constructor instead makes every class of a strict native program untyped.
  if (Object.prototype.toString.call(value) !== '[object Object]' || isRegisteredInstance(value)) return undefined;
  return Object.keys(value);
}

/** At 0.5 each depth is as likely, however many places it holds; lower favours shallow places, higher deep ones. **/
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

/** Another last digit breaks the card checksum; '' for a text that is no card number. **/
function wrongCard(text: string): string {
  if (!/^[\d -]{12,}$/.test(text)) return '';
  const last = text.search(/\d\D*$/);
  if (last < 0) return '';
  return text.slice(0, last) + String((Number(text[last]) + 1) % 10) + text.slice(last + 1);
}

/** Copies on the way down, so the mock itself never changes. **/
function replaceAt(value: unknown, path: readonly string[], depth: number, replacement: unknown): unknown {
  if (depth === path.length) return replacement;
  const copy: unknown = Array.isArray(value) ? [...(value as unknown[])] : {...(value as Record<string, unknown>)};
  // Built here: outside-object computed writes make all scriptc class methods dynamic (computed-write-class-dispatch).
  const members = copy as Record<string, unknown>;
  members[path[depth]] = replaceAt(members[path[depth]], path, depth + 1, replacement);
  return copy;
}

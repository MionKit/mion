// The `values` option: the check where it is read, and what the walker asks of it. Its type is in mockTypes.ts.

import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockAnswer, MockFieldContext, UserMocks} from './mockTypes.ts';
import {mockFromGenerator} from './generators/index.ts';
import {samplingError} from './samplingError.ts';

/** Throws for settings that no type takes. What needs the type is checked while mocking. **/
export function checkValues(part: unknown, path = 'values', above: unknown[] = []): void {
  if (part === undefined || typeof part === 'function') return;
  if (typeof part !== 'object' || part === null || part instanceof Date) {
    throw new Error(`Invalid mock values: \`${path}\` must be a function or settings, got ${textOf(part)}.`);
  }
  if (above.includes(part)) throw new Error(`Invalid mock values: \`${path}\` holds itself.`);
  above.push(part);
  for (const name of Object.keys(part)) {
    const setting = partOf(part, name);
    const place = `${path}.${name}`;
    const isLimit = name === 'min' || name === 'max';
    if (isLimit && typeof setting === 'number') checkLimit(setting, place);
    else if (isLimit && setting instanceof Date) checkLimit(setting.getTime(), place);
    else if (name === 'length' && typeof setting === 'number') checkCount(`Invalid mock values: \`${place}\``, setting);
    else checkValues(setting, place, above);
  }
  above.pop();
  const min = partOf(part, 'min');
  const max = partOf(part, 'max');
  if (typeof min === 'number' && typeof max === 'number' && min > max) throw limitsError(path, min, max);
  if (min instanceof Date && max instanceof Date && min.getTime() > max.getTime()) throw limitsError(path, min, max);
}

function checkLimit(limit: number, path: string): void {
  if (Number.isFinite(limit)) return;
  throw new Error(`Invalid mock values: \`${path}\` must be a finite number or a valid Date.`);
}

export function checkCount(name: string, count: number | undefined): void {
  if (count === undefined || (Number.isSafeInteger(count) && count >= 0)) return;
  throw new Error(`${name} must be a whole number, 0 or more, got ${count}.`);
}

function textOf(value: unknown): string {
  return typeof value === 'object' ? (value === null ? 'null' : 'a Date') : typeof value;
}

function limitText(limit: unknown): string {
  return limit instanceof Date ? limit.toISOString() : String(limit);
}

/** The part of `settings` under `name`, never an inherited one such as `toString`. **/
export function partOf(settings: unknown, name: string | number): unknown {
  if (typeof settings !== 'object' || settings === null || !Object.hasOwn(settings, name)) return undefined;
  return (settings as Record<string | number, unknown>)[name];
}

export function answerOf(ask: unknown, random: MockRandom): unknown {
  return (ask as MockAnswer<unknown>)(contextOf(random));
}

export function contextOf(random: MockRandom): MockFieldContext {
  return {random, generate: (name, params) => mockFromGenerator(name, params ?? {}, random)};
}

/** What generated code calls to refuse a part of `values`, which it names by where the part sits in them. **/
export function refusalsOf(values: unknown): Pick<UserMocks, 'limits' | 'length' | 'reached' | 'noData' | 'impossible'> {
  const placeOf = (settings: object): string => {
    const places = placesOf(values, 'values', (part) => part === settings);
    // A scriptc build copies settings where they become typed, so there the ones that ask for the same are meant.
    return (places.length > 0 ? places : placesOf(values, 'values', (part) => asksTheSame(part, settings))).join('` or `');
  };
  return {
    limits: (settings, min, max) => limitsError(placeOf(settings), min, max),
    length: (settings, least, most) => {
      const asked = settings.length ?? 0;
      const bounded = Math.max(least, Math.min(most, asked));
      if (asked !== bounded) throw lengthError(placeOf(settings), asked, bounded);
      return asked;
    },
    reached: (settings, count) => {
      if (settings.length !== undefined && settings.length !== count) throw countError(placeOf(settings), settings.length, count);
    },
    noData: (settings, name) => {
      throw noDataError(`${placeOf(settings)}.${name}`);
    },
    impossible: (kind) => {
      throw impossibleError(kind);
    },
  };
}

/** `values` as generated code reads them: a list as an object with its positions as keys, and no settings object in
 *  two places, so an error can tell where one sits. **/
export function plainValues<V>(values: V): V {
  return needsCopy(values, new Set()) ? (copyOf(values) as V) : values;
}

function isSettings(part: unknown): part is object {
  return typeof part === 'object' && part !== null && !(part instanceof Date);
}

function needsCopy(part: unknown, seen: Set<object>): boolean {
  if (!isSettings(part)) return false;
  if (Array.isArray(part) || seen.has(part)) return true;
  seen.add(part);
  return Object.keys(part).some((name) => needsCopy(partOf(part, name), seen));
}

function copyOf(part: unknown): unknown {
  if (!isSettings(part)) return part;
  const copy: Record<string, unknown> = {};
  for (const name of Object.keys(part)) copy[name] = copyOf(partOf(part, name));
  return copy;
}

function placesOf(part: unknown, path: string, isIt: (part: object) => boolean): string[] {
  if (!isSettings(part)) return [];
  const inside = Object.keys(part).flatMap((name) => placesOf(partOf(part, name), `${path}.${name}`, isIt));
  return isIt(part) ? [path, ...inside] : inside;
}

function asksTheSame(part: object, settings: object): boolean {
  const text = (of: object): string => ['min', 'max', 'length'].map((name) => limitText(partOf(of, name))).join();
  return text(part) === text(settings);
}

/** The type of `values` cannot tell a class that is no data, `Error` for one, from an object. **/
export function noDataError(path: string): Error {
  return new Error(`Cannot mock \`${path}\`: its type is no data.`);
}

/** For a type that no value can satisfy: an answer cannot help either. **/
export function impossibleError(kind: number): Error {
  return new Error(kind === RunTypeKind.never ? 'Cannot mock never type.' : 'Cannot mock this type: no value can satisfy it.');
}

export function limitsError(path: string, min: number | Date, max: number | Date): Error {
  return new Error(`Cannot mock \`${path}\`: its \`min\` ${limitText(min)} is above its \`max\` ${limitText(max)}.`);
}

export function lengthError(path: string, asked: number, bound: number): Error {
  const side = asked < bound ? 'least' : 'most';
  return new Error(`Cannot mock \`${path}\`: its \`length\` is ${asked}, but its type takes at ${side} ${bound} items.`);
}

export function countError(path: string, asked: number, reached: number): Error {
  return samplingError(`Cannot mock \`${path}\`: its \`length\` is ${asked}, but the rules of its type gave ${reached} items.`);
}

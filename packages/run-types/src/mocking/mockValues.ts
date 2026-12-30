// The `values` option: its check, and what generated mocks ask of it. Its type is in mockTypes.ts.

import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockFieldContext, UserMocks} from './mockTypes.ts';
import {mockFromGenerator} from './generators/index.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockSamplingError} from './mockRandomDraws-pure-fns.ts';
import type {SamplingError} from './mockRandomDraws-pure-fns.ts';

type Place = {path: string; asks: string; isSought: boolean};

/** Throws for settings that no type takes; what needs the type is checked while mocking.
 *  Copies them without inherited names, a list as an object keyed by position. No settings object then sits in two
 *  places, so an error can tell where one is. `places` gets each one, and whether it is the `sought` one. **/
export function readValues(part: unknown, path = 'values', above: unknown[] = [], places?: Place[], sought?: unknown): unknown {
  if (part === undefined || typeof part === 'function') return part;
  if (typeof part !== 'object' || part === null || part instanceof Date) {
    throw new Error(`Invalid mock values: \`${path}\` must be a function or settings, got ${textOf(part)}.`);
  }
  if (above.includes(part)) throw new Error(`Invalid mock values: \`${path}\` holds itself.`);
  const min = partOf(part, 'min');
  const max = partOf(part, 'max');
  if (places) places.push({path, asks: JSON.stringify([min, max, partOf(part, 'length')]), isSought: part === sought});
  above.push(part);
  const copy: Record<string, unknown> = {};
  for (const name of Object.keys(part)) {
    const setting = partOf(part, name);
    const place = `${path}.${name}`;
    const isLimit = name === 'min' || name === 'max';
    copy[name] = setting;
    if (isLimit && typeof setting === 'number') checkLimit(setting, place);
    else if (isLimit && setting instanceof Date) checkLimit(setting.getTime(), place);
    else if (name === 'length' && typeof setting === 'number') checkCount(`Invalid mock values: \`${place}\``, setting);
    else copy[name] = readValues(setting, place, above, places, sought);
  }
  above.pop();
  if (typeof min === 'number' && typeof max === 'number' && min > max) throw limitsError(path, String(min), String(max));
  if (min instanceof Date && max instanceof Date && min.getTime() > max.getTime())
    throw limitsError(path, min.toISOString(), max.toISOString());
  return copy;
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

/** The part of `settings` under `name`, never an inherited one such as `toString`. **/
function partOf(settings: unknown, name: string | number): unknown {
  if (typeof settings !== 'object' || settings === null || !Object.hasOwn(settings, name)) return undefined;
  return (settings as Record<string | number, unknown>)[name];
}

export function contextOf(random: MockRandom): MockFieldContext {
  return {random, generate: (name, params) => mockFromGenerator(name, params ?? {}, random)};
}

/** What a generated mock calls to refuse a part of `values`, which it names by where the part sits in them. **/
export function refusalsOf(values: unknown): Pick<UserMocks, 'limits' | 'length' | 'reached' | 'noData' | 'impossible'> {
  const placeOf = (settings: unknown): string => {
    const places: Place[] = [];
    const asked: Place[] = [];
    readValues(values, 'values', [], places, settings);
    readValues(settings, 'values', [], asked);
    const exact = places.filter((place) => place.isSought);
    // A scriptc build copies settings where they become typed, so there the ones that ask for the same are meant.
    const found = exact.length > 0 ? exact : places.filter((place) => place.asks === asked[0].asks);
    return found.map((place) => place.path).join('` or `');
  };
  return {
    limits: (settings, min, max) => limitsError(placeOf(settings), min, max),
    length: (settings, asked, least, most) => {
      const bounded = Math.max(least, Math.min(most, asked));
      if (asked !== bounded) throw lengthError(placeOf(settings), asked, bounded);
      return asked;
    },
    reached: (settings, asked, count) => {
      if (asked !== undefined && asked !== count) throw countError(placeOf(settings), asked, count);
    },
    noData: (settings, name) => {
      throw noDataError(`${placeOf(settings)}.${name}`);
    },
    impossible: (kind) => {
      throw impossibleError(kind);
    },
  };
}

/** The type of `values` cannot tell a class that is no data, `Error` for one, from an object. **/
function noDataError(path: string): Error {
  return new Error(`Cannot mock \`${path}\`: its type is no data.`);
}

/** For a type that no value can satisfy: an answer cannot help either. **/
export function impossibleError(kind: number): Error {
  return new Error(kind === RunTypeKind.never ? 'Cannot mock never type.' : 'Cannot mock this type: no value can satisfy it.');
}

function limitsError(path: string, min: string, max: string): Error {
  return new Error(`Cannot mock \`${path}\`: its \`min\` ${min} is above its \`max\` ${max}.`);
}

function lengthError(path: string, asked: number, bound: number): Error {
  const side = asked < bound ? 'least' : 'most';
  return new Error(`Cannot mock \`${path}\`: its \`length\` is ${asked}, but its type takes at ${side} ${bound} items.`);
}

function countError(path: string, asked: number, reached: number): Error {
  const samplingError = getRTUtils().getPureFn(mockSamplingError) as SamplingError;
  return samplingError(`Cannot mock \`${path}\`: its \`length\` is ${asked}, but the rules of its type gave ${reached} items.`);
}

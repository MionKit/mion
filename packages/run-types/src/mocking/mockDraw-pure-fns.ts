// The random draws of the mock generator, registered so generated mock functions and `MockRandom` run the same body.
// Each draws only through `random.float()`, the one place that reads the platform source live.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockBigintId,
  mockBooleanId,
  mockIntId,
  mockNumberId,
  mockStringId,
  mockSymbolId,
} from '../runtypes/pure-fn-ids.generated.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import type {MockRandom} from './mockRandom.ts';

type NumberDraw = (random: MockRandom, min?: number, max?: number) => number;
type BigintDraw = (random: MockRandom, min?: number, max?: number) => bigint;
type BooleanDraw = (random: MockRandom) => boolean;
type StringDraw = (random: MockRandom, length: number | undefined, allowedChars: string, disallowedChars?: string) => string;
type SymbolDraw = (random: MockRandom, name: string | undefined, length: number | undefined, charSet: string) => symbol;

/** Inclusive random integer in [min, max]. **/
export const mockInt = registerPureFnFactory(function () {
  return function _mock_int(random: MockRandom, min: number = 0, max: number = 10000): number {
    return Math.floor(random.float() * (max - min + 1)) + min;
  };
}, mockIntId);

export const mockNumber = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_number(random: MockRandom, min: number = 0, max: number = 10000): number {
    if (min > max) throw new Error('min cannot be greater than max');
    return int(random, min, max);
  };
}, mockNumberId);

export const mockBigint = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_bigint(random: MockRandom, min: number = 0, max: number = 10000): bigint {
    return BigInt(int(random, min, max));
  };
}, mockBigintId);

export const mockBoolean = registerPureFnFactory(function () {
  return function _mock_boolean(random: MockRandom): boolean {
    return random.float() < 0.5;
  };
}, mockBooleanId);

/** `length` defaults to a random 0..30. **/
export const mockString = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_string(
    random: MockRandom,
    length: number | undefined,
    allowedChars: string,
    disallowedChars: string = ''
  ): string {
    const len = length ?? int(random, 0, 30);
    if (allowedChars.length === 0) throw new Error('Can not generate random string as allowedChars cannot be empty');
    const allowedCharSet = allowedChars
      .split('')
      .filter((char) => !disallowedChars.includes(char))
      .join('');
    if (allowedCharSet.length === 0)
      throw new Error('Can not generate random string as allowedChars and disallowedChars are mutually exclusive');
    return Array.from({length: len}, () => allowedCharSet[int(random, 0, allowedCharSet.length - 1)]).join('');
  };
}, mockStringId);

export const mockSymbol = registerPureFnFactory(function (utl: RTUtils) {
  const string = utl.getPureFn(mockString) as StringDraw;
  return function _mock_symbol(
    random: MockRandom,
    name: string | undefined,
    length: number | undefined,
    charSet: string
  ): symbol {
    return Symbol(name ?? string(random, length, charSet));
  };
}, mockSymbolId);

// The doors `MockRandom` calls, looked up per call: an importer may load before the registrations above run.

export function drawInt(random: MockRandom, min?: number, max?: number): number {
  return (getRTUtils().getPureFn(mockInt) as NumberDraw)(random, min, max);
}

export function drawNumber(random: MockRandom, min?: number, max?: number): number {
  return (getRTUtils().getPureFn(mockNumber) as NumberDraw)(random, min, max);
}

export function drawBigint(random: MockRandom, min?: number, max?: number): bigint {
  return (getRTUtils().getPureFn(mockBigint) as BigintDraw)(random, min, max);
}

export function drawBoolean(random: MockRandom): boolean {
  return (getRTUtils().getPureFn(mockBoolean) as BooleanDraw)(random);
}

export function drawString(random: MockRandom, length: number | undefined, chars: string, disallowedChars?: string): string {
  return (getRTUtils().getPureFn(mockString) as StringDraw)(random, length, chars, disallowedChars);
}

export function drawSymbol(random: MockRandom, name: string | undefined, length: number | undefined, charSet: string): symbol {
  return (getRTUtils().getPureFn(mockSymbol) as SymbolDraw)(random, name, length, charSet);
}

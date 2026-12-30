// The draws that `MockRandom`, the generators and `values` call by hand. What only generated code calls is in the other
// draw files: nothing in the package imports those, so no app holds a body its types do not use.
// A draw goes only through `random.float()`, the one place that reads the platform source live.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockIntId,
  mockNumberId,
  mockBigintId,
  mockBooleanId,
  mockStringId,
  mockSymbolId,
  mockDateId,
  mockRegExpId,
  mockUuidV4Id,
  mockUuidV7Id,
  mockSamplingErrorId,
} from '../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import type {MockRandom} from './mockRandom.ts';

export type NumberDraw = (random: MockRandom, min?: number, max?: number) => number;
export type BigintDraw = (random: MockRandom, min?: number, max?: number) => bigint;
export type BooleanDraw = (random: MockRandom) => boolean;
export type StringDraw = (
  random: MockRandom,
  length: number | undefined,
  allowedChars: string,
  disallowedChars?: string
) => string;
export type SymbolDraw = (random: MockRandom, name: string | undefined, length: number | undefined, charSet: string) => symbol;
export type DateDraw = (random: MockRandom, minDate?: Date | number, maxDate?: Date | number) => Date;
export type RegExpDraw = (random: MockRandom, list: RegExp[]) => RegExp;
export type TextDraw = (random: MockRandom) => string;
export type SamplingError = (message: string) => Error;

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
    if (min > max) throw new Error('min cannot be greater than max');
    return BigInt(int(random, min, max));
  };
}, mockBigintId);

export const mockBoolean = registerPureFnFactory(function () {
  return function _mock_boolean(random: MockRandom): boolean {
    return random.float() < 0.5;
  };
}, mockBooleanId);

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

/** An omitted `maxDate` defaults to `now()`, which is fixed under a seed. **/
export const mockDate = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_date(random: MockRandom, minDate: Date | number = new Date(0), maxDate?: Date | number): Date {
    const min = typeof minDate === 'number' ? minDate : minDate.getTime();
    const max = maxDate === undefined ? random.now() : typeof maxDate === 'number' ? maxDate : maxDate.getTime();
    if (min > max) throw new Error('minDate cannot be greater than maxDate');
    return new Date(int(random, min, max));
  };
}, mockDateId);

export const mockRegExp = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_reg_exp(random: MockRandom, list: RegExp[]): RegExp {
    return list[int(random, 0, list.length - 1)] as RegExp;
  };
}, mockRegExpId);

/** Seeded runs never call `crypto`, so they repeat. **/
export const mockUuidV4 = registerPureFnFactory(function () {
  return function _mock_uuid_v4(random: MockRandom): string {
    if (!random.isSeeded) {
      try {
        return crypto.randomUUID();
      } catch {
        // A page served without https has none.
      }
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (char) => {
      const rand = (random.float() * 16) | 0;
      const value = char === 'x' ? rand : (rand & 0x3) | 0x8;
      return value.toString(16);
    });
  };
}, mockUuidV4Id);

/** Seeded, `now()` is fixed, so v7 mocks repeat. **/
export const mockUuidV7 = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_uuid_v7(random: MockRandom): string {
    // 32 hex nibbles: 48-bit ms timestamp (12) + version '7' (1) + rand_a (3) + variant nibble (1) + rand_b (15).
    const timeMs = random.isSeeded ? random.now() + int(random, 0, 0xffffff) : random.now();
    const timeHex = timeMs.toString(16).padStart(12, '0').slice(-12);
    const randHex = (count: number): string => {
      let out = '';
      for (let i = 0; i < count; i++) out += Math.floor(random.float() * 16).toString(16);
      return out;
    };
    const variant = ((Math.floor(random.float() * 16) & 0x3) | 0x8).toString(16);
    const full = timeHex + '7' + randHex(3) + variant + randHex(15);
    return `${full.slice(0, 8)}-${full.slice(8, 12)}-${full.slice(12, 16)}-${full.slice(16, 20)}-${full.slice(20, 32)}`;
  };
}, mockUuidV7Id);

/** No value found for a type that may have one: a union tries its next arm on it, and only on it. **/
export const mockSamplingError = registerPureFnFactory(function () {
  return function _mock_sampling_error(message: string): Error {
    const error = new Error(message);
    error.name = 'MockSamplingError';
    return error;
  };
}, mockSamplingErrorId);

// The draws of the value formats, registered so generated mock functions and the walker run the same body. What a format's
// params ask for is settled before the call: by Go for generated code, by the `mock*Format.ts` files for the walker.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  isMultipleOfId,
  mockBigintMultipleId,
  mockBigintRangeId,
  mockCardNumberId,
  mockCharsId,
  mockFloatId,
  mockIpId,
  mockMultipleId,
  mockPickId,
  mockUuidV4Id,
  mockUuidV7Id,
} from '../runtypes/pure-fn-ids.generated.ts';
import {cardNetworkRules, luhnCheckDigit} from '../formats/string/credit-card-pure-fns.ts';
import type {CardNetworkRules} from '../formats/string/credit-card-pure-fns.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import {mockInt} from './mockDraw-pure-fns.ts';
import type {NumberDraw} from './mockDraw-pure-fns.ts';
import type {MockRandom} from './mockRandom.ts';

export type Pick = (random: MockRandom, pool: readonly string[]) => string;
export type CharsDraw = (random: MockRandom, length: number, chars?: string) => string;
export type CardNumberDraw = (random: MockRandom, networks: readonly string[] | undefined, testCards?: boolean) => string;
export type IpDraw = (random: MockRandom, version: number, allowLocalHost: boolean, allowPort: boolean) => string;
export type FloatDraw = (random: MockRandom, min: number, max: number) => number;
export type IsMultipleOf = (value: number, step: number, tolerance?: number) => boolean;
export type Multiple = (
  value: number,
  step: number,
  min: number,
  above: number,
  max: number,
  below: number,
  tolerance?: number
) => number;
export type BigintRangeDraw = (random: MockRandom, min: bigint, max: bigint) => bigint;
export type BigintMultiple = (value: bigint, step: bigint, min: bigint | undefined, max: bigint | undefined) => bigint;

/** Even a pool of one costs a draw. **/
export const mockPick = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_pick(random: MockRandom, pool: readonly string[]): string {
    return pool[int(random, 0, pool.length - 1)]!;
  };
}, mockPickId);

/** Draws whole code points, so an astral char in the set is never split into a lone surrogate. **/
export const mockChars = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_chars(
    random: MockRandom,
    length: number,
    chars: string = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'
  ): string {
    const set = [...chars];
    let out = '';
    for (let i = 0; i < length; i++) out += set[int(random, 0, set.length - 1)]!;
    return out;
  };
}, mockCharsId);

/** Seeded runs never call `crypto`, keeping output deterministic. **/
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

/** Seeded derives the timestamp from the fixed `now()` plus a draw, so v7 mocks repeat. **/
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

/** Always plain digits: a number with no separator is valid whether or not the format declares any. The network table and
 *  the check digit are the format's own, so a mock cannot drift into cards its format rejects. **/
export const mockCardNumber = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const rules = (utl.getPureFn(cardNetworkRules) as () => CardNetworkRules)();
  const checkDigit = utl.getPureFn(luhnCheckDigit) as (body: string) => string;
  // The published gateway sandbox numbers: a gateway sandbox accepts nothing else.
  const TEST_CARDS: Record<string, readonly string[]> = {
    visa: ['4111111111111111', '4012888888881881', '4222222222222'],
    mastercard: ['5555555555554444', '5105105105105100', '2223003122003222'],
    amex: ['378282246310005', '371449635398431', '378734493671000'],
    discover: ['6011111111111117', '6011000990139424'],
    jcb: ['3530111333300000', '3566002020360505'],
    diners: ['30569309025904', '38520000023237'],
    unionpay: ['6200000000000005'],
    maestro: ['6759649826438453', '6304000000000000'],
  };
  return function _mock_card_number(random: MockRandom, networks: readonly string[] | undefined, testCards?: boolean): string {
    // No network named still draws a real one: a made-up prefix is a number no issuer could have handed out.
    const from = networks && networks.length > 0 ? networks : Object.keys(rules);
    const network = from[int(random, 0, from.length - 1)]!;
    if (testCards) {
      const cards = TEST_CARDS[network]!;
      return cards[int(random, 0, cards.length - 1)]!;
    }
    const rule = rules[network]!;
    const [low, high] = rule.prefixes[int(random, 0, rule.prefixes.length - 1)]!;
    const prefix = String(int(random, Number(low), Number(high))).padStart(low.length, '0');
    const length = rule.lengths[int(random, 0, rule.lengths.length - 1)]!;
    let body = prefix.slice(0, length - 1);
    while (body.length < length - 1) body += String(int(random, 0, 9));
    return body + checkDigit(body);
  };
}, mockCardNumberId);

/** `version` 4 or 6; any other draws one of the two. **/
export const mockIp = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_ip(random: MockRandom, version: number, allowLocalHost: boolean, allowPort: boolean): string {
    const port = (): string => String(int(random, 0, 65535));
    if (version === 4 || (version !== 6 && random.float() > 0.5)) {
      // The hostname is not an address, so a format that has not opted in must never see it in its mock pool.
      // It stays valid with a port: the allowPort parser splits the port off first.
      if (allowLocalHost && random.float() > 0.8) return allowPort ? `localhost:${port()}` : 'localhost';
      const address = Array.from({length: 4}, () => int(random, 0, 255)).join('.');
      return allowPort ? `${address}:${port()}` : address;
    }
    // The loopback ADDRESS needs no opt-in, and the allowPort v6 parser requires the bracketed `[addr]:port` form.
    if (random.float() > 0.8) {
      const loopback = random.float() > 0.5 ? '0:0:0:0:0:0:0:1' : '::1';
      return allowPort ? `[${loopback}]:${port()}` : loopback;
    }
    // Not `int(0, 0xffff)`: it reaches one more value and would change every seeded address.
    const address = Array.from({length: 8}, () => Math.floor(random.float() * 0xffff).toString(16)).join(':');
    return allowPort ? `[${address}]:${port()}` : address;
  };
}, mockIpId);

/** With `min` above `max` it draws from one down to the other. **/
export const mockFloat = registerPureFnFactory(function () {
  return function _mock_float(random: MockRandom, min: number, max: number): number {
    return min + random.float() * (max - min);
  };
}, mockFloatId);

// MIRROR of multipleOfCondition (ts-go-runtypes numeric/numberformat.go): mocks must accept what the validator accepts.
/** The default tolerance is above the rounding noise of `value / step`, far below a real miss. **/
export const isMultipleOf = registerPureFnFactory(function () {
  return function _is_multiple_of(value: number, step: number, tolerance: number = 4 * Number.EPSILON): boolean {
    if (Number.isInteger(step)) return value % step === 0;
    const quotient = value / step;
    return Math.abs(quotient - Math.round(quotient)) <= Math.abs(quotient) * tolerance;
  };
}, isMultipleOfId);

/** The multiple of `step` next to `value` that the four limits accept. **/
export const mockMultiple = registerPureFnFactory(function (utl: RTUtils) {
  const isMultiple = utl.getPureFn(isMultipleOf) as IsMultipleOf;
  // A fractional step does not multiply back exactly (`75 * 0.0001` is 0.007500000000000001); 15 digits clear it.
  const product = (count: number, step: number): number =>
    Number.isInteger(step) ? count * step : Number((count * step).toPrecision(15));
  // The walk down covers a step one rounding misses, and 0 is a multiple of all.
  const snap = (value: number, step: number, tolerance: number | undefined): number => {
    const quotient = Math.floor(value / step);
    if (Number.isInteger(step)) return quotient * step;
    for (let down = 0; down < 4; down++) {
      const candidate = product(quotient - down, step);
      if (isMultiple(candidate, step, tolerance)) return candidate;
    }
    return 0;
  };
  return function _mock_multiple(
    value: number,
    step: number,
    min: number,
    above: number,
    max: number,
    below: number,
    tolerance?: number
  ): number {
    const snapped = snap(value, step, tolerance);
    const isInside = (candidate: number): boolean =>
      candidate >= min && candidate > above && candidate <= max && candidate < below;
    if (isInside(snapped)) return snapped;
    const low = Math.floor(Math.max(min, above) / step);
    const high = Math.ceil(Math.min(max, below) / step);
    for (let i = 0; i < 8; i++) {
      // Four up from the lowest, then four down from the highest. `+ 0` turns -0 into 0.
      const candidate = product(i < 4 ? low + i : high - (i - 4), step) + 0;
      if (isInside(candidate) && isMultiple(candidate, step, tolerance)) return candidate;
    }
    return snapped;
  };
}, mockMultipleId);

/** One draw either way, spread over the whole range. **/
export const mockBigintRange = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const minSafe = BigInt(Number.MIN_SAFE_INTEGER);
  const maxSafe = BigInt(Number.MAX_SAFE_INTEGER);
  return function _mock_bigint_range(random: MockRandom, min: bigint, max: bigint): bigint {
    if (min >= minSafe && max <= maxSafe) return BigInt(int(random, Number(min), Number(max)));
    const fraction = BigInt(Math.floor(random.float() * 2 ** 53));
    return min > max ? min : min + (fraction * (max - min + 1n)) / 2n ** 53n;
  };
}, mockBigintRangeId);

/** The multiple of `step` next to `value` between the limits; an unset one is open. **/
export const mockBigintMultiple = registerPureFnFactory(function () {
  return function _mock_bigint_multiple(value: bigint, step: bigint, min: bigint | undefined, max: bigint | undefined): bigint {
    const snapped = (value / step) * step;
    const isInside = (candidate: bigint): boolean =>
      (min === undefined || candidate >= min) && (max === undefined || candidate <= max);
    if (isInside(snapped)) return snapped;
    if (isInside(snapped + step)) return snapped + step;
    return isInside(snapped - step) ? snapped - step : snapped;
  };
}, mockBigintMultipleId);

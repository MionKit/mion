// The draws of `MockRandom`, pinned: generated mock functions run the same registered helpers, and the walker comparison
// would not see a change made to both.

import {describe, it, expect} from 'vitest';
import {MockRandom} from '@mionjs/run-types/mocking';
import {mockKeyOrder, mockUnionArm} from '../../src/mocking/mockDraw-pure-fns.ts';
import type {UnionArm} from '../../src/mocking/mockDraw-pure-fns.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

const SEEDS = [1, 2, 42];

/** Three draws in a row per seed, then the next float, so an extra or a missing draw shows too. **/
function drawn(draw: (random: MockRandom) => unknown): string[] {
  return SEEDS.map((seed) => {
    const random = new MockRandom(seed);
    const values: string[] = [];
    for (let i = 0; i < 3; i++) {
      try {
        const value = draw(random);
        values.push(typeof value === 'string' ? JSON.stringify(value) : String(value));
      } catch (error) {
        values.push('throws ' + (error as Error).message);
      }
    }
    return values.join(' | ') + ' > ' + random.float();
  });
}

const CASES: Record<string, (random: MockRandom) => unknown> = {
  'int()': (random) => random.int(),
  'int(undefined, 5)': (random) => random.int(undefined, 5),
  'int(3)': (random) => random.int(3),
  'int(7, 7)': (random) => random.int(7, 7),
  'int(9, 2)': (random) => random.int(9, 2),
  'int(-10, 10)': (random) => random.int(-10, 10),
  'number()': (random) => random.number(),
  'number(undefined, 5)': (random) => random.number(undefined, 5),
  'number(3)': (random) => random.number(3),
  'number(7, 7)': (random) => random.number(7, 7),
  'number(9, 2)': (random) => random.number(9, 2),
  'number(20000)': (random) => random.number(20000),
  'bigint()': (random) => random.bigint(),
  'bigint(-3, 3)': (random) => random.bigint(-3, 3),
  'bigint(9, 2)': (random) => random.bigint(9, 2),
  'bigint(0.5, 2)': (random) => random.bigint(0.5, 2),
  'boolean()': (random) => random.boolean(),
  'string()': (random) => random.string(),
  'string(0)': (random) => random.string(0),
  'string(5)': (random) => random.string(5),
  'string(5, abc)': (random) => random.string(5, 'abc'),
  'string(3, one char)': (random) => random.string(3, 'x'),
  'string(5, empty)': (random) => random.string(5, ''),
  'string(undefined, empty)': (random) => random.string(undefined, ''),
  'string(5, abc, b)': (random) => random.string(5, 'abc', 'b'),
  'string(5, abc, cba)': (random) => random.string(5, 'abc', 'cba'),
  'symbol()': (random) => random.symbol(),
  'symbol(name)': (random) => random.symbol('name'),
  'symbol(empty name)': (random) => random.symbol(''),
  'symbol(undefined, 4)': (random) => random.symbol(undefined, 4),
  'symbol(undefined, 4, ab)': (random) => random.symbol(undefined, 4, 'ab'),
  'symbol(undefined, 4, empty)': (random) => random.symbol(undefined, 4, ''),
  'date()': (random) => random.date().toISOString(),
  'date(5)': (random) => random.date(5).toISOString(),
  'date(undefined, 1000)': (random) => random.date(undefined, 1000).toISOString(),
  'date(Date, Date)': (random) => random.date(new Date(1000), new Date(2000)).toISOString(),
  'date(7, 7)': (random) => random.date(7, 7).toISOString(),
  'date(9, 2)': (random) => random.date(9, 2).toISOString(),
  'date(Date, 2)': (random) => random.date(new Date(9), 2).toISOString(),
  'regExp()': (random) => String(random.regExp()),
  'regExp(two)': (random) => String(random.regExp([/a/, /b/g])),
  'regExp(one)': (random) => String(random.regExp([/a/])),
};

const PINNED: Record<string, string[]> = {
  'int()': [
    '2011 | 9737 | 1995 > 0.29764172504656017',
    '7672 | 8132 | 5009 > 0.6221596174873412',
    '4778 | 6773 | 5981 > 0.31909019127488136',
  ],
  'int(undefined, 5)': ['1 | 5 | 1 > 0.29764172504656017', '4 | 4 | 3 > 0.6221596174873412', '2 | 4 | 3 > 0.31909019127488136'],
  'int(3)': [
    '2014 | 9737 | 1998 > 0.29764172504656017',
    '7673 | 8132 | 5010 > 0.6221596174873412',
    '4779 | 6774 | 5982 > 0.31909019127488136',
  ],
  'int(7, 7)': ['7 | 7 | 7 > 0.29764172504656017', '7 | 7 | 7 > 0.6221596174873412', '7 | 7 | 7 > 0.31909019127488136'],
  'int(9, 2)': ['7 | 3 | 7 > 0.29764172504656017', '4 | 4 | 5 > 0.6221596174873412', '6 | 4 | 5 > 0.31909019127488136'],
  'int(-10, 10)': ['-6 | 10 | -6 > 0.29764172504656017', '6 | 7 | 0 > 0.6221596174873412', '0 | 4 | 2 > 0.31909019127488136'],
  'number()': [
    '2011 | 9737 | 1995 > 0.29764172504656017',
    '7672 | 8132 | 5009 > 0.6221596174873412',
    '4778 | 6773 | 5981 > 0.31909019127488136',
  ],
  'number(undefined, 5)': [
    '1 | 5 | 1 > 0.29764172504656017',
    '4 | 4 | 3 > 0.6221596174873412',
    '2 | 4 | 3 > 0.31909019127488136',
  ],
  'number(3)': [
    '2014 | 9737 | 1998 > 0.29764172504656017',
    '7673 | 8132 | 5010 > 0.6221596174873412',
    '4779 | 6774 | 5982 > 0.31909019127488136',
  ],
  'number(7, 7)': ['7 | 7 | 7 > 0.29764172504656017', '7 | 7 | 7 > 0.6221596174873412', '7 | 7 | 7 > 0.31909019127488136'],
  'number(9, 2)': [
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.20116398436948657',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.7671707028057426',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.4777817411813885',
  ],
  'number(20000)': [
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.20116398436948657',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.7671707028057426',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.4777817411813885',
  ],
  'bigint()': [
    '2011 | 9737 | 1995 > 0.29764172504656017',
    '7672 | 8132 | 5009 > 0.6221596174873412',
    '4778 | 6773 | 5981 > 0.31909019127488136',
  ],
  'bigint(-3, 3)': ['-2 | 3 | -2 > 0.29764172504656017', '2 | 2 | 0 > 0.6221596174873412', '0 | 1 | 1 > 0.31909019127488136'],
  'bigint(9, 2)': [
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.20116398436948657',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.7671707028057426',
    'throws min cannot be greater than max | throws min cannot be greater than max | throws min cannot be greater than max > 0.4777817411813885',
  ],
  'bigint(0.5, 2)': [
    'throws The number 0.5 cannot be converted to a BigInt because it is not an integer | throws The number 2.5 cannot be converted to a BigInt because it is not an integer | throws The number 0.5 cannot be converted to a BigInt because it is not an integer > 0.29764172504656017',
    'throws The number 1.5 cannot be converted to a BigInt because it is not an integer | throws The number 2.5 cannot be converted to a BigInt because it is not an integer | throws The number 1.5 cannot be converted to a BigInt because it is not an integer > 0.6221596174873412',
    'throws The number 1.5 cannot be converted to a BigInt because it is not an integer | throws The number 1.5 cannot be converted to a BigInt because it is not an integer | throws The number 1.5 cannot be converted to a BigInt because it is not an integer > 0.31909019127488136',
  ],
  'boolean()': [
    'true | false | true > 0.29764172504656017',
    'false | false | false > 0.6221596174873412',
    'true | false | false > 0.31909019127488136',
  ],
  'string()': [
    '";rA[$E" | "R" | "Al~pyIPp,y7U*iA)$t" > 0.6854795226827264',
    '"^T4Vc6)?J&cbr{iIE;L6Ph*" | "KT)=Ht!w" | "2|]mPJ[:lvlEV_zt" > 0.0489516481757164',
    '"92CVdgK#{.J6G%" | "C+9%DY%))Bb{?jHT" | "t@j(h%}:TSq" > 0.5053449277766049',
  ],
  'string(0)': ['"" | "" | "" > 0.20116398436948657', '"" | "" | "" > 0.7671707028057426', '"" | "" | "" > 0.4777817411813885'],
  'string(5)': [
    '"s;rA[" | "$EeR2" | "Al~py" > 0.3806262242142111',
    '"@^T4V" | "c6)?J" | "&cbr{" > 0.09646788029931486',
    '"R92CV" | "dgK#{" | ".J6G%" > 0.5434566845651716',
  ],
  'string(5, abc)': [
    '"acaac" | "cbabb" | "aacaa" > 0.3806262242142111',
    '"ccbbb" | "abccb" | "caaac" > 0.09646788029931486',
    '"bcbab" | "aabcc" | "cbbbc" > 0.5434566845651716',
  ],
  'string(3, one char)': [
    '"xxx" | "xxx" | "xxx" > 0.5897240990307182',
    '"xxx" | "xxx" | "xxx" > 0.3950037064496428',
    '"xxx" | "xxx" | "xxx" > 0.9430077904835343',
  ],
  'string(5, empty)': [
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.20116398436948657',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.7671707028057426',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.4777817411813885',
  ],
  'string(undefined, empty)': [
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.29764172504656017',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.6221596174873412',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.31909019127488136',
  ],
  'string(5, abc, b)': [
    '"acaac" | "caaac" | "aacaa" > 0.3806262242142111',
    '"ccccc" | "accca" | "caaac" > 0.09646788029931486',
    '"accac" | "aaacc" | "cacac" > 0.5434566845651716',
  ],
  'string(5, abc, cba)': [
    'throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive > 0.20116398436948657',
    'throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive > 0.7671707028057426',
    'throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive | throws Can not generate random string as allowedChars and disallowedChars are mutually exclusive > 0.4777817411813885',
  ],
  'symbol()': [
    'Symbol(;rA[$E) | Symbol(R) | Symbol(Al~pyIPp,y7U*iA)$t) > 0.6854795226827264',
    'Symbol(^T4Vc6)?J&cbr{iIE;L6Ph*) | Symbol(KT)=Ht!w) | Symbol(2|]mPJ[:lvlEV_zt) > 0.0489516481757164',
    'Symbol(92CVdgK#{.J6G%) | Symbol(C+9%DY%))Bb{?jHT) | Symbol(t@j(h%}:TSq) > 0.5053449277766049',
  ],
  'symbol(name)': [
    'Symbol(name) | Symbol(name) | Symbol(name) > 0.20116398436948657',
    'Symbol(name) | Symbol(name) | Symbol(name) > 0.7671707028057426',
    'Symbol(name) | Symbol(name) | Symbol(name) > 0.4777817411813885',
  ],
  'symbol(empty name)': [
    'Symbol() | Symbol() | Symbol() > 0.20116398436948657',
    'Symbol() | Symbol() | Symbol() > 0.7671707028057426',
    'Symbol() | Symbol() | Symbol() > 0.4777817411813885',
  ],
  'symbol(undefined, 4)': [
    'Symbol(s;rA) | Symbol([$Ee) | Symbol(R2Al) > 0.7496121705044061',
    'Symbol(@^T4) | Symbol(Vc6)) | Symbol(?J&c) > 0.017789018340408802',
    'Symbol(R92C) | Symbol(VdgK) | Symbol(#{.J) > 0.6437271134927869',
  ],
  'symbol(undefined, 4, ab)': [
    'Symbol(abaa) | Symbol(bbaa) | Symbol(abaa) > 0.7496121705044061',
    'Symbol(bbbb) | Symbol(babb) | Symbol(baba) > 0.017789018340408802',
    'Symbol(abba) | Symbol(baaa) | Symbol(bbba) > 0.6437271134927869',
  ],
  'symbol(undefined, 4, empty)': [
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.20116398436948657',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.7671707028057426',
    'throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty | throws Can not generate random string as allowedChars cannot be empty > 0.4777817411813885',
  ],
  'date()': [
    '"1980-11-02T02:06:13.428Z" | "2022-06-13T14:46:54.558Z" | "1980-10-01T06:38:04.723Z" > 0.29764172504656017',
    '"2011-04-30T19:03:14.770Z" | "2013-10-21T13:58:11.625Z" | "1996-12-25T14:30:59.709Z" > 0.6221596174873412',
    '"1995-09-27T19:09:20.008Z" | "2006-06-26T16:15:50.146Z" | "2002-03-22T06:01:21.297Z" > 0.31909019127488136',
  ],
  'date(5)': [
    '"1980-11-02T02:06:13.432Z" | "2022-06-13T14:46:54.558Z" | "1980-10-01T06:38:04.727Z" > 0.29764172504656017',
    '"2011-04-30T19:03:14.771Z" | "2013-10-21T13:58:11.626Z" | "1996-12-25T14:30:59.711Z" > 0.6221596174873412',
    '"1995-09-27T19:09:20.011Z" | "2006-06-26T16:15:50.148Z" | "2002-03-22T06:01:21.299Z" > 0.31909019127488136',
  ],
  'date(undefined, 1000)': [
    '"1970-01-01T00:00:00.201Z" | "1970-01-01T00:00:00.974Z" | "1970-01-01T00:00:00.199Z" > 0.29764172504656017',
    '"1970-01-01T00:00:00.767Z" | "1970-01-01T00:00:00.813Z" | "1970-01-01T00:00:00.501Z" > 0.6221596174873412',
    '"1970-01-01T00:00:00.478Z" | "1970-01-01T00:00:00.677Z" | "1970-01-01T00:00:00.598Z" > 0.31909019127488136',
  ],
  'date(Date, Date)': [
    '"1970-01-01T00:00:01.201Z" | "1970-01-01T00:00:01.974Z" | "1970-01-01T00:00:01.199Z" > 0.29764172504656017',
    '"1970-01-01T00:00:01.767Z" | "1970-01-01T00:00:01.813Z" | "1970-01-01T00:00:01.501Z" > 0.6221596174873412',
    '"1970-01-01T00:00:01.478Z" | "1970-01-01T00:00:01.677Z" | "1970-01-01T00:00:01.598Z" > 0.31909019127488136',
  ],
  'date(7, 7)': [
    '"1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" > 0.29764172504656017',
    '"1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" > 0.6221596174873412',
    '"1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" | "1970-01-01T00:00:00.007Z" > 0.31909019127488136',
  ],
  'date(9, 2)': [
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.20116398436948657',
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.7671707028057426',
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.4777817411813885',
  ],
  'date(Date, 2)': [
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.20116398436948657',
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.7671707028057426',
    'throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate | throws minDate cannot be greater than maxDate > 0.4777817411813885',
  ],
  'regExp()': [
    '"/\\\\d{3}-\\\\d{3}-\\\\d{4}/" | "/\\\\/\\\\\\\\\\\\//" | "/[\\\\w]+/" > 0.29764172504656017',
    '"/abc/gi" | "/[\'\\"]/" | "/\\\\b\\\\d{2}\\\\/\\\\d{2}\\\\/\\\\d{4}\\\\b/" > 0.6221596174873412',
    '"/\\\\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\\\\.[A-Z]{2,}\\\\b/i" | "/\\\\b\\\\d{1,2}\\\\/\\\\d{1,2}\\\\/\\\\d{4}\\\\b/" | "/\\\\b\\\\d{1,2}:\\\\d{2}:\\\\d{2}\\\\b/" > 0.31909019127488136',
  ],
  'regExp(two)': [
    '"/a/" | "/b/g" | "/a/" > 0.29764172504656017',
    '"/b/g" | "/b/g" | "/b/g" > 0.6221596174873412',
    '"/a/" | "/b/g" | "/b/g" > 0.31909019127488136',
  ],
  'regExp(one)': [
    '"/a/" | "/a/" | "/a/" > 0.29764172504656017',
    '"/a/" | "/a/" | "/a/" > 0.6221596174873412',
    '"/a/" | "/a/" | "/a/" > 0.31909019127488136',
  ],
};

describe('each MockRandom draw gives its pinned values', () => {
  for (const [name, draw] of Object.entries(CASES)) {
    it(name, () => expect(drawn(draw)).toEqual(PINNED[name]));
  }
});

/** The walker's picks for seeds 1 to 200, by number of arms, recorded before it shared the helper. **/
const ARMS: Record<number, string> = {
  1: '00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000',
  2: '01000010000101101100100111110001111011100011010000001001111011001001010010110110010100111001010011100100111101111100001010110001001110101001110000101110110000100001110000111100011011111001111010111111',
  3: '02111121010102111200211221121002212021111121121100102112221121102002120010120221020200212002021121200101122212122101011120211002011221201012210001111221220110210102110010211101022012212101222010222111',
  4: '03111121110213212301211322221003323132211132121100103113322132103013120020230331030300322003031132310211232312233201012130321002012331302013320001212331330111310102221011322211022023322102323121333222',
  5: '13122232120213222401321332232004424143222242232210114114433242204014130020240442140400433104041132410211243413344302022140422003112442402114320002222442430221311203231021432212033134423112434121343332',
};

describe('the pick of a union arm', () => {
  const unionArm = getRTUtils().getPureFn(mockUnionArm) as UnionArm;

  for (const [name, picks] of Object.entries(ARMS)) {
    const count = Number(name);
    it(`${name} arms: one draw`, () => {
      let picked = '';
      for (let seed = 1; seed <= picks.length; seed++) {
        const random = new MockRandom(seed);
        picked += unionArm(random, undefined, count);
        const once = new MockRandom(seed);
        once.float();
        expect(random.float()).toBe(once.float());
      }
      expect(picked).toBe(picks);
    });

    it(`${name} arms, one asked for: no draw, and an index with no arm throws`, () => {
      const random = new MockRandom(1);
      expect(unionArm(random, 0, count)).toBe(0);
      expect(unionArm(random, count - 1, count)).toBe(count - 1);
      for (const index of [-1, count, 0.5, NaN]) {
        expect(() => unionArm(random, index, count)).toThrow(
          'unionIndex must be between 0 and the number of types in the union.'
        );
      }
      expect(random.float()).toBe(new MockRandom(1).float());
    });
  }
});

describe('mockKeyOrder', () => {
  it('lists the keys of two objects as JavaScript does', () => {
    const keyOrder = getRTUtils().getPureFn(mockKeyOrder) as (first: string[], second: string[]) => string[];
    const keys = ['', 'b', '10', '01', '2', '4294967295', '4294967294', '-1', '1.5', '0', 'a', ' 1', '12345678901'];
    for (let cut = 0; cut <= keys.length; cut++) {
      const [first, second] = [keys.slice(0, cut), keys.slice(cut)];
      const entries = [...first, ...second].map((key) => [key, 1]);
      expect(keyOrder(first, second)).toEqual(Object.keys(Object.fromEntries(entries)));
    }
  });
});

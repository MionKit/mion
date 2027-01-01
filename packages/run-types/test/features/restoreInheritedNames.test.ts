/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// A missing property named like an Object.prototype member comes back as an own `undefined`, to follow its type:
// `({}).toString` is a function.

import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createValidateFn,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {rewriteFn} from '../util/rewriteFn.ts';

type Raw = {ok: boolean; toString?: string};
type Moment = {ok: boolean; valueOf?: Date};
type Big = {ok: boolean; valueOf?: bigint};
type Ctor = {ok: boolean; constructor?: string[] | Date | Set<bigint>};
type Nested = {ok: boolean; items: {toString?: string}[]; toString?: {valueOf?: Date}};
type Open = {ok: boolean; toString?: string; [key: string]: unknown};
type Required = {ok: boolean; toString: string | undefined};
type RequiredOrdinary = {ok: boolean; held: string | undefined};
type Never = {ok: boolean; toString?: undefined};
type Lower = {ok: boolean; toString?: TF.Lowercase};
type Tagged = {k: 'a'; toString?: string; at?: Date} | {k: 'b'; n: number};
type Untagged = {a: number; valueOf?: Date} | {b: string};
type AnyBeside = {a?: unknown} | {a: Date} | {c?: string; toString?: string};
type Subset = {a: number} | {a: number; c: string; valueOf?: Date};
type AllOptional = {a?: number} | {b: string; toString?: string};
type TwoNames = {a: number; toString?: string; valueOf?: string} | {b?: number; constructor?: string};
type OnlyNames = {toString?: string} | {valueOf?: string};
type LaterMember = {c?: unknown; b: number} | {b: number; a?: number; toString?: string};
type DroppedSibling = {b: string | undefined; n: number; c?: string} | {a: number; c: string; valueOf?: string};
type SharedAny = {a: string; b?: string; valueOf?: Date} | {c: {z?: string}; a: unknown; b?: Date; toString?: Date};
type EmptyFitsTwo = {b?: boolean; toString?: string} | {b?: string; c: unknown; valueOf?: number};
type Both = {k: 'a'; toString?: string} | {k: 'b'; toString?: number};
type Mixed = {toString?: string}[] | number;
type TwoFit = {c: boolean; valueOf?: number} | {c: boolean; toString?: string} | {c: boolean; b?: number; toString?: string};
type OptionalMiddle =
  | {b: number; valueOf?: Date}
  | {valueOf?: string; toString?: Date}
  | {a?: boolean; b?: number[]; toString?: number};
type EmptyFitsLast = {c: number; valueOf?: string} | {toString?: string} | {b?: number; valueOf?: number};
type InheritedNames = {
  [K in
    | 'toString'
    | 'valueOf'
    | 'constructor'
    | 'hasOwnProperty'
    | 'isPrototypeOf'
    | 'propertyIsEnumerable'
    | 'toLocaleString'
    | '__defineGetter__'
    | '__defineSetter__'
    | '__lookupGetter__'
    | '__lookupSetter__']?: string;
};
type AtMostTwo = TF.FormattedObject<InheritedNames & {a: number}, {maxProperties: 2}>;
type ShortNames = TF.FormattedObject<
  {a: number; toString?: string; __defineGetter__?: string},
  {propertyNames: TF.String<{maxLength: 5}>}
>;
type ToPattern = TF.FormattedObject<{a: number; toString?: string}, {patternProperties: {'^to': string}}>;
type EitherNames =
  | ShortNames
  | TF.FormattedObject<{a: number; toString?: string; __defineGetter__?: string}, {propertyNames: TF.String<{minLength: 9}>}>;
type AtLeastOne = TF.FormattedObject<{toString?: string; valueOf?: string}, {minProperties: 1}>;

type Reader = (json: string) => unknown;

function expectOwnUndefined(value: unknown, key: string, lane: string) {
  expect(Object.getOwnPropertyDescriptor(value, key), lane).toMatchObject({value: undefined, enumerable: true});
}

function expectInherited(value: unknown, key: string, lane: string) {
  expect(Object.hasOwn(value as object, key), lane).toBe(false);
}

// Every reader must agree on the keyed wire; compact reads what the compact encoder wrote.
function eachLane(
  keyed: Record<string, Reader>,
  compact: Record<string, Reader>,
  check: (read: Reader, isCompact: boolean, lane: string) => void
) {
  for (const [lane, read] of Object.entries(keyed)) check(read, false, lane);
  for (const [lane, read] of Object.entries(compact)) check(read, true, lane);
}

describe('an optional property named like an Object.prototype member', () => {
  const raw = {
    keyed: {
      clone: createJsonDecoderFn<Raw>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Raw>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Raw>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Raw>(undefined, {strategy: 'mutate'}),
    },
    compact: {
      compact: createJsonDecoderFn<Raw>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<Raw>(undefined, {strategy: 'compact'}),
    },
    encode: createJsonEncoderFn<Raw>(undefined, {strategy: 'compact'}),
  };

  it('missing reads undefined, present reads its value', () => {
    const missing = raw.encode({ok: true, toString: undefined})!;
    const present = raw.encode({ok: true, toString: 'x'})!;
    eachLane(raw.keyed, raw.compact, (read, isCompact, lane) => {
      expectOwnUndefined(read(isCompact ? missing : '{"ok":true}'), 'toString', lane);
      expect(read(isCompact ? present : '{"ok":true,"toString":"x"}'), lane).toEqual({ok: true, toString: 'x'});
    });
  });

  it('the value form restores the same', () => {
    const sample: Raw = {ok: true, toString: undefined};
    const readers = [
      createJsonDecoderFn(sample, {strategy: 'clone'}),
      createJsonDecoderFn(sample, {strategy: 'mutate'}),
      createJsonParseFn(sample, {strategy: 'clone'}),
      createJsonParseFn(sample, {strategy: 'mutate'}),
    ];
    readers.forEach((read, lane) => expectOwnUndefined(read('{"ok":true}'), 'toString', String(lane)));
  });

  it('a value that needs work is converted only when present', () => {
    const keyed = {
      clone: createJsonDecoderFn<Moment>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Moment>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Moment>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Moment>(undefined, {strategy: 'mutate'}),
    };
    const compact = {
      compact: createJsonDecoderFn<Moment>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<Moment>(undefined, {strategy: 'compact'}),
    };
    const encode = createJsonEncoderFn<Moment>(undefined, {strategy: 'compact'});
    const at = new Date(0);
    eachLane(keyed, compact, (read, isCompact, lane) => {
      expectOwnUndefined(read(isCompact ? encode({ok: true, valueOf: undefined})! : '{"ok":true}'), 'valueOf', lane);
      const wire = isCompact ? encode({ok: true, valueOf: at})! : JSON.stringify({ok: true, valueOf: at});
      expect(read(wire), lane).toEqual({ok: true, valueOf: at});
    });
  });

  it('a union value is converted only when present', () => {
    const keyed = {
      clone: createJsonDecoderFn<Ctor>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Ctor>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Ctor>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Ctor>(undefined, {strategy: 'mutate'}),
    };
    const compact = {
      compact: createJsonDecoderFn<Ctor>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<Ctor>(undefined, {strategy: 'compact'}),
    };
    const encodeKeyed = createJsonEncoderFn<Ctor>();
    const encodeCompact = createJsonEncoderFn<Ctor>(undefined, {strategy: 'compact'});
    eachLane(keyed, compact, (read, isCompact, lane) => {
      const encode = isCompact ? encodeCompact : encodeKeyed;
      expectOwnUndefined(read(encode({ok: true, constructor: undefined})!), 'constructor', lane);
      expect(read(encode({ok: true, constructor: new Set([1n])})!), lane).toEqual({ok: true, constructor: new Set([1n])});
    });
  });

  it('holds at every depth', () => {
    const readers = {
      clone: createJsonDecoderFn<Nested>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Nested>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Nested>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Nested>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(readers)) {
      const back = read('{"ok":true,"items":[{},{"toString":"x"}],"toString":{}}') as Nested;
      expectOwnUndefined(back.items[0], 'toString', lane);
      expect(back.items[1], lane).toEqual({toString: 'x'});
      expectOwnUndefined(back.toString, 'valueOf', lane);
      expectOwnUndefined(read('{"ok":true,"items":[]}'), 'toString', lane);
    }
  });

  it('holds beside an index signature and for a property that is only ever undefined', () => {
    const readers = {
      clone: createJsonDecoderFn<Open>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Open>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Open>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Open>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(readers)) expectOwnUndefined(read('{"ok":true}'), 'toString', lane);
    const neverReaders = {
      clone: createJsonDecoderFn<Never>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Never>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Never>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Never>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(neverReaders)) expectOwnUndefined(read('{"ok":true}'), 'toString', lane);
  });

  it('a member of a union gets the key back, a member without it stays as it was', () => {
    const tagged = {
      clone: createJsonDecoderFn<Tagged>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Tagged>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Tagged>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Tagged>(undefined, {strategy: 'mutate'}),
    };
    const compact = {
      compact: createJsonDecoderFn<Tagged>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<Tagged>(undefined, {strategy: 'compact'}),
    };
    const encode = createJsonEncoderFn<Tagged>(undefined, {strategy: 'compact'});
    eachLane(tagged, compact, (read, isCompact, lane) => {
      expectOwnUndefined(read(isCompact ? encode({k: 'a', toString: undefined})! : '{"k":"a"}'), 'toString', lane);
      expectInherited(read(isCompact ? encode({k: 'b', n: 1})! : '{"k":"b","n":1}'), 'toString', lane);
      expect(read(isCompact ? encode({k: 'a', toString: 'x'})! : '{"k":"a","toString":"x"}'), lane).toEqual({
        k: 'a',
        toString: 'x',
      });
    });
    const untagged = {
      clone: createJsonDecoderFn<Untagged>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Untagged>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Untagged>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Untagged>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(untagged)) {
      expectOwnUndefined(read('{"a":1}'), 'valueOf', lane);
      expectInherited(read('{"b":"x"}'), 'valueOf', lane);
      expect(read('{"a":1,"valueOf":"1970-01-01T00:00:00.000Z"}'), lane).toEqual({a: 1, valueOf: new Date(0)});
    }
  });

  it('every member of a union may declare it, and a union may hold it in an array', () => {
    const both = {
      clone: createJsonDecoderFn<Both>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Both>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Both>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Both>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(both)) {
      expectOwnUndefined(read('{"k":"a"}'), 'toString', lane);
      expectOwnUndefined(read('{"k":"b"}'), 'toString', lane);
      expect(read('{"k":"b","toString":3}'), lane).toEqual({k: 'b', toString: 3});
    }
    const mixed = {
      clone: createJsonDecoderFn<Mixed>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Mixed>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Mixed>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Mixed>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(mixed)) {
      expectOwnUndefined((read('[{}]') as {toString?: string}[])[0], 'toString', lane);
      expect(read('3'), lane).toBe(3);
    }
  });
});

describe('a union without a tag', () => {
  it('a key only one member declares tells its JSON apart from a member that is a subset of it', () => {
    const keyed = {
      clone: createJsonDecoderFn<Subset>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<Subset>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<Subset>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<Subset>(undefined, {strategy: 'mutate'}),
    };
    const compact = {
      compact: createJsonDecoderFn<Subset>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<Subset>(undefined, {strategy: 'compact'}),
    };
    const encode = createJsonEncoderFn<Subset>(undefined, {strategy: 'compact'});
    eachLane(keyed, compact, (read, isCompact, lane) => {
      expectOwnUndefined(read(isCompact ? encode({a: 1, c: 'x', valueOf: undefined})! : '{"a":1,"c":"x"}'), 'valueOf', lane);
      expectInherited(read(isCompact ? encode({a: 1})! : '{"a":1}'), 'valueOf', lane);
    });
  });

  it('a member with only optional keys does not claim the JSON of the other', () => {
    const keyed = {
      clone: createJsonDecoderFn<AllOptional>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<AllOptional>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<AllOptional>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<AllOptional>(undefined, {strategy: 'mutate'}),
    };
    const compact = {
      compact: createJsonDecoderFn<AllOptional>(undefined, {strategy: 'compact'}),
      parseCompact: createJsonParseFn<AllOptional>(undefined, {strategy: 'compact'}),
    };
    const encode = createJsonEncoderFn<AllOptional>(undefined, {strategy: 'compact'});
    eachLane(keyed, compact, (read, isCompact, lane) => {
      expectOwnUndefined(read(isCompact ? encode({b: 'x', toString: undefined})! : '{"b":"x"}'), 'toString', lane);
      expectInherited(read(isCompact ? encode({a: 1})! : '{"a":1}'), 'toString', lane);
    });
    const beside = createJsonDecoderFn<AnyBeside>(undefined, {strategy: 'compact'});
    const encodeBeside = createJsonEncoderFn<AnyBeside>(undefined, {strategy: 'compact'});
    expectOwnUndefined(beside(encodeBeside({c: 'x', toString: undefined})!), 'toString', 'compact');
    expectInherited(beside(encodeBeside({a: 'x'})!), 'toString', 'compact');
  });

  it('every missing name of the member comes back, and none of the other member', () => {
    const two = {
      clone: createJsonDecoderFn<TwoNames>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<TwoNames>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<TwoNames>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<TwoNames>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(two)) {
      const back = read('{"a":1}');
      expectOwnUndefined(back, 'toString', lane);
      expectOwnUndefined(back, 'valueOf', lane);
      expectInherited(back, 'constructor', lane);
    }
    const strict = createValidateFn<OnlyNames>(undefined, {checkUnknowns: true});
    expect(strict(createJsonDecoderFn<OnlyNames>(undefined, {strategy: 'clone'})('{}'))).toBe(true);
    expect(strict(createJsonDecoderFn<OnlyNames>(undefined, {strategy: 'mutate'})('{}'))).toBe(true);
  });

  it('a compact slot every member writes is no sign of a missing key', () => {
    const read = createJsonDecoderFn<SharedAny>(undefined, {strategy: 'compact'});
    const encode = createJsonEncoderFn<SharedAny>(undefined, {strategy: 'compact'});
    expectOwnUndefined(read(encode({c: {}, a: 1, toString: undefined})!), 'toString', 'compact');
    expectOwnUndefined(read(encode({a: 'x', valueOf: undefined})!), 'valueOf', 'compact');
  });

  it('one restored key does not change which member the next one is tested for', () => {
    const mutated = createJsonDecoderFn<EmptyFitsTwo>(undefined, {strategy: 'mutate'})('{}');
    expect(createValidateFn<EmptyFitsTwo>()(mutated)).toBe(true);
    expect(mutated).toEqual(createJsonDecoderFn<EmptyFitsTwo>(undefined, {strategy: 'clone'})('{}'));
  });

  it('an object that fits two members gets the names of one', () => {
    const strict = createValidateFn<EmptyFitsLast>(undefined, {checkUnknowns: true});
    const keyed = {
      clone: createJsonDecoderFn<EmptyFitsLast>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<EmptyFitsLast>(undefined, {strategy: 'mutate'}),
    };
    const compact = {compact: createJsonDecoderFn<EmptyFitsLast>(undefined, {strategy: 'compact'})};
    const wire = createJsonEncoderFn<EmptyFitsLast>(undefined, {strategy: 'compact'})({toString: undefined})!;
    eachLane(keyed, compact, (read, isCompact, lane) => {
      const back = read(isCompact ? wire : '{}');
      expect(Object.keys(back as object).length, lane).toBe(1);
      expect(strict(back), lane).toBe(true);
    });
  });

  it('a later member that also fits gets its key back', () => {
    const later = {
      clone: createJsonDecoderFn<LaterMember>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<LaterMember>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<LaterMember>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<LaterMember>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, read] of Object.entries(later)) expectOwnUndefined(read('{"b":1,"a":5}'), 'toString', lane);
  });

  it('a parser drops the name of a member that lacks a key of the JSON', () => {
    const parsers = {
      parseClone: createJsonParseFn<TwoFit>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<TwoFit>(undefined, {strategy: 'mutate'}),
    };
    const strict = createValidateFn<TwoFit>(undefined, {checkUnknowns: true});
    for (const [lane, parse] of Object.entries(parsers)) {
      const named = parse('{"c":true,"toString":"x"}');
      expectInherited(named, 'valueOf', lane);
      expect(strict(named), lane).toBe(true);
      const late = parse('{"c":true,"b":1}');
      expectInherited(late, 'valueOf', lane);
      expectOwnUndefined(late, 'toString', lane);
      expect(strict(late), lane).toBe(true);
      expect(strict(parse('{"c":true}')), lane).toBe(true);
      expect(parse('{"c":true,"valueOf":1,"toString":"x"}'), lane).toEqual({c: true, valueOf: 1, toString: 'x'});
    }
  });

  it('a compact member with only optional keys does not claim an array holding the key of another', () => {
    const read = createJsonDecoderFn<OptionalMiddle>(undefined, {strategy: 'compact'});
    const encode = createJsonEncoderFn<OptionalMiddle>(undefined, {strategy: 'compact'});
    const back = read(encode({b: [1], toString: undefined})!);
    expectInherited(back, 'valueOf', 'compact');
    expectOwnUndefined(back, 'toString', 'compact');
    expectOwnUndefined(read(encode({b: 1, valueOf: undefined})!), 'valueOf', 'compact');
  });

  it('a member that lost its own undefined key does not get the name of the other', () => {
    const read = createJsonDecoderFn<DroppedSibling>(undefined, {strategy: 'mutate'});
    expectInherited(read('{"n":1}'), 'valueOf', 'mutate');
    expectOwnUndefined(read('{"a":1,"c":"x"}'), 'valueOf', 'mutate');
  });
});

// The refusal loses the key it names, so two differently named properties compare equal.
function missingOutcome(read: Reader, key: string): string {
  try {
    return typeof (read('{"ok":true}') as Record<string, unknown>)[key];
  } catch (error) {
    return String(error).replace(key, 'key');
  }
}

describe('a required property that may be undefined', () => {
  const inherited = {
    clone: createJsonDecoderFn<Required>(undefined, {strategy: 'clone'}),
    mutate: createJsonDecoderFn<Required>(undefined, {strategy: 'mutate'}),
    parseClone: createJsonParseFn<Required>(undefined, {strategy: 'clone'}),
    parseMutate: createJsonParseFn<Required>(undefined, {strategy: 'mutate'}),
  };

  it('missing is read or refused exactly as an ordinary name is', () => {
    const ordinary = {
      clone: createJsonDecoderFn<RequiredOrdinary>(undefined, {strategy: 'clone'}),
      mutate: createJsonDecoderFn<RequiredOrdinary>(undefined, {strategy: 'mutate'}),
      parseClone: createJsonParseFn<RequiredOrdinary>(undefined, {strategy: 'clone'}),
      parseMutate: createJsonParseFn<RequiredOrdinary>(undefined, {strategy: 'mutate'}),
    };
    expect(missingOutcome(inherited.clone, 'toString')).toBe(missingOutcome(ordinary.clone, 'held'));
    expect(missingOutcome(inherited.mutate, 'toString')).toBe(missingOutcome(ordinary.mutate, 'held'));
    expect(missingOutcome(inherited.parseClone, 'toString')).toBe(missingOutcome(ordinary.parseClone, 'held'));
    expect(missingOutcome(inherited.parseMutate, 'toString')).toBe(missingOutcome(ordinary.parseMutate, 'held'));
    expect(missingOutcome(inherited.mutate, 'toString')).toBe('undefined');
  });

  it('present reads its value, and the null the encoder writes reads undefined', () => {
    const validate = createValidateFn<Required>();
    const own = createJsonEncoderFn<Required>()({ok: true, toString: undefined})!;
    for (const [lane, read] of Object.entries(inherited)) {
      const back = read(own);
      expectOwnUndefined(back, 'toString', lane);
      expect(validate(back), lane).toBe(true);
      expect(read('{"ok":true,"toString":"x"}'), lane).toEqual({ok: true, toString: 'x'});
    }
  });
});

describe('an own undefined counts as absent, as for any other name', () => {
  it('validate, its errors and the strict check accept the restored value', () => {
    const back = createJsonDecoderFn<Raw>()('{"ok":true}');
    expect(createValidateFn<Raw>()(back)).toBe(true);
    expect(createValidateFn<Raw>(undefined, {checkUnknowns: true})(back)).toBe(true);
    expect(createGetValidationErrorsFn<Raw>()(back)).toEqual([]);
    expect(createValidateFn<Raw>()({ok: true, toString: 3})).toBe(false);
    expect(createGetValidationErrorsFn<Raw>()({ok: true, toString: 3})).toEqual([{expected: 'string', path: ['toString']}]);
    expect(createValidateFn<Tagged>()(createJsonDecoderFn<Tagged>()('{"k":"a"}'))).toBe(true);
  });

  it('the value form accepts it too', () => {
    const sample: Raw = {ok: true, toString: undefined};
    expect(createValidateFn(sample)(sample)).toBe(true);
    expect(createGetValidationErrorsFn(sample)(sample)).toEqual([]);
  });

  it('the format transform leaves it alone', () => {
    const lower = rewriteFn<Lower>();
    expectOwnUndefined(lower({ok: true, toString: undefined}), 'toString', 'transform');
    expect(lower({ok: true, toString: 'AB' as TF.Lowercase})).toEqual({ok: true, toString: 'ab'});
  });

  it('every encoder writes a restored value again', () => {
    const big = {
      clone: createJsonEncoderFn<Big>(undefined, {strategy: 'clone'}),
      mutate: createJsonEncoderFn<Big>(undefined, {strategy: 'mutate'}),
    };
    const ctor = {
      clone: createJsonEncoderFn<Ctor>(undefined, {strategy: 'clone'}),
      mutate: createJsonEncoderFn<Ctor>(undefined, {strategy: 'mutate'}),
    };
    for (const encode of Object.values(big)) expect(encode({ok: true, valueOf: undefined})).toBe('{"ok":true}');
    for (const encode of Object.values(ctor)) expect(encode({ok: true, constructor: undefined})).toBe('{"ok":true}');
    const union = createJsonEncoderFn<{k: 'a'; valueOf?: bigint} | {k: 'b'}>(undefined, {strategy: 'mutate'});
    expect(union({k: 'a', valueOf: undefined})).toBe('{"k":"a"}');
  });
});

describe('minProperties and maxProperties', () => {
  it('a restored undefined does not count', () => {
    const validate = createValidateFn<AtMostTwo>();
    const errors = createGetValidationErrorsFn<AtMostTwo>();
    const read = createJsonDecoderFn<AtMostTwo>();
    for (const json of ['{"a":1}', '{"a":1,"toString":"x"}', '{"a":1,"__defineGetter__":"x"}']) {
      expect(validate(read(json)), json).toBe(true);
      expect(errors(read(json)), json).toEqual([]);
    }
    const three = read('{"a":1,"toString":"x","__lookupSetter__":"x"}');
    expect(validate(three)).toBe(false);
    expect(errors(three).map((error) => error.format?.formatPath)).toEqual([['maxProperties']]);
  });

  it('every parser counts the keys of the JSON alone', () => {
    const most = {
      clone: createJsonParseFn<AtMostTwo>(undefined, {strategy: 'clone'}),
      mutate: createJsonParseFn<AtMostTwo>(undefined, {strategy: 'mutate'}),
    };
    const least = {
      clone: createJsonParseFn<AtLeastOne>(undefined, {strategy: 'clone'}),
      mutate: createJsonParseFn<AtLeastOne>(undefined, {strategy: 'mutate'}),
    };
    for (const [lane, parse] of Object.entries(most)) {
      expectOwnUndefined(parse('{"a":1,"toString":"x"}'), 'valueOf', lane);
      expect(() => parse('{"a":1,"toString":"x","valueOf":"x"}'), lane).toThrow();
    }
    for (const [lane, parse] of Object.entries(least)) {
      expect(parse('{"toString":"x"}'), lane).toEqual({toString: 'x'});
      expect(() => parse('{}'), lane).toThrow();
    }
    const compact = createJsonParseFn<AtMostTwo>(undefined, {strategy: 'compact'});
    const wire = createJsonEncoderFn<AtMostTwo>(undefined, {strategy: 'compact'})({a: 1} as AtMostTwo)!;
    expectOwnUndefined(compact(wire), 'toString', 'compact');
  });
});

describe('propertyNames and patternProperties', () => {
  it('propertyNames passes over a restored undefined', () => {
    const parsers = {
      clone: createJsonParseFn<ShortNames>(undefined, {strategy: 'clone'}),
      mutate: createJsonParseFn<ShortNames>(undefined, {strategy: 'mutate'}),
      union: createJsonParseFn<EitherNames>(undefined, {strategy: 'clone'}),
    };
    for (const [lane, parse] of Object.entries(parsers)) {
      expectOwnUndefined(parse('{"a":1}'), 'toString', lane);
      expect(() => parse('{"a":1,"toString":"x"}'), lane).toThrow();
    }
    const read = createJsonDecoderFn<ShortNames>();
    const validate = createValidateFn<ShortNames>();
    const errors = createGetValidationErrorsFn<ShortNames>();
    expect(validate(read('{"a":1}'))).toBe(true);
    expect(errors(read('{"a":1}'))).toEqual([]);
    expect(validate(read('{"a":1,"toString":"x"}'))).toBe(false);
    expect(errors(read('{"a":1,"toString":"x"}')).map((error) => error.format?.name)).toEqual(['propertyNames']);
  });

  it('patternProperties passes over a restored undefined', () => {
    const parse = createJsonParseFn<ToPattern>(undefined, {strategy: 'mutate'});
    expectOwnUndefined(parse('{"a":1}'), 'toString', 'mutate');
    expect(() => parse('{"a":1,"top":2}')).toThrow();
    const read = createJsonDecoderFn<ToPattern>(undefined, {strategy: 'mutate'});
    const validate = createValidateFn<ToPattern>();
    const errors = createGetValidationErrorsFn<ToPattern>();
    expect(validate(read('{"a":1}'))).toBe(true);
    expect(errors(read('{"a":1}'))).toEqual([]);
    expect(validate(read('{"a":1,"top":2}'))).toBe(false);
    expect(errors(read('{"a":1,"top":2}')).map((error) => error.format?.name)).toEqual(['patternProperties']);
  });
});

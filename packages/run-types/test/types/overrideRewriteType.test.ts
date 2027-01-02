// The value a user's rewrite takes has no format brand, and is otherwise the type as written.

import {describe, expectTypeOf, it} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import type {overrideFormatTransform} from '@mionjs/run-types';

type Low = TF.Lowercase;
type Given<T> = Parameters<Extract<Parameters<typeof overrideFormatTransform<T>>[0], (value: never) => unknown>>[0];

describe('the value of overrideFormatTransform', () => {
  it('has no brand on a text, a number, a bigint or a date', () => {
    expectTypeOf<Given<Low>>().toEqualTypeOf<string>();
    expectTypeOf<Given<{s: Low; n: TF.Integer; b: TF.BigInt64; d: Date}>>().toEqualTypeOf<{
      s: string;
      n: number;
      b: bigint;
      d: Date;
    }>();
  });

  it('keeps native objects and functions as they are', () => {
    type Native = {url: URL; at: Temporal.Instant; bytes: Uint8Array; rule: RegExp; run: (name: Low) => Low};
    expectTypeOf<Given<Native>>().toEqualTypeOf<Native>();
    expectTypeOf<Given<Date>>().toEqualTypeOf<Date>();
  });

  it('reaches the items of a Map and a Set, and of their read-only forms', () => {
    type Items = {m: Map<Low, {a: Low}>; s: Set<Low>; rm: ReadonlyMap<Low, Date>; rs: ReadonlySet<Low>};
    expectTypeOf<Given<Items>>().toEqualTypeOf<{
      m: Map<string, {a: string}>;
      s: Set<string>;
      rm: ReadonlyMap<string, Date>;
      rs: ReadonlySet<string>;
    }>();
    expectTypeOf<Given<Map<Low, Low>>>().toEqualTypeOf<Map<string, string>>();
    expectTypeOf<Given<TF.FormattedSet<Set<Low>, {minItems: 1}>>>().toEqualTypeOf<Set<string>>();
  });

  it('keeps the places of a tuple', () => {
    expectTypeOf<Given<[Low, number, Date?]>>().toEqualTypeOf<[string, number, Date?]>();
    expectTypeOf<Given<[number, ...Low[]]>>().toEqualTypeOf<[number, ...string[]]>();
    expectTypeOf<Given<{list: Low[]}>>().toEqualTypeOf<{list: string[]}>();
    expectTypeOf<Given<TF.FormattedArray<Low[], {minItems: 1}>>>().toEqualTypeOf<string[]>();
  });
});

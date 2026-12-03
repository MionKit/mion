// `createFormatTransformFn<T>()` takes and returns `FormatTransformValue<T>`: brands collapse to their base, while a
// readonly array keeps `readonly` and Date / Map / Set stay themselves, so a value of T is always a valid input.
// The `Expect<Equal<…>>` aliases are checked by the `typecheck:test` pass; the runtime `it` keeps the file in the suite.
import {describe, it, expect} from 'vitest';
import type {FormatTransformFn} from '@mionjs/run-types';
import type {String as FString} from '@mionjs/run-types/formats';

type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
type Expect<T extends true> = T;
type Input<T> = Parameters<FormatTransformFn<T>>[0];

interface Model {
  name: FString<{maxLength: 5}>;
  tags: readonly FString<{maxLength: 3}>[];
  list: string[];
  at: Date;
  lookup: Map<string, number>;
  seen: Set<string>;
}

export type Cases = [
  Expect<Equal<Input<Model>['tags'], readonly string[]>>,
  Expect<Equal<Input<Model>['list'], string[]>>,
  Expect<Equal<Input<Model>['at'], Date>>,
  Expect<Equal<Input<Model>['lookup'], Map<string, number>>>,
  Expect<Equal<Input<Model>['seen'], Set<string>>>,
  Expect<Equal<Input<Model>['name'], string>>,
];

describe('FormatTransformValue', () => {
  it('accepts a value of T, readonly arrays and built in instances included', () => {
    const accepts = (fn: FormatTransformFn<Model>, value: Model): unknown => fn(value);
    expect(typeof accepts).toBe('function');
  });
});

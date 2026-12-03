// errorData is typed only when an error carries data: the default is `undefined`, and `AnyRpcError` takes every error.
// The `expectTypeOf` and `@ts-expect-error` lines are checked by the `typecheck:test` pass.
import {describe, it, expect, expectTypeOf} from 'vitest';
import {RpcError, FatalError, type AnyRpcError} from '../src/errors.ts';

describe('errorData types', () => {
  it('infer undefined when an error carries no data', () => {
    const error = new RpcError({type: 'not-found', publicMessage: 'no'});
    expectTypeOf(error).toEqualTypeOf<RpcError<'not-found'>>();
    expectTypeOf(error.errorData).toEqualTypeOf<undefined>();
    expect(error.errorData).toBeUndefined();
  });

  it('infer the data type when an error carries data', () => {
    const error = new FatalError({type: 'bad', publicMessage: 'no', errorData: {userId: 'a'}});
    expectTypeOf(error).toEqualTypeOf<FatalError<'bad', {userId: string}>>();
    expectTypeOf(error.errorData).toEqualTypeOf<Readonly<{userId: string}> | undefined>();
    expect(error.errorData).toEqual({userId: 'a'});
  });

  it('let AnyRpcError take an error with or without data', () => {
    const errors: AnyRpcError[] = [
      new RpcError({type: 'plain', publicMessage: 'no'}),
      new RpcError({type: 'typed', publicMessage: 'no', errorData: {count: 1}}),
      new FatalError({type: 'fatal', publicMessage: 'no', errorData: ['x']}),
    ];
    expectTypeOf(errors[0].errorData).toEqualTypeOf<unknown>();
    expect(errors.map((error) => error.errorData)).toEqual([undefined, {count: 1}, ['x']]);
  });

  it('refuse data under a return type that declares none', () => {
    const noData = (): RpcError<'bad'> =>
      // @ts-expect-error `RpcError<'bad'>` carries no errorData, so data needs `RpcError<'bad', {count: number}>`
      new RpcError({type: 'bad', publicMessage: 'no', errorData: {count: 1}});
    const withData = (): RpcError<'bad', {count: number}> =>
      new RpcError({type: 'bad', publicMessage: 'no', errorData: {count: 1}});
    expect(noData().errorData).toEqual(withData().errorData);
  });
});

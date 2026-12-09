// A JSON override must not drop a type's value-level JSON functions, direct or nested: callers ask for them by name.

import {it, expect} from 'vitest';
import {
  createPrepareForJsonFn,
  createRestoreFromJsonFn,
  createJsonEncoderFn,
  createJsonDecoderFn,
  overrideJsonEncoder,
  overrideJsonDecoder,
} from '@mionjs/run-types';

type JsonValueTarget = {readonly __brand: 'jsonValueOverride'; id: bigint; when: Date};
overrideJsonEncoder<JsonValueTarget>((v) => 'OVR' + (v as JsonValueTarget).id.toString());
overrideJsonDecoder<JsonValueTarget>((s) => ({
  __brand: 'jsonValueOverride',
  id: BigInt((s as string).slice(3)),
  when: new Date(0),
}));

type JsonValueParent = {inner: JsonValueTarget};

const target = (): JsonValueTarget => ({__brand: 'jsonValueOverride', id: 7n, when: new Date('2020-01-02T03:04:05.000Z')});

const roundTrip = <T>(prepare: (v: T) => unknown, restore: (v: unknown) => T, value: T): T =>
  restore(JSON.parse(JSON.stringify(prepare(value))));

export function registerJsonValueFnsCase(): void {
  it('JsonValueFns — the encoder override still redirects', () => {
    expect(createJsonEncoderFn<JsonValueTarget>()(target())).toBe('OVR7');
    expect(createJsonDecoderFn<JsonValueTarget>()('OVR7').id).toBe(7n);
  });

  it('JsonValueFns — prepare / restore round-trip the overridden type, clone, mutate and compact', () => {
    const prepared = createPrepareForJsonFn<JsonValueTarget>()(target()) as unknown as {id: unknown};
    expect(prepared.id).toBe('7');
    const cloneRestore = createRestoreFromJsonFn<JsonValueTarget>();
    expect(roundTrip(createPrepareForJsonFn<JsonValueTarget>(), cloneRestore, target())).toEqual(target());
    const mutatePrepare = createPrepareForJsonFn<JsonValueTarget>(undefined, {strategy: 'mutate'});
    const mutateRestore = createRestoreFromJsonFn<JsonValueTarget>(undefined, {strategy: 'mutate'});
    expect(roundTrip(mutatePrepare, mutateRestore, target())).toEqual(target());
    const compactPrepare = createPrepareForJsonFn<JsonValueTarget>(undefined, {strategy: 'compact'});
    const compactRestore = createRestoreFromJsonFn<JsonValueTarget>(undefined, {strategy: 'compact'});
    expect(roundTrip(compactPrepare, compactRestore, target())).toEqual(target());
  });

  it('JsonValueFns — the value-first call shape compiles the same functions', () => {
    expect(createPrepareForJsonFn(target())).toBe(createPrepareForJsonFn<JsonValueTarget>());
    expect(createRestoreFromJsonFn(target())).toBe(createRestoreFromJsonFn<JsonValueTarget>());
  });

  it('JsonValueFns — prepare / restore round-trip the overridden type nested in a parent', () => {
    const value: JsonValueParent = {inner: target()};
    const clone = roundTrip(createPrepareForJsonFn<JsonValueParent>(), createRestoreFromJsonFn<JsonValueParent>(), value);
    expect(clone).toEqual(value);
    const mutatePrepare = createPrepareForJsonFn<JsonValueParent>(undefined, {strategy: 'mutate'});
    const mutateRestore = createRestoreFromJsonFn<JsonValueParent>(undefined, {strategy: 'mutate'});
    expect(roundTrip(mutatePrepare, mutateRestore, {inner: target()})).toEqual(value);
    const compactPrepare = createPrepareForJsonFn<JsonValueParent>(undefined, {strategy: 'compact'});
    const compactRestore = createRestoreFromJsonFn<JsonValueParent>(undefined, {strategy: 'compact'});
    expect(roundTrip(compactPrepare, compactRestore, {inner: target()})).toEqual(value);
  });

  it('JsonValueFns — the default decoder drops undeclared keys around the overridden type', () => {
    const wire = JSON.stringify({
      inner: {...(createPrepareForJsonFn<JsonValueTarget>()(target()) as object), extra: 1},
      extra: 2,
    });
    const decoded = createJsonDecoderFn<JsonValueParent>()(wire) as unknown as {
      inner: JsonValueTarget & {extra?: number};
      extra?: number;
    };
    expect(decoded.extra).toBeUndefined();
    expect(decoded.inner.extra).toBeUndefined();
    expect(decoded.inner.id).toBe(7n);
  });
}

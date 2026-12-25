// An override of a union with `null` must also run where the union sits behind a `?`, which adds `undefined` to it.

import {it, expect} from 'vitest';
import {createValidateFn, overrideValidate} from '@mionjs/run-types';

type SlotTarget = {readonly __brand: 'optionalOverride'; a: number};
type Slot = SlotTarget | null;
overrideValidate<Slot>((v): v is Slot => (v as {a?: number} | null)?.a === 1);

interface Linked {
  readonly __brand: 'optionalLinked';
  a: number;
  next?: Linked | null;
}
overrideValidate<Linked | null>((v): v is Linked | null => (v as {a?: number} | null)?.a === 1);

type Required = {x: Slot};
type Optional = {x?: Slot};
type Tuple = [Slot?];
type Merged = [unknown?] & Slot[];

// The generated body would reject `pass` (no brand) and accept `null`; the override does the opposite.
const pass = {a: 1};

type Validate = (value: unknown) => boolean;

function assertOverride(title: string, validate: Validate, holding: (slot: unknown) => unknown, empty?: unknown): void {
  expect(validate(holding(pass)), `${title}: pass`).toBe(true);
  expect(validate(holding(null)), `${title}: fail`).toBe(false);
  if (empty !== undefined) expect(validate(empty), `${title}: absent`).toBe(true);
}

/** Call inside a describe. */
export function registerOptionalPositionsCase(): void {
  const inObject = (x: unknown) => ({x});
  const inTuple = (x: unknown) => [x];
  const inLinked = (next: unknown) => ({__brand: 'optionalLinked', a: 2, next});

  it('OptionalPositions — required property', () => {
    assertOverride('type', createValidateFn<Required>(), inObject);
    assertOverride('value', createValidateFn({x: null} as Required), inObject);
  });
  it('OptionalPositions — optional property', () => {
    assertOverride('type', createValidateFn<Optional>(), inObject, {});
    assertOverride('value', createValidateFn({} as Optional), inObject, {});
  });
  it('OptionalPositions — optional tuple slot', () => {
    assertOverride('type', createValidateFn<Tuple>(), inTuple, []);
    assertOverride('value', createValidateFn([] as Tuple), inTuple, []);
  });
  it('OptionalPositions — slot two tuples share', () => {
    assertOverride('type', createValidateFn<Merged>(), inTuple, []);
    assertOverride('value', createValidateFn([] as unknown as Merged), inTuple, []);
  });
  it('OptionalPositions — optional property that closes a cycle', () => {
    assertOverride('type', createValidateFn<Linked>(), inLinked, {__brand: 'optionalLinked', a: 2});
    assertOverride('value', createValidateFn({} as Linked), inLinked, {__brand: 'optionalLinked', a: 2});
  });
}

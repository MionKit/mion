// An override of a union with `null` must also run where the union sits behind a `?`, which adds `undefined` to it.

import {it} from 'vitest';
import {createValidateFn, overrideValidate} from '@mionjs/run-types';
import {assertValidateOverride} from './overrideAsserts.ts';

type SlotTarget = {readonly __brand: 'optionalOverride'; a: number};
type Slot = SlotTarget | null;
overrideValidate<Slot>((v): v is Slot => (v as {a?: number} | null)?.a === 1);

interface Linked {
  readonly __brand: 'optionalLinked';
  a: number;
  next?: Linked | null;
}
overrideValidate<Linked | null>((v): v is Linked | null => (v as {a?: number} | null)?.a === 1);

type RequiredSlot = {x: Slot};
type OptionalSlot = {x?: Slot};
type Tuple = [Slot?];
type Merged = [unknown?] & Slot[];

// The generated body would reject `pass` (no brand) and accept `null`; the override does the opposite.
const pass = {a: 1};

/** Call inside a describe. */
export function registerOptionalPositionsCase(): void {
  it('OptionalPositions — required property', () => {
    const validateSamples = {pass: [{x: pass}], fail: [{x: null}]};
    assertValidateOverride({title: 'type', validate: () => createValidateFn<RequiredSlot>(), validateSamples});
    assertValidateOverride({title: 'value', validate: () => createValidateFn({x: null} as RequiredSlot), validateSamples});
  });
  it('OptionalPositions — optional property', () => {
    const validateSamples = {pass: [{x: pass}, {}], fail: [{x: null}]};
    assertValidateOverride({title: 'type', validate: () => createValidateFn<OptionalSlot>(), validateSamples});
    assertValidateOverride({title: 'value', validate: () => createValidateFn({} as OptionalSlot), validateSamples});
  });
  it('OptionalPositions — optional tuple slot', () => {
    const validateSamples = {pass: [[pass], []], fail: [[null]]};
    assertValidateOverride({title: 'type', validate: () => createValidateFn<Tuple>(), validateSamples});
    assertValidateOverride({title: 'value', validate: () => createValidateFn([] as Tuple), validateSamples});
  });
  it('OptionalPositions — slot two tuples share', () => {
    const validateSamples = {pass: [[pass], []], fail: [[null]]};
    assertValidateOverride({title: 'type', validate: () => createValidateFn<Merged>(), validateSamples});
    assertValidateOverride({title: 'value', validate: () => createValidateFn([null] as Merged), validateSamples});
  });
  it('OptionalPositions — optional property that closes a cycle', () => {
    const linked: Linked = {__brand: 'optionalLinked', a: 2};
    const validateSamples = {pass: [{...linked, next: pass}, linked], fail: [{...linked, next: null}]};
    assertValidateOverride({title: 'type', validate: () => createValidateFn<Linked>(), validateSamples});
    assertValidateOverride({title: 'value', validate: () => createValidateFn(linked), validateSamples});
  });
}

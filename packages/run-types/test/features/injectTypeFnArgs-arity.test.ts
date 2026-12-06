// Type-level guard for the InjectTypeFnArgs fn-key arity: markers.ts stands `F1`…`F12` in for "any list"
// because a TS alias cannot be variadic. Every other test resolves an INDEPENDENT overlay copy of the marker,
// so only this file catches a narrowing of the real `@mionjs/run-types` type: it reaches src/index.ts through
// the `source` condition the package tsconfig declares, so a narrowing fails `typecheck:test` and CI.
import {describe, expect, it} from 'vitest';
import type {InjectTypeFnArgs} from '@mionjs/run-types';

// Six families: if markers.ts takes fewer, this reports "Expected N type arguments, but got 7".
type SixFamilyMarker = InjectTypeFnArgs<
  {id: number},
  'validationErrors',
  'jsonDecoder',
  'jsonEncoder',
  'validateStrict',
  'removeUnknownKeys',
  'validationErrorsStrict'
>;

// A twelve-family alias pins the current F12 cap boundary (all distinct). It is
// well beyond any realistic marker but proves the full declared arity resolves.
type TwelveFamilyMarker = InjectTypeFnArgs<
  {id: number},
  'validate',
  'validationErrors',
  'jsonDecoder',
  'jsonEncoder',
  'validateStrict',
  'removeUnknownKeys',
  'validationErrorsStrict',
  'restoreFromJsonClone',
  'formatTransform',
  'compactForJson',
  'compactFromJson',
  'prepareForJsonMutate'
>;

// Instantiate the aliases so the arity is actually checked (a bare unused type
// alias can be under-checked). A several-family slot holds an array of entries,
// so an empty array satisfies it.
const sixFamilyGuard: SixFamilyMarker = [];
const twelveFamilyGuard: TwelveFamilyMarker = [];

describe('InjectTypeFnArgs fn-key arity (real @mionjs/run-types type)', () => {
  it('accepts far more than three families (regression guard, enforced at typecheck:test)', () => {
    // The real assertion is the typecheck above; these keep the file a live test
    // and stop the guards being tree-shaken as unused.
    expect(Array.isArray(sixFamilyGuard)).toBe(true);
    expect(Array.isArray(twelveFamilyGuard)).toBe(true);
  });
});

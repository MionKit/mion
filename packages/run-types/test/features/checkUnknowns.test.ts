// The load-bearing suite is PARITY: the fused validator must agree with the plain one plus an in-test key walk.
// The nested-named-type case catches a rebuild as a compile-time VARIANT, which would only reach the root object.

import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import {undeclaredKeyErrors, type DeclaredKeys} from '../suites/strict-validation/Strict.ts';

describe('checkUnknowns — createValidateFn', () => {
  it('accepts a value with exactly the declared keys', () => {
    const isUser = createValidateFn<{a: string; b: number}>(undefined, {checkUnknowns: true});
    expect(isUser({a: 'x', b: 1})).toBe(true);
  });

  it('rejects an extra key the plain validator accepts', () => {
    const isUser = createValidateFn<{a: string; b: number}>(undefined, {checkUnknowns: true});
    const isUserLoose = createValidateFn<{a: string; b: number}>();
    expect(isUserLoose({a: 'x', b: 1, extra: true})).toBe(true);
    expect(isUser({a: 'x', b: 1, extra: true})).toBe(false);
  });

  it('still rejects a type mismatch', () => {
    const isUser = createValidateFn<{a: string; b: number}>(undefined, {checkUnknowns: true});
    expect(isUser({a: 'x', b: 'not a number'})).toBe(false);
  });

  // The whole reason this ships as a family rather than a variant: a NAMED
  // nested type is emitted as its own entry and dependency-called, so a
  // root-scoped variant would leave it checked by the plain validator and miss
  // the extra key entirely.
  it('rejects an extra key on a NAMED nested type', () => {
    type Address = {street: string; city: string};
    type Person = {name: string; address: Address};
    const isPerson = createValidateFn<Person>(undefined, {checkUnknowns: true});
    expect(isPerson({name: 'Ada', address: {street: 'A', city: 'B'}})).toBe(true);
    expect(isPerson({name: 'Ada', address: {street: 'A', city: 'B', zip: '1'}})).toBe(false);
  });

  it('rejects an extra key on an inline nested object', () => {
    const isPerson = createValidateFn<{name: string; address: {street: string}}>(undefined, {checkUnknowns: true});
    expect(isPerson({name: 'Ada', address: {street: 'A', extra: 1}})).toBe(false);
  });

  it('rejects an extra key inside an array element', () => {
    const isList = createValidateFn<{items: {id: number}[]}>(undefined, {checkUnknowns: true});
    expect(isList({items: [{id: 1}, {id: 2}]})).toBe(true);
    expect(isList({items: [{id: 1}, {id: 2, extra: true}]})).toBe(false);
  });

  it('accepts any key on an index-signature shape', () => {
    // Every key matching the index IS declared, so nothing can be "unknown".
    const isRecord = createValidateFn<Record<string, number>>(undefined, {checkUnknowns: true});
    expect(isRecord({a: 1, b: 2, anythingElse: 3})).toBe(true);
  });

  it('matches keys with two spaces or semicolons in a row as written', () => {
    type Spaced = {'first  name': string; 'a;;b': number};
    const isSpaced = createValidateFn<Spaced>(undefined, {checkUnknowns: true});
    const errors = createGetValidationErrorsFn<Spaced>(undefined, {checkUnknowns: true});
    expect(isSpaced({'first  name': 'Ada', 'a;;b': 1})).toBe(true);
    expect(errors({'first  name': 'Ada', 'a;;b': 1})).toEqual([]);
    expect(isSpaced({'first name': 'Ada', 'a;;b': 1})).toBe(false);
    expect(errors({'first  name': 'Ada', 'a;b': 1})).toEqual([
      {path: ['a;;b'], expected: 'number'},
      {path: ['a;b'], expected: 'never'},
    ]);
  });

  it('handles a shape with optional properties', () => {
    const isUser = createValidateFn<{a: string; b?: number}>(undefined, {checkUnknowns: true});
    expect(isUser({a: 'x'})).toBe(true);
    expect(isUser({a: 'x', b: 1})).toBe(true);
    expect(isUser({a: 'x', extra: true})).toBe(false);
  });

  it('leaves the plain validator untouched', () => {
    const isUserLoose = createValidateFn<{a: string}>();
    expect(isUserLoose({a: 'x', extra: 1})).toBe(true);
  });
});

describe('checkUnknowns — createGetValidationErrorsFn', () => {
  it('reports no errors for a clean value', () => {
    const errorsOf = createGetValidationErrorsFn<{a: string}>(undefined, {checkUnknowns: true});
    expect(errorsOf({a: 'x'})).toEqual([]);
  });

  it('reports an undeclared key as expected never', () => {
    const errorsOf = createGetValidationErrorsFn<{a: string}>(undefined, {checkUnknowns: true});
    expect(errorsOf({a: 'x', extra: 1})).toEqual([{path: ['extra'], expected: 'never'}]);
  });

  it('reports an undeclared key on a NAMED nested type with the right path', () => {
    type Address = {street: string};
    type Person = {name: string; address: Address};
    const errorsOf = createGetValidationErrorsFn<Person>(undefined, {checkUnknowns: true});
    expect(errorsOf({name: 'Ada', address: {street: 'A', zip: '1'}})).toEqual([{path: ['address', 'zip'], expected: 'never'}]);
  });

  it('reports both a type error and an undeclared key', () => {
    const errorsOf = createGetValidationErrorsFn<{a: string}>(undefined, {checkUnknowns: true});
    const errors = errorsOf({a: 1, extra: true});
    expect(errors).toContainEqual({path: ['a'], expected: 'string'});
    expect(errors).toContainEqual({path: ['extra'], expected: 'never'});
  });
});

// One walk cannot group errors by kind, so they interleave per node; pinned so a new order is a decision.
describe('checkUnknowns — error order', () => {
  it('interleaves per node in walk order rather than grouping by kind', () => {
    type Inner = {x: string};
    type Outer = {inner: Inner; y: string};
    const errorsOf = createGetValidationErrorsFn<Outer>(undefined, {checkUnknowns: true});
    const errors = errorsOf({inner: {x: 1, innerExtra: true}, y: 2, outerExtra: true});

    // The inner node is fully reported (its type error AND its unknown key)
    // before the walk returns to the outer node's remaining property.
    expect(errors).toEqual([
      {path: ['inner', 'x'], expected: 'string'},
      {path: ['inner', 'innerExtra'], expected: 'never'},
      {path: ['y'], expected: 'string'},
      {path: ['outerExtra'], expected: 'never'},
    ]);
  });
});

describe('checkUnknowns — parity with the plain validator plus a key walk', () => {
  type Address = {street: string; city: string};
  type Person = {name: string; age: number; address: Address; tags?: string[]};

  const isPersonStrict = createValidateFn<Person>(undefined, {checkUnknowns: true});
  const isPerson = createValidateFn<Person>();
  const personKeys: DeclaredKeys = {name: null, age: null, address: {street: null, city: null}, tags: null};
  const keyErrors = (value: unknown) => undeclaredKeyErrors(value, personKeys);
  const hasUnknown = (value: unknown) => keyErrors(value).length > 0;

  const errorsStrict = createGetValidationErrorsFn<Person>(undefined, {checkUnknowns: true});
  const typeErrors = createGetValidationErrorsFn<Person>();

  // Admitted by the object guard. A Map or Date has no enumerable keys; an array's indexes are undeclared keys.
  const objectCorpus: unknown[] = [
    {name: 'Ada', age: 36, address: {street: 'A', city: 'B'}},
    {name: 'Ada', age: 36, address: {street: 'A', city: 'B'}, tags: ['x']},
    {name: 'Ada', age: 36, address: {street: 'A', city: 'B'}, extra: true},
    {name: 'Ada', age: 36, address: {street: 'A', city: 'B', zip: '1'}},
    {name: 'Ada', age: 'not a number', address: {street: 'A', city: 'B'}},
    {name: 'Ada', age: 36, address: {street: 'A'}},
    {name: 'Ada', age: 36, address: {street: 'A', city: 'B', zip: '1'}, extra: 1},
    {},
    [],
    [{name: 'Ada'}],
    Object.assign([], {name: 'Ada', age: 36, address: {street: 'A', city: 'B'}}),
    Object.assign([1], {name: 'Ada', age: 36, address: {street: 'A', city: 'B'}}),
    new Map(),
    new Date(),
  ];

  // Rejected by the object guard: no undeclared keys, so both oracles cover them.
  const primitiveCorpus: unknown[] = [null, undefined, 'a string', 42];

  it.each([...objectCorpus, ...primitiveCorpus].map((value, index) => [index, value] as const))(
    'validator agrees with isT(v) && !hasUnknown(v) — case %i',
    (_index, value) => {
      expect(isPersonStrict(value)).toBe(isPerson(value) && !hasUnknown(value));
    }
  );

  // Compared as SETS: the fused walk interleaves entries the reference groups.
  it.each([...objectCorpus, ...primitiveCorpus].map((value, index) => [index, value] as const))(
    'error report matches verr + the key walk as a set — case %i',
    (_index, value) => {
      const fused = errorsStrict(value);
      const composed = [...typeErrors(value), ...keyErrors(value)];
      const sortKey = (error: {path: unknown[]; expected: string}) => JSON.stringify([error.path, error.expected]);
      expect(fused.map(sortKey).sort()).toEqual(composed.map(sortKey).sort());
    }
  );

  // A value the object guard rejects never reaches the key check, so the fused
  // report must be exactly the plain type-error report, and must never throw.
  it.each(primitiveCorpus.map((value, index) => [index, value] as const))(
    'guard-rejected input reports only the type error — case %i',
    (_index, value) => {
      expect(() => errorsStrict(value)).not.toThrow();
      expect(errorsStrict(value)).toEqual(typeErrors(value));
    }
  );
});

// ============================================================================
// Arrays
// ============================================================================
//
// An array never reaches an unknown-key check, and nothing in the fused families
// arranges that — `validate` already does, and did before this feature existed.
// A shape with a required property rejects an array on the property check (an
// array has no `a`), and a shape without one (all-optional, index signature,
// empty) carries the `[object Object]` brand guard, which excludes arrays
// outright. That split is a deliberate optimisation in emitObjectValidate: the
// guard is only worth emitting where a required property is not already doing
// the job.
//
// The one shape that slips through is a type whose required property is one
// arrays really have (`{length: number}`, `{0: string}`). Behaviour there is
// undefined and not worth defining: you cannot express such a value in JSON as
// anything but an array, and an array has no undeclared properties to find.

describe('checkUnknowns — arrays', () => {
  it('rejects an array for a shape with a required property', () => {
    const isUser = createValidateFn<{a: string}>(undefined, {checkUnknowns: true});
    expect(isUser([])).toBe(false);
    expect(isUser([1, 2])).toBe(false);
    expect(isUser(['x'])).toBe(false);
  });

  it('rejects an array for an all-optional shape', () => {
    const isOpt = createValidateFn<{a?: string}>(undefined, {checkUnknowns: true});
    expect(isOpt({})).toBe(true);
    expect(isOpt([])).toBe(false);
    expect(isOpt([1, 2])).toBe(false);
  });

  it('rejects an array for an index-signature shape', () => {
    const isRec = createValidateFn<Record<string, number>>(undefined, {checkUnknowns: true});
    expect(isRec({a: 1})).toBe(true);
    expect(isRec([])).toBe(false);
    expect(isRec([1, 2])).toBe(false);
  });

  // A DECLARED array is a different thing entirely: it is walked, and each
  // element carries its own key check. Pinned because it would be easy to
  // "simplify" the rule above into one that stops checking every list.
  it('descends into the elements of a declared array', () => {
    type Item = {a: string};
    const isItems = createValidateFn<Item[]>(undefined, {checkUnknowns: true});
    const itemErrors = createGetValidationErrorsFn<Item[]>(undefined, {checkUnknowns: true});
    expect(isItems([{a: 'x'}])).toBe(true);
    expect(isItems([{a: 'x', evil: 1}])).toBe(false);
    expect(itemErrors([{a: 'x', evil: 1}])).toEqual([{path: [0, 'evil'], expected: 'never'}]);
  });

  it('descends into an array held by a property', () => {
    type Holder = {items: {a: string}[]};
    const isHolder = createValidateFn<Holder>(undefined, {checkUnknowns: true});
    const holderErrors = createGetValidationErrorsFn<Holder>(undefined, {checkUnknowns: true});
    expect(isHolder({items: [{a: 'x'}]})).toBe(true);
    expect(isHolder({items: [{a: 'x', evil: 1}]})).toBe(false);
    expect(holderErrors({items: [{a: 'x', evil: 1}]})).toEqual([{path: ['items', 0, 'evil'], expected: 'never'}]);
  });

  it('descends into a tuple element', () => {
    type Pair = [{a: string}, {a: string}];
    const isPair = createValidateFn<Pair>(undefined, {checkUnknowns: true});
    expect(isPair([{a: 'x'}, {a: 'y'}])).toBe(true);
    expect(isPair([{a: 'x'}, {a: 'y', evil: 1}])).toBe(false);
  });
});

// ============================================================================
// Unions of named interfaces — the case with the most room for a trick
// ============================================================================
//
// A union is where "which keys are declared?" stops having one answer, so it is
// the shape most likely to hide a hole. Named interfaces specifically: each
// member compiles to its OWN entry and is dependency-called, which is exactly
// where two separate bugs have already hidden in this family.
//
// The fused validator inherits validate's OR chain, so each arm carries ITS OWN
// key check and nothing is pooled:
//
//   vst_Cat: (… v.kind==='cat' && typeof v.meows==='boolean' && cntEK(v) === 2)
//   vst_Dog: (… v.kind==='dog' && Number.isFinite(v.barks)   && cntEK(v) === 2)
//
// A codec never validates, so it pools every member's keys; the two DISAGREE on another member's key.

interface Cat {
  kind: 'cat';
  meows: boolean;
}
interface Dog {
  kind: 'dog';
  barks: number;
}
type Pet = Cat | Dog;

interface Circle {
  shape: 'circle';
  r: number;
}
interface Square {
  shape: 'square';
  side: number;
}
interface Tri {
  shape: 'tri';
  base: number;
  height: number;
}
type Shape = Circle | Square | Tri;

describe('checkUnknowns — unions of named interfaces', () => {
  const isPet = createValidateFn<Pet>(undefined, {checkUnknowns: true});

  it('accepts each member with exactly its own keys', () => {
    expect(isPet({kind: 'cat', meows: true})).toBe(true);
    expect(isPet({kind: 'dog', barks: 3})).toBe(true);
  });

  // The property this suite exists for: a key belonging to NO member is
  // rejected, whichever member the value matched.
  it('rejects a key that belongs to no member at all', () => {
    expect(isPet({kind: 'cat', meows: true, evil: 1})).toBe(false);
    expect(isPet({kind: 'dog', barks: 3, evil: 1})).toBe(false);
  });

  it('rejects a key that belongs to the OTHER member', () => {
    // `barks` is Dog's. The value matched Cat, so by Cat it is undeclared.
    expect(isPet({kind: 'cat', meows: true, barks: 3})).toBe(false);
    expect(isPet({kind: 'dog', barks: 3, meows: true})).toBe(false);
  });

  it('still rejects what the plain validator rejects', () => {
    expect(isPet({kind: 'fish', meows: true})).toBe(false); // outside the union
    expect(isPet({kind: 'cat'})).toBe(false); // missing its own property
    expect(isPet({kind: 'cat', meows: 'yes'})).toBe(false); // wrong type
    expect(isPet(null)).toBe(false);
    expect(isPet('not an object')).toBe(false);
  });

  it('holds with three members, and with the member that has two properties', () => {
    const isShape = createValidateFn<Shape>(undefined, {checkUnknowns: true});
    expect(isShape({shape: 'tri', base: 1, height: 2})).toBe(true);
    expect(isShape({shape: 'tri', base: 1, height: 2, evil: 1})).toBe(false);
    // `side` is Square's, so it is undeclared on the Tri branch this matched.
    expect(isShape({shape: 'tri', base: 1, height: 2, side: 9})).toBe(false);
    expect(isShape({shape: 'circle', r: 1, base: 2})).toBe(false);
  });

  // DELIBERATE DIVERGENCE: the fused validator follows the matched branch, the merged allowlist does not.
  it('is STRICTER than validate + the merged allowlist on a mixed-member value', () => {
    const loose = createValidateFn<Pet>();
    const mergedKeys: DeclaredKeys = {kind: null, meows: null, barks: null};
    const hasUnknown = (value: unknown) => undeclaredKeyErrors(value, mergedKeys).length > 0;
    const mixed = {kind: 'cat', meows: true, barks: 3};

    expect(loose(mixed) && !hasUnknown(mixed)).toBe(true); // the merged allowlist admits it
    expect(isPet(mixed)).toBe(false); // the per-branch check does not

    // A key in NO member is rejected by BOTH, which is the part that must never
    // drift: the divergence is only ever about another member's key.
    const alien = {kind: 'cat', meows: true, evil: 1};
    expect(loose(alien) && !hasUnknown(alien)).toBe(false);
    expect(isPet(alien)).toBe(false);
  });

  it('reports the undeclared key, and reports nothing when the value is clean', () => {
    const errorsStrictPet = createGetValidationErrorsFn<Pet>(undefined, {checkUnknowns: true});
    expect(errorsStrictPet({kind: 'cat', meows: true})).toEqual([]);
    expect(errorsStrictPet({kind: 'cat', meows: true, evil: 1}).length).toBeGreaterThan(0);
  });

  // The validator and its error twin must never disagree: a caller that gets a
  // rejection and then asks why must not be handed an empty list.
  it('validator and error report agree on every sample', () => {
    const errorsStrictPet = createGetValidationErrorsFn<Pet>(undefined, {checkUnknowns: true});
    const samples: unknown[] = [
      {kind: 'cat', meows: true},
      {kind: 'dog', barks: 3},
      {kind: 'cat', meows: true, evil: 1},
      {kind: 'cat', meows: true, barks: 3},
      {kind: 'fish', meows: true},
      {kind: 'cat'},
      null,
      'not an object',
      [],
    ];
    for (const value of samples) {
      expect(errorsStrictPet(value).length === 0, `disagreement on ${JSON.stringify(value)}`).toBe(isPet(value));
    }
  });
});

// A dropped non-data member is not a key: counting it let `{b, x}` pass the key-count check for `{a: symbol; b}`.
describe('checkUnknowns — a dropped non-data member', () => {
  type WithSymbol = {a: symbol; b: number};
  const sample: WithSymbol = {a: Symbol('a'), b: 1};

  it('rejects an extra key standing in for the dropped member (static shape)', () => {
    const isStrict = createValidateFn<WithSymbol>(undefined, {checkUnknowns: true});
    expect(isStrict({b: 1})).toBe(true);
    expect(isStrict({b: 1, x: 1})).toBe(false);
  });

  it('rejects an extra key standing in for the dropped member (value shape)', () => {
    const isStrict = createValidateFn(sample, {checkUnknowns: true});
    expect(isStrict({b: 1})).toBe(true);
    expect(isStrict({b: 1, x: 1})).toBe(false);
  });

  // The validator checks the data-only view, so a present non-data member is an unknown key.
  it('rejects a value carrying the dropped member (static shape)', () => {
    expect(createValidateFn<WithSymbol>(undefined, {checkUnknowns: true})(sample)).toBe(false);
    expect(
      createValidateFn<{p: Promise<number>; b: number}>(undefined, {checkUnknowns: true})({p: Promise.resolve(1), b: 1})
    ).toBe(false);
    expect(createValidateFn<{r: RegExp; b: number}>(undefined, {checkUnknowns: true})({r: /x/, b: 1})).toBe(false);
  });

  it('rejects a value carrying the dropped member (value shape)', () => {
    expect(createValidateFn(sample, {checkUnknowns: true})(sample)).toBe(false);
    const withPromise: {p: Promise<number>; b: number} = {p: Promise.resolve(1), b: 1};
    expect(createValidateFn(withPromise, {checkUnknowns: true})(withPromise)).toBe(false);
    const withRegExp: {r: RegExp; b: number} = {r: /x/, b: 1};
    expect(createValidateFn(withRegExp, {checkUnknowns: true})(withRegExp)).toBe(false);
  });

  it('treats a Promise member like a function member (static shape)', () => {
    const isStrict = createValidateFn<{p: Promise<number>; b: number}>(undefined, {checkUnknowns: true});
    const isWithFn = createValidateFn<{p: () => void; b: number}>(undefined, {checkUnknowns: true});
    for (const value of [{b: 1}, {b: 1, x: 1}, {b: 1, p: 1}]) expect(isStrict(value)).toBe(isWithFn(value));
  });

  it('treats a Promise member like a function member (value shape)', () => {
    const withPromise: {p: Promise<number>; b: number} = {p: Promise.resolve(1), b: 1};
    const withFn: {p: () => void; b: number} = {p: () => undefined, b: 1};
    const isStrict = createValidateFn(withPromise, {checkUnknowns: true});
    const isWithFn = createValidateFn(withFn, {checkUnknowns: true});
    for (const value of [{b: 1}, {b: 1, x: 1}, {b: 1, p: 1}]) expect(isStrict(value)).toBe(isWithFn(value));
  });
});

// A class prop that JS does not list is still declared. A plain object answers from its count, and both agree.
describe('checkUnknowns — declared props that are not own enumerable keys', () => {
  interface G {
    id: number;
    name: string;
  }
  class WithGetter {
    get id() {
      return 1;
    }
    name = 'a';
  }
  class WithGetterExtra extends WithGetter {
    extra = 1;
  }
  const hidden = (extra: boolean) => {
    const value: Record<string, unknown> = {name: 'a'};
    Object.defineProperty(value, 'id', {value: 1, enumerable: false});
    if (extra) value.extra = 1;
    return value;
  };
  const inherited = (extra: boolean) => {
    const value = Object.create(extra ? {id: 1, extra: 1} : {id: 1});
    value.name = 'a';
    return value;
  };
  const samples = () => [new WithGetter(), new WithGetterExtra(), hidden(false), hidden(true), inherited(false), inherited(true)];
  const extraError = [{path: ['extra'], expected: 'never'}];
  const shapeError = [{path: [], expected: 'objectLiteral'}];

  function expectAgreement(isStrict: (value: unknown) => boolean, errorsStrict: (value: unknown) => unknown[]) {
    for (const value of samples()) expect(errorsStrict(value).length === 0).toBe(isStrict(value));
  }

  it('validate and errors agree on an all-required shape (static shape)', () => {
    const isStrict = createValidateFn<G>(undefined, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn<G>(undefined, {checkUnknowns: true});
    expectAgreement(isStrict, errorsStrict);
    expect([isStrict(new WithGetter()), errorsStrict(new WithGetter())]).toEqual([true, []]);
    expect([isStrict(new WithGetterExtra()), errorsStrict(new WithGetterExtra())]).toEqual([false, extraError]);
    expect([isStrict(hidden(false)), errorsStrict(hidden(false))]).toEqual([false, shapeError]);
    // Known limit: the extra key fills the count of a plain object, and only an in-process value can hide a key.
    expect([isStrict(hidden(true)), errorsStrict(hidden(true))]).toEqual([true, []]);
    expect([isStrict(inherited(false)), errorsStrict(inherited(false))]).toEqual([true, []]);
    expect([isStrict(inherited(true)), errorsStrict(inherited(true))]).toEqual([false, extraError]);
    expect([isStrict({id: 1, name: 'a', extra: 1}), errorsStrict({id: 1, name: 'a', extra: 1})]).toEqual([false, extraError]);
    expect([isStrict({id: 1, name: 'a'}), errorsStrict({id: 1, name: 'a'})]).toEqual([true, []]);
  });

  it('validate and errors agree on an all-required shape (value shape)', () => {
    const sample: G = {id: 1, name: 'a'};
    const isStrict = createValidateFn(sample, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn(sample, {checkUnknowns: true});
    expectAgreement(isStrict, errorsStrict);
    expect([isStrict(new WithGetter()), errorsStrict(new WithGetter())]).toEqual([true, []]);
    expect([isStrict(new WithGetterExtra()), errorsStrict(new WithGetterExtra())]).toEqual([false, extraError]);
    expect([isStrict(hidden(false)), errorsStrict(hidden(false))]).toEqual([false, shapeError]);
    // Known limit: the extra key fills the count of a plain object, and only an in-process value can hide a key.
    expect([isStrict(hidden(true)), errorsStrict(hidden(true))]).toEqual([true, []]);
    expect([isStrict(inherited(false)), errorsStrict(inherited(false))]).toEqual([true, []]);
    expect([isStrict(inherited(true)), errorsStrict(inherited(true))]).toEqual([false, extraError]);
    expect([isStrict({id: 1, name: 'a', extra: 1}), errorsStrict({id: 1, name: 'a', extra: 1})]).toEqual([false, extraError]);
    expect([isStrict({id: 1, name: 'a'}), errorsStrict({id: 1, name: 'a'})]).toEqual([true, []]);
  });

  it('caps unknown keys without a shape error (static shape)', () => {
    interface Wide {
      a: number;
      b: number;
      c: number;
    }
    const errorsStrict = createGetValidationErrorsFn<Wide>(undefined, {checkUnknowns: true});
    const many: Record<string, number> = {a: 1, b: 1, c: 1};
    for (let i = 0; i < 20; i++) many[`x${i}`] = 1;
    const report = errorsStrict(many);
    expect(report.at(-1)).toEqual({path: [], expected: 'tooManyUnknownKeys'});
    expect(report.some((error) => error.expected === 'objectLiteral')).toBe(false);
  });

  it('validate and errors agree with an optional prop (static shape)', () => {
    const isStrict = createValidateFn<G & {note?: string}>(undefined, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn<G & {note?: string}>(undefined, {checkUnknowns: true});
    expectAgreement(isStrict, errorsStrict);
  });

  it('validate and errors agree with an optional prop (value shape)', () => {
    const sample: G & {note?: string} = {id: 1, name: 'a'};
    const isStrict = createValidateFn(sample, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn(sample, {checkUnknowns: true});
    expectAgreement(isStrict, errorsStrict);
  });
});

describe('checkUnknowns — an all-required class with a hidden field', () => {
  class Point {
    x = 1;
    y = 2;
  }
  const hiddenX = () => {
    const point = new Point();
    Object.defineProperty(point, 'x', {value: 1, enumerable: false});
    return point;
  };

  it('both accept the hidden field (static shape)', () => {
    const isStrict = createValidateFn<Point>(undefined, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn<Point>(undefined, {checkUnknowns: true});
    expect([isStrict(new Point()), errorsStrict(new Point())]).toEqual([true, []]);
    expect([isStrict(hiddenX()), errorsStrict(hiddenX())]).toEqual([true, []]);
  });

  it('both accept the hidden field (value shape)', () => {
    const sample = new Point();
    const isStrict = createValidateFn(sample, {checkUnknowns: true});
    const errorsStrict = createGetValidationErrorsFn(sample, {checkUnknowns: true});
    expect([isStrict(new Point()), errorsStrict(new Point())]).toEqual([true, []]);
    expect([isStrict(hiddenX()), errorsStrict(hiddenX())]).toEqual([true, []]);
  });
});

// Correctness + instantiation-budget test for `SubstituteSelf` / `Recursive`
// (src/builders/static.ts) — the value-first `circular(…self()…)` type channel.
//
// Lighter than the DataOnly suite (per request): it covers the recursive /
// circular shapes that matter rather than an exhaustive per-branch matrix. Each
// `it` compiles a `Recursive<Body>` (with `Self` placeholders) through the real
// TypeScript compiler (see substituteSelfHarness.ts) and asserts:
//   1. `Self` is tied to the recursion fixpoint (e.g. `next?: Self` becomes
//      `next?: <the type itself>`), proving the knot closes and nothing leaks the
//      `Self` brand;
//   2. the NET instantiation count stays under an absolute budget.
//
// Budgets follow the same one-way ratchet documented in dataonly.compile.test.ts:
// each is the branch's current net; only ever lower it (re-run to see `net=…`).
// `Recursive<Body>` walks the body ONCE (the self-reference is deferred), so the
// numbers are small and flat — a spike means a regression.
//
// ONE REVIEWED EXCEPTION raised every recursive branch (the array/tree branch
// most, 229→1976): sentinel payloads now SURVIVE the substitution. A carrier
// intersection (structural format params, contains / patternProperties /
// propertyNames slots, tuple labels) used to be
// dropped or folded into its base, so a value-first `circular` resolved a
// different structural id than its type-first twin — the bug this pays for.
// Two costs bought it: a
// `ContainsSelf` pre-walk, which returns a non-recursing subtree VERBATIM
// (that is what preserves the carriers, and it makes the no-Self branch
// CHEAPER — it now passes well under its old budget), and a `keyof` sentinel
// lookup on the nodes the cycle runs through, where `keyof` an array
// instantiates the whole `Array<T>` interface. Both are bounded by the
// containers ON the cycle, not by the schema's size. The cheaper probes were
// measured and rejected: an assignability check and an `infer`-based slot read
// each force the deferred recursive type and trip TS2589 on every recursive
// schema. The ratchet stays one-way from these numbers.
//
// A SECOND REVIEWED EXCEPTION raised every branch by 10-32 (1-4%): the walk
// stopped keeping a LIST of builtin classes to leave alone and started deciding
// it by RULE (see `ContainsSelfIn` in src/builders/static.ts). The list was
// always going to be incomplete — it covered Date, RegExp and Temporal, and a
// plain `class Fluent { clone(): Fluent }` broke exactly the same way, as did
// Generator, Iterator, the weak collections and every typed array. Three
// changes replaced it: `any` answers "no Self" instead of matching `Self`; the
// depth cap answers "no Self" instead of "assume Self"; and the cap went 12 to
// 24. What is left is one rule — a schema body is a finite tree and always
// bottoms out, a class's members loop and never do, so anything that does not
// bottom out is left alone. Deleting the list paid part of the cost back
// (keeping it as a fast path measured WORSE: the union costs more to test than
// it saves), and `Date | RegExp` stay named purely as a shortcut for the two
// builtins schemas carry most.
//
// The residual risk is the reverse of the old one: a `Self` 24 or more levels under a probed node is left alone.
// Answering the cap `true` was measured: every class-carrying node reaches the rebuild and the resolver dies past 10 GB.

import {describe, it, expect} from 'vitest';
import {measureSubstituteSelf} from './substituteSelfHarness.ts';

function check(snippet: string, budget: number): number {
  const r = measureSubstituteSelf(snippet);
  expect(r.errors, `snippet should type-check cleanly:\n${snippet}\n→ ${r.errors.join('\n  ')}`).toEqual([]);
  // eslint-disable-next-line no-console
  //console.log(`    net=${String(r.netInstantiations).padStart(4)}  budget=${budget}`);
  expect(
    r.netInstantiations,
    `net instantiations (${r.netInstantiations}) exceeded budget (${budget}) — possible SubstituteSelf cost regression`
  ).toBeLessThanOrEqual(budget);
  return r.netInstantiations;
}

/** `{a0: {a1: … {a<levels-1>: leaf}}}` — one object per level, so nesting depth and the walk's depth counter match. **/
function nest(levels: number, leaf: string): string {
  let out = leaf;
  for (let i = levels - 1; i >= 0; i--) out = `{a${i}: ${out}}`;
  return out;
}

/** The index chain that reads `nest(levels, …)` back down to its leaf. **/
function pathTo(levels: number): string {
  let out = '';
  for (let i = 0; i < levels; i++) out += `['a${i}']`;
  return out;
}

/** Battery variant: asserts the snippet type-checks, with NO budget. Walking a
 *  class to prove it bottoms out is expensive by construction (~158k
 *  instantiations for the 18 below) and that cost is paid HERE, never by a real
 *  schema — a schema body bottoms out in a handful of levels. Budgeting it
 *  would measure the test, not the code. **/
function checkTypesOnly(snippet: string): void {
  const r = measureSubstituteSelf(snippet);
  expect(r.errors, `snippet should type-check cleanly:\n${snippet}\n→ ${r.errors.join('\n  ')}`).toEqual([]);
}

describe('SubstituteSelf / Recursive — recursive-schema correctness + budget', () => {
  it('self-referential object (linked list)', () => {
    check(
      `
      type N = Recursive<{value: number; next?: Self}>;
      type _01 = Expect<Equal<N['value'], number>>;
      type _02 = Expect<Equal<N['next'], N | undefined>>; // Self → the type itself
      `,
      416
    );
  });

  it('recursion through an array (tree)', () => {
    check(
      `
      type Tree = Recursive<{name: string; children: Self[]}>;
      type _01 = Expect<Equal<Tree['name'], string>>;
      type _02 = Expect<Equal<Tree['children'], Tree[]>>;
      `,
      2003
    );
  });

  it('recursion through a readonly array and a readonly tuple keeps readonly', () => {
    check(
      `
      type Tree = Recursive<{children: readonly Self[]}>;
      type _01 = Expect<Equal<Tree['children'], readonly Tree[]>>;
      type Pair = Recursive<{next: readonly [number, Self?]}>;
      type _02 = Expect<Equal<Pair['next'], readonly [number, Pair?]>>;
      type Mutable = Recursive<{children: Self[]}>;
      type _03 = Expect<Equal<Mutable['children'], Mutable[]>>;
      `,
      5441
    );
  });

  it('recursion through a tuple with a rest keeps every slot', () => {
    check(
      `
      type A = Recursive<{p: [string, Self?, ...number[]]}>;
      type _01 = Expect<Equal<A['p'], [string, A?, ...number[]]>>;
      type B = Recursive<{p: readonly [string, ...Self[]]}>;
      type _02 = Expect<Equal<B['p'], readonly [string, ...B[]]>>;
      type C = Recursive<{p: [Self | null, (Self | null)?]}>;
      type _03 = Expect<Equal<C['p'], [C | null, (C | null)?]>>;
      `,
      10792
    );
  });

  it('recursion through a tuple that carries labels or a format keeps both', () => {
    check(
      `
      type Labels<L> = {readonly [__rtLabels]?: L};
      type Format = {readonly [__rtFormatName]?: 'formattedArray'; readonly [__rtFormatParams]?: {minItems: 1}};
      type Contains<C> = {readonly [__rtContains]?: {readonly rt$child: C}};
      type A = Recursive<{p: [Self?, ...string[]] & Labels<readonly ['a', 'b']>}>;
      type _01 = Expect<Equal<A['p'], [A?, ...string[]] & Labels<readonly ['a', 'b']>>>;
      type B = Recursive<{p: [string, (Self | null)?] & Labels<readonly ['a', 'b']>}>;
      type _02 = Expect<Equal<B['p'], [string, (B | null)?] & Labels<readonly ['a', 'b']>>>;
      type C = Recursive<{p: [string, ...Self[]] & Labels<readonly ['a', 'b']> & Format & Contains<Self>}>;
      type _03 = Expect<Equal<C['p'][0], string>>;
      type _04 = Expect<Equal<C['p'] extends [string, ...C[]] ? true : false, true>>;
      type _05 = Expect<Equal<C['p'][typeof __rtContains], Contains<C>[typeof __rtContains]>>;
      `,
      19237
    );
  });

  it('recursion through Map / Set values (gated branch)', () => {
    check(
      `
      type M = Recursive<{id: string; kids: Map<string, Self>}>;
      type _01 = Expect<Equal<M['kids'], Map<string, M>>>;
      type S = Recursive<{id: string; kids: Set<Self>}>;
      type _02 = Expect<Equal<S['kids'], Set<S>>>;
      `,
      1308
    );
  });

  it('deep nested self-reference', () => {
    check(
      `
      type D = Recursive<{a: {b: {c: Self}}; x: string}>;
      type _01 = Expect<Equal<D['a']['b']['c'], D>>;
      type _02 = Expect<Equal<D['x'], string>>;
      `,
      764
    );
  });

  it('recursion through a function (params + return substituted)', () => {
    check(
      `
      type F = Recursive<{x: number; run: (next: Self) => Self}>;
      type _01 = Expect<Equal<F['run'], (next: F) => F>>;
      `,
      522
    );
  });

  it('discriminated union — Self substituted per arm', () => {
    check(
      `
      type U = Recursive<{kind: 'leaf'; val: number} | {kind: 'node'; child: Self}>;
      type _01 = Expect<Equal<Extract<U, {kind: 'node'}>['child'], U>>;
      type _02 = Expect<Equal<Extract<U, {kind: 'leaf'}>['val'], number>>;
      `,
      495
    );
  });

  it('non-recursive body is unchanged (no Self)', () => {
    check(
      `
      type P = Recursive<{a: string; b: number; c: {d: boolean}; when: Date}>;
      type _01 = Expect<Equal<P, {a: string; b: number; c: {d: boolean}; when: Date}>>;
      `,
      290
    );
  });

  // ── The walk battery: the RULE that replaced the leaf list ────────────
  //
  // Left column must be left ALONE (no `Self` inside, so no rebuild — a rebuild
  // is what used to flatten a class into a plain object and move its id).
  // Right column must still be FOUND, or a `Self` brand leaks into the
  // recovered type, which is silent and worse. Both directions matter: a walk
  // that answers "no Self" to everything passes the left column and destroys
  // the feature.
  //
  // `Fluent` is the case a list could never have covered — a plain user class
  // with a self-returning method, which is an ordinary thing to write.
  it('leaves alone everything that does not bottom out', () => {
    checkTypesOnly(
      `
      declare class Fluent { clone(): Fluent; x: number }
      declare class Plain { x: number }
      type Deep = {a: {b: {c: {d: {e: {f: {g: {h: {i: {j: {k: {l: number}}}}}}}}}}}};
      type _01 = Expect<Equal<ContainsSelf<Fluent>, false>>;
      type _02 = Expect<Equal<ContainsSelf<Plain>, false>>;
      type _03 = Expect<Equal<ContainsSelf<Deep>, false>>;
      type _04 = Expect<Equal<ContainsSelf<DataView>, false>>;
      type _05 = Expect<Equal<ContainsSelf<Uint8Array>, false>>;
      type _06 = Expect<Equal<ContainsSelf<BigUint64Array>, false>>;
      type _07 = Expect<Equal<ContainsSelf<ArrayBuffer>, false>>;
      type _08 = Expect<Equal<ContainsSelf<SharedArrayBuffer>, false>>;
      type _09 = Expect<Equal<ContainsSelf<Error>, false>>;
      type _10 = Expect<Equal<ContainsSelf<Generator<string>>, false>>;
      type _11 = Expect<Equal<ContainsSelf<Iterator<string>>, false>>;
      type _12 = Expect<Equal<ContainsSelf<WeakSet<object>>, false>>;
      type _13 = Expect<Equal<ContainsSelf<WeakMap<object, string>>, false>>;
      type _14 = Expect<Equal<ContainsSelf<Date>, false>>;
      type _15 = Expect<Equal<ContainsSelf<RegExp>, false>>;
      type _16 = Expect<Equal<ContainsSelf<{a: string; b: number}>, false>>;
      type _17 = Expect<Equal<ContainsSelf<string[]>, false>>;
      type _18 = Expect<Equal<ContainsSelf<{m: any}>, false>>;
      `
    );
  });

  it('still finds every real Self', () => {
    checkTypesOnly(
      `
      type _01 = Expect<Equal<ContainsSelf<Self>, true>>;
      type _02 = Expect<Equal<ContainsSelf<{next?: Self}>, true>>;
      type _03 = Expect<Equal<ContainsSelf<Self[]>, true>>;
      type _04 = Expect<Equal<ContainsSelf<[string, Self]>, true>>;
      type _05 = Expect<Equal<ContainsSelf<Map<string, Self>>, true>>;
      type _06 = Expect<Equal<ContainsSelf<Set<Self>>, true>>;
      type _07 = Expect<Equal<ContainsSelf<{fn: (a: Self) => string}>, true>>;
      type _08 = Expect<Equal<ContainsSelf<{fn: () => Self}>, true>>;
      type _09 = Expect<Equal<ContainsSelf<{a: {b: {c: {d: Self}}}}>, true>>;
      // Deeper than the OLD cap of 12 and still found — the cap is 24 now.
      type _10 = Expect<Equal<ContainsSelf<{a:{b:{c:{d:{e:{f:{g:{h:{i:{j:{k:{l:{m: Self}}}}}}}}}}}}}>, true>>;
      `
    );
  });

  // ── The depth-cap battery: where the walk stops, and what that costs ──
  //
  // 24 levels without bottoming out means "not a schema body": a body is a finite tree, a class's members loop forever.
  // The cost is a plain object nest that does hold a `Self` past the cap, pinned rather than fixed: answering `true`
  // grows the resolver past 10 GB, and raising 24 only moves these two cases, it removes neither.

  it('the cap falls at exactly 24 levels', () => {
    checkTypesOnly(
      `
      type _01 = Expect<Equal<ContainsSelf<${nest(23, 'Self')}>, true>>;
      type _02 = Expect<Equal<ContainsSelf<${nest(24, 'Self')}>, false>>;
      `
    );
  });

  it("a Self past the cap is left un-substituted (the cap's price)", () => {
    check(
      `
      type Body = ${nest(24, 'Self')};
      type Out = Recursive<Body>;
      type _01 = Expect<Equal<Out, Body>>;              // returned verbatim
      type _02 = Expect<Equal<Out${pathTo(24)}, Self>>; // the Self is still there
      `,
      2014
    );
  });

  // The same nest costs 7x (2014 → 14522) once the walk finds the `Self` and rebuilds all 23 levels.
  it('one level shallower still ties the knot', () => {
    check(
      `
      type Out = Recursive<${nest(23, 'Self')}>;
      type _01 = Expect<Equal<Out${pathTo(23)}, Out>>;
      `,
      14522
    );
  });

  it('a circular schema nested inside another one is left intact', () => {
    check(
      `
      type Inner = Recursive<{v: string; next?: Self}>;
      type Outer = Recursive<{child: Inner; next?: Self}>;
      type _01 = Expect<Equal<Outer['child'], Inner>>;
      type _02 = Expect<Equal<Outer['next'], Outer | undefined>>;
      type _03 = Expect<Equal<NonNullable<Outer['child']['next']>['v'], string>>;
      `,
      3050
    );
  });
});

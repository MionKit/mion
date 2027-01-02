// Per-branch correctness + instantiation-budget test for `DataOnly<T>`.
//
// Each `it` compiles a representative snippet for ONE branch of the mapping
// (src/runtypes/types.ts) through the real TypeScript compiler (see
// dataonlyHarness.ts) and asserts two things:
//   1. it type-checks cleanly — the projection is what we expect (the snippet's
//      `Expect<Equal<…>>` assertions fail to compile otherwise);
//   2. the NET instantiation count (case minus the constant empty-snippet
//      baseline) stays under an absolute budget — a recursion / exponential
//      blowup in that branch spikes the number and reds the test long before it
//      trips the hard TS2589 cap. The numbers are also per-branch data for
//      tuning an individual arm of the mapping.
//
// Each budget IS the branch's current net instantiation count — a one-way
// RATCHET that may only ever be lowered.
//
// ──────────────────── UPDATING A BUDGET — READ THIS ────────────────────
// Budgets are NOT auto-derived; you update them BY HAND. The test prints
// `net=… budget=…` for every branch on each run. After ANY change to DataOnly
// (src/runtypes/types.ts) or to a snippet here, re-run this suite and compare
// each printed `net` to its budget:
//
//   • net WENT DOWN  → you made the branch cheaper. Set its budget to the new
//                      (lower) net to lock the win in.
//   • net UNCHANGED  → nothing to do.
//   • net WENT UP    → a cost regression. Do NOT raise the budget to make the
//                      test pass — that silently defeats the guard. Fix DataOnly
//                      so the net returns to (or below) the current budget.
//
// A budget may ONLY ever be set LOWER than its current value, never higher. (A
// genuinely unavoidable increase — e.g. a deliberate new capability in the
// mapping — is a reviewed exception to call out explicitly in the PR, not the
// default path.) Counts are deterministic because `typescript` is exact-pinned;
// a TS version bump is the one event that re-baselines every branch.

import {describe, it, expect} from 'vitest';
import {measureDataOnly} from './dataonlyHarness.ts';

/** Asserts `snippet` type-checks within `budget` net instantiations; returns the count for tuning budgets. **/
function check(snippet: string, budget: number): number {
  const r = measureDataOnly(snippet);
  expect(r.errors, `snippet should type-check cleanly:\n${snippet}\n→ ${r.errors.join('\n  ')}`).toEqual([]);
  // eslint-disable-next-line no-console
  // console.log(`    net=${String(r.netInstantiations).padStart(5)}  budget=${budget}`);
  expect(
    r.netInstantiations,
    `net instantiations (${r.netInstantiations}) exceeded budget (${budget}) — possible DataOnly recursion/cost regression`
  ).toBeLessThanOrEqual(budget);
  return r.netInstantiations;
}

describe('DataOnly<T> — per-branch correctness + instantiation budget', () => {
  it('atomics & broad kinds kept, symbol stripped', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<string>, string>>;
      type _02 = Expect<Equal<DataOnly<number>, number>>;
      type _03 = Expect<Equal<DataOnly<boolean>, boolean>>;
      type _04 = Expect<Equal<DataOnly<bigint>, bigint>>;
      type _05 = Expect<Equal<DataOnly<null>, null>>;
      type _06 = Expect<Equal<DataOnly<undefined>, undefined>>;
      type _07 = Expect<Equal<DataOnly<'lit'>, 'lit'>>;
      type _08 = Expect<Equal<DataOnly<42>, 42>>;
      type _09 = Expect<Equal<DataOnly<any>, any>>;
      type _10 = Expect<Equal<DataOnly<unknown>, unknown>>;
      type _11 = Expect<Equal<DataOnly<never>, never>>;
      type _12 = Expect<Equal<DataOnly<void>, void>>;
      type _13 = Expect<Equal<DataOnly<object>, object>>;
      type _14 = Expect<Equal<DataOnly<symbol>, never>>;
      `,
      549
    );
  });

  it('Date is kept verbatim by identity; RegExp is not data and strips', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<Date>, Date>>;
      type _02 = Expect<Equal<DataOnly<RegExp>, never>>;
      `,
      98
    );
  });

  it('URL kept verbatim by identity (the built-in DataOnlyNativeExtra row)', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<URL>, URL>>;
      type _02 = Expect<Equal<DataOnly<{link: URL; name: string}>, {link: URL; name: string}>>;
      `,
      226
    );
  });

  // Buffers, DataView and typed arrays are SubKindNonSerializable in the emitter, so DataOnly strips them to `never`.
  // Blob/File/FormData/URLSearchParams are not asserted: DataOnly keeps their object shape, and the harness omits lib.dom.
  it('non-serialisable built-ins stripped to never (buffers + typed arrays)', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<ArrayBuffer>, never>>;
      type _02 = Expect<Equal<DataOnly<SharedArrayBuffer>, never>>;
      type _03 = Expect<Equal<DataOnly<DataView>, never>>;
      type _04 = Expect<Equal<DataOnly<Int8Array>, never>>;
      type _05 = Expect<Equal<DataOnly<Uint8Array>, never>>;
      type _06 = Expect<Equal<DataOnly<Uint8ClampedArray>, never>>;
      type _07 = Expect<Equal<DataOnly<Int16Array>, never>>;
      type _08 = Expect<Equal<DataOnly<Uint16Array>, never>>;
      type _09 = Expect<Equal<DataOnly<Int32Array>, never>>;
      type _10 = Expect<Equal<DataOnly<Uint32Array>, never>>;
      type _11 = Expect<Equal<DataOnly<Float32Array>, never>>;
      type _12 = Expect<Equal<DataOnly<Float64Array>, never>>;
      type _13 = Expect<Equal<DataOnly<BigInt64Array>, never>>;
      type _14 = Expect<Equal<DataOnly<BigUint64Array>, never>>;
      `,
      184
    );
  });

  // Node's Buffer is a Uint8Array subclass, so the `ArrayBufferView` arm above
  // already catches it. Pinned separately because the Go emitter only started
  // agreeing with this in the ESNext-Buffer fix: the Go side now recognises the
  // binary family through what a type EXTENDS, so `Buffer` projects atomically
  // instead of being walked as a plain class. Declared inline — the harness has
  // no @types/node.
  it('Node Buffer stripped to never, like the typed array it is', () => {
    check(
      `
      interface Buffer extends Uint8Array<ArrayBuffer> {write(text: string): number}
      type _01 = Expect<Equal<DataOnly<Buffer>, never>>;
      type _02 = Expect<Equal<DataOnly<{id: number; blob: Buffer}>, {id: number}>>;
      `,
      266
    );
  });

  it('Temporal kept verbatim (via DataOnlyNativeExtra augmentation)', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<Temporal.Instant>, Temporal.Instant>>;
      type _02 = Expect<Equal<DataOnly<Temporal.ZonedDateTime>, Temporal.ZonedDateTime>>;
      type _03 = Expect<Equal<DataOnly<Temporal.PlainDate>, Temporal.PlainDate>>;
      type _04 = Expect<Equal<DataOnly<Temporal.Duration>, Temporal.Duration>>;
      type _05 = Expect<Equal<DataOnly<{at: Temporal.Instant; name: string}>, {at: Temporal.Instant; name: string}>>;
      `,
      340
    );
  });

  it('functions & constructors stripped to never', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<() => void>, never>>;
      type _02 = Expect<Equal<DataOnly<(a: string, b: number) => boolean>, never>>;
      type _03 = Expect<Equal<DataOnly<new (x: number) => Date>, never>>;
      type _04 = Expect<Equal<DataOnly<abstract new () => Date>, never>>;
      `,
      83
    );
  });

  it('Promise / thenables stripped to never', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<Promise<string>>, never>>;
      type _02 = Expect<Equal<DataOnly<Promise<void>>, never>>;
      type _03 = Expect<Equal<DataOnly<Promise<{a: string}>>, never>>;
      type _04 = Expect<Equal<DataOnly<{then: (...a: never[]) => unknown}>, never>>;
      `,
      84
    );
  });

  it('Map / Set — kept as Map/Set, keys & values projected', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<Map<string, number>>, Map<string, number>>>;
      type _02 = Expect<Equal<DataOnly<Set<string>>, Set<string>>>;
      type _03 = Expect<Equal<DataOnly<ReadonlyMap<string, number>>, ReadonlyMap<string, number>>>;
      type _04 = Expect<Equal<DataOnly<ReadonlySet<string>>, ReadonlySet<string>>>;
      // value type's method is stripped — a decoded value can't call it:
      type _05 = Expect<Equal<DataOnly<Map<string, { id: string; greet(): void }>>, Map<string, { id: string }>>>;
      type _06 = Expect<Equal<DataOnly<Set<{ id: string; run(): Promise<void> }>>, Set<{ id: string }>>>;
      // a function-typed value collapses the value type to never:
      type _07 = Expect<Equal<DataOnly<Map<string, () => void>>, Map<string, never>>>;
      `,
      1921
    );
  });

  // The members that aren't data must drop from CHILDREN of collections/unions
  // too, not just top-level object props — otherwise a decoded child would be
  // typed with methods it can't have.
  it('non-data members are stripped from collection / union children', () => {
    check(
      `
      interface WithMethod { id: string; greet(): string }
      type _01 = Expect<Equal<DataOnly<WithMethod[]>, { id: string }[]>>;                 // array element
      type _02 = Expect<Equal<DataOnly<[WithMethod, number]>, [{ id: string }, number]>>; // tuple slot
      type _03 = Expect<Equal<DataOnly<Map<string, WithMethod>>, Map<string, { id: string }>>>; // map value
      type _04 = Expect<Equal<DataOnly<Set<WithMethod>>, Set<{ id: string }>>>;           // set element
      type _05 = Expect<Equal<DataOnly<WithMethod | { n: number; run(): void }>, { id: string } | { n: number }>>; // union member
      // PROOF the method key is gone from the projected child — it cannot be accessed:
      type _06 = Expect<Equal<'greet' extends keyof DataOnly<WithMethod> ? true : false, false>>;
      `,
      2955
    );
  });

  it('arrays — homomorphic, element projected', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<string[]>, string[]>>;
      type _02 = Expect<Equal<DataOnly<number[][]>, number[][]>>;
      type _03 = Expect<Equal<DataOnly<readonly string[]>, string[]>>;
      type _04 = Expect<Equal<DataOnly<(() => void)[]>, never[]>>;
      type _05 = Expect<Equal<DataOnly<{a: string; fn: () => void}[]>, {a: string}[]>>;
      `,
      985
    );
  });

  it('tuples — slots projected in place, modifiers & Parameters<Fn> preserved', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<[string, number]>, [string, number]>>;
      type _02 = Expect<Equal<DataOnly<readonly [string, number]>, [string, number]>>;
      type _03 = Expect<Equal<DataOnly<[a?: string, b?: number]>, [a?: string, b?: number]>>;
      type _04 = Expect<Equal<DataOnly<[name: string, age: number]>, [string, number]>>;
      type _05 = Expect<Equal<DataOnly<[string, () => void]>, [string, never]>>;
      type _06 = Expect<Equal<DataOnly<[]>, []>>;
      type _07 = Expect<Equal<DataOnly<Parameters<(a: string, b: number) => void>>, [a: string, b: number]>>;
      `,
      2987
    );
  });

  it('objects — drop methods / symbol keys / never-valued, keep modifiers', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<{a: string; b: number}>, {a: string; b: number}>>;
      type _02 = Expect<Equal<DataOnly<{a: string; fn: () => void}>, {a: string}>>;
      type _03 = Expect<Equal<DataOnly<{a: string; greet(): string}>, {a: string}>>;
      type _04 = Expect<Equal<DataOnly<{a: string; s: symbol}>, {a: string}>>;
      type _05 = Expect<Equal<DataOnly<{readonly a: string; b?: number}>, {readonly a: string; b?: number}>>;
      type _06 = Expect<Equal<DataOnly<{outer: {inner: string; fn: () => void}}>, {outer: {inner: string}}>>;
      type _07 = Expect<Equal<DataOnly<{p: Promise<string>; a: number}>, {a: number}>>;
      type _08 = Expect<Equal<DataOnly<{a: string; cb?: () => void; m?(): void}>, {a: string}>>;
      type _09 = Expect<Equal<DataOnly<{a: string; p?: Promise<1>; s?: symbol}>, {a: string}>>;
      type _10 = Expect<Equal<DataOnly<{a: string; u?: undefined}>, {a: string; u?: undefined}>>;
      type _11 = Expect<Equal<DataOnly<{a: string; s: symbol | undefined}>, {a: string; s: undefined}>>;
      type _12 = Expect<Equal<DataOnly<{cb?: () => void; name?: string}>, {name?: string}>>;
      type _13 = Expect<Equal<DataOnly<{a: any; p?: any; u?: unknown; f?: () => void}>, {a: any; p?: any; u?: unknown}>>;
      type _14 = Expect<Equal<DataOnly<{[k: string]: Promise<1> | undefined}>, {[k: string]: undefined}>>;
      type _15 = Expect<Equal<DataOnly<{[k: \`x-\${string}\`]: Promise<1> | undefined}>, {[k: \`x-\${string}\`]: undefined}>>;
      `,
      2942
    );
  });

  // What `onlyDataTypes` reports is exactly what these drop; ts-go-runtypes/pkg/reflection/nondata_positions_test.go
  // mirrors each line.
  it('classes — methods, function fields, private members and function getters dropped; statics absent', () => {
    check(
      `
      class C {
        a = 1;
        fn = () => 1;
        m(): number { return 1; }
        get g(): number { return 1; }
        get h(): () => void { return () => {}; }
        private p = 1;
        protected q = 2;
        static s = 3;
      }
      type _01 = Expect<Equal<DataOnly<C>, {a: number; readonly g: number}>>;
      type _02 = Expect<Equal<DataOnly<{c: C}>, {c: {a: number; readonly g: number}}>>;
      `,
      641
    );
  });

  it('__proto__ and symbol index keys dropped; never members and items kept as never', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<{a: string; n: never}>, {a: string; n: never}>>;
      // An optional never reads as undefined, so it stays.
      type _06 = Expect<Equal<DataOnly<{a: string; d?: never}>, {a: string; d?: undefined}>>;
      type _02 = Expect<Equal<DataOnly<{a: string; __proto__: string}>, {a: string}>>;
      type _03 = Expect<Equal<DataOnly<{a: string; [k: symbol]: string}>, {a: string}>>;
      type _04 = Expect<Equal<DataOnly<{x: never[]; y: [number, never]}>, {x: never[]; y: [number, never]}>>;
      type _05 = Expect<Equal<DataOnly<Map<symbol, string>>, Map<never, string>>>;
      `,
      1482
    );
  });

  it('never members kept: nested, class, recursive, joined, and in a generic whose argument is not known yet', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<{a: {b: never}; c?: {d: never}}>, {a: {b: never}; c?: {d: never}}>>;
      class Dead { a!: never; n = 1; m(): void {} }
      type _02 = Expect<Equal<DataOnly<Dead>, {a: never; n: number}>>;
      interface Loop { n: number; next?: Loop; dead?: {x: never; r: Loop} }
      type _03 = Expect<Equal<keyof DataOnly<Loop>, 'n' | 'next' | 'dead'>>;
      type _04 = Expect<Equal<NonNullable<DataOnly<Loop>['dead']>['x'], never>>;
      type _05 = Expect<Equal<DataOnly<{id: string; n: string} & {id: number; n: string}>, {id: never; n: string}>>;
      function read<T extends {n: number}>(row: DataOnly<T & {a: never}>): number { return row.n; }
      type Box<V> = {v: V; f: () => void};
      type _06 = Expect<Equal<DataOnly<Box<never>>, {v: never}>>;
      type _07 = Expect<Equal<DataOnly<Record<string, never>>, Record<string, never>>>;
      type _08 = Expect<Equal<DataOnly<{a: never} | {b: string; s: symbol}>, {a: never} | {b: string}>>;
      `,
      3145
    );
  });

  // Known gaps, kept on purpose: every generated function drops a value holding non-data only deeper inside (a
  // property, index value or union member), and refuses a root left with nothing. DataOnly keeps these shapes.
  it('known gaps: a value holding non-data only deeper inside is kept', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<{a: string; b: symbol[]}>, {a: string; b: never[]}>>;
      type _02 = Expect<Equal<DataOnly<{a: string; b: {c: symbol}}>, {a: string; b: {}}>>;
      type _03 = Expect<Equal<DataOnly<{a: string; r: Record<string, symbol>}>, {a: string; r: {}}>>;
      type _04 = Expect<Equal<DataOnly<{s: symbol}>, {}>>;
      `,
      857
    );
  });

  it('past its depth budget DataOnly keeps the rest as is', () => {
    check(
      `
      // A value 11 levels below the root is the deepest the default 12 still projects, 12 levels down it is kept.
      type Eleven = {l1: {l2: {l3: {l4: {l5: {l6: {l7: {l8: {l9: {l10: {f: () => void; n: number}}}}}}}}}}};
      type _01 = Expect<Equal<DataOnly<Eleven>['l1']['l2']['l3']['l4']['l5']['l6']['l7']['l8']['l9']['l10'], {n: number}>>;
      type Twelve = {l1: {l2: {l3: {l4: {l5: {l6: {l7: {l8: {l9: {l10: {l11: {f: () => void; n: number}}}}}}}}}}}};
      type _02 = Expect<Equal<DataOnly<Twelve>['l1']['l2']['l3']['l4']['l5']['l6']['l7']['l8']['l9']['l10']['l11'], {f: () => void; n: number}>>;
      type _03 = Expect<Equal<DataOnly<{a: [[[[[[[[[[symbol]]]]]]]]]]}>['a'][0][0][0][0][0][0][0][0][0], [never]>>;
      type _04 = Expect<Equal<DataOnly<{a: [[[[[[[[[[[symbol]]]]]]]]]]]}>['a'][0][0][0][0][0][0][0][0][0][0], [symbol]>>;
      // An explicit depth moves the line: 13 projects Twelve's last level, 2 keeps what sits 2 levels down.
      type _05 = Expect<Equal<DataOnly<Twelve, 13>['l1']['l2']['l3']['l4']['l5']['l6']['l7']['l8']['l9']['l10']['l11'], {n: number}>>;
      type _06 = Expect<Equal<DataOnly<{a: {f: () => void}; g: () => void}, 2>, {a: {f: () => void}}>>;
      type _07 = Expect<Equal<DataOnly<{a: [[[[[[[[[[[[[[[[[[symbol]]]]]]]]]]]]]]]]]]}, 20>['a'][0][0][0][0][0][0][0][0][0][0][0][0][0][0][0][0][0], [never]>>;
      `,
      5386
    );
  });

  it('unions — non-data arms dropped', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<string | (() => void)>, string>>;
      type _02 = Expect<Equal<DataOnly<string | symbol>, string>>;
      type _03 = Expect<Equal<DataOnly<number | Promise<number>>, number>>;
      type _04 = Expect<Equal<DataOnly<string | number>, string | number>>;
      type _05 = Expect<Equal<DataOnly<{a: string} | {b: number}>, {a: string} | {b: number}>>;
      `,
      390
    );
  });

  it('intersections — merged, non-data members dropped', () => {
    check(
      `
      type _01 = Expect<Equal<DataOnly<{a: string} & {b: number}>, {a: string; b: number}>>;
      type _02 = Expect<Equal<DataOnly<{a: string} & {fn: () => void}>, {a: string}>>;
      `,
      380
    );
  });

  it('circular — self-referential linked list', () => {
    check(
      `
      interface LinkedList { value: number; next?: LinkedList }
      type _01 = Expect<Assignable<DataOnly<LinkedList>, LinkedList>>;
      type _02 = Expect<Assignable<LinkedList, DataOnly<LinkedList>>>;
      type _03 = Expect<Equal<DataOnly<LinkedList>['value'], number>>;
      `,
      876
    );
  });

  it('circular — mutually recursive cross-reference', () => {
    check(
      `
      interface NodeA { x: string; b?: NodeB }
      interface NodeB { y: number; a?: NodeA }
      type _01 = Expect<Equal<DataOnly<NodeA>['x'], string>>;
      type _02 = Expect<Equal<DataOnly<NodeB>['y'], number>>;
      type _03 = Expect<Assignable<DataOnly<NodeA>, NodeA>>;
      `,
      1656
    );
  });

  it('circular — tree (recursive via array) drops a member at every level', () => {
    check(
      `
      interface Tree { name: string; onClick: () => void; children: Tree[] }
      type _01 = Expect<Equal<keyof DataOnly<Tree>, 'name' | 'children'>>;
      type _02 = Expect<Equal<DataOnly<Tree>['children'], DataOnly<Tree>[]>>;
      `,
      709
    );
  });

  it('circular — root-level recursive tuple (the old TS2589 case)', () => {
    check(
      `
      type TupleCircular = [number, string, TupleCircular?];
      type _01 = Expect<Equal<DataOnly<TupleCircular>[0], number>>;
      type _02 = Expect<Assignable<DataOnly<TupleCircular>, readonly unknown[]>>;
      `,
      810
    );
  });

  it('circular — recursive JSON value (union + index signature + array)', () => {
    check(
      `
      type Json = null | boolean | number | string | Json[] | {[key: string]: Json};
      type _01 = Expect<Assignable<DataOnly<Json>, Json>>;
      type _02 = Expect<Assignable<Json, DataOnly<Json>>>;
      `,
      916
    );
  });

  it('Map / Set — a FormattedSet / FormattedMap brand and contains slot survive the projection', () => {
    check(
      `
      type SetBrand<P> = {readonly [__rtFormatName]?: 'formattedSet'; readonly [__rtFormatParams]?: P};
      type MapBrand<P> = {readonly [__rtFormatName]?: 'formattedMap'; readonly [__rtFormatParams]?: P};
      type Contains<C> = {readonly [__rtContains]?: {readonly rt$child: C; readonly rt$min: 1}};
      type Tags = Set<string> & SetBrand<{maxItems: 3; uniqueItems: true}>;
      type _01 = Expect<Equal<DataOnly<Tags>, Tags>>;
      type Lookup = Map<string, number> & MapBrand<{minItems: 1}>;
      type _02 = Expect<Equal<DataOnly<Lookup>, Lookup>>;
      // A branded collection is kept WHOLE, like a branded array: the brand marks
      // the exact shape the validator was compiled for, so the projection stops
      // at it (the members are not projected).
      type People = Set<{id: string; greet(): void}> & SetBrand<{maxItems: 2}>;
      type _03 = Expect<Equal<DataOnly<People>, People>>;
      // A contains slot rides beside the brand, or alone.
      type Mixed = Set<unknown> & SetBrand<{maxItems: 4}> & Contains<number>;
      type _04 = Expect<Equal<DataOnly<Mixed>, Mixed>>;
      type Somewhere = Set<unknown> & Contains<number>;
      type _05 = Expect<Equal<DataOnly<Somewhere>, Somewhere>>;
      `,
      395
    );
  });

  it('a plain brand on a native, collection, list or tuple survives the projection', () => {
    check(
      `
      type Id = {__brand?: 'Id'};
      type _01 = Expect<Equal<DataOnly<Date & Id>, Date & Id>>;
      type _02 = Expect<Equal<DataOnly<Map<string, number> & Id>, Map<string, number> & Id>>;
      type _03 = Expect<Equal<DataOnly<ReadonlySet<string> & Id>, ReadonlySet<string> & Id>>;
      type _04 = Expect<Equal<DataOnly<string[] & Id>, string[] & Id>>;
      type _05 = Expect<Equal<DataOnly<[string, number] & Id>, [string, number] & Id>>;
      type _06 = Expect<Equal<DataOnly<string[] & {length: 3}>, string[] & {length: 3}>>;
      type _07 = Expect<Equal<DataOnly<(string[] & Id)[]>, (string[] & Id)[]>>;
      // Its items are not projected either.
      type _11 = Expect<Equal<DataOnly<{id: string; greet(): void}[] & Id>, {id: string; greet(): void}[] & Id>>;
      type _08 = Expect<Equal<DataOnly<{days: Date[] & Id}>, {days: Date[] & Id}>>;
      // Without a brand the members are still projected, a readonly list and an optional slot included.
      type _09 = Expect<Equal<DataOnly<readonly {id: string; greet(): void}[]>, {id: string}[]>>;
      type _10 = Expect<Equal<DataOnly<readonly [a: string, b?: number]>, [a: string, b?: number]>>;
      `,
      3313
    );
  });

  it('a readonly built-in is the built-in, and none when it is not data', () => {
    check(
      `
      type Fits<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;
      type Deep<T> = T extends (...args: never[]) => unknown ? T : T extends object ? {readonly [K in keyof T]: Deep<T[K]>} : T;
      type _01 = Expect<Fits<DataOnly<Readonly<Date>>, Date>>;
      type _02 = Expect<Fits<DataOnly<Readonly<Map<string, Date>>>, Map<string, Date>>>;
      type _03 = Expect<Fits<DataOnly<Readonly<Set<Date>>>, Set<Date>>>;
      type _04 = Expect<Fits<DataOnly<{d: Readonly<Date>}>, {d: Date}>>;
      type _05 = Expect<Fits<DataOnly<Deep<Date>>, Date>>;
      type _06 = Expect<Equal<DataOnly<Readonly<RegExp>>, never>>;
      type _07 = Expect<Equal<DataOnly<Readonly<Uint8Array>>, never>>;
      type _08 = Expect<Equal<DataOnly<Readonly<Promise<1>>>, never>>;
      `,
      2062
    );
  });

  it('circular — deep nesting + back-refs + stripped members + native + Map', () => {
    check(
      `
      interface Deep {
        id: string;
        fn: () => void;
        token: symbol;
        pending: Promise<number>;
        when: Date;
        child?: Deep;
        bag: { inner?: Deep; cb: () => void; count: number; index: Map<string, Deep> };
      }
      type _01 = Expect<Equal<keyof DataOnly<Deep>, 'id' | 'when' | 'child' | 'bag'>>;
      type _02 = Expect<Equal<keyof DataOnly<Deep>['bag'], 'inner' | 'count' | 'index'>>;
      type _03 = Expect<Equal<DataOnly<Deep>['when'], Date>>;
      // index stays a Map of string keys; its VALUE is now the projected Deep
      // (Map values recurse), so assert the Map shape, not the raw value type.
      type _04 = Expect<DataOnly<Deep>['bag']['index'] extends Map<string, any> ? true : false>;
      `,
      3657
    );
  });
});

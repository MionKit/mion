// Type-level contract for `JSONShape<T>` — the RunTypes JSON wire twin of
// DataOnly. Each leaf mapping mirrors the Go serializer emitters
// (pkg/cachegen/typefunctions/json_prepare.go / json_restore.go), and the
// pins here are the TS half of that agreement; the runtime half lives in
// test/features/jsonShapeWire.test.ts, which encodes real values and matches
// them against literals typed as JSONShape<T> — the two files meet at the same
// hand-derived table, so a drift on either side reds one of them.
//
// Same shape as structural.test.ts / typesafety.test.ts: each `assertions…`
// function body is a type-only test, referenced so esbuild keeps it but never
// invoked. `Equals` pins EXACT types (mutual conditional identity);
// assignment pins cover the looser one-way claims.

import {describe, expect, test} from 'vitest';
import {createPrepareForJsonFn, type JSONShape} from '../../src/index.ts';
import * as TF from '../../src/formats/index.ts';

type Equals<A, B> = (<X>() => X extends A ? 1 : 2) extends <X>() => X extends B ? 1 : 2 ? true : false;
type Expect<C extends true> = C;
/** Mutual assignability, for a wire spelled through intersections or envelopes that Equals reads as another type. **/
type Same<A, B> = 0 extends 1 & A ? false : [A] extends [B] ? ([B] extends [A] ? true : false) : false;

describe('JSONShape<T> — type-only assertions', () => {
  test('assertion bodies are referenced (no runtime work here)', () => {
    expect(typeof assertionsLeafMappings).toBe('function');
    expect(typeof assertionsContainers).toBe('function');
    expect(typeof assertionsUnions).toBe('function');
    expect(typeof assertionsObjectsAndBrands).toBe('function');
  });
});

// ── Leaves: the JS-only types and their wire spellings ──
function assertionsLeafMappings() {
  type _date = Expect<Equals<JSONShape<Date>, string>>;
  // A RegExp is not data: it is stripped like a function, so it has no wire shape.
  type _regexp = Expect<Equals<JSONShape<RegExp>, never>>;
  // A bigint travels as its digits in a string, which the wire type prints as `string`.
  type _bigint = Expect<Equals<JSONShape<bigint>, string>>;
  // A bigint literal keeps its exact digits on the wire.
  type _bigintLit = Expect<Equals<JSONShape<5n>, '5'>>;
  // undefined / void leaves are null on the wire (json_stringify.go).
  type _undef = Expect<Equals<JSONShape<undefined>, null>>;
  type _void = Expect<Equals<JSONShape<void>, null>>;
  type _null = Expect<Equals<JSONShape<null>, null>>;
  // JSON-native primitives and literals pass through.
  type _str = Expect<Equals<JSONShape<string>, string>>;
  type _lit = Expect<Equals<JSONShape<'active'>, 'active'>>;
  type _num = Expect<Equals<JSONShape<number>, number>>;
  type _numLit = Expect<Equals<JSONShape<7>, 7>>;
  type _bool = Expect<Equals<JSONShape<boolean>, boolean>>;
  type _true = Expect<Equals<JSONShape<true>, true>>;
  // any / unknown keep the broad kind.
  type _unknown = Expect<Equals<JSONShape<unknown>, unknown>>;
  // Non-data kinds never reach the wire.
  type _fn = Expect<Equals<JSONShape<() => void>, never>>;
  type _sym = Expect<Equals<JSONShape<symbol>, never>>;
  type _promise = Expect<Equals<JSONShape<Promise<string>>, never>>;
  type _buffer = Expect<Equals<JSONShape<Uint8Array>, never>>;
  return [] as unknown as [
    _date,
    _regexp,
    _bigint,
    _bigintLit,
    _undef,
    _void,
    _null,
    _str,
    _lit,
    _num,
    _numLit,
    _bool,
    _true,
    _unknown,
    _fn,
    _sym,
    _promise,
    _buffer,
  ];
}

// ── Containers: Map / Set entries form, arrays, tuples, slot nulls ──
function assertionsContainers() {
  type _map = Expect<Equals<JSONShape<Map<string, Date>>, [string, string][]>>;
  type _roMap = Expect<Equals<JSONShape<ReadonlyMap<number, bigint>>, [number, string][]>>;
  type _set = Expect<Equals<JSONShape<Set<Date>>, string[]>>;
  type _roSet = Expect<Equals<JSONShape<ReadonlySet<'a' | 'b'>>, ('a' | 'b')[]>>;
  type _arr = Expect<Equals<JSONShape<Date[]>, string[]>>;
  // A readonly array or tuple keeps readonly: an encoder passes one needing no change through as is.
  type _roArr = Expect<Equals<JSONShape<readonly bigint[]>, readonly string[]>>;
  // Tuples keep slot structure; a Date slot becomes its ISO string.
  type _tuple = Expect<Equals<JSONShape<[string, Date]>, [string, string]>>;
  // A tuple with an optional or rest item is either wire: short (default) or fixedTuples full length.
  type _optSlot = Expect<Equals<JSONShape<[string, string?]>, [string, (string | null)?] | [string, string | 0]>>;
  type _optNumber = Expect<Equals<JSONShape<[string, number?]>, [string, (number | null)?] | [string, number | null]>>;
  type _optNumNull = Expect<
    Equals<JSONShape<[string, (number | null)?]>, [string, (number | null)?] | [string, number | null | false]>
  >;
  type _optAllThree = Expect<
    Equals<
      JSONShape<[string, (number | null | boolean)?]>,
      [string, (number | boolean | null)?] | [string, number | boolean | null]
    >
  >;
  type _optStrNull = Expect<
    Equals<JSONShape<[string, (string | null)?]>, [string, (string | null)?] | [string, string | null | 0]>
  >;
  type _optDate = Expect<Equals<JSONShape<[number, Date?]>, [number, (string | null)?] | [number, string | 0]>>;
  type _rest = Expect<Equals<JSONShape<[number, ...string[]]>, [number, ...string[]] | [number, string[]]>>;
  type _optRest = Expect<
    Equals<JSONShape<[number, string?, ...Date[]]>, [number, (string | null)?, ...string[]] | [number, string | 0, string[]]>
  >;
  // An object slot may be a class with a serializer, which Go marks `null`: the type admits both markers.
  type _optObject = Expect<
    Equals<JSONShape<[string, {x: number}?]>, [string, ({x: number} | null)?] | [string, {x: number} | 0 | null]>
  >;
  type _labeled = Expect<
    Equals<JSONShape<[id: number, note?: string]>, [id: number, note?: string | null] | [number, string | 0]>
  >;
  type _roTuple = Expect<
    Equals<JSONShape<readonly [number, ...string[]]>, readonly [number, ...string[]] | readonly [number, string[]]>
  >;
  type _empty = Expect<Equals<JSONShape<[]>, []>>;
  // A required slot or item holding `undefined` in a union is that union's wire: the undefined arm wraps it.
  type _undefSlot = Expect<Equals<JSONShape<[string | undefined]>, [[number, null] | [number, string]]>>;
  type _undefElement = Expect<Equals<JSONShape<(string | undefined)[]>, ([number, null] | [number, string])[]>>;
  // A lone undefined item is JSON's `null`.
  type _undefItem = Expect<Equals<JSONShape<undefined[]>, null[]>>;
  // A structurally-branded plain array recovers its element wire, brand gone.
  type _branded = Expect<Equals<JSONShape<TF.FormattedArray<Date[], {uniqueItems: true}>>, string[]>>;
  return [] as unknown as [
    _map,
    _roMap,
    _set,
    _roSet,
    _arr,
    _roArr,
    _tuple,
    _optSlot,
    _optNumber,
    _optNumNull,
    _optAllThree,
    _optStrNull,
    _optDate,
    _rest,
    _optRest,
    _optObject,
    _labeled,
    _roTuple,
    _empty,
    _undefSlot,
    _undefElement,
    _undefItem,
    _branded,
  ];
}

// ── Unions: raw when every member is JSON-natural, else the flat envelope ──
function assertionsUnions() {
  // JSON-natural unions round-trip raw — no envelope.
  type _litUnion = Expect<Equals<JSONShape<'a' | 'b'>, 'a' | 'b'>>;
  type _mixedNatural = Expect<Equals<JSONShape<string | number>, string | number>>;
  type _nullable = Expect<Equals<JSONShape<string | null>, string | null>>;
  // An undefined member is not JSON-natural: it wraps the union, its arm writing `null`.
  type _undefMember = Expect<Equals<JSONShape<string | undefined>, [number, null] | [number, string]>>;
  // Any JS-only member forces the all-or-nothing [index, value] envelope.
  type _dateUnion = Expect<Same<JSONShape<Date | string>, [number, string]>>;
  type _dateNull = Expect<Equals<JSONShape<Date | null>, [number, string] | [number, null]>>;
  type _bigintUnion = Expect<Equals<JSONShape<bigint | boolean>, [number, string] | [number, false] | [number, true]>>;
  // Object members merge into one `[-1, merged]` arm: a key some member lacks is optional.
  type Shape = {kind: 'circle'; r: Date} | {kind: 'square'; n: bigint};
  type _objUnion = Expect<Same<JSONShape<Shape>, [-1, {kind: 'circle' | 'square'; r?: string; n?: string}]>>;
  // A merged key with several declared types, one not JSON-natural, wraps each value as `[index, value]`.
  type Merged = {a: Date | number} | {a: string};
  type _subWrap = Expect<Same<JSONShape<Merged>, [-1, {a: [number, [number, string] | [number, number]] | [number, string]}]>>;
  // A union holding an object type and `null` round-trips raw; a type can not tell a named class, which wraps, from an
  // object type, so it reads as either wire.
  type _objNull = Expect<
    Same<JSONShape<{b: string} | null>, {b: string} | null | [number, null] | [number, {b: string}] | [-1, {b: string}]>
  >;
  // A nested union holding an object member is not JSON-natural for its parent's union, as in the Go layout.
  type Nested = {a: {b: string} | null};
  type _nestedObj = Expect<Same<JSONShape<Nested | number>[0], number | -1>>;
  // An array of objects is JSON-natural: the union stays raw.
  type _objArray = Expect<Same<JSONShape<{b: string}[] | number>, {b: string}[] | number>>;
  return [] as unknown as [
    _litUnion,
    _mixedNatural,
    _nullable,
    _undefMember,
    _dateUnion,
    _dateNull,
    _bigintUnion,
    _objUnion,
    _subWrap,
    _objNull,
    _nestedObj,
    _objArray,
  ];
}

// ── Objects: modifiers survive, non-data members drop, brands widen ──
function assertionsObjectsAndBrands() {
  interface Order {
    readonly id: string;
    total: bigint;
    placed: Date;
    note?: string;
    tags: Set<string>;
    onShip(): void; // non-data — dropped
  }
  type OrderWire = JSONShape<Order>;
  type _id = Expect<Equals<OrderWire['id'], string>>;
  type _total = Expect<Equals<OrderWire['total'], string>>;
  type _placed = Expect<Equals<OrderWire['placed'], string>>;
  type _tags = Expect<Equals<OrderWire['tags'], string[]>>;
  type _noMethod = Expect<Equals<Extract<keyof OrderWire, 'onShip'>, never>>;
  // `?` and `readonly` survive the homomorphic map.
  const modifiers: {readonly id: string; note?: string | undefined} = null as unknown as Pick<OrderWire, 'id' | 'note'>;
  // Format-branded primitives widen to their base on the wire.
  type _email = Expect<Equals<JSONShape<TF.Email>, string>>;
  type _emailField = Expect<Equals<JSONShape<{contact: TF.Email}>, {contact: string}>>;
  // A circular type resolves finitely under the depth budget.
  interface LinkedNode {
    value: Date;
    next?: LinkedNode;
  }
  type _circular = JSONShape<LinkedNode>;
  const circularValue: _circular = {value: '2026-01-01T00:00:00.000Z'};
  return [modifiers, circularValue] as unknown as [_id, _total, _placed, _tags, _noMethod, _email, _emailField];
}

describe('createPrepareForJsonFn return types', () => {
  type Dated = {at: Date};
  const clonePrepare = createPrepareForJsonFn<Dated>();
  const compactPrepare = createPrepareForJsonFn<Dated>(undefined, {strategy: 'compact'});
  // The clone prepare's value is the JSONShape; the compact one has no library-level spelling, so it is unknown.
  type _clone = Expect<Equals<ReturnType<typeof clonePrepare>, JSONShape<Dated>>>;
  type _compact = Expect<Equals<ReturnType<typeof compactPrepare>, unknown>>;
  test('the clone prepare writes the JSONShape', () => {
    const typed: [_clone, _compact] = [true, true];
    expect(typed).toEqual([true, true]);
    expect(clonePrepare({at: new Date(0)})).toEqual({at: '1970-01-01T00:00:00.000Z'});
  });
});

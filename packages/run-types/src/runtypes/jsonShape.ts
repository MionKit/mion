import type {
  __rtFormatName,
  __rtFormatParams,
  __rtFormatBrand,
  __rtContains,
  __rtPatternProps,
  __rtPropNames,
} from './sentinelKeys.ts';
import type {DataOnlyNativeExtra} from './dataOnly.ts';

/* ########
 * 2024 ma-jerez
 * Author: Ma-jerez
 * License: MIT, see LICENSE
 * The software is provided "as is", without warranty of any kind.
 * ######## */

/** `JSONShape<T>` — the RunTypes JSON WIRE shape of `T`: what `createJsonEncoderFn<T>()` writes and
 *  `createJsonDecoderFn<T>()` reads back, the clone wire. `DataOnly`'s wire twin, following the generated W_ wire type
 *  (json_wire_type.go) case by case; wireTypesEveryNode.integration.test.ts checks the two agree on every row.
 *  ⚠️ NOT the shape of arbitrary third-party JSON: a plain client does not wrap unions in envelopes.
 *  ⚠️ NEVER REFLECT it: `createValidateFn<JSONShape<T>>()` would validate the wire spelling with every brand deleted.
 *  Where a type can not tell, it is wider than W_: an envelope's member index is `number`; a raw union holding an
 *  object type may hold a named class, which wraps, so it reads as either wire; past its depth budget it is `unknown`;
 *  and a ROOT-level `undefined`, which the encoder returns as `undefined`, is spelled `null` here. **/

/** The full set from sentinelKeys.ts: the object map's symbol filter drops them, the primitive arms use them to detect a branded base. **/
type JSONShapeSentinelKeys =
  | typeof __rtFormatName
  | typeof __rtFormatParams
  | typeof __rtFormatBrand
  | typeof __rtContains
  | typeof __rtPatternProps
  | typeof __rtPropNames;

/** Non-data kinds the wire never carries — `DataOnly`'s stripped set. **/
type JSONShapeStripped =
  | symbol
  | RegExp
  | ((...args: never[]) => unknown)
  | (abstract new (...args: never[]) => unknown)
  | {then: (...args: never[]) => unknown}
  | ArrayBuffer
  | SharedArrayBuffer
  | ArrayBufferView;

/** Natives whose wire form is their canonical STRING; URL and Temporal ride the same `DataOnlyNativeExtra` rows `DataOnly` uses. **/
type JSONShapeStringNative = Date | DataOnlyNativeExtra[keyof DataOnlyNativeExtra];

/** Recursion budget — same discipline as `DataOnly` / `StripRunTypeMeta`. **/
type _JSONShapeDepth = [never, 0, 1, 2, 3, 4, 5, 6, 7, 8];

/** True for a union; boolean is `true | false` and reads as one, which is harmless: both halves are JSON-natural. **/
type JSONShapeIsUnion<T> = [T] extends [never] ? false : true extends JSONShapeUnionProbe<T, T> ? true : false;
type JSONShapeUnionProbe<T, U> = T extends unknown ? ([U] extends [T] ? false : true) : never;

/** True when every boolean in B is true; `never` reads as true. **/
type JSONShapeAllTrue<B> = false extends B ? false : true;

type JSONShapeSame<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;

/** A cycle counts as compatible, as in the Go walk; Seen is the stack of object types being walked. **/
type JSONShapeSeen<M, Seen extends unknown[]> = Seen extends [infer H, ...infer R]
  ? JSONShapeSame<H, M> extends true
    ? true
    : JSONShapeSeen<M, R>
  : false;

/** An object with no keys: it extends a Pick of only optional keys or an index signature. **/
type JSONShapeNoKeys = Record<never, never>;

/** A key whose wire is an index signature: `string`, `number` or a template key pattern. **/
type JSONShapeIsIndexKey<K> = K extends symbol ? false : JSONShapeNoKeys extends Record<K & PropertyKey, 1> ? true : false;

/** An object or a plain class: the Go layout merges it into the `[-1, merged]` arm of a wrapped union. **/
type JSONShapeMerges<M> = M extends readonly unknown[] | JSONShapeStringNative | ReadonlyMap<any, any> | ReadonlySet<any>
  ? false
  : M extends object
    ? object extends M
      ? false
      : true extends (keyof M extends infer K ? (K extends keyof M ? JSONShapeIsIndexKey<K> : never) : never)
        ? false
        : true
    : false;

/** The type twin of isJsonCompatible (json_compat.go): the value round-trips raw through JSON with no transform. A
 *  nested union holding a merged object member is not, so its parent wraps when it sits in a union. **/
type JSONShapeCompat<T, Seen extends unknown[]> = [T] extends [never]
  ? true
  : unknown extends T
    ? true
    : JSONShapeIsUnion<T> extends true
      ? JSONShapeAllTrue<T extends unknown ? (JSONShapeMerges<T> extends true ? false : JSONShapeMemberCompat<T, Seen>) : never>
      : JSONShapeMemberCompat<T, Seen>;

type JSONShapeMemberCompat<M, Seen extends unknown[]> = M extends JSONShapeStripped
  ? false
  : M extends bigint | undefined | void
    ? false
    : M extends string | number | boolean | null
      ? true
      : M extends JSONShapeStringNative | ReadonlyMap<any, any> | ReadonlySet<any>
        ? false
        : object extends M
          ? true
          : JSONShapeSeen<M, Seen> extends true
            ? true
            : Seen['length'] extends 12
              ? true // budget: read as a cycle
              : M extends readonly unknown[]
                ? number extends M['length']
                  ? JSONShapeCompat<M[number], [...Seen, M]>
                  : JSONShapeAllTrue<
                      {[K in keyof M]-?: JSONShapeNoKeys extends Pick<M, K> ? false : JSONShapeCompat<M[K], [...Seen, M]>}[number]
                    >
                : JSONShapeAllTrue<
                    {
                      [K in keyof M]-?: K extends symbol
                        ? true
                        : M[K] extends (...args: never[]) => unknown
                          ? true
                          : JSONShapeCompat<JSONShapePropValue<M, K>, [...Seen, M]>;
                    }[keyof M]
                  >;

/** A declared optional prop drops `undefined` first: an absent key is how JSON writes it. **/
type JSONShapePropValue<O, K> = K extends keyof O
  ? JSONShapeNoKeys extends Pick<O, K>
    ? Exclude<O[K], undefined>
    : O[K]
  : never;

/** An item in an array slot: a lone `undefined` there is JSON's `null`. **/
type JSONShapeItem<V, Depth extends number> = [V] extends [undefined | void]
  ? unknown extends V
    ? JSONShape<V, _JSONShapeDepth[Depth]>
    : null
  : JSONShape<V, _JSONShapeDepth[Depth]>;

/** An undefined-capable optional tuple slot spells `null`, JSON.stringify's spelling of `undefined` in an array. **/
type JSONShapeArraySlot<V, Depth extends number> = undefined extends V
  ? JSONShape<Exclude<V, undefined>, _JSONShapeDepth[Depth]> | null
  : JSONShape<V, _JSONShapeDepth[Depth]>;

type JSONShapeHas<J, C> = [Extract<J, C>] extends [never] ? false : true;

/** Type twin of firstFreeAbsentMarker (absent_marker.go): the first of `0`, `null`, `false` the slot's members' wire cannot be. **/
type JSONShapeMarker<J> = object extends J
  ? null // unknown / {} / object — can be all three
  :
      | (JSONShapeHas<J, number> extends false
          ? 0
          : JSONShapeHas<J, null> extends false
            ? null
            : JSONShapeHas<J, boolean> extends false
              ? false
              : null)
      // a named class may have a serializer, so Go answers `null` for it; a type cannot tell it from an object literal
      | (JSONShapeHas<J, object> extends true ? null : never);

/** A missing optional tuple slot travels as its absent marker; the marker reads its members one by one, like the Go side. **/
type JSONShapeOptionalSlot<V, Depth extends number> =
  | JSONShape<Exclude<V, undefined>, _JSONShapeDepth[Depth]>
  | JSONShapeMarker<Exclude<V, undefined> extends infer M ? (M extends unknown ? JSONShapeNode<M, Depth> : never) : never>;

/** The default tuple wire: a missing optional item dropped from the end (`null` inside), the rest items spread. **/
type JSONShapeShortTuple<T extends readonly unknown[], Depth extends number> = {
  [K in keyof T]: JSONShapeNoKeys extends Pick<T, K> ? JSONShapeArraySlot<T[K], Depth> : JSONShapeItem<T[K], Depth>;
};

/** The `fixedTuples` wire: full length, an optional slot its value or marker (no `?`), rest one array, no labels. **/
type JSONShapeTuple<T extends readonly unknown[], Depth extends number, Head extends unknown[] = []> = T extends readonly []
  ? Head
  : T extends readonly [infer H, ...infer R]
    ? JSONShapeTuple<R, Depth, [...Head, JSONShapeItem<H, Depth>]>
    : T extends readonly (infer E)[]
      ? E[] extends T
        ? [...Head, JSONShapeItem<E, Depth>[]] // the rest
        : T extends readonly [(infer H)?, ...infer R]
          ? JSONShapeTuple<R, Depth, [...Head, JSONShapeOptionalSlot<H, Depth>]>
          : never
      : never;

/** A readonly array or tuple keeps readonly: an encoder passes one needing no change through as is. **/
type JSONShapeReadonlyAs<T, W> = T extends unknown[] ? W : Readonly<W>;

/** A tuple with an optional or rest item is either wire: a type can not see `fixedTuples`, and scriptc's typed parse
 *  reads only the fixed one. Any other tuple is its own JSON. **/
type JSONShapeArrayOrTuple<T extends readonly unknown[], Depth extends number> = T extends readonly (infer E)[]
  ? E[] extends T
    ? JSONShapeReadonlyAs<T, JSONShapeItem<E, Depth>[]>
    : JSONShapeEitherTuple<JSONShapeShortTuple<T, Depth>, JSONShapeReadonlyAs<T, JSONShapeTuple<T, Depth>>>
  : never;

type JSONShapeEitherTuple<Short, Fixed> = [Short] extends [Fixed]
  ? [Fixed] extends [Short]
    ? Short
    : Short | Fixed
  : Short | Fixed;

/** The Go flat union layout (union_flat_layout.go): raw when every member round-trips raw, else every member wraps,
 *  an atomic one as `[index, value]`, the objects merged into one `[-1, merged]`. A type can not read the member index,
 *  so it is `number`. A named class member wraps the union, and a type can not tell a class from an object type: a raw
 *  union holding an object type is spelled as either wire. **/
type JSONShapeUnion<T, Depth extends number> =
  JSONShapeIsUnion<T> extends false
    ? JSONShapeNode<T, Depth>
    : JSONShapeAllTrue<T extends unknown ? JSONShapeMemberCompat<T, []> : never> extends true
      ?
          | (T extends unknown ? JSONShapeNode<T, Depth> : never)
          | (true extends (T extends unknown ? JSONShapeMerges<T> : never)
              ?
                  | JSONShapeEnvelope<T, Depth>
                  | (T extends unknown ? (JSONShapeMerges<T> extends true ? [number, JSONShapeNode<T, Depth>] : never) : never)
              : never)
      : JSONShapeEnvelope<T, Depth>;

type JSONShapeEnvelope<T, Depth extends number> =
  | (T extends unknown ? (JSONShapeMerges<T> extends true ? never : [number, JSONShapeItem<T, Depth>]) : never)
  | ([JSONShapeMergedMembers<T>] extends [never] ? never : [-1, JSONShapeMerged<JSONShapeMergedMembers<T>, Depth>]);

type JSONShapeMergedMembers<T> = T extends unknown ? (JSONShapeMerges<T> extends true ? T : never) : never;

/** One merged key's candidates, one `[value]` per distinct declared type, as the Go layout dedupes them by type. **/
type JSONShapeCandidates<O, K> = O extends unknown ? (K extends keyof O ? [JSONShapePropValue<O, K>] : never) : never;

/** Several candidates wrap as `[index, value]` when one of them does not round-trip raw. **/
type JSONShapeMergedValue<C, Depth extends number> =
  JSONShapeIsUnion<C> extends true
    ? JSONShapeAllTrue<C extends [infer V] ? JSONShapeCompat<V, []> : never> extends true
      ? C extends [infer V]
        ? JSONShape<V, _JSONShapeDepth[Depth]>
        : never
      : C extends [infer V]
        ? [number, JSONShapeItem<V, Depth>]
        : never
    : C extends [infer V]
      ? JSONShape<V, _JSONShapeDepth[Depth]>
      : never;

/** A merged key is required when every object member declares it required and its wire can not be undefined. **/
type JSONShapeMergedRequired<O, K> = JSONShapeAllTrue<
  O extends unknown
    ? K extends keyof O
      ? JSONShapeNoKeys extends Pick<O, K>
        ? false
        : unknown extends O[K]
          ? false
          : true
      : false
    : never
>;

type JSONShapeMergedKeys<O> = O extends unknown ? JSONShapeDataKeys<O> : never;

type JSONShapeMerged<O, Depth extends number> = JSONShapeFlat<
  {
    [K in JSONShapeMergedKeys<O> as JSONShapeMergedRequired<O, K> extends true ? K : never]: JSONShapeMergedValue<
      JSONShapeCandidates<O, K>,
      Depth
    >;
  } & {
    [K in JSONShapeMergedKeys<O> as JSONShapeMergedRequired<O, K> extends true ? never : K]?: JSONShapeMergedValue<
      JSONShapeCandidates<O, K>,
      Depth
    >;
  }
>;

/** The RunTypes JSON wire shape of `T` — see the module doc above. **/
export type JSONShape<T, Depth extends number = 8> = Depth extends 0
  ? unknown // budget exhausted — annotation-grade widen (never a wrong claim)
  : unknown extends T
    ? T // any / unknown — keep the broad kinds
    : JSONShapeIsUnion<T> extends true
      ? JSONShapeUnion<Exclude<T, JSONShapeStripped>, Depth>
      : JSONShapeNode<T, Depth>;

/** Single-constituent ladder — `DataOnly`'s order with the wire leaf maps. **/
type JSONShapeNode<T, Depth extends number> = T extends JSONShapeStripped
  ? never // symbol / fn / ctor / thenable / buffers — never on the wire
  : T extends bigint
    ? bigint extends T
      ? string // the wire type prints a bigint as string
      : Extract<keyof T, JSONShapeSentinelKeys> extends never
        ? `${T}` // a literal keeps its exact digits
        : string // branded — the wire is the bare digit string
    : T extends string
      ? string extends T
        ? string
        : Extract<keyof T, JSONShapeSentinelKeys> extends never
          ? T // plain literal — keep verbatim
          : string // branded literal / nominal brand — the wire is the base
      : T extends number
        ? number extends T
          ? number
          : Extract<keyof T, JSONShapeSentinelKeys> extends never
            ? T
            : number
        : T extends boolean
          ? T // boolean / boolean literal — JSON-native
          : T extends null | undefined | void
            ? null // a declared undefined / void LEAF is null on the wire
            : T extends JSONShapeStringNative
              ? string // Date / URL / Temporal — canonical string form
              : JSONShapeLadder<T, Depth>;

type JSONShapeLadder<T, Depth extends number> =
  T extends ReadonlyMap<any, any>
    ? T extends ReadonlyMap<infer K, infer V>
      ? [JSONShapeItem<K, Depth>, JSONShapeItem<V, Depth>][] // Map — entries array (new Map(v))
      : never // unreachable — gate guarantees a Map
    : T extends ReadonlySet<any>
      ? T extends ReadonlySet<infer U>
        ? JSONShapeItem<U, Depth>[] // Set — element array (new Set(v))
        : never // unreachable — gate guarantees a Set
      : T extends readonly unknown[]
        ? Extract<keyof T, JSONShapeSentinelKeys> extends never
          ? JSONShapeArrayOrTuple<T, Depth>
          : T extends readonly (infer E)[]
            ? JSONShapeItem<E, Depth>[] // structurally-branded array — element wire, brand gone
            : never // unreachable — gate guarantees an array
        : T extends object
          ? object extends T
            ? T // broad object / {} — keep
            : JSONShapeObject<T, Depth>
          : T;

/** Keeps the key of a declared value: JSON drops a key only holding `undefined`, and a non-data value never travels. **/
type JSONShapeKeep<V> = unknown extends V
  ? true
  : [Exclude<V, JSONShapeStripped | undefined | void>] extends [never]
    ? false
    : true;

/** A key's place on the keyed wire: dropped, optional (declared `?`, or any / unknown, which may be `undefined`) or required. **/
type JSONShapeFieldKey<T, K extends keyof T> = K extends symbol
  ? 'drop'
  : JSONShapeIsIndexKey<K> extends true
    ? 'drop'
    : JSONShapeKeep<JSONShapePropValue<T, K>> extends false
      ? 'drop'
      : JSONShapeNoKeys extends Pick<T, K>
        ? 'opt'
        : unknown extends T[K]
          ? 'opt'
          : 'req';

type JSONShapeDataKeys<O> = keyof O extends infer K
  ? K extends keyof O
    ? JSONShapeFieldKey<O, K> extends 'drop'
      ? never
      : K
    : never
  : never;

type JSONShapeIndexKeys<T> = keyof T extends infer K
  ? K extends keyof T
    ? K extends symbol
      ? never
      : JSONShapeIsIndexKey<K> extends true
        ? K
        : never
    : never
  : never;

/** TS checks an optional field's `T | undefined` against a string index. **/
type JSONShapeOptionalUndefined<T, K extends keyof T> = JSONShapeNoKeys extends Pick<T, K> ? undefined : never;

/** Every declared field's wire: TS checks each field against a string index (shape.go WidenFieldValues). **/
type JSONShapeFieldWires<T, Depth extends number> = {
  [K in keyof T as JSONShapeFieldKey<T, K> extends 'drop' ? never : K]-?:
    | JSONShape<JSONShapePropValue<T, K>, _JSONShapeDepth[Depth]>
    | JSONShapeOptionalUndefined<T, K>;
} extends infer F
  ? F[keyof F]
  : never;

/** An index signature; a template key prints as `string`, and a string index joins every field's wire. **/
type JSONShapeIndex<T, Depth extends number, I = JSONShapeIndexKeys<T>> = [I] extends [never]
  ? unknown
  : JSONShapeKeep<T[I & keyof T]> extends false
    ? unknown
    : {
        [K in I extends number ? number : string]:
          | JSONShape<T[I & keyof T], _JSONShapeDepth[Depth]>
          | (I extends number ? never : JSONShapeFieldWires<T, Depth>);
      };

/** The keyed object wire (json_wire_type.go ObjectLiteral): symbol keys and non-data values drop, a key only holding
 *  `undefined` drops, a declared optional key drops `undefined` from its value first. **/
type JSONShapeObject<T, Depth extends number> = JSONShapeFlat<
  {[K in keyof T as JSONShapeFieldKey<T, K> extends 'req' ? K : never]: JSONShape<T[K], _JSONShapeDepth[Depth]>} & {
    [K in keyof T as JSONShapeFieldKey<T, K> extends 'opt' ? K : never]?: JSONShape<
      JSONShapePropValue<T, K>,
      _JSONShapeDepth[Depth]
    >;
  } & JSONShapeIndex<T, Depth>
>;

type JSONShapeFlat<X> = {[K in keyof X]: X[K]};

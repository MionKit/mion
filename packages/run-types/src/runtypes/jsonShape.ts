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
 *  ⚠️ NOT the shape of arbitrary third-party JSON: a union member colliding with another is an `[index, value]` pair.
 *  ⚠️ NEVER REFLECT it: `createValidateFn<JSONShape<T>>()` would validate the wire spelling with every brand deleted.
 *  Where a type can not tell, it is wider than W_: a pair's member index is `number`; which of two colliding members
 *  with no raw one stays bare depends on member order, so both read as either wire; a union holding an object type
 *  may hold a named class, which can be paired; past its depth budget it is `unknown`; and a ROOT-level `undefined`,
 *  which the encoder returns as `undefined`, is spelled `null` here. **/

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

/** `object`, `{}` or another object type with no keys. `object extends M` would also take any object whose keys are
 *  all optional. **/
type JSONShapeBroadObject<M> = M extends object ? ([keyof M] extends [never] ? true : false) : false;

/** An object with no keys: it extends a Pick of only optional keys or an index signature. **/
type JSONShapeNoKeys = Record<never, never>;

/** A key whose wire is an index signature: `string`, `number` or a template key pattern. **/
type JSONShapeIsIndexKey<K> = K extends symbol ? false : JSONShapeNoKeys extends Record<K & PropertyKey, 1> ? true : false;

/** An object or a plain class: the Go layout merges it into one object arm of a union. **/
type JSONShapeMerges<M> = M extends readonly unknown[] | JSONShapeStringNative | ReadonlyMap<any, any> | ReadonlySet<any>
  ? false
  : M extends object
    ? JSONShapeBroadObject<M> extends true
      ? false
      : true extends (keyof M extends infer K ? (K extends keyof M ? JSONShapeIsIndexKey<K> : never) : never)
        ? false
        : true
    : false;

/** The type twin of isJsonCompatible (json_compat.go): the value round-trips raw through JSON with no transform. A
 *  nested union holding an object member may hold a named class, which does not: Opt reads it as compatible, else not. **/
type JSONShapeCompat<T, Seen extends unknown[], Opt extends boolean = false> = [T] extends [never]
  ? true
  : unknown extends T
    ? true
    : JSONShapeIsUnion<T> extends true
      ? JSONShapeAllTrue<
          T extends unknown
            ? Opt extends false
              ? JSONShapeMerges<T> extends true
                ? false
                : JSONShapeMemberCompat<T, Seen, Opt>
              : JSONShapeMemberCompat<T, Seen, Opt>
            : never
        >
      : JSONShapeMemberCompat<T, Seen, Opt>;

type JSONShapeMemberCompat<M, Seen extends unknown[], Opt extends boolean = false> = M extends JSONShapeStripped
  ? false
  : M extends bigint | undefined | void
    ? false
    : M extends string | number | boolean | null
      ? true
      : M extends JSONShapeStringNative | ReadonlyMap<any, any> | ReadonlySet<any>
        ? false
        : JSONShapeBroadObject<M> extends true
          ? true
          : JSONShapeSeen<M, Seen> extends true
            ? true
            : Seen['length'] extends 12
              ? true // budget: read as a cycle
              : M extends readonly unknown[]
                ? number extends M['length']
                  ? JSONShapeCompat<M[number], [...Seen, M], Opt>
                  : JSONShapeAllTrue<
                      {
                        [K in keyof M]-?: JSONShapeNoKeys extends Pick<M, K> ? false : JSONShapeCompat<M[K], [...Seen, M], Opt>;
                      }[number]
                    >
                : JSONShapeAllTrue<
                    {
                      [K in keyof M]-?: K extends symbol
                        ? true
                        : M[K] extends (...args: never[]) => unknown
                          ? true
                          : JSONShapeCompat<JSONShapePropValue<M, K>, [...Seen, M], Opt>;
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
type JSONShapeMarker<J> = unknown extends J
  ? null
  : true extends JSONShapeBroadObject<J>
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

/** The JSON kinds a member writes, one letter each, read off the member type: building its wire would walk every level
 *  of a recursive type. A broad `object` is any object, an array included. **/
type JSONShapeKinds<M> = unknown extends M
  ? 's' | 'n' | 'b' | 'z' | 'a' | 'o'
  : M extends JSONShapeStripped
    ? never
    : M extends string | bigint | JSONShapeStringNative
      ? 's'
      : M extends number
        ? 'n'
        : M extends boolean
          ? 'b'
          : M extends null | undefined | void
            ? 'z'
            : M extends readonly unknown[] | ReadonlyMap<any, any> | ReadonlySet<any>
              ? 'a'
              : M extends object
                ? JSONShapeBroadObject<M> extends true
                  ? 'a' | 'o'
                  : 'o'
                : never;

/** The JSON kinds a built wire can be. **/
type JSONShapeWireKinds<W> = unknown extends W
  ? 's' | 'n' | 'b' | 'z' | 'a' | 'o'
  : W extends readonly unknown[]
    ? 'a'
    : JSONShapeKinds<W>;

/** Whether a member reads back as written (decodeClassOf raw): 'maybe' when only a named class could say no. **/
type JSONShapeRaw<M> = JSONShapeCompat<M, []> extends true ? 'raw' : JSONShapeCompat<M, [], true> extends true ? 'maybe' : 'non';

/** One arm of the union wire (wire_model.go unionArm): its JSON kinds, whether it reads back raw, and its decode class. **/
type JSONShapeArm = {m: unknown; k: string; r: 'raw' | 'maybe' | 'non'; id: unknown};

type JSONShapeArmOf<M, K = JSONShapeKinds<M>> = {
  m: [M];
  k: K;
  r: JSONShapeRaw<M>;
  id: [M] extends [bigint] ? bigint : [M] extends [undefined | void] ? undefined : [M];
};

/** Two arms collide when they write a common JSON kind and do not read it back the same way. **/
type JSONShapeCollides<A extends JSONShapeArm, O extends JSONShapeArm> = [A['k'] & O['k']] extends [never]
  ? false
  : [A['r'] | O['r']] extends ['raw']
    ? false
    : [A['r'] | O['r']] extends ['non']
      ? JSONShapeSame<A['id'], O['id']> extends true
        ? false
        : true
      : true;

type JSONShapeSharing<A extends JSONShapeArm, Others> = Others extends JSONShapeArm
  ? JSONShapeCollides<A, Others> extends true
    ? Others
    : never
  : never;

/** needsDiscriminator for one arm: a colliding arm is paired beside a raw one, and either wire when the bare one is the
 *  first by member order, which a type can not read. **/
type JSONShapeState<A extends JSONShapeArm, Others> = A['r'] extends 'raw'
  ? 'bare'
  : [JSONShapeSharing<A, Others>] extends [never]
    ? 'bare'
    : A['r'] extends 'non'
      ? 'raw' extends JSONShapeSharing<A, Others>['r']
        ? 'pair'
        : 'either'
      : 'either';

/** The final state: once an arm may be paired, an array arm may be too, or it could read as a pair. **/
type JSONShapeFinal<A extends JSONShapeArm, Arms> =
  JSONShapeState<A, JSONShapeOthers<Arms, A>> extends infer S
    ? S extends 'bare'
      ? 'a' extends A['k']
        ? 'pair' extends JSONShapeStatesOver<JSONShapeOthers<Arms, A>, Arms>
          ? 'pair'
          : 'either' extends JSONShapeStatesOver<JSONShapeOthers<Arms, A>, Arms>
            ? 'either'
            : 'bare'
        : 'bare'
      : S
    : never;

/** The arms but A, told apart by member: Exclude would compare whole arms, raw checks included, and recurse. **/
type JSONShapeOthers<Arms, A extends JSONShapeArm> = Arms extends JSONShapeArm
  ? JSONShapeSame<Arms['m'], A['m']> extends true
    ? never
    : Arms
  : never;

type JSONShapeStatesOver<Some, Arms> = Some extends JSONShapeArm ? JSONShapeState<Some, JSONShapeOthers<Arms, Some>> : never;

type JSONShapeArmWire<State, Bare, Pair> = State extends 'bare' ? Bare : State extends 'pair' ? Pair : Bare | Pair;

/** Go's flat union layout (union_flat_layout.go): each member writes its own JSON, the object members merged into one
 *  arm, and only a member colliding with another is the `[index, value]` pair (`[-1, value]` for the merged arm).
 *  A type can not tell an object from a named class, its own arm of any JSON kind but null: both readings join. **/
type JSONShapeUnion<T, Depth extends number> =
  JSONShapeIsUnion<T> extends false
    ? JSONShapeNode<T, Depth>
    : JSONShapeMergedMembers<T> extends infer O
      ? [O] extends [never]
        ? JSONShapeArmsWire<JSONShapeAtomicArms<T>, Depth, never>
        :
            | JSONShapeArmsWire<JSONShapeAtomicArms<T> | JSONShapeMergedArm<O>, Depth, O>
            | JSONShapeArmsWire<JSONShapeAtomicArms<T> | (O extends unknown ? JSONShapeClassArm<O> : never), Depth, O>
      : never;

type JSONShapeAtomicMembers<T> = T extends unknown ? (JSONShapeMerges<T> extends true ? never : T) : never;

type JSONShapeAtomicArms<T> = JSONShapeAtomicMembers<T> extends infer M ? (M extends unknown ? JSONShapeArmOf<M> : never) : never;

type JSONShapeMergedArm<O> = {m: 'merged'; k: 'o'; r: JSONShapeRaw<O>; id: 'merged'};

/** A member read as a named class (jsonKindsOf): any JSON kind but null, decoded as its own class. **/
type JSONShapeClassArm<M> = {m: ['class', M]; k: 's' | 'n' | 'b' | 'a' | 'o'; r: 'non'; id: ['class', M]};

/** Two or more object members may mix both readings: a class beside the merged arm can pair it. **/
type JSONShapeArmsWire<Arms, Depth extends number, O, A = Arms> = A extends JSONShapeArm
  ? A['m'] extends [infer M]
    ? JSONShapeArmWire<JSONShapeFinal<A, Arms>, JSONShapeNode<M, Depth>, [number, JSONShapeItem<M, Depth>]>
    : A['m'] extends ['class', infer M]
      ? JSONShapeArmWire<JSONShapeFinal<A, Arms>, JSONShapeNode<M, Depth>, [number, JSONShapeNode<M, Depth>]>
      : JSONShapeArmWire<
          JSONShapeFinal<A, Arms> | (JSONShapeIsUnion<O> extends true ? (A['r'] extends 'raw' ? never : 'either') : never),
          JSONShapeMergedObjects<O, Depth>,
          [-1, JSONShapeMergedObjects<O, Depth>]
        >
  : never;

type JSONShapeMergedMembers<T> = T extends unknown ? (JSONShapeMerges<T> extends true ? T : never) : never;

/** The merged arm writes each member as itself, or the one merged object once a key's candidate is paired. **/
type JSONShapeMergedObjects<O, Depth extends number, P = JSONShapeMergedPaired<O, Depth>> =
  | ('pair' extends P ? never : O extends unknown ? JSONShapeNode<O, Depth> : never)
  | ([Exclude<P, 'bare'>] extends [never] ? never : JSONShapeMerged<O, Depth>);

/** Every merged key's candidate states, none paired when a discriminant picks the candidate. **/
type JSONShapeMergedPaired<O, Depth extends number> =
  JSONShapeHasDiscriminant<O> extends true
    ? 'bare'
    : {[K in JSONShapeMergedKeys<O>]-?: JSONShapeCandidateStates<JSONShapeCandidates<O, K>, Depth>}[JSONShapeMergedKeys<O>];

type JSONShapeCandidateStates<C, Depth extends number, Arms = JSONShapeCandidateArms<C, Depth>, A = Arms> = A extends JSONShapeArm
  ? JSONShapeFinal<A, Arms>
  : never;

/** One merged key's candidates, one `[value]` per distinct declared type, as the Go layout dedupes them by type. **/
type JSONShapeCandidates<O, K> = O extends unknown ? (K extends keyof O ? [JSONShapePropValue<O, K>] : never) : never;

type JSONShapeCandidateArms<C, Depth extends number> = C extends [infer V]
  ? // A union candidate may write a pair, an array its type does not show.
    JSONShapeIsUnion<V> extends true
    ? JSONShapeArmOf<V, JSONShapeWireKinds<JSONShape<V, _JSONShapeDepth[Depth]>>>
    : JSONShapeArmOf<V>
  : never;

/** A discriminant (detectFlatDiscriminant): a key every object member requires, each a distinct plain literal. **/
type JSONShapeHasDiscriminant<O> = [JSONShapeDiscriminants<O>] extends [never] ? false : true;

type JSONShapeDiscriminants<O, All = O> = (O extends unknown ? JSONShapeLiteralKeys<O> : never) extends infer K
  ? K extends PropertyKey
    ? JSONShapeAllTrue<
        O extends unknown
          ? K extends JSONShapeLiteralKeys<O>
            ? [O[K & keyof O]] extends [JSONShapeOtherValues<All, O, K>]
              ? false
              : true
            : false
          : never
      > extends true
      ? K
      : never
    : never
  : never;

type JSONShapeLiteralKeys<O> = keyof O extends infer K
  ? K extends keyof O & string
    ? JSONShapeNoKeys extends Pick<O, K>
      ? never
      : JSONShapePlainLiteral<O[K]> extends true
        ? K
        : never
    : never
  : never;

type JSONShapeOtherValues<All, O, K> = All extends unknown
  ? JSONShapeSame<All, O> extends true
    ? never
    : All[K & keyof All]
  : never;

/** A plain literal: a bigint literal or a union of literals is no discriminant. **/
type JSONShapePlainLiteral<V> =
  JSONShapeIsUnion<V> extends true
    ? false
    : V extends string
      ? string extends V
        ? false
        : true
      : V extends number
        ? number extends V
          ? false
          : true
        : V extends boolean
          ? true
          : false;

/** Each candidate follows the union rule; a discriminant picks it instead, so every candidate is bare. **/
type JSONShapeMergedValue<
  C,
  Depth extends number,
  Disc extends boolean,
  Arms = JSONShapeCandidateArms<C, Depth>,
  A = Arms,
> = A extends JSONShapeArm
  ? A['m'] extends [infer V]
    ? JSONShapeArmWire<
        Disc extends true ? 'bare' : JSONShapeFinal<A, Arms>,
        JSONShape<V, _JSONShapeDepth[Depth]>,
        [number, JSONShapeItem<V, Depth>]
      >
    : never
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

type JSONShapeMerged<O, Depth extends number, Disc extends boolean = JSONShapeHasDiscriminant<O>> = JSONShapeFlat<
  {
    [K in JSONShapeMergedKeys<O> as JSONShapeMergedRequired<O, K> extends true ? K : never]: JSONShapeMergedValue<
      JSONShapeCandidates<O, K>,
      Depth,
      Disc
    >;
  } & {
    [K in JSONShapeMergedKeys<O> as JSONShapeMergedRequired<O, K> extends true ? never : K]?: JSONShapeMergedValue<
      JSONShapeCandidates<O, K>,
      Depth,
      Disc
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
          ? JSONShapeBroadObject<T> extends true
            ? T // broad object / {} — keep
            : JSONShapeObject<T, Depth>
          : T;

/** Keeps the key of a declared value: JSON drops a key only holding `undefined`, and a non-data value never travels. **/
type JSONShapeKeep<V> = unknown extends V
  ? true
  : [Exclude<V, JSONShapeStripped | undefined | void>] extends [never]
    ? false
    : true;

/** Any / unknown is optional on the keyed wire: it may be `undefined`, whose key JSON drops. **/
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
    ? JSONShapeIsIndexKey<K> extends true
      ? K
      : never
    : never
  : never;

/** Every declared field's wire: TS checks each field against a string index (shape.go WidenFieldValues). **/
type JSONShapeFieldWires<T, Depth extends number> = {
  [K in keyof T as JSONShapeFieldKey<T, K> extends 'drop' ? never : K]-?:
    | JSONShape<JSONShapePropValue<T, K>, _JSONShapeDepth[Depth]>
    // TS checks an optional field's `T | undefined` against a string index.
    | (JSONShapeNoKeys extends Pick<T, K> ? undefined : never);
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

/** The keyed object wire, twin of json_wire_type.go ObjectLiteral. **/
type JSONShapeObject<T, Depth extends number> = JSONShapeFlat<
  {[K in keyof T as JSONShapeFieldKey<T, K> extends 'req' ? K : never]: JSONShape<T[K], _JSONShapeDepth[Depth]>} & {
    [K in keyof T as JSONShapeFieldKey<T, K> extends 'opt' ? K : never]?: JSONShape<
      JSONShapePropValue<T, K>,
      _JSONShapeDepth[Depth]
    >;
  } & JSONShapeIndex<T, Depth>
>;

type JSONShapeFlat<X> = {[K in keyof X]: X[K]};

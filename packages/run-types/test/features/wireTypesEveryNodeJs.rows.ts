// The rows kept out of the strict scriptc build, and every row's mutate pair.
// An any or unknown value is the caller's own JSON: mion passes it through, so the samples are JSON data.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {
  wireRows,
  type ReadonlyTags,
  type DateIndex,
  type Dict,
  type IndexWithProps,
  type Level,
  type LinkedList,
  type MaybeNode,
  type MaybeRecord,
  type NestedList,
  type NestedObject,
  type NumberRecord,
  type Parent,
  type Person,
  type QuotedKeys,
  type Template,
  type UndefinedOnlyProps,
  type UndefinedUnionProps,
} from './wireTypesEveryNode.rows.ts';
import {row, type Color, type WireRow} from './wireRow.ts';
import {
  classRows,
  type BagOrCounts,
  type BagsOrTexts,
  type Coin,
  type Price,
  type Stamp,
  type TockPropOrTexts,
  type TocksOrTexts,
} from './wireTypesClasses.rows.ts';
import {
  unionRows,
  type BigOrBool,
  type DateOrString,
  type LiteralUnion,
  type LooseUnion,
  type MaybeColor,
  type ObjectOrNull,
  type ScalarUnion,
  type ShapeUnion,
  type SubWrapUnion,
  type UnionArray,
  type StampProp,
  type StampOptional,
  type StampList,
  type StampTuple,
  type StampRecord,
  type StampMap,
  type StampSet,
  type StampNode,
  type StampKeyMap,
  type StampInUnion,
  type BigOrString,
  type TupleBesideStamp,
  type TupleOrString,
  type TagTupleBesideStamp,
  type TagTupleOrNumber,
  type StampTupleOrString,
  type StampTuples,
  type TupleCandidates,
  type RecursiveStampProp,
  type NullableNextOrStamp,
  type EmptyOrStamps,
} from './wireTypesUnions.rows.ts';
import {
  otherRows,
  type BigintSet,
  type DateIntersection,
  type DateMap,
  type DateRecord,
  type FixedTuple,
  type KeyedUndefined,
  type LiteralKeyRecord,
  type MaybeKeyMap,
  type NamedTuple,
  type UndefinedSlotTuple,
} from './wireTypesOthers.rows.ts';
import {treeRows, type Tree} from './wireTypesTree.rows.ts';

// A method is not data: the wire leaves it out. scriptc cannot hold the sample's function.
type WithMethod = {a: string; m(): number};
type UndefinedRecord = Record<string, undefined>;
type UnknownProp = {a: unknown; b: string};
type AnyProp = {a: any; b: string};

const firstAny = {a: 1} as any;
const firstUnknown = [1, 'a'] as unknown;

type TemplateIndex = {id?: string; [key: `x${string}`]: number};
type UnknownPropUnion = {a: unknown; k: string} | {b: string};
type UrlOrString = URL | string;
type AbsentKeyIndex = {id: string; [key: `x${string}`]: undefined; [key: string]: string | undefined};

// A root with no data has no wire: its factories throw. Where a typed signature names it, its W_ prints `null` until
// scriptc can lower `never[]` (TestTypedEmit_NonDataRootWireIsNull in the Go resolver pins that).
type SymbolsOnly = {s: symbol[]};
export const symbolsOnlyFactories = [
  // @mion-downgrade-error json-prepare-clone-all-members-skipped-root
  () => createPrepareForJsonFn<SymbolsOnly>(),
  // @mion-downgrade-error json-prepare-clone-all-members-skipped-root
  () => createPrepareForJsonFn<SymbolsOnly>(undefined, {strategy: 'compact'}),
];

type OptionalTuple = [Date, string?, boolean?];
type RestTuple = [Date, ...string[]];
type UndefinedSet = Set<undefined>;

type LinkedShelf = {v: LinkedBox} | {v: Date};
type LinkedBox = {v: LinkedShelf} | {v: Date} | number;

export const looseWireRows: WireRow[] = [
  row<any>({
    name: 'any',
    json: {clone: ['{"a":1}', '[1,"a"]', '"a"', 'null'], compact: ['{"a":1}', '[1,"a"]', '"a"', 'null']},
    samples: () => [{a: 1}, [1, 'a'], 'a', null],
    ids: [getRunTypeId<any>(), getRunTypeId(firstAny)],
    clone: [createPrepareForJsonFn<any>(), createRestoreFromJsonFn<any>()],
    compact: [
      createPrepareForJsonFn<any>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<any>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<unknown>({
    name: 'unknown',
    json: {clone: ['[1,"a"]', '{"b":[true]}', '2'], compact: ['[1,"a"]', '{"b":[true]}', '2']},
    samples: () => [[1, 'a'], {b: [true]}, 2],
    ids: [getRunTypeId<unknown>(), getRunTypeId(firstUnknown)],
    clone: [createPrepareForJsonFn<unknown>(), createRestoreFromJsonFn<unknown>()],
    compact: [
      createPrepareForJsonFn<unknown>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<unknown>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<unknown[]>({
    name: 'array of unknown',
    json: {clone: ['[1,"a",{"b":null}]'], compact: ['[1,"a",{"b":null}]']},
    samples: () => [[1, 'a', {b: null}]],
    ids: [getRunTypeId<unknown[]>(), getRunTypeId([1] as unknown[])],
    clone: [createPrepareForJsonFn<unknown[]>(), createRestoreFromJsonFn<unknown[]>()],
    compact: [
      createPrepareForJsonFn<unknown[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<unknown[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<any[]>({
    name: 'array of any',
    json: {clone: ['[{"a":1},"b"]'], compact: ['[{"a":1},"b"]']},
    samples: () => [[{a: 1}, 'b']],
    ids: [getRunTypeId<any[]>(), getRunTypeId([1] as any[])],
    clone: [createPrepareForJsonFn<any[]>(), createRestoreFromJsonFn<any[]>()],
    compact: [
      createPrepareForJsonFn<any[]>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<any[]>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<WithMethod>({
    name: 'object with a method',
    json: {clone: ['{"a":"x"}'], compact: ['["x"]']},
    samples: () => [{a: 'x', m: () => 1}],
    // The restore holds no method: an assertion types that data-only value as the row's T.
    restored: {clone: () => [{a: 'x'} as WithMethod], compact: () => [{a: 'x'} as WithMethod]},
    ids: [getRunTypeId<WithMethod>(), getRunTypeId({a: 'x', m: () => 1} as WithMethod)],
    clone: [createPrepareForJsonFn<WithMethod>(), createRestoreFromJsonFn<WithMethod>()],
    compact: [
      createPrepareForJsonFn<WithMethod>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<WithMethod>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UndefinedRecord>({
    name: 'record of undefined',
    json: {clone: ['{}', '{}'], compact: ['{}', '{}']},
    samples: () => [{a: undefined}, {}],
    // A key only holding `undefined` is never on the wire.
    restored: {clone: () => [{}, {}], compact: () => [{}, {}]},
    ids: [getRunTypeId<UndefinedRecord>(), getRunTypeId({} as UndefinedRecord)],
    clone: [createPrepareForJsonFn<UndefinedRecord>(), createRestoreFromJsonFn<UndefinedRecord>()],
    compact: [
      createPrepareForJsonFn<UndefinedRecord>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedRecord>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UnknownProp>({
    name: 'required unknown prop',
    json: {
      clone: ['{"a":1,"b":"x"}', '{"a":{"c":[1]},"b":"y"}', '{"a":null,"b":"z"}', '{"b":"w"}'],
      compact: ['{"a":1,"b":"x"}', '{"a":{"c":[1]},"b":"y"}', '{"a":null,"b":"z"}', '{"b":"w"}'],
    },
    samples: (): UnknownProp[] => [
      {a: 1, b: 'x'},
      {a: {c: [1]}, b: 'y'},
      {a: null, b: 'z'},
      {a: undefined, b: 'w'},
    ],
    // JSON drops a key holding undefined: every restore writes it back as undefined.
    ids: [getRunTypeId<UnknownProp>(), getRunTypeId({a: 1, b: 'x'} as UnknownProp)],
    clone: [createPrepareForJsonFn<UnknownProp>(), createRestoreFromJsonFn<UnknownProp>()],
    compact: [
      createPrepareForJsonFn<UnknownProp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UnknownProp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<AnyProp>({
    name: 'required any prop',
    json: {
      clone: ['{"a":"v","b":"x"}', '{"a":[true],"b":"y"}', '{"b":"w"}'],
      compact: ['{"a":"v","b":"x"}', '{"a":[true],"b":"y"}', '{"b":"w"}'],
    },
    samples: (): AnyProp[] => [
      {a: 'v', b: 'x'},
      {a: [true], b: 'y'},
      {a: undefined, b: 'w'},
    ],
    ids: [getRunTypeId<AnyProp>(), getRunTypeId({a: 1, b: 'x'} as AnyProp)],
    clone: [createPrepareForJsonFn<AnyProp>(), createRestoreFromJsonFn<AnyProp>()],
    compact: [
      createPrepareForJsonFn<AnyProp>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<AnyProp>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UnknownPropUnion>({
    name: 'required unknown prop in a union member',
    json: {clone: ['{"a":1,"k":"x"}', '{"k":"y"}', '{"b":"z"}'], compact: ['{"a":1,"k":"x"}', '{"k":"y"}', '{"b":"z"}']},
    samples: (): UnknownPropUnion[] => [{a: 1, k: 'x'}, {a: undefined, k: 'y'}, {b: 'z'}],
    ids: [getRunTypeId<UnknownPropUnion>(), getRunTypeId({b: 'z'} as UnknownPropUnion)],
    clone: [createPrepareForJsonFn<UnknownPropUnion>(), createRestoreFromJsonFn<UnknownPropUnion>()],
    compact: [
      createPrepareForJsonFn<UnknownPropUnion>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UnknownPropUnion>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<AbsentKeyIndex>({
    name: 'index of undefined beside a live index',
    json: {clone: ['{"id":"a","other":"o"}'], compact: ['{"id":"a","other":"o"}']},
    samples: (): AbsentKeyIndex[] => [{id: 'a', xa: undefined, other: 'o'}],
    // A key the undefined index holds never reaches the wire.
    restored: {clone: () => [{id: 'a', other: 'o'}], compact: () => [{id: 'a', other: 'o'}]},
    ids: [getRunTypeId<AbsentKeyIndex>(), getRunTypeId({id: 'a'} as AbsentKeyIndex)],
    clone: [createPrepareForJsonFn<AbsentKeyIndex>(), createRestoreFromJsonFn<AbsentKeyIndex>()],
    compact: [
      createPrepareForJsonFn<AbsentKeyIndex>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<AbsentKeyIndex>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<TemplateIndex>({
    name: 'optional prop next to a template key index',
    json: {clone: ['{"xa":1}', '{"xb":2,"id":"a"}'], compact: ['{"xa":1}', '{"xb":2,"id":"a"}']},
    samples: (): TemplateIndex[] => [{xa: 1}, {id: 'a', xb: 2}],
    ids: [getRunTypeId<TemplateIndex>(), getRunTypeId({xa: 1} as TemplateIndex)],
    clone: [createPrepareForJsonFn<TemplateIndex>(), createRestoreFromJsonFn<TemplateIndex>()],
    compact: [
      createPrepareForJsonFn<TemplateIndex>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<TemplateIndex>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<OptionalTuple>({
    name: 'tuple with optional slots',
    json: {
      clone: [
        '["1970-01-01T00:00:00.000Z"]',
        '["1970-01-01T00:00:00.000Z","x"]',
        '["1970-01-01T00:00:00.000Z","x",true]',
        '["1970-01-01T00:00:00.000Z",null,true]',
      ],
      compact: [
        '["1970-01-01T00:00:00.000Z"]',
        '["1970-01-01T00:00:00.000Z","x"]',
        '["1970-01-01T00:00:00.000Z","x",true]',
        '["1970-01-01T00:00:00.000Z",null,true]',
      ],
    },
    samples: (): OptionalTuple[] => [[new Date(0)], [new Date(0), 'x'], [new Date(0), 'x', true], [new Date(0), undefined, true]],
    ids: [getRunTypeId<OptionalTuple>(), getRunTypeId([new Date(0)] as OptionalTuple)],
    clone: [createPrepareForJsonFn<OptionalTuple>(), createRestoreFromJsonFn<OptionalTuple>()],
    compact: [
      createPrepareForJsonFn<OptionalTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<OptionalTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<RestTuple>({
    name: 'tuple with a rest',
    json: {
      clone: ['["1970-01-01T00:00:00.000Z"]', '["1970-01-01T00:00:00.000Z","a","b"]'],
      compact: ['["1970-01-01T00:00:00.000Z"]', '["1970-01-01T00:00:00.000Z","a","b"]'],
    },
    samples: (): RestTuple[] => [[new Date(0)], [new Date(0), 'a', 'b']],
    ids: [getRunTypeId<RestTuple>(), getRunTypeId([new Date(0)] as RestTuple)],
    clone: [createPrepareForJsonFn<RestTuple>(), createRestoreFromJsonFn<RestTuple>()],
    compact: [
      createPrepareForJsonFn<RestTuple>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<RestTuple>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UndefinedSet>({
    name: 'Set of undefined',
    json: {clone: ['[null]'], compact: ['[null]']},
    samples: (): UndefinedSet[] => [new Set([undefined])],
    ids: [getRunTypeId<UndefinedSet>(), getRunTypeId(new Set() as UndefinedSet)],
    clone: [createPrepareForJsonFn<UndefinedSet>(), createRestoreFromJsonFn<UndefinedSet>()],
    compact: [
      createPrepareForJsonFn<UndefinedSet>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UndefinedSet>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<URL>({
    name: 'URL',
    json: {clone: ['"https://a.b/c"'], compact: ['"https://a.b/c"']},
    samples: (): URL[] => [new URL('https://a.b/c')],
    ids: [getRunTypeId<URL>(), getRunTypeId(new URL('https://a.b/') as URL)],
    clone: [createPrepareForJsonFn<URL>(), createRestoreFromJsonFn<URL>()],
    compact: [
      createPrepareForJsonFn<URL>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<URL>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<UrlOrString>({
    name: 'URL or string',
    json: {
      clone: ['[1,"https://mion.io/"]', '[0,"https://mion.io/"]'],
      compact: ['[1,"https://mion.io/"]', '[0,"https://mion.io/"]'],
    },
    samples: (): UrlOrString[] => [new URL('https://mion.io/'), 'https://mion.io/'],
    ids: [getRunTypeId<UrlOrString>(), getRunTypeId('x' as UrlOrString)],
    clone: [createPrepareForJsonFn<UrlOrString>(), createRestoreFromJsonFn<UrlOrString>()],
    compact: [
      createPrepareForJsonFn<UrlOrString>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<UrlOrString>(undefined, {strategy: 'compact'}),
    ],
  }),
  row<Temporal.Instant>({
    name: 'Temporal instant',
    json: {clone: ['"1970-01-01T00:00:00Z"'], compact: ['"1970-01-01T00:00:00Z"']},
    samples: (): Temporal.Instant[] => [Temporal.Instant.fromEpochMilliseconds(0)],
    ids: [getRunTypeId<Temporal.Instant>(), getRunTypeId(Temporal.Instant.fromEpochMilliseconds(0) as Temporal.Instant)],
    clone: [createPrepareForJsonFn<Temporal.Instant>(), createRestoreFromJsonFn<Temporal.Instant>()],
    compact: [
      createPrepareForJsonFn<Temporal.Instant>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Temporal.Instant>(undefined, {strategy: 'compact'}),
    ],
  }),
  // Node only to keep its 16 untyped findings out of the strict scriptc pin; linkedUnions.test.ts runs linked unions there.
  row<LinkedShelf>({
    name: 'two unions that hold each other, each beside a Date',
    json: {
      clone: ['{"v":{"v":{"v":"1970-01-01T00:00:00.000Z"}}}', '{"v":5}', '{"v":"1970-01-01T00:00:00.000Z"}'],
      compact: ['[[["1970-01-01T00:00:00.000Z"]]]', '[5]', '["1970-01-01T00:00:00.000Z"]'],
    },
    samples: (): LinkedShelf[] => [{v: {v: {v: new Date(0)}}}, {v: 5}, {v: new Date(0)}],
    ids: [getRunTypeId<LinkedShelf>(), getRunTypeId({v: 5} as LinkedShelf)],
    clone: [createPrepareForJsonFn<LinkedShelf>(), createRestoreFromJsonFn<LinkedShelf>()],
    compact: [
      createPrepareForJsonFn<LinkedShelf>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<LinkedShelf>(undefined, {strategy: 'compact'}),
    ],
  }),
];

/** Each row's mutate pair, by row name. **/
type Prepare = (value: any) => unknown;
type Restore = (value: unknown) => unknown;

export const mutatePairs: Record<string, [Prepare, Restore]> = {
  string: [
    createPrepareForJsonFn<string>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<string>(undefined, {strategy: 'mutate'}),
  ],
  number: [
    createPrepareForJsonFn<number>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<number>(undefined, {strategy: 'mutate'}),
  ],
  boolean: [
    createPrepareForJsonFn<boolean>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<boolean>(undefined, {strategy: 'mutate'}),
  ],
  null: [
    createPrepareForJsonFn<null>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<null>(undefined, {strategy: 'mutate'}),
  ],
  undefined: [
    createPrepareForJsonFn<undefined>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<undefined>(undefined, {strategy: 'mutate'}),
  ],
  void: [
    createPrepareForJsonFn<void>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<void>(undefined, {strategy: 'mutate'}),
  ],
  bigint: [
    createPrepareForJsonFn<bigint>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<bigint>(undefined, {strategy: 'mutate'}),
  ],
  'string literal': [
    createPrepareForJsonFn<'on'>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<'on'>(undefined, {strategy: 'mutate'}),
  ],
  'number literal': [
    createPrepareForJsonFn<2>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<2>(undefined, {strategy: 'mutate'}),
  ],
  'template literal': [
    createPrepareForJsonFn<Template>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Template>(undefined, {strategy: 'mutate'}),
  ],
  'string enum': [
    createPrepareForJsonFn<Color>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Color>(undefined, {strategy: 'mutate'}),
  ],
  'number enum': [
    createPrepareForJsonFn<Level>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Level>(undefined, {strategy: 'mutate'}),
  ],
  object: [
    createPrepareForJsonFn<object>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<object>(undefined, {strategy: 'mutate'}),
  ],
  any: [
    createPrepareForJsonFn<any>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<any>(undefined, {strategy: 'mutate'}),
  ],
  unknown: [
    createPrepareForJsonFn<unknown>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<unknown>(undefined, {strategy: 'mutate'}),
  ],
  array: [
    createPrepareForJsonFn<string[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<string[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of undefined': [
    createPrepareForJsonFn<undefined[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<undefined[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of void': [
    createPrepareForJsonFn<void[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<void[]>(undefined, {strategy: 'mutate'}),
  ],
  'array with undefined items': [
    createPrepareForJsonFn<(string | undefined)[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<(string | undefined)[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of bigint': [
    createPrepareForJsonFn<bigint[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<bigint[]>(undefined, {strategy: 'mutate'}),
  ],
  'nested array': [
    createPrepareForJsonFn<number[][]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<number[][]>(undefined, {strategy: 'mutate'}),
  ],
  'readonly array': [
    createPrepareForJsonFn<readonly string[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<readonly string[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of unknown': [
    createPrepareForJsonFn<unknown[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<unknown[]>(undefined, {strategy: 'mutate'}),
  ],
  'array of any': [
    createPrepareForJsonFn<any[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<any[]>(undefined, {strategy: 'mutate'}),
  ],
  interface: [
    createPrepareForJsonFn<Person>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Person>(undefined, {strategy: 'mutate'}),
  ],
  'props holding undefined in a union': [
    createPrepareForJsonFn<UndefinedUnionProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedUnionProps>(undefined, {strategy: 'mutate'}),
  ],
  'props only holding undefined': [
    createPrepareForJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedOnlyProps>(undefined, {strategy: 'mutate'}),
  ],
  'nested object': [
    createPrepareForJsonFn<NestedObject>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'mutate'}),
  ],
  'quoted keys': [
    createPrepareForJsonFn<QuotedKeys>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<QuotedKeys>(undefined, {strategy: 'mutate'}),
  ],
  record: [
    createPrepareForJsonFn<NumberRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NumberRecord>(undefined, {strategy: 'mutate'}),
  ],
  'record of undefined': [
    createPrepareForJsonFn<UndefinedRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedRecord>(undefined, {strategy: 'mutate'}),
  ],
  'record holding undefined in a union': [
    createPrepareForJsonFn<MaybeRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<MaybeRecord>(undefined, {strategy: 'mutate'}),
  ],
  'index signature with props': [
    createPrepareForJsonFn<IndexWithProps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<IndexWithProps>(undefined, {strategy: 'mutate'}),
  ],
  'object with a method': [
    createPrepareForJsonFn<WithMethod>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<WithMethod>(undefined, {strategy: 'mutate'}),
  ],
  'recursive interface': [
    createPrepareForJsonFn<Tree>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Tree>(undefined, {strategy: 'mutate'}),
  ],
  'optional recursive prop': [
    createPrepareForJsonFn<LinkedList>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<LinkedList>(undefined, {strategy: 'mutate'}),
  ],
  'recursive prop holding undefined in a union': [
    createPrepareForJsonFn<MaybeNode>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<MaybeNode>(undefined, {strategy: 'mutate'}),
  ],
  'mutually recursive interfaces': [
    createPrepareForJsonFn<Parent>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Parent>(undefined, {strategy: 'mutate'}),
  ],
  'recursive array': [
    createPrepareForJsonFn<NestedList>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NestedList>(undefined, {strategy: 'mutate'}),
  ],
  'recursive index signature': [
    createPrepareForJsonFn<Dict>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Dict>(undefined, {strategy: 'mutate'}),
  ],
  'readonly array of Date': [
    createPrepareForJsonFn<readonly Date[]>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<readonly Date[]>(undefined, {strategy: 'mutate'}),
  ],
  'index signature next to a Date prop': [
    createPrepareForJsonFn<DateIndex>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<DateIndex>(undefined, {strategy: 'mutate'}),
  ],
  'readonly array and tuple passed through next to a Date': [
    createPrepareForJsonFn<ReadonlyTags>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<ReadonlyTags>(undefined, {strategy: 'mutate'}),
  ],
  'optional prop next to a template key index': [
    createPrepareForJsonFn<TemplateIndex>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TemplateIndex>(undefined, {strategy: 'mutate'}),
  ],
  'index of undefined beside a live index': [
    createPrepareForJsonFn<AbsentKeyIndex>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<AbsentKeyIndex>(undefined, {strategy: 'mutate'}),
  ],
  'required undefined prop in a keyed object': [
    createPrepareForJsonFn<KeyedUndefined>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<KeyedUndefined>(undefined, {strategy: 'mutate'}),
  ],
  'required unknown prop in a union member': [
    createPrepareForJsonFn<UnknownPropUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UnknownPropUnion>(undefined, {strategy: 'mutate'}),
  ],
  'required unknown prop': [
    createPrepareForJsonFn<UnknownProp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UnknownProp>(undefined, {strategy: 'mutate'}),
  ],
  'required any prop': [
    createPrepareForJsonFn<AnyProp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<AnyProp>(undefined, {strategy: 'mutate'}),
  ],
  'class with its own serialize handler': [
    createPrepareForJsonFn<Price>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Price>(undefined, {strategy: 'mutate'}),
  ],
  'class whose serialize writes an object': [
    createPrepareForJsonFn<Coin>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Coin>(undefined, {strategy: 'mutate'}),
  ],
  'class whose wire type is wider than its serialize return': [
    createPrepareForJsonFn<Stamp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Stamp>(undefined, {strategy: 'mutate'}),
  ],
  'an array of a class beside a string array': [
    createPrepareForJsonFn<TocksOrTexts>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TocksOrTexts>(undefined, {strategy: 'mutate'}),
  ],
  'an array of an indexed class beside a string array': [
    createPrepareForJsonFn<BagsOrTexts>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<BagsOrTexts>(undefined, {strategy: 'mutate'}),
  ],
  'an indexed class beside a record': [
    createPrepareForJsonFn<BagOrCounts>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<BagOrCounts>(undefined, {strategy: 'mutate'}),
  ],
  'a merged prop holding a class array or a string array': [
    createPrepareForJsonFn<TockPropOrTexts>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TockPropOrTexts>(undefined, {strategy: 'mutate'}),
  ],
  'union of raw atomic arms': [
    createPrepareForJsonFn<ScalarUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<ScalarUnion>(undefined, {strategy: 'mutate'}),
  ],
  'union with a Date arm': [
    createPrepareForJsonFn<DateOrString>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<DateOrString>(undefined, {strategy: 'mutate'}),
  ],
  'union with a bigint arm': [
    createPrepareForJsonFn<BigOrBool>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<BigOrBool>(undefined, {strategy: 'mutate'}),
  ],
  'enum or undefined': [
    createPrepareForJsonFn<MaybeColor>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<MaybeColor>(undefined, {strategy: 'mutate'}),
  ],
  'union of literals': [
    createPrepareForJsonFn<LiteralUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<LiteralUnion>(undefined, {strategy: 'mutate'}),
  ],
  'discriminated object union': [
    createPrepareForJsonFn<ShapeUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<ShapeUnion>(undefined, {strategy: 'mutate'}),
  ],
  'object union with no tag': [
    createPrepareForJsonFn<LooseUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<LooseUnion>(undefined, {strategy: 'mutate'}),
  ],
  'merged prop that sub-wraps': [
    createPrepareForJsonFn<SubWrapUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<SubWrapUnion>(undefined, {strategy: 'mutate'}),
  ],
  'object or null': [
    createPrepareForJsonFn<ObjectOrNull>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<ObjectOrNull>(undefined, {strategy: 'mutate'}),
  ],
  'array of a union': [
    createPrepareForJsonFn<UnionArray>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UnionArray>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union at a prop': [
    createPrepareForJsonFn<StampProp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampProp>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union at an optional prop': [
    createPrepareForJsonFn<StampOptional>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampOptional>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union as array items': [
    createPrepareForJsonFn<StampList>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampList>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union in a tuple slot': [
    createPrepareForJsonFn<StampTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampTuple>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union as record values': [
    createPrepareForJsonFn<StampRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampRecord>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union as Map values': [
    createPrepareForJsonFn<StampMap>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampMap>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union as Set items': [
    createPrepareForJsonFn<StampSet>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampSet>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union in a recursive type': [
    createPrepareForJsonFn<StampNode>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampNode>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union as a Map key': [
    createPrepareForJsonFn<StampKeyMap>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampKeyMap>(undefined, {strategy: 'mutate'}),
  ],
  'colliding union inside an object union': [
    createPrepareForJsonFn<StampInUnion>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampInUnion>(undefined, {strategy: 'mutate'}),
  ],
  'a pair-shaped tuple in a colliding union': [
    createPrepareForJsonFn<TupleBesideStamp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TupleBesideStamp>(undefined, {strategy: 'mutate'}),
  ],
  'a pair-shaped tuple in a union with no collision': [
    createPrepareForJsonFn<TupleOrString>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TupleOrString>(undefined, {strategy: 'mutate'}),
  ],
  'a tuple spelled like an index pair in a colliding union': [
    createPrepareForJsonFn<TagTupleBesideStamp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TagTupleBesideStamp>(undefined, {strategy: 'mutate'}),
  ],
  'a tuple spelled like an index pair in a union with no collision': [
    createPrepareForJsonFn<TagTupleOrNumber>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TagTupleOrNumber>(undefined, {strategy: 'mutate'}),
  ],
  'a colliding union inside a tuple member': [
    createPrepareForJsonFn<StampTupleOrString>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampTupleOrString>(undefined, {strategy: 'mutate'}),
  ],
  'two tuple members read back differently': [
    createPrepareForJsonFn<StampTuples>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<StampTuples>(undefined, {strategy: 'mutate'}),
  ],
  'a pair-shaped tuple and a string as one merged prop': [
    createPrepareForJsonFn<TupleCandidates>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<TupleCandidates>(undefined, {strategy: 'mutate'}),
  ],
  'bigint or string': [
    createPrepareForJsonFn<BigOrString>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<BigOrString>(undefined, {strategy: 'mutate'}),
  ],
  'URL or string': [
    createPrepareForJsonFn<UrlOrString>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UrlOrString>(undefined, {strategy: 'mutate'}),
  ],
  'fixed tuple': [
    createPrepareForJsonFn<FixedTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<FixedTuple>(undefined, {strategy: 'mutate'}),
  ],
  'tuple with optional slots': [
    createPrepareForJsonFn<OptionalTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<OptionalTuple>(undefined, {strategy: 'mutate'}),
  ],
  'tuple with an undefined slot': [
    createPrepareForJsonFn<UndefinedSlotTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedSlotTuple>(undefined, {strategy: 'mutate'}),
  ],
  'tuple with a rest': [
    createPrepareForJsonFn<RestTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<RestTuple>(undefined, {strategy: 'mutate'}),
  ],
  'named tuple': [
    createPrepareForJsonFn<NamedTuple>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NamedTuple>(undefined, {strategy: 'mutate'}),
  ],
  'record of Dates': [
    createPrepareForJsonFn<DateRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<DateRecord>(undefined, {strategy: 'mutate'}),
  ],
  'record with literal keys': [
    createPrepareForJsonFn<LiteralKeyRecord>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<LiteralKeyRecord>(undefined, {strategy: 'mutate'}),
  ],
  Map: [
    createPrepareForJsonFn<DateMap>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<DateMap>(undefined, {strategy: 'mutate'}),
  ],
  'Map with undefined keys': [
    createPrepareForJsonFn<MaybeKeyMap>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<MaybeKeyMap>(undefined, {strategy: 'mutate'}),
  ],
  Set: [
    createPrepareForJsonFn<BigintSet>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<BigintSet>(undefined, {strategy: 'mutate'}),
  ],
  'Set of undefined': [
    createPrepareForJsonFn<UndefinedSet>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<UndefinedSet>(undefined, {strategy: 'mutate'}),
  ],
  Date: [
    createPrepareForJsonFn<Date>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Date>(undefined, {strategy: 'mutate'}),
  ],
  URL: [
    createPrepareForJsonFn<URL>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<URL>(undefined, {strategy: 'mutate'}),
  ],
  'Temporal instant': [
    createPrepareForJsonFn<Temporal.Instant>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<Temporal.Instant>(undefined, {strategy: 'mutate'}),
  ],
  intersection: [
    createPrepareForJsonFn<DateIntersection>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<DateIntersection>(undefined, {strategy: 'mutate'}),
  ],
  'a merged prop holding its own union beside a Date': [
    createPrepareForJsonFn<RecursiveStampProp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<RecursiveStampProp>(undefined, {strategy: 'mutate'}),
  ],
  'two unions that hold each other, each beside a Date': [
    createPrepareForJsonFn<LinkedShelf>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<LinkedShelf>(undefined, {strategy: 'mutate'}),
  ],
  'a merged prop holding its own union or null beside a Date': [
    createPrepareForJsonFn<NullableNextOrStamp>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<NullableNextOrStamp>(undefined, {strategy: 'mutate'}),
  ],
  'an empty object beside a Date array': [
    createPrepareForJsonFn<EmptyOrStamps>(undefined, {strategy: 'mutate'}),
    createRestoreFromJsonFn<EmptyOrStamps>(undefined, {strategy: 'mutate'}),
  ],
};

// An encoder with an untyped body names no wire type, so no module prints it. An object that holds the row's type does.
type HeldWires = {
  dateIndex: DateIndex;
  maybeNode: MaybeNode;
  bagOrCounts: BagOrCounts;
  bagsOrTexts: BagsOrTexts;
  coin: Coin;
  price: Price;
  stamp: Stamp;
  tockPropOrTexts: TockPropOrTexts;
  tocksOrTexts: TocksOrTexts;
  bigOrBool: BigOrBool;
  looseUnion: LooseUnion;
  maybeColor: MaybeColor;
  objectOrNull: ObjectOrNull;
  shapeUnion: ShapeUnion;
  subWrapUnion: SubWrapUnion;
  stampInUnion: StampInUnion;
  bigOrString: BigOrString;
  tupleBesideStamp: TupleBesideStamp;
  tagTupleBesideStamp: TagTupleBesideStamp;
  stampTupleOrString: StampTupleOrString;
  stampTuples: StampTuples;
  tupleCandidates: TupleCandidates;
  recursiveStampProp: RecursiveStampProp;
  nullableNextOrStamp: NullableNextOrStamp;
  emptyOrStamps: EmptyOrStamps;
  templateIndex: TemplateIndex;
  unknownPropUnion: UnknownPropUnion;
  urlOrString: UrlOrString;
  absentKeyIndex: AbsentKeyIndex;
  restTuple: RestTuple;
};
export const heldWireEncoders = [
  createPrepareForJsonFn<HeldWires>(),
  createPrepareForJsonFn<HeldWires>(undefined, {strategy: 'compact'}),
];

/** Every rows table, the Node-only one included. **/
export const allWireRows: WireRow[] = [...wireRows, ...treeRows, ...classRows, ...unionRows, ...otherRows, ...looseWireRows];

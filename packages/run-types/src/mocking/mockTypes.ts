// Public types for the mock-value generator; `createMockDataFn<T>()` merges caller options over
// `defaultMockOptions` before walking the runtype graph.

import type {StringParams} from '../formats/string/stringFormats.ts';
import type {DataOnly, DataOnlyNativeExtra} from '../runtypes/dataOnly.ts';
import type {__rtContains, __rtFormatName, __rtLabels, __rtPatternProps, __rtPropNames} from '../runtypes/sentinelKeys.ts';
import type {RunType} from '../runtypes/types.ts';
import type {MockRandom} from './mockRandom.ts';

/** Per-call options for value generation, ported field-for-field from the reference implementation. **/
export interface MockOptions {
  /** Pool for `any` / `unknown` kinds. **/
  anyValuesList: unknown[];
  /** Inclusive bounds for `mockNumber` / `mockBigInt`. **/
  minNumber?: number;
  maxNumber?: number;
  /** Inclusive timestamp bounds for `mockDate`. **/
  minDate?: number | Date;
  maxDate?: number | Date;
  /** Force a specific enum branch. **/
  enumIndex?: number;
  /** Pool for the `object` kind. **/
  objectList: object[];
  /** Promise resolution delay (ms). 0 = synchronous (microtask). **/
  promiseTimeOut: number;
  /** When set the mocked Promise rejects with this value. **/
  promiseReject?: unknown;
  /** Pool for the `regexp` kind, drawn only when `nonDataTypes` is on (a RegExp is not data). **/
  regexpList: RegExp[];
  /** Upper bound used when `stringLength` is omitted. **/
  maxRandomStringLength: number;
  /** Force a specific string length. **/
  stringLength?: number;
  /** Character set used by `mockString`. **/
  stringCharSet: string;
  symbolLength?: number;
  symbolCharSet?: string;
  symbolName?: string;
  /** Upper bound for array / Map / Set / indexSignature sizes. **/
  maxRandomItemsLength: number;
  /** Force a specific length. **/
  arrayLength?: number;
  /** Probability (0..1) that an optional is included. Decays by depth. **/
  optionalProbability: number;
  /** Per-property override of `optionalProbability`. **/
  optionalPropertyProbability?: Record<string | number, number>;
  /** Force a specific union branch. **/
  unionIndex?: number;
  tupleOptions?: MockOptions[];
  paramsOptions?: MockOptions[];
  /** Informational only — `maxMockRecursion` decay handles the practical case. **/
  maxStackDepth: number;
  /** Cap on stack re-entry before mocking bails to `undefined`; with the probability decay it guarantees termination. **/
  maxMockRecursion: number;
  /** Generate values for the DataOnly-stripped kinds (functions / methods / call signatures, `RegExp`, and the
   *  non-serialisable natives) instead of skipping or throwing on them. Off by default, since a mock is a
   *  DataOnly-shaped value; on, the mock carries the non-data members and exercises the serializers' drop / fail. **/
  nonDataTypes?: boolean;
  /** Generate a value that FAILS `validate<T>`: a mock with ONE position replaced by a wrong value, checked by the type's
   *  own validator. Only a type that accepts everything (`any`) still gets a valid one; a type with no validator
   *  (a function, `symbol`, `RegExp`, …) is replaced whole. Off by default. **/
  invalid?: boolean;
  /** Biases how DEEP (0..1) the `invalid` value lands: `1` breaks a leaf, `0` replaces the whole root, values in between
   *  reach every depth (a whole nested object can become a non-object). A `Date`, `Map`, `Set` or registered class is
   *  replaced whole. Default `0.85`, usually a deep field. **/
  invalidLeafProbability?: number;
  /** Draw credit-card mocks from the published gateway sandbox numbers (`4111111111111111`, ...) instead of
   *  generating a fresh one. Off by default; turn it on when the mocked data reaches a real gateway sandbox,
   *  which rejects anything else. **/
  testCreditCards?: boolean;
  /** Seed the value generator so the same seed always produces the same value for a given type; omitted keeps
   *  native randomness. Settable at the factory or per call, and a per-call seed overrides a factory seed.
   *  Time-based values (Date / Temporal / uuid v7) are pinned to a fixed reference instant under a seed. **/
  seed?: number;
  /** Internal, not caller-facing: the `MockRandom` every draw of one generation shares, built by
   *  `createMockDataFn` from `seed` and carried here so it threads through the walker.
   *  Absent ⇒ the mock path falls back to the shared native instance. **/
  random?: MockRandom;
}

/** What a function in `values` can draw from. **/
export interface MockFieldContext {
  /** The mock's own random source: drawn from it, a value repeats under a seed. **/
  random: MockRandom;
  /** Runs a named mock generator under a string format's rules (length, characters). **/
  generate(name: string, params?: StringParams): string;
}

/** Answers for the whole value of the field it is named under. **/
export type MockAnswer<V> = (context: MockFieldContext) => V;

type IsUnion<T, All = T> = [T] extends [never] ? false : T extends unknown ? ([All] extends [T] ? false : true) : never;
type HasFormat<T> = typeof __rtFormatName extends keyof T ? true : false;
type Brands = typeof __rtFormatName | typeof __rtContains | typeof __rtPatternProps | typeof __rtPropNames | typeof __rtLabels;
/** The declared names, index signatures and format brands left out. **/
type FieldNames<T> = keyof {
  [K in keyof T as K extends string | number
    ? Record<never, never> extends Record<K, 1>
      ? never
      : K extends `__rt${string}`
        ? never
        : K
    : never]: 1;
};
type ShallowerDepth = [never, 0, 1, 2, 3, 4, 5, 6, 7, 8];

/** Mapping over a branded tuple gives an object, `length` and the methods included, so its slots go by index. **/
type BrandedSlots<T, Depth extends number> = {[K in keyof T as K extends `${number}` ? K : never]?: FieldValues<T[K], Depth>};

/** Settings for the inside of a value, `never` for a type that takes only a whole answer. `T` is not a union. **/
type Inside<T, Depth extends number> = unknown extends T
  ? never
  : [T] extends [number]
    ? `${number}` extends `${T}`
      ? HasFormat<T> extends true
        ? never
        : {min?: number; max?: number}
      : never
    : [T] extends [Date]
      ? HasFormat<T> extends true
        ? never
        : {min?: Date; max?: Date}
      : [T] extends [string | boolean | bigint | symbol | DataOnlyNativeExtra[keyof DataOnlyNativeExtra]]
        ? never
        : [T] extends [ReadonlyMap<infer K, infer V>]
          ? {keys?: FieldValues<K, Depth>; values?: FieldValues<V, Depth>}
          : [T] extends [ReadonlySet<infer I>]
            ? {items?: FieldValues<I, Depth>}
            : [T] extends [readonly (infer I)[]]
              ? number extends T['length']
                ? '0' extends keyof T
                  ? never
                  : T extends readonly [...unknown[], unknown]
                    ? never
                    : {items?: FieldValues<I, Depth>; length?: number; [Symbol.iterator]?: never}
                : Extract<keyof T, Brands> extends never
                  ? {[K in keyof T]: FieldValues<T[K], Depth> | undefined}
                  : BrandedSlots<T, Depth>
              : [T] extends [object]
                ? [FieldNames<T>] extends [never]
                  ? never
                  : {[K in FieldNames<T> & keyof T]?: FieldValues<T[K], Depth>}
                : never;

/** A function for the whole value, or settings one level down, up to 8 levels. **/
type FieldValues<T, Depth extends number = 8> =
  | MockAnswer<T>
  | (Depth extends 0 ? never : true extends IsUnion<NonNullable<T>> ? never : Inside<NonNullable<T>, ShallowerDepth[Depth]>);

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- a type nobody knows takes any values
export type MockValues<T> = unknown extends T ? any : FieldValues<DataOnly<T>>;

/** Wrapper bag, so a future option group (e.g. `validation`) keeps the signature. `T` is the mocked type. **/
export interface RunTypeMockOptions<T = unknown> {
  mock?: DeepPartial<MockOptions>;
  /** Your own value for any field, by name. `values` at the call replaces the factory's. **/
  values?: NoInfer<MockValues<T>>;
}

/** Internal: `RunTypeMockOptions` resolved over `defaultMockOptions` once per call, so the walker reads a full bag. **/
export interface ResolvedMockOptions {
  mock: MockOptions;
  /** Set for one index signature draw: it may make this many keys whatever `maxRandomItemsLength` says. **/
  minIndexKeys?: number;
  /** Set below a delayed promise: the nodes the mock was inside when it made the promise. **/
  earlierVisits?: readonly RunType[];
  /** See `MockCall.ending`. **/
  ending?: boolean;
  /** What the user's `values` hold for this node, unset when they name nothing in it. **/
  part?: unknown;
  /** Where `part` sits, for an error text: `values.address.zip`. **/
  path?: string;
}

/** Internal: what a generated mock function reads, beside its part of `values`. Later options become fields here. **/
export interface MockCall {
  /** Every draw of the call goes through this one source. **/
  r: MockRandom;
  /** The options at this node, unset ones included: the generated code falls back as the walker does. **/
  o: MockOptions;
  /** `defaultMockOptions`, for the pools and the character set an unset option falls back to. **/
  d: MockOptions;
  /** What the user registered at run time, and the helpers for `values`. **/
  f: UserMocks;
  /** How many item collections are above this node. **/
  itemLevel: number;
  /** The nearest visit of a node on a loop; unset until the mock enters one. **/
  visit?: MockVisit;
  /** The node just entered was visited more than `maxMockRecursion` times. **/
  pastLimit?: boolean;
  /** Set below a union that met the limit: every union that can reach a loop takes its soonest ending arm. **/
  ending?: boolean;
}

/** Internal: what generated code asks of registered functions and `values`. **/
export interface UserMocks {
  /** The registered function's value for type `id`, `undefined` to use the built-in's; unset until one is registered. **/
  format: (<T>(call: MockCall, id: string) => T | undefined) | undefined;
  /** `value` after the format transform of type `id`, unchanged when none is loaded. **/
  rewrite: <T>(value: T, id: string) => T;
  /** A registered generator's value for type `id`, or for its email `part`; always set, as an unregistered name throws. **/
  generator: (name: string, id: string, random: MockRandom, part?: string) => string;
  /** What a function of `values` is called with. **/
  context: (random: MockRandom) => MockFieldContext;
  /** The error for limits of `values` with no value between them. **/
  limits: (settings: object, min: string, max: string) => Error;
  /** The length `asked` by `settings`; throws when the type takes no list that long. **/
  length: (settings: object, asked: number, least: number, most: number) => number;
  /** Throws when `settings` ask for another length than the list reached. **/
  reached: (settings: object, asked: number | undefined, count: number) => void;
  /** Throws for a member that is no data. **/
  noData: (settings: object, name: string) => never;
  /** Throws for a type that no value can satisfy. **/
  impossible: (kind: number) => never;
}

/** Internal: one visit of a node that a mock can reach again from inside it. **/
interface MockVisit {
  /** The node's type id. **/
  id: string;
  /** Visits of this node the mock is inside, this one included. **/
  level: number;
  up: MockVisit | undefined;
}

/** Internal: a type's `mk` function. **/
export type GeneratedMockFn = (call: MockCall, values?: unknown) => unknown;

/** `values` is written out: with `RunTypeMockOptions<T>`, no mock fits `(options?: RunTypeMockOptions) => unknown`. **/
export type MockTypeFn<T = unknown> = (options?: Omit<RunTypeMockOptions, 'values'> & {values?: MockValues<T>}) => DataOnly<T>;

/** Recursive Partial over plain object branches; arrays, functions, `Date`, and `MockRandom` stay whole. **/
export type DeepPartial<T> = T extends object
  ? T extends ReadonlyArray<unknown> | Date | MockRandom | ((...args: never[]) => unknown)
    ? T
    : {[K in keyof T]?: DeepPartial<T[K]>}
  : T;

/** What `literal` holds on a template literal node. **/
export interface TemplateLiteralEnvelope {
  templateLiteral?: {
    texts?: string[];
    placeholders?: TemplateLiteralPlaceholder[];
  };
}

export interface TemplateLiteralPlaceholder {
  kind?: number;
  literal?: string | number | boolean;
}

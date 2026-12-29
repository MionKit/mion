// Public types for the mock-value generator; `createMockDataFn<T>()` merges caller options over
// `defaultMockOptions` before walking the runtype graph.

import type {StringParams} from '../formats/string/stringFormats.ts';
import type {DataOnly} from '../runtypes/dataOnly.ts';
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
  /** Generate a value that FAILS `validate<T>`: a normal mock with ONE position replaced by a wrong value, checked by
   *  the type's own validator. Only a type that accepts everything (`any`) still gets a valid one. The whole value is
   *  replaced for a type with no validator (a function, `symbol`, `RegExp`, …). Off by default. **/
  invalid?: boolean;
  /** When `invalid` is on, biases the DEPTH (0..1) at which the wrong value lands: `1` corrupts a leaf, `0` replaces
   *  the whole root, values in between spread the break across all depths (a mid value can replace a whole nested object
   *  with a non-object). Every place in a plain object or list is a candidate; a `Date`, `Map`, `Set` or registered
   *  class is replaced whole. Default `0.85`, usually a deep field. **/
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

/** Wrapper bag passed at factory or call site, so future option groups (e.g. `validation`) don't break the signature.
 *  `T` is the mocked type: unused here, it lets an augmentation of this interface type its own fields against `T`. **/
// eslint-disable-next-line @typescript-eslint/no-unused-vars
export interface RunTypeMockOptions<T = unknown> {
  mock?: DeepPartial<MockOptions>;
  /** Supplies or shapes node values while the walker descends. A call-site hook replaces the factory's. **/
  hook?: MockNodeHook;
  /** Internal, set by the walker: the hook's cursor at the current node, seeded from `hook.root`. **/
  hookCursor?: unknown;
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
  hook?: MockNodeHook;
  hookCursor?: unknown;
}

/** Internal: what a generated mock function reads. Later options become fields here, never new parameters. **/
export interface MockCall {
  /** Every draw of the call goes through this one source. **/
  r: MockRandom;
  /** The options at this node, unset ones included: the generated code falls back as the walker does. **/
  o: MockOptions;
  /** `defaultMockOptions`, for the pools and the character set an unset option falls back to. **/
  d: MockOptions;
  /** What the user registered at run time. **/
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

/** Internal: what generated code asks about the functions the user registered. **/
export interface UserMocks {
  /** The registered function's value for type `id`, `undefined` to use the built-in's; unset until one is registered. **/
  format: (<T>(call: MockCall, id: string) => T | undefined) | undefined;
  /** `value` after the format transform of type `id`, unchanged when none is loaded. **/
  rewrite: <T>(value: T, id: string) => T;
  /** A registered generator's value for type `id`, or for its email `part`; always set, as an unregistered name throws. **/
  generator: (name: string, id: string, random: MockRandom, part?: string) => string;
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
export type GeneratedMockFn = (call: MockCall) => unknown;

/** Lets a caller supply or shape a node's value while the walker descends; every member but `root` is optional. **/
export interface MockNodeHook<C = unknown> {
  /** The cursor at the walk's root. **/
  root: C;
  /** The cursor for one step down; undefined detaches the hook below this node. Absent, the cursor stays. **/
  descend?(cursor: C, step: MockStep): C | undefined;
  /** A value for this node, taken before the format and kind defaults, so it runs inside structural-format rejection. **/
  value?(cursor: C, node: MockNodeContext): {value: unknown} | undefined;
  /** Bounds for an unbranded number or Date; a format's own bounds are never widened. **/
  bounds?(cursor: C, node: MockNodeContext): {min?: number | Date; max?: number | Date} | undefined;
  /** An array's element count, before a formattedArray annotation clamps it. **/
  length?(cursor: C, node: MockNodeContext): number | undefined;
  /** Optional property or tuple member, asked before the draw with `node.runType` the member: true keeps, false omits, undefined draws. **/
  present?(cursor: C, node: MockNodeContext): boolean | undefined;
}

/** One step of the walk below a node: property, array item, tuple slot, Map key or value, Set member. **/
export type MockStep =
  | {kind: 'property'; name: string | number}
  | {kind: 'item'}
  | {kind: 'slot'; index: number}
  | {kind: 'mapKey'}
  | {kind: 'mapValue'}
  | {kind: 'setValue'};

/** The node a hook call is about. **/
export interface MockNodeContext {
  runType: RunType;
  random: MockRandom;
  mock: MockOptions;
  /** Runs a named mock generator under a string format's rules (length, characters). **/
  generate(name: string, params: StringParams): string;
}

/** Call-time options are typed loosely so the return type stays structurally stable across `T`. **/
export type MockTypeFn<T = unknown> = (options?: DeepPartial<RunTypeMockOptions>) => DataOnly<T>;

/** Recursive Partial over plain object branches; arrays, functions, `Date`, `MockRandom` and a hook stay whole. **/
export type DeepPartial<T> = T extends object
  ? T extends ReadonlyArray<unknown> | Date | MockRandom | MockNodeHook | ((...args: never[]) => unknown)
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

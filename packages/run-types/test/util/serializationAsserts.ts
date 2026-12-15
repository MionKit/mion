// One helper per JSON pairing, shared by the serialization and format-serialization suites.

import {expect} from 'vitest';
import type {JsonDecoderFn, JsonEncoderFn} from '@mionjs/run-types';
import type {SchemaThunk, SerializationCase, SerializationCaseRun, SerializationData} from '../suites/serialization/types.ts';
import {deepCloneForRoundTrip, isTemporalInstance, normalizeForComparison} from './equalsHelpers.ts';
import {assertSerializerIdIntegrity} from './idIntegrityAsserts.ts';

/** Resolve a schema thunk to its factory, or `undefined` when omitted /
 *  'not-supported' (the variant then no-ops, like the validation suite). **/
function resolveSchemaThunk<F>(thunk: SchemaThunk<F> | undefined): (() => F) | undefined {
  if (!thunk || thunk === 'not-supported') return undefined;
  return thunk;
}

// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function safeStructuredClone(input: unknown): {ok: true; snapshot: unknown} | {ok: false} { // scriptc-allow SC6107
  // `structuredClone` doesn't throw on a Temporal instance but produces a
  // lossy `{}` (the value lives in internal slots it can't see), which would
  // make the no-mutation snapshot compare unequal to the original. Temporal
  // values are immutable, so there's no mutation to catch — skip the snapshot,
  // same as the throw path below (cycles, symbols, …).
  if (isTemporalInstance(input)) return {ok: false};
  // structuredClone drops symbol keys, so the snapshot would differ from an untouched input.
  if (typeof input === 'object' && input !== null && Object.getOwnPropertySymbols(input).length) return {ok: false};
  // structuredClone throws on a URL, so a root URL is snapshot by its href.
  if (input instanceof URL) return {ok: true, snapshot: new URL(input.href)};
  try {
    return {ok: true, snapshot: snapshotOf(input)};
  } catch {
    return {ok: false};
  }
}

// scriptc bug 25 structured-clone-typed-collection: `structuredClone` of a typed Set or Map of objects repeats its
// first element, so collections and the plain objects holding them are copied member by member.
// oxfmt-ignore
function snapshotOf(value: unknown): unknown { // scriptc-allow SC6107
  if (value instanceof Set) return new Set([...value].map(snapshotOf));
  if (value instanceof Map) return new Map([...value].map(([k, v]): [unknown, unknown] => [snapshotOf(k), snapshotOf(v)]));
  if (Array.isArray(value)) return value.map(snapshotOf);
  if (typeof value === 'object' && value !== null && Object.getPrototypeOf(value) === Object.prototype) {
    const out: Record<string, unknown> = {};
    for (const key of Object.keys(value)) out[key] = snapshotOf((value as Record<string, unknown>)[key]);
    return out;
  }
  return structuredClone(value);
}

/** True when `run` throws. A try block, not `expect(fn).toThrow`: a function handed to an untyped param runs dynamic
 *  under scriptc. **/
function throwsOn(run: () => void): boolean {
  try {
    run();
    return false;
  } catch {
    return true;
  }
}

interface JsonRoundTripOpts {
  /** Skipped when `structuredClone` refuses the input (cycles, symbols, …). **/
  assertNoMutation: boolean;
  /** Honour `c.jsonStringifyThrows`: mutate keeps extras, so `JSON.stringify` throws on a bigint extra. **/
  jsonStringifyMayThrow: boolean;
  /** False only for mutate + mutate, the one pairing that strips extras nowhere. **/
  useStringifyTestData: boolean;
}

/** Encodes each sample and decodes it back. Each call of a data thunk builds fresh values, so the encoder gets its own
 *  copy and the reference stays untouched. **/
function jsonRoundTrip<T, D>(
  c: SerializationCase<T, D>,
  encoder: () => JsonEncoderFn<T>,
  decoder: () => JsonDecoderFn<D>,
  encLabel: string,
  decLabel: string,
  opts: JsonRoundTripOpts
): void {
  const label = `${c.title} [${encLabel} - ${decLabel}]`;

  if (c.factoryThrows) {
    expect(
      throwsOn(() => {
        encoder();
      }),
      `${label}: ${encLabel} encoder factory must throw`
    ).toBe(true);
    expect(
      throwsOn(() => {
        decoder();
      }),
      `${label}: ${decLabel} decoder factory must throw`
    ).toBe(true);
    return;
  }

  if (opts.jsonStringifyMayThrow && c.jsonStringifyThrows) {
    const encode = encoder();
    const inputs = c.getTestData().values;
    for (let i = 0; i < inputs.length; i++) {
      const input = inputs[i];
      expect(
        throwsOn(() => {
          encode(input);
        }),
        `${label}: ${encLabel} encoder (values[${i}]) must throw`
      ).toBe(true);
    }
    return;
  }

  const getTestData = opts.useStringifyTestData ? (c.getTestDataForStringify ?? c.getTestData) : c.getTestData;
  checkRoundTrips<T, D>(c, getTestData, encoder(), decoder(), label, encLabel, opts.assertNoMutation);
}

/** Compares after normalizing both sides (Map / Set order, class instances to plain data). Values of any shape: not
 *  generic, so one dynamic copy serves every case. **/
// scriptc bug 23 generic-walk-narrowed-member: a generic walker does not lower, so this one walks any value.
// oxfmt-ignore
function expectSameData(message: string, actual: unknown, expected: unknown): void { // scriptc-allow SC6101 SC6107
  const normalized = normalizeForComparison(actual, expected);
  expect(normalized.actual, message).toEqual(normalized.expected);
}

/** The mutate encoder writes wire values back into its input, so it gets a loose copy: on scriptc a typed copy
 *  refuses a string written into a bigint or Date slot. **/
// generated-code typing work, mutate forms: a typed mutate encoder needs its own wire-typed input. Passing each
// typed encoder here adapts it dynamically (scriptc bug 29 narrowed-param-adapter).
// oxfmt-ignore
function encodeLooseCopy(encode: (value: any) => string | undefined, reference: unknown): string | undefined { // scriptc-allow SC6107
  return encode(deepCloneForRoundTrip(reference));
}

function checkRoundTrips<T, D>(
  c: SerializationCase<T, D>,
  getTestData: () => SerializationData<T, D>,
  encode: JsonEncoderFn<T>,
  decode: JsonDecoderFn<D>,
  label: string,
  encLabel: string,
  assertNoMutation: boolean
): void {
  const bestEffort = c.roundTripBestEffort ?? false;
  const {values, deserializedValues} = getTestData();
  const inputs = getTestData().values;
  for (let i = 0; i < values.length; i++) {
    const reference = values[i];
    const input = inputs[i];
    const preSnapshot = assertNoMutation ? safeStructuredClone(input) : undefined;

    let serialized: string | undefined;
    try {
      serialized = encLabel === 'mutate' ? encodeLooseCopy(encode, reference) : encode(input);
    } catch (e) {
      if (bestEffort) continue;
      throw e;
    }

    if (preSnapshot?.ok) {
      expect(input, `${label}: values[${i}] — ${encLabel} encoder must not mutate input`).toEqual(preSnapshot.snapshot);
    }

    if (serialized === undefined || bestEffort) continue;

    const restored = decode(serialized);
    const message = `${label}: values[${i}] round-trip should match expected reference`;
    if (deserializedValues !== undefined) expectSameData(message, restored, deserializedValues[i]);
    else expectSameData(message, restored, reference);
  }
}

// ---------- JSON pairings (encoder × decoder) -------------------

/** The only pairing where undeclared keys survive end to end. **/
export function assertMutateMutateRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  jsonRoundTrip<T, D>(c, c.mutateEncoder, c.mutateDecoder, 'mutate', 'mutate', {
    assertNoMutation: false,
    jsonStringifyMayThrow: true,
    useStringifyTestData: false,
  });
}

/** The encoder keeps extras and the decoder drops them. **/
export function assertMutateCloneRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  jsonRoundTrip<T, D>(c, c.mutateEncoder, c.cloneDecoder, 'mutate', 'clone', {
    assertNoMutation: false,
    jsonStringifyMayThrow: true,
    useStringifyTestData: true,
  });
}

/** clone strips extras at encode, so the mutate decoder has nothing extra to keep. **/
export function assertCloneMutateRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  jsonRoundTrip<T, D>(c, c.cloneEncoder, c.mutateDecoder, 'clone', 'mutate', {
    assertNoMutation: true,
    jsonStringifyMayThrow: false,
    useStringifyTestData: true,
  });
}

/** The default pair, extras stripped at both ends. **/
export function assertCloneCloneRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  jsonRoundTrip<T, D>(c, c.cloneEncoder, c.cloneDecoder, 'clone', 'clone', {
    assertNoMutation: true,
    jsonStringifyMayThrow: false,
    useStringifyTestData: true,
  });
}

/** The only decoder that reads the positional wire; like clone it strips undeclared keys. **/
export function assertCompactRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  jsonRoundTrip<T, D>(c, c.compactEncoder, c.compactDecoder, 'compact', 'compact', {
    assertNoMutation: true,
    jsonStringifyMayThrow: false,
    useStringifyTestData: true,
  });
}

// ---------- value-first SCHEMA round-trips -------------------------
// One round-trip proves the value-first overload resolves a working factory; every strategy is covered type-first.

/** No-op when either schema thunk is omitted or 'not-supported'. **/
export function assertSchemaJsonRoundTrip<T, D>(c: SerializationCase<T, D>): void {
  const encThunk = resolveSchemaThunk(c.schemaEncoder);
  const decThunk = resolveSchemaThunk(c.schemaDecoder);
  if (!encThunk || !decThunk) return;
  const label = `${c.title} [schema/json]`;

  if (c.factoryThrows) {
    expect(
      throwsOn(() => {
        encThunk();
      }),
      `${label}: schemaEncoder factory must throw`
    ).toBe(true);
    expect(
      throwsOn(() => {
        decThunk();
      }),
      `${label}: schemaDecoder factory must throw`
    ).toBe(true);
    return;
  }

  // clone strips extras at encode (shape-derived), so the decoded shape matches
  // the cleaned stringify test data (same resolution as the clone pairings).
  checkRoundTrips<T, D>(c, c.getTestDataForStringify ?? c.getTestData, encThunk(), decThunk(), label, 'schema', false);
}

/** Binds the asserts while `T` is known, so the table loop needs no erased case type. **/
export function defineSerializationCase<T, D = T>(c: SerializationCase<T, D>): SerializationCaseRun {
  return {
    title: c.title,
    scriptc: c.scriptc,
    source: c,
    mutateMutate: () => {
      assertMutateMutateRoundTrip<T, D>(c);
    },
    mutateClone: () => {
      assertMutateCloneRoundTrip<T, D>(c);
    },
    cloneMutate: () => {
      assertCloneMutateRoundTrip<T, D>(c);
    },
    cloneClone: () => {
      assertCloneCloneRoundTrip<T, D>(c);
    },
    compact: () => {
      assertCompactRoundTrip<T, D>(c);
    },
    schemaJson: () => {
      assertSchemaJsonRoundTrip<T, D>(c);
    },
    idIntegrity: () => {
      assertSerializerIdIntegrity<T, D>(c);
    },
  };
}

/** `defineSerializationCase` for a case whose typed form hits a scriptc bug, named at the call site: the case runs
 *  loose, so the scriptc build still compiles and runs it. **/
// oxfmt-ignore
export function defineLooseSerializationCase(c: SerializationCase<any>): SerializationCaseRun { // scriptc-allow SC6107
  return defineSerializationCase<any>(c);
}

/** `defineSerializationCase` for a case whose factories all throw, so its decoded type is `never`. scriptc
 *  never-forwarded-by-generic: a generic cannot forward a `never`-typed case to another generic, so nothing here is
 *  generic. **/
export function defineThrowingSerializationCase(c: SerializationCase<never>): SerializationCaseRun {
  const pair = (enc: string, dec: string, encoder: () => void, decoder: () => void): (() => void) => {
    return () => {
      const label = `${c.title} [${enc} - ${dec}]`;
      expect(c.factoryThrows, `${label}: a case decoding to never must set factoryThrows`).toBe(true);
      expect(throwsOn(encoder), `${label}: ${enc} encoder factory must throw`).toBe(true);
      expect(throwsOn(decoder), `${label}: ${dec} decoder factory must throw`).toBe(true);
    };
  };
  const schemaEncoder = c.schemaEncoder;
  const schemaDecoder = c.schemaDecoder;
  return {
    title: c.title,
    scriptc: c.scriptc,
    source: c,
    mutateMutate: pair(
      'mutate',
      'mutate',
      () => {
        c.mutateEncoder();
      },
      () => {
        c.mutateDecoder();
      }
    ),
    mutateClone: pair(
      'mutate',
      'clone',
      () => {
        c.mutateEncoder();
      },
      () => {
        c.cloneDecoder();
      }
    ),
    cloneMutate: pair(
      'clone',
      'mutate',
      () => {
        c.cloneEncoder();
      },
      () => {
        c.mutateDecoder();
      }
    ),
    cloneClone: pair(
      'clone',
      'clone',
      () => {
        c.cloneEncoder();
      },
      () => {
        c.cloneDecoder();
      }
    ),
    compact: pair(
      'compact',
      'compact',
      () => {
        c.compactEncoder();
      },
      () => {
        c.compactDecoder();
      }
    ),
    schemaJson:
      schemaEncoder === 'not-supported' || schemaDecoder === 'not-supported'
        ? () => {}
        : pair(
            'schema',
            'schema',
            () => {
              schemaEncoder();
            },
            () => {
              schemaDecoder();
            }
          ),
    // Every factory throws, so there is no encoder output to compare.
    idIntegrity: () => {},
  };
}

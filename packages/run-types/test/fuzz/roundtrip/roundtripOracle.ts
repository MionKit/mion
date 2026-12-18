// The all-strategy round-trip oracle: one conforming data-only value per random type, run through every lane.
//   RT-VALIDATE   validate(value) and validate(roundtrip) are both true.
//   RT-AGREE      each lane's decoded value re-encodes through CLONE, MUTATE and COMPACT to that encoder's wire of the
//                 original; a wire compare, as JSON normalisation (dropped undefined, -0 → 0) is not deep-equal.
//   RT-STABLE     encode(decode(encode v)) == encode(v) on the lane's own wire.
//   RT-FAILAGREE  a type one lane refuses, every lane refuses.
//   RT-NATIVE     native JSON.parse reads the keyed encoders' output back to the same JSON-safe value.
//   RT-THROW      no lane throws an uncontrolled error on a valid value.
//   RT-TUPLE      a tuple root's wire: with fixedTuples its fixed length (one slot per item, the rest one array);
//                 without, the short tuple, never longer than the value and exactly as long once rest items follow.
// compact collapses some present `null` optionals to absent (skipped via compactNullRisk), every lane does so for an
// optional tuple item (skipped via tupleNullRisk); mutate works in place, so every lane encodes a fresh clone;
// RT-NATIVE runs only on JSON-safe values (jsonRoundTripSafe).

import {normalizeForComparison, deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';
import {tupleChildren, type Decl, type GeneratedType, type PropShape, type TypeShape} from '../core/typeGen.ts';
import {ALL_LANES, type CompiledCodecs, type LaneId, type WiredCodec} from './roundtripHarness.ts';
import {controlledCode} from '../type/diagOracle.ts';

export type RoundtripOracleId = 'RT-VALIDATE' | 'RT-AGREE' | 'RT-STABLE' | 'RT-FAILAGREE' | 'RT-NATIVE' | 'RT-TUPLE' | 'RT-THROW';

export interface RoundtripViolation {
  oracle: RoundtripOracleId;
  lane: LaneId | 'all';
  target: string;
  seed: number;
  message: string;
  value: string;
}

const MAX_SNAPSHOT = 500;

/** bigint/symbol-safe short render for the report. **/
export function snapshot(value: unknown): string {
  let text: string;
  try {
    text = JSON.stringify(value, (_k, v) => (typeof v === 'bigint' ? `${v}n` : typeof v === 'symbol' ? v.toString() : v));
  } catch {
    text = String(value);
  }
  if (text === undefined) text = String(value);
  return text.length > MAX_SNAPSHOT ? text.slice(0, MAX_SNAPSHOT) + '…' : text;
}

interface Ctx {
  target: string;
  seed: number;
}

function record(
  out: RoundtripViolation[],
  oracle: RoundtripOracleId,
  lane: LaneId | 'all',
  ctx: Ctx,
  message: string,
  value: unknown
): void {
  out.push({oracle, lane, target: ctx.target, seed: ctx.seed, message, value: snapshot(value)});
}

// RT-AGREE: clone misses its own loss, mutate writes natives via toJSON, compact rebuilds objects from positions.
const REFERENCE_LANES: readonly LaneId[] = ['clone', 'mutate', 'compact'];

/** Check one (type, value) across every wired lane. `value` must be a value the
 *  shape generator produced for `compiled.gen` (data-only, conforming). **/
export function checkRoundtrip(compiled: CompiledCodecs, value: unknown, seed: number, out: RoundtripViolation[]): void {
  const ctx: Ctx = {target: compiled.title, seed};
  const validate = compiled.validate;
  if (!validate) return; // gated upstream; nothing to police without a validator

  // RT-VALIDATE (input): the generated value must validate.
  const inputValid = runValidate(validate, value);
  if (inputValid.threw) record(out, 'RT-THROW', 'all', ctx, `validate threw on the generated value: ${inputValid.threw}`, value);
  else if (!inputValid.ok) record(out, 'RT-VALIDATE', 'all', ctx, 'validate rejected the generated value', value);

  // No lane tells a present `null` from absent on an optional tuple item with no free marker; compact, on a prop too.
  if (tupleNullRisk(compiled.gen, compiled.fixedTuples)) return;
  const compactExcluded = compactNullRisk(compiled.gen);
  const lanes = ALL_LANES.filter((id) => compiled.codecs[id] && !(id === 'compact' && compactExcluded));

  // Encode each lane once, classifying serialize / controlled-refuse / threw.
  interface LaneRun {
    id: LaneId;
    codec: WiredCodec;
    wire?: string;
    refused: boolean;
    undefinedRoot: boolean;
  }
  const runs: LaneRun[] = [];
  for (const id of lanes) {
    const codec = compiled.codecs[id]!;
    try {
      const wire = codec.encode(deepCloneForRoundTrip(value));
      const undefinedRoot = wire === undefined;
      runs.push({id, codec, wire, refused: false, undefinedRoot});
    } catch (err) {
      const message = errMsg(err);
      if (controlledCode(message) !== undefined) {
        runs.push({id, codec, refused: true, undefinedRoot: false});
      } else {
        record(out, 'RT-THROW', id, ctx, `${id} encode threw an uncontrolled error: ${message}`, value);
      }
    }
  }

  // RT-FAILAGREE: every attempted lane must agree on serialize-vs-refuse.
  const attempted = runs.length;
  const refusedCount = runs.filter((r) => r.refused).length;
  if (attempted > 0 && refusedCount > 0 && refusedCount < attempted) {
    const serializers = runs.filter((r) => !r.refused).map((r) => r.id);
    const refusers = runs.filter((r) => r.refused).map((r) => r.id);
    record(out, 'RT-FAILAGREE', 'all', ctx, `lanes disagree: [${serializers}] serialized but [${refusers}] alwaysThrew`, value);
  }
  if (refusedCount === attempted) return; // all lanes refuse — nothing to round-trip

  // RT-AGREE's reference wires: each reference lane's own encoding of the original value.
  const references = runs.flatMap((run) =>
    REFERENCE_LANES.includes(run.id) && !run.refused && !run.undefinedRoot && run.wire !== undefined
      ? [{id: run.id, codec: run.codec, wire: run.wire}]
      : []
  );

  // Native ground truth for RT-NATIVE (JSON-safe values only).
  const nativeSafe = jsonRoundTripSafe(value);
  let nativeRT: unknown;
  if (nativeSafe) {
    try {
      nativeRT = JSON.parse(JSON.stringify(deepCloneForRoundTrip(value)));
    } catch {
      // unreachable for a JSON-safe value, but never let it abort the run
    }
  }

  for (const run of runs) {
    const {id, codec, wire} = run;
    if (run.refused || wire === undefined) continue;

    let decoded: unknown;
    try {
      decoded = codec.decode(wire);
    } catch (err) {
      record(out, 'RT-THROW', id, ctx, `${id} decode threw on a valid wire: ${errMsg(err)}`, value);
      continue;
    }

    const tupleMessage = tupleWireMismatch(compiled, value, wire);
    if (tupleMessage) record(out, 'RT-TUPLE', id, ctx, `${id} ${tupleMessage}`, value);

    // RT-VALIDATE (output): the round-tripped value must validate.
    const outValid = runValidate(validate, decoded);
    if (outValid.threw) record(out, 'RT-THROW', id, ctx, `validate threw on the ${id} round-trip: ${outValid.threw}`, decoded);
    else if (!outValid.ok) record(out, 'RT-VALIDATE', id, ctx, `validate rejected the ${id} round-trip`, decoded);

    // Identity = wire agreement + stability, not deep-equal: JSON drops undefined and turns -0 into 0 on every lane.
    // Wire-based like O5/O12 in fuzz/value/fuzzOracle.ts; RT-NATIVE checks value identity on the JSON-safe subset.

    // RT-AGREE: each reference wire encodes the ORIGINAL value, so a lane that drops or reshapes data shows too.
    for (const ref of references) {
      try {
        const viaRef = ref.codec.encode(deepCloneForRoundTrip(decoded));
        // Compare parsed wires, not strings: object key order legitimately differs between lanes.
        if (viaRef === undefined || !cloneWiresAgree(viaRef, ref.wire)) {
          record(
            out,
            'RT-AGREE',
            id,
            ctx,
            `${id} disagrees with ${ref.id} on the decoded value:\n  ${ref.id} =${cut(ref.wire)}\n  ${id} =${cut(String(viaRef))}`,
            decoded
          );
        }
      } catch (err) {
        record(out, 'RT-THROW', id, ctx, `${ref.id} re-encode of the ${id} round-trip threw: ${errMsg(err)}`, decoded);
      }
    }

    // RT-NATIVE compares the decoded value, never the wire: our wire is a shape-coupled envelope, not plain JSON.
    if (nativeSafe && !deepEqualNormalized(decoded, nativeRT)) {
      record(out, 'RT-NATIVE', id, ctx, `${id} decoded value disagrees with the native JSON projection`, decoded);
    }

    // RT-STABLE: the lane's own wire is stable under re-encode of its decode.
    try {
      const wire2 = codec.encode(deepCloneForRoundTrip(decoded));
      if (wire2 !== wire) {
        record(out, 'RT-STABLE', id, ctx, `${id} round-trip wire is not stable`, decoded);
      }
    } catch (err) {
      record(out, 'RT-THROW', id, ctx, `${id} re-encode threw on a valid round-trip: ${errMsg(err)}`, decoded);
    }
  }
}

interface ValidateResult {
  ok: boolean;
  threw?: string;
}
function runValidate(validate: (v: unknown) => boolean, value: unknown): ValidateResult {
  try {
    return {ok: validate(value) === true};
  } catch (err) {
    return {ok: false, threw: errMsg(err)};
  }
}

// =============================================================================
// Structural deep-equality over the normalised comparison forms.
// =============================================================================
//
// normalizeForComparison reduces class instances / Map / Set / Temporal /
// symbols to plain comparable shapes and pads arrays; deepEq then compares with
// `===` at the leaves. `===` treats -0 and 0 as equal (JSON collapses -0 to 0),
// which a Object.is-based isDeepStrictEqual would wrongly flag. NaN is never
// generated by the value layer, so the `NaN !== NaN` gap is moot.

function deepEqualNormalized(a: unknown, b: unknown): boolean {
  const {actual, expected} = normalizeForComparison(a, b);
  return deepEq(actual, expected);
}

// Two CLONE wires agree when they parse to structurally-equal JSON. Both are
// always valid JSON (the clone strategy routes through JSON.stringify); parsing
// + deepEq makes the comparison object-key-order insensitive while staying
// array-order sensitive, so a benign field-ordering difference between lanes
// isn't reported as a data disagreement.
function cloneWiresAgree(a: string, b: string): boolean {
  if (a === b) return true;
  try {
    return deepEq(JSON.parse(a), JSON.parse(b));
  } catch {
    return false;
  }
}

// A missing array item equals `undefined`: a decoded tuple holds its absent optional items as `undefined` slots.
// JSON never parses to `undefined`, so two wires still need the same length.
function deepEq(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false;
  const aArr = Array.isArray(a);
  const bArr = Array.isArray(b);
  if (aArr !== bArr) return false;
  if (aArr) {
    const x = a as unknown[];
    const y = b as unknown[];
    for (let i = 0; i < Math.max(x.length, y.length); i++) if (!deepEq(x[i], y[i])) return false;
    return true;
  }
  const ao = a as Record<string, unknown>;
  const bo = b as Record<string, unknown>;
  const ak = Object.keys(ao);
  const bk = Object.keys(bo);
  if (ak.length !== bk.length) return false;
  for (const key of ak) {
    if (!Object.prototype.hasOwnProperty.call(bo, key)) return false;
    if (!deepEq(ao[key], bo[key])) return false;
  }
  return true;
}

// =============================================================================
// jsonRoundTripSafe — true when native JSON.stringify/parse round-trips the
// value without loss, so RT-NATIVE can use it as ground truth.
// =============================================================================

export function jsonRoundTripSafe(value: unknown): boolean {
  return safe(value, new Set());
}

function safe(value: unknown, seen: Set<object>): boolean {
  if (value === null) return true;
  const t = typeof value;
  if (t === 'number') return Number.isFinite(value as number); // Infinity / NaN → null on the wire
  if (t === 'string' || t === 'boolean') return true;
  if (t === 'bigint' || t === 'symbol' || t === 'function' || t === 'undefined') return false;
  if (t !== 'object') return false;
  if (value instanceof Date || value instanceof URL || value instanceof RegExp || value instanceof Map || value instanceof Set) {
    return false;
  }
  if (seen.has(value as object)) return false; // a cycle would throw in JSON.stringify
  seen.add(value as object);
  if (Array.isArray(value)) return value.every((v) => safe(v, seen));
  const proto = Object.getPrototypeOf(value);
  if (proto !== Object.prototype && proto !== null) return false; // class instance / exotic
  for (const key of Reflect.ownKeys(value as object)) {
    if (typeof key === 'symbol') return false; // symbol-keyed prop
    if (!safe((value as Record<string, unknown>)[key], seen)) return false;
  }
  return true;
}

// =============================================================================
// compactNullRisk is a STATIC over-approximation: over-excluding a type only costs it the compact lane.
// A slot whose wire value can be a number, `null` and a boolean has no free placeholder: a present `null` reads absent.
// =============================================================================

const WIRE_NUMBER = 1;
const WIRE_NULL = 2;
const WIRE_BOOLEAN = 4;
const WIRE_ALL = WIRE_NUMBER | WIRE_NULL | WIRE_BOOLEAN;

export function compactNullRisk(gen: GeneratedType): boolean {
  return walkRisk(gen.root, declsOf(gen), new Set(), {tuplesOnly: false, fixedTuples: true});
}

/** True when some optional tuple item loses a present null, in every strategy: without fixedTuples, any null item. **/
export function tupleNullRisk(gen: GeneratedType, fixedTuples: boolean): boolean {
  return walkRisk(gen.root, declsOf(gen), new Set(), {tuplesOnly: true, fixedTuples});
}

interface RiskMode {
  /** tuple items only, or also props (compact) **/
  tuplesOnly: boolean;
  /** an optional tuple item's absent marker: `null` when off, else a value its wire can not hold where one is free **/
  fixedTuples: boolean;
}

function declsOf(gen: GeneratedType): Map<string, Decl> {
  const decls = new Map<string, Decl>();
  for (const decl of gen.decls) decls.set(decl.name, decl);
  return decls;
}

/** RT-TUPLE: why a tuple root's wire has the wrong number of slots for its mode, or null. **/
function tupleWireMismatch(compiled: CompiledCodecs, value: unknown, wire: string): string | null {
  const tuple = rootTuple(compiled.gen);
  if (!tuple || !Array.isArray(value)) return null;
  const wireLength = (JSON.parse(wire) as unknown[]).length;
  if (compiled.fixedTuples) {
    const fixedLength = tupleChildren(tuple).length;
    return wireLength === fixedLength ? null : `wrote ${wireLength} tuple slots, the fixed length is ${fixedLength}`;
  }
  // rest items follow only a full fixed part (shapeValue), each in its own slot
  const hasRestItems = value.length > tuple.elems.length;
  if (hasRestItems ? wireLength === value.length : wireLength <= value.length) return null;
  return `wrote ${wireLength} tuple slots for a ${value.length} item value, not the short tuple`;
}

function rootTuple(gen: GeneratedType): (TypeShape & {kind: 'tuple'}) | undefined {
  let shape = gen.root;
  const decls = declsOf(gen);
  for (let decl = shape.kind === 'ref' ? decls.get(shape.name) : undefined; decl?.kind === 'type'; ) {
    shape = decl.shape;
    decl = shape.kind === 'ref' ? decls.get(shape.name) : undefined;
  }
  return shape.kind === 'tuple' ? shape : undefined;
}

// True when some optional reachable from `shape` loses a present null.
function walkRisk(shape: TypeShape, decls: Map<string, Decl>, seen: Set<string>, mode: RiskMode): boolean {
  const {tuplesOnly, fixedTuples} = mode;
  const walk = (child: TypeShape, nextSeen = seen) => walkRisk(child, decls, nextSeen, mode);
  switch (shape.kind) {
    case 'array':
    case 'set':
      return walk(shape.elem);
    case 'record':
      return walk(shape.value);
    case 'map':
      return walk(shape.key) || walk(shape.value);
    case 'tuple': {
      const optionalFrom = shape.optionalFrom ?? shape.elems.length;
      const slotRisk = shape.elems.some(
        (s, i) =>
          i >= optionalFrom && shapeCanBeNull(s, decls, seen) && (!fixedTuples || wireClasses(s, decls, seen) === WIRE_ALL)
      );
      return slotRisk || tupleChildren(shape).some((s) => walk(s));
    }
    case 'union':
      if (!tuplesOnly && mergedSlotsRisk(shape.members, decls, seen)) return true;
      return shape.members.some((member) => walk(member));
    case 'intersection':
      return shape.members.some((s) => walk(s));
    case 'object':
      if (shape.index && walk(shape.index)) return true;
      return propsRisk(shape.props, decls, seen, mode);
    case 'ref': {
      if (seen.has(shape.name)) return false;
      const decl = decls.get(shape.name);
      if (!decl) return false;
      const next = new Set(seen).add(shape.name);
      switch (decl.kind) {
        case 'type':
          return walk(decl.shape, next);
        case 'interface':
        case 'class':
          return propsRisk(decl.props, decls, next, mode);
        case 'enum':
          return false;
        default: {
          decl satisfies never;
          return false;
        }
      }
    }
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'null':
    case 'undefined':
    case 'date':
    case 'url':
    case 'regexp':
    case 'literal':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
    case 'symbol':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
    case 'format':
      return false;
    default: {
      shape satisfies never;
      return false;
    }
  }
}

function propsRisk(props: PropShape[], decls: Map<string, Decl>, seen: Set<string>, mode: RiskMode): boolean {
  for (const prop of props) {
    if (
      !mode.tuplesOnly &&
      prop.optional &&
      shapeCanBeNull(prop.shape, decls, seen) &&
      wireClasses(prop.shape, decls, seen) === WIRE_ALL
    )
      return true;
    if (walkRisk(prop.shape, decls, seen, mode)) return true; // nested optionals
  }
  return false;
}

// A union's object members merge into one slot per prop name: the slot's wire value is any member's.
function mergedSlotsRisk(members: TypeShape[], decls: Map<string, Decl>, seen: Set<string>): boolean {
  const props = members.flatMap((member) => objectProps(member, decls, seen));
  const classesByName = new Map<string, number>();
  for (const prop of props) {
    classesByName.set(prop.name, (classesByName.get(prop.name) ?? 0) | wireClasses(prop.shape, decls, seen));
  }
  return props.some(
    (prop) => prop.optional && shapeCanBeNull(prop.shape, decls, seen) && classesByName.get(prop.name) === WIRE_ALL
  );
}

// TS flattens a nested union and the resolver an intersection, so their object members share the slots too.
function objectProps(shape: TypeShape, decls: Map<string, Decl>, seen: Set<string>): PropShape[] {
  switch (shape.kind) {
    case 'object':
      return shape.props;
    case 'union':
    case 'intersection':
      return shape.members.flatMap((member) => objectProps(member, decls, seen));
    case 'ref': {
      const decl = seen.has(shape.name) ? undefined : decls.get(shape.name);
      if (!decl) return [];
      switch (decl.kind) {
        case 'interface':
        case 'class':
          return decl.props;
        case 'type':
          return objectProps(decl.shape, decls, new Set(seen).add(shape.name));
        case 'enum':
          return [];
        default: {
          decl satisfies never;
          return [];
        }
      }
    }
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'null':
    case 'undefined':
    case 'date':
    case 'url':
    case 'regexp':
    case 'literal':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
    case 'symbol':
    case 'array':
    case 'tuple':
    case 'record':
    case 'map':
    case 'set':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
    case 'format':
      return [];
    default: {
      shape satisfies never;
      return [];
    }
  }
}

// Which of number / null / boolean a compact slot's wire value can be; unsure answers all three.
function wireClasses(shape: TypeShape, decls: Map<string, Decl>, seen: Set<string>): number {
  switch (shape.kind) {
    case 'number':
    case 'format': // a numeric format is a number, every other a string
      return WIRE_NUMBER;
    case 'boolean':
      return WIRE_BOOLEAN;
    case 'null':
    case 'undefined':
    case 'void':
      return WIRE_NULL;
    case 'literal':
      return typeof shape.value === 'number' ? WIRE_NUMBER : typeof shape.value === 'boolean' ? WIRE_BOOLEAN : 0;
    case 'any':
    case 'unknown':
    case 'intersection':
      return WIRE_ALL;
    case 'object':
      return dataless(shape.props) && !shape.index ? WIRE_ALL : 0; // `{}` admits any non-nullish value
    case 'union':
      return shape.members.reduce((classes, member) => classes | wireClasses(member, decls, seen), 0);
    case 'ref': {
      if (seen.has(shape.name)) return 0;
      const decl = decls.get(shape.name);
      if (!decl) return WIRE_ALL;
      switch (decl.kind) {
        case 'type':
          return wireClasses(decl.shape, decls, new Set(seen).add(shape.name));
        case 'class':
          return WIRE_ALL; // a registered class serializer may write anything
        case 'enum':
          return WIRE_NUMBER;
        case 'interface':
          return dataless(decl.props) ? WIRE_ALL : 0; // a positional array
        default: {
          decl satisfies never;
          return 0;
        }
      }
    }
    case 'string':
    case 'bigint':
    case 'date':
    case 'url':
    case 'regexp':
    case 'never':
    case 'symbol':
    case 'array':
    case 'tuple':
    case 'record':
    case 'map':
    case 'set':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
      return 0;
    default: {
      shape satisfies never;
      return 0;
    }
  }
}

// A shape with no data prop (none, or methods only) reads as `{}`.
function dataless(props: PropShape[]): boolean {
  return props.every((prop) => prop.method || prop.shape.kind === 'function');
}

// True when a value of `shape` can be exactly `null`.
function shapeCanBeNull(shape: TypeShape, decls: Map<string, Decl>, seen: Set<string>): boolean {
  switch (shape.kind) {
    case 'null':
    case 'any':
    case 'unknown':
      return true;
    case 'union':
      return shape.members.some((s) => shapeCanBeNull(s, decls, seen));
    case 'ref': {
      if (seen.has(shape.name)) return false;
      const decl = decls.get(shape.name);
      if (!decl) return false;
      switch (decl.kind) {
        case 'type':
          return shapeCanBeNull(decl.shape, decls, new Set(seen).add(shape.name));
        // objects or scalar enum members, not bare null
        case 'interface':
        case 'class':
        case 'enum':
          return false;
        default: {
          decl satisfies never;
          return false;
        }
      }
    }
    // a `literal` is never bare null: that is its own `null` kind
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'undefined':
    case 'date':
    case 'url':
    case 'regexp':
    case 'literal':
    case 'never':
    case 'void':
    case 'symbol':
    case 'array':
    case 'tuple':
    case 'object':
    case 'record':
    case 'intersection':
    case 'map':
    case 'set':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
    case 'format':
      return false;
    default: {
      shape satisfies never;
      return false;
    }
  }
}

function errMsg(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

function cut(text: string): string {
  return text.length > 200 ? text.slice(0, 200) + '…' : text;
}

// A mock holds only data. This puts real non-data back where the type declares it, so the encoders, validators and
// clones meet the values they drop or refuse.

import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {isRestMember, isUserClass} from '../core/runTypeNodes.ts';
import {armOf, deref, holdsNoDataVisitor, keptMembers, type Resolve} from '../type/dataOnlyOracle.ts';

/** Past this level a built value leaves its optional members out. **/
const BUILD_DEPTH = 3;
/** A required member can hold its own type, which no value fits. **/
const BUILD_LIMIT = 12;
const PLANTED_TIME = '2020-01-02T03:04:05+00:00[UTC]';

export const resolveById: Resolve = (node) => getRTUtils().getRunType(node.id as string) as RunType | undefined;

/** The type is no data as a whole, so it has no mock. A written `never` has no value to plant either. **/
export const isNonDataType = (type: RunType | undefined): boolean =>
  deref(type, resolveById)?.kind !== RunTypeKind.never && holdsNoDataVisitor(type, resolveById);

/** Some type inside is no data: a mock of a type with such a member drops it, and draws nothing. **/
export function reachesNonData(type: RunType | undefined, seen = new Set<RunType>()): boolean {
  const node = deref(type, resolveById);
  if (!node || seen.has(node)) return false;
  seen.add(node);
  if (isNonDataType(node)) return true;
  const inside = [node.child, node.index, ...(node.children ?? []), ...(node.arguments ?? [])];
  return inside.some((part) => part !== undefined && reachesNonData(part, seen));
}

/** Some value inside is no data, a symbol key included. **/
export function holdsNonData(value: unknown, seen = new Set<unknown>()): boolean {
  if (typeof value === 'function' || typeof value === 'symbol') return true;
  if (typeof value !== 'object' || value === null || seen.has(value)) return false;
  seen.add(value);
  if (value instanceof RegExp || value instanceof Promise || ArrayBuffer.isView(value)) return true;
  if (value instanceof ArrayBuffer || value instanceof SharedArrayBuffer) return true;
  if (Object.getOwnPropertySymbols(value).length > 0) return true;
  const parts = value instanceof Map ? [...value].flat() : value instanceof Set ? [...value] : Object.values(value);
  return parts.some((part) => holdsNonData(part, seen));
}

/** Fills a fresh mock in place. A type that holds no data gives a value every encoder must refuse, without a mock. **/
export function plantNonData(type: RunType, mock: () => unknown, optionalProbability = 0.5): unknown {
  return isNonDataType(type) ? build(type, 0) : fill(type, mock(), optionalProbability);
}

function fill(raw: RunType | undefined, value: unknown, optionalProbability: number): unknown {
  const node = deref(raw, resolveById);
  return node ? fillVisitor(node, value, optionalProbability) : value;
}

/** A value that does not fit the node, as a union arm can give, comes back as it is. **/
export function fillVisitor(node: RunType, value: unknown, optionalProbability: number): unknown {
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.union:
      return fillUnion(node, value, optionalProbability);
    case RunTypeKind.array:
      if (!Array.isArray(value)) return value;
      for (let i = 0; i < value.length; i++) value[i] = fill(node.child, value[i], optionalProbability);
      return value;
    case RunTypeKind.tuple: {
      if (!Array.isArray(value)) return value;
      const slots = (node.children ?? []).map((slot) => deref(slot, resolveById)!);
      for (let i = 0; i < value.length; i++) value[i] = fill(slotAt(slots, i, value.length), value[i], optionalProbability);
      return value;
    }
    case RunTypeKind.class:
      if (value instanceof Set) {
        const items = [...value];
        value.clear();
        for (const item of items) value.add(fill(argument(node, 0), item, optionalProbability));
      } else if (value instanceof Map) {
        const entries = [...value];
        value.clear();
        for (const [key, item] of entries)
          value.set(fill(argument(node, 0), key, optionalProbability), fill(argument(node, 1), item, optionalProbability));
      } else if (isUserClass(node) && isRecord(value)) fillObject(node, value, optionalProbability);
      return value;
    case RunTypeKind.objectLiteral:
      if (isRecord(value)) fillObject(node, value, optionalProbability);
      return value;
    case RunTypeKind.never:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
    case RunTypeKind.void:
    case RunTypeKind.object:
    case RunTypeKind.string:
    case RunTypeKind.number:
    case RunTypeKind.boolean:
    case RunTypeKind.symbol:
    case RunTypeKind.bigint:
    case RunTypeKind.null:
    case RunTypeKind.undefined:
    case RunTypeKind.regexp:
    case RunTypeKind.literal:
    case RunTypeKind.templateLiteral:
    case RunTypeKind.property:
    case RunTypeKind.propertySignature:
    case RunTypeKind.method:
    case RunTypeKind.methodSignature:
    case RunTypeKind.function:
    case RunTypeKind.callSignature:
    case RunTypeKind.parameter:
    case RunTypeKind.promise:
    case RunTypeKind.typeParameter:
    case RunTypeKind.enum:
    case RunTypeKind.enumMember:
    case RunTypeKind.intersection:
    case RunTypeKind.tupleMember:
    case RunTypeKind.rest:
    case RunTypeKind.indexSignature:
    case RunTypeKind.infer:
    case RunTypeKind.ref:
      return value;
    default: {
      kind satisfies never;
      return value;
    }
  }
}

function isRecord(value: unknown): value is Record<PropertyKey, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function argument(node: RunType, position: number): RunType | undefined {
  return deref(node.arguments?.[position], resolveById)?.child;
}

function unionArms(union: RunType): RunType[] {
  return (union.children ?? []).flatMap((arm) => deref(arm, resolveById) ?? []);
}

/** An arm that holds non-data further down (`{s: symbol}`, `symbol[]`) is a real value of T that no encoder takes. **/
function fillUnion(union: RunType, value: unknown, optionalProbability: number): unknown {
  const arms = unionArms(union).filter((arm) => !arm.notSupported);
  const dropped = arms.filter((arm) => isNonDataType(arm));
  const picked = dropped.length > 0 ? Math.floor(Math.random() * arms.length) : arms.length;
  if (picked < dropped.length) return build(dropped[picked], 0);
  if (value === null || typeof value !== 'object') return value;
  const arm = armOf(value, union, resolveById);
  return arm ? fill(arm, value, optionalProbability) : value;
}

function fillObject(node: RunType, record: Record<PropertyKey, unknown>, optionalProbability: number): void {
  const {named, indexes, methods} = keptMembers(node, resolveById, false);
  // Before the members are planted, whose keys are declared.
  const undeclared = Object.keys(record).filter((key) => !named.has(key) && !methods.has(key));
  for (const name of methods) record[name] = () => undefined;
  for (const [name, member] of named) {
    if (isNonDataType(member.child)) {
      if (!member.optional || Math.random() < optionalProbability) record[name] = build(member.child, 0);
    } else if (Object.hasOwn(record, name)) record[name] = fill(member.child, record[name], optionalProbability);
  }
  for (const index of indexes) {
    const isText = deref(index.index, resolveById)?.kind !== RunTypeKind.number;
    if (!isNonDataType(index.child)) {
      for (const key of undeclared) if (indexes.length === 1) record[key] = fill(index.child, record[key], optionalProbability);
      // Another signature could take the key, and refuse the value.
    } else if (indexes.length === 1 && Math.random() < optionalProbability)
      record[isText ? 'planted' : 0] = build(index.child, 0);
  }
  const symbolSignature = symbolIndex(node);
  if (symbolSignature && Math.random() < optionalProbability) record[Symbol.for('planted')] = build(symbolSignature.child, 0);
}

function symbolIndex(node: RunType): RunType | undefined {
  return (node.children ?? [])
    .flatMap((member) => deref(member, resolveById) ?? [])
    .find(
      (member) => member.kind === RunTypeKind.indexSignature && deref(member.index, resolveById)?.kind === RunTypeKind.symbol
    );
}

function build(raw: RunType | undefined, depth: number): unknown {
  const node = deref(raw, resolveById);
  return node && depth < BUILD_LIMIT ? buildVisitor(node, depth + 1) : undefined;
}

export function buildVisitor(node: RunType, depth: number): unknown {
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.function:
    case RunTypeKind.method:
    case RunTypeKind.methodSignature:
    case RunTypeKind.callSignature:
      return () => undefined;
    case RunTypeKind.symbol:
      return Symbol('planted');
    case RunTypeKind.regexp:
      return /planted/g;
    case RunTypeKind.promise:
      // Settled well: nobody waits for it.
      return Promise.resolve(build(node.child, depth));
    case RunTypeKind.union: {
      const arms = unionArms(node);
      return build(arms.find((arm) => !arm.notSupported) ?? arms[0], depth);
    }
    case RunTypeKind.array:
      return Array.from({length: 1 + Math.floor(Math.random() * 3)}, () => build(node.child, depth));
    case RunTypeKind.tuple:
      return (node.children ?? [])
        .map((slot) => deref(slot, resolveById)!)
        .filter((slot) => !slot.optional || depth <= BUILD_DEPTH)
        .map((slot) => build(slot.child, depth));
    case RunTypeKind.objectLiteral:
      return buildObject(node, depth);
    case RunTypeKind.class:
      return buildClass(node, depth);
    case RunTypeKind.literal:
      return typeof node.literal === 'object' && node.literal !== null ? Symbol('planted') : node.literal;
    case RunTypeKind.enum:
      return (node.values as unknown[] | undefined)?.[0];
    case RunTypeKind.string:
    case RunTypeKind.templateLiteral:
      return 'planted';
    case RunTypeKind.number:
      return 1;
    case RunTypeKind.boolean:
      return true;
    case RunTypeKind.bigint:
      return 1n;
    case RunTypeKind.null:
      return null;
    case RunTypeKind.object:
      return {};
    case RunTypeKind.property:
    case RunTypeKind.propertySignature:
    case RunTypeKind.tupleMember:
    case RunTypeKind.parameter:
      return build(node.child, depth);
    case RunTypeKind.never:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
    case RunTypeKind.void:
    case RunTypeKind.undefined:
    case RunTypeKind.typeParameter:
    case RunTypeKind.intersection:
    case RunTypeKind.enumMember:
    case RunTypeKind.rest:
    case RunTypeKind.indexSignature:
    case RunTypeKind.infer:
    case RunTypeKind.ref:
      return undefined;
    default: {
      kind satisfies never;
      return undefined;
    }
  }
}

function buildObject(node: RunType, depth: number): unknown {
  const record: Record<PropertyKey, unknown> = {};
  const {named, indexes, methods} = keptMembers(node, resolveById, false);
  for (const name of methods) record[name] = () => undefined;
  for (const [name, member] of named) {
    if (!member.optional || depth <= BUILD_DEPTH) record[name] = build(member.child, depth);
  }
  if (depth > BUILD_DEPTH) return record;
  if (indexes.length > 0) record.planted = build(indexes[0].child, depth);
  const symbolSignature = symbolIndex(node);
  if (symbolSignature) record[Symbol.for('planted')] = build(symbolSignature.child, depth);
  return record;
}

function buildClass(node: RunType, depth: number): unknown {
  if (isUserClass(node)) return buildObject(node, depth);
  switch (node.subKind) {
    case RunTypeSubKind.map:
      return new Map([[build(argument(node, 0), depth), build(argument(node, 1), depth)]]);
    case RunTypeSubKind.set:
      return new Set([build(argument(node, 0), depth)]);
    case RunTypeSubKind.nonSerializable:
      return bufferOf(String(node.typeName ?? node.name));
    case RunTypeSubKind.url:
      return new URL('https://planted.test/');
    case RunTypeSubKind.temporalInstant:
      return Temporal.Instant.from(PLANTED_TIME);
    case RunTypeSubKind.temporalZonedDateTime:
      return Temporal.ZonedDateTime.from(PLANTED_TIME);
    case RunTypeSubKind.temporalPlainDate:
      return Temporal.PlainDate.from(PLANTED_TIME);
    case RunTypeSubKind.temporalPlainTime:
      return Temporal.PlainTime.from(PLANTED_TIME);
    case RunTypeSubKind.temporalPlainDateTime:
      return Temporal.PlainDateTime.from(PLANTED_TIME);
    case RunTypeSubKind.temporalPlainYearMonth:
      return Temporal.PlainYearMonth.from(PLANTED_TIME);
    case RunTypeSubKind.temporalPlainMonthDay:
      return Temporal.PlainMonthDay.from(PLANTED_TIME);
    case RunTypeSubKind.temporalDuration:
      return Temporal.Duration.from('PT1H');
  }
  return new Date(0);
}

function bufferOf(name: string): object {
  if (name === 'DataView') return new DataView(new ArrayBuffer(8));
  const made = (globalThis as unknown as Record<string, new (length: number) => object>)[name];
  return made ? new made(8) : new Uint8Array(8);
}

/** The slot an item stands in: those after the rest count from the end. **/
function slotAt(slots: RunType[], index: number, length: number): RunType | undefined {
  const rest = slots.findIndex(isRestMember);
  if (rest < 0 || index < rest) return slots[index]?.child;
  const fromEnd = length - index;
  return (fromEnd < slots.length - rest ? slots[slots.length - fromEnd] : slots[rest]).child;
}

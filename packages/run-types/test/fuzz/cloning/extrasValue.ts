// Adds 1-3 undeclared `__fz_extra_<n>` keys to a valid mock: it must stay valid while the clone strips every one
// (the clone-fuzz twin of invalidValue.ts). A missed injection only costs coverage but a wrong one fails an oracle,
// so the walk never enters a union (a sibling arm could declare the key), Map/Set internals, or an index-signature
// object (the key would be declared).

import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';
import {hasIndexSignature, isOpaqueValueType, isRestMember, unwrap} from '../core/runTypeNodes.ts';

const kind = RunTypeKind;
const sub = RunTypeSubKind;

/** An extras-decorated variant of a valid mock, still `validate === true`. **/
export interface ExtrasValue {
  value: unknown;
  injectedCount: number;
}

/** True for values an object-position injection can write into. **/
function isPlainRecordValue(value: unknown): value is Record<string | number, unknown> {
  return (
    typeof value === 'object' &&
    value !== null &&
    !Array.isArray(value) &&
    !(value instanceof Map) &&
    !(value instanceof Set) &&
    !(value instanceof Date) &&
    !(value instanceof URL) &&
    !(value instanceof RegExp)
  );
}

/** Walk the runtype tree alongside a concrete valid value, collecting the
 *  path of every sound injection position. Descent covers object members,
 *  array elements, and fixed tuple slots; it stops at union / Map / Set /
 *  index-signature / opaque positions (see the soundness contract above). **/
export function collectExtrasPositions(runType: RunType, value: unknown): Array<Array<string | number>> {
  const positions: Array<Array<string | number>> = [];
  extrasPositionVisitor(unwrap(runType), value, [], positions);
  return positions;
}

function extrasPositionVisitor(
  node: RunType,
  value: unknown,
  path: Array<string | number>,
  out: Array<Array<string | number>>
): void {
  const k = node.kind as RunTypeKindValue;
  switch (k) {
    // Only an ObjectLiteral / Class<None> with NO index signature is a position: there an undeclared key is
    // provably (a) ignored by validate and (b) dropped by a correct exact-shape clone.
    case kind.objectLiteral:
      if (!hasIndexSignature(node)) extrasInObject(node, value, path, out);
      return;
    case kind.class:
      if (((node.subKind as number | undefined) ?? sub.none) === sub.none && !hasIndexSignature(node))
        extrasInObject(node, value, path, out);
      return;
    case kind.array:
      if (!Array.isArray(value) || !node.child) return;
      for (let i = 0; i < value.length; i++) {
        if (value[i] === undefined) continue;
        extrasPositionVisitor(node.child, value[i], [...path, i], out);
      }
      return;
    case kind.tuple: {
      if (!Array.isArray(value)) return;
      const members = (node.children ?? []) as RunType[];
      for (let i = 0; i < members.length; i++) {
        const member = members[i];
        if (isRestMember(member)) continue; // rest positions shift — skip the tail
        if (i >= value.length || value[i] === undefined) continue;
        extrasPositionVisitor(unwrap(member), value[i], [...path, i], out);
      }
      return;
    }
    // Everything else — union, Map/Set, index-sig objects, promises, opaque
    // and immutable leaves — is neither an injection position nor descended.
    case kind.never:
    case kind.any:
    case kind.unknown:
    case kind.void:
    case kind.object:
    case kind.string:
    case kind.number:
    case kind.boolean:
    case kind.symbol:
    case kind.bigint:
    case kind.null:
    case kind.undefined:
    case kind.regexp:
    case kind.literal:
    case kind.templateLiteral:
    case kind.property:
    case kind.method:
    case kind.function:
    case kind.parameter:
    case kind.promise:
    case kind.typeParameter:
    case kind.enum:
    case kind.union:
    case kind.intersection:
    case kind.tupleMember:
    case kind.enumMember:
    case kind.rest:
    case kind.indexSignature:
    case kind.propertySignature:
    case kind.methodSignature:
    case kind.infer:
    case kind.callSignature:
    case kind.ref:
      return;
    default: {
      k satisfies never;
      return;
    }
  }
}

function extrasInObject(node: RunType, value: unknown, path: Array<string | number>, out: Array<Array<string | number>>): void {
  if (!isPlainRecordValue(value)) return;
  out.push(path);
  for (const member of (node.children ?? []) as RunType[]) {
    const memberKind = member.kind as number;
    if (member.isStatic) continue;
    if (memberKind !== kind.property && memberKind !== kind.propertySignature) continue;
    const name = member.name as string | number | undefined;
    if (name === undefined || !member.child) continue;
    const memberValue = value[name];
    if (memberValue === undefined) continue; // absent optional — nothing to descend
    const childType = member.child;
    if (isOpaqueValueType(childType)) continue;
    extrasPositionVisitor(childType, memberValue, [...path, name], out);
  }
}

const EXTRA_VALUES: Array<() => unknown> = [() => 'fz-extra', () => 42.5, () => true, () => null, () => -7];

/** Produce an extras-decorated variant of `value` (a deep copy — the input
 *  mock is never touched) with 1–3 fresh `__fz_extra_<n>` keys injected at
 *  randomly chosen sound positions. Returns null when the type offers no
 *  sound position (atomic roots, pure records, Map/Set roots, …). **/
export function mutateWithExtras(runType: RunType, value: unknown, rng: () => number): ExtrasValue | null {
  const positions = collectExtrasPositions(runType, value);
  if (positions.length === 0) return null;
  const copy = deepCopyValue(value);
  const injectedCount = 1 + Math.floor(rng() * 3);
  for (let n = 0; n < injectedCount; n++) {
    const path = positions[Math.floor(rng() * positions.length)];
    const target = atPath(copy, path) as Record<string, unknown>;
    target[`__fz_extra_${n}`] = EXTRA_VALUES[Math.floor(rng() * EXTRA_VALUES.length)]();
  }
  return {value: copy, injectedCount};
}

function atPath(root: unknown, path: Array<string | number>): unknown {
  let cursor = root;
  for (const step of path) cursor = (cursor as Record<string | number, unknown>)[step];
  return cursor;
}

/** Prototype-preserving deep copy used both for injection (never mutate the
 *  caller's mock) and as the O16 pre-clone snapshot. Key presence is kept
 *  exactly (an explicit `key: undefined` stays a present key); functions,
 *  symbols, promises, Temporal instances and other opaque handles are shared
 *  by reference — they are pass-through in the clone contract and are only
 *  ever compared by identity. Corpus values are finite trees (no cycles). **/
export function deepCopyValue(value: unknown): unknown {
  if (value === null || typeof value !== 'object') return value;
  if (value instanceof Date) return new Date(value.getTime());
  if (value instanceof URL) return new URL(value.href);
  if (value instanceof RegExp) {
    const copy = new RegExp(value.source, value.flags);
    copy.lastIndex = value.lastIndex;
    return copy;
  }
  if (Array.isArray(value)) return value.map((item) => deepCopyValue(item));
  if (value instanceof Map) {
    const copy = new Map<unknown, unknown>();
    for (const [entryKey, entryValue] of value) copy.set(deepCopyValue(entryKey), deepCopyValue(entryValue));
    return copy;
  }
  if (value instanceof Set) {
    const copy = new Set<unknown>();
    for (const item of value) copy.add(deepCopyValue(item));
    return copy;
  }
  if (isOpaqueInstance(value)) return value;
  const copy = Object.create(Object.getPrototypeOf(value)) as Record<string, unknown>;
  for (const key of Object.keys(value)) {
    copy[key] = deepCopyValue((value as Record<string, unknown>)[key]);
  }
  return copy;
}

/** Object-typed values copied by reference: opaque handles (same set the
 *  isolation walker excludes) plus immutable Temporal instances. **/
function isOpaqueInstance(value: object): boolean {
  if (
    value instanceof Promise ||
    value instanceof ArrayBuffer ||
    ArrayBuffer.isView(value) ||
    value instanceof WeakMap ||
    value instanceof WeakSet
  ) {
    return true;
  }
  const tag = (value as Record<PropertyKey, unknown>)[Symbol.toStringTag];
  return typeof tag === 'string' && tag.startsWith('Temporal.');
}

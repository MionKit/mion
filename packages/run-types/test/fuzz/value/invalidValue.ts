// Metamorphic invalid-value generation — the inverse of mockType.ts.
//
// Where the mock walker produces a value that PASSES `validate<T>`, this
// module produces a value that must FAIL it. The hard part is soundness:
// "what is invalid" depends entirely on the node being evaluated (a number
// is invalid for `string`, but valid for `string | number`), so generation
// is a per-kind switch — exactly mirroring the mock walker — and the tree
// walker only ever targets positions where invalidity is PROVABLE.
//
// Two pieces:
//   - `invalidValueVisitor` : per-kind switch → a value wrong for THAT kind,
//                             plus a `proven` flag (false for any/unknown/union
//                             and other kinds whose validator can re-accept).
//   - `mutateToInvalid`     : clones a valid mock and corrupts exactly one
//                             provably-invalidatable position, so the whole
//                             value is guaranteed to fail validation.
//
// SOUNDNESS CONTRACT (one-directional, like the noop predicate): when
// `mutateToInvalid` returns a value, `validate<T>` on it MUST be `false`.
// A false negative (returning null when a mutation was possible) only costs
// coverage; a false positive (claiming invalid when the value still passes)
// produces a spurious oracle failure. The walker is deliberately
// conservative: it never descends through `union`, `any`, `unknown`,
// index signatures, or Map/Set internals, where a sibling branch or a
// catch-all could re-accept the corrupted value.

import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';
import {unwrap} from '../core/runTypeNodes.ts';

/** A wrong value for one node, plus whether it is PROVABLY invalid for that
 *  node's kind in isolation (ignoring ancestors — the walker handles those). **/
export interface InvalidValue {
  value: unknown;
  proven: boolean;
}

/** A single corruption site discovered during the tandem walk. **/
export interface MutationTarget {
  /** Property/index path from the root value to the corrupted position. **/
  path: Array<string | number>;
  /** The wrong value to write at `path`. **/
  value: unknown;
  /** The kind of the node that governs `path` (for diagnostics). **/
  kind: number;
}

const kind = RunTypeKind;
const sub = RunTypeSubKind;

/** Per-kind invalid-value switch. Returns a value of a DISJOINT type so the
 *  near-miss exercises coercion paths (e.g. `'123'` for `number` probes loose
 *  parsing), and `proven` says whether the validator for this kind can ever
 *  accept it. New kinds land here, never in helper files — mirrors `mockVisitor`. **/
export function invalidValueVisitor(runType: RunType): InvalidValue {
  const k = runType.kind as RunTypeKindValue;
  switch (k) {
    // No value is invalid for these — the validator is a no-op `() => true`.
    case kind.any:
    case kind.unknown:
      return {value: FRESH_ALIEN(), proven: false};
    // `never` rejects everything, so any value is a valid invalid sample.
    case kind.never:
      return {value: 0, proven: true};
    case kind.string:
    case kind.templateLiteral:
      return {value: 123, proven: true};
    case kind.number:
      return {value: 'not-a-number', proven: true};
    case kind.boolean:
      return {value: 'not-a-boolean', proven: true};
    case kind.bigint:
      return {value: 123, proven: true};
    case kind.symbol:
      return {value: 'not-a-symbol', proven: true};
    case kind.null:
      return {value: 0, proven: true};
    case kind.undefined:
    case kind.void:
      return {value: 0, proven: true};
    case kind.regexp:
      return {value: 'not-a-regexp', proven: true};
    case kind.object:
      return {value: 42, proven: true};
    case kind.literal:
      return invalidForLiteral(runType.literal);
    case kind.enum:
      return invalidForEnum(runType.values as unknown[] | undefined);
    case kind.array:
    case kind.tuple:
    case kind.rest:
      return {value: 42, proven: true};
    case kind.objectLiteral:
    case kind.intersection:
    case kind.indexSignature:
      return {value: 42, proven: true};
    case kind.class:
      return invalidForClass(runType.subKind as number | undefined);
    // Single-child wrappers: invalid means an invalid child.
    case kind.property:
    case kind.propertySignature:
    case kind.parameter:
    case kind.tupleMember:
      return runType.child ? invalidValueVisitor(runType.child) : {value: FRESH_ALIEN(), proven: false};
    // Cannot prove a single value fails every union branch from here, so the
    // walker never targets a union; this path is only a best-effort fallback.
    case kind.union:
      return {value: FRESH_ALIEN(), proven: false};
    case kind.method:
    case kind.function:
    case kind.promise:
    case kind.typeParameter:
    case kind.enumMember:
    case kind.methodSignature:
    case kind.infer:
    case kind.callSignature:
    case kind.ref:
      return {value: FRESH_ALIEN(), proven: false};
    default: {
      k satisfies never;
      return {value: FRESH_ALIEN(), proven: false};
    }
  }
}

/** Invalid for a `class` node depends on its builtin subKind. Every variant
 *  expects an object/instance, so a primitive is invalid — except the
 *  non-serializable bucket, whose validator semantics we don't pin here. **/
function invalidForClass(subKind: number | undefined): InvalidValue {
  if (subKind === sub.nonSerializable) return {value: 42, proven: false};
  return {value: 42, proven: true};
}

/** A different value of a different type from the literal — guaranteed not to
 *  `===` the only accepted value. **/
function invalidForLiteral(literal: unknown): InvalidValue {
  if (typeof literal === 'string') return {value: literal + '\u0000__fuzz', proven: true};
  if (typeof literal === 'number') return {value: literal + 1, proven: true};
  if (typeof literal === 'bigint') return {value: literal + 1n, proven: true};
  if (typeof literal === 'boolean') return {value: !literal, proven: true};
  if (literal === null) return {value: 0, proven: true};
  return {value: FRESH_ALIEN(), proven: true};
}

/** A value provably outside the enum's value set. **/
function invalidForEnum(values: unknown[] | undefined): InvalidValue {
  if (!Array.isArray(values) || values.length === 0) return {value: FRESH_ALIEN(), proven: true};
  const candidate = '__fuzz_not_in_enum__';
  if (!values.includes(candidate)) return {value: candidate, proven: true};
  // The string literal is (improbably) a member — fall back to a fresh symbol,
  // which no enum can contain.
  return {value: FRESH_ALIEN(), proven: true};
}

/** A fresh symbol is invalid for every kind except any/unknown/symbol — the
 *  universal "alien" value used as a last-resort wrong value. **/
function FRESH_ALIEN(): symbol {
  return Symbol('fuzz-invalid');
}

/** Walk a runtype tree alongside a concrete (valid) value, collecting every
 *  position where a kind-wrong value is PROVABLY invalid for the whole root.
 *  Descent stops at union/any/unknown/index-signature/Map/Set so no collected
 *  target sits under something that could re-accept the corruption. **/
export function collectMutationTargets(runType: RunType, value: unknown): MutationTarget[] {
  const targets: MutationTarget[] = [];
  mutationTargetVisitor(unwrap(runType), value, [], targets);
  return targets;
}

function mutationTargetVisitor(node: RunType, value: unknown, path: Array<string | number>, out: MutationTarget[]): void {
  const k = node.kind as RunTypeKindValue;
  switch (k) {
    case kind.objectLiteral:
    case kind.intersection:
      return mutateObjectMembers(node, value, path, out);
    case kind.class:
      // A user class (subKind none) is structural; builtin classes are leaves, a non-serializable one is no target.
      if (((node.subKind as number | undefined) ?? sub.none) === sub.none) return mutateObjectMembers(node, value, path, out);
      if ((node.subKind as number) === sub.nonSerializable) return;
      return pushLeafTarget(node, path, out);
    case kind.array:
      if (!Array.isArray(value) || !node.child) return;
      for (let i = 0; i < value.length; i++) {
        if (value[i] === undefined) continue;
        mutationTargetVisitor(node.child, value[i], [...path, i], out);
      }
      return;
    case kind.tuple: {
      if (!Array.isArray(value)) return;
      const members = (node.children ?? []) as RunType[];
      for (let i = 0; i < members.length; i++) {
        const member = members[i];
        if (isRestNodeMember(member)) continue; // rest length is fluid — skip
        if (i >= value.length || value[i] === undefined) continue;
        mutationTargetVisitor(member.child ?? member, value[i], [...path, i], out);
      }
      return;
    }
    case kind.property:
    case kind.propertySignature:
    case kind.parameter:
    case kind.tupleMember:
      if (node.child) mutationTargetVisitor(node.child, value, path, out);
      return;
    // Leaves we can't prove or catch-alls we must not descend: neither descended nor targeted.
    case kind.union:
    case kind.any:
    case kind.unknown:
    case kind.indexSignature:
    case kind.promise:
    case kind.function:
    case kind.method:
    case kind.methodSignature:
    case kind.callSignature:
    case kind.typeParameter:
    case kind.infer:
      return;
    case kind.never:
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
    case kind.enum:
    case kind.rest:
    case kind.enumMember:
    case kind.ref:
      return pushLeafTarget(node, path, out);
    default: {
      k satisfies never;
      return pushLeafTarget(node, path, out);
    }
  }
}

function mutateObjectMembers(node: RunType, value: unknown, path: Array<string | number>, out: MutationTarget[]): void {
  if (!isPlainRecord(value)) return;
  for (const child of (node.children ?? []) as RunType[]) {
    const ck = child.kind as number;
    if (ck !== kind.property && ck !== kind.propertySignature) continue;
    const name = child.name as string | number | undefined;
    if (name === undefined || !Object.prototype.hasOwnProperty.call(value, name)) continue;
    const memberValue = (value as Record<string | number, unknown>)[name];
    // An explicit `undefined` slot (optional omitted by the mock) carries no
    // value to corrupt into a wrong type — skip it.
    if (memberValue === undefined) continue;
    mutationTargetVisitor(child.child ?? child, memberValue, [...path, name], out);
  }
}

function pushLeafTarget(node: RunType, path: Array<string | number>, out: MutationTarget[]): void {
  const invalid = invalidValueVisitor(node);
  if (invalid.proven) out.push({path, value: invalid.value, kind: node.kind as number});
}

/** Map/Set builtin classes — leaves, but we replace the whole instance rather
 *  than descend into entries. **/
function isMapOrSet(runType: RunType): boolean {
  const subKind = runType.subKind as number | undefined;
  return runType.kind === kind.class && (subKind === sub.map || subKind === sub.set);
}

/** A rest node or a member wrapping one; unlike the shared isRestMember, a `flags: ['rest']` member is not one. **/
function isRestNodeMember(member: RunType): boolean {
  if (member.kind === kind.rest) return true;
  return member.child !== undefined && member.child.kind === kind.rest;
}

function isPlainRecord(value: unknown): value is Record<string | number, unknown> {
  return (
    typeof value === 'object' && value !== null && !Array.isArray(value) && !(value instanceof Map) && !(value instanceof Set)
  );
}

/** Produce ONE invalid variant of `value` by corrupting a single provably
 *  invalidatable position. Returns null when no such position exists (e.g. the
 *  root is `any`/`unknown` or an unconstrained union). `rng` selects which
 *  target to hit so repeated calls explore different positions. **/
export function mutateToInvalid(
  runType: RunType,
  value: unknown,
  rng: () => number
): {value: unknown; target: MutationTarget} | null {
  const targets = collectMutationTargets(runType, value);
  if (targets.length > 0) {
    const target = targets[Math.floor(rng() * targets.length)];
    return {value: applyMutation(value, target.path, target.value), target};
  }
  // No deep target — try replacing the whole value if the root kind is provable.
  const rootInvalid = invalidValueVisitor(unwrap(runType));
  if (rootInvalid.proven && !isMapOrSet(unwrap(runType))) {
    const target: MutationTarget = {path: [], value: rootInvalid.value, kind: unwrap(runType).kind as number};
    return {value: rootInvalid.value, target};
  }
  return null;
}

/** Clone the spine from the root to `path` (sharing untouched branches) and
 *  write `wrong` at the leaf. Never mutates the input value. **/
export function applyMutation(root: unknown, path: Array<string | number>, wrong: unknown): unknown {
  if (path.length === 0) return wrong;
  const clone = shallowClone(root);
  let cursor = clone as Record<string | number, unknown>;
  for (let i = 0; i < path.length - 1; i++) {
    const step = path[i];
    cursor[step] = shallowClone(cursor[step]);
    cursor = cursor[step] as Record<string | number, unknown>;
  }
  cursor[path[path.length - 1]] = wrong;
  return clone;
}

function shallowClone(value: unknown): unknown {
  if (Array.isArray(value)) return value.slice();
  if (value && typeof value === 'object') return {...(value as Record<string, unknown>)};
  return value;
}

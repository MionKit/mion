// RunType node helpers the fuzz oracles share.

import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../../../src/go-generated/runTypeKind.generated.ts';

const kind = RunTypeKind;
const sub = RunTypeSubKind;

/** Mirrors isFunctionLikeKind. **/
export const FUNCTION_LIKE_KINDS = new Set<number>([kind.function, kind.method, kind.methodSignature, kind.callSignature]);

export function unwrap(runType: RunType): RunType {
  let current = runType;
  while (
    current.child &&
    (current.kind === kind.property ||
      current.kind === kind.propertySignature ||
      current.kind === kind.parameter ||
      current.kind === kind.tupleMember)
  ) {
    current = current.child;
  }
  return current;
}

export function isRestMember(member: RunType): boolean {
  if (member.kind === kind.rest) return true;
  if (member.child !== undefined && member.child.kind === kind.rest) return true;
  return Array.isArray(member.flags) && (member.flags as string[]).includes('rest');
}

/** The resolver leaves `subKind` out for a user class. **/
export function isUserClass(node: RunType): boolean {
  return node.kind === kind.class && (node.subKind ?? sub.none) === sub.none;
}

/** Plain objects and user classes; Date / URL / Map / Set / Temporal ride a SubKind and are not member lists. **/
export function isObjectShape(node: RunType): boolean {
  return node.kind === kind.objectLiteral || isUserClass(node);
}

/** Kinds whose member VALUE is opaque — nothing inside is a keyed position. **/
export function isOpaqueValueType(node: RunType): boolean {
  const k = node.kind as number;
  if (FUNCTION_LIKE_KINDS.has(k)) return true;
  if (k === kind.symbol || k === kind.promise) return true;
  if (k === kind.class && (node.subKind as number | undefined) === sub.nonSerializable) return true;
  return false;
}

/** An index signature declares every matching key (the carve-out); a callable interface is function-like, not plain. **/
export function hasIndexSignature(node: RunType): boolean {
  for (const child of (node.children ?? []) as RunType[]) {
    const k = child.kind as number;
    if (k === kind.indexSignature || k === kind.callSignature) return true;
  }
  return false;
}

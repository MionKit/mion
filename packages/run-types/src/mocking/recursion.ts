// What `maxMockRecursion` counts: how often a mock re-enters one node of a looping type.

import type {RunType} from '../runtypes/types.ts';
import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import type {MockOptions} from './mockTypes.ts';

/** The first visit of a node counts, so 0 or less means 1. **/
export function recursionLimit(mock: MockOptions): number {
  return mock.maxMockRecursion < 1 ? 1 : mock.maxMockRecursion;
}

const recursiveNodes = new WeakMap<RunType, boolean>();

/** True when a mock of `target` can reach `target` again. **/
export function isRecursive(target: RunType): boolean {
  const known = recursiveNodes.get(target);
  if (known !== undefined) return known;
  const seen = new Set<RunType>();
  const pending = mockedPartsVisitor(target);
  let found = false;
  while (pending.length > 0 && !found) {
    const node = pending.pop()!;
    if (node === target) found = true;
    if (seen.has(node)) continue;
    seen.add(node);
    pending.push(...mockedPartsVisitor(node));
  }
  recursiveNodes.set(target, found);
  return found;
}

/** The nodes a mock of `node` draws from; a method or a static member is never one. **/
export function mockedPartsVisitor(node: RunType): RunType[] {
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.array:
    case RunTypeKind.tuple:
    case RunTypeKind.tupleMember:
    case RunTypeKind.parameter:
    case RunTypeKind.rest:
    case RunTypeKind.promise:
    case RunTypeKind.union:
    case RunTypeKind.object:
    case RunTypeKind.objectLiteral:
    case RunTypeKind.intersection:
    case RunTypeKind.class:
    case RunTypeKind.property:
    case RunTypeKind.propertySignature:
    case RunTypeKind.indexSignature: {
      const parts = [node.child, ...(node.children ?? []), ...(node.arguments ?? []), ...(node.propNames ?? [])];
      for (const entry of node.contains ?? []) parts.push(entry.child);
      for (const entry of node.patternProps ?? []) parts.push(entry.value);
      return parts.filter((part): part is RunType => part !== undefined && !part.isStatic);
    }
    case RunTypeKind.never:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
    case RunTypeKind.void:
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
    case RunTypeKind.enum:
    case RunTypeKind.enumMember:
    case RunTypeKind.function:
    case RunTypeKind.method:
    case RunTypeKind.methodSignature:
    case RunTypeKind.callSignature:
    case RunTypeKind.typeParameter:
    case RunTypeKind.infer:
    case RunTypeKind.ref:
      return [];
    default: {
      kind satisfies never;
      return [];
    }
  }
}

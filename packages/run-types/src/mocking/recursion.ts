// Which types loop and which union arm ends soonest, for `maxMockRecursion`. Goes away with the walker.
// Twin of `MockLoopIDs` and `MockSteps` (ts-go-runtypes/pkg/reflection), which generated mocks go by.

import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import type {RunType} from '../runtypes/types.ts';
import {hasFlag, mockableArms} from './childMatch.ts';
import {structuralParamsOf} from './structuralFormat.ts';

interface LoopFacts {
  recursive?: boolean;
  reachesLoop?: boolean;
  steps?: number;
}

const factsByNode = new WeakMap<RunType, LoopFacts>();

function factsOf(node: RunType): LoopFacts {
  const known = factsByNode.get(node);
  if (known) return known;
  const facts: LoopFacts = {};
  factsByNode.set(node, facts);
  return facts;
}

/** True when a mock of `target` can reach `target` again. **/
export function isRecursive(target: RunType): boolean {
  const facts = factsOf(target);
  if (facts.recursive !== undefined) return facts.recursive;
  const seen = new Set<RunType>();
  const pending = mockedParts(target);
  let found = false;
  while (pending.length > 0 && !found) {
    const node = pending.pop() as RunType;
    if (node === target) found = true;
    if (seen.has(node)) continue;
    seen.add(node);
    pending.push(...mockedParts(node));
  }
  facts.recursive = found;
  return found;
}

/** A signature keeps its nodes in slots not read here, so a method is no way in. **/
export function mockedParts(node: RunType): RunType[] {
  const parts: RunType[] = [];
  const add = (part: RunType | undefined): void => {
    if (part && !part.isStatic) parts.push(part);
  };
  add(node.child);
  for (const child of node.children ?? []) add(child);
  for (const argument of node.arguments ?? []) add(argument);
  for (const name of node.propNames ?? []) add(name);
  for (const entry of node.contains ?? []) add(entry.child);
  for (const entry of node.patternProps ?? []) add(entry.value);
  return parts;
}

/** The arm with the shortest way to an end, the first of equals; -1 for none. **/
export function soonestArm(union: RunType, arms: RunType[]): number {
  if (arms.length < 2 || !reachesLoop(union)) return -1;
  const steps = arms.map(mockSteps);
  const least = Math.min(...steps);
  return least === Infinity ? -1 : steps.indexOf(least);
}

function reachesLoop(root: RunType): boolean {
  const facts = factsOf(root);
  facts.reachesLoop ??= reachable(root).some(isRecursive);
  return facts.reachesLoop;
}

function reachable(root: RunType): RunType[] {
  const seen = new Set<RunType>([root]);
  for (const node of seen) for (const part of mockedParts(node)) seen.add(part);
  return [...seen];
}

/** The levels of the smallest value of `root`, Infinity when no finite value fits. **/
export function mockSteps(root: RunType): number {
  const known = factsOf(root).steps;
  if (known !== undefined) return known;
  const steps = new Map<RunType, number>();
  const nodes = reachable(root);
  for (let changed = true; changed; ) {
    changed = false;
    for (const node of nodes) {
      const next = mockStepsVisitor(node, (part) => (part ? (steps.get(part) ?? Infinity) : 0));
      if (next === (steps.get(node) ?? Infinity)) continue;
      steps.set(node, next);
      changed = true;
    }
  }
  for (const node of nodes) factsOf(node).steps = steps.get(node) ?? Infinity;
  return steps.get(root) ?? Infinity;
}

function mockStepsVisitor(node: RunType, stepsOf: (part: RunType | undefined) => number): number {
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.never:
      return Infinity;
    case RunTypeKind.union: {
      const arms = mockableArms(node);
      return Math.min(...(arms.length > 0 ? arms : (node.children ?? [])).map(stepsOf));
    }
    case RunTypeKind.property:
    case RunTypeKind.propertySignature:
    case RunTypeKind.tupleMember:
    case RunTypeKind.parameter:
      return node.optional || hasFlag(node.flags, 'rest') ? 0 : stepsOf(node.child);
    case RunTypeKind.promise:
      return 1 + stepsOf(node.child);
    case RunTypeKind.array:
    case RunTypeKind.tuple:
    case RunTypeKind.objectLiteral:
    case RunTypeKind.intersection:
    case RunTypeKind.class:
      return 1 + Math.max(0, ...neededParts(node).map(stepsOf));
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
    case RunTypeKind.method:
    case RunTypeKind.function:
    case RunTypeKind.typeParameter:
    case RunTypeKind.enum:
    case RunTypeKind.enumMember:
    case RunTypeKind.rest:
    case RunTypeKind.indexSignature:
    case RunTypeKind.methodSignature:
    case RunTypeKind.infer:
    case RunTypeKind.callSignature:
    case RunTypeKind.ref:
      return 0;
    default: {
      kind satisfies never;
      return 0;
    }
  }
}

/** Leaves out what a record needs for `minProperties`. **/
function neededParts(node: RunType): RunType[] {
  const parts = (node.children ?? []).filter((member) => !member.isStatic);
  for (const entry of node.contains ?? []) if (entry.min > 0) parts.push(entry.child);
  const {minItems = 0} = structuralParamsOf(node, node.formatAnnotation?.name ?? '') ?? {};
  if (minItems <= 0) return parts;
  return [...parts, ...(node.child ? [node.child] : []), ...(node.arguments ?? [])];
}

// Negative ("invalid") mock generation, the `invalid` mock option: generate a normal valid mock, then walk the
// RunType graph alongside that value and replace ONE position with a value the type rejects.
// `invalidLeafProbability` biases the DEPTH at which the break lands, every position being a candidate (the root,
// any intermediate object / array, every leaf) tagged with its depth: `1` corrupts a deep leaf, `0` replaces the
// whole root, and values in between spread the break across all depths.
// Type-accurate by construction, reading each node's kind / literal / union members, so the corrupted position
// fails `validate<T>` without running the validator. Only `any` / `unknown` cannot be made invalid, so those
// positions are dropped from the candidate set.

import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import type {RunType} from '../runtypes/types.ts';
import type {ResolvedMockOptions} from './mockTypes.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import {memberChild, mockableArms, restElement, slotAt} from './childMatch.ts';
import {mockRunType} from './mockType.ts';
import {negativeForStringFormat} from './mockStringFormat.ts';

const K = RunTypeKind;

const kindOf = (node: RunType): RunTypeKindValue => node.kind as RunTypeKindValue;

// A corruptible position in the mocked value: `path` is the keys from the root, its length the depth (root = 0).
// `isLeaf` is true for a non-descended position: a primitive, or an opaque native (Date / Map / Set / RegExp / typed array).
export interface Target {
  path: readonly (string | number)[];
  node: RunType | undefined;
  value: unknown;
  isLeaf: boolean;
}

// Date / typed arrays / Map / Set / RegExp are opaque leaves, corrupted whole and never descended.
function isContainer(value: unknown): value is Record<string, unknown> | unknown[] {
  if (typeof value !== 'object' || value === null) return false;
  if (Array.isArray(value)) return true;
  return !(
    value instanceof Date ||
    ArrayBuffer.isView(value) ||
    value instanceof Map ||
    value instanceof Set ||
    value instanceof RegExp
  );
}

// Used both to pick the in-play arm of a union (for descent) and to find a type no union member accepts.
function kindMatchesValue(node: RunType, candidate: unknown): boolean {
  const kind = kindOf(node);
  switch (kind) {
    case K.string:
    case K.templateLiteral:
      return typeof candidate === 'string';
    case K.regexp:
      return candidate instanceof RegExp;
    case K.number:
      return typeof candidate === 'number';
    case K.bigint:
      return typeof candidate === 'bigint';
    case K.boolean:
      return typeof candidate === 'boolean';
    case K.literal:
      return candidate === node.literal;
    case K.null:
      return candidate === null;
    case K.undefined:
    case K.void:
      return candidate === undefined;
    case K.array:
    case K.tuple:
      return Array.isArray(candidate);
    case K.object:
    case K.objectLiteral:
    case K.intersection:
    case K.class:
      return typeof candidate === 'object' && candidate !== null && !Array.isArray(candidate);
    case K.enum:
      return true;
    case K.never:
    case K.any:
    case K.unknown:
    case K.symbol:
    case K.property:
    case K.method:
    case K.function:
    case K.parameter:
    case K.promise:
    case K.typeParameter:
    case K.union:
    case K.tupleMember:
    case K.enumMember:
    case K.rest:
    case K.indexSignature:
    case K.propertySignature:
    case K.methodSignature:
    case K.infer:
    case K.callSignature:
    case K.ref:
      return false;
    default: {
      kind satisfies never;
      throw new Error(
        `RunTypes: unknown kind ${String(node.kind)} in kindMatchesValue. Rebuild with a matching @mionjs/devtools + RunTypes version.`
      );
    }
  }
}

// Best effort: resolving the union member matching `value` is what makes descent find the right children.
function memberForValue(node: RunType | undefined, value: unknown): RunType | undefined {
  if (!node || kindOf(node) !== K.union) return node;
  const members = mockableArms(node);
  return members.find((member) => kindMatchesValue(member, value)) ?? members[0] ?? node;
}

// The node describing `obj[key]`, falling back to an index signature.
function propChildNode(node: RunType | undefined, key: string | number): RunType | undefined {
  const children = node?.children ?? [];
  for (const member of children) {
    if ((kindOf(member) === K.property || kindOf(member) === K.propertySignature) && member.name === String(key)) {
      return member.child;
    }
  }
  for (const member of children) {
    if (kindOf(member) === K.indexSignature) return member.child;
  }
  return undefined;
}

// The node describing element `i` of an array / tuple value of `count` items.
function elemNodeAt(node: RunType | undefined, i: number, count: number): RunType | undefined {
  if (!node) return undefined;
  if (kindOf(node) === K.tuple) {
    const slots = node.children ?? [];
    const slot = slotAt(slots, i, count);
    const member = slots[slot];
    if (!member) return undefined;
    const restType = restElement(member);
    // The later items of a closing rest have no node: giving them one moves the seeded draws.
    if (restType && slot === slots.length - 1 && i > slot) return undefined;
    return restType ?? memberChild(member);
  }
  return node.child;
}

// A runtime-type inverse for when no graph node is available: a value whose typeof differs from `value`'s.
function typeofInverse(value: unknown): unknown {
  if (typeof value === 'string') return 123;
  if (typeof value === 'number' || typeof value === 'bigint') return 'not-a-number';
  if (typeof value === 'boolean') return 'not-a-boolean';
  if (value === null || value === undefined) return 'unexpected';
  if (Array.isArray(value)) return 'not-an-array';
  return 'not-an-object';
}

// Candidate values spanning the runtime types; negativeForUnion returns the first one no member accepts.
const UNION_CANDIDATES: readonly unknown[] = ['rt-invalid', 1234.5, true, {rtInvalid: true}, [], null];

// A value rejected by every union member; falls back to a runtime-type inverse when all candidates are accepted.
function negativeForUnion(union: RunType, value: unknown): unknown {
  const live = mockableArms(union);
  for (const candidate of UNION_CANDIDATES) {
    if (!live.some((member) => kindMatchesValue(member, candidate))) return candidate;
  }
  return typeofInverse(value);
}

// A value != `lit` and of a different type, so a literal node rejects it.
function literalInverse(lit: unknown): unknown {
  if (typeof lit === 'string') return 1;
  return 'not-the-literal';
}

// negativeFor returns a value that should FAIL validation for `node`.
export function negativeFor(node: RunType | undefined, value: unknown, random: MockRandom = nativeMockRandom): unknown {
  if (!node) return typeofInverse(value);
  const kind = kindOf(node);
  switch (kind) {
    case K.union:
      return negativeForUnion(node, value);
    case K.string: {
      // A format's negative (a card failing its checksum) tests more than `123`; coin-flipped so a run produces both.
      // Not merged with the cases below: they share only the return value and carry no string-format annotation.
      if (random.float() < 0.5) {
        const formatNegative = negativeForStringFormat(node.formatAnnotation, value);
        if (formatNegative !== undefined) return formatNegative;
      }
      return 123; // not a string
    }
    case K.regexp:
    case K.templateLiteral:
    case K.symbol:
      return 123; // not a string
    case K.number:
    case K.bigint:
      return 'not-a-number';
    case K.boolean:
      return 'not-a-boolean';
    case K.literal:
      return literalInverse(node.literal);
    case K.enum:
      return {}; // not a valid enum primitive
    case K.null:
      return 'not-null';
    case K.undefined:
    case K.void:
      return 'should-be-undefined';
    case K.object:
    case K.objectLiteral:
    case K.intersection:
    case K.class:
      return 'not-an-object';
    case K.array:
    case K.tuple:
      return 'not-an-array';
    case K.any:
    case K.unknown:
      return value; // nothing fails `any` — leave it; the break lands elsewhere
    case K.never:
    case K.property:
    case K.method:
    case K.function:
    case K.parameter:
    case K.promise:
    case K.typeParameter:
    case K.tupleMember:
    case K.enumMember:
    case K.rest:
    case K.indexSignature:
    case K.propertySignature:
    case K.methodSignature:
    case K.infer:
    case K.callSignature:
    case K.ref:
      return typeofInverse(value);
    default: {
      kind satisfies never;
      return typeofInverse(value);
    }
  }
}

// Co-walk `value` with its node, recording EVERY position as a corruption target tagged with its depth.
// Each target keeps its ORIGINAL node, which may be a union, so negativeFor can pick a value outside it.
// Containers are descended with their union-resolved node so children map to the in-play arm.
function collect(value: unknown, node: RunType | undefined, path: readonly (string | number)[], out: Target[]): void {
  const leaf = !isContainer(value);
  out.push({path, node, value, isLeaf: leaf});
  if (leaf) return;
  const resolved = memberForValue(node, value);
  if (Array.isArray(value)) {
    value.forEach((child, index) => collect(child, elemNodeAt(resolved, index, value.length), [...path, index], out));
    return;
  }
  const container = value as Record<string, unknown>;
  for (const childKey of Object.keys(container)) {
    collect(container[childKey], propChildNode(resolved, childKey), [...path, childKey], out);
  }
}

// collectInvalidTargets returns every corruptible position, rooted at depth 0.
// Exported for the tests asserting the selection distribution over depths (mockInvalidDistribution.test.ts).
export function collectInvalidTargets(root: unknown, rootNode: RunType | undefined): Target[] {
  const out: Target[] = [];
  collect(root, rootNode, [], out);
  return out;
}

// `any` / `unknown` are not corruptible: negativeFor returns the value unchanged, so the "invalid" mock would validate.
// A missing node falls back to a runtime-type inverse, which always corrupts, so it counts as corruptible.
function canCorrupt(target: Target): boolean {
  if (!target.node) return true;
  const kind = kindOf(target.node);
  return kind !== K.any && kind !== K.unknown;
}

// Per-level selection weight at normalized depth `nd` (0 = root, 1 = deepest): a linear interpolation between
// favouring the root (p→0) and favouring the leaves (p→1). At p = 0.5 every depth is equally likely.
function levelWeight(nd: number, p: number): number {
  return (1 - p) * (1 - nd) + p * nd;
}

// chooseInvalidTarget picks ONE position to corrupt, biased by depth via `invalidLeafProbability` (p).
// It does NOT mutate, only selects, so tests can sample the distribution.
//   • p >= 1  → a uniformly random leaf (the root and intermediate nodes survive);
//   • p <= 0  → the root (the whole value is replaced);
//   • 0 < p < 1 → every corruptible position is in play: each depth LEVEL is weighted by `levelWeight`, then a
//     position is drawn uniformly within it, so the depth distribution ignores a level's branching factor.
// Returns undefined only when nothing is corruptible (e.g. an `any` root).
export function chooseInvalidTarget(
  targets: Target[],
  invalidLeafProbability: number,
  random: MockRandom = nativeMockRandom
): Target | undefined {
  const corruptible = targets.filter(canCorrupt);
  if (corruptible.length === 0) return undefined;
  const root = corruptible.find((target) => target.path.length === 0);

  if (invalidLeafProbability >= 1) {
    const leaves = corruptible.filter((target) => target.isLeaf);
    if (leaves.length > 0) return leaves[random.int(0, leaves.length - 1)];
    return root ?? corruptible[0];
  }
  if (invalidLeafProbability <= 0) return root ?? corruptible[0];

  const maxDepth = corruptible.reduce((max, target) => Math.max(max, target.path.length), 0);
  if (maxDepth === 0) return root ?? corruptible[0];

  const countAtDepth = new Map<number, number>();
  for (const target of corruptible) countAtDepth.set(target.path.length, (countAtDepth.get(target.path.length) ?? 0) + 1);

  // Spread a level's weight evenly across its targets, so a level totals `levelWeight` however many nodes it holds.
  const weights = corruptible.map(
    (target) =>
      levelWeight(target.path.length / maxDepth, invalidLeafProbability) / (countAtDepth.get(target.path.length) as number)
  );
  const total = weights.reduce((sum, weight) => sum + weight, 0);
  let roll = random.float() * total;
  for (let i = 0; i < corruptible.length; i++) {
    roll -= weights[i];
    if (roll < 0) return corruptible[i];
  }
  return corruptible[corruptible.length - 1];
}

// injectInvalid corrupts ONE position so the value fails validation; it copies the path and never mutates `root`.
export function injectInvalid(
  root: unknown,
  rootNode: RunType | undefined,
  invalidLeafProbability: number,
  random: MockRandom
): unknown {
  const targets = collectInvalidTargets(root, rootNode);
  const chosen = chooseInvalidTarget(targets, invalidLeafProbability, random);
  if (!chosen || chosen.path.length === 0) return negativeFor(rootNode, root, random);
  return replaceAt(root, chosen.path, 0, negativeFor(chosen.node, chosen.value, random));
}

// Copies the path into literals built here, as mocks hold plain objects only.
// A computed write into the mocked tree makes every scriptc class method dynamic (computed-write-class-dispatch).
function replaceAt(value: unknown, path: readonly (string | number)[], at: number, replacement: unknown): unknown {
  if (at === path.length) return replacement;
  const key = path[at];
  if (Array.isArray(value)) {
    const list = value as readonly unknown[];
    const items: unknown[] = [];
    for (let index = 0; index < list.length; index++) {
      items.push(index === key ? replaceAt(list[index], path, at + 1, replacement) : list[index]);
    }
    return items;
  }
  const source = value as Record<string, unknown>;
  const copy: Record<string, unknown> = {...source};
  copy[key as string] = replaceAt(source[key as string], path, at + 1, replacement);
  return copy;
}

// mockRunTypeInvalid is the `invalid` counterpart of mockRunType: a fresh valid mock with one position corrupted.
export function mockRunTypeInvalid(runType: RunType, options: ResolvedMockOptions, stack: RunType[] = []): unknown {
  const base = mockRunType(runType, options, stack);
  const random = options.mock.random ?? nativeMockRandom;
  return injectInvalid(base, runType, options.mock.invalidLeafProbability ?? 0.85, random);
}

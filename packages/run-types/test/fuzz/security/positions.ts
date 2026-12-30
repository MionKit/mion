// Position walker for the JSON lane: pairs a generated type's shape with the
// PARSED JSON tree of a valid value and yields every position a dictionary
// attack can land on, with the kind that decides which entries apply.
//
// The walk follows the JSON WIRE shape, not the runtime value: a Date is a
// string here, a Map is an array of `[key, value]` pairs, a Set an array, and a
// union member sits inside its `[index, value]` envelope (or bare, when the
// flat layout can tell the members apart natively). Attacks are then spliced by
// path with `applyMutation`, so the mutated tree is exactly what an attacker's
// body would parse to.
//
// Positions under a union or an `any` carry `underCatchAll`, which downgrades
// `expect: 'reject'` to 'any' for them: a sibling arm or the catch-all may
// legitimately re-accept the payload.

import type {Decl, GeneratedType, PropShape, TypeShape} from '../core/typeGen.ts';
import {FORMAT_LEAVES} from '../core/typeGen.ts';
import type {AttackKind} from './attackDictionary.ts';
import {isEnvelope} from './attackDictionary.ts';

const FORMAT_KINDS = {string: 'format-string', number: 'format-number', bigint: 'bigint'} as const;

export interface Position {
  path: Array<string | number>;
  kind: AttackKind;
  /** The rendered shape kind, for the report. **/
  shapeKind: string;
  /** True under a union member / any / unknown, where a mis-accept is not provable. **/
  underCatchAll: boolean;
  /** Union positions: the member count. **/
  members?: number;
  /** Literal positions: the literal. **/
  literal?: unknown;
  /** Enum positions: the member values. **/
  enumValues?: unknown[];
  /** Optional property slots: true. **/
  optional?: boolean;
}

/** The wire the tree was written in, set for one synchronous walk: with fixedTuples a rest is one array slot. **/
let walkFixedTuples = false;

/** Every attackable position over the parsed JSON tree `tree`, written with or without fixedTuples. **/
export function collectPositions(gen: GeneratedType, tree: unknown, fixedTuples = false): Position[] {
  const decls = new Map<string, Decl>();
  for (const decl of gen.decls) decls.set(decl.name, decl);
  const out: Position[] = [];
  walkFixedTuples = fixedTuples;
  walk(gen.root, tree, [], false, decls, out, new Set());
  return out;
}

/** Keeps every distinct kind at least once, even past `limit`. **/
export function samplePositions(positions: Position[], limit: number, rng: () => number): Position[] {
  if (positions.length <= limit) return positions;
  const byKind = new Map<string, Position>();
  for (const position of positions) if (!byKind.has(position.kind)) byKind.set(position.kind, position);
  const chosen = new Set<Position>(byKind.values());
  while (chosen.size < limit) chosen.add(positions[Math.floor(rng() * positions.length)]);
  return [...chosen];
}

function push(out: Position[], position: Position): void {
  out.push(position);
}

function walk(
  shape: TypeShape,
  node: unknown,
  path: Array<string | number>,
  catchAll: boolean,
  decls: Map<string, Decl>,
  out: Position[],
  seen: Set<string>
): void {
  const base = {path, underCatchAll: catchAll, shapeKind: shape.kind};
  switch (shape.kind) {
    case 'string':
    case 'number':
    case 'bigint':
    case 'boolean':
    case 'date':
    case 'url':
      return push(out, {...base, kind: shape.kind});
    case 'literal':
      return push(out, {...base, kind: 'literal', literal: shape.value});
    case 'null':
    case 'undefined':
    case 'void':
      return push(out, {...base, kind: 'optional'});
    case 'any':
    case 'unknown':
      return push(out, {...base, kind: 'any'});
    case 'format':
      return push(out, {...base, kind: FORMAT_KINDS[FORMAT_LEAVES[shape.name].family]});
    case 'array':
    case 'set':
      push(out, {...base, kind: shape.kind});
      if (Array.isArray(node)) node.forEach((item, i) => walk(shape.elem, item, [...path, i], catchAll, decls, out, seen));
      return;
    case 'map':
      push(out, {...base, kind: 'map'});
      if (Array.isArray(node)) {
        node.forEach((pair, i) => {
          if (!Array.isArray(pair)) return;
          walk(shape.key, pair[0], [...path, i, 0], catchAll, decls, out, seen);
          walk(shape.value, pair[1], [...path, i, 1], catchAll, decls, out, seen);
        });
      }
      return;
    case 'tuple': {
      push(out, {...base, kind: 'tuple'});
      if (!Array.isArray(node)) return;
      // an optional slot reads its marker (`null` without fixedTuples) as missing, so a marker-valued attack is legal
      const optionalFrom = shape.optionalFrom ?? shape.elems.length;
      shape.elems.forEach(
        (elem, i) => i < node.length && walk(elem, node[i], [...path, i], catchAll || i >= optionalFrom, decls, out, seen)
      );
      const restSlot = shape.elems.length;
      if (!shape.rest) return;
      const restShape = shape.rest;
      if (!walkFixedTuples) {
        // the rest's items follow the fixed part flat
        node.forEach((item, i) => i >= restSlot && walk(restShape, item, [...path, i], catchAll, decls, out, seen));
        return;
      }
      const rest = node[restSlot];
      if (!Array.isArray(rest)) return;
      push(out, {path: [...path, restSlot], kind: 'tuple-rest', shapeKind: 'tuple-rest', underCatchAll: catchAll});
      rest.forEach((item, i) => walk(restShape, item, [...path, restSlot, i], catchAll, decls, out, seen));
      return;
    }
    case 'record':
      push(out, {...base, kind: 'record'});
      if (isRecord(node))
        for (const key of Object.keys(node)) walk(shape.value, node[key], [...path, key], catchAll, decls, out, seen);
      return;
    case 'object':
      // The empty object type `{}` admits any non-null value, and the compact
      // decoder rebuilds it from zero slots whatever the wire held, so a
      // mis-accept there is not provable: no 'reject' claim on that position.
      push(out, {
        ...base,
        kind: shape.index ? 'record' : 'object',
        underCatchAll: catchAll || (dataProps(shape.props) === 0 && !shape.index),
      });
      if (isRecord(node)) {
        walkProps(shape.props, node, path, catchAll, decls, out, seen);
        if (shape.index) {
          const declared = new Set(shape.props.map((prop) => prop.name));
          for (const key of Object.keys(node))
            if (!declared.has(key)) walk(shape.index, node[key], [...path, key], catchAll, decls, out, seen);
        }
      }
      return;
    case 'intersection':
      push(out, {
        ...base,
        kind: 'object',
        underCatchAll: catchAll || shape.members.every((member) => member.kind !== 'object' || dataProps(member.props) === 0),
      });
      if (isRecord(node))
        for (const member of shape.members)
          if (member.kind === 'object') walkProps(member.props, node, path, catchAll, decls, out, seen);
      return;
    case 'union': {
      push(out, {...base, kind: 'union', members: shape.members.length});
      // Envelope: `[index, payload]` selects the member; `-1` is the merged
      // object bag, where every object member's props may be present.
      if (isEnvelope(node)) {
        const [index, payload] = node as [number, unknown];
        const inner = [...path, 1];
        if (index >= 0 && index < shape.members.length) walk(shape.members[index], payload, inner, true, decls, out, seen);
        else if (index === -1 && isRecord(payload)) {
          for (const member of shape.members) {
            const resolved = resolveObject(member, decls);
            if (resolved) walkProps(resolved, payload, inner, true, decls, out, seen);
          }
        }
        return;
      }
      // Bare: the flat layout told the members apart natively. A bare object of
      // two or more object members is the merged bag, any member's props present.
      const objects = isRecord(node)
        ? shape.members.map((member) => resolveObject(member, decls)).filter((props) => !!props)
        : [];
      if (objects.length > 1) {
        for (const props of objects) walkProps(props, node as Record<string, unknown>, path, true, decls, out, seen);
        return;
      }
      const match = shape.members.find((member) => matches(member, node, decls));
      if (match) walk(match, node, path, true, decls, out, seen);
      return;
    }
    case 'ref': {
      const decl = decls.get(shape.name);
      if (!decl || seen.has(shape.name)) return;
      const next = new Set(seen).add(shape.name);
      switch (decl.kind) {
        case 'enum':
          return push(out, {...base, kind: 'enum', enumValues: enumValues(decl)});
        case 'type':
          return walk(decl.shape, node, path, catchAll, decls, out, next);
        // an object with declared props (an empty one admits anything, see the object arm)
        case 'interface':
        case 'class':
          push(out, {...base, kind: 'object', underCatchAll: catchAll || dataProps(decl.props) === 0});
          if (isRecord(node)) walkProps(decl.props, node, path, catchAll, decls, out, next);
          return;
        default: {
          decl satisfies never;
          return;
        }
      }
    }
    // not on the wire
    case 'regexp':
    case 'never':
    case 'symbol':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
      return;
    default: {
      shape satisfies never;
      return;
    }
  }
}

function walkProps(
  props: PropShape[],
  node: Record<string, unknown>,
  path: Array<string | number>,
  catchAll: boolean,
  decls: Map<string, Decl>,
  out: Position[],
  seen: Set<string>
): void {
  for (const prop of props) {
    if (prop.method || prop.shape.kind === 'function') continue;
    if (!Object.prototype.hasOwnProperty.call(node, prop.name)) {
      if (prop.optional)
        out.push({path: [...path, prop.name], kind: 'optional', shapeKind: 'optional', underCatchAll: catchAll, optional: true});
      continue;
    }
    walk(prop.shape, node[prop.name], [...path, prop.name], catchAll, decls, out, seen);
  }
}

/** Props that reach the wire: methods and function-typed props drop off. **/
function dataProps(props: PropShape[]): number {
  return props.filter((prop) => !prop.method && prop.shape.kind !== 'function').length;
}

function resolveObject(shape: TypeShape, decls: Map<string, Decl>): PropShape[] | null {
  switch (shape.kind) {
    case 'object':
      return shape.props;
    case 'ref': {
      const decl = decls.get(shape.name);
      if (!decl) return null;
      switch (decl.kind) {
        case 'interface':
        case 'class':
          return decl.props;
        case 'type':
          return resolveObject(decl.shape, decls);
        case 'enum':
          return null;
        default: {
          decl satisfies never;
          return null;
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
    case 'union':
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
      return null;
    default: {
      shape satisfies never;
      return null;
    }
  }
}

function enumValues(decl: Decl & {kind: 'enum'}): unknown[] {
  let auto = 0;
  return decl.members.map((member) => {
    if (member.value === undefined) return auto++;
    if (typeof member.value === 'number') auto = member.value + 1;
    return member.value;
  });
}

function isRecord(node: unknown): node is Record<string, unknown> {
  return typeof node === 'object' && node !== null && !Array.isArray(node);
}

/** Rough JSON-shape match used to pick a bare union member. **/
function matches(shape: TypeShape, node: unknown, decls: Map<string, Decl>): boolean {
  switch (shape.kind) {
    case 'string':
    case 'date':
    case 'url':
    case 'bigint':
    case 'format':
      return typeof node === 'string' || (shape.kind === 'format' && typeof node === 'number');
    case 'number':
      return typeof node === 'number';
    case 'boolean':
      return typeof node === 'boolean';
    case 'null':
      return node === null;
    case 'literal':
      return node === shape.value;
    case 'array':
    case 'tuple':
    case 'set':
    case 'map':
      return Array.isArray(node);
    case 'object':
    case 'record':
    case 'intersection':
      return isRecord(node);
    case 'ref': {
      const decl = decls.get(shape.name);
      if (!decl) return false;
      switch (decl.kind) {
        case 'enum':
          return typeof node === 'string' || typeof node === 'number';
        case 'type':
          return matches(decl.shape, node, decls);
        case 'interface':
        case 'class':
          return isRecord(node);
        default: {
          decl satisfies never;
          return false;
        }
      }
    }
    case 'undefined':
    case 'regexp':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
    case 'symbol':
    case 'union':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
      return false;
    default: {
      shape satisfies never;
      return false;
    }
  }
}

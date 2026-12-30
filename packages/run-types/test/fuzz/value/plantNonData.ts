// A mock holds only data. This puts real non-data back where the type declares it, so the encoders, validators and
// clones meet the values they drop or refuse.

import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {isObjectShape, isRestMember, isUserClass} from '../core/runTypeNodes.ts';
import {armOf, deref, holdsNoDataVisitor, keptMembers, type Resolve} from '../type/dataOnlyOracle.ts';

export interface PlantOptions {
  /** Share of the optional members of non-data left out. **/
  absent?: number;
}

/** Past this level a built value leaves its optional members out. **/
const BUILD_DEPTH = 3;
/** A required member can hold its own type, which no value fits. **/
const BUILD_LIMIT = 12;

const resolveById: Resolve = (node) => getRTUtils().getRunType(node.id as string) as RunType | undefined;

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
export function plantNonData(type: RunType, mock: () => unknown, options: PlantOptions = {}): unknown {
  const planter = new Planter(options.absent ?? 0.5);
  return isNonDataType(type) ? planter.build(type, 0) : planter.fill(type, mock());
}

class Planter {
  private readonly absent: number;

  constructor(absent: number) {
    this.absent = absent;
  }

  fill(raw: RunType | undefined, value: unknown): unknown {
    const node = deref(raw, resolveById);
    if (node?.kind === RunTypeKind.union) return this.fillUnion(node, value);
    if (!node || value === null || typeof value !== 'object') return value;
    if (Array.isArray(value)) {
      const slots = (node.children ?? []).map((slot) => deref(slot, resolveById)!);
      for (let i = 0; i < value.length; i++) {
        const slot = node.kind === RunTypeKind.tuple ? slotAt(slots, i, value.length) : node.child;
        value[i] = this.fill(slot, value[i]);
      }
      return value;
    }
    if (value instanceof Set) {
      const items = [...value];
      value.clear();
      for (const item of items) value.add(this.fill(this.argument(node, 0), item));
      return value;
    }
    if (value instanceof Map) {
      const entries = [...value];
      value.clear();
      for (const [key, item] of entries)
        value.set(this.fill(this.argument(node, 0), key), this.fill(this.argument(node, 1), item));
      return value;
    }
    if (isObjectShape(node)) this.fillObject(node, value as Record<PropertyKey, unknown>);
    return value;
  }

  private argument(node: RunType, position: number): RunType | undefined {
    return deref(node.arguments?.[position], resolveById)?.child;
  }

  private arms(union: RunType): RunType[] {
    return (union.children ?? []).flatMap((arm) => deref(arm, resolveById) ?? []);
  }

  /** An arm that holds non-data further down (`{s: symbol}`, `symbol[]`) is a real value of T that no encoder takes. **/
  private fillUnion(union: RunType, value: unknown): unknown {
    const arms = this.arms(union).filter((arm) => !arm.notSupported);
    const dropped = arms.filter((arm) => isNonDataType(arm));
    const picked = dropped.length > 0 ? Math.floor(Math.random() * arms.length) : arms.length;
    if (picked < dropped.length) return this.build(dropped[picked], 0);
    if (value === null || typeof value !== 'object') return value;
    const arm = armOf(value, union, resolveById);
    return arm ? this.fill(arm, value) : value;
  }

  private fillObject(node: RunType, record: Record<PropertyKey, unknown>): void {
    const {named, indexes, methods} = keptMembers(node, resolveById, false);
    // Before the members are planted, whose keys are declared.
    const undeclared = Object.keys(record).filter((key) => !named.has(key) && !methods.has(key));
    for (const name of methods) this.plant(record, name, {kind: RunTypeKind.function} as RunType, false);
    for (const [name, member] of named) {
      if (isNonDataType(member.child)) this.plant(record, name, member.child, Boolean(member.optional));
      else if (Object.hasOwn(record, name)) record[name] = this.fill(member.child, record[name]);
    }
    for (const index of indexes) {
      const isText = deref(index.index, resolveById)?.kind !== RunTypeKind.number;
      if (!isNonDataType(index.child)) {
        for (const key of undeclared) if (indexes.length === 1) record[key] = this.fill(index.child, record[key]);
        // Another signature could take the key, and refuse the value.
      } else if (indexes.length === 1) this.plant(record, isText ? 'planted' : 0, index.child, true);
    }
    const symbolIndex = this.symbolIndex(node);
    if (symbolIndex) this.plant(record, Symbol.for('planted'), symbolIndex.child, true);
  }

  private symbolIndex(node: RunType): RunType | undefined {
    return (node.children ?? [])
      .flatMap((member) => deref(member, resolveById) ?? [])
      .find(
        (member) => member.kind === RunTypeKind.indexSignature && deref(member.index, resolveById)?.kind === RunTypeKind.symbol
      );
  }

  private plant(record: Record<PropertyKey, unknown>, key: PropertyKey, type: RunType | undefined, optional: boolean): void {
    if (optional && Math.random() < this.absent) return;
    record[key] = this.build(type, 0);
  }

  build(raw: RunType | undefined, depth: number): unknown {
    const node = deref(raw, resolveById);
    return node && depth < BUILD_LIMIT ? this.buildVisitor(node, depth + 1) : undefined;
  }

  private buildVisitor(node: RunType, depth: number): unknown {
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
        return Promise.resolve(this.build(node.child, depth));
      case RunTypeKind.union: {
        const arms = this.arms(node);
        return this.build(arms.find((arm) => !arm.notSupported) ?? arms[0], depth);
      }
      case RunTypeKind.array:
        return Array.from({length: 1 + Math.floor(Math.random() * 3)}, () => this.build(node.child, depth));
      case RunTypeKind.tuple:
        return (node.children ?? [])
          .map((slot) => deref(slot, resolveById)!)
          .filter((slot) => !slot.optional || depth <= BUILD_DEPTH)
          .map((slot) => this.build(slot.child, depth));
      case RunTypeKind.objectLiteral:
        return this.buildObject(node, depth);
      case RunTypeKind.class:
        return this.buildClass(node, depth);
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
        return this.build(node.child, depth);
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

  private buildObject(node: RunType, depth: number): unknown {
    const record: Record<PropertyKey, unknown> = {};
    const {named, indexes, methods} = keptMembers(node, resolveById, false);
    for (const name of methods) record[name] = () => undefined;
    for (const [name, member] of named) {
      if (!member.optional || depth <= BUILD_DEPTH) record[name] = this.build(member.child, depth);
    }
    if (depth > BUILD_DEPTH) return record;
    if (indexes.length > 0) record.planted = this.build(indexes[0].child, depth);
    const symbolIndex = this.symbolIndex(node);
    if (symbolIndex) record[Symbol.for('planted')] = this.build(symbolIndex.child, depth);
    return record;
  }

  private buildClass(node: RunType, depth: number): unknown {
    if (isUserClass(node)) return this.buildObject(node, depth);
    switch (node.subKind) {
      case RunTypeSubKind.map:
        return new Map([[this.build(this.argument(node, 0), depth), this.build(this.argument(node, 1), depth)]]);
      case RunTypeSubKind.set:
        return new Set([this.build(this.argument(node, 0), depth)]);
      case RunTypeSubKind.nonSerializable:
        return bufferOf(String(node.typeName ?? node.name));
    }
    return new Date(0);
  }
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

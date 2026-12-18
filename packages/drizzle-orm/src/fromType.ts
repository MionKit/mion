/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Pure-types road: rebuilds a slim table from the reflected graph of a hand-written table type (builder calls
// ride the rtColSpec sentinel, db names the `names` member). No runtime @mionjs/run-types import: the dialects'
// tableFromType resolves the graph and this walker reads the nodes structurally.

import {isColModName} from './columns.ts';
import {RtColumnRecorder, RtEntryRecorder, sql} from './recorder.ts';
import type {AnyTableRef, BuildTableFn, ColumnShortcuts, ReflectedNode, TableFromTypeOptions} from './types.ts';
import {createRtTable} from './table.ts';
import type {RunTypeKind} from '@mionjs/run-types';

/** Every kind, local on purpose (no runtime @mionjs/run-types import here); typecheck pins it to RunTypeKind. */
export const reflectedKinds = {
  never: 0,
  any: 1,
  unknown: 2,
  void: 3,
  object: 4,
  string: 5,
  number: 6,
  boolean: 7,
  symbol: 8,
  bigint: 9,
  null: 10,
  undefined: 11,
  regexp: 12,
  literal: 13,
  templateLiteral: 14,
  property: 15,
  method: 16,
  function: 17,
  parameter: 18,
  promise: 19,
  class: 20,
  typeParameter: 21,
  enum: 22,
  union: 23,
  intersection: 24,
  array: 25,
  tuple: 26,
  tupleMember: 27,
  enumMember: 28,
  rest: 29,
  objectLiteral: 30,
  indexSignature: 31,
  propertySignature: 32,
  methodSignature: 33,
  infer: 34,
  callSignature: 35,
  ref: -1,
} as const satisfies typeof RunTypeKind;
type ReflectedKind = (typeof reflectedKinds)[keyof typeof reflectedKinds];
const KIND_LITERAL = reflectedKinds.literal;
const KIND_TUPLE = reflectedKinds.tuple;
const runtimeModMethods = new Set(['$default', '$defaultFn', '$onUpdate', '$onUpdateFn']);

function membersOf(node: ReflectedNode | undefined): ReflectedNode[] {
  return node?.children ?? [];
}
function memberNamed(node: ReflectedNode, suffix: string): ReflectedNode | undefined {
  return membersOf(node).find((member) => typeof member.name === 'string' && member.name.endsWith(suffix));
}
function plainMember(node: ReflectedNode, name: string): ReflectedNode | undefined {
  return membersOf(node).find((member) => member.name === name);
}
function fail(detail: string): never {
  throw new Error(`@mionjs/drizzle-orm tableFromType: ${detail}`);
}

/** The literal walk's front door: a node already on the path is a recursive type, which has no literal value. */
function literalValue(node: ReflectedNode, where: string, onPath: Set<ReflectedNode>): unknown {
  if (onPath.has(node)) fail(`${where}: a recursive type has no literal spelling`);
  onPath.add(node);
  const value = literalValueVisitor(node, where, onPath);
  onPath.delete(node);
  return value;
}

function literalValueVisitor(node: ReflectedNode, where: string, onPath: Set<ReflectedNode>): unknown {
  const kind = node.kind as ReflectedKind;
  switch (kind) {
    case reflectedKinds.literal:
      return node.literal;
    case reflectedKinds.undefined:
      return undefined;
    case reflectedKinds.tuple:
      return (node.children ?? []).map((member, i) => literalValue(member.child ?? member, `${where}[${i}]`, onPath));
    case reflectedKinds.objectLiteral: {
      const sqlMember = memberNamed(node, '@rtSqlTextKey');
      if (sqlMember?.child) {
        const textNode = plainMember(sqlMember.child, 'sql')?.child;
        if (textNode?.kind !== KIND_LITERAL || typeof textNode.literal !== 'string')
          fail(`${where}: the Sql carrier has no literal text`);
        const text = textNode.literal;
        return sql(Object.assign([text], {raw: [text]}) as unknown as TemplateStringsArray);
      }
      const value: Record<string, unknown> = {};
      for (const member of node.children ?? []) {
        if (typeof member.name !== 'string' || member.child === undefined) fail(`${where} carries a non-literal member`);
        value[member.name] = literalValue(member.child, `${where}.${member.name}`, onPath);
      }
      return value;
    }
    case reflectedKinds.never:
    case reflectedKinds.any:
    case reflectedKinds.unknown:
    case reflectedKinds.void:
    case reflectedKinds.object:
    case reflectedKinds.string:
    case reflectedKinds.number:
    case reflectedKinds.boolean:
    case reflectedKinds.symbol:
    case reflectedKinds.bigint:
    case reflectedKinds.null:
    case reflectedKinds.regexp:
    case reflectedKinds.templateLiteral:
    case reflectedKinds.property:
    case reflectedKinds.method:
    case reflectedKinds.function:
    case reflectedKinds.parameter:
    case reflectedKinds.promise:
    case reflectedKinds.class:
    case reflectedKinds.typeParameter:
    case reflectedKinds.enum:
    case reflectedKinds.union:
    case reflectedKinds.intersection:
    case reflectedKinds.array:
    case reflectedKinds.tupleMember:
    case reflectedKinds.enumMember:
    case reflectedKinds.rest:
    case reflectedKinds.indexSignature:
    case reflectedKinds.propertySignature:
    case reflectedKinds.methodSignature:
    case reflectedKinds.infer:
    case reflectedKinds.callSignature:
    case reflectedKinds.ref:
      return fail(`${where} is not a literal type (kind ${String(node.kind)}), only literal values can ride a column type`);
    default: {
      kind satisfies never;
      fail(`${where} is not a literal type (kind ${String(node.kind)}), only literal values can ride a column type`);
    }
  }
}

/** Call only when drizzle asks for the column: a thunked table exists only then. */
function resolveTypeRoadRef(options: TableFromTypeOptions | undefined, key: string, ref: AnyTableRef): object {
  const column = (tableDep(options, ref.table) as Record<string, object | undefined>)[ref.column];
  if (column === undefined) fail(`column "${key}" references no column "${ref.column}" in table "${ref.table}"`);
  return column;
}

function tableDep(options: TableFromTypeOptions | undefined, name: string): object | undefined {
  const dep = options?.tables?.[name];
  return typeof dep === 'function' ? (dep as () => object)() : dep;
}

/** The db names that differ from the record key, off the table's `names` member. */
function readNames(meta: ReflectedNode): Record<string, string> {
  const names: Record<string, string> = {};
  for (const member of membersOf(plainMember(meta, 'names')?.child)) {
    const value = member.child;
    if (typeof member.name !== 'string' || value?.kind !== KIND_LITERAL || typeof value.literal !== 'string')
      fail(`names.${String(member.name)} is not a string literal db name`);
    names[member.name] = value.literal;
  }
  return names;
}

/** One column: the builder call from the spec's config keys, then its modifier keys replayed in order. */
function buildColumn(
  columnNode: ReflectedNode,
  key: string,
  dbName: string | undefined,
  options: TableFromTypeOptions | undefined,
  consumedRuntime: Set<string>,
  shortcutsByFn: Readonly<Record<string, ColumnShortcuts>> | undefined
): RtColumnRecorder {
  const spec = memberNamed(columnNode, '@rtColSpecKey')?.child;
  if (!spec) fail(`column "${key}" carries no column spec, use the dialect column types (Text, Integer, ...)`);
  const fnNode = plainMember(spec, 'fn')?.child;
  const fn = fnNode?.kind === KIND_LITERAL ? fnNode.literal : undefined;
  if (typeof fn !== 'string') fail(`column "${key}" spec has no builder fn literal`);
  if (fn === 'enum' || fn === 'custom')
    fail(`column "${key}" is a ${fn} column, which needs its runtime handle: declare it with the builders`);
  const shortcuts = shortcutsByFn?.[fn];
  const configMembers = membersOf(plainMember(spec, 'config')?.child);
  const config: Record<string, unknown> = {};
  for (const member of configMembers) {
    if (typeof member.name !== 'string' || member.child === undefined) fail(`column "${key}" config has a malformed member`);
    // Modifier keys are skipped BEFORE reading a value: $type carries a type with no literal value.
    if (!isColModName(member.name) && !shortcuts?.[member.name])
      config[member.name] = literalValue(member.child, `${key}.${member.name}`, new Set());
  }
  const args: unknown[] = [];
  if (dbName !== undefined) args.push(dbName);
  if (Object.keys(config).length > 0) args.push(config);
  const recorder = new RtColumnRecorder((context) => context.ns[fn](...(args as never[])));
  for (const member of configMembers) {
    const method = member.name as string;
    const shortcut = shortcuts?.[method];
    if (shortcut) {
      const [shortcutMethod, shortcutArgs] = shortcut(
        literalValue(member.child as ReflectedNode, `${key}.${method}`, new Set()),
        configMembers.map((configMember) => configMember.name as string)
      );
      recorder.record(shortcutMethod, [...shortcutArgs]);
      continue;
    }
    if (!isColModName(method) || method === '$type') continue;
    if (runtimeModMethods.has(method)) {
      const callback = options?.runtime?.[key]?.[method as '$default'];
      if (typeof callback !== 'function')
        fail(
          `column "${key}" carries the ${method} marker, pass the callback via options: {runtime: {${key}: {${method}: () => ...}}}`
        );
      recorder.record(method, [callback]);
      consumedRuntime.add(`${key}.${method}`);
      continue;
    }
    const value = literalValue(member.child as ReflectedNode, `${key}.${method}`, new Set());
    if (method === 'references') {
      const [ref, actions] = value as [AnyTableRef, object | undefined];
      if (options?.tables?.[ref.table] === undefined)
        fail(`column "${key}" references table "${ref.table}", pass it via tableFromType options: {tables: {${ref.table}: ...}}`);
      const thunk = () => resolveTypeRoadRef(options, key, ref);
      recorder.record(method, actions === undefined ? [thunk] : [thunk, actions]);
    } else if (value === true) {
      recorder.record(method, []);
    } else if (Array.isArray(value)) {
      recorder.record(method, value);
    } else {
      fail(`column "${key}" modifier "${method}" carries neither a flag nor an args tuple`);
    }
  }
  return recorder;
}

interface EntrySpec {
  fn: string;
  args: unknown[];
  chain: Array<{method: string; args: unknown[] | true}>;
}
function readEntries(meta: ReflectedNode, tableName: string): EntrySpec[] {
  const extrasNode = plainMember(meta, 'extras')?.child;
  if (extrasNode === undefined || extrasNode.kind !== KIND_TUPLE) return [];
  return (extrasNode.children ?? []).map((rawMember, index) => {
    const specMember = memberNamed(rawMember.child ?? rawMember, '@rtEntrySpecKey');
    if (!specMember?.child) fail(`table "${tableName}" extras[${index}] carries no entry spec (use the TableEntry types)`);
    const fnNode = plainMember(specMember.child, 'fn')?.child;
    const fn = fnNode?.kind === KIND_LITERAL ? fnNode.literal : undefined;
    if (typeof fn !== 'string') fail(`table "${tableName}" extras[${index}] has no fn literal`);
    const argsNode = plainMember(specMember.child, 'args')?.child;
    const args = argsNode === undefined ? [] : (literalValue(argsNode, `extras[${index}].args`, new Set()) as unknown[]);
    const chain: EntrySpec['chain'] = membersOf(plainMember(specMember.child, 'chain')?.child).map((chainMember) => {
      const value = literalValue(chainMember.child as ReflectedNode, `extras[${index}].${String(chainMember.name)}`, new Set());
      if (value !== true && !Array.isArray(value))
        fail(`table "${tableName}" extras[${index}].${String(chainMember.name)} is neither a flag nor an args tuple`);
      return {method: chainMember.name as string, args: value as unknown[] | true};
    });
    return {fn, args, chain};
  });
}
function resolveEntryRefs(
  value: unknown,
  self: Record<string, unknown>,
  options: TableFromTypeOptions | undefined,
  where: string
): unknown {
  if (Array.isArray(value)) return value.map((item, i) => resolveEntryRefs(item, self, options, `${where}[${i}]`));
  if (value === null || typeof value !== 'object') return value;
  const record = value as Record<string, unknown>;
  const keys = Object.keys(record);
  if (keys.length === 1 && typeof record.col === 'string') {
    if (self[record.col] === undefined) fail(`${where}: no column "${record.col}" in this table`);
    return self[record.col];
  }
  if (keys.length === 2 && typeof record.col === 'string' && typeof record.table === 'string') {
    const target = tableDep(options, record.table);
    if (target === undefined) fail(`${where}: references table "${record.table}", pass it via tableFromType options`);
    return (target as Record<string, unknown>)[record.col];
  }
  if (Object.getPrototypeOf(value) !== Object.prototype) return value;
  const mapped: Record<string, unknown> = {};
  for (const [key, item] of Object.entries(record)) mapped[key] = resolveEntryRefs(item, self, options, `${where}.${key}`);
  return mapped;
}

/** Rebuild the slim table from a reflected hand-written table graph. */
export function buildRtTableFromGraph(
  graph: ReflectedNode,
  buildTable: BuildTableFn,
  options?: TableFromTypeOptions,
  expectedDialect?: string,
  shortcutsByFn?: Readonly<Record<string, ColumnShortcuts>>
): object {
  const brandMember = memberNamed(graph, '@rtTableBrand');
  if (!brandMember)
    fail('the reflected type is not a table, declare it with the dialect table type (PgTable, MysqlTable or SqliteTable)');
  const reflectedDialect = brandMember.child?.kind === KIND_LITERAL ? brandMember.child.literal : undefined;
  if (expectedDialect !== undefined && typeof reflectedDialect === 'string' && reflectedDialect !== expectedDialect) {
    fail(`the reflected type is a ${reflectedDialect} table, rebuilt through the ${expectedDialect} package`);
  }
  const nameNode = plainMember(graph, 'name')?.child;
  const tableName = nameNode?.kind === KIND_LITERAL ? nameNode.literal : undefined;
  if (typeof tableName !== 'string') fail('the table name is not a string literal');
  const columnsNode = plainMember(graph, 'columns')?.child;
  if (columnsNode?.children === undefined) fail(`table "${tableName}" has no columns record`);
  const names = readNames(graph);
  const columns: Record<string, unknown> = {};
  const consumedRuntime = new Set<string>();
  for (const columnMember of columnsNode.children) {
    const key = columnMember.name;
    if (typeof key !== 'string' || columnMember.child === undefined) continue;
    // Never keyless: drizzle caches keyless column names once per table name, so a second table with that name misses its own.
    columns[key] = buildColumn(columnMember.child, key, names[key] ?? key, options, consumedRuntime, shortcutsByFn);
  }
  for (const [key, callbacks] of Object.entries(options?.runtime ?? {})) {
    for (const [method, callback] of Object.entries(callbacks ?? {})) {
      if (callback !== undefined && !consumedRuntime.has(`${key}.${method}`)) {
        fail(`options.runtime.${key}.${method} has no matching ${method} marker on the column type (or no such column)`);
      }
    }
  }
  const entries = readEntries(graph, tableName);
  const extraConfig =
    entries.length === 0
      ? undefined
      : (self: Record<string, unknown>) =>
          entries.map((entry, index) => {
            const where = `table "${tableName}" extras[${index}]`;
            const recorder = new RtEntryRecorder(entry.fn, resolveEntryRefs(entry.args, self, options, where) as unknown[]);
            const chainable = recorder as unknown as Record<string, (...chainArgs: unknown[]) => unknown>;
            for (const {method, args} of entry.chain) {
              if (typeof chainable[method] !== 'function') fail(`${where}: unknown chain method "${method}"`);
              if (args === true) chainable[method]();
              else chainable[method](...(resolveEntryRefs(args, self, options, `${where}.${method}`) as unknown[]));
            }
            return recorder;
          });
  return createRtTable(tableName, columns, extraConfig as never, buildTable) as object;
}

// One slim table per dialect and reflected type id, so repeated calls share one materialized drizzle table.
const fromTypeTables = new Map<string, object>();

/** The dialects' tableFromType body; a call WITH options is not memoized, its callbacks or tables may differ. */
export function rtTableFromRunType(
  runType: ReflectedNode,
  buildTable: BuildTableFn,
  dialect: string,
  options?: TableFromTypeOptions,
  shortcutsByFn?: Readonly<Record<string, ColumnShortcuts>>
): object {
  if (options !== undefined) return buildRtTableFromGraph(runType, buildTable, options, dialect, shortcutsByFn);
  const cacheKey = `${dialect}:${runType.id}`;
  let slimTable = fromTypeTables.get(cacheKey);
  if (slimTable === undefined) {
    slimTable = buildRtTableFromGraph(runType, buildTable, undefined, dialect, shortcutsByFn);
    fromTypeTables.set(cacheKey, slimTable);
  }
  return slimTable;
}

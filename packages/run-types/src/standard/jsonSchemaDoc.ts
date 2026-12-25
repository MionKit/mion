// The runtime half of the `jsonSchema` (jsc) cache family: everything the converters do at runtime to
// the document the compiled entry returns (the target check, the portable strip, the encoder-strategy
// closedness stamp). ONE document serves both converter sides — the standard keywords describe the JSON
// wire, the dialect keywords annotate what that JSON becomes in JS — so `input()` and `output()` return
// the SAME document: RunTypes validates without transforming, the non-transforming shape the Standard
// Schema spec permits. `encoderStrategy` follows the same rule, an explicit caller declaration of the
// wire the paired JSON encoder produces.

import type {StandardJSONSchemaConverter, StandardJSONSchemaOptions} from './spec.ts';
import type {JsonEncoderStrategy} from '../createRTFunctions.ts';

export type JsonSchemaDocFn = () => Record<string, unknown>;

/** A JSON value inside a schema document, as the compiled `jsonSchema` entry spells it. **/
type JsonSchemaValue = string | number | boolean | null | JsonSchemaValue[] | {[key: string]: JsonSchemaValue};

/** The document a compiled `jsonSchema` entry returns. **/
export type JsonSchemaDoc = {[key: string]: JsonSchemaValue};

/** The one target this library emits; other dialects throw. **/
export const JSON_SCHEMA_TARGET = 'draft-2020-12';

/** The JS-extension rows the Go renderer can emit beside the standard vocabulary; `{portable: true}`
 *  strips exactly these. A keyword added on the Go side without a row here survives the strip and fails
 *  the doc-suite's portable assertions. **/
export const JSON_SCHEMA_DIALECT_KEYWORDS = [
  'jsType',
  'jsResolved',
  'rtFormat',
  'rtFormatParams',
  'tsIndexes',
  'tsFunction',
  'tsTemplate',
  'tsLabels',
  'tsTuple',
  'tsReadonly',
  'tsMeta',
] as const;

const DIALECT_KEY_SET = new Set<string>(JSON_SCHEMA_DIALECT_KEYWORDS); // scriptc-allow SC6001

function assertTarget(options?: StandardJSONSchemaOptions): void {
  const target = options?.target;
  if (target !== undefined && target !== JSON_SCHEMA_TARGET) {
    throw new RangeError(`mion emits '${JSON_SCHEMA_TARGET}' JSON Schema documents; target '${target}' is not supported`);
  }
}

// oxfmt-ignore
function isPortable(options?: StandardJSONSchemaOptions): boolean { // scriptc-allow SC6107
  return options?.libraryOptions?.portable === true;
}

// Closedness follows the strategy (only `clone` drops undeclared keys); no additionalProperties option may contradict it.
const ENCODER_STRATEGIES = new Set<JsonEncoderStrategy>(['clone', 'mutate', 'compact']);

/** `'compact'` throws: its wire is positional arrays, which this keyed document does not describe. **/
// oxfmt-ignore
function encoderStrategyOf(options?: StandardJSONSchemaOptions): JsonEncoderStrategy | undefined { // scriptc-allow SC6107
  const raw = options?.libraryOptions?.encoderStrategy;
  if (raw === undefined) return undefined;
  if (!ENCODER_STRATEGIES.has(raw as JsonEncoderStrategy)) {
    const shown = typeof raw === 'string' ? `'${raw}'` : `a ${typeof raw}`;
    throw new RangeError(`unknown encoderStrategy ${shown} (expected 'clone' | 'mutate')`);
  }
  if (raw === 'compact') {
    throw new RangeError(
      "the 'compact' wire is positional arrays, which this keyed document does not describe; no JSON Schema is emitted for it"
    );
  }
  return raw as JsonEncoderStrategy;
}

// Keys whose values are JSON DATA, not subschemas: a literal value could look like an object schema.
const VALUE_POSITION_KEYS = new Set(['const', 'enum', 'default', 'examples', 'rtFormatParams']);

// Keys holding a map from a name to a schema, where a name like `const` is no keyword.
const NAME_MAP_KEYS = new Set(['properties', 'patternProperties', '$defs']);

/** Rebuilds one schema node with its subschemas mapped, `null` for a value that is no node. **/
// oxfmt-ignore
function mapSubschemas(value: unknown, mapOne: (child: unknown) => unknown, dropped?: Set<string>): Record<string, unknown> | null { // scriptc-allow SC6107
  if (value === null || typeof value !== 'object') return null;
  const out: Record<string, unknown> = {};
  for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
    if (dropped?.has(key)) continue;
    if (VALUE_POSITION_KEYS.has(key)) {
      out[key] = child;
    } else if (NAME_MAP_KEYS.has(key)) {
      const schemas: Record<string, unknown> = {};
      for (const [name, schema] of Object.entries(child as Record<string, unknown>)) schemas[name] = mapOne(schema);
      out[key] = schemas;
    } else {
      out[key] = mapOne(child);
    }
  }
  return out;
}

type SchemaNode = Record<string, unknown>;

/** What the clone encoder writes past the declared keys of a node, read by `closeNode`. **/
type ClosePlan = {
  root: SchemaNode;
  /** Nodes left open: another schema checks the same value, or the encoder keeps every key. **/
  open: Set<unknown>;
  /** The keys the other members of its union add to a node. **/
  siblingKeys: Map<unknown, string[]>;
};

/** Reads one node and what it holds. `shared`: another schema checks the same value, so neither can refuse a key. **/
// oxfmt-ignore
function planNode(value: unknown, shared: boolean, plan: ClosePlan): void { // scriptc-allow SC6107
  if (Array.isArray(value)) {
    for (let i = 0; i < value.length; i++) planNode(value[i], shared, plan);
    return;
  }
  if (value === null || typeof value !== 'object') return;
  const node = value as SchemaNode;
  if (shared) {
    if (plan.open.has(node)) return;
    plan.open.add(node);
    if (typeof node.$ref === 'string') planNode(followRef(node, plan.root), true, plan);
  }
  if (Array.isArray(node.anyOf)) planUnion(node, plan);
  for (const [key, child] of Object.entries(node)) {
    if (VALUE_POSITION_KEYS.has(key)) continue;
    const childShared = shared || key === 'contains' || key === 'allOf' || (key === 'patternProperties' && !isOneIndexSignature(node));
    if (NAME_MAP_KEYS.has(key)) planNode(Object.values(child as SchemaNode), childShared, plan);
    else planNode(child, childShared, plan);
  }
}

/** One index signature alone: its keys meet no other schema. **/
// oxfmt-ignore
function isOneIndexSignature(node: SchemaNode): boolean { // scriptc-allow SC6107
  const indexes = node.tsIndexes as unknown[] | undefined;
  return indexes?.length === 1 && Object.keys(node.patternProperties as SchemaNode).length === 1;
}

/** The clone encoder writes a union of objects with the keys of all its members, whichever one the value matches. **/
// oxfmt-ignore
function planUnion(node: SchemaNode, plan: ClosePlan): void { // scriptc-allow SC6107
  const writesPairs = node.jsType === 'union';
  const arms = node.anyOf as SchemaNode[];
  const objects: SchemaNode[] = [];
  let keepsEveryKey = false;
  for (let i = 0; i < arms.length; i++) {
    const arm = followRef(arms[i], plan.root);
    const pair = writesPairs ? pairOf(arm) : undefined;
    const payload = followRef(pair ? pair.payload : arm, plan.root);
    if (keepsUndeclaredKeys(payload)) keepsEveryKey = true;
    if (pair && pair.index !== MERGED_OBJECT_INDEX) continue;
    const members = pair && Array.isArray(payload.anyOf) ? (payload.anyOf as SchemaNode[]) : [payload];
    for (let j = 0; j < members.length; j++) {
      const member = followRef(members[j], plan.root);
      if (member.type !== 'object') continue;
      if (keepsUndeclaredKeys(member)) keepsEveryKey = true;
      objects.push(member);
    }
  }
  const keys: string[] = [];
  for (const member of objects) keys.push(...Object.keys(member.properties ?? {}));
  for (const member of objects) {
    if (keepsEveryKey) plan.open.add(member);
    else plan.siblingKeys.set(member, [...(plan.siblingKeys.get(member) ?? []), ...keys]);
  }
}

// The index a pair-writing union gives its object members, written as one object.
const MERGED_OBJECT_INDEX = -1;

/** The two halves of an `[index, value]` arm. **/
// oxfmt-ignore
function pairOf(arm: SchemaNode): {index: unknown; payload: SchemaNode} | undefined { // scriptc-allow SC6107
  const slots = arm.prefixItems as SchemaNode[] | undefined;
  if (slots?.length !== 2 || !('const' in slots[0])) return undefined;
  return {index: slots[0].const, payload: slots[1]};
}

// oxfmt-ignore
function keepsUndeclaredKeys(member: SchemaNode): boolean { // scriptc-allow SC6107
  return 'patternProperties' in member || Boolean(member.additionalProperties);
}

// oxfmt-ignore
function followRef(arm: SchemaNode, root: SchemaNode): SchemaNode { // scriptc-allow SC6107
  if (typeof arm.$ref !== 'string') return arm;
  if (arm.$ref === '#') return root;
  const defs = root.$defs as Record<string, SchemaNode>;
  return defs[arm.$ref.slice('#/$defs/'.length)];
}

/** Closes a KEYED object node over the keys the clone encoder writes. One with an index signature, key patterns or no
 *  `properties` is left alone. **/
// oxfmt-ignore
function closeNode(value: unknown, plan: ClosePlan): unknown { // scriptc-allow SC6107
  if (Array.isArray(value)) return value.map((item) => closeNode(item, plan));
  const out = mapSubschemas(value, (child) => closeNode(child, plan));
  if (!out) return value;
  if (plan.open.has(value) || out.type !== 'object' || !out.properties) return out;
  if ('additionalProperties' in out || 'patternProperties' in out) return out;
  const names = Object.keys(out.properties);
  const allNames = [...new Set([...names, ...(plan.siblingKeys.get(value) ?? [])])].sort();
  if (allNames.length === names.length) return {...out, additionalProperties: false};
  const allowed = {enum: allNames};
  return {...out, propertyNames: 'propertyNames' in out ? {allOf: [out.propertyNames, allowed]} : allowed};
}

function closeDeclaredObjects(doc: Record<string, unknown>): Record<string, unknown> {
  const plan: ClosePlan = {root: doc, open: new Set(), siblingKeys: new Map()};
  planNode(doc, false, plan);
  return closeNode(doc, plan) as Record<string, unknown>;
}

/** Deep-strips the dialect keywords, returning plain 2020-12. A node left empty reads as `{}`, any value. **/
// oxfmt-ignore
export function stripDialect(value: unknown): unknown { // scriptc-allow SC6107
  if (Array.isArray(value)) return value.map(stripDialect);
  return mapSubschemas(value, stripDialect, DIALECT_KEY_SET) ?? value;
}

/** Both sides return the same document (see the module doc). **/
export function buildJsonSchemaConverter(docFn: JsonSchemaDocFn): StandardJSONSchemaConverter {
  const read = (options?: StandardJSONSchemaOptions): Record<string, unknown> => {
    assertTarget(options);
    let doc = docFn();
    // The stamp runs BEFORE the portable strip: additionalProperties is standard vocabulary, so a
    // portable closed document keeps it.
    const strategy = encoderStrategyOf(options);
    if (strategy === 'clone') {
      doc = closeDeclaredObjects(doc);
    }
    return isPortable(options) ? (stripDialect(doc) as Record<string, unknown>) : doc;
  };
  return {input: read, output: read};
}

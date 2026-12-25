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
    if (VALUE_POSITION_KEYS.has(key)) out[key] = child;
    else if (NAME_MAP_KEYS.has(key)) out[key] = mapNames(child as Record<string, unknown>, mapOne);
    else out[key] = mapOne(child);
  }
  return out;
}

function mapNames(schemas: Record<string, unknown>, mapOne: (child: unknown) => unknown): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [name, schema] of Object.entries(schemas)) out[name] = mapOne(schema);
  return out;
}

/** The keys a union member's siblings add to it, `null` when a sibling keeps every key. **/
type SiblingKeys = Map<unknown, string[] | null>; // scriptc-allow SC6107

/** The clone encoder writes a union of objects with the keys of all its members, whichever one the value matches. **/
// oxfmt-ignore
function collectSiblingKeys(value: unknown, root: Record<string, unknown>, siblingKeys: SiblingKeys): void { // scriptc-allow SC6107
  if (Array.isArray(value)) {
    for (const item of value) collectSiblingKeys(item, root, siblingKeys);
    return;
  }
  const node = mapSubschemas(value, (child) => {
    collectSiblingKeys(child, root, siblingKeys);
    return child;
  });
  if (!node || !Array.isArray(node.anyOf)) return;
  const arms = node.anyOf.map((arm) => unwrapPair(followRef(arm, root)));
  const members = arms.flatMap(({index, payload}) => {
    if (index === undefined) return [payload];
    return index === MERGED_OBJECT_INDEX ? ((payload.anyOf as Record<string, unknown>[] | undefined) ?? [payload]) : [];
  });
  const objects = members.map((member) => followRef(member, root)).filter((member) => member.type === 'object');
  const keepsEveryKey = arms.some(({payload}) => keepsUndeclaredKeys(followRef(payload, root))) || objects.some(keepsUndeclaredKeys);
  if (objects.length < 2 && !keepsEveryKey) return;
  const keys = objects.flatMap((member) => Object.keys(member.properties ?? {}));
  for (const member of objects) {
    const known = siblingKeys.get(member);
    siblingKeys.set(member, keepsEveryKey || known === null ? null : [...(known ?? []), ...keys]);
  }
}

// The index a pair-writing union gives its object members, written as one object.
const MERGED_OBJECT_INDEX = -1;

/** An `[index, value]` arm as its two halves, any other arm as the payload. **/
// oxfmt-ignore
function unwrapPair(arm: Record<string, unknown>): {index?: unknown; payload: Record<string, unknown>} { // scriptc-allow SC6107
  const slots = arm.prefixItems as Record<string, unknown>[] | undefined;
  if (slots?.length !== 2 || !('const' in slots[0])) return {payload: arm};
  return {index: slots[0].const, payload: slots[1]};
}

// oxfmt-ignore
function keepsUndeclaredKeys(member: Record<string, unknown>): boolean { // scriptc-allow SC6107
  return 'patternProperties' in member || Boolean(member.additionalProperties);
}

// oxfmt-ignore
function followRef(arm: Record<string, unknown>, root: Record<string, unknown>): Record<string, unknown> { // scriptc-allow SC6107
  if (typeof arm.$ref !== 'string') return arm;
  if (arm.$ref === '#') return root;
  const defs = root.$defs as Record<string, Record<string, unknown>>;
  return defs[arm.$ref.slice('#/$defs/'.length)];
}

/** Stamps every KEYED object node with the keys the clone encoder writes: `additionalProperties: false`, or the names
 *  the other members of its union add. A node with an index signature, key patterns or no `properties` is left alone. **/
export function closeDeclaredObjects(doc: Record<string, unknown>): Record<string, unknown> {
  const siblingKeys: SiblingKeys = new Map();
  collectSiblingKeys(doc, doc, siblingKeys);
  const close = (value: unknown): unknown => {
    if (Array.isArray(value)) return value.map(close);
    const out = mapSubschemas(value, close);
    if (!out) return value;
    if (out.type !== 'object' || !out.properties || 'additionalProperties' in out || 'patternProperties' in out) return out;
    const extraKeys = siblingKeys.get(value);
    if (extraKeys === null) return out;
    const names = Object.keys(out.properties);
    const allNames = [...new Set([...names, ...(extraKeys ?? [])])].sort();
    if (allNames.length === names.length) return {...out, additionalProperties: false};
    const allowed = {enum: allNames};
    return {...out, propertyNames: 'propertyNames' in out ? {allOf: [out.propertyNames, allowed]} : allowed};
  };
  return close(doc) as Record<string, unknown>;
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

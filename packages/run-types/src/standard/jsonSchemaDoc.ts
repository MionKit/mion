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
export type JsonSchemaValue = string | number | boolean | null | JsonSchemaValue[] | {[key: string]: JsonSchemaValue};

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

// Keys whose values are JSON DATA, not subschemas: the closedness walk must not descend into them, as a
// literal value could coincidentally look like an object schema. `tsMeta` is NOT here, its halves are real schemas.
const VALUE_POSITION_KEYS = new Set(['const', 'enum', 'default', 'examples', 'rtFormatParams']);

/** Deep-stamps `additionalProperties: false` onto every KEYED object node. Records (whose
 *  `additionalProperties` carries the index schema) and the bare `object` keyword are left alone:
 *  closing a node with no `properties` would read as "no keys at all". **/
// oxfmt-ignore
export function closeDeclaredObjects(value: unknown): unknown { // scriptc-allow SC6107
  if (Array.isArray(value)) return value.map(closeDeclaredObjects);
  if (value === null || typeof value !== 'object') return value;
  const node = value as Record<string, unknown>;
  const out: Record<string, unknown> = {};
  for (const [key, child] of Object.entries(node)) {
    out[key] = VALUE_POSITION_KEYS.has(key) ? child : closeDeclaredObjects(child);
  }
  const declaredProperties = out.properties;
  if (
    out.type === 'object' &&
    declaredProperties !== null &&
    typeof declaredProperties === 'object' &&
    !('additionalProperties' in out)
  ) {
    out.additionalProperties = false;
  }
  return out;
}

/** Deep-strips the dialect keywords, returning plain 2020-12. A `tsMeta` node collapses to its stripped
 *  base (the metadata halves are annotation-only), and a node left empty reads as `{}`, any value. **/
// oxfmt-ignore
export function stripDialect(value: unknown): unknown { // scriptc-allow SC6107
  if (Array.isArray(value)) return value.map(stripDialect);
  if (value === null || typeof value !== 'object') return value;
  const node = value as Record<string, unknown>;
  const meta = node.tsMeta;
  if (meta !== null && typeof meta === 'object' && 'base' in (meta as object)) {
    return stripDialect((meta as {base: unknown}).base);
  }
  const out: Record<string, unknown> = {};
  for (const [key, child] of Object.entries(node)) {
    if (DIALECT_KEY_SET.has(key)) continue;
    out[key] = stripDialect(child);
  }
  return out;
}

/** Both sides return the same document (see the module doc). **/
export function buildJsonSchemaConverter(docFn: JsonSchemaDocFn): StandardJSONSchemaConverter {
  const read = (options?: StandardJSONSchemaOptions): Record<string, unknown> => {
    assertTarget(options);
    let doc: unknown = docFn();
    // The stamp runs BEFORE the portable strip: additionalProperties is standard vocabulary, so a
    // portable closed document keeps it.
    const strategy = encoderStrategyOf(options);
    if (strategy === 'clone') {
      doc = closeDeclaredObjects(doc);
    }
    if (isPortable(options)) doc = stripDialect(doc);
    return doc as Record<string, unknown>;
  };
  return {input: read, output: read};
}

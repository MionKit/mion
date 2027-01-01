// Union documents describe the ENCODER'S wire: each member as it writes itself, and the `[index, value]` pair only for
// a member colliding with another on its JSON kind (`Date | string`). These tests close the loop at runtime: a small
// structural validator interprets the emitted document and must ACCEPT everything the real encoder produces and
// REJECT the other spelling. The document, the encoder and the decoder therefore speak one wire.

import {describe, test, expect} from 'vitest';
import {createJsonSchemaFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';

// ── A tiny structural validator over the keyword subset the renderer emits ──
// (type / const / enum / properties / required / additionalProperties:false /
// prefixItems / items / minItems / anyOf / pattern / $ref). Dialect
// keywords (jsType, rtFormat, …) are annotations and are ignored, exactly as
// the standard prescribes for unknown keywords.
type Doc = Record<string, unknown>;

function docAccepts(doc: unknown, value: unknown, root: Doc): boolean {
  if (doc === null || typeof doc !== 'object') return true;
  const node = doc as Doc;
  const ref = node.$ref;
  if (typeof ref === 'string') {
    if (ref === '#') return docAccepts(root, value, root);
    const defs = root.$defs as Record<string, unknown> | undefined;
    const key = ref.replace('#/$defs/', '');
    return defs && key in defs ? docAccepts(defs[key], value, root) : true;
  }
  if (node.anyOf) return (node.anyOf as unknown[]).some((arm) => docAccepts(arm, value, root));
  if ('const' in node && JSON.stringify(node.const) !== JSON.stringify(value)) return false;
  if (node.enum && !(node.enum as unknown[]).some((entry) => JSON.stringify(entry) === JSON.stringify(value))) return false;
  const types = Array.isArray(node.type) ? (node.type as string[]) : typeof node.type === 'string' ? [node.type] : [];
  if (types.length > 0) {
    const actual = Array.isArray(value) ? 'array' : value === null ? 'null' : typeof value === 'number' ? 'number' : typeof value;
    if (!types.includes(actual)) return false;
  }
  if (typeof node.pattern === 'string' && typeof value === 'string' && !new RegExp(node.pattern).test(value)) return false;
  if (Array.isArray(value)) {
    const prefix = (node.prefixItems as unknown[] | undefined) ?? [];
    if (typeof node.minItems === 'number' && value.length < node.minItems) return false;
    for (let i = 0; i < value.length; i++) {
      if (i < prefix.length) {
        if (!docAccepts(prefix[i], value[i], root)) return false;
      } else if (node.items === false) {
        return false;
      } else if (node.items !== undefined && !docAccepts(node.items, value[i], root)) {
        return false;
      }
    }
  } else if (value !== null && typeof value === 'object') {
    const properties = (node.properties as Record<string, unknown> | undefined) ?? {};
    for (const requiredKey of (node.required as string[] | undefined) ?? []) {
      if (!(requiredKey in (value as Doc))) return false;
    }
    for (const [key, child] of Object.entries(value as Doc)) {
      if (key in properties) {
        if (!docAccepts(properties[key], child, root)) return false;
      } else if (node.additionalProperties === false) {
        return false;
      } else if (node.additionalProperties !== undefined && !docAccepts(node.additionalProperties, child, root)) {
        return false;
      }
    }
  }
  return true;
}

function encodeAndCheck<T>(doc: Doc, encode: (v: T) => string | undefined, value: T): unknown {
  const wire = encode(value);
  if (wire === undefined) throw new Error('unexpected undefined wire document');
  const parsed = JSON.parse(wire) as unknown;
  expect(docAccepts(doc, parsed, doc), `document must accept the encoder's wire: ${wire}`).toBe(true);
  return parsed;
}

interface Stamp {
  at: Date | string;
}

type ShapeUnion = {kind: 'circle'; r: Date} | {kind: 'square'; n: bigint};
interface Holder {
  shape: ShapeUnion;
}

type Merged = {a: string} | {a: bigint; s: string};

describe('union documents describe the encoder wire', () => {
  const placed = new Date('2026-02-03T04:05:06.789Z');

  test('a colliding union document pairs every member', () => {
    const doc = createJsonSchemaFn<Stamp>()();
    const at = (doc.properties as Record<string, Doc>).at;
    expect(at.jsType).toBe('union');
    const pairs = at.anyOf as Doc[];
    for (const pair of pairs) {
      expect(pair.type).toBe('array');
      expect((pair.prefixItems as Doc[])[0]).toHaveProperty('const');
      expect(pair.minItems).toBe(2);
      expect(pair.items).toBe(false);
    }
    expect(pairs.map((pair) => (pair.prefixItems as Doc[])[1].jsType ?? (pair.prefixItems as Doc[])[1].type)).toEqual(
      expect.arrayContaining(['Date', 'string'])
    );
  });

  test('the encoder output validates against the document, both members', () => {
    const doc = createJsonSchemaFn<Stamp>()();
    const encode = createJsonEncoderFn<Stamp>();
    encodeAndCheck(doc, encode, {at: placed});
    encodeAndCheck(doc, encode, {at: 'plain text'});
  });

  // The member with more properties is tried first, the numbers follow the type id: two orders, not to be mixed up.
  test('a shared property is numbered apart from the order its types are tried in', () => {
    const doc = createJsonSchemaFn<Merged>()();
    const encode = createJsonEncoderFn<Merged>();
    const compact = createJsonEncoderFn<Merged>(undefined, {strategy: 'compact'});
    for (const [make, json, slots] of [
      [() => ({a: 'x'}), '{"a":[0,"x"]}', '[[0,"x"],0]'],
      [() => ({a: 1n, s: 'y'}), '{"a":[1,"1"],"s":"y"}', '[[1,"1"],"y"]'],
    ] as [() => Merged, string, string][]) {
      expect(encodeAndCheck(doc, encode, make())).toEqual(JSON.parse(json));
      expect(compact(make())).toBe(slots);
      expect(createJsonDecoderFn<Merged>()(json)).toEqual(make());
      expect(createJsonDecoderFn<Merged>(undefined, {strategy: 'mutate'})(json)).toEqual(make());
      expect(createJsonDecoderFn<Merged>(undefined, {strategy: 'compact'})(slots)).toEqual(make());
    }
  });

  test('the in-place encoder numbers a shared property as the clone encoder does', () => {
    const mutate = createJsonEncoderFn<Merged>(undefined, {strategy: 'mutate'});
    expect(mutate({a: 'x'})).toBe('{"a":[0,"x"]}');
    expect(mutate({a: 1n, s: 'y'})).toBe('{"a":[1,"1"],"s":"y"}');
  });

  test('a bare member of a colliding union is rejected', () => {
    const doc = createJsonSchemaFn<Stamp>()();
    const dateIndex = (JSON.parse(createJsonEncoderFn<Stamp>()({at: placed})!) as {at: [number, string]}).at[0];
    expect(docAccepts(doc, {at: 'plain text'}, doc)).toBe(false);
    expect(docAccepts(doc, {at: placed.toISOString()}, doc)).toBe(false);
    expect(docAccepts(doc, {at: [dateIndex === 0 ? 1 : 0, 'plain text']}, doc)).toBe(true);
    expect(docAccepts(doc, {at: [dateIndex, 'not a date']}, doc)).toBe(true); // the document checks format, not content
    expect(docAccepts(doc, {at: 5}, doc)).toBe(false);
  });

  test('an object-member union writes its members bare', () => {
    const doc = createJsonSchemaFn<Holder>()();
    const encode = createJsonEncoderFn<Holder>();
    const circle = encodeAndCheck(doc, encode, {shape: {kind: 'circle', r: placed}}) as {shape: {kind: string}};
    expect(circle.shape.kind).toBe('circle');
    encodeAndCheck(doc, encode, {shape: {kind: 'square', n: 42n}});
    // The `[-1, object]` pair is not the wire.
    expect(docAccepts(doc, {shape: [-1, {kind: 'circle', r: '2026-02-03T04:05:06.789Z'}]}, doc)).toBe(false);
  });

  test('a top-level colliding union document matches the root encoder', () => {
    const doc = createJsonSchemaFn<Date | string>()();
    expect(doc.jsType).toBe('union');
    const encode = createJsonEncoderFn<Date | string>();
    encodeAndCheck(doc, encode, placed);
    encodeAndCheck(doc, encode, 'hello');
  });

  test('raw unions stay natural on the wire and in the document', () => {
    interface Toggle {
      state: 'on' | 'off';
      level: number | null;
    }
    const doc = createJsonSchemaFn<Toggle>()();
    const properties = doc.properties as Record<string, Doc>;
    expect(properties.state).toEqual({enum: ['off', 'on']});
    expect(properties.state.jsType).toBeUndefined();
    const encode = createJsonEncoderFn<Toggle>();
    encodeAndCheck(doc, encode, {state: 'on', level: null});
    encodeAndCheck(doc, encode, {state: 'off', level: 3});
  });

  test('reflection form emits the same union document as the static form', () => {
    const stamp: Stamp = {at: placed};
    expect(createJsonSchemaFn(stamp)()).toEqual(createJsonSchemaFn<Stamp>()());
  });

  test('a bigint beside a boolean writes bare and its digit string validates', () => {
    const doc = createJsonSchemaFn<bigint | boolean>()();
    const encode = createJsonEncoderFn<bigint | boolean>();
    expect(encodeAndCheck(doc, encode, 485n)).toBe('485');
    encodeAndCheck(doc, encode, true);
    expect(docAccepts(doc, [0, '485'], doc)).toBe(false);
  });
});

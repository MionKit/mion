// PROTOTYPE TEST (investigation: docs/investigations/json-schema/) — derived
// JSON Schema OUTPUT from reflected types, through the REAL pipeline: types are
// reflected by the Go resolver, `getRunType<T>()` returns the knotted graph, and
// the walker in jsonSchemaOutput.proto.ts emits draft 2020-12 documents.
//
// Covers: required/optional inversion, formats → keywords, wire projections
// (Date / bigint / Map / Set), tuples via prefixItems, unions, records, enums,
// non-data drop-vs-throw (DataOnly discipline), and recursion via $defs/$ref.

import {describe, expect, it} from 'vitest';
import {getRunTypeId} from '@mionjs/run-types';
import {getRunType} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
// Side-effect import: registers format mock fns (unrelated here) AND keeps the
// formats module in the runtime graph like real format-using apps have it.
import '@mionjs/run-types/formats';
import {runTypeToJsonSchema} from './jsonSchemaOutput.proto.ts';
import type {RunType} from '../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../../src/go-generated/runTypeKind.generated.ts';
import {expectKindRows, kindFixture, rtNode} from '../util/kindRows.ts';

interface Address {
  street: string;
  city?: string;
}
interface User {
  readonly id: TF.UUIDv4;
  name: TF.String<{minLength: 2; maxLength: 50}>;
  age: TF.Number<{integer: true; min: 0; max: 130}>;
  email?: TF.Email;
  tags: string[];
  address: Address;
}

describe('jsonSchema output — objects, formats, required/optional inversion', () => {
  it('emits the full user document with format keywords', () => {
    const {schema, warnings} = runTypeToJsonSchema(getRunType<User>());

    expect(schema.$schema).toBe('https://json-schema.org/draft/2020-12/schema');
    expect(schema.type).toBe('object');
    // Property-level `?` inverted into the object-level required array.
    expect([...(schema.required as string[])].sort()).toEqual(['address', 'age', 'id', 'name', 'tags']);

    const properties = schema.properties as Record<string, Record<string, unknown>>;
    expect(properties.id).toEqual(
      expect.objectContaining({type: 'string', format: 'uuid', readOnly: true, pattern: expect.stringContaining('-4')})
    );
    expect(properties.name).toEqual(expect.objectContaining({type: 'string', minLength: 2, maxLength: 50}));
    expect(properties.age).toEqual(expect.objectContaining({type: 'integer', minimum: 0, maximum: 130}));
    expect(properties.email).toEqual(expect.objectContaining({type: 'string', format: 'email', minLength: 7, maxLength: 254}));
    expect(properties.tags).toEqual({type: 'array', items: {type: 'string'}});
    expect(properties.address).toEqual(
      expect.objectContaining({
        type: 'object',
        properties: {street: {type: 'string'}, city: {type: 'string'}},
        required: ['street'],
      })
    );
    // The built-in EMAIL pattern is flagless, so it transfers verbatim as a
    // hard `pattern` twin next to the (annotation-only) `format` keyword —
    // exactly the "emit both when cheap" policy from the phase-1 mapping.
    expect(typeof properties.email.pattern).toBe('string');
    expect(warnings.some((warning) => warning.includes('pattern.flags'))).toBe(false);
  });

  it('supports both getRunTypeId call shapes and both getRunType shapes (marker rule)', () => {
    // Static form: caller supplies T.
    const staticId = getRunTypeId<Address>();
    // Reflection form: T inferred from the value.
    const address: Address = {street: 'Main St 1', city: 'Sevilla'};
    const reflectedId = getRunTypeId(address);
    expect(reflectedId).toBe(staticId);

    const fromStatic = runTypeToJsonSchema(getRunType<Address>()).schema;
    const fromValue = runTypeToJsonSchema(getRunType(address)).schema;
    expect(fromValue).toEqual(fromStatic);
  });
});

describe('jsonSchema output — literals, enums, unions, records', () => {
  it('maps literal types to const', () => {
    const {schema} = runTypeToJsonSchema(getRunType<'active'>());
    expect(schema.const).toBe('active');
  });

  it('maps TS enums to enum values (names become annotations at best)', () => {
    enum Color {
      Red,
      Green,
      Blue,
    }
    const {schema} = runTypeToJsonSchema(getRunType<Color>());
    expect(schema.enum).toEqual([0, 1, 2]);
  });

  it('maps unions to anyOf and nullable unions with a null arm', () => {
    const {schema} = runTypeToJsonSchema(getRunType<string | number>());
    expect(schema.anyOf).toEqual([{type: 'string'}, {type: 'number'}]);

    const nullable = runTypeToJsonSchema(getRunType<string | null>()).schema;
    expect(nullable.anyOf).toEqual(expect.arrayContaining([{type: 'string'}, {type: 'null'}]));
  });

  it('maps literal unions to anyOf of consts', () => {
    const {schema} = runTypeToJsonSchema(getRunType<'a' | 'b'>());
    expect(schema.anyOf).toEqual(expect.arrayContaining([{const: 'a'}, {const: 'b'}]));
  });

  it('maps records to additionalProperties', () => {
    const {schema} = runTypeToJsonSchema(getRunType<Record<string, number>>());
    expect(schema).toEqual(expect.objectContaining({type: 'object', additionalProperties: {type: 'number'}}));
  });
});

describe('jsonSchema output — tuples', () => {
  it('emits prefixItems with min/maxItems for fixed tuples', () => {
    const {schema} = runTypeToJsonSchema(getRunType<[string, number]>());
    expect(schema).toEqual(
      expect.objectContaining({
        type: 'array',
        prefixItems: [{type: 'string'}, {type: 'number'}],
        minItems: 2,
        maxItems: 2,
        items: false,
      })
    );
  });

  it('a tuple is fixed length: an optional admits the absent markers, a rest is one array slot', () => {
    const optional = runTypeToJsonSchema(getRunType<[string, number?]>()).schema;
    expect(optional.prefixItems).toEqual([{type: 'string'}, {anyOf: [{type: 'number'}, {enum: [0, null, false]}]}]);
    expect(optional.minItems).toBe(2);
    expect(optional.maxItems).toBe(2);

    const rest = runTypeToJsonSchema(getRunType<[number, ...string[]]>()).schema;
    expect(rest.prefixItems).toEqual([{type: 'number'}, {type: 'array', items: {type: 'string'}}]);
    expect(rest.items).toBe(false);
    expect(rest.maxItems).toBe(2);
  });
});

describe('jsonSchema output — wire projections (Date, bigint, Map, Set)', () => {
  it('emits Date as the ISO wire string', () => {
    const {schema} = runTypeToJsonSchema(getRunType<{createdAt: Date}>());
    const properties = schema.properties as Record<string, unknown>;
    expect(properties.createdAt).toEqual({type: 'string', format: 'date-time'});
  });

  it('emits bigint as the digit-string wire form', () => {
    const {schema} = runTypeToJsonSchema(getRunType<{balance: bigint}>());
    const properties = schema.properties as Record<string, unknown>;
    expect(properties.balance).toEqual(expect.objectContaining({type: 'string', pattern: '^-?[0-9]+$'}));
  });

  it('throws on Map/Set by default (the DataOnly instinct)', () => {
    const mapNode = getRunType<Map<string, number>>();
    expect(() => runTypeToJsonSchema(mapNode)).toThrow(/Map has no canonical JSON Schema form/);
  });

  it("emits the RunTypes wire shape under {mapSet: 'wire'}", () => {
    const mapSchema = runTypeToJsonSchema(getRunType<Map<string, number>>(), {mapSet: 'wire'}).schema;
    expect(mapSchema).toEqual(
      expect.objectContaining({
        type: 'array',
        items: {type: 'array', prefixItems: [{type: 'string'}, {type: 'number'}], items: false, minItems: 2},
      })
    );

    const setSchema = runTypeToJsonSchema(getRunType<Set<string>>(), {mapSet: 'wire'}).schema;
    expect(setSchema).toEqual(expect.objectContaining({type: 'array', items: {type: 'string'}, uniqueItems: true}));
  });
});

describe('jsonSchema output — non-data kinds (drop at property, throw at propagating)', () => {
  it('drops function/symbol properties with warnings, keeps the data shape', () => {
    interface WithNonData {
      name: string;
      callback: () => void;
      token: symbol;
    }
    const {schema, warnings} = runTypeToJsonSchema(getRunType<WithNonData>());
    const properties = schema.properties as Record<string, unknown>;
    expect(Object.keys(properties)).toEqual(['name']);
    expect(schema.required).toEqual(['name']);
    // `callback: () => void` reflects as a methodSignature (checker view), the
    // symbol prop drops via the DataOnly projection — one 'not data' warning each.
    expect(warnings.filter((warning) => warning.includes('not data')).length).toBe(2);
  });

  it('throws for non-data kinds at propagating positions', () => {
    expect(() => runTypeToJsonSchema(getRunType<symbol>())).toThrow(/not data/);
    expect(() => runTypeToJsonSchema(getRunType<Array<() => void>>())).toThrow(/no JSON representation/);
  });
});

describe('jsonSchema output — recursion via $defs/$ref', () => {
  interface TreeNode {
    value: string;
    children?: TreeNode[];
  }

  it('hoists circular nodes into $defs and references them', () => {
    const {schema} = runTypeToJsonSchema(getRunType<TreeNode>());
    // The root itself is the circular node: emitted as a $ref into $defs.
    const ref = schema.$ref as string;
    expect(ref).toMatch(/^#\/\$defs\//);
    const defs = schema.$defs as Record<string, Record<string, unknown>>;
    const entry = defs[ref.replace('#/$defs/', '')];
    expect(entry.type).toBe('object');
    const properties = entry.properties as Record<string, Record<string, unknown>>;
    expect(properties.value).toEqual({type: 'string'});
    expect((properties.children as {items: {$ref: string}}).items.$ref).toBe(ref);
  });
});

// The prototype's own unit rows over hand-built nodes, not a feature check over real types.
describe('jsonSchemaVisitor every kind has a row', () => {
  const bodyOf = (rt: RunType): Record<string, unknown> => {
    const {$schema: _, ...body} = runTypeToJsonSchema(rt).schema;
    return body;
  };
  const stringSchema = {type: 'string'};
  it('answers every kind at the root: a schema for data, a refusal naming why for the rest', () => {
    expectKindRows<Record<string, unknown>>(
      [
        {kinds: ['any', 'unknown'], is: {}},
        {kinds: ['string', 'templateLiteral'], is: stringSchema},
        {kinds: ['number'], is: {type: 'number'}},
        {kinds: ['boolean'], is: {type: 'boolean'}},
        {kinds: ['bigint'], check: (body) => body.type === 'string' && typeof body.pattern === 'string'},
        {kinds: ['null'], is: {type: 'null'}},
        {kinds: ['object'], is: {type: ['object', 'array']}},
        {kinds: ['literal'], check: (body) => body.const === 'a'},
        {kinds: ['enum'], is: {enum: ['a', 'b']}},
        {kinds: ['array'], is: {type: 'array', items: stringSchema}},
        {kinds: ['tuple'], check: (body) => body.type === 'array' && Array.isArray(body.prefixItems)},
        {kinds: ['union'], is: {anyOf: [stringSchema, {type: 'number'}]}},
        // the wire never carries an intersection; the prototype still answers it
        {kinds: ['intersection'], check: (body) => Array.isArray(body.allOf) && body.allOf.length === 1},
        {kinds: ['objectLiteral', 'class'], check: (body) => body.type === 'object' && 'a' in (body.properties as object)},
        {kinds: ['undefined', 'void'], throws: /no JSON representation outside a property position/},
        {
          kinds: ['promise', 'never', 'symbol', 'function', 'method', 'methodSignature', 'callSignature', 'regexp'],
          throws: /is not data/,
        },
        // member and type-level kinds never stand alone where a schema is asked
        {kinds: ['property', 'parameter', 'typeParameter', 'tupleMember', 'enumMember', 'rest'], throws: /unhandled RunTypeKind/},
        {kinds: ['indexSignature', 'propertySignature', 'infer', 'ref'], throws: /unhandled RunTypeKind/},
      ],
      bodyOf
    );
  });
  it('answers the property position and the class sub-shapes', () => {
    const atProperty = (child: RunType) => {
      const {schema, warnings} = runTypeToJsonSchema(
        rtNode(RunTypeKind.objectLiteral, {children: [rtNode(RunTypeKind.property, {name: 'a', child})]})
      );
      return {properties: (schema.properties ?? {}) as Record<string, unknown>, warnings};
    };
    expect(atProperty(kindFixture('undefined')).properties).toEqual({});
    expect(atProperty(kindFixture('symbol')).warnings).toEqual(["property 'a' is not data — dropped (DataOnly projection)"]);
    expect(atProperty(kindFixture('string')).properties).toEqual({a: stringSchema});
    expect(bodyOf(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.date}))).toEqual({type: 'string', format: 'date-time'});
    expect(() => bodyOf(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable}))).toThrow(/non-serializable/);
    expect(atProperty(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable})).properties).toEqual({});
    expect(bodyOf(rtNode(RunTypeKind.union, {children: [kindFixture('string'), kindFixture('undefined')]}))).toEqual(
      stringSchema
    );
  });
});

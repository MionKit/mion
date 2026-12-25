import * as TF from '@mionjs/run-types/formats';
import {createJsonDecoderFn, createJsonEncoderFn, type AnyOf} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import type {SerializationCase} from './types.ts';

type NullableOnly = {d?: Date | null; s?: string | null; t?: Date} | null;
type NullableArm =
  | {kind: 'a'; f0: {p?: 42; s?: string | null; d?: Date | null}; n?: string | null; t?: [Date]}
  | {kind: 'b'; f0: number};

export const UNIONS = {
  union: {
    title: 'Atomic union',
    description:
      'Untagged union of scalar atoms (Date | number | string | null | bigint) whose members resolve by runtime kind with no discriminator, encoding Date to an ISO string and bigint to a decimal string while number, string and null pass through unchanged.',
    serializeNotes:
      'Date and bigint members carry per-kind wire transforms (Date↔ISO string, bigint↔decimal string); the decoder restores each from its scalar form.',
    mutateEncoder: () => createJsonEncoderFn<Date | number | string | null | bigint>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<Date | number | string | null | bigint>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<Date | number | string | null | bigint>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<Date | number | string | null | bigint>(),
    mutateDecoder: () => createJsonDecoderFn<Date | number | string | null | bigint>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<Date | number | string | null | bigint>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.union([TF.date(), TF.number(), TF.string(), RT.literal(null), TF.bigInt()])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([TF.date(), TF.number(), TF.string(), RT.literal(null), TF.bigInt()])),
    getTestData: () => ({values: [new Date('2000-08-06T02:13:00.000Z'), 123, 'hello', null, 3n]}),
  },
  union_array: {
    title: 'Union of arrays',
    description:
      'Untagged union of homogeneous arrays (string[] | number[] | boolean[] | Date[]) where the matched member is chosen by element kind, only the Date[] arm applies a per-element Date↔ISO string transform, and an empty `[]` value satisfies every arm.',
    serializeNotes:
      'Empty array sample matches all four arms structurally — the round-trip stays an empty array regardless of which member resolves.',
    mutateEncoder: () => createJsonEncoderFn<string[] | number[] | boolean[] | Date[]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<string[] | number[] | boolean[] | Date[]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<string[] | number[] | boolean[] | Date[]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<string[] | number[] | boolean[] | Date[]>(),
    mutateDecoder: () => createJsonDecoderFn<string[] | number[] | boolean[] | Date[]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<string[] | number[] | boolean[] | Date[]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(RT.union([RT.array(TF.string()), RT.array(TF.number()), RT.array(RT.boolean()), RT.array(TF.date())])),
    schemaDecoder: () =>
      createJsonDecoderFn(RT.union([RT.array(TF.string()), RT.array(TF.number()), RT.array(RT.boolean()), RT.array(TF.date())])),
    getTestData: () => ({
      values: [
        ['a', 'b', 'c'],
        [1, 2, 3],
        [true, false, true],
        [new Date('2000-08-06T02:13:00.000Z'), new Date('2001-09-07T03:14:00.000Z')],
        [],
      ],
    }),
  },
  with_discriminator: {
    title: 'Array of scalar union',
    description:
      'Array whose element type is an untagged scalar union (string | bigint | boolean | Date) where each element resolves independently by runtime kind (bigint to decimal strings, Date to ISO strings), and the mixed sample [1n, "b", date] exercises per-element member selection within one array.',
    serializeNotes:
      'Member selection is per-element, not per-array — a single array can hold elements that resolve to different union arms (bigint↔string, Date↔ISO, raw string/boolean).',
    mutateEncoder: () => createJsonEncoderFn<(string | bigint | boolean | Date)[]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<(string | bigint | boolean | Date)[]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<(string | bigint | boolean | Date)[]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<(string | bigint | boolean | Date)[]>(),
    mutateDecoder: () => createJsonDecoderFn<(string | bigint | boolean | Date)[]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<(string | bigint | boolean | Date)[]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.array(RT.union([TF.string(), TF.bigInt(), RT.boolean(), TF.date()]))),
    schemaDecoder: () => createJsonDecoderFn(RT.array(RT.union([TF.string(), TF.bigInt(), RT.boolean(), TF.date()]))),
    getTestData: () => {
      const date = new Date('2000-08-06T02:13:00.000Z');
      return {
        values: [
          ['a', 'b', 'c'],
          [1n, 2n, 3n],
          [true, false, true],
          [1n, 'b', date],
        ],
      };
    },
  },
  union_object_with_discriminator: {
    title: 'Union of object shapes',
    description:
      'Untagged union of object shapes ({a; aa} | {b} | {c: bigint} | {d?}) with no literal discriminator, where members resolve structurally by which required keys are present, the {c: bigint} arm applies bigint↔string, and the all-optional {d?} arm matches an empty object.',
    serializeNotes:
      'Empty-object sample {} resolves to the all-optional {d?: string} arm (its only member with no required key); the {c: bigint} arm encodes bigint to a decimal string.',
    mutateEncoder: () =>
      createJsonEncoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<{a: string; aa: boolean} | {b: number} | {c: bigint} | {d?: string}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.object({c: TF.bigInt()}),
          RT.object({d: RT.optional(TF.string())}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.object({c: TF.bigInt()}),
          RT.object({d: RT.optional(TF.string())}),
        ])
      ),
    getTestData: () => ({values: [{a: 'world', aa: true}, {b: 7}, {c: 1n}, {d: 'hello'}, {}]}),
  },
  union_nested_object_member: {
    title: 'Tagged union with a nested object member',
    description:
      'Tagged union ({kind: "t0"} | {kind: "t1"; f0: [{"with\"quote": boolean}]} | {kind: "t2"}) where every member is plain JSON data, but one member holds a tuple with a nested object. The keyed strategies round-trip it raw; compact must keep its union envelope because it turns the nested object into a positional array.',
    serializeNotes:
      'Regression from the roundtrip fuzz soak: compact used to skip the union envelope for JSON-compatible unions and handed the nested object back as a bare array. The quoted key is the shape the soak found; any nested object triggered it.',
    mutateEncoder: () =>
      createJsonEncoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(undefined, {
        strategy: 'mutate',
      }),
    cloneEncoder: () =>
      createJsonEncoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(undefined, {
        strategy: 'clone',
      }),
    compactEncoder: () =>
      createJsonEncoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(undefined, {
        strategy: 'compact',
      }),
    cloneDecoder: () => createJsonDecoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(undefined, {
        strategy: 'mutate',
      }),
    compactDecoder: () =>
      createJsonDecoderFn<{kind: 't0'} | {kind: 't1'; f0: [{'with"quote': boolean}]} | {kind: 't2'}>(undefined, {
        strategy: 'compact',
      }),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({kind: RT.literal('t0')}),
          RT.object({kind: RT.literal('t1'), f0: RT.tuple({required: [RT.object({'with"quote': RT.boolean()})]})}),
          RT.object({kind: RT.literal('t2')}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({kind: RT.literal('t0')}),
          RT.object({kind: RT.literal('t1'), f0: RT.tuple({required: [RT.object({'with"quote': RT.boolean()})]})}),
          RT.object({kind: RT.literal('t2')}),
        ])
      ),
    getTestData: () => ({
      values: [{kind: 't0'}, {kind: 't1', f0: [{'with"quote': true}]}, {kind: 't1', f0: [{'with"quote': false}]}, {kind: 't2'}],
    }),
  },
  union_with_discriminator_property: {
    title: 'Discriminated union',
    description:
      'Union keyed on a `type` discriminator with literal arms type:"a"/"b"/"c" plus a non-literal type:boolean arm, where the decoder picks the member by `type` and the type:"c" arm carries a Date↔ISO transform on its `time` prop.',
    serializeNotes: [
      'Discriminator is the literal `type` field for three arms; the fourth (type:boolean) is matched on the non-literal kind, so dispatch falls back from literal value to value-type for that member.',
      'Only the type:"c" arm has a wire transform (Date↔ISO string on `time`); the other arms carry plain scalars.',
    ],
    mutateEncoder: () =>
      createJsonEncoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(),
    mutateDecoder: () =>
      createJsonDecoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<
        | {type: 'a'; otherProp: boolean}
        | {type: 'b'; otherProp: number}
        | {type: 'c'; otherProp: string; time: Date}
        | {type: boolean; otherProp: string}
      >(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({type: RT.literal('a'), otherProp: RT.boolean()}),
          RT.object({type: RT.literal('b'), otherProp: TF.number()}),
          RT.object({type: RT.literal('c'), otherProp: TF.string(), time: TF.date()}),
          RT.object({type: RT.boolean(), otherProp: TF.string()}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({type: RT.literal('a'), otherProp: RT.boolean()}),
          RT.object({type: RT.literal('b'), otherProp: TF.number()}),
          RT.object({type: RT.literal('c'), otherProp: TF.string(), time: TF.date()}),
          RT.object({type: RT.boolean(), otherProp: TF.string()}),
        ])
      ),
    getTestData: () => ({
      values: [
        {type: 'a', otherProp: true},
        {type: 'b', otherProp: 123},
        {type: 'c', otherProp: 'hello', time: new Date('2000-08-06T02:13:00.000Z')},
        {type: true, otherProp: 'typeD'},
      ],
    }),
  },
  union_mixed_with_discriminator: {
    title: 'Mixed arrays and objects',
    description:
      'Untagged union mixing array members (string[] | number[] | boolean[]) and object members ({a; aa} | {b} | {c: bigint; aa: "string"}) where dispatch first splits on array-vs-object kind, then resolves the matched shape structurally, and the {c: bigint} object arm carries bigint↔string.',
    serializeNotes:
      'No literal discriminator across the family — array members are told apart from object members by structural kind, then by element type or required keys.',
    mutateEncoder: () =>
      createJsonEncoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(
        undefined,
        {strategy: 'mutate'}
      ),
    cloneEncoder: () =>
      createJsonEncoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(
        undefined,
        {strategy: 'clone'}
      ),
    compactEncoder: () =>
      createJsonEncoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(
        undefined,
        {strategy: 'compact'}
      ),
    cloneDecoder: () =>
      createJsonDecoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(
        undefined,
        {strategy: 'mutate'}
      ),
    compactDecoder: () =>
      createJsonDecoderFn<string[] | number[] | boolean[] | {a: string; aa: boolean} | {b: number} | {c: bigint; aa: 'string'}>(
        undefined,
        {strategy: 'compact'}
      ),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.array(TF.string()),
          RT.array(TF.number()),
          RT.array(RT.boolean()),
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.object({c: TF.bigInt(), aa: RT.literal('string')}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.array(TF.string()),
          RT.array(TF.number()),
          RT.array(RT.boolean()),
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.object({c: TF.bigInt(), aa: RT.literal('string')}),
        ])
      ),
    getTestData: () => ({
      values: [
        ['a', 'b', 'c'],
        [1, 2, 3],
        [true, false, true],
        {a: 'hello', aa: true},
        {b: 42},
        {c: 9007199254740993n, aa: 'string'},
      ],
    }),
  },
  union_index_property_with_discriminator: {
    title: 'Union with index signatures',
    description:
      'Untagged union including record-like members with index signatures ({a; [key]: string} and {[key]: bigint; b: bigint}) modelled value-first as record∩object intersections, where members resolve structurally and the bigint-record arm encodes every index-keyed value (including the {b: 1n, c: 2n} sample) bigint↔string.',
    serializeNotes:
      'Index-signature members serialize all enumerable keys, not just the named ones — the bigint-record arm applies bigint↔string to both the declared `b` and the open index entries (e.g. `c`).',
    mutateEncoder: () =>
      createJsonEncoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(),
    mutateDecoder: () =>
      createJsonDecoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<
        | string[]
        | {a: string; aa: boolean}
        | {b: number}
        | {a: string; [key: string]: string}
        | {[key: string]: bigint; b: bigint}
      >(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.array(TF.string()),
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.intersection(RT.record(TF.string()), RT.object({a: TF.string()})),
          RT.intersection(RT.record(TF.bigInt()), RT.object({b: TF.bigInt()})),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.array(TF.string()),
          RT.object({a: TF.string(), aa: RT.boolean()}),
          RT.object({b: TF.number()}),
          RT.intersection(RT.record(TF.string()), RT.object({a: TF.string()})),
          RT.intersection(RT.record(TF.bigInt()), RT.object({b: TF.bigInt()})),
        ])
      ),
    getTestData: () => ({
      values: [['a', 'b', 'c'], {a: 'hello', aa: true}, {b: 7}, {a: 'rec', extra: 'val'}, {b: 1n, c: 2n}],
    }),
  },
  circular_union_with_discriminator: {
    title: 'Circular union',
    description:
      'Self-referential union UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[] recursing through the optional prop `a` and the array arm, where each node resolves by kind, the value-first form uses RT.circular(…self()…) to follow the recursion to arbitrary depth, and Date members encode Date↔ISO.',
    serializeNotes:
      'Recursive union — encoder and decoder must walk the self-reference (nested objects and arrays) without diverging; member selection happens fresh at every level.',
    mutateEncoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonEncoderFn<UnionC>(undefined, {strategy: 'mutate'});
    },
    cloneEncoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonEncoderFn<UnionC>(undefined, {strategy: 'clone'});
    },
    compactEncoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonEncoderFn<UnionC>(undefined, {strategy: 'compact'});
    },
    cloneDecoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonDecoderFn<UnionC>();
    },
    mutateDecoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonDecoderFn<UnionC>(undefined, {strategy: 'mutate'});
    },
    compactDecoder: () => {
      type UnionC = Date | number | string | {a?: UnionC; b?: string} | UnionC[];
      return createJsonDecoderFn<UnionC>(undefined, {strategy: 'compact'});
    },
    schemaEncoder: () => {
      const uc = RT.circular(
        RT.union([
          TF.date(),
          TF.number(),
          TF.string(),
          RT.object({a: RT.optional(RT.self()), b: RT.optional(TF.string())}),
          RT.array(RT.self()),
        ])
      );
      return createJsonEncoderFn(uc);
    },
    schemaDecoder: () => {
      const uc = RT.circular(
        RT.union([
          TF.date(),
          TF.number(),
          TF.string(),
          RT.object({a: RT.optional(RT.self()), b: RT.optional(TF.string())}),
          RT.array(RT.self()),
        ])
      );
      return createJsonDecoderFn(uc);
    },
    getTestData: () => {
      const date = new Date('2000-08-06T02:13:00.000Z');
      const values: unknown[] = [
        new Date(date.getTime()),
        123,
        'hello',
        {a: {a: {}}},
        {},
        [],
        [[]],
        [123, 3, {b: 'hello'}],
        [123, 3, 'hello'],
        [[123], 3, [3, 'hello']],
      ];
      return {values};
    },
  },
  union_with_methods: {
    title: 'Union with methods',
    description:
      'Union of object shapes each carrying a method ({name; getName()} | {age; getAge()} | {active; isActive()}), where methods are non-serializable at a property position so each matched member serializes its data prop only and the method is silently dropped, restoring {name}, {age}, {active}.',
    serializeNotes:
      'Method members are dropped, not throwing — they sit at a property position, so the build emits a per-family Warning and the round-trip yields the data-only projection (deserializedValues omit getName/getAge/isActive).',
    mutateEncoder: () =>
      createJsonEncoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(),
    mutateDecoder: () =>
      createJsonDecoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<
        {name: string; getName(): string} | {age: number; getAge(): number} | {active: boolean; isActive(): boolean}
      >(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({name: TF.string(), getName: RT.func({ret: TF.string()})}),
          RT.object({age: TF.number(), getAge: RT.func({ret: TF.number()})}),
          RT.object({active: RT.boolean(), isActive: RT.func({ret: RT.boolean()})}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({name: TF.string(), getName: RT.func({ret: TF.string()})}),
          RT.object({age: TF.number(), getAge: RT.func({ret: TF.number()})}),
          RT.object({active: RT.boolean(), isActive: RT.func({ret: RT.boolean()})}),
        ])
      ),
    getTestData: () => {
      const objWithName = {
        name: 'John',
        getName() {
          return 'John';
        },
      };
      const objWithAge = {
        age: 25,
        getAge() {
          return 25;
        },
      };
      const objWithActive = {
        active: true,
        isActive() {
          return true;
        },
      };
      return {
        values: [objWithName, objWithAge, objWithActive],
        deserializedValues: [{name: 'John'}, {age: 25}, {active: true}],
      };
    },
  },
  union_with_any: {
    title: 'Union with any',
    description:
      'Union containing `any` (number | {name} | any) where the `any` arm absorbs the whole union at the type-checker layer so the compiled type is bare `any` (value-first equivalent RT.any()), and serialization is a best-effort JSON pass over whatever value arrives (number, object, string, boolean, null).',
    serializeNotes: [
      'TS DIVERGENCE: `T | any` collapses to `any` in the checker, so the named number/{name} arms never participate — the case compiles to the same factory as a bare `any` type.',
      'roundTripBestEffort: the adapter only requires JSON.stringify to yield a defined string, not a deep-equal round-trip, since `any` carries no shape to restore.',
    ],
    mutateEncoder: () => createJsonEncoderFn<number | {name: string} | any>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<number | {name: string} | any>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<number | {name: string} | any>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<number | {name: string} | any>(),
    mutateDecoder: () => createJsonDecoderFn<number | {name: string} | any>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<number | {name: string} | any>(undefined, {strategy: 'compact'}),
    // `T | any` collapses to `any` at the type-checker layer — the value-first
    // equivalent is the bare `any` builder.
    schemaEncoder: () => createJsonEncoderFn(RT.any()),
    schemaDecoder: () => createJsonDecoderFn(RT.any()),
    roundTripBestEffort: true,
    getTestData: () => ({values: [42, {name: 'test'}, 'fallback to any', true, null]}),
  },
  union_with_non_serializable: {
    title: 'Union with non-serializable member',
    description:
      'A function arm projects to never under DataOnly, so it is DROPPED from the union: the serializer and validator handle the remaining Date | number | string members, matching DataOnly<Date | number | string | (() => any)> = Date | number | string.',
    serializeNotes:
      'The function arm is non-serializable, so DataOnly drops it from the union and the emitter serializes/validates the surviving Date | number | string members (Date round-trips to a Date, number and string identically). The schema thunks resolve the same dropped-arm factory via the value-first path.',
    mutateEncoder: () => createJsonEncoderFn<Date | number | string | (() => any)>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<Date | number | string | (() => any)>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<Date | number | string | (() => any)>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<Date | number | string | (() => any)>(),
    mutateDecoder: () => createJsonDecoderFn<Date | number | string | (() => any)>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<Date | number | string | (() => any)>(undefined, {strategy: 'compact'}),
    // The function arm is dropped the same way via the value-first path, so each
    // schema thunk resolves the same Date | number | string serializer.
    schemaEncoder: () => createJsonEncoderFn(RT.union([TF.date(), TF.number(), TF.string(), RT.func({ret: RT.any()})])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([TF.date(), TF.number(), TF.string(), RT.func({ret: RT.any()})])),
    getTestData: () => ({values: [new Date('2000-08-06T02:13:00.000Z'), 123, 'hello']}),
  },

  // ──────────────────────────────────────────────────────────────
  // Documented throw cases: prepareForJson does NOT strip
  // extras (`03JsonObjects.spec.ts` strip extra params:
  //   `// expect(deserializedValues[i]).toEqual(deserialized);`
  //   `// native JSON.stringify do not strip extra params`).
  // When a union member matches an input that carries an extra
  // prop holding a non-serializable value (bigint, symbol), the
  // matched member's emit transforms only its declared props; the
  // extra survives into JSON.stringify, which throws. These cases
  // pin that contract — callers must shape their data to the
  // declared type, or apply a future stripUnknownProps pass before
  // serialize. The flag `jsonStringifyThrows` opts the case into
  // the throw-asserting adapter path.

  union_extra_bigint_prop_throws: {
    title: 'Extra bigint prop',
    description:
      'Input `{b: 123, c: 123n}` matches the `{b: number}` arm and we preserve the structural extra `c: 123n` with no implicit strip, so JSON.stringify throws on the bigint — extras pass through unchanged unless pre-stripped when they may carry non-serializable values.',
    serializeNotes:
      'jsonStringifyThrows applies to the unsafe (mutate) path only — the matched member transforms its declared `b`, the bigint extra survives into JSON.stringify and throws. The safe (clone) path strips the extra pre-serialise, so getTestDataForStringify expects a clean declared-only {b: 123} round-trip.',
    mutateEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(),
    mutateDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.union([RT.object({a: TF.string()}), RT.object({b: TF.number()})])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([RT.object({a: TF.string()}), RT.object({b: TF.number()})])),
    jsonStringifyThrows: true,
    getTestData: () => ({values: [{b: 123, c: 123n}]}),
    // Clone drops the extra `c: 123n` before stringify, so the round-trip succeeds declared-only.
    getTestDataForStringify: () => ({values: [{b: 123, c: 123n}], deserializedValues: [{b: 123}]}),
  },

  union_extra_symbol_prop_drops: {
    title: 'Extra symbol prop',
    description:
      'Same contract as the extra-bigint case but with a symbol extra that JSON.stringify silently drops (returns `{"b":123}` with no throw), so this case round-trips with the extra silently lost.',
    serializeNotes:
      'No throw flag — symbol-valued extras are dropped by JSON.stringify per ECMAScript spec, so both paths converge on declared-only output. The lossy round-trip is captured via deserializedValues ({b: 123}) rather than jsonStringifyThrows.',
    mutateEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{a: string} | {b: number}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(),
    mutateDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{a: string} | {b: number}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.union([RT.object({a: TF.string()}), RT.object({b: TF.number()})])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([RT.object({a: TF.string()}), RT.object({b: TF.number()})])),
    // Symbol-valued props are silently dropped by JSON.stringify
    // (per ECMAScript spec) — no throw, no round-trip mismatch
    // because the symbol was never reachable post-stringify
    // anyway. Documenting via `deserializedValues` instead of the
    // throw flag — the symbol prop vanishes, the rest survives.
    getTestData: () => ({
      values: [{b: 123, sym: Symbol('extra')}],
      deserializedValues: [{b: 123}],
    }),
  },

  // ----------------------------------------------------------------
  // Flattened-union shared-prop cases. When two union members declare
  // a property with the same name, the flattened shape treats that
  // property as a union of the per-member declared types. Round-trip
  // is all-or-nothing per member: encode AND decode must dispatch to
  // the matched member and apply that member's per-prop transform —
  // never compose transforms across members. Each case exercises
  // both encoder modes against both decoder modes via the adapter.
  // ----------------------------------------------------------------

  shared_prop_same_type: {
    title: 'Shared prop same type',
    description:
      'Discriminator `kind` selects the member and shared prop `at: Date` has the identical Date↔ISO transform on both branches, so the round-trip only needs to prove the dispatch does not lose the prop or double-transform it.',
    serializeNotes:
      'Shared `at: Date` carries Date↔ISO on whichever arm the `kind` literal selects; the per-member companion props (`by` string vs `reviewers` string[]) pass through verbatim.',
    mutateEncoder: () =>
      createJsonEncoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(undefined, {
        strategy: 'mutate',
      }),
    cloneEncoder: () =>
      createJsonEncoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(undefined, {
        strategy: 'clone',
      }),
    compactEncoder: () =>
      createJsonEncoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(undefined, {
        strategy: 'compact',
      }),
    cloneDecoder: () =>
      createJsonDecoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(undefined, {
        strategy: 'mutate',
      }),
    compactDecoder: () =>
      createJsonDecoderFn<{kind: 'created'; at: Date; by: string} | {kind: 'updated'; at: Date; reviewers: string[]}>(undefined, {
        strategy: 'compact',
      }),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({kind: RT.literal('created'), at: TF.date(), by: TF.string()}),
          RT.object({kind: RT.literal('updated'), at: TF.date(), reviewers: RT.array(TF.string())}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({kind: RT.literal('created'), at: TF.date(), by: TF.string()}),
          RT.object({kind: RT.literal('updated'), at: TF.date(), reviewers: RT.array(TF.string())}),
        ])
      ),
    getTestData: () => ({
      values: [
        {kind: 'created', at: new Date('2000-08-06T02:13:00.000Z'), by: 'alice'},
        {kind: 'updated', at: new Date('2001-09-07T03:14:00.000Z'), reviewers: ['bob', 'carol']},
      ],
    }),
  },

  shared_prop_divergent_date_string: {
    title: 'Shared prop Date or string',
    description:
      'Discriminator `kind` resolves the member and shared prop `when: Date | string` must take the matched-member transform (`kind:event` → Date↔ISO, `kind:note` → raw string passthrough), since composing both would corrupt either branch by reapplying `Date.toISOString()` to a plain string or parsing a string as a Date.',
    serializeNotes:
      'Divergent shared-prop transform keyed on the `kind` discriminator: the `when` slot encodes Date↔ISO for the event arm but passes the string through untouched for the note arm — the two transforms must never compose on the same value.',
    mutateEncoder: () =>
      createJsonEncoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(undefined, {
        strategy: 'mutate',
      }),
    cloneEncoder: () =>
      createJsonEncoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(undefined, {
        strategy: 'clone',
      }),
    compactEncoder: () =>
      createJsonEncoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(undefined, {
        strategy: 'compact',
      }),
    cloneDecoder: () =>
      createJsonDecoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(undefined, {
        strategy: 'mutate',
      }),
    compactDecoder: () =>
      createJsonDecoderFn<{kind: 'event'; when: Date; label: string} | {kind: 'note'; when: string; label: string}>(undefined, {
        strategy: 'compact',
      }),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({kind: RT.literal('event'), when: TF.date(), label: TF.string()}),
          RT.object({kind: RT.literal('note'), when: TF.string(), label: TF.string()}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({kind: RT.literal('event'), when: TF.date(), label: TF.string()}),
          RT.object({kind: RT.literal('note'), when: TF.string(), label: TF.string()}),
        ])
      ),
    getTestData: () => ({
      values: [
        {kind: 'event', when: new Date('2000-08-06T02:13:00.000Z'), label: 'kickoff'},
        {kind: 'note', when: 'tomorrow morning', label: 'reminder'},
      ],
    }),
  },

  shared_prop_divergent_bigint_number: {
    title: 'Shared prop bigint or number',
    description:
      'Discriminator `form` resolves the member and shared prop `id: bigint | number` must follow the matched-member transform (`form:big` → bigint↔string, `form:small` → raw number) while the other shared prop `label: string` is identical on both branches and must survive either dispatch.',
    serializeNotes:
      'The big-arm sample id (9007199254740993n) is past Number.MAX_SAFE_INTEGER, so the bigint↔string transform is what preserves it losslessly — a number transform would round it; the small arm keeps its number verbatim.',
    mutateEncoder: () =>
      createJsonEncoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(undefined, {
        strategy: 'mutate',
      }),
    cloneEncoder: () =>
      createJsonEncoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(undefined, {
        strategy: 'clone',
      }),
    compactEncoder: () =>
      createJsonEncoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(undefined, {
        strategy: 'compact',
      }),
    cloneDecoder: () =>
      createJsonDecoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(undefined, {
        strategy: 'mutate',
      }),
    compactDecoder: () =>
      createJsonDecoderFn<{form: 'big'; id: bigint; label: string} | {form: 'small'; id: number; label: string}>(undefined, {
        strategy: 'compact',
      }),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({form: RT.literal('big'), id: TF.bigInt(), label: TF.string()}),
          RT.object({form: RT.literal('small'), id: TF.number(), label: TF.string()}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({form: RT.literal('big'), id: TF.bigInt(), label: TF.string()}),
          RT.object({form: RT.literal('small'), id: TF.number(), label: TF.string()}),
        ])
      ),
    getTestData: () => ({
      values: [
        {form: 'big', id: 9007199254740993n, label: 'beyond Number.MAX_SAFE_INTEGER'},
        {form: 'small', id: 42, label: 'fits in number'},
      ],
    }),
  },

  shared_prop_no_discriminator_structural: {
    title: 'Shared prop structural',
    description:
      "With no tag-like literal field, members are differentiated by a divergent shared prop `a` (string vs boolean sub-union) and unique companion props (`b: number` vs `c: Date`), so the encoder/decoder dispatch must work purely on which member's required props match the input rather than a literal-discriminator fast path.",
    serializeNotes:
      'Structural dispatch with no discriminator: the matched member is chosen by required-key shape, then the second arm applies Date↔ISO on `c` while the first arm carries only plain scalars.',
    mutateEncoder: () => createJsonEncoderFn<{a: string; b: number} | {a: boolean; c: Date}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{a: string; b: number} | {a: boolean; c: Date}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{a: string; b: number} | {a: boolean; c: Date}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: string; b: number} | {a: boolean; c: Date}>(),
    mutateDecoder: () => createJsonDecoderFn<{a: string; b: number} | {a: boolean; c: Date}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{a: string; b: number} | {a: boolean; c: Date}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(RT.union([RT.object({a: TF.string(), b: TF.number()}), RT.object({a: RT.boolean(), c: TF.date()})])),
    schemaDecoder: () =>
      createJsonDecoderFn(RT.union([RT.object({a: TF.string(), b: TF.number()}), RT.object({a: RT.boolean(), c: TF.date()})])),
    getTestData: () => ({
      values: [
        {a: 'hello', b: 7},
        {a: true, c: new Date('2000-08-06T02:13:00.000Z')},
      ],
    }),
  },
  any_of_union: {
    title: 'anyOf at-least-one union',
    description:
      'The AnyOf spelling IS the plain union: identical wire behavior, identical cached encoders, through every JSON strategy.',
    serializeNotes: ['AnyOf<[…]> and RT.anyOf both resolve the plain union encoder.'],
    mutateEncoder: () =>
      createJsonEncoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(),
    mutateDecoder: () =>
      createJsonDecoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<AnyOf<[{kind: 'a'; n: number}, {kind: 'b'; s: string}]>>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.anyOf([RT.object({kind: RT.literal('a'), n: TF.number()}), RT.object({kind: RT.literal('b'), s: TF.string()})])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.anyOf([RT.object({kind: RT.literal('a'), n: TF.number()}), RT.object({kind: RT.literal('b'), s: TF.string()})])
      ),
    getTestData: () => ({
      values: [
        {kind: 'a', n: 1},
        {kind: 'b', s: 'x'},
      ],
    }),
  },
  union_payment_method: {
    title: 'Payment method union',
    description:
      "Discriminated union of three object shapes with disjoint props; compact writes one positional array over every member's props, a missing prop holding the first of 0, null, false its type cannot be.",
    mutateEncoder: () =>
      createJsonEncoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(),
    mutateDecoder: () =>
      createJsonDecoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<
        | {type: 'credit_card'; lastFourDigits: string; expiryMonth: number; expiryYear: number; brand: string}
        | {type: 'bank_account'; bankName: string; accountLastFour: string; routingNumber: string}
        | {type: 'paypal'; email: string}
      >(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({
            type: RT.literal('credit_card'),
            lastFourDigits: TF.string(),
            expiryMonth: TF.number(),
            expiryYear: TF.number(),
            brand: TF.string(),
          }),
          RT.object({
            type: RT.literal('bank_account'),
            bankName: TF.string(),
            accountLastFour: TF.string(),
            routingNumber: TF.string(),
          }),
          RT.object({type: RT.literal('paypal'), email: TF.string()}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({
            type: RT.literal('credit_card'),
            lastFourDigits: TF.string(),
            expiryMonth: TF.number(),
            expiryYear: TF.number(),
            brand: TF.string(),
          }),
          RT.object({
            type: RT.literal('bank_account'),
            bankName: TF.string(),
            accountLastFour: TF.string(),
            routingNumber: TF.string(),
          }),
          RT.object({type: RT.literal('paypal'), email: TF.string()}),
        ])
      ),
    getTestData: () => ({
      values: [
        {type: 'credit_card', lastFourDigits: '4242', expiryMonth: 12, expiryYear: 2025, brand: 'visa'},
        {type: 'bank_account', bankName: 'Chase', accountLastFour: '1234', routingNumber: '021000021'},
        {type: 'paypal', email: 'john.paypal@example.com'},
      ],
    }),
  },
  union_shared_optional: {
    title: 'Members sharing a prop',
    description:
      'Union where one member adds an optional prop to the other ({email} | {email; phone?}); no member is picked on encode, so the optional survives on every strategy.',
    mutateEncoder: () => createJsonEncoderFn<{email: string} | {email: string; phone?: string}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{email: string} | {email: string; phone?: string}>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<{email: string} | {email: string; phone?: string}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{email: string} | {email: string; phone?: string}>(),
    mutateDecoder: () => createJsonDecoderFn<{email: string} | {email: string; phone?: string}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<{email: string} | {email: string; phone?: string}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([RT.object({email: TF.string()}), RT.object({email: TF.string(), phone: RT.optional(TF.string())})])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([RT.object({email: TF.string()}), RT.object({email: TF.string(), phone: RT.optional(TF.string())})])
      ),
    getTestData: () => ({values: [{email: 'a@b.c', phone: '123'}, {email: 'a@b.c'}]}),
  },
  union_object_or_null: {
    title: 'Object or null',
    description:
      'Union of one object and null; null is a plain JSON scalar, so compact needs no member index to tell it from the object.',
    mutateEncoder: () => createJsonEncoderFn<{tag: string} | null>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{tag: string} | null>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{tag: string} | null>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{tag: string} | null>(),
    mutateDecoder: () => createJsonDecoderFn<{tag: string} | null>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{tag: string} | null>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.union([RT.object({tag: TF.string()}), RT.literal(null)])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([RT.object({tag: TF.string()}), RT.literal(null)])),
    getTestData: () => ({values: [{tag: 'x'}, null]}),
  },
  union_object_or_string_array: {
    title: 'Object or string array',
    description:
      'Union of an object and a string array; compact writes the object as an array too, so it keeps the member index to tell them apart.',
    mutateEncoder: () => createJsonEncoderFn<{a: string} | string[]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{a: string} | string[]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{a: string} | string[]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: string} | string[]>(),
    mutateDecoder: () => createJsonDecoderFn<{a: string} | string[]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{a: string} | string[]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.union([RT.object({a: TF.string()}), RT.array(TF.string())])),
    schemaDecoder: () => createJsonDecoderFn(RT.union([RT.object({a: TF.string()}), RT.array(TF.string())])),
    getTestData: () => ({values: [{a: 'x'}, ['x', 'y'], []]}),
  },
  union_shared_slot_types: {
    title: 'Same prop, different types',
    description:
      'Members declare one optional prop with different types (Date on one, number on another, absent on a third); the prop keeps its per-member codec on every strategy.',
    mutateEncoder: () =>
      createJsonEncoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<{k: 'a'; f?: Date} | {k: 'b'; f?: number} | {k: 'c'}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({k: RT.literal('a'), f: RT.optional(TF.date())}),
          RT.object({k: RT.literal('b'), f: RT.optional(TF.number())}),
          RT.object({k: RT.literal('c')}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({k: RT.literal('a'), f: RT.optional(TF.date())}),
          RT.object({k: RT.literal('b'), f: RT.optional(TF.number())}),
          RT.object({k: RT.literal('c')}),
        ])
      ),
    getTestData: () => ({
      values: [{k: 'a', f: new Date('2024-01-01T00:00:00.000Z')}, {k: 'a'}, {k: 'b', f: 1}, {k: 'b'}, {k: 'c'}],
    }),
  },
  union_nested_object_unions: {
    title: 'Nested object unions',
    description:
      'Three-level nesting: a union of objects whose props hold more unions of objects (an optional style union holding an array of a mark union with an optional Date, a nullable caption object, an array of an item union with a nullable string), each level resolving its own members.',
    mutateEncoder: () =>
      createJsonEncoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(),
    mutateDecoder: () =>
      createJsonDecoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<
        | {
            kind: 'text';
            body: string;
            style?: {type: 'plain'} | {type: 'rich'; marks: ({mark: 'bold'} | {mark: 'link'; href: string; at?: Date})[]};
          }
        | {kind: 'image'; src: string; caption?: {lang: string; text: string} | null}
        | {kind: 'group'; items: ({kind: 'ref'; id: number} | {kind: 'inline'; note: string | null})[]}
      >(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({
            kind: RT.literal('text'),
            body: TF.string(),
            style: RT.optional(
              RT.union([
                RT.object({type: RT.literal('plain')}),
                RT.object({
                  type: RT.literal('rich'),
                  marks: RT.array(
                    RT.union([
                      RT.object({mark: RT.literal('bold')}),
                      RT.object({mark: RT.literal('link'), href: TF.string(), at: RT.optional(TF.date())}),
                    ])
                  ),
                }),
              ])
            ),
          }),
          RT.object({
            kind: RT.literal('image'),
            src: TF.string(),
            caption: RT.optional(RT.union([RT.object({lang: TF.string(), text: TF.string()}), RT.literal(null)])),
          }),
          RT.object({
            kind: RT.literal('group'),
            items: RT.array(
              RT.union([
                RT.object({kind: RT.literal('ref'), id: TF.number()}),
                RT.object({kind: RT.literal('inline'), note: RT.union([TF.string(), RT.literal(null)])}),
              ])
            ),
          }),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({
            kind: RT.literal('text'),
            body: TF.string(),
            style: RT.optional(
              RT.union([
                RT.object({type: RT.literal('plain')}),
                RT.object({
                  type: RT.literal('rich'),
                  marks: RT.array(
                    RT.union([
                      RT.object({mark: RT.literal('bold')}),
                      RT.object({mark: RT.literal('link'), href: TF.string(), at: RT.optional(TF.date())}),
                    ])
                  ),
                }),
              ])
            ),
          }),
          RT.object({
            kind: RT.literal('image'),
            src: TF.string(),
            caption: RT.optional(RT.union([RT.object({lang: TF.string(), text: TF.string()}), RT.literal(null)])),
          }),
          RT.object({
            kind: RT.literal('group'),
            items: RT.array(
              RT.union([
                RT.object({kind: RT.literal('ref'), id: TF.number()}),
                RT.object({kind: RT.literal('inline'), note: RT.union([TF.string(), RT.literal(null)])}),
              ])
            ),
          }),
        ])
      ),
    getTestData: () => ({
      values: [
        {kind: 'text', body: 'hi'},
        {kind: 'text', body: 'hi', style: {type: 'plain'}},
        {
          kind: 'text',
          body: 'hi',
          style: {
            type: 'rich',
            marks: [
              {mark: 'bold'},
              {mark: 'link', href: '/a'},
              {mark: 'link', href: '/b', at: new Date('2024-01-01T00:00:00.000Z')},
            ],
          },
        },
        {kind: 'image', src: 'a.png'},
        {kind: 'image', src: 'a.png', caption: null},
        {kind: 'image', src: 'a.png', caption: {lang: 'en', text: 'cat'}},
        {kind: 'group', items: []},
        {
          kind: 'group',
          items: [
            {kind: 'ref', id: 1},
            {kind: 'inline', note: null},
            {kind: 'inline', note: 'x'},
          ],
        },
      ],
    }),
  },
  nullable_fields_in_an_arm: {
    title: 'Tagged union arm with nested optional and nullable fields',
    description: 'Optional and nullable props of an object nested in a union arm, some converted, some copied as they are.',
    mutateEncoder: () => createJsonEncoderFn<NullableArm>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<NullableArm>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<NullableArm>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<NullableArm>(),
    mutateDecoder: () => createJsonDecoderFn<NullableArm>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<NullableArm>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({
            kind: RT.literal('a'),
            f0: RT.object({
              p: RT.optional(RT.literal(42)),
              s: RT.optional(RT.union([TF.string(), RT.literal(null)])),
              d: RT.optional(RT.union([TF.date(), RT.literal(null)])),
            }),
            n: RT.optional(RT.union([TF.string(), RT.literal(null)])),
            t: RT.optional(RT.tuple({required: [TF.date()]})),
          }),
          RT.object({kind: RT.literal('b'), f0: TF.number()}),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({
            kind: RT.literal('a'),
            f0: RT.object({
              p: RT.optional(RT.literal(42)),
              s: RT.optional(RT.union([TF.string(), RT.literal(null)])),
              d: RT.optional(RT.union([TF.date(), RT.literal(null)])),
            }),
            n: RT.optional(RT.union([TF.string(), RT.literal(null)])),
            t: RT.optional(RT.tuple({required: [TF.date()]})),
          }),
          RT.object({kind: RT.literal('b'), f0: TF.number()}),
        ])
      ),
    getTestData: () => {
      const values: NullableArm[] = [
        {kind: 'a', f0: {}},
        {kind: 'a', f0: {p: 42, s: null, d: null}, n: null},
        {kind: 'a', f0: {s: 'x', d: new Date('2024-01-01T00:00:00.000Z')}, n: 'y', t: [new Date('2024-01-01T00:00:00.000Z')]},
        {kind: 'b', f0: 1},
      ];
      return {values};
    },
  },
  nullable_fields_of_the_only_object: {
    title: 'Nullable object with optional and nullable fields',
    description: 'The union has one object member, so a typed body reads its props through that member type.',
    mutateEncoder: () => createJsonEncoderFn<NullableOnly>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<NullableOnly>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<NullableOnly>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<NullableOnly>(),
    mutateDecoder: () => createJsonDecoderFn<NullableOnly>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<NullableOnly>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.union([
          RT.object({
            d: RT.optional(RT.union([TF.date(), RT.literal(null)])),
            s: RT.optional(RT.union([TF.string(), RT.literal(null)])),
            t: RT.optional(TF.date()),
          }),
          RT.literal(null),
        ])
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.union([
          RT.object({
            d: RT.optional(RT.union([TF.date(), RT.literal(null)])),
            s: RT.optional(RT.union([TF.string(), RT.literal(null)])),
            t: RT.optional(TF.date()),
          }),
          RT.literal(null),
        ])
      ),
    getTestData: () => {
      const values: NullableOnly[] = [
        null,
        {},
        {d: null, s: null},
        {d: new Date('2024-01-01T00:00:00.000Z'), s: 'x', t: new Date('2024-01-01T00:00:00.000Z')},
      ];
      return {values};
    },
  },
} as const satisfies Record<string, SerializationCase>;

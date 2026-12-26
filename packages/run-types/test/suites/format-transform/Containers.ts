import type * as TF from '@mionjs/run-types/formats';
import type {FormatTransformCase} from './types.ts';
import {createFormatTransformFn} from '@mionjs/run-types';

type TrimLowerEmail = TF.Email<{transform: {trim: true; lowercase: true}}>;
type LowerTagged = {kind: 'a'; a: TF.Lowercase} | {kind: 'b'; b: TF.Uppercase};

export const CONTAINERS = {
  record_values: {
    title: 'Record<string, TF.Lowercase> — lowercases every value',
    formatTransform: () => createFormatTransformFn<Record<string, TF.Lowercase>>(),
    getCases: () => [{input: {a: 'ABC', b: 'Xy'}, expected: {a: 'abc', b: 'xy'}}],
  },
  record_declared_keys: {
    title: 'declared field next to an index signature — each key goes through its own type',
    formatTransform: () => createFormatTransformFn<{id: TF.Uppercase; [k: string]: string}>(),
    getCases: () => [{input: {id: 'ab', other: 'KEEP'}, expected: {id: 'AB', other: 'KEEP'}}],
  },
  record_in_array: {
    title: 'array of Record<string, TF.Lowercase> — lowercases each record',
    formatTransform: () => createFormatTransformFn<Record<string, TF.Lowercase>[]>(),
    getCases: () => [{input: [{a: 'ABC'}, {b: 'DE'}], expected: [{a: 'abc'}, {b: 'de'}]}],
  },
  map_keys_and_values: {
    title: 'Map<TF.Lowercase, TF.Uppercase> — rewrites keys and values',
    formatTransform: () => createFormatTransformFn<Map<TF.Lowercase, TF.Uppercase>>(),
    getCases: () => [{input: new Map([['KEY', 'val']]), expected: new Map([['key', 'VAL']])}],
  },
  set_items: {
    title: 'Set<TF.Lowercase> — rewrites each item',
    formatTransform: () => createFormatTransformFn<Set<TF.Lowercase>>(),
    getCases: () => [{input: new Set(['AB', 'Cd']), expected: new Set(['ab', 'cd'])}],
  },
  union_nullable: {
    title: '{a: TF.Lowercase | null} — reaches the string member, keeps null',
    formatTransform: () => createFormatTransformFn<{a: TF.Lowercase | null}>(),
    getCases: () => [
      {input: {a: 'ABC'}, expected: {a: 'abc'}},
      {input: {a: null}, expected: {a: null}},
    ],
  },
  union_number_member: {
    title: 'TF.Lowercase | number — a number stays as is',
    formatTransform: () => createFormatTransformFn<{a: TF.Lowercase | number; b: TF.Lowercase}>(),
    getCases: () => [
      {input: {a: 5, b: 'X'}, expected: {a: 5, b: 'x'}},
      {input: {a: 'Y', b: 'X'}, expected: {a: 'y', b: 'x'}},
    ],
  },
  union_keep_literal: {
    title: "TF.Lowercase | 'ADMIN' — a value the literal accepts is kept",
    formatTransform: () => createFormatTransformFn<{role: TF.Lowercase | 'ADMIN'}>(),
    getCases: () => [
      {input: {role: 'ADMIN'}, expected: {role: 'ADMIN'}},
      {input: {role: 'USER'}, expected: {role: 'user'}},
    ],
  },
  union_two_strings: {
    title: 'two transforming string members — the first whose check passes after its transform wins',
    formatTransform: () => createFormatTransformFn<{a: TF.Lowercase<{maxLength: 3}> | TF.Uppercase}>(),
    getCases: () => [
      {input: {a: 'ABC'}, expected: {a: 'abc'}},
      {input: {a: 'abcdef'}, expected: {a: 'ABCDEF'}},
    ],
  },
  union_untrimmed_email: {
    title: '{a: TrimLowerEmail} | null — an untrimmed email still reaches its member',
    formatTransform: () => createFormatTransformFn<{a: TrimLowerEmail} | null>(),
    getCases: () => [
      {input: {a: ' X@Y.COM '}, expected: {a: 'x@y.com'}},
      {input: null, expected: null},
    ],
  },
  union_discriminated: {
    title: 'discriminated object union — the tag picks the member',
    formatTransform: () => createFormatTransformFn<LowerTagged[]>(),
    getCases: () => [
      {
        input: [
          {kind: 'a', a: 'ABC'},
          {kind: 'b', b: 'xyz'},
        ],
        expected: [
          {kind: 'a', a: 'abc'},
          {kind: 'b', b: 'XYZ'},
        ],
      },
    ],
  },
  union_object_or_array: {
    title: '{a: TF.Lowercase} | string[] — an array is never read as the object',
    formatTransform: () => createFormatTransformFn<{v: {a: TF.Lowercase} | string[]}>(),
    getCases: () => [
      {input: {v: ['X']}, expected: {v: ['X']}},
      {input: {v: {a: 'X'}}, expected: {v: {a: 'x'}}},
    ],
  },
  union_map_or_object: {
    title: 'Map<string, TF.Lowercase> | {a: TF.Lowercase} — a Map goes to the Map member',
    formatTransform: () => createFormatTransformFn<{v: Map<string, TF.Lowercase> | {a: TF.Lowercase}}>(),
    getCases: () => [
      {input: {v: new Map([['k', 'AB']])}, expected: {v: new Map([['k', 'ab']])}},
      {input: {v: {a: 'AB'}}, expected: {v: {a: 'ab'}}},
    ],
  },
  union_date_or_object: {
    title: 'Date | {a: TF.Lowercase} — a Date stays as is',
    formatTransform: () => createFormatTransformFn<{v: Date | {a: TF.Lowercase}}>(),
    getCases: () => [
      {input: {v: new Date(0)}, expected: {v: new Date(0)}},
      {input: {v: {a: 'AB'}}, expected: {v: {a: 'ab'}}},
    ],
  },
  union_in_record: {
    title: 'Record<string, TF.Lowercase | null> — each value picks its member',
    formatTransform: () => createFormatTransformFn<Record<string, TF.Lowercase | null>>(),
    getCases: () => [{input: {a: 'AB', b: null}, expected: {a: 'ab', b: null}}],
  },
} as const satisfies Record<string, FormatTransformCase>;

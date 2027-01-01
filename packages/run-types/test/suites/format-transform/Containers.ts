import type * as TF from '@mionjs/run-types/formats';
import type {FormatTransformCase} from './types.ts';
import {rewriteFn} from '../../util/rewriteFn.ts';
import {createParseFn} from '@mionjs/run-types';

type TrimLowerEmail = TF.Email<{transform: {trim: true; lowercase: true}}>;
interface ContainersFormatNamed {
  a: TF.Lowercase;
}

export class ContainersFormatUser {
  name: TF.Lowercase = '' as TF.Lowercase;
}

function user(name: string): ContainersFormatUser {
  const made = new ContainersFormatUser();
  made.name = name as TF.Lowercase;
  return made;
}

type LowerTagged = {kind: 'a'; a: TF.Lowercase} | {kind: 'b'; b: TF.Uppercase};

export const CONTAINERS = {
  record_values: {
    title: 'Record<string, TF.Lowercase> — lowercases every value',
    formatTransform: () => rewriteFn<Record<string, TF.Lowercase>>(),
    parse: () => createParseFn<Record<string, TF.Lowercase>>(),
    getCases: () => [{input: {a: 'ABC', b: 'Xy'}, expected: {a: 'abc', b: 'xy'}}],
  },
  record_declared_keys: {
    title: 'declared field next to an index signature — each key goes through its own type',
    formatTransform: () => rewriteFn<{id: TF.Uppercase; [k: string]: TF.Lowercase | TF.Uppercase}>(),
    parse: () => createParseFn<{id: TF.Uppercase; [k: string]: TF.Lowercase | TF.Uppercase}>(),
    getCases: () => [{input: {id: 'ab', x: 'CD'}, expected: {id: 'AB', x: 'cd'}}],
  },
  record_template_key: {
    title: 'template-literal keys — only the keys the signature owns are rewritten',
    formatTransform: () => rewriteFn<Record<`x${string}`, TF.Lowercase> & Record<`y${string}`, string>>(),
    parse: () => createParseFn<Record<`x${string}`, TF.Lowercase> & Record<`y${string}`, string>>(),
    getCases: () => [{input: {x1: 'AB', y: 'CD'}, expected: {x1: 'ab', y: 'CD'}}],
  },
  record_readonly: {
    title: 'Readonly<Record<string, TF.Lowercase>> — still rewritten',
    formatTransform: () => rewriteFn<Readonly<Record<string, TF.Lowercase>>>(),
    parse: () => createParseFn<Readonly<Record<string, TF.Lowercase>>>(),
    getCases: () => [{input: {a: 'AB'}, expected: {a: 'ab'}}],
  },
  record_in_map: {
    title: 'Map of records of TF.Lowercase | null — a union inside a record inside a Map',
    formatTransform: () => rewriteFn<Map<string, Record<string, TF.Lowercase | null>>>(),
    parse: () => createParseFn<Map<string, Record<string, TF.Lowercase | null>>>(),
    // Typed as a record of nullable strings: scriptc takes no Map of `{a: string; b: null}` for a Map of records.
    getCases: () => [
      {
        input: new Map<string, Record<string, string | null>>([['k', {a: 'AB', b: null}]]),
        wire: [['k', {a: 'AB', b: null}]],
        expected: new Map<string, Record<string, string | null>>([['k', {a: 'ab', b: null}]]),
      },
    ],
  },
  record_in_array: {
    title: 'array of Record<string, TF.Lowercase> — lowercases each record',
    formatTransform: () => rewriteFn<Record<string, TF.Lowercase>[]>(),
    parse: () => createParseFn<Record<string, TF.Lowercase>[]>(),
    getCases: () => [{input: [{a: 'ABC'}, {b: 'DE'}], expected: [{a: 'abc'}, {b: 'de'}]}],
  },
  map_keys_and_values: {
    title: 'Map<TF.Lowercase, TF.Uppercase> — rewrites keys and values',
    formatTransform: () => rewriteFn<Map<TF.Lowercase, TF.Uppercase>>(),
    parse: () => createParseFn<Map<TF.Lowercase, TF.Uppercase>>(),
    getCases: () => [{input: new Map([['KEY', 'val']]), wire: [['KEY', 'val']], expected: new Map([['key', 'VAL']])}],
  },
  set_items: {
    title: 'Set<TF.Lowercase> — rewrites each item',
    formatTransform: () => rewriteFn<Set<TF.Lowercase>>(),
    parse: () => createParseFn<Set<TF.Lowercase>>(),
    getCases: () => [{input: new Set(['AB', 'Cd']), wire: ['AB', 'Cd'], expected: new Set(['ab', 'cd'])}],
  },
  readonly_map_keys_and_values: {
    title: 'ReadonlyMap<TF.Lowercase, TF.Uppercase> — rewrites keys and values',
    formatTransform: () => rewriteFn<ReadonlyMap<TF.Lowercase, TF.Uppercase>>(),
    parse: () => createParseFn<ReadonlyMap<TF.Lowercase, TF.Uppercase>>(),
    getCases: () => [{input: new Map([['KEY', 'val']]), wire: [['KEY', 'val']], expected: new Map([['key', 'VAL']])}],
  },
  readonly_set_in_positions: {
    title: 'ReadonlySet<TF.Lowercase> in a property, a list and a union — rewrites each item',
    formatTransform: () =>
      rewriteFn<{
        own: ReadonlySet<TF.Lowercase>;
        list: ReadonlySet<TF.Lowercase>[];
        either: ReadonlySet<TF.Lowercase> | null;
      }>(),
    parse: () =>
      createParseFn<{
        own: ReadonlySet<TF.Lowercase>;
        list: ReadonlySet<TF.Lowercase>[];
        either: ReadonlySet<TF.Lowercase> | null;
      }>(),
    getCases: () => [
      {
        input: {own: new Set(['AB']), list: [new Set(['CD'])], either: new Set(['EF'])},
        wire: {own: ['AB'], list: [['CD']], either: ['EF']},
        expected: {own: new Set(['ab']), list: [new Set(['cd'])], either: new Set(['ef'])},
      },
    ],
  },
  union_nullable: {
    title: '{a: TF.Lowercase | null} — reaches the string member, keeps null',
    formatTransform: () => rewriteFn<{a: TF.Lowercase | null}>(),
    parse: () => createParseFn<{a: TF.Lowercase | null}>(),
    getCases: () => [
      {input: {a: 'ABC'}, expected: {a: 'abc'}},
      {input: {a: null}, expected: {a: null}},
    ],
  },
  union_number_member: {
    title: 'TF.Lowercase | number — a number stays as is',
    formatTransform: () => rewriteFn<{a: TF.Lowercase | number; b: TF.Lowercase}>(),
    parse: () => createParseFn<{a: TF.Lowercase | number; b: TF.Lowercase}>(),
    getCases: () => [
      {input: {a: 5, b: 'X'}, expected: {a: 5, b: 'x'}},
      {input: {a: 'Y', b: 'X'}, expected: {a: 'y', b: 'x'}},
    ],
  },
  union_keep_literal: {
    title: "TF.Lowercase | 'ADMIN' — a value the literal accepts is kept",
    formatTransform: () => rewriteFn<{role: TF.Lowercase | 'ADMIN'}>(),
    parse: () => createParseFn<{role: TF.Lowercase | 'ADMIN'}>(),
    getCases: () => [
      {input: {role: 'ADMIN'}, expected: {role: 'ADMIN'}},
      {input: {role: 'USER'}, expected: {role: 'user'}},
    ],
  },
  union_two_strings: {
    title: 'two transforming string members — the first whose check passes after its transform wins',
    formatTransform: () => rewriteFn<{a: TF.Lowercase<{maxLength: 3}> | TF.Uppercase}>(),
    parse: () => createParseFn<{a: TF.Lowercase<{maxLength: 3}> | TF.Uppercase}>(),
    getCases: () => [
      {input: {a: 'ABC'}, expected: {a: 'abc'}},
      {input: {a: 'abcdef'}, expected: {a: 'ABCDEF'}},
    ],
  },
  union_untrimmed_email: {
    title: '{a: TrimLowerEmail} | null — an untrimmed email still reaches its member',
    formatTransform: () => rewriteFn<{a: TrimLowerEmail} | null>(),
    parse: () => createParseFn<{a: TrimLowerEmail} | null>(),
    getCases: () => [
      {input: {a: ' X@Y.COM '}, expected: {a: 'x@y.com'}},
      {input: null, expected: null},
    ],
  },
  union_discriminated: {
    title: 'discriminated object union — the tag picks the member',
    formatTransform: () => rewriteFn<LowerTagged[]>(),
    parse: () => createParseFn<LowerTagged[]>(),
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
    formatTransform: () => rewriteFn<{v: {a: TF.Lowercase} | string[]}>(),
    parse: () => createParseFn<{v: {a: TF.Lowercase} | string[]}>(),
    getCases: () => [
      {input: {v: ['X']}, expected: {v: ['X']}},
      {input: {v: {a: 'X'}}, expected: {v: {a: 'x'}}},
    ],
  },
  union_map_or_object: {
    title: 'Map<string, TF.Lowercase> | {a: TF.Lowercase} — a Map goes to the Map member',
    formatTransform: () => rewriteFn<{v: Map<string, TF.Lowercase> | {a: TF.Lowercase}}>(),
    parse: () => createParseFn<{v: Map<string, TF.Lowercase> | {a: TF.Lowercase}}>(),
    getCases: () => [
      {input: {v: new Map([['k', 'AB']])}, wire: {v: [['k', 'AB']]}, expected: {v: new Map([['k', 'ab']])}},
      {input: {v: {a: 'AB'}}, expected: {v: {a: 'ab'}}},
    ],
  },
  union_date_or_object: {
    title: 'Date | {a: TF.Lowercase} — a Date stays as is',
    formatTransform: () => rewriteFn<{v: Date | {a: TF.Lowercase}}>(),
    parse: () => createParseFn<{v: Date | {a: TF.Lowercase}}>(),
    getCases: () => [
      {input: {v: new Date(0)}, wire: {v: '1970-01-01T00:00:00.000Z'}, expected: {v: new Date(0)}},
      {input: {v: {a: 'AB'}}, expected: {v: {a: 'ab'}}},
    ],
  },
  union_class_or_null: {
    title: 'ContainersFormatUser | null — a class member is reached',
    formatTransform: () => rewriteFn<{v: ContainersFormatUser | null}>(),
    parse: () => createParseFn<{v: ContainersFormatUser | null}>(),
    getCases: () => [
      {input: {v: user('AB')}, wire: {v: {name: 'AB'}}, expected: {v: user('ab')}},
      {input: {v: null}, expected: {v: null}},
    ],
  },
  union_untagged_objects: {
    title: 'two objects with no tag — the one the value is valid for is picked',
    formatTransform: () => rewriteFn<{v: {a: TF.Lowercase} | {b: TF.Uppercase}}>(),
    parse: () => createParseFn<{v: {a: TF.Lowercase} | {b: TF.Uppercase}}>(),
    getCases: () => [
      {input: {v: {a: 'ab'}}, expected: {v: {a: 'ab'}}},
      {input: {v: {b: 'CD'}}, expected: {v: {b: 'CD'}}},
    ],
  },
  union_named_member: {
    title: 'a named object member — reached through its own function',
    formatTransform: () => rewriteFn<{v: ContainersFormatNamed | number}>(),
    parse: () => createParseFn<{v: ContainersFormatNamed | number}>(),
    getCases: () => [
      {input: {v: {a: 'AB'}}, expected: {v: {a: 'ab'}}},
      {input: {v: 3}, expected: {v: 3}},
    ],
  },
  union_array_or_null: {
    title: 'TF.Lowercase[] | null — an array member is rewritten',
    formatTransform: () => rewriteFn<{v: TF.Lowercase[] | null}>(),
    parse: () => createParseFn<{v: TF.Lowercase[] | null}>(),
    getCases: () => [
      {input: {v: ['AB', 'Cd']}, expected: {v: ['ab', 'cd']}},
      {input: {v: null}, expected: {v: null}},
    ],
  },
  union_set_or_null: {
    title: 'Set<TF.Lowercase> | null — a Set member is rewritten',
    formatTransform: () => rewriteFn<{v: Set<TF.Lowercase> | null}>(),
    parse: () => createParseFn<{v: Set<TF.Lowercase> | null}>(),
    getCases: () => [
      {input: {v: new Set(['AB'])}, wire: {v: ['AB']}, expected: {v: new Set(['ab'])}},
      {input: {v: null}, expected: {v: null}},
    ],
  },
  union_in_record: {
    title: 'Record<string, TF.Lowercase | null> — each value picks its member',
    formatTransform: () => rewriteFn<Record<string, TF.Lowercase | null>>(),
    parse: () => createParseFn<Record<string, TF.Lowercase | null>>(),
    getCases: () => [{input: {a: 'AB', b: null}, expected: {a: 'ab', b: null}}],
  },
} as const satisfies Record<string, FormatTransformCase>;

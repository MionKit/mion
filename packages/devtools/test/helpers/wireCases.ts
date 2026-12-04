// The wire-types case table: one row per wire rule, shared by wire-types.test.ts and wire-types-scriptc.test.ts.
import type {WireCase} from './wireTypes.ts';

const POINT = `export class Point {
  x: number;
  y: number;
  constructor(x: number, y: number) {
    this.x = x;
    this.y = y;
  }
  length(): number {
    return Math.hypot(this.x, this.y);
  }
}`;

export const CASES: readonly WireCase[] = [
  // ---- leaves ---------------------------------------------------------------
  {
    name: 'primitives',
    source: 'export type T = {s: string; n: number; b: boolean; z: null};',
    samples: "[{s: 'a', n: 1.5, b: true, z: null}]",
    W: '{b: boolean; n: number; s: string; z: null}',
    WP: '{b: boolean; n: number; s: string; z: null}',
    bad: ["{s: 'a', n: '1', b: true, z: null}"],
  },
  {
    // `JSON.stringify(undefined)` is no document, so the encoder wraps a root `undefined` or `void`.
    name: 'root_undefined',
    source: 'export type T = undefined;',
    samples: '[undefined]',
    W: '[null]',
    WP: '[null]',
    bad: ['null'],
  },
  {
    name: 'literals',
    source: "export type T = {s: 'a'; n: 1; b: true; big: 1n};",
    samples: "[{s: 'a', n: 1, b: true, big: 1n}]",
    W: "{b: true; big: '1'; n: 1; s: 'a'}",
    WP: "{b: true; big: '1'; n: 1; s: 'a'}",
    bad: ["{s: 'a', n: 1, b: true, big: '2'}"],
  },
  {
    name: 'bigint',
    source: 'export type T = {big: bigint; list: bigint[]};',
    samples: '[{big: 123456789012345678901234567890n, list: [-(2n ** 64n), 0n]}]',
    W: '{big: string; list: string[]}',
    WP: '{big: string; list: string[]}',
    bad: ['{big: 1, list: []}'],
  },
  {
    name: 'enums',
    // Type stripping runs no enum body, so the enums are declared: the wire reads only their member values.
    source: "declare enum Color {Red, Green}\ndeclare enum Dir {Up = 'up', Down = 'down'}\nexport type T = {c: Color; d: Dir};",
    samples: "[{c: 1 as Color, d: 'up' as Dir}]",
    W: '{c: W_Color; d: W_Dir}',
    WP: '{c: WP_Color; d: WP_Dir}',
    // Values in member name order: Green, Red and Down, Up.
    refs: {Color: '1 | 0', Dir: "'down' | 'up'"},
    bad: ["{c: 2, d: 'up'}", "{c: 0, d: 'left'}"],
  },
  {
    name: 'template_literal',
    source: 'export type T = {id: `user-${number}`};',
    samples: "[{id: 'user-7'}]",
    W: '{id: `user-${number}`}',
    WP: '{id: `user-${number}`}',
    bad: ["{id: 'admin-7'}"],
  },
  {
    name: 'written_untyped',
    source: 'export type T = {a: any; u: unknown; n: number};',
    samples: "[{a: 'x', u: [1], n: 1}]",
    W: '{a: unknown; n: number; u: unknown}',
    WP: '{a: unknown; n: number; u: unknown}',
    bad: ["{a: 1, u: 1, n: 'x'}"],
    untyped: true,
  },
  {
    name: 'broad_object',
    source: 'export type T = {o: object};',
    samples: '[{o: {k: 1}}]',
    W: '{o: object}',
    WP: '{o: unknown}',
    bad: ['{o: 1}'],
    untyped: true,
  },
  {
    name: 'natives',
    source: 'export type T = {d: Date; u: URL};',
    samples: "[{d: new Date(0), u: new URL('https://mion.io/a')}]",
    W: '{d: string; u: string}',
    WP: '{d: string; u: string}',
    bad: ['{d: 0, u: "x"}'],
  },
  {
    name: 'temporal',
    source: 'export type T = {d: Temporal.PlainDate};',
    samples: "[{d: Temporal.PlainDate.from('2024-01-02')}]",
    W: '{d: string}',
    WP: '{d: string}',
    bad: ['{d: 0}'],
  },
  {
    name: 'formats',
    source: "import type * as TF from '@mionjs/run-types/formats';\nexport type T = {e: TF.Email; n: TF.Int8};",
    samples: "[{e: 'a@b.io', n: 7}]",
    W: '{e: string; n: number}',
    WP: '{e: string; n: number}',
    bad: ['{e: 1, n: 7}'],
  },
  // ---- containers ------------------------------------------------------------
  {
    name: 'map_set',
    source: 'export type T = {m: Map<string, Date>; s: Set<bigint>};',
    samples: "[{m: new Map([['a', new Date(0)]]), s: new Set([1n])}]",
    W: '{m: [string, string][]; s: string[]}',
    WP: '{m: [string, string][]; s: string[]}',
    bad: ['{m: [["a"]], s: []}'],
  },
  {
    name: 'arrays',
    source: 'export type T = {d: Date[]; n: number[][]};',
    samples: '[{d: [new Date(0)], n: [[1], []]}]',
    W: '{d: string[]; n: number[][]}',
    WP: '{d: string[]; n: number[][]}',
    bad: ['{d: [0], n: []}'],
  },
  {
    name: 'tuple_fixed',
    source: 'export type T = [string, Date];',
    samples: "[['a', new Date(0)]]",
    W: '[string, string]',
    WP: '[string, string]',
    bad: ["['a']", "['a', 0]"],
  },
  {
    name: 'tuple_optional',
    source: 'export type T = [number, string?, Date?];',
    samples: "[[1], [1, 'a'], [1, 'a', new Date(0)], [1, undefined, new Date(0)]]",
    W: '[number, (string | null)?, (string | null)?]',
    WP: '[number] | [number, string | null] | [number, string | null, string | null]',
    bad: ["['1']", '[1, 2]'],
  },
  {
    name: 'tuple_rest',
    source: 'export type T = [Date, ...bigint[]];',
    samples: '[[new Date(0)], [new Date(0), 1n, 2n]]',
    W: '[string, ...string[]]',
    WP: 'string[]',
    bad: ['[0]', '["x", 1]'],
  },
  {
    name: 'tuple_optional_rest',
    source: 'export type T = [number, string?, ...boolean[]];',
    samples: "[[1], [1, 'a', true, false]]",
    W: '[number, (string | null)?, ...boolean[]]',
    WP: '(number | string | null | boolean)[]',
    bad: ["['1']"],
  },
  // ---- objects ---------------------------------------------------------------
  {
    name: 'optional_keys',
    source: 'export interface T {name: string; note?: string; at?: Date | undefined}',
    samples: "[{name: 'a'}, {name: 'b', note: 'n', at: new Date(0)}]",
    W: '{at?: string; name: string; note?: string}',
    WP: '{at?: string; name: string; note?: string}',
    bad: ['{note: "n"}', '{name: "a", at: 0}'],
  },
  {
    name: 'index_signature',
    source: 'export interface T {total: number; [player: string]: number}',
    samples: '[{total: 3, ann: 1, bob: 2}]',
    W: '{total: number; [key: string]: number}',
    WP: '{total: number; [key: string]: number}',
    bad: ['{total: 3, ann: "1"}'],
  },
  {
    name: 'class_data',
    source: `${POINT}\nexport type T = {p: Point};`,
    samples: '[{p: new Point(1, 2)}]',
    W: '{p: W_Point}',
    WP: '{p: WP_Point}',
    refs: {Point: '{x: number; y: number}'},
    bad: ['{p: {x: 1}}'],
  },
  {
    name: 'required_undefined_key',
    source: 'export type T = {a: string; u: undefined; v: void};',
    samples: "[{a: 'x', u: undefined, v: undefined}]",
    W: '{a: string; u?: null; v?: null}',
    WP: '{a: string; u?: null; v?: null}',
    bad: ['{a: 1}'],
  },
  {
    name: 'dropped_members',
    source: `export interface T {
  a: string;
  f: () => void;
  s: symbol;
  r: RegExp;
  greet(): string;
  [k: symbol]: string;
}`,
    samples: "[{a: 'x', f: () => {}, s: Symbol('s'), r: /a/, greet: () => 'hi'}]",
    W: '{a: string}',
    WP: '{a: string}',
    bad: ['{a: 1}'],
  },
  {
    // A Promise, a native with no data form and a `never` member drop; `__proto__` is never a property.
    name: 'dropped_opaque_members',
    source: `export interface T {
  a: string;
  p: Promise<number>;
  w: WeakMap<object, string>;
  n: never;
  '__proto__': string;
}`,
    samples: "[{a: 'x', p: Promise.resolve(1), w: new WeakMap()} as unknown as T]",
    W: '{a: string}',
    WP: '{a: string}',
    bad: ['{a: 1}'],
  },
  {
    name: 'dropped_index_signature',
    source: 'export type T = {[key: string]: () => void};',
    samples: '[{}]',
    W: '{}',
    WP: 'unknown',
    bad: ['null'],
    untyped: true,
  },
  {
    name: 'class_static',
    source: "export class Counter {\n  static total = 0;\n  a = 'x';\n}\nexport type T = {k: Counter};",
    samples: '[{k: new Counter()}]',
    W: '{k: W_Counter}',
    WP: '{k: WP_Counter}',
    refs: {Counter: '{a: string}'},
    bad: ['{k: {total: 0}}'],
  },
  {
    // An inherited name is written only when it is an own key, so the wire key is optional.
    name: 'guarded_key',
    source: 'export interface T {a: string; constructor: string}',
    samples: "[{a: 'x', constructor: 'c'}]",
    W: '{a: string; constructor?: string}',
    WP: '{a: string; constructor?: string}',
    bad: ['{constructor: "c"}'],
  },
  {
    name: 'undefined_item',
    source: 'export type T = (string | undefined)[];',
    samples: "[['a', undefined]]",
    W: '([0, null] | [1, string])[]',
    WP: '[number, null | string][]',
    bad: ['["a"]', '[[2, "a"]]'],
  },
  {
    name: 'recursive',
    source: 'export interface TreeNode {value: string; children: TreeNode[]}\nexport type T = TreeNode;',
    samples: "[{value: 'a', children: [{value: 'b', children: []}]}]",
    W: '{children: W_TreeNode[]; value: string}',
    WP: '{children: WP_TreeNode[]; value: string}',
    bad: ['{value: "a", children: [{value: 1, children: []}]}'],
  },
  // ---- unions ----------------------------------------------------------------
  {
    name: 'union_raw',
    source: "export type T = {a: 'x' | 'y'; b: string | number | null; c: {a: string} | string};",
    samples: "[{a: 'x', b: null, c: {a: 'q'}}, {a: 'y', b: 2, c: 'z'}]",
    // A raw union prints in the encoder's member order: simple members first, objects after.
    W: "{a: 'x' | 'y'; b: null | string | number; c: string | {a: string}}",
    WP: "{a: 'x' | 'y'; b: null | string | number; c: string | {a: string}}",
    bad: ["{a: 'z', b: null, c: 'z'}"],
  },
  {
    name: 'union_raw_record',
    source: 'export type T = Record<string, number> | {ok: true};',
    samples: '[{a: 1}, {ok: true}]',
    W: 'W_Record | {ok: true}',
    WP: 'WP_Record | {ok: true}',
    refs: {Record: '{[key: string]: number}'},
    bad: ['[0, {a: 1}]'],
  },
  {
    name: 'union_envelope',
    source: 'export type T = Date | number | string[];',
    samples: "[new Date(0), 7, ['a']]",
    W: '[0, number] | [1, string[]] | [2, string]',
    WP: '[number, number | string[] | string]',
    bad: ['7', "[0, 'x']", '[2, 7]'],
  },
  {
    name: 'union_undefined',
    source: 'export type T = string | undefined;',
    samples: "['a', undefined]",
    W: '[0, null] | [1, string]',
    WP: '[number, null | string]',
    bad: ["'a'", "[0, 'a']"],
  },
  {
    name: 'union_boolean_split',
    source: 'export type T = boolean | Date;',
    samples: '[true, false, new Date(0)]',
    W: '[0, false] | [1, true] | [2, string]',
    WP: '[number, false | true | string]',
    bad: ['[0, true]'],
  },
  {
    name: 'union_object_arm',
    source: 'export type T = {a: string; b: number} | {a: string} | Date;',
    samples: "[{a: 'x', b: 1}, {a: 'y'}, new Date(0)]",
    W: '[2, string] | [-1, {a: string; b?: number}]',
    WP: '[number, string | {a: string; b?: number}]',
    bad: ["[0, 'x']", '[-1, {b: 1}]'],
  },
  {
    name: 'union_sub_wrap_tagged',
    source: "export type T = {kind: 'c'; v: Date} | {kind: 's'; v: bigint} | string;",
    samples: "[{kind: 'c', v: new Date(0)}, {kind: 's', v: 5n}, 'plain']",
    W: "[0, string] | [-1, {kind: 'c' | 's'; v: [0, string] | [1, string]}]",
    WP: "[number, string | {kind: 'c' | 's'; v: [number, string]}]",
    bad: ["[-1, {kind: 'c', v: 'x'}]"],
  },
  {
    name: 'union_sub_wrap_untagged',
    source: 'export type T = {at: Date} | {at: bigint};',
    samples: '[{at: new Date(0)}, {at: 9n}]',
    W: '[-1, {at?: [0, string] | [1, string]}]',
    WP: '[number, {at?: [number, string]}]',
    bad: ["[-1, {at: 'x'}]"],
  },
  {
    name: 'union_same_text',
    source: 'export type T = Date | URL | string;',
    samples: "[new Date(0), new URL('https://mion.io/'), 'plain']",
    W: '[0, string] | [1, string] | [2, string]',
    WP: '[number, string]',
    bad: ["'plain'", '[0, 1]'],
  },
  {
    name: 'union_array_arms',
    source: 'export type T = string[] | number[] | Date;',
    samples: "[['a'], [1], new Date(0)]",
    W: '[0, string[]] | [1, number[]] | [2, string]',
    WP: '[number, (string | number)[] | string]',
    bad: ["[0, 'a']"],
  },
  {
    name: 'union_map_set',
    source: 'export type T = Map<string, Date> | Set<string> | number;',
    samples: "[new Map([['a', new Date(0)]]), new Set(['b']), 3]",
    W: '[0, number] | [1, [string, string][]] | [2, string[]]',
    WP: '[number, number | ([string, string] | string)[]]',
    bad: ['[1, ["a"]]'],
  },
  {
    name: 'union_named_class',
    source: `${POINT}\nexport type T = Point | string;`,
    samples: "[new Point(1, 2), 'a']",
    W: '[0, string] | [1, W_Point]',
    WP: '[number, string | WP_Point]',
    refs: {Point: '{x: number; y: number}'},
    bad: ["'a'"],
  },
  {
    name: 'union_nested_object',
    source: 'export type T = {x: {a: string} | {b: number}} | string;',
    samples: "[{x: {a: 'q'}}, {x: {b: 1}}, 'z']",
    W: '[0, string] | [-1, {x: {a: string} | {b: number}}]',
    WP: '[number, string | {x: {a: string} | {b: number}}]',
    bad: ["{x: {a: 'q'}}"],
  },
  {
    name: 'union_drops_non_data',
    source: 'export type T = {v: string | (() => void)};',
    samples: "[{v: 'a'}]",
    W: '{v: string}',
    WP: '{v: string}',
    bad: ['{v: 1}'],
  },
  {
    name: 'union_two_object_arms',
    source: `${POINT}\nexport type T = Point | {a: string} | Date;`,
    samples: "[new Point(1, 2), {a: 'x'}, new Date(0)]",
    W: '[0, W_Point] | [2, string] | [-1, {a: string}]',
    WP: null,
    bad: ['[1, {a: "x"}]'],
  },
  {
    name: 'union_untyped_member',
    source: 'export type T = {meta: unknown};',
    samples: '[{meta: 1}]',
    W: '{meta: unknown}',
    WP: '{meta: unknown}',
    bad: ['{}'],
    untyped: true,
  },
  // ---- named members in tuples (examples of the parse form rules) -----------
  {
    name: 'tuple_named_optional',
    source: 'export interface User {name: string}\nexport interface Address {city: string}\nexport type T = [User, Address?];',
    samples: "[[{name: 'a'}], [{name: 'a'}, {city: 'c'}]]",
    W: '[W_User, (W_Address | null)?]',
    WP: '[WP_User] | [WP_User, WP_Address | null]',
    bad: ['[]'],
  },
  {
    name: 'tuple_named_rest',
    source: 'export interface Order {id: number}\nexport type T = [Order, string?, ...string[]];',
    samples: "[[{id: 1}], [{id: 1}, 'a', 'b']]",
    W: '[W_Order, (string | null)?, ...string[]]',
    WP: '(WP_Order | string | null)[]',
    bad: ['[1]'],
  },
];

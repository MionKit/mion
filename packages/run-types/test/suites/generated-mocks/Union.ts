import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {LISTS, MEMBERS, runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

enum Level {
  Low = 1,
  High = 5,
}
enum Plan {
  Free = 'free',
  Paid = 'paid',
}
interface Cat {
  kind: 'cat';
  lives: number;
}
interface Dog {
  kind: 'dog';
  name?: string;
}
interface Owner {
  id: string;
  age: number | null;
  pet: Cat | Dog;
  nick?: string | number;
  active: boolean | 'unknown';
  tags: (string | null)[];
}

type Atomics = string | number | boolean | bigint | null | undefined;
type Literals = 'b' | 'a' | 3 | true | null | undefined;
type Unnamed = {kind: 'on'; since: number} | {kind: 'off'; reason: string | null};
type NoDiscriminator = {a: string} | {b: number; c?: boolean};
type Overlapping = {a: string} | {a: string; b: number} | {a: string; c?: boolean};
type EightArms = {k: 1} | {k: 2; a: string} | {k: 3} | {k: 4; b?: number} | {k: 5} | {k: 6} | {k: 7} | {k: 8; c: boolean};
type Lists = string[] | (number | null)[] | null;
type Containers = [number, string | null] | {[k: string]: number} | boolean;
type Slots = [string | number, boolean | null];
type Values = {[k: string]: string | number};
type Mixed = {id: number; [k: string]: string | number};
type MixedUnion = {id: string | number; [k: string]: string | number};
type MixedReadonly = {id: number; readonly [k: string]: string | number};
type Spread = {a: string} & ({b: number} | {c: number});
type Branded = (string | number) & {__brand: 'x'};
type BrandedTemplate = (`id-${number}` & {__brand: 'x'}) | number;
type BrandedEnum = Level & {__brand: 'level'};

const atomic = 'x' as string | number;
const atomics = 'x' as Atomics;
const literals = 'a' as Literals;
const levels = 'x' as Level | string;
const plans = 1 as Plan | number;
const template = 1 as `id-${number}` | number;
const brandedTemplate = 1 as BrandedTemplate;
const oneArm = 'x' as string | symbol;
const noValue = 'x' as {a: never} | string | number;
const pet = {kind: 'cat', lives: 9} as Cat | Dog;
const unnamed = {kind: 'on', since: 1} as Unnamed;
const noDiscriminator = {a: 'x'} as NoDiscriminator;
const overlapping = {a: 'x'} as Overlapping;
const eightArms = {k: 1} as EightArms;
const lists = ['x'] as Lists;
const containers = true as Containers;
const owner = {id: 'x', age: 1, pet: {kind: 'dog'}, active: true, tags: []} as Owner;
const slots = ['x', null] as Slots;
const values = {a: 'x'} as Values;
const mixed = {id: 1} as Mixed;
const mixedUnion = {id: 1} as MixedUnion;
const mixedReadonly = {id: 1} as MixedReadonly;
const mixedList = [{id: 1}] as Mixed[];
const spread = {a: 'x', b: 1} as Spread;
const branded = 'x' as Branded;
const brandedEnum = 1 as BrandedEnum;

/** Every arm, then an index with none. */
const everyArm = (count: number): Partial<MockOptions>[] => Array.from({length: count + 1}, (_, unionIndex) => ({unionIndex}));
export const TWO_ARMS: Partial<MockOptions>[] = [...everyArm(2), {unionIndex: -1}, {unionIndex: 0.5}, {unionIndex: NaN}];
/** Each slot reads its own pick. */
const slotBags: Partial<MockOptions> = {
  tupleOptions: [
    {...defaultMockOptions, unionIndex: 1},
    {...defaultMockOptions, unionIndex: 0},
  ],
};

export const UNION: Record<string, GeneratedMockCase> = {
  atomic: {
    title: 'two atomic arms',
    kind: 'union',
    static: () => ({mock: createMockDataFn<string | number>(), runType: runTypeOf(getRunTypeId<string | number>())}),
    value: () => ({mock: createMockDataFn(atomic), runType: runTypeOf(getRunTypeId(atomic))}),
    options: [...TWO_ARMS, {stringLength: 2, minNumber: 5, maxNumber: 6}],
  },
  atomics: {
    title: 'every atomic arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Atomics>(), runType: runTypeOf(getRunTypeId<Atomics>())}),
    value: () => ({mock: createMockDataFn(atomics), runType: runTypeOf(getRunTypeId(atomics))}),
    options: everyArm(7),
  },
  literals: {
    title: 'literal arms',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Literals>(), runType: runTypeOf(getRunTypeId<Literals>())}),
    value: () => ({mock: createMockDataFn(literals), runType: runTypeOf(getRunTypeId(literals))}),
    options: everyArm(6),
  },
  number_enum: {
    title: 'a number enum and a string',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Level | string>(), runType: runTypeOf(getRunTypeId<Level | string>())}),
    value: () => ({mock: createMockDataFn(levels), runType: runTypeOf(getRunTypeId(levels))}),
    options: [...everyArm(3), {enumIndex: 1}],
  },
  string_enum: {
    title: 'a string enum and a number',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Plan | number>(), runType: runTypeOf(getRunTypeId<Plan | number>())}),
    value: () => ({mock: createMockDataFn(plans), runType: runTypeOf(getRunTypeId(plans))}),
    options: [...everyArm(3), {enumIndex: 1}],
  },
  template: {
    title: 'a template literal arm',
    kind: 'union',
    static: () => ({
      mock: createMockDataFn<`id-${number}` | number>(),
      runType: runTypeOf(getRunTypeId<`id-${number}` | number>()),
    }),
    value: () => ({mock: createMockDataFn(template), runType: runTypeOf(getRunTypeId(template))}),
    options: TWO_ARMS,
  },
  branded_template: {
    title: 'a branded template literal arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<BrandedTemplate>(), runType: runTypeOf(getRunTypeId<BrandedTemplate>())}),
    value: () => ({mock: createMockDataFn(brandedTemplate), runType: runTypeOf(getRunTypeId(brandedTemplate))}),
    options: TWO_ARMS,
  },
  one_arm: {
    title: 'one arm left, still one draw',
    kind: 'union',
    static: () => ({mock: createMockDataFn<string | symbol>(), runType: runTypeOf(getRunTypeId<string | symbol>())}),
    value: () => ({mock: createMockDataFn(oneArm), runType: runTypeOf(getRunTypeId(oneArm))}),
    options: [...TWO_ARMS, {nonDataTypes: true}],
  },
  no_value_arm: {
    title: 'an arm no value fits is never picked',
    kind: 'union',
    static: () => ({
      mock: createMockDataFn<{a: never} | string | number>(),
      runType: runTypeOf(getRunTypeId<{a: never} | string | number>()),
    }),
    value: () => ({mock: createMockDataFn(noValue), runType: runTypeOf(getRunTypeId(noValue))}),
    options: [...TWO_ARMS, {nonDataTypes: true}],
  },
  named_objects: {
    title: 'named objects with a discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Cat | Dog>(), runType: runTypeOf(getRunTypeId<Cat | Dog>())}),
    value: () => ({mock: createMockDataFn(pet), runType: runTypeOf(getRunTypeId(pet))}),
    options: [...TWO_ARMS, ...MEMBERS],
  },
  unnamed_objects: {
    title: 'unnamed objects with a discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Unnamed>(), runType: runTypeOf(getRunTypeId<Unnamed>())}),
    value: () => ({mock: createMockDataFn(unnamed), runType: runTypeOf(getRunTypeId(unnamed))}),
    options: TWO_ARMS,
  },
  no_discriminator: {
    title: 'objects with no discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NoDiscriminator>(), runType: runTypeOf(getRunTypeId<NoDiscriminator>())}),
    value: () => ({mock: createMockDataFn(noDiscriminator), runType: runTypeOf(getRunTypeId(noDiscriminator))}),
    options: [...TWO_ARMS, ...MEMBERS],
  },
  overlapping: {
    title: 'objects that share members',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Overlapping>(), runType: runTypeOf(getRunTypeId<Overlapping>())}),
    value: () => ({mock: createMockDataFn(overlapping), runType: runTypeOf(getRunTypeId(overlapping))}),
    options: [...everyArm(3), ...MEMBERS],
  },
  eight_arms: {
    title: 'eight objects',
    kind: 'union',
    static: () => ({mock: createMockDataFn<EightArms>(), runType: runTypeOf(getRunTypeId<EightArms>())}),
    value: () => ({mock: createMockDataFn(eightArms), runType: runTypeOf(getRunTypeId(eightArms))}),
    options: everyArm(8),
  },
  lists: {
    title: 'two lists and null',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Lists>(), runType: runTypeOf(getRunTypeId<Lists>())}),
    value: () => ({mock: createMockDataFn(lists), runType: runTypeOf(getRunTypeId(lists))}),
    options: [...everyArm(3), ...LISTS],
  },
  containers: {
    title: 'a tuple, a record and a boolean',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Containers>(), runType: runTypeOf(getRunTypeId<Containers>())}),
    value: () => ({mock: createMockDataFn(containers), runType: runTypeOf(getRunTypeId(containers))}),
    options: [...everyArm(4), ...LISTS],
  },
  members: {
    title: 'unions in members, a list among them',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Owner>(), runType: runTypeOf(getRunTypeId<Owner>())}),
    value: () => ({mock: createMockDataFn(owner), runType: runTypeOf(getRunTypeId(owner))}),
    options: [...everyArm(2), ...MEMBERS, ...LISTS],
  },
  slots: {
    title: 'unions in tuple slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Slots>(), runType: runTypeOf(getRunTypeId<Slots>())}),
    value: () => ({mock: createMockDataFn(slots), runType: runTypeOf(getRunTypeId(slots))}),
    options: [...everyArm(3), slotBags],
  },
  values: {
    title: 'a record of a union',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Values>(), runType: runTypeOf(getRunTypeId<Values>())}),
    value: () => ({mock: createMockDataFn(values), runType: runTypeOf(getRunTypeId(values))}),
    options: [...TWO_ARMS, ...LISTS],
  },
  mixed: {
    title: 'an index of a union next to a member of one arm',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Mixed>(), runType: runTypeOf(getRunTypeId<Mixed>())}),
    value: () => ({mock: createMockDataFn(mixed), runType: runTypeOf(getRunTypeId(mixed))}),
    options: [...TWO_ARMS, ...LISTS],
  },
  mixed_union: {
    title: 'an index of a union next to a member of the same union',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MixedUnion>(), runType: runTypeOf(getRunTypeId<MixedUnion>())}),
    value: () => ({mock: createMockDataFn(mixedUnion), runType: runTypeOf(getRunTypeId(mixedUnion))}),
    options: LISTS,
  },
  mixed_readonly: {
    title: 'a readonly index of a union next to a member',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MixedReadonly>(), runType: runTypeOf(getRunTypeId<MixedReadonly>())}),
    value: () => ({mock: createMockDataFn(mixedReadonly), runType: runTypeOf(getRunTypeId(mixedReadonly))}),
    options: LISTS,
  },
  mixed_list: {
    title: 'a list of objects with a member and an index of a union',
    kind: 'array',
    static: () => ({mock: createMockDataFn<Mixed[]>(), runType: runTypeOf(getRunTypeId<Mixed[]>())}),
    value: () => ({mock: createMockDataFn(mixedList), runType: runTypeOf(getRunTypeId(mixedList))}),
    levels: 2,
    options: LISTS,
  },
  spread: {
    title: 'an intersection spread over a union',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Spread>(), runType: runTypeOf(getRunTypeId<Spread>())}),
    value: () => ({mock: createMockDataFn(spread), runType: runTypeOf(getRunTypeId(spread))}),
    options: TWO_ARMS,
  },
  branded: {
    title: 'a branded union',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Branded>(), runType: runTypeOf(getRunTypeId<Branded>())}),
    value: () => ({mock: createMockDataFn(branded), runType: runTypeOf(getRunTypeId(branded))}),
    options: TWO_ARMS,
  },
  branded_enum: {
    title: 'a branded enum is a union of its members',
    kind: 'union',
    static: () => ({mock: createMockDataFn<BrandedEnum>(), runType: runTypeOf(getRunTypeId<BrandedEnum>())}),
    value: () => ({mock: createMockDataFn(brandedEnum), runType: runTypeOf(getRunTypeId(brandedEnum))}),
    options: TWO_ARMS,
  },
};

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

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

/** The extra index has no arm. */
const everyArm = (count: number): Partial<MockOptions>[] => Array.from({length: count + 1}, (_, unionIndex) => ({unionIndex}));
export const TWO_ARMS: Partial<MockOptions>[] = [...everyArm(2), {unionIndex: -1}, {unionIndex: 0.5}, {unionIndex: NaN}];
const slotBags: Partial<MockOptions> = {
  tupleOptions: [
    {...defaultMockOptions, unionIndex: 1},
    {...defaultMockOptions, unionIndex: 0},
  ],
};

export const UNION: Record<string, MockCase> = {
  atomic: {
    title: 'two atomic arms',
    kind: 'union',
    static: () => ({mock: createMockDataFn<string | number>(), runType: getRunType<string | number>()}),
    value: () => ({mock: createMockDataFn(atomic), runType: getRunType(atomic)}),
    options: [...TWO_ARMS, {stringLength: 2, minNumber: 5, maxNumber: 6}],
  },
  atomics: {
    title: 'every atomic arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Atomics>(), runType: getRunType<Atomics>()}),
    value: () => ({mock: createMockDataFn(atomics), runType: getRunType(atomics)}),
    options: everyArm(7),
  },
  literals: {
    title: 'literal arms',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Literals>(), runType: getRunType<Literals>()}),
    value: () => ({mock: createMockDataFn(literals), runType: getRunType(literals)}),
    options: everyArm(6),
  },
  number_enum: {
    title: 'a number enum and a string',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Level | string>(), runType: getRunType<Level | string>()}),
    value: () => ({mock: createMockDataFn(levels), runType: getRunType(levels)}),
    options: [...everyArm(3), {enumIndex: 1}],
  },
  string_enum: {
    title: 'a string enum and a number',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Plan | number>(), runType: getRunType<Plan | number>()}),
    value: () => ({mock: createMockDataFn(plans), runType: getRunType(plans)}),
    options: [...everyArm(3), {enumIndex: 1}],
  },
  template: {
    title: 'a template literal arm',
    kind: 'union',
    static: () => ({
      mock: createMockDataFn<`id-${number}` | number>(),
      runType: getRunType<`id-${number}` | number>(),
    }),
    value: () => ({mock: createMockDataFn(template), runType: getRunType(template)}),
    options: TWO_ARMS,
  },
  branded_template: {
    title: 'a branded template literal arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<BrandedTemplate>(), runType: getRunType<BrandedTemplate>()}),
    value: () => ({mock: createMockDataFn(brandedTemplate), runType: getRunType(brandedTemplate)}),
    options: TWO_ARMS,
  },
  one_arm: {
    title: 'one arm left, still one draw',
    kind: 'union',
    static: () => ({mock: createMockDataFn<string | symbol>(), runType: getRunType<string | symbol>()}),
    value: () => ({mock: createMockDataFn(oneArm), runType: getRunType(oneArm)}),
    options: TWO_ARMS,
  },
  no_value_arm: {
    title: 'an arm no value fits is never picked',
    kind: 'union',
    static: () => ({
      mock: createMockDataFn<{a: never} | string | number>(),
      runType: getRunType<{a: never} | string | number>(),
    }),
    value: () => ({mock: createMockDataFn(noValue), runType: getRunType(noValue)}),
    options: TWO_ARMS,
  },
  named_objects: {
    title: 'named objects with a discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Cat | Dog>(), runType: getRunType<Cat | Dog>()}),
    value: () => ({mock: createMockDataFn(pet), runType: getRunType(pet)}),
    options: [...TWO_ARMS, ...MEMBERS],
  },
  unnamed_objects: {
    title: 'unnamed objects with a discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Unnamed>(), runType: getRunType<Unnamed>()}),
    value: () => ({mock: createMockDataFn(unnamed), runType: getRunType(unnamed)}),
    options: TWO_ARMS,
  },
  no_discriminator: {
    title: 'objects with no discriminator',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NoDiscriminator>(), runType: getRunType<NoDiscriminator>()}),
    value: () => ({mock: createMockDataFn(noDiscriminator), runType: getRunType(noDiscriminator)}),
    options: [...TWO_ARMS, ...MEMBERS],
  },
  overlapping: {
    title: 'objects that share members',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Overlapping>(), runType: getRunType<Overlapping>()}),
    value: () => ({mock: createMockDataFn(overlapping), runType: getRunType(overlapping)}),
    options: [...everyArm(3), ...MEMBERS],
  },
  eight_arms: {
    title: 'eight objects',
    kind: 'union',
    static: () => ({mock: createMockDataFn<EightArms>(), runType: getRunType<EightArms>()}),
    value: () => ({mock: createMockDataFn(eightArms), runType: getRunType(eightArms)}),
    options: everyArm(8),
  },
  lists: {
    title: 'two lists and null',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Lists>(), runType: getRunType<Lists>()}),
    value: () => ({mock: createMockDataFn(lists), runType: getRunType(lists)}),
    options: [...everyArm(3), ...LISTS],
  },
  containers: {
    title: 'a tuple, a record and a boolean',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Containers>(), runType: getRunType<Containers>()}),
    value: () => ({mock: createMockDataFn(containers), runType: getRunType(containers)}),
    options: [...everyArm(4), ...LISTS],
  },
  members: {
    title: 'unions in members, a list among them',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Owner>(), runType: getRunType<Owner>()}),
    value: () => ({mock: createMockDataFn(owner), runType: getRunType(owner)}),
    options: [...everyArm(2), ...MEMBERS, ...LISTS],
  },
  slots: {
    title: 'unions in tuple slots',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Slots>(), runType: getRunType<Slots>()}),
    value: () => ({mock: createMockDataFn(slots), runType: getRunType(slots)}),
    options: [...everyArm(3), slotBags],
  },
  values: {
    title: 'a record of a union',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Values>(), runType: getRunType<Values>()}),
    value: () => ({mock: createMockDataFn(values), runType: getRunType(values)}),
    options: [...TWO_ARMS, ...LISTS],
  },
  mixed: {
    title: 'an index of a union next to a member of one arm',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Mixed>(), runType: getRunType<Mixed>()}),
    value: () => ({mock: createMockDataFn(mixed), runType: getRunType(mixed)}),
    options: [...TWO_ARMS, ...LISTS],
  },
  mixed_union: {
    title: 'an index of a union next to a member of the same union',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MixedUnion>(), runType: getRunType<MixedUnion>()}),
    value: () => ({mock: createMockDataFn(mixedUnion), runType: getRunType(mixedUnion)}),
    options: LISTS,
  },
  mixed_readonly: {
    title: 'a readonly index of a union next to a member',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MixedReadonly>(), runType: getRunType<MixedReadonly>()}),
    value: () => ({mock: createMockDataFn(mixedReadonly), runType: getRunType(mixedReadonly)}),
    options: LISTS,
  },
  mixed_list: {
    title: 'a list of objects with a member and an index of a union',
    kind: 'array',
    static: () => ({mock: createMockDataFn<Mixed[]>(), runType: getRunType<Mixed[]>()}),
    value: () => ({mock: createMockDataFn(mixedList), runType: getRunType(mixedList)}),
    options: LISTS,
  },
  spread: {
    title: 'an intersection spread over a union',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Spread>(), runType: getRunType<Spread>()}),
    value: () => ({mock: createMockDataFn(spread), runType: getRunType(spread)}),
    options: TWO_ARMS,
  },
  branded: {
    title: 'a branded union',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Branded>(), runType: getRunType<Branded>()}),
    value: () => ({mock: createMockDataFn(branded), runType: getRunType(branded)}),
    options: TWO_ARMS,
  },
  branded_enum: {
    title: 'a branded enum is a union of its members',
    kind: 'union',
    static: () => ({mock: createMockDataFn<BrandedEnum>(), runType: getRunType<BrandedEnum>()}),
    value: () => ({mock: createMockDataFn(brandedEnum), runType: getRunType(brandedEnum)}),
    options: TWO_ARMS,
  },
};

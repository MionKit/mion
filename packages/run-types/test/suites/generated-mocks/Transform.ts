import {getRunTypeId, overrideFormatTransform} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';
import {LISTS, runTypeOf} from '../../util/generatedMockCase.ts';

// Each rewrite changes its value again when it runs twice.
type Name = TF.String<{maxLength: 951; mockSamples: ['A', 'B']}>;
type Lower = TF.String<{maxLength: 952; mockSamples: ['A', 'B']; transform: {lowercase: true}}>;
type Doubled = TF.String<{
  maxLength: 953;
  mockSamples: ['ab', 'b'];
  transform: {replaceAll: {searchValue: 'b'; replaceValue: 'bb'}};
}>;
type Score = TF.Number<{min: 1; max: 954}>;
type Names = TF.FormattedArray<string[], {minItems: 1; maxItems: 95}>;
type Item = {readonly itemText: string};
type Items = TF.FormattedArray<Item[], {minItems: 1; maxItems: 96}>;

overrideFormatTransform<Name>((value) => `${value}!` as never);
overrideFormatTransform<Lower>((value) => `${value}?` as never);
overrideFormatTransform<Score>((value) => (value + 1000) as never);
overrideFormatTransform<Names>((value) => [...value, 'end'] as never);
overrideFormatTransform<Item>((value) => ({itemText: `${value.itemText}!`}) as never);

type Holder = {name: Name; score?: Score; names: Names; either: Name | null};
type NameList = TF.FormattedArray<Name[], {minItems: 2; maxItems: 97}>;
type Branded = {text: Doubled; list: Doubled[]} & TF.FormatBrand<'ownBrand', {k: 1}>;
type BrandedList = Doubled[] & TF.FormatBrand<'ownBrandList', {k: 1}>;

const holder = {name: 'A', names: ['a'], either: null} as unknown as Holder;
const branded = {text: 'b', list: ['b']} as unknown as Branded;

export const TRANSFORM: Record<string, GeneratedMockCase> = {
  string: {
    title: 'a string with an own rewrite',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Name>(), runType: runTypeOf(getRunTypeId<Name>())}),
    value: () => ({mock: createMockDataFn('A' as Name), runType: runTypeOf(getRunTypeId('A' as Name))}),
  },
  string_in_place: {
    title: 'an own rewrite in place of the declared one',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Lower>(), runType: runTypeOf(getRunTypeId<Lower>())}),
    value: () => ({mock: createMockDataFn('a' as Lower), runType: runTypeOf(getRunTypeId('a' as Lower))}),
  },
  number: {
    title: 'a number with an own rewrite',
    refused: 'the rewrite leaves the limits',
    kind: 'number',
    static: () => ({mock: createMockDataFn<Score>(), runType: runTypeOf(getRunTypeId<Score>())}),
    value: () => ({mock: createMockDataFn(1 as Score), runType: runTypeOf(getRunTypeId(1 as Score))}),
  },
  list: {
    title: 'a formatted list with an own rewrite',
    kind: 'array',
    options: LISTS,
    static: () => ({mock: createMockDataFn<Names>(), runType: runTypeOf(getRunTypeId<Names>())}),
    value: () => ({mock: createMockDataFn(['a'] as Names), runType: runTypeOf(getRunTypeId(['a'] as Names))}),
  },
  list_of_items: {
    title: 'a formatted list of items with an own rewrite, which runs once',
    kind: 'array',
    options: LISTS,
    static: () => ({mock: createMockDataFn<NameList>(), runType: runTypeOf(getRunTypeId<NameList>())}),
    value: () => ({mock: createMockDataFn(['A', 'B'] as NameList), runType: runTypeOf(getRunTypeId(['A', 'B'] as NameList))}),
  },
  list_of_plain: {
    title: 'a formatted list of objects without a format, with an own rewrite',
    kind: 'array',
    options: LISTS,
    static: () => ({mock: createMockDataFn<Items>(), runType: runTypeOf(getRunTypeId<Items>())}),
    value: () => ({mock: createMockDataFn([] as Item[] as Items), runType: runTypeOf(getRunTypeId([] as Item[] as Items))}),
  },
  object: {
    title: 'an object of members with own rewrites',
    refused: 'the rewrite leaves the limits',
    kind: 'objectLiteral',
    options: [{optionalProbability: 0}, {optionalProbability: 1}],
    static: () => ({mock: createMockDataFn<Holder>(), runType: runTypeOf(getRunTypeId<Holder>())}),
    value: () => ({mock: createMockDataFn(holder), runType: runTypeOf(getRunTypeId(holder))}),
  },
  branded_object: {
    title: 'an object with an own brand: the rewrite of a member runs once',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Branded>(), runType: runTypeOf(getRunTypeId<Branded>())}),
    value: () => ({mock: createMockDataFn(branded), runType: runTypeOf(getRunTypeId(branded))}),
  },
  branded_list: {
    title: 'a list with an own brand: the rewrite of an item runs once',
    kind: 'array',
    options: LISTS,
    static: () => ({mock: createMockDataFn<BrandedList>(), runType: runTypeOf(getRunTypeId<BrandedList>())}),
    value: () => ({
      mock: createMockDataFn([] as Doubled[] as BrandedList),
      runType: runTypeOf(getRunTypeId([] as Doubled[] as BrandedList)),
    }),
  },
};

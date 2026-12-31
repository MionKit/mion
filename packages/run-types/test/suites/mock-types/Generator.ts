// Strings from a named generator, texts drawn again until they fit, and unions whose arm finds no value.

import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn, registerMockGenerator} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, runTypeOf} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    caseWord: true;
    caseUnregistered: true;
  }
}

registerMockGenerator('caseWord', ({random}) => ['ant', 'Badger', 'crocodile', 'éléphant'][random.int(0, 3)]!);

interface All {
  city: TF.String<{generator: 'city'}>;
  companyName: TF.String<{generator: 'companyName'}>;
  country: TF.String<{generator: 'country'}>;
  email: TF.String<{generator: 'email'}>;
  firstName: TF.String<{generator: 'firstName'}>;
  fullName: TF.String<{generator: 'fullName'}>;
  jobTitle: TF.String<{generator: 'jobTitle'}>;
  lastName: TF.String<{generator: 'lastName'}>;
  loremIpsum: TF.String<{generator: 'loremIpsum'}>;
  phoneCountryCode: TF.String<{generator: 'phoneCountryCode'}>;
  phoneNumber: TF.String<{generator: 'phoneNumber'}>;
  phoneNumberLocal: TF.String<{generator: 'phoneNumberLocal'}>;
  postcode: TF.String<{generator: 'postcode'}>;
  state: TF.String<{generator: 'state'}>;
  streetAddress: TF.String<{generator: 'streetAddress'}>;
}
type Bounds = TF.String<{generator: 'fullName'; minLength: 6; maxLength: 11}>;
type Length = TF.String<{generator: 'postcode'; length: 5}>;
type LengthEmpty = TF.String<{generator: 'city'; length: 0}>;
type Pattern = TF.String<{generator: 'streetAddress'; pattern: {source: '^[1-9]'}; maxLength: 30}>;
type AllowedChars = TF.String<{generator: 'city'; allowedChars: {val: 'abcdeLisbon'; ignoreCase: true}; maxLength: 12}>;
type DisallowedChars = TF.String<{generator: 'country'; disallowedChars: {val: 'aeioué"'}; maxLength: 20}>;
type DisallowedValues = TF.String<{generator: 'state'; disallowedValues: {val: ['Oregon', 'texas']; ignoreCase: true}}>;
type Rewritten = TF.Uppercase<{generator: 'lastName'; maxLength: 9}>;
type NoValue = TF.String<{generator: 'city'; pattern: {source: '^[0-9]+!$'}}>;
type Custom = TF.String<{generator: 'caseWord'}>;
type CustomBounds = TF.String<{generator: 'caseWord'; minLength: 5; maxLength: 7}>;
type Unregistered = TF.String<{generator: 'caseUnregistered'}>;
type InEmail = TF.EmailParts<{maxLength: 40; localPart: {generator: 'firstName'; maxLength: 10}}>;
type InEmailBounds = TF.EmailParts<{maxLength: 14; localPart: {generator: 'firstName'; maxLength: 10}}>;
type CustomInEmail = TF.EmailParts<{maxLength: 16; localPart: {generator: 'caseWord'; maxLength: 6}}>;
type Domain = TF.Domain<{mockSamples: ['a.io', 'longer.example.com', 'b.deve']; maxLength: 6}>;
type DomainPartsMin = TF.DomainParts<{
  minLength: 8;
  maxLength: 90;
  names: {maxLength: 9; mockSamples: ['ana', 'roberta']};
  tld: {maxLength: 4; mockSamples: ['net', 'io']};
}>;
type EmailBounds = TF.Email<{minLength: 13; maxLength: 16}>;
type UrlShort = TF.StringUrl<{maxLength: 19}>;
type EmailNever = TF.EmailParts<{maxLength: 8; localPart: {minLength: 1; maxLength: 5}}>;
type EmptySamples = TF.String<{pattern: {source: '^[a-z]{4}$'; mockSamples: ['abcd']}; mockSamples: []}>;
type NoSample = TF.String<{pattern: {source: '^[a-z]{4}$'}; mockSamples: ['abcd']; maxLength: 3}>;
type Places = {word: Custom; mail?: EmailBounds; names: Bounds[]; pair: [Domain, Bounds?]; deep: {url?: UrlShort}};
type Words = {[key: string]: Custom | Bounds};
type NextArm = EmailNever | number;
type NextArmGenerator = NoValue | boolean | {a: NoValue};
type NoArm = NoValue | {a: EmailNever};
type Middle = {b: number} | {a: NoValue} | {c: boolean};
type Last = {b: number} | {d: {a: [EmailNever]}};
type Nested = {a: EmailNever | NoValue} | null;
type OtherError = Unregistered | {a: NoSample} | null;
type Picked = {a: EmailNever} | {b: number};
type InList = (EmailNever | {word: Custom} | null)[];
interface Loop {
  next: Loop | EmailNever | null;
  name: Custom | NoValue;
}
type LoopArms = Loop | EmailNever | null;
const all = {
  city: 'x',
  companyName: 'x',
  country: 'x',
  email: 'x',
  firstName: 'x',
  fullName: 'x',
  jobTitle: 'x',
  lastName: 'x',
  loremIpsum: 'x',
  phoneCountryCode: 'x',
  phoneNumber: 'x',
  phoneNumberLocal: 'x',
  postcode: 'x',
  state: 'x',
  streetAddress: 'x',
} as All;
const bounds = 'x' as Bounds;
const length = 'x' as Length;
const lengthEmpty = 'x' as LengthEmpty;
const pattern = 'x' as Pattern;
const allowedChars = 'x' as AllowedChars;
const disallowedChars = 'x' as DisallowedChars;
const disallowedValues = 'x' as DisallowedValues;
const rewritten = 'x' as Rewritten;
const noValue = 'x' as NoValue;
const custom = 'x' as Custom;
const customBounds = 'x' as CustomBounds;
const unregistered = 'x' as Unregistered;
const inEmail = 'x' as InEmail;
const inEmailBounds = 'x' as InEmailBounds;
const customInEmail = 'x' as CustomInEmail;
const domain = 'x' as Domain;
const domainPartsMin = 'x' as DomainPartsMin;
const emailBounds = 'x' as EmailBounds;
const urlShort = 'x' as UrlShort;
const emailNever = 'x' as EmailNever;
const emptySamples = 'x' as EmptySamples;
const noSample = 'x' as NoSample;
const places = {word: 'x', names: [], pair: ['x'], deep: {}} as Places;
const words = {} as Words;
const nextArm = 1 as NextArm;
const nextArmGenerator = true as NextArmGenerator;
const noArm = 'x' as NoArm;
const middle = {b: 1} as Middle;
const last = {b: 1} as Last;
const nested = null as Nested;
const otherError = null as OtherError;
const picked = {b: 1} as Picked;
const inList = [] as InList;
const loopArms = null as LoopArms;

export const GENERATOR_STRING: Record<string, MockCase> = {
  generator_all: {
    title: 'every built-in generator',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<All>(), runType: runTypeOf(getRunTypeId<All>())}),
    value: () => ({mock: createMockDataFn(all), runType: runTypeOf(getRunTypeId(all))}),
  },
  generator_bounds: {
    title: 'a generator between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Bounds>(), runType: runTypeOf(getRunTypeId<Bounds>())}),
    value: () => ({mock: createMockDataFn(bounds), runType: runTypeOf(getRunTypeId(bounds))}),
  },
  generator_length: {
    title: 'a generator of one length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Length>(), runType: runTypeOf(getRunTypeId<Length>())}),
    value: () => ({mock: createMockDataFn(length), runType: runTypeOf(getRunTypeId(length))}),
  },
  generator_length_empty: {
    title: 'a generator of no length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LengthEmpty>(), runType: runTypeOf(getRunTypeId<LengthEmpty>())}),
    value: () => ({mock: createMockDataFn(lengthEmpty), runType: runTypeOf(getRunTypeId(lengthEmpty))}),
  },
  generator_pattern: {
    title: 'a generator beside a pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Pattern>(), runType: runTypeOf(getRunTypeId<Pattern>())}),
    value: () => ({mock: createMockDataFn(pattern), runType: runTypeOf(getRunTypeId(pattern))}),
  },
  generator_allowed_chars: {
    title: 'a generator in a character set',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedChars>(), runType: runTypeOf(getRunTypeId<AllowedChars>())}),
    value: () => ({mock: createMockDataFn(allowedChars), runType: runTypeOf(getRunTypeId(allowedChars))}),
  },
  generator_disallowed_chars: {
    title: 'a generator without some characters',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedChars>(), runType: runTypeOf(getRunTypeId<DisallowedChars>())}),
    value: () => ({mock: createMockDataFn(disallowedChars), runType: runTypeOf(getRunTypeId(disallowedChars))}),
  },
  generator_disallowed_values: {
    title: 'a generator without some values',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedValues>(), runType: runTypeOf(getRunTypeId<DisallowedValues>())}),
    value: () => ({mock: createMockDataFn(disallowedValues), runType: runTypeOf(getRunTypeId(disallowedValues))}),
  },
  generator_rewritten: {
    title: 'a generator whose value is rewritten',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Rewritten>(), runType: runTypeOf(getRunTypeId<Rewritten>())}),
    value: () => ({mock: createMockDataFn(rewritten), runType: runTypeOf(getRunTypeId(rewritten))}),
  },
  generator_no_value: {
    title: 'a generator no value of which fits',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<NoValue>(), runType: runTypeOf(getRunTypeId<NoValue>())}),
    value: () => ({mock: createMockDataFn(noValue), runType: runTypeOf(getRunTypeId(noValue))}),
  },
  generator_custom: {
    title: 'a registered generator',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Custom>(), runType: runTypeOf(getRunTypeId<Custom>())}),
    value: () => ({mock: createMockDataFn(custom), runType: runTypeOf(getRunTypeId(custom))}),
  },
  generator_custom_bounds: {
    title: 'a registered generator between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CustomBounds>(), runType: runTypeOf(getRunTypeId<CustomBounds>())}),
    value: () => ({mock: createMockDataFn(customBounds), runType: runTypeOf(getRunTypeId(customBounds))}),
  },
  generator_unregistered: {
    title: 'a generator nobody registered',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<Unregistered>(), runType: runTypeOf(getRunTypeId<Unregistered>())}),
    value: () => ({mock: createMockDataFn(unregistered), runType: runTypeOf(getRunTypeId(unregistered))}),
  },
  generator_in_email: {
    title: 'a generator in an email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<InEmail>(), runType: runTypeOf(getRunTypeId<InEmail>())}),
    value: () => ({mock: createMockDataFn(inEmail), runType: runTypeOf(getRunTypeId(inEmail))}),
  },
  generator_in_email_bounds: {
    title: 'a generator in an email of few lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<InEmailBounds>(), runType: runTypeOf(getRunTypeId<InEmailBounds>())}),
    value: () => ({mock: createMockDataFn(inEmailBounds), runType: runTypeOf(getRunTypeId(inEmailBounds))}),
  },
  generator_custom_in_email: {
    title: 'a registered generator in an email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CustomInEmail>(), runType: runTypeOf(getRunTypeId<CustomInEmail>())}),
    value: () => ({mock: createMockDataFn(customInEmail), runType: runTypeOf(getRunTypeId(customInEmail))}),
  },
};

export const REDRAWN_STRING: Record<string, MockCase> = {
  redrawn_domain: {
    title: 'a domain some samples of which are too long',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Domain>(), runType: runTypeOf(getRunTypeId<Domain>())}),
    value: () => ({mock: createMockDataFn(domain), runType: runTypeOf(getRunTypeId(domain))}),
  },
  redrawn_domain_parts: {
    title: 'domain parts too short at times',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainPartsMin>(), runType: runTypeOf(getRunTypeId<DomainPartsMin>())}),
    value: () => ({mock: createMockDataFn(domainPartsMin), runType: runTypeOf(getRunTypeId(domainPartsMin))}),
  },
  redrawn_email: {
    title: 'an email between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailBounds>(), runType: runTypeOf(getRunTypeId<EmailBounds>())}),
    value: () => ({mock: createMockDataFn(emailBounds), runType: runTypeOf(getRunTypeId(emailBounds))}),
  },
  redrawn_url: {
    title: 'a short url',
    kind: 'string',
    static: () => ({mock: createMockDataFn<UrlShort>(), runType: runTypeOf(getRunTypeId<UrlShort>())}),
    value: () => ({mock: createMockDataFn(urlShort), runType: runTypeOf(getRunTypeId(urlShort))}),
  },
  redrawn_never: {
    title: 'samples that never fit',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailNever>(), runType: runTypeOf(getRunTypeId<EmailNever>())}),
    value: () => ({mock: createMockDataFn(emailNever), runType: runTypeOf(getRunTypeId(emailNever))}),
  },
  empty_samples: {
    title: 'an empty sample list beside the samples of a pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmptySamples>(), runType: runTypeOf(getRunTypeId<EmptySamples>())}),
    value: () => ({mock: createMockDataFn(emptySamples), runType: runTypeOf(getRunTypeId(emptySamples))}),
  },
  no_sample: {
    title: 'a pattern none of whose samples fit, with the build error turned off',
    throws: true,
    kind: 'string',
    // @mion-downgrade-error format-sample-out-of-bounds
    static: () => ({mock: createMockDataFn<NoSample>(), runType: runTypeOf(getRunTypeId<NoSample>())}),
    // @mion-downgrade-error format-sample-out-of-bounds
    value: () => ({mock: createMockDataFn(noSample), runType: runTypeOf(getRunTypeId(noSample))}),
  },
};

export const GENERATOR_NESTED: Record<string, MockCase> = {
  nested_members: {
    title: 'generators and redrawn texts in each kind of place',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Places>(), runType: runTypeOf(getRunTypeId<Places>())}),
    value: () => ({mock: createMockDataFn(places), runType: runTypeOf(getRunTypeId(places))}),
    options: LISTS,
  },
  nested_index: {
    title: 'a generator under any key',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Words>(), runType: runTypeOf(getRunTypeId<Words>())}),
    value: () => ({mock: createMockDataFn(words), runType: runTypeOf(getRunTypeId(words))}),
    options: LISTS,
  },
};

export const SAMPLING_UNION: Record<string, MockCase> = {
  union_next_arm: {
    title: 'an arm that never fits beside one that does',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NextArm>(), runType: runTypeOf(getRunTypeId<NextArm>())}),
    value: () => ({mock: createMockDataFn(nextArm), runType: runTypeOf(getRunTypeId(nextArm))}),
  },
  union_next_arm_generator: {
    title: 'a generator arm that never fits, twice',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NextArmGenerator>(), runType: runTypeOf(getRunTypeId<NextArmGenerator>())}),
    value: () => ({mock: createMockDataFn(nextArmGenerator), runType: runTypeOf(getRunTypeId(nextArmGenerator))}),
  },
  union_no_arm: {
    title: 'no arm fits: the last error is thrown',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<NoArm>(), runType: runTypeOf(getRunTypeId<NoArm>())}),
    value: () => ({mock: createMockDataFn(noArm), runType: runTypeOf(getRunTypeId(noArm))}),
  },
  union_middle: {
    title: 'the arm in the middle never fits',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<Middle>(), runType: runTypeOf(getRunTypeId<Middle>())}),
    value: () => ({mock: createMockDataFn(middle), runType: runTypeOf(getRunTypeId(middle))}),
    options: [{}, {unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
  },
  union_last: {
    title: 'the last arm never fits',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Last>(), runType: runTypeOf(getRunTypeId<Last>())}),
    value: () => ({mock: createMockDataFn(last), runType: runTypeOf(getRunTypeId(last))}),
  },
  union_nested: {
    title: 'a union in a union arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Nested>(), runType: runTypeOf(getRunTypeId<Nested>())}),
    value: () => ({mock: createMockDataFn(nested), runType: runTypeOf(getRunTypeId(nested))}),
  },
  union_other_error: {
    title: 'a plain error stops at its arm',
    throws: true,
    kind: 'union',
    // @mion-downgrade-error format-sample-out-of-bounds
    static: () => ({mock: createMockDataFn<OtherError>(), runType: runTypeOf(getRunTypeId<OtherError>())}),
    // @mion-downgrade-error format-sample-out-of-bounds
    value: () => ({mock: createMockDataFn(otherError), runType: runTypeOf(getRunTypeId(otherError))}),
  },
  union_picked: {
    title: 'an arm the caller picks is not left',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<Picked>(), runType: runTypeOf(getRunTypeId<Picked>())}),
    value: () => ({mock: createMockDataFn(picked), runType: runTypeOf(getRunTypeId(picked))}),
    options: [{unionIndex: 0}, {unionIndex: 1}],
  },
  union_in_lists: {
    title: 'unions in a list',
    kind: 'array',
    static: () => ({mock: createMockDataFn<InList>(), runType: runTypeOf(getRunTypeId<InList>())}),
    value: () => ({mock: createMockDataFn(inList), runType: runTypeOf(getRunTypeId(inList))}),
    options: LISTS,
  },
  union_recursive: {
    title: 'arms that loop, and one that never fits',
    kind: 'union',
    static: () => ({mock: createMockDataFn<LoopArms>(), runType: runTypeOf(getRunTypeId<LoopArms>())}),
    value: () => ({mock: createMockDataFn(loopArms), runType: runTypeOf(getRunTypeId(loopArms))}),
    options: [{maxMockRecursion: 1}, {maxMockRecursion: 3}],
  },
};

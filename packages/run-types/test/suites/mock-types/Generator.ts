// Strings from a named generator, texts drawn again until they fit, and unions whose arm finds no value.

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn, registerMockGenerator} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS} from '../../util/mockCase.ts';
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
    static: () => ({mock: createMockDataFn<All>(), runType: getRunType<All>()}),
    value: () => ({mock: createMockDataFn(all), runType: getRunType(all)}),
  },
  generator_bounds: {
    title: 'a generator between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Bounds>(), runType: getRunType<Bounds>()}),
    value: () => ({mock: createMockDataFn(bounds), runType: getRunType(bounds)}),
  },
  generator_length: {
    title: 'a generator of one length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Length>(), runType: getRunType<Length>()}),
    value: () => ({mock: createMockDataFn(length), runType: getRunType(length)}),
  },
  generator_length_empty: {
    title: 'a generator of no length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LengthEmpty>(), runType: getRunType<LengthEmpty>()}),
    value: () => ({mock: createMockDataFn(lengthEmpty), runType: getRunType(lengthEmpty)}),
  },
  generator_pattern: {
    title: 'a generator beside a pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Pattern>(), runType: getRunType<Pattern>()}),
    value: () => ({mock: createMockDataFn(pattern), runType: getRunType(pattern)}),
  },
  generator_allowed_chars: {
    title: 'a generator in a character set',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedChars>(), runType: getRunType<AllowedChars>()}),
    value: () => ({mock: createMockDataFn(allowedChars), runType: getRunType(allowedChars)}),
  },
  generator_disallowed_chars: {
    title: 'a generator without some characters',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedChars>(), runType: getRunType<DisallowedChars>()}),
    value: () => ({mock: createMockDataFn(disallowedChars), runType: getRunType(disallowedChars)}),
  },
  generator_disallowed_values: {
    title: 'a generator without some values',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedValues>(), runType: getRunType<DisallowedValues>()}),
    value: () => ({mock: createMockDataFn(disallowedValues), runType: getRunType(disallowedValues)}),
  },
  generator_rewritten: {
    title: 'a generator whose value is rewritten',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Rewritten>(), runType: getRunType<Rewritten>()}),
    value: () => ({mock: createMockDataFn(rewritten), runType: getRunType(rewritten)}),
  },
  generator_no_value: {
    title: 'a generator no value of which fits',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<NoValue>(), runType: getRunType<NoValue>()}),
    value: () => ({mock: createMockDataFn(noValue), runType: getRunType(noValue)}),
  },
  generator_custom: {
    title: 'a registered generator',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Custom>(), runType: getRunType<Custom>()}),
    value: () => ({mock: createMockDataFn(custom), runType: getRunType(custom)}),
  },
  generator_custom_bounds: {
    title: 'a registered generator between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CustomBounds>(), runType: getRunType<CustomBounds>()}),
    value: () => ({mock: createMockDataFn(customBounds), runType: getRunType(customBounds)}),
  },
  generator_unregistered: {
    title: 'a generator nobody registered',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<Unregistered>(), runType: getRunType<Unregistered>()}),
    value: () => ({mock: createMockDataFn(unregistered), runType: getRunType(unregistered)}),
  },
  generator_in_email: {
    title: 'a generator in an email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<InEmail>(), runType: getRunType<InEmail>()}),
    value: () => ({mock: createMockDataFn(inEmail), runType: getRunType(inEmail)}),
  },
  generator_in_email_bounds: {
    title: 'a generator in an email of few lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<InEmailBounds>(), runType: getRunType<InEmailBounds>()}),
    value: () => ({mock: createMockDataFn(inEmailBounds), runType: getRunType(inEmailBounds)}),
  },
  generator_custom_in_email: {
    title: 'a registered generator in an email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CustomInEmail>(), runType: getRunType<CustomInEmail>()}),
    value: () => ({mock: createMockDataFn(customInEmail), runType: getRunType(customInEmail)}),
  },
};

export const REDRAWN_STRING: Record<string, MockCase> = {
  redrawn_domain: {
    title: 'a domain some samples of which are too long',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Domain>(), runType: getRunType<Domain>()}),
    value: () => ({mock: createMockDataFn(domain), runType: getRunType(domain)}),
  },
  redrawn_domain_parts: {
    title: 'domain parts too short at times',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainPartsMin>(), runType: getRunType<DomainPartsMin>()}),
    value: () => ({mock: createMockDataFn(domainPartsMin), runType: getRunType(domainPartsMin)}),
  },
  redrawn_email: {
    title: 'an email between two lengths',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailBounds>(), runType: getRunType<EmailBounds>()}),
    value: () => ({mock: createMockDataFn(emailBounds), runType: getRunType(emailBounds)}),
  },
  redrawn_url: {
    title: 'a short url',
    kind: 'string',
    static: () => ({mock: createMockDataFn<UrlShort>(), runType: getRunType<UrlShort>()}),
    value: () => ({mock: createMockDataFn(urlShort), runType: getRunType(urlShort)}),
  },
  redrawn_never: {
    title: 'samples that never fit',
    throws: true,
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailNever>(), runType: getRunType<EmailNever>()}),
    value: () => ({mock: createMockDataFn(emailNever), runType: getRunType(emailNever)}),
  },
  empty_samples: {
    title: 'an empty sample list beside the samples of a pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmptySamples>(), runType: getRunType<EmptySamples>()}),
    value: () => ({mock: createMockDataFn(emptySamples), runType: getRunType(emptySamples)}),
  },
  no_sample: {
    title: 'a pattern none of whose samples fit, with the build error turned off',
    throws: true,
    kind: 'string',
    // @mion-downgrade-error format-sample-out-of-bounds
    static: () => ({mock: createMockDataFn<NoSample>(), runType: getRunType<NoSample>()}),
    // @mion-downgrade-error format-sample-out-of-bounds
    value: () => ({mock: createMockDataFn(noSample), runType: getRunType(noSample)}),
  },
};

export const GENERATOR_NESTED: Record<string, MockCase> = {
  nested_members: {
    title: 'generators and redrawn texts in each kind of place',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Places>(), runType: getRunType<Places>()}),
    value: () => ({mock: createMockDataFn(places), runType: getRunType(places)}),
    options: LISTS,
  },
  nested_index: {
    title: 'a generator under any key',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Words>(), runType: getRunType<Words>()}),
    value: () => ({mock: createMockDataFn(words), runType: getRunType(words)}),
    options: LISTS,
  },
};

export const SAMPLING_UNION: Record<string, MockCase> = {
  union_next_arm: {
    title: 'an arm that never fits beside one that does',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NextArm>(), runType: getRunType<NextArm>()}),
    value: () => ({mock: createMockDataFn(nextArm), runType: getRunType(nextArm)}),
  },
  union_next_arm_generator: {
    title: 'a generator arm that never fits, twice',
    kind: 'union',
    static: () => ({mock: createMockDataFn<NextArmGenerator>(), runType: getRunType<NextArmGenerator>()}),
    value: () => ({mock: createMockDataFn(nextArmGenerator), runType: getRunType(nextArmGenerator)}),
  },
  union_no_arm: {
    title: 'no arm fits: the last error is thrown',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<NoArm>(), runType: getRunType<NoArm>()}),
    value: () => ({mock: createMockDataFn(noArm), runType: getRunType(noArm)}),
  },
  union_middle: {
    title: 'the arm in the middle never fits',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<Middle>(), runType: getRunType<Middle>()}),
    value: () => ({mock: createMockDataFn(middle), runType: getRunType(middle)}),
    options: [{}, {unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
  },
  union_last: {
    title: 'the last arm never fits',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Last>(), runType: getRunType<Last>()}),
    value: () => ({mock: createMockDataFn(last), runType: getRunType(last)}),
  },
  union_nested: {
    title: 'a union in a union arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Nested>(), runType: getRunType<Nested>()}),
    value: () => ({mock: createMockDataFn(nested), runType: getRunType(nested)}),
  },
  union_other_error: {
    title: 'a plain error stops at its arm',
    throws: true,
    kind: 'union',
    // @mion-downgrade-error format-sample-out-of-bounds
    static: () => ({mock: createMockDataFn<OtherError>(), runType: getRunType<OtherError>()}),
    // @mion-downgrade-error format-sample-out-of-bounds
    value: () => ({mock: createMockDataFn(otherError), runType: getRunType(otherError)}),
  },
  union_picked: {
    title: 'an arm the caller picks is not left',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<Picked>(), runType: getRunType<Picked>()}),
    value: () => ({mock: createMockDataFn(picked), runType: getRunType(picked)}),
    options: [{unionIndex: 0}, {unionIndex: 1}],
  },
  union_in_lists: {
    title: 'unions in a list',
    kind: 'array',
    static: () => ({mock: createMockDataFn<InList>(), runType: getRunType<InList>()}),
    value: () => ({mock: createMockDataFn(inList), runType: getRunType(inList)}),
    options: LISTS,
  },
  union_recursive: {
    title: 'arms that loop, and one that never fits',
    kind: 'union',
    static: () => ({mock: createMockDataFn<LoopArms>(), runType: getRunType<LoopArms>()}),
    value: () => ({mock: createMockDataFn(loopArms), runType: getRunType(loopArms)}),
    options: [{maxMockRecursion: 1}, {maxMockRecursion: 3}],
  },
};

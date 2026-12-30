import {getRunType, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {LISTS, MEMBERS, runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Letters = TF.String<{}>;
type LettersMax = TF.String<{maxLength: 5}>;
type LettersMin = TF.String<{minLength: 3}>;
type LettersRange = TF.String<{minLength: 2; maxLength: 6}>;
type LettersLength = TF.String<{length: 4}>;
type LettersEmpty = TF.String<{length: 0}>;
type AllowedChars = TF.String<{allowedChars: {val: 'abc'}; minLength: 3}>;
type AllowedCharsLength = TF.String<{allowedChars: {val: 'xyz'}; length: 7}>;
type AllowedCharsMax = TF.String<{allowedChars: {val: 'ab'}; maxLength: 2}>;
type AllowedCharsAstral = TF.String<{allowedChars: {val: 'ab💩'}; minLength: 2; maxLength: 5}>;
type UnreadCharSamples = TF.String<{allowedChars: {val: 'abc'; mockSamples: ['a', 'b']}}>;
type UnreadValueSamples = TF.String<{allowedValues: {val: ['red', 'green']; mockSamples: 'red'}}>;
type DisallowedChars = TF.String<{disallowedChars: {val: '<>'; mockSamples: 'abc-'}; maxLength: 6}>;
type DisallowedValues = TF.String<{disallowedValues: {val: ['root']; mockSamples: ['ana', 'bob', 'eve']}}>;
type DisallowedValuesText = TF.String<{disallowedValues: {val: ['admin']; mockSamples: 'zoe'}}>;
type AllowedValues = TF.String<{allowedValues: {val: ['red', 'green', 'blue']}}>;
type AllowedValue = TF.String<{allowedValues: {val: ['only']}}>;
type AllowedValuesNone = TF.String<{allowedValues: {val: []}}>;
type Samples = TF.String<{mockSamples: ['a', 'bb', 'ccc']; maxLength: 21}>;
type SamplesFiltered = TF.String<{mockSamples: ['a', 'bb', '💩💩', 'cccc']; minLength: 2; maxLength: 3}>;
type SamplesOne = TF.String<{mockSamples: ['solo']; maxLength: 22}>;
type SamplesQuoted = TF.String<{mockSamples: ["it's", '"q"', 'a\\b', 'l1\nl2', '${x}`', '\u2028', '💩']; maxLength: 23}>;
type Pattern = TF.String<{pattern: {source: '^[a-z]+-[0-9]$'; mockSamples: ['ab-1', 'cd-2', 'ef-3']}}>;
type PatternOwnSamples = TF.String<{pattern: {source: '^[a-z]+_[0-9]$'; mockSamples: ['ab_1']}; mockSamples: ['zz_9', 'yy_8']}>;
type PatternFiltered = TF.Alpha<{maxLength: 6}>;
type Json = TF.String<{contentMediaType: 'application/json'; maxLength: 60}>;
type JsonBase64 = TF.String<{contentMediaType: 'application/json'; contentEncoding: 'base64'; maxLength: 61}>;
type Lowercase = TF.Lowercase<{mockSamples: ['Ab', 'CD', 'ef']; maxLength: 24}>;
type Uppercase = TF.Uppercase<{maxLength: 9}>;
type Capitalize = TF.Capitalize<{allowedChars: {val: 'abc'}; minLength: 2}>;
type Trim = TF.String<{mockSamples: ['  a ', 'b']; transform: {trim: true}}>;
type Replace = TF.String<{mockSamples: ['a-b-c', 'd']; transform: {replace: {searchValue: '-'; replaceValue: '_'}}}>;
type ReplaceAll = TF.String<{mockSamples: ['a-a', 'b']; transform: {replaceAll: {searchValue: 'a'; replaceValue: 'aa'}}}>;
type IpLocalhost = TF.IP<{allowLocalHost: true}>;
type IpPort = TF.IPWithPort<{allowLocalHost: true}>;
type IpV4Localhost = TF.IPv4<{allowLocalHost: true}>;
type IpV6Uppercase = TF.IPv6<{transform: {uppercase: true}}>;
type IpV6Port = TF.IPv6WithPort<{allowLocalHost: true}>;
type DomainAllowed = TF.Domain<{allowedValues: {val: ['a.com', 'b.org']}}>;
type DomainSamples = TF.Domain<{mockSamples: ['a.dev', 'bcd.dev']; maxLength: 60}>;
type DomainPartsSamples = TF.DomainParts<{
  maxLength: 100;
  names: {maxLength: 9; mockSamples: ['ana', 'bob']};
  tld: {maxLength: 4; mockSamples: 'net'};
}>;
type DomainPartsEmpty = TF.DomainParts<{maxLength: 101; names: {maxLength: 10}; tld: {maxLength: 5}}>;
type EmailSamples = TF.Email<{mockSamples: ['Ana@b.co', 'bob@D.co']; maxLength: 90; transform: {lowercase: true}}>;
type EmailPartsLength = TF.EmailParts<{maxLength: 200; localPart: {allowedChars: {val: 'abc'}; maxLength: 5}}>;
type StringUrlSamples = TF.StringUrl<{mockSamples: ['https://a.io', 'https://b.io/X']; maxLength: 70}>;
type CardStrip = TF.CreditCard<{transform: {stripSeparators: true}}>;
type CardVisa = TF.CreditCard<{networks: ['visa']}>;
type CardMastercard = TF.CreditCard<{networks: ['mastercard']}>;
type CardAmex = TF.CreditCard<{networks: ['amex']}>;
type CardDiscover = TF.CreditCard<{networks: ['discover']}>;
type CardJcb = TF.CreditCard<{networks: ['jcb']}>;
type CardDiners = TF.CreditCard<{networks: ['diners']}>;
type CardUnionpay = TF.CreditCard<{networks: ['unionpay']}>;
type CardMaestro = TF.CreditCard<{networks: ['maestro']}>;
type CardTwo = TF.CreditCard<{networks: ['visa', 'amex']}>;

interface FormatObject {
  id: TF.UUIDv4;
  email?: TF.Email;
  name: Lowercase;
  age: TF.Number<{integer: true; min: 1; max: 99}>;
  tags: ReplaceAll[];
}
type FormatTuple = [TF.UUIDv7, Lowercase, TF.BigInt<{min: 1n; max: 9n}>?];
type FormatUnion = Uppercase | TF.Number<{gt: 5; lt: 9}> | null;
type FormatMap = Map<Lowercase, TF.Number<{min: 2; max: 8}>>;
type FormatSet = Set<ReplaceAll>;
type FormatRecord = Record<TF.UUIDv4, TF.IPv4>;
type FormatPromise = Promise<Lowercase>;
interface FormatLoop {
  name: Lowercase;
  next?: FormatLoop;
}

export const FORMAT_STRING: Record<string, GeneratedMockCase> = {
  letters: {
    title: 'letters and digits',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Letters>(), runType: getRunType<Letters>()}),
    value: () => ({mock: createMockDataFn('x' as Letters), runType: getRunType('x' as Letters)}),
  },
  letters_max: {
    title: 'letters and digits, a maximum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LettersMax>(), runType: getRunType<LettersMax>()}),
    value: () => ({mock: createMockDataFn('x' as LettersMax), runType: getRunType('x' as LettersMax)}),
  },
  letters_min: {
    title: 'letters and digits, a minimum',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LettersMin>(), runType: getRunType<LettersMin>()}),
    value: () => ({mock: createMockDataFn('x' as LettersMin), runType: getRunType('x' as LettersMin)}),
  },
  letters_range: {
    title: 'letters and digits, both bounds',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LettersRange>(), runType: getRunType<LettersRange>()}),
    value: () => ({mock: createMockDataFn('x' as LettersRange), runType: getRunType('x' as LettersRange)}),
  },
  letters_length: {
    title: 'letters and digits, a fixed length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LettersLength>(), runType: getRunType<LettersLength>()}),
    value: () => ({mock: createMockDataFn('x' as LettersLength), runType: getRunType('x' as LettersLength)}),
  },
  letters_empty: {
    title: 'letters and digits, length 0',
    kind: 'string',
    static: () => ({mock: createMockDataFn<LettersEmpty>(), runType: getRunType<LettersEmpty>()}),
    value: () => ({mock: createMockDataFn('x' as LettersEmpty), runType: getRunType('x' as LettersEmpty)}),
  },
  allowed_chars: {
    title: 'a character set',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedChars>(), runType: getRunType<AllowedChars>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedChars), runType: getRunType('x' as AllowedChars)}),
  },
  allowed_chars_length: {
    title: 'a character set, a fixed length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedCharsLength>(), runType: getRunType<AllowedCharsLength>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedCharsLength), runType: getRunType('x' as AllowedCharsLength)}),
  },
  allowed_chars_max: {
    title: 'a character set, a maximum of 0 or more',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedCharsMax>(), runType: getRunType<AllowedCharsMax>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedCharsMax), runType: getRunType('x' as AllowedCharsMax)}),
  },
  allowed_chars_astral: {
    title: 'a character set past the basic characters',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedCharsAstral>(), runType: getRunType<AllowedCharsAstral>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedCharsAstral), runType: getRunType('x' as AllowedCharsAstral)}),
  },
  unread_char_samples: {
    title: 'a character set with a list of samples, which no mock reads',
    kind: 'string',
    static: () => ({mock: createMockDataFn<UnreadCharSamples>(), runType: getRunType<UnreadCharSamples>()}),
    value: () => ({mock: createMockDataFn('a' as UnreadCharSamples), runType: getRunType('a' as UnreadCharSamples)}),
  },
  unread_value_samples: {
    title: 'allowed values with a text as samples, which no mock reads',
    kind: 'string',
    static: () => ({mock: createMockDataFn<UnreadValueSamples>(), runType: getRunType<UnreadValueSamples>()}),
    value: () => ({mock: createMockDataFn('red' as UnreadValueSamples), runType: getRunType('red' as UnreadValueSamples)}),
  },
  disallowed_chars: {
    title: 'the characters of disallowedChars',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedChars>(), runType: getRunType<DisallowedChars>()}),
    value: () => ({mock: createMockDataFn('x' as DisallowedChars), runType: getRunType('x' as DisallowedChars)}),
  },
  disallowed_values: {
    title: 'the samples of disallowedValues',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedValues>(), runType: getRunType<DisallowedValues>()}),
    value: () => ({mock: createMockDataFn('x' as DisallowedValues), runType: getRunType('x' as DisallowedValues)}),
  },
  disallowed_values_text: {
    title: 'one text as the samples of disallowedValues',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DisallowedValuesText>(), runType: getRunType<DisallowedValuesText>()}),
    value: () => ({mock: createMockDataFn('x' as DisallowedValuesText), runType: getRunType('x' as DisallowedValuesText)}),
  },
  allowed_values: {
    title: 'allowed values',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedValues>(), runType: getRunType<AllowedValues>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedValues), runType: getRunType('x' as AllowedValues)}),
  },
  allowed_value: {
    title: 'one allowed value',
    kind: 'string',
    static: () => ({mock: createMockDataFn<AllowedValue>(), runType: getRunType<AllowedValue>()}),
    value: () => ({mock: createMockDataFn('x' as AllowedValue), runType: getRunType('x' as AllowedValue)}),
  },
  allowed_values_none: {
    title: 'no allowed value',
    kind: 'string',
    // @mion-downgrade-error format-invalid-params
    static: () => ({mock: createMockDataFn<AllowedValuesNone>(), runType: getRunType<AllowedValuesNone>()}),
    // @mion-downgrade-error format-invalid-params
    value: () => ({mock: createMockDataFn('x' as AllowedValuesNone), runType: getRunType('x' as AllowedValuesNone)}),
  },
  samples: {
    title: 'samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Samples>(), runType: getRunType<Samples>()}),
    value: () => ({mock: createMockDataFn('x' as Samples), runType: getRunType('x' as Samples)}),
  },
  samples_filtered: {
    title: 'samples that fit the length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<SamplesFiltered>(), runType: getRunType<SamplesFiltered>()}),
    value: () => ({mock: createMockDataFn('x' as SamplesFiltered), runType: getRunType('x' as SamplesFiltered)}),
  },
  samples_one: {
    title: 'one sample',
    kind: 'string',
    static: () => ({mock: createMockDataFn<SamplesOne>(), runType: getRunType<SamplesOne>()}),
    value: () => ({mock: createMockDataFn('x' as SamplesOne), runType: getRunType('x' as SamplesOne)}),
  },
  samples_quoted: {
    title: 'samples that need quoting',
    kind: 'string',
    static: () => ({mock: createMockDataFn<SamplesQuoted>(), runType: getRunType<SamplesQuoted>()}),
    value: () => ({mock: createMockDataFn('x' as SamplesQuoted), runType: getRunType('x' as SamplesQuoted)}),
  },
  pattern: {
    title: 'the samples of a pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Pattern>(), runType: getRunType<Pattern>()}),
    value: () => ({mock: createMockDataFn('x' as Pattern), runType: getRunType('x' as Pattern)}),
  },
  pattern_own_samples: {
    title: 'own samples before those of the pattern',
    kind: 'string',
    static: () => ({mock: createMockDataFn<PatternOwnSamples>(), runType: getRunType<PatternOwnSamples>()}),
    value: () => ({mock: createMockDataFn('x' as PatternOwnSamples), runType: getRunType('x' as PatternOwnSamples)}),
  },
  pattern_filtered: {
    title: 'the samples of a pattern that fit the length',
    kind: 'string',
    static: () => ({mock: createMockDataFn<PatternFiltered>(), runType: getRunType<PatternFiltered>()}),
    value: () => ({mock: createMockDataFn('x' as PatternFiltered), runType: getRunType('x' as PatternFiltered)}),
  },
  base64: {
    title: 'base64',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.Base64>(), runType: getRunType<TF.Base64>()}),
    value: () => ({mock: createMockDataFn('x' as TF.Base64), runType: getRunType('x' as TF.Base64)}),
  },
  json_content: {
    title: 'JSON text with samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.JsonContent>(), runType: getRunType<TF.JsonContent>()}),
    value: () => ({mock: createMockDataFn('x' as TF.JsonContent), runType: getRunType('x' as TF.JsonContent)}),
  },
  json: {
    title: 'JSON text',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Json>(), runType: getRunType<Json>()}),
    value: () => ({mock: createMockDataFn('x' as Json), runType: getRunType('x' as Json)}),
  },
  json_base64: {
    title: 'JSON text in base64',
    kind: 'string',
    static: () => ({mock: createMockDataFn<JsonBase64>(), runType: getRunType<JsonBase64>()}),
    value: () => ({mock: createMockDataFn('x' as JsonBase64), runType: getRunType('x' as JsonBase64)}),
  },
  lowercase: {
    title: 'lowercase',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Lowercase>(), runType: getRunType<Lowercase>()}),
    value: () => ({mock: createMockDataFn('x' as Lowercase), runType: getRunType('x' as Lowercase)}),
  },
  uppercase: {
    title: 'uppercase',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Uppercase>(), runType: getRunType<Uppercase>()}),
    value: () => ({mock: createMockDataFn('x' as Uppercase), runType: getRunType('x' as Uppercase)}),
  },
  capitalize: {
    title: 'capitalize',
    refused: 'the first letter is not one of its own `allowedChars`',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Capitalize>(), runType: getRunType<Capitalize>()}),
    value: () => ({mock: createMockDataFn('x' as Capitalize), runType: getRunType('x' as Capitalize)}),
  },
  trim: {
    title: 'trim',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Trim>(), runType: getRunType<Trim>()}),
    value: () => ({mock: createMockDataFn('x' as Trim), runType: getRunType('x' as Trim)}),
  },
  replace: {
    title: 'replace',
    kind: 'string',
    static: () => ({mock: createMockDataFn<Replace>(), runType: getRunType<Replace>()}),
    value: () => ({mock: createMockDataFn('x' as Replace), runType: getRunType('x' as Replace)}),
  },
  replace_all: {
    title: 'replaceAll',
    kind: 'string',
    static: () => ({mock: createMockDataFn<ReplaceAll>(), runType: getRunType<ReplaceAll>()}),
    value: () => ({mock: createMockDataFn('x' as ReplaceAll), runType: getRunType('x' as ReplaceAll)}),
  },
  uuid: {
    title: 'a UUID',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.UUID>(), runType: getRunType<TF.UUID>()}),
    value: () => ({mock: createMockDataFn('x' as TF.UUID), runType: getRunType('x' as TF.UUID)}),
  },
  uuid_v4: {
    title: 'a version 4 UUID',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.UUIDv4>(), runType: getRunType<TF.UUIDv4>()}),
    value: () => ({mock: createMockDataFn('x' as TF.UUIDv4), runType: getRunType('x' as TF.UUIDv4)}),
  },
  uuid_v7: {
    title: 'a version 7 UUID',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.UUIDv7>(), runType: getRunType<TF.UUIDv7>()}),
    value: () => ({mock: createMockDataFn('x' as TF.UUIDv7), runType: getRunType('x' as TF.UUIDv7)}),
  },
  ip: {
    title: 'an IP address',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.IP>(), runType: getRunType<TF.IP>()}),
    value: () => ({mock: createMockDataFn('x' as TF.IP), runType: getRunType('x' as TF.IP)}),
  },
  ip_localhost: {
    title: 'an IP address or localhost',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IpLocalhost>(), runType: getRunType<IpLocalhost>()}),
    value: () => ({mock: createMockDataFn('x' as IpLocalhost), runType: getRunType('x' as IpLocalhost)}),
  },
  ip_port: {
    title: 'an IP address with a port',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IpPort>(), runType: getRunType<IpPort>()}),
    value: () => ({mock: createMockDataFn('x' as IpPort), runType: getRunType('x' as IpPort)}),
  },
  ip_v4: {
    title: 'an IPv4 address',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.IPv4>(), runType: getRunType<TF.IPv4>()}),
    value: () => ({mock: createMockDataFn('x' as TF.IPv4), runType: getRunType('x' as TF.IPv4)}),
  },
  ip_v4_localhost: {
    title: 'an IPv4 address or localhost',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IpV4Localhost>(), runType: getRunType<IpV4Localhost>()}),
    value: () => ({mock: createMockDataFn('x' as IpV4Localhost), runType: getRunType('x' as IpV4Localhost)}),
  },
  ip_v4_port: {
    title: 'an IPv4 address with a port',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.IPv4WithPort>(), runType: getRunType<TF.IPv4WithPort>()}),
    value: () => ({mock: createMockDataFn('x' as TF.IPv4WithPort), runType: getRunType('x' as TF.IPv4WithPort)}),
  },
  ip_v6: {
    title: 'an IPv6 address',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.IPv6>(), runType: getRunType<TF.IPv6>()}),
    value: () => ({mock: createMockDataFn('x' as TF.IPv6), runType: getRunType('x' as TF.IPv6)}),
  },
  ip_v6_uppercase: {
    title: 'an uppercase IPv6 address',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IpV6Uppercase>(), runType: getRunType<IpV6Uppercase>()}),
    value: () => ({mock: createMockDataFn('x' as IpV6Uppercase), runType: getRunType('x' as IpV6Uppercase)}),
  },
  ip_v6_port: {
    title: 'an IPv6 address with a port',
    kind: 'string',
    static: () => ({mock: createMockDataFn<IpV6Port>(), runType: getRunType<IpV6Port>()}),
    value: () => ({mock: createMockDataFn('x' as IpV6Port), runType: getRunType('x' as IpV6Port)}),
  },
  domain: {
    title: 'a domain',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.Domain>(), runType: getRunType<TF.Domain>()}),
    value: () => ({mock: createMockDataFn('x' as TF.Domain), runType: getRunType('x' as TF.Domain)}),
  },
  domain_allowed: {
    title: 'an allowed domain',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainAllowed>(), runType: getRunType<DomainAllowed>()}),
    value: () => ({mock: createMockDataFn('x' as DomainAllowed), runType: getRunType('x' as DomainAllowed)}),
  },
  domain_samples: {
    title: 'own domain samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainSamples>(), runType: getRunType<DomainSamples>()}),
    value: () => ({mock: createMockDataFn('x' as DomainSamples), runType: getRunType('x' as DomainSamples)}),
  },
  domain_parts: {
    title: 'a domain by parts',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.DomainParts>(), runType: getRunType<TF.DomainParts>()}),
    value: () => ({mock: createMockDataFn('x' as TF.DomainParts), runType: getRunType('x' as TF.DomainParts)}),
  },
  domain_parts_samples: {
    title: 'a domain by parts with samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainPartsSamples>(), runType: getRunType<DomainPartsSamples>()}),
    value: () => ({mock: createMockDataFn('x' as DomainPartsSamples), runType: getRunType('x' as DomainPartsSamples)}),
  },
  domain_parts_empty: {
    title: 'a domain by parts with no sample',
    kind: 'string',
    static: () => ({mock: createMockDataFn<DomainPartsEmpty>(), runType: getRunType<DomainPartsEmpty>()}),
    value: () => ({mock: createMockDataFn('x' as DomainPartsEmpty), runType: getRunType('x' as DomainPartsEmpty)}),
  },
  email: {
    title: 'an email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.Email>(), runType: getRunType<TF.Email>()}),
    value: () => ({mock: createMockDataFn('x' as TF.Email), runType: getRunType('x' as TF.Email)}),
  },
  email_rfc: {
    title: 'an RFC email',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.EmailAddress>(), runType: getRunType<TF.EmailAddress>()}),
    value: () => ({mock: createMockDataFn('x' as TF.EmailAddress), runType: getRunType('x' as TF.EmailAddress)}),
  },
  email_samples: {
    title: 'own email samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailSamples>(), runType: getRunType<EmailSamples>()}),
    value: () => ({mock: createMockDataFn('x' as EmailSamples), runType: getRunType('x' as EmailSamples)}),
  },
  email_parts: {
    title: 'an email by parts',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.EmailParts>(), runType: getRunType<TF.EmailParts>()}),
    value: () => ({mock: createMockDataFn('x' as TF.EmailParts), runType: getRunType('x' as TF.EmailParts)}),
  },
  email_parts_length: {
    title: 'an email by parts with bounds that always fit',
    kind: 'string',
    static: () => ({mock: createMockDataFn<EmailPartsLength>(), runType: getRunType<EmailPartsLength>()}),
    value: () => ({mock: createMockDataFn('x' as EmailPartsLength), runType: getRunType('x' as EmailPartsLength)}),
  },
  string_url: {
    title: 'a URL text',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.StringUrl>(), runType: getRunType<TF.StringUrl>()}),
    value: () => ({mock: createMockDataFn('x' as TF.StringUrl), runType: getRunType('x' as TF.StringUrl)}),
  },
  string_url_http: {
    title: 'an http URL text',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.StringUrlHttp>(), runType: getRunType<TF.StringUrlHttp>()}),
    value: () => ({mock: createMockDataFn('x' as TF.StringUrlHttp), runType: getRunType('x' as TF.StringUrlHttp)}),
  },
  string_url_samples: {
    title: 'own URL samples',
    kind: 'string',
    static: () => ({mock: createMockDataFn<StringUrlSamples>(), runType: getRunType<StringUrlSamples>()}),
    value: () => ({mock: createMockDataFn('x' as StringUrlSamples), runType: getRunType('x' as StringUrlSamples)}),
  },
  uri_template: {
    title: 'a URI template',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.UriTemplate>(), runType: getRunType<TF.UriTemplate>()}),
    value: () => ({mock: createMockDataFn('x' as TF.UriTemplate), runType: getRunType('x' as TF.UriTemplate)}),
  },
  card: {
    title: 'a credit card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<TF.CreditCard>(), runType: getRunType<TF.CreditCard>()}),
    value: () => ({mock: createMockDataFn('x' as TF.CreditCard), runType: getRunType('x' as TF.CreditCard)}),
    options: [{testCreditCards: true}],
  },
  card_strip: {
    title: 'a credit card without separators',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardStrip>(), runType: getRunType<CardStrip>()}),
    value: () => ({mock: createMockDataFn('x' as CardStrip), runType: getRunType('x' as CardStrip)}),
    options: [{testCreditCards: true}],
  },
  card_visa: {
    title: 'a visa card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardVisa>(), runType: getRunType<CardVisa>()}),
    value: () => ({mock: createMockDataFn('x' as CardVisa), runType: getRunType('x' as CardVisa)}),
    options: [{testCreditCards: true}],
  },
  card_mastercard: {
    title: 'a mastercard card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardMastercard>(), runType: getRunType<CardMastercard>()}),
    value: () => ({mock: createMockDataFn('x' as CardMastercard), runType: getRunType('x' as CardMastercard)}),
    options: [{testCreditCards: true}],
  },
  card_amex: {
    title: 'a amex card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardAmex>(), runType: getRunType<CardAmex>()}),
    value: () => ({mock: createMockDataFn('x' as CardAmex), runType: getRunType('x' as CardAmex)}),
    options: [{testCreditCards: true}],
  },
  card_discover: {
    title: 'a discover card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardDiscover>(), runType: getRunType<CardDiscover>()}),
    value: () => ({mock: createMockDataFn('x' as CardDiscover), runType: getRunType('x' as CardDiscover)}),
    options: [{testCreditCards: true}],
  },
  card_jcb: {
    title: 'a jcb card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardJcb>(), runType: getRunType<CardJcb>()}),
    value: () => ({mock: createMockDataFn('x' as CardJcb), runType: getRunType('x' as CardJcb)}),
    options: [{testCreditCards: true}],
  },
  card_diners: {
    title: 'a diners card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardDiners>(), runType: getRunType<CardDiners>()}),
    value: () => ({mock: createMockDataFn('x' as CardDiners), runType: getRunType('x' as CardDiners)}),
    options: [{testCreditCards: true}],
  },
  card_unionpay: {
    title: 'a unionpay card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardUnionpay>(), runType: getRunType<CardUnionpay>()}),
    value: () => ({mock: createMockDataFn('x' as CardUnionpay), runType: getRunType('x' as CardUnionpay)}),
    options: [{testCreditCards: true}],
  },
  card_maestro: {
    title: 'a maestro card',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardMaestro>(), runType: getRunType<CardMaestro>()}),
    value: () => ({mock: createMockDataFn('x' as CardMaestro), runType: getRunType('x' as CardMaestro)}),
    options: [{testCreditCards: true}],
  },
  card_two: {
    title: 'a card of two networks',
    kind: 'string',
    static: () => ({mock: createMockDataFn<CardTwo>(), runType: getRunType<CardTwo>()}),
    value: () => ({mock: createMockDataFn('x' as CardTwo), runType: getRunType('x' as CardTwo)}),
    options: [{testCreditCards: true}],
  },
};

type NumberPlain = TF.Number<{}>;
type NumberFloat = TF.Number<{float: true}>;
type NumberInteger = TF.Number<{integer: true}>;
type NumberMin = TF.Number<{min: 10}>;
type NumberMax = TF.Number<{max: -10}>;
type NumberRange = TF.Number<{min: 1.5; max: 2.5}>;
type NumberExclusive = TF.Number<{gt: 1; lt: 10}>;
type NumberExclusiveFloat = TF.Number<{gt: 1; lt: 2; float: true}>;
type NumberExclusiveInteger = TF.Number<{gt: 1; lt: 10; integer: true}>;
type NumberIntegerFraction = TF.Number<{min: 1.2; max: 6.8; integer: true}>;
type NumberCrossed = TF.Number<{gt: 5; lt: 6}>;
type NumberCrossedNarrow = TF.Number<{gt: 5; lt: 5.5}>;
type NumberCrossedInteger = TF.Number<{gt: 5.5; lt: 7; integer: true}>;
type NumberPastDefault = TF.Number<{min: 200000}>;
type NumberPastDefaultMax = TF.Number<{max: -200000; integer: true}>;
type NumberHuge = TF.Number<{gt: 1e22}>;
type NumberLargest = TF.Number<{min: 1.7e308}>;
type NumberTiny = TF.Number<{min: 1e-9; max: 3e-9}>;
type NumberMultiple = TF.Number<{multipleOf: 5; min: 0; max: 100}>;
type NumberMultipleOpen = TF.Number<{multipleOf: 7}>;
type NumberMultipleInteger = TF.Number<{multipleOf: 10; min: 5; max: 32; integer: true}>;
type NumberMultipleSnapped = TF.Number<{multipleOf: 10; min: 5; max: 12}>;
type NumberMultipleExclusive = TF.Number<{multipleOf: 10; gt: 10; lt: 30}>;
type NumberMultipleFraction = TF.Number<{multipleOf: 0.01; min: 0; max: 100}>;
type NumberMultipleFractionSnapped = TF.Number<{multipleOf: 0.1; min: 0.25; max: 0.55}>;
type NumberMultipleTolerance = TF.Number<{multipleOf: 0.0001; multipleOfTolerance: 0.000001; max: 9}>;
type NumberSchemaNames = TF.Number<{exclusiveMinimum: 3; maximum: 9; integer: true}>;
type Currency = TF.Currency<{min: 0; max: 50}>;

export const FORMAT_NUMBER: Record<string, GeneratedMockCase> = {
  number: {
    title: 'a number format',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberPlain>(), runType: getRunType<NumberPlain>()}),
    value: () => ({mock: createMockDataFn(1 as NumberPlain), runType: getRunType(1 as NumberPlain)}),
  },
  number_float: {
    title: 'a float',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberFloat>(), runType: getRunType<NumberFloat>()}),
    value: () => ({mock: createMockDataFn(1 as NumberFloat), runType: getRunType(1 as NumberFloat)}),
  },
  number_integer: {
    title: 'an integer',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberInteger>(), runType: getRunType<NumberInteger>()}),
    value: () => ({mock: createMockDataFn(1 as NumberInteger), runType: getRunType(1 as NumberInteger)}),
  },
  number_min: {
    title: 'a minimum',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMin>(), runType: getRunType<NumberMin>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMin), runType: getRunType(1 as NumberMin)}),
  },
  number_max: {
    title: 'a maximum',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMax>(), runType: getRunType<NumberMax>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMax), runType: getRunType(1 as NumberMax)}),
  },
  number_range: {
    title: 'both bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberRange>(), runType: getRunType<NumberRange>()}),
    value: () => ({mock: createMockDataFn(1 as NumberRange), runType: getRunType(1 as NumberRange)}),
  },
  number_exclusive: {
    title: 'exclusive bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberExclusive>(), runType: getRunType<NumberExclusive>()}),
    value: () => ({mock: createMockDataFn(1 as NumberExclusive), runType: getRunType(1 as NumberExclusive)}),
  },
  number_exclusive_float: {
    title: 'exclusive bounds of a float',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberExclusiveFloat>(), runType: getRunType<NumberExclusiveFloat>()}),
    value: () => ({mock: createMockDataFn(1 as NumberExclusiveFloat), runType: getRunType(1 as NumberExclusiveFloat)}),
  },
  number_exclusive_integer: {
    title: 'exclusive bounds of an integer',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberExclusiveInteger>(), runType: getRunType<NumberExclusiveInteger>()}),
    value: () => ({mock: createMockDataFn(1 as NumberExclusiveInteger), runType: getRunType(1 as NumberExclusiveInteger)}),
  },
  number_integer_fraction: {
    title: 'an integer between fractions',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberIntegerFraction>(), runType: getRunType<NumberIntegerFraction>()}),
    value: () => ({mock: createMockDataFn(1 as NumberIntegerFraction), runType: getRunType(1 as NumberIntegerFraction)}),
  },
  number_crossed: {
    title: 'crossed exclusive bounds that still fit',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberCrossed>(), runType: getRunType<NumberCrossed>()}),
    value: () => ({mock: createMockDataFn(1 as NumberCrossed), runType: getRunType(1 as NumberCrossed)}),
  },
  number_crossed_narrow: {
    title: 'bounds closer than their step',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberCrossedNarrow>(), runType: getRunType<NumberCrossedNarrow>()}),
    value: () => ({mock: createMockDataFn(1 as NumberCrossedNarrow), runType: getRunType(1 as NumberCrossedNarrow)}),
  },
  number_crossed_integer: {
    title: 'an integer between close bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberCrossedInteger>(), runType: getRunType<NumberCrossedInteger>()}),
    value: () => ({mock: createMockDataFn(1 as NumberCrossedInteger), runType: getRunType(1 as NumberCrossedInteger)}),
  },
  number_past_default: {
    title: 'a minimum past the default range',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberPastDefault>(), runType: getRunType<NumberPastDefault>()}),
    value: () => ({mock: createMockDataFn(1 as NumberPastDefault), runType: getRunType(1 as NumberPastDefault)}),
  },
  number_past_default_max: {
    title: 'a maximum past the default range',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberPastDefaultMax>(), runType: getRunType<NumberPastDefaultMax>()}),
    value: () => ({mock: createMockDataFn(1 as NumberPastDefaultMax), runType: getRunType(1 as NumberPastDefaultMax)}),
  },
  number_huge: {
    title: 'a huge minimum',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberHuge>(), runType: getRunType<NumberHuge>()}),
    value: () => ({mock: createMockDataFn(1 as NumberHuge), runType: getRunType(1 as NumberHuge)}),
  },
  number_largest: {
    title: 'a minimum near the largest number',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberLargest>(), runType: getRunType<NumberLargest>()}),
    value: () => ({mock: createMockDataFn(1 as NumberLargest), runType: getRunType(1 as NumberLargest)}),
  },
  number_tiny: {
    title: 'a tiny range',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberTiny>(), runType: getRunType<NumberTiny>()}),
    value: () => ({mock: createMockDataFn(1 as NumberTiny), runType: getRunType(1 as NumberTiny)}),
  },
  number_multiple: {
    title: 'a whole multiple',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultiple>(), runType: getRunType<NumberMultiple>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultiple), runType: getRunType(1 as NumberMultiple)}),
  },
  number_multiple_open: {
    title: 'a whole multiple with no bound',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleOpen>(), runType: getRunType<NumberMultipleOpen>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleOpen), runType: getRunType(1 as NumberMultipleOpen)}),
  },
  number_multiple_integer: {
    title: 'an integer multiple',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleInteger>(), runType: getRunType<NumberMultipleInteger>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleInteger), runType: getRunType(1 as NumberMultipleInteger)}),
  },
  number_multiple_snapped: {
    title: 'a multiple that leaves the bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleSnapped>(), runType: getRunType<NumberMultipleSnapped>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleSnapped), runType: getRunType(1 as NumberMultipleSnapped)}),
  },
  number_multiple_exclusive: {
    title: 'a multiple between exclusive bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleExclusive>(), runType: getRunType<NumberMultipleExclusive>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleExclusive), runType: getRunType(1 as NumberMultipleExclusive)}),
  },
  number_multiple_fraction: {
    title: 'a fractional multiple',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleFraction>(), runType: getRunType<NumberMultipleFraction>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleFraction), runType: getRunType(1 as NumberMultipleFraction)}),
  },
  number_multiple_fraction_snapped: {
    title: 'a fractional multiple that leaves the bounds',
    kind: 'number',
    static: () => ({
      mock: createMockDataFn<NumberMultipleFractionSnapped>(),
      runType: getRunType<NumberMultipleFractionSnapped>(),
    }),
    value: () => ({
      mock: createMockDataFn(1 as NumberMultipleFractionSnapped),
      runType: getRunType(1 as NumberMultipleFractionSnapped),
    }),
  },
  number_multiple_tolerance: {
    title: 'a fractional multiple with a tolerance',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberMultipleTolerance>(), runType: getRunType<NumberMultipleTolerance>()}),
    value: () => ({mock: createMockDataFn(1 as NumberMultipleTolerance), runType: getRunType(1 as NumberMultipleTolerance)}),
  },
  number_schema_names: {
    title: 'the JSON Schema names of the bounds',
    kind: 'number',
    static: () => ({mock: createMockDataFn<NumberSchemaNames>(), runType: getRunType<NumberSchemaNames>()}),
    value: () => ({mock: createMockDataFn(1 as NumberSchemaNames), runType: getRunType(1 as NumberSchemaNames)}),
  },
  currency: {
    title: 'a currency',
    kind: 'number',
    static: () => ({mock: createMockDataFn<Currency>(), runType: getRunType<Currency>()}),
    value: () => ({mock: createMockDataFn(1 as Currency), runType: getRunType(1 as Currency)}),
  },
  int32: {
    title: 'an int32',
    kind: 'number',
    static: () => ({mock: createMockDataFn<TF.Int32>(), runType: getRunType<TF.Int32>()}),
    value: () => ({mock: createMockDataFn(1 as TF.Int32), runType: getRunType(1 as TF.Int32)}),
  },
};

type Bigint = TF.BigInt<{}>;
type BigintRange = TF.BigInt<{min: 5n; max: 60n}>;
type BigintExclusive = TF.BigInt<{gt: 5n; lt: 60n}>;
type BigintMinFar = TF.BigInt<{min: 200000n}>;
type BigintMaxFar = TF.BigInt<{lt: -200000n}>;
type BigintSafeEdge = TF.BigInt<{min: 9007199254740000n; max: 9007199254740991n}>;
type BigintPastSafe = TF.BigInt<{min: 9007199254740000n; max: 9007199254740992n}>;
type BigintHuge = TF.BigInt<{min: 9100000000000000000n}>;
type BigintInt64 = TF.BigInt<{min: -9223372036854775808n; max: 9223372036854775807n}>;
type BigintMultiple = TF.BigInt<{multipleOf: 7n}>;
type BigintMultipleSnapped = TF.BigInt<{multipleOf: 10n; min: 5n; max: 12n}>;
type BigintMultipleHuge = TF.BigInt<{multipleOf: 10n; min: 9100000000000000001n; max: 9100000000000000012n}>;
type BigintSchemaNames = TF.BigInt<{minimum: 3n; exclusiveMaximum: 9n}>;

export const FORMAT_BIGINT: Record<string, GeneratedMockCase> = {
  bigint: {
    title: 'a bigint format',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<Bigint>(), runType: getRunType<Bigint>()}),
    value: () => ({mock: createMockDataFn(1n as Bigint), runType: getRunType(1n as Bigint)}),
  },
  bigint_range: {
    title: 'both bounds',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintRange>(), runType: getRunType<BigintRange>()}),
    value: () => ({mock: createMockDataFn(1n as BigintRange), runType: getRunType(1n as BigintRange)}),
  },
  bigint_exclusive: {
    title: 'exclusive bounds',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintExclusive>(), runType: getRunType<BigintExclusive>()}),
    value: () => ({mock: createMockDataFn(1n as BigintExclusive), runType: getRunType(1n as BigintExclusive)}),
  },
  bigint_min_far: {
    title: 'a minimum past the default range',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintMinFar>(), runType: getRunType<BigintMinFar>()}),
    value: () => ({mock: createMockDataFn(1n as BigintMinFar), runType: getRunType(1n as BigintMinFar)}),
  },
  bigint_max_far: {
    title: 'a maximum past the default range',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintMaxFar>(), runType: getRunType<BigintMaxFar>()}),
    value: () => ({mock: createMockDataFn(1n as BigintMaxFar), runType: getRunType(1n as BigintMaxFar)}),
  },
  bigint_safe_edge: {
    title: 'the last safe number',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintSafeEdge>(), runType: getRunType<BigintSafeEdge>()}),
    value: () => ({mock: createMockDataFn(1n as BigintSafeEdge), runType: getRunType(1n as BigintSafeEdge)}),
  },
  bigint_past_safe: {
    title: 'one past the last safe number',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintPastSafe>(), runType: getRunType<BigintPastSafe>()}),
    value: () => ({mock: createMockDataFn(1n as BigintPastSafe), runType: getRunType(1n as BigintPastSafe)}),
  },
  bigint_huge: {
    title: 'a minimum past the safe numbers',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintHuge>(), runType: getRunType<BigintHuge>()}),
    value: () => ({mock: createMockDataFn(1n as BigintHuge), runType: getRunType(1n as BigintHuge)}),
  },
  bigint_int64: {
    title: 'the 64 bit range',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintInt64>(), runType: getRunType<BigintInt64>()}),
    value: () => ({mock: createMockDataFn(1n as BigintInt64), runType: getRunType(1n as BigintInt64)}),
  },
  bigint_multiple: {
    title: 'a multiple',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintMultiple>(), runType: getRunType<BigintMultiple>()}),
    value: () => ({mock: createMockDataFn(1n as BigintMultiple), runType: getRunType(1n as BigintMultiple)}),
  },
  bigint_multiple_snapped: {
    title: 'a multiple that leaves the bounds',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintMultipleSnapped>(), runType: getRunType<BigintMultipleSnapped>()}),
    value: () => ({mock: createMockDataFn(1n as BigintMultipleSnapped), runType: getRunType(1n as BigintMultipleSnapped)}),
  },
  bigint_multiple_huge: {
    title: 'a multiple past the safe numbers',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintMultipleHuge>(), runType: getRunType<BigintMultipleHuge>()}),
    value: () => ({mock: createMockDataFn(1n as BigintMultipleHuge), runType: getRunType(1n as BigintMultipleHuge)}),
  },
  bigint_schema_names: {
    title: 'the JSON Schema names of the bounds',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<BigintSchemaNames>(), runType: getRunType<BigintSchemaNames>()}),
    value: () => ({mock: createMockDataFn(1n as BigintSchemaNames), runType: getRunType(1n as BigintSchemaNames)}),
  },
};

const formatObject = {id: 'a', email: 'b', name: 'c', age: 1, tags: ['d']};
const record = {key0: 'a'};
const promised = Promise.resolve('a');
const loop = {name: 'a', next: {name: 'b'}};

export const FORMAT_NESTED: Record<string, GeneratedMockCase> = {
  object: {
    title: 'an object of formats',
    kind: 'objectLiteral',
    options: [...MEMBERS, ...LISTS],
    static: () => ({mock: createMockDataFn<FormatObject>(), runType: getRunType<FormatObject>()}),
    value: () => ({mock: createMockDataFn(formatObject as FormatObject), runType: getRunType(formatObject as FormatObject)}),
  },
  tuple: {
    title: 'a tuple of formats',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<FormatTuple>(), runType: getRunType<FormatTuple>()}),
    value: () => ({mock: createMockDataFn(['a', 'b'] as FormatTuple), runType: getRunType(['a', 'b'] as FormatTuple)}),
  },
  union: {
    title: 'a union of formats',
    kind: 'union',
    options: [{unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
    static: () => ({mock: createMockDataFn<FormatUnion>(), runType: getRunType<FormatUnion>()}),
    value: () => ({mock: createMockDataFn(null as FormatUnion), runType: getRunType(null as FormatUnion)}),
  },
  map: {
    title: 'a Map of formats',
    kind: 'class',
    options: LISTS,
    static: () => ({mock: createMockDataFn<FormatMap>(), runType: getRunType<FormatMap>()}),
    value: () => ({
      mock: createMockDataFn(new Map<string, number>() as FormatMap),
      runType: getRunType(new Map<string, number>() as FormatMap),
    }),
  },
  set: {
    title: 'a Set of formats',
    kind: 'class',
    options: LISTS,
    static: () => ({mock: createMockDataFn<FormatSet>(), runType: getRunType<FormatSet>()}),
    value: () => ({mock: createMockDataFn(new Set<string>() as FormatSet), runType: getRunType(new Set<string>() as FormatSet)}),
  },
  record: {
    title: 'a formatted record key, which the mock ignores',
    kind: 'objectLiteral',
    options: LISTS,
    static: () => ({mock: createMockDataFn<FormatRecord>(), runType: getRunType<FormatRecord>()}),
    value: () => ({mock: createMockDataFn(record as FormatRecord), runType: getRunType(record as FormatRecord)}),
  },
  promise: {
    title: 'a promise of a format',
    kind: 'promise',
    static: () => ({mock: createMockDataFn<FormatPromise>(), runType: getRunType<FormatPromise>()}),
    value: () => ({mock: createMockDataFn(promised as FormatPromise), runType: getRunType(promised as FormatPromise)}),
  },
  loop: {
    title: 'a format on a loop',
    kind: 'objectLiteral',
    options: MEMBERS,
    static: () => ({mock: createMockDataFn<FormatLoop>(), runType: runTypeOf(getRunTypeId<FormatLoop>())}),
    value: () => ({mock: createMockDataFn(loop as FormatLoop), runType: runTypeOf(getRunTypeId(loop as FormatLoop))}),
  },
};

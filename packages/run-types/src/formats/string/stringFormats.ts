// Consolidated string-format TYPE aliases. Mocking lives in `stringFormatMock.ts` (one switch keyed by
// format name) and validation is build-time on the Go side, so this file is type-only plus the brand
// wiring. `TypeFormat` IS imported as a value (not `import type`): the value-level import keeps each
// brand alias's reflection metadata reachable for tsgo.

import {TypeFormat} from '../../runtypes/typeFormat.ts';
import type {FormatNameOf, FormatParamsOf, FormatBrandNameOf, FormatBrand, NominalBrand} from '../../runtypes/typeFormat.ts';
import type {FormatPattern, StringPatternArgs} from '../../runtypes/formatPattern.ts';
import type {MockGeneratorName} from '../index.ts';
// Type-only on purpose: a value import would ship the whole pattern table to every browser.
// The Go scanner recovers {source, flags, mockSamples} from each const's literal type.
import type {
  ALPHA_PATTERN,
  ALPHANUMERIC_PATTERN,
  NUMERIC_PATTERN,
  DOMAIN_PATTERN,
  DOMAIN_UNICODE_PATTERN,
  DOMAIN_PUNYCODE_PATTERN,
  DOMAIN_NAME_PATTERN,
  DOMAIN_TLD_PATTERN,
  EMAIL_PATTERN,
  EMAIL_PUNYCODE_PATTERN,
  URL_PATTERN,
  URL_HTTP_PATTERN,
  URL_FILE_PATTERN,
  BASE64_PATTERN,
  BASE32_PATTERN,
  BASE16_PATTERN,
  HOSTNAME_PATTERN,
  STRING_DURATION_PATTERN,
  JSON_POINTER_PATTERN,
  RELATIVE_JSON_POINTER_PATTERN,
  URI_PATTERN,
  URI_REFERENCE_PATTERN,
  IRI_PATTERN,
  IRI_REFERENCE_PATTERN,
  URI_TEMPLATE_PATTERN,
} from './string-patterns.ts';
import {builderResult, isParamsBag, lastInjectedId, presetBuilder} from '../../runtypes/builderCore.ts';
import type {RunType} from '../../runtypes/types.ts';
import type {BrandArg, ExactParams} from '../../runtypes/builderTypes.ts';
import type {InjectRunTypeId, CompTimeArgs} from '../../markers.ts';
import type {
  StringDate,
  StringTime,
  StringDateTime,
  DateParams,
  TimeParams,
  DateTimeParams,
} from '../datetime/stringDateTimeFormats.ts';

// ─────────────────────────── StringFormat ───────────────────────────

// The regex a string format validates against: a `registerFormatPattern(...)` result (which validates
// its samples at load) or an inline `{source, flags?, mockSamples?, message?}` literal (the
// `StringPatternArgs` shape) the Go scanner recovers directly from the property. `mockSamples` are
// optional, a pattern without them gets a deterministic pool generated from the regex at build time
// (declare your own to curate the values, or when the build reports it cannot generate one):
//   const slug = registerFormatPattern({source: '^[a-z-]+$', mockSamples: ['a-b']});
//   type Slug = String<{pattern: typeof slug}>;
//   type Digits = String<{pattern: {source: '^[0-9]+$'}}>;
// A bare `/regex/` VALUE stays deliberately NOT accepted: `typeof /x/` is plain RegExp, so nothing
// about it survives as literal types for the scanner, and a published .d.ts cannot carry a regex VALUE
// for `typeof` recovery.
export type PatternParam = FormatPattern | StringPatternArgs;

// Canonical valid values for the mock generator: a list, or (for char-class params) sample chars.
export type Samples = string | readonly string[];

// allowedChars: the value must consist entirely of `val`'s characters.
export interface AllowedCharsParam {
  val: string;
  ignoreCase?: boolean;
  errorMessage?: string;
  desc?: string;
  mockSamples?: Samples;
}

// disallowedChars: the value must contain NONE of `val`'s characters. A negative constraint can't be
// reversed, so the format needs `mockSamples` here or a `generator` (GeneratorOrSamples enforces it).
export interface DisallowedCharsParam {
  val: string;
  ignoreCase?: boolean;
  errorMessage?: string;
  desc?: string;
  mockSamples?: string;
}

// allowedValues: the value must be exactly one of `val` (enum-like).
export interface AllowedValuesParam {
  val: readonly string[];
  ignoreCase?: boolean;
  errorMessage?: string;
  desc?: string;
  mockSamples?: Samples;
}

// disallowedValues: the value must be none of `val`; `mockSamples` or a `generator`, as for disallowedChars.
export interface DisallowedValuesParam {
  val: readonly string[];
  ignoreCase?: boolean;
  errorMessage?: string;
  desc?: string;
  mockSamples?: Samples;
}

// ─────────────────────────── Transforms ────────────────────────────
//
// A format's value REWRITE lives under ONE `transform` key in its params, so a reader can tell which
// part checks the value and which part changes it. It is applied only by `createFormatTransformFn<T>`
// and mion's `sanitizeParams` lane, never by validate / parse / encode / decode. The wrapper type
// `Transform<T, P>` below is the other spelling of the same key.

/** The rewrites every string-family format may declare, applied in this order: replace, replaceAll,
 *  trim, lowercase, uppercase, capitalize. The replacements go first so a second pass (mion sanitizes
 *  on the client AND the server) finds nothing left to trim. **/
export interface StringTransformParams {
  trim?: boolean;
  lowercase?: boolean;
  uppercase?: boolean;
  capitalize?: boolean;
  /** The FIRST match of `searchValue` becomes `replaceValue`. Not idempotent with several matches, so
   *  prefer `replaceAll` for a value sanitized on both the client and the server. **/
  replace?: {searchValue: string; replaceValue: string};
  /** Every match of `searchValue` becomes `replaceValue`. **/
  replaceAll?: {searchValue: string; replaceValue: string};
}

/** `CreditCard`'s bag: the string rewrites plus `stripSeparators`, which
 *  rewrites a grouped number (`4111 1111 1111 1111`) to bare digits. **/
export interface CreditCardTransformParams extends StringTransformParams {
  stripSeparators?: boolean;
}

/** Which transform bag each string-family format takes. A format missing here (uuid, the string date /
 *  time formats) takes none, so `Transform<UUIDv4, P>` is a compile error. **/
export interface TransformParamsByFormat {
  stringFormat: StringTransformParams;
  email: StringTransformParams;
  domain: StringTransformParams;
  url: StringTransformParams;
  ip: StringTransformParams;
  creditCard: CreditCardTransformParams;
}

/** The transform params `T` accepts: its format's bag, `StringTransformParams`
 *  for a plain `string`, `never` for a format that has no transform. **/
export type TransformParamsOf<T> = [FormatNameOf<T>] extends [never]
  ? StringTransformParams
  : FormatNameOf<T> extends keyof TransformParamsByFormat
    ? TransformParamsByFormat[FormatNameOf<T>]
    : never;

// StringParams — the wire-serialisable params shape for String.
// Cross-param invariants are validated build-time in Go (format-invalid-params).
export interface StringParams {
  maxLength?: number;
  minLength?: number;
  length?: number;
  pattern?: PatternParam;
  allowedChars?: AllowedCharsParam;
  disallowedChars?: DisallowedCharsParam;
  allowedValues?: AllowedValuesParam;
  disallowedValues?: DisallowedValuesParam;
  mockSamples?: readonly string[];
  // A realistic mock value, drawn by name (`'lastName'`, `GEN.lastName`); validation ignores it.
  generator?: MockGeneratorName;
  // JSON Schema content keywords: `contentEncoding` says how the string is encoded, `contentMediaType`
  // what the DECODED content is, so with both the value must decode AND parse. Ordinary string
  // keywords, there is no separate content FORMAT.
  contentEncoding?: 'base64' | 'base32' | 'base16';
  contentMediaType?: 'application/json';
  // Applied only by `createFormatTransformFn<T>` and mion's `sanitizeParams`, NOT by validate.
  transform?: StringTransformParams;
}

// The value-first `string()` builder's params: `pattern` typed as the plain `StringPatternArgs`
// literal, to which a `registerFormatPattern(...)` value is assignable too. Both forms keep
// source/flags/mockSamples as literal TYPES, so the builder recovers them faithfully and converges on
// the same id as the type-first `String<{pattern: typeof x}>` form.
export type StringParamsValueFirst = Omit<StringParams, 'pattern'> & {pattern?: StringPatternArgs};

/** A format names a `generator` or gives `mockSamples`, never both: with both, one of them is unused. Without a
 *  generator, a disallowed set still needs samples, since a negative rule cannot be mocked from. Mapped per key so
 *  it can bound `P` itself (`P extends StringParams & GeneratorOrSamples<P>`). **/
export type GeneratorOrSamples<P> = {
  [K in keyof P & SampleKey]: P extends {generator: unknown} ? WithoutSamples[K] : DisallowedSamples[K];
};

type SampleKey = keyof WithoutSamples;

/** GeneratorOrSamples for a builder argument, where one conditional is cheaper than a mapped type. **/
export type GeneratorOrSamplesArg<P> = P extends {generator: unknown} ? WithoutSamples : DisallowedSamples;

interface WithoutSamples {
  mockSamples?: never;
  pattern?: {mockSamples?: never};
  allowedChars?: {mockSamples?: never};
  allowedValues?: {mockSamples?: never};
  disallowedChars?: {mockSamples?: never};
  disallowedValues?: {mockSamples?: never};
}

interface DisallowedSamples {
  mockSamples?: unknown;
  pattern?: unknown;
  allowedChars?: unknown;
  allowedValues?: unknown;
  disallowedChars?: {mockSamples: string};
  disallowedValues?: {mockSamples: Samples};
}

// The branded string alias users annotate with, e.g. `String<{maxLength: 32}>`.
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export type String<P extends StringParams & GeneratorOrSamples<P> = {}, BrandName extends string = never> = TypeFormat<
  string,
  'stringFormat',
  P,
  BrandName
>;

// Alpha / AlphaNumeric / Numeric reference the registered char-class patterns by `typeof`
// (see ./string-patterns.ts).
/* eslint-disable @typescript-eslint/no-empty-object-type */
export type Alpha<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof ALPHA_PATTERN},
  P
>;
export type AlphaNumeric<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof ALPHANUMERIC_PATTERN},
  P
>;
export type Numeric<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof NUMERIC_PATTERN},
  P
>;
// The case presets pin `transform`: a caller's `transform` would REPLACE the whole block (params merge
// key by key), so a combined rewrite is spelled `String<{transform: {lowercase: true; trim: true}}>`.
export type Lowercase<P extends Override<StringParams, 'transform'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {transform: {lowercase: true}},
  P
>;
export type Uppercase<P extends Override<StringParams, 'transform'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {transform: {uppercase: true}},
  P
>;
export type Capitalize<P extends Override<StringParams, 'transform'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {transform: {capitalize: true}},
  P
>;
// The type-first spelling of JSON Schema `contentEncoding`: each rides the registered RFC 4648 pattern
// so the door's `contentEncoding: 'base64'` and `TF.base64()` converge.
export type Base64<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof BASE64_PATTERN},
  P
>;
export type Base32<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof BASE32_PATTERN},
  P
>;
export type Base16<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  {pattern: typeof BASE16_PATTERN},
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

// ─────────────────────────── JsonContent ────────────────────────────
//
// A string whose content parses as JSON, the type-first spelling of JSON Schema
// `contentMediaType: 'application/json'` (optionally behind `contentEncoding: 'base64'`). NOT a format
// of its own: these are `String` aliases over the two content keywords, mirroring the schema
// translation's lowering so the two authoring modes converge. `mockSamples` are id-irrelevant (they
// feed createMockDataFn only) and span what a JSON payload actually looks like, escapes and non-ASCII
// text included, so a mock consumer meets real escaping instead of only `{}`.
type DEFAULT_JSON_CONTENT_PARAMS = {
  contentMediaType: 'application/json';
  mockSamples: readonly [
    '{}',
    '[]',
    'null',
    '{"id":42,"name":"Ada Lovelace","active":true,"score":-1500}',
    '{"user":{"id":7,"roles":["admin","editor"],"meta":{"seen":null}}}',
    '[{"sku":"A-1","qty":2},{"sku":"B-7","qty":11}]',
    '{"text":"quote \\" backslash \\\\ newline \\n","unicode":"héllo ✓"}',
  ];
};
// The same span of documents, base64-encoded; the last is multi-byte UTF-8, so it exercises the decode
// step rather than just the parse step.
type DEFAULT_JSON_CONTENT_BASE64_PARAMS = {
  contentEncoding: 'base64';
  contentMediaType: 'application/json';
  mockSamples: readonly [
    'e30=',
    'W10=',
    'eyJpZCI6NDIsIm5hbWUiOiJBZGEgTG92ZWxhY2UiLCJhY3RpdmUiOnRydWV9',
    'eyJ1c2VyIjp7ImlkIjo3LCJyb2xlcyI6WyJhZG1pbiIsImVkaXRvciJdfX0=',
    'W3sic2t1IjoiQS0xIiwicXR5IjoyfSx7InNrdSI6IkItNyIsInF0eSI6MTF9XQ==',
    'eyJ1bmljb2RlIjoiaMOpbGxvIOKckyIsIm5pbCI6bnVsbH0=',
  ];
};
/* eslint-disable @typescript-eslint/no-empty-object-type */
export type JsonContent<P extends Override<StringParams> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_JSON_CONTENT_PARAMS,
  P
>;
export type JsonContentBase64<P extends Override<StringParams> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_JSON_CONTENT_BASE64_PARAMS,
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

// ─────────────────────────────── UUID ───────────────────────────────

export interface UUIDParams {
  /** Which UUID version the validator pins. `'4'` / `'7'` additionally require that exact digit in the
   *  version slot (index 14). `'any'` does NOT skip validation: it checks the full RFC 9562 string
   *  layout (36 characters, hyphens at 8/13/18/23, a hex digit everywhere else) and reads the version
   *  slot as an ordinary hex digit, which is what JSON Schema `format: 'uuid'` means: the RFC's grammar
   *  carries no version constraint, and §5.9 / §5.10 make the Nil and Max UUIDs valid, whose version
   *  slots name no version. Defaulting the bare `UUID` to a pinned version would REJECT valid UUIDs,
   *  every v1 and v7 value included. Pin a version only to exclude the others. **/
  version: '4' | '7' | 'any';
}
// Version-agnostic UUID: any RFC 9562 version (UUIDParams.version says exactly what is checked).
export type UUID = TypeFormat<string, 'uuid', {version: 'any'}, never>;
export type UUIDv4 = TypeFormat<string, 'uuid', {version: '4'}, never>;
export type UUIDv7 = TypeFormat<string, 'uuid', {version: '7'}, never>;

// ──────────────────── Date / Time / DateTime ────────────────────────
// The string date/time/dateTime formats live in `../datetime/stringDateTimeFormats.ts`, sharing the
// min/max bound params with the native `Date` family, and are re-exported via `../index.ts`.

// ──────────────────────────────── IP ────────────────────────────────

/** Set ONLY under `allowPort`: `'port'` for a good address whose port is missing, not digits or over 65535,
 *  else `'address'`. Under `version: 'any'` a port complaint from either parser wins. **/
export type IpErrorType = 'address' | 'port';

/** Params for the `ip` family. With `allowPort` a failing value reports WHICH
 *  half failed in the error's `errorType`, one of `IpErrorType`. **/
export interface IPParams {
  version: 4 | 6 | 'any';
  allowLocalHost?: boolean;
  /** Requires a port after the address: `1.2.3.4:80`, `[::1]:80`. **/
  allowPort?: boolean;
  /** Value rewrite (`{lowercase: true}` canonicalises IPv6 hex digits). Off by default. **/
  transform?: StringTransformParams;
}
// The version-pinned aliases pin `version`: `ipv4({version: 6})` would just be `ipv6()` wearing the
// wrong name. `allowLocalHost` is OFF by default on every IP preset, since these formats describe an
// ADDRESS, so the hostname spelling "localhost" is opt-in rather than silently accepted. It never gates
// the loopback ADDRESSES, `127.0.0.1` and `::1` are well-formed and pass on their own. That is also
// what JSON Schema's `ipv4` / `ipv6` format keywords mean, so the schema door needs no override.
type DEFAULT_IP_PARAMS = {version: 'any'; allowLocalHost: false};
type DEFAULT_IPV4_PARAMS = {version: 4; allowLocalHost: false};
type DEFAULT_IPV6_PARAMS = {version: 6; allowLocalHost: false};
type DEFAULT_IP_PORT_PARAMS = {version: 'any'; allowLocalHost: false; allowPort: true};
type DEFAULT_IPV4_PORT_PARAMS = {version: 4; allowLocalHost: false; allowPort: true};
type DEFAULT_IPV6_PORT_PARAMS = {version: 6; allowLocalHost: false; allowPort: true};
/* eslint-disable @typescript-eslint/no-empty-object-type */
export type IP<P extends Override<IPParams> = {}> = PresetFormat<'ip', DEFAULT_IP_PARAMS, P>;
export type IPv4<P extends Override<IPParams, 'version'> = {}> = PresetFormat<'ip', DEFAULT_IPV4_PARAMS, P>;
export type IPv6<P extends Override<IPParams, 'version'> = {}> = PresetFormat<'ip', DEFAULT_IPV6_PARAMS, P>;
export type IPWithPort<P extends Override<IPParams, 'allowPort'> = {}> = PresetFormat<'ip', DEFAULT_IP_PORT_PARAMS, P>;
export type IPv4WithPort<P extends Override<IPParams, 'version' | 'allowPort'> = {}> = PresetFormat<
  'ip',
  DEFAULT_IPV4_PORT_PARAMS,
  P
>;
export type IPv6WithPort<P extends Override<IPParams, 'version' | 'allowPort'> = {}> = PresetFormat<
  'ip',
  DEFAULT_IPV6_PORT_PARAMS,
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

// ────────────────────────────── Domain ──────────────────────────────

// The sub-validators a `names` label or the `tld` accepts.
export interface DomainPartParams {
  maxLength?: number;
  minLength?: number;
  pattern?: PatternParam | {source: string; flags?: string};
  allowedValues?: AllowedValuesParam;
  disallowedValues?: DisallowedValuesParam;
  mockSamples?: Samples;
}

/** Which rule a `domain` value broke, in `TypeFormatError.errorType`; the pattern path (`Domain`) never sets it.
 *  IDNA path (`Hostname` / `IdnHostname`): 'label', 'punycode' (undecodable or non-canonical `xn--`), 'bidi', 'length'.
 *  Parts path (`DomainParts`): 'label' or 'tld'; whole-name bounds leave it unset, `formatPath` names them. **/
export type DomainErrorType = 'label' | 'tld' | 'punycode' | 'bidi' | 'length';

// The quick road: one regex plus whole-value checks; the split keys live on `DomainPartsParams` only.
/** A failure names the part in `errorType`, see `DomainErrorType`. **/
export interface DomainParams {
  maxLength?: number;
  minLength?: number;
  pattern?: PatternParam | {val: RegExp};
  mockSamples?: readonly string[];
  // Mocks draw from it first: a synthesized domain would fail its own validator.
  allowedValues?: AllowedValuesParam;
  /** Value rewrite (`{lowercase: true}` is the usual one). Off by default. **/
  transform?: StringTransformParams;
}

// The parts road: split on '.' and check each label and the tld. Never with `pattern` (Go format-invalid-params).
export interface DomainPartsParams extends DomainParams {
  maxParts?: number;
  minParts?: number;
  names?: DomainPartParams;
  tld?: DomainPartParams;
}

type DEFAULT_DOMAIN_PARAMS = {pattern: typeof DOMAIN_PATTERN; maxLength: 253; minLength: 5};
type DEFAULT_DOMAIN_UNICODE_PARAMS = {pattern: typeof DOMAIN_UNICODE_PATTERN; maxLength: 253; minLength: 5};
type DEFAULT_DOMAIN_PUNYCODE_PARAMS = {pattern: typeof DOMAIN_PUNYCODE_PATTERN; maxLength: 253; minLength: 5};
/* eslint-disable @typescript-eslint/no-empty-object-type */
// `Domain` leaves `pattern` overridable on purpose (a caller's own domain regex is a supported use);
// the script-specific variants pin it, since replacing it is exactly `Domain<{pattern}>`.
export type Domain<P extends Override<DomainParams> = {}> = PresetFormat<'domain', DEFAULT_DOMAIN_PARAMS, P>;
export type DomainUnicode<P extends Override<DomainParams, 'pattern'> = {}> = PresetFormat<
  'domain',
  DEFAULT_DOMAIN_UNICODE_PARAMS,
  P
>;
export type DomainPunycode<P extends Override<DomainParams, 'pattern'> = {}> = PresetFormat<
  'domain',
  DEFAULT_DOMAIN_PUNYCODE_PARAMS,
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

export type DEFAULT_DOMAIN_PARTS_PARAMS = {
  maxParts: 6;
  minParts: 2;
  maxLength: 253;
  minLength: 5;
  names: {maxLength: 63; minLength: 2; pattern: typeof DOMAIN_NAME_PATTERN};
  tld: {maxLength: 12; minLength: 2; pattern: typeof DOMAIN_TLD_PATTERN};
};
// Rejects hyphen-edge labels. names/tld ARE the format, so only those two stay pinned.
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export type DomainParts<P extends Override<DomainPartsParams, 'names' | 'tld'> = {}> = PresetFormat<
  'domain',
  DEFAULT_DOMAIN_PARTS_PARAMS,
  P
>;

// A defaults bag with an override P layered on top (P's keys win), which is what lets a partial
// override keep the built-in pattern + bounds: `Email<{maxLength: 100}>` replaces only `maxLength`.
// The schema door rides the SAME merge, so the two authoring modes converge on one id. Fast path
// FIRST: with no override the defaults bag is handed back untouched, so a bare preset keeps the id it
// had before it became overridable and costs 10 instantiations instead of 13, which the whole JSON
// Schema format-lookup table would otherwise pay per row. The merge itself is ONE mapped pass over the
// combined key set: 15 instantiations per override against the 19 of `Simplify<Omit<Defaults, keyof P>
// & P>`.
type FormatDefaults<Defaults extends object, P> = [keyof P] extends [never]
  ? Defaults
  : {[K in keyof Defaults | keyof P]: K extends keyof P ? P[K] : K extends keyof Defaults ? Defaults[K] : never};

/** A predefined string format: the Go format `Tag`, the params the preset bakes in, and whatever the
 *  caller layers on top. EVERY named string format below is spelled through this, so "which keywords
 *  can this one override?" has one answer, all of them, instead of a different answer per name. **/
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export type PresetFormat<Tag extends string, Defaults extends object, P = {}> = TypeFormat<
  string,
  Tag,
  FormatDefaults<Defaults, P>,
  never
>;

/** A preset's params minus the pinned key(s) that define it, so `stringUrlHttp({pattern})` fails at the call site. **/
// Instantiated per call site (it rides every preset alias's generic bound), so keep it to one pass over Params.
export type Override<Params, Pinned extends keyof Params = never> = Omit<Partial<Params>, Pinned>;

/** `T` with its value rewrite set to `P`, the wrapper spelling of the nested `transform` param:
 *  `Transform<Email, {lowercase: true}>` IS `Email<{transform: {lowercase: true}}>` (same base, same
 *  format name, params merged, the same nominal brand if `T` carried one), so both spellings resolve
 *  to one structural id. Over a plain `string` it is `String<{transform: P}>`, and it REPLACES any
 *  `transform` `T` declared: `Transform<Lowercase, {trim: true}>` trims and no longer lowercases. **/
export type Transform<T extends string, P extends TransformParamsOf<T>> = [FormatNameOf<T>] extends [never]
  ? TypeFormat<string, 'stringFormat', {transform: P}, never>
  : TypeFormat<string, FormatNameOf<T>, FormatDefaults<FormatParamsOf<T> & object, {transform: P}>, FormatBrandNameOf<T>>;

// ─────────────────────────────── Email ──────────────────────────────

/** Which part of an `email` is wrong, in `TypeFormatError.errorType`; the pattern path (`Email`) never sets it.
 *  RFC path (`EmailAddress` / `IdnEmail`): 'format' (no `@`), 'localPart', 'domain', 'addressLiteral', 'length'.
 *  Parts path (`EmailParts`): 'format' or 'localPart'; the domain half reports as `domain` with its own `DomainErrorType`.
 *  Whole-address bounds leave it unset, `formatPath` names them. **/
export type EmailErrorType = 'format' | 'localPart' | 'domain' | 'addressLiteral' | 'length';

// The quick road: one regex, or the RFC presets' `emailRfc` engine; the split keys live on `EmailPartsParams` only.
/** A failure names the part in `errorType`, see `EmailErrorType`. **/
export interface EmailParams {
  maxLength?: number;
  minLength?: number;
  pattern?: PatternParam | {val: RegExp};
  mockSamples?: readonly string[];
  /** Usually `{trim: true, lowercase: true}`; off by default since the RFC makes the local part case-sensitive. **/
  transform?: StringTransformParams;
}

// The parts road: split on the last '@'; the domain half may split again.
export interface EmailPartsParams extends EmailParams {
  localPart?: StringParams;
  domain?: DomainPartsParams;
}

type DEFAULT_EMAIL_PARAMS = {pattern: typeof EMAIL_PATTERN; maxLength: 254; minLength: 7};
// The RFC 5321 pair: `TF.Email` above is the everyday shape (a dotted domain, a plain local part),
// while these two are what the JSON Schema keywords mean and accept the whole grammar, quoted local
// parts and address literals included, plus any script for the idn twin.
type DEFAULT_EMAIL_ADDRESS_PARAMS = {
  emailRfc: 'ascii';
  maxLength: 254;
  mockSamples: ['joe.bloggs@example.com', 'jane@mion.io', 'contact@test.org'];
};
type DEFAULT_IDN_EMAIL_PARAMS = {
  emailRfc: 'unicode';
  maxLength: 254;
  mockSamples: ['joe.bloggs@example.com', 'δοκιμή@example.com'];
};
type DEFAULT_EMAIL_PUNYCODE_PARAMS = {pattern: typeof EMAIL_PUNYCODE_PATTERN; maxLength: 254; minLength: 7};
/* eslint-disable @typescript-eslint/no-empty-object-type */
export type Email<P extends Override<EmailParams> = {}> = PresetFormat<'email', DEFAULT_EMAIL_PARAMS, P>;
/** Full RFC 5321 address, what `format: 'email'` means: quoted local parts and address literals pass.
 *  Like `Email`, a named domain must be dotted (`joe@tld` is RFC-legal but rejected). **/
export type EmailAddress<P extends Override<EmailParams, 'pattern'> = {}> = PresetFormat<
  'email',
  DEFAULT_EMAIL_ADDRESS_PARAMS,
  P
>;
/** The same grammar in any script, what `format: 'idn-email'` means. **/
export type IdnEmail<P extends Override<EmailParams, 'pattern'> = {}> = PresetFormat<'email', DEFAULT_IDN_EMAIL_PARAMS, P>;
export type EmailPunycode<P extends Override<EmailParams, 'pattern'> = {}> = PresetFormat<
  'email',
  DEFAULT_EMAIL_PUNYCODE_PARAMS,
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

export type DEFAULT_EMAIL_PARTS_PARAMS = {
  maxLength: 254;
  localPart: {
    maxLength: 64;
    minLength: 1;
    disallowedChars: {
      val: ' ()<>[]:;\\,{}|+@';
      errorMessage: 'Invalid characters in email local part';
      mockSamples: 'abcdefghijklmnopqrstuvwxyz0123456789._-';
    };
  };
  domain: DEFAULT_DOMAIN_PARTS_PARAMS;
};
// The split IS the format, so both halves stay pinned.
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export type EmailParts<P extends Override<EmailPartsParams, 'localPart' | 'domain'> = {}> = PresetFormat<
  'email',
  DEFAULT_EMAIL_PARTS_PARAMS,
  P
>;

// ──────────────────────────────── URL ───────────────────────────────

export interface UrlParams {
  maxLength?: number;
  minLength?: number;
  pattern?: PatternParam | {val: RegExp};
  mockSamples?: readonly string[];
  /** Value rewrite. Off by default: a URL path is case-sensitive, so a blanket
   *  `lowercase` is a field's decision. **/
  transform?: StringTransformParams;
}

// ── JSON Schema named formats ──
// Each is the shape its `format` keyword lowers to, riding the existing 'url' / 'stringFormat'
// emitters (a pattern plus optional length bounds is all they need), so no new Go emitter with them.
type DEFAULT_URI_PARAMS = {pattern: typeof URI_PATTERN};
type DEFAULT_URI_REFERENCE_PARAMS = {pattern: typeof URI_REFERENCE_PATTERN};
type DEFAULT_IRI_PARAMS = {pattern: typeof IRI_PATTERN};
type DEFAULT_IRI_REFERENCE_PARAMS = {pattern: typeof IRI_REFERENCE_PATTERN};
type DEFAULT_URI_TEMPLATE_PARAMS = {pattern: typeof URI_TEMPLATE_PATTERN};
// `idna` routes the check to the pure-fn engine instead of a pattern: an `xn--` label has to be
// decoded before its characters can be judged. 'ascii' is the RFC 1123 host name, 'unicode' also
// accepts the U-label spelling. HOSTNAME_PATTERN stays on the ASCII preset for its mock pool.
type DEFAULT_HOSTNAME_PARAMS = {pattern: typeof HOSTNAME_PATTERN; maxLength: 253; idna: 'ascii'};
type DEFAULT_IDN_HOSTNAME_PARAMS = {maxLength: 253; idna: 'unicode'};
type DEFAULT_STRING_DURATION_PARAMS = {pattern: typeof STRING_DURATION_PATTERN};
// No pattern: whether a string compiles as a regular expression is a question only the engine can
// answer, so the check is a pure fn and the pool is declared (nothing can be generated from it).
type DEFAULT_REGEX_PARAMS = {
  isRegex: true;
  mockSamples: ['^[a-z]+$', '\\d{4}-\\d{2}-\\d{2}', '(foo|bar)+', '^.*$'];
};
type DEFAULT_JSON_POINTER_PARAMS = {pattern: typeof JSON_POINTER_PATTERN};
type DEFAULT_RELATIVE_JSON_POINTER_PARAMS = {pattern: typeof RELATIVE_JSON_POINTER_PATTERN};

type DEFAULT_URL_PARAMS = {pattern: typeof URL_PATTERN; maxLength: 2048};
type DEFAULT_URL_HTTP_PARAMS = {pattern: typeof URL_HTTP_PATTERN; maxLength: 2048};
type DEFAULT_URL_FILE_PARAMS = {pattern: typeof URL_FILE_PATTERN; maxLength: 2048};
/* eslint-disable @typescript-eslint/no-empty-object-type */
export type StringUrl<P extends Override<UrlParams> = {}> = PresetFormat<'url', DEFAULT_URL_PARAMS, P>;
export type StringUrlHttp<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_URL_HTTP_PARAMS, P>;
export type StringUrlFile<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_URL_FILE_PARAMS, P>;

// ───────────────────────────── URL objects ──────────────────────────
// A URL object travels as its href, rebuilt with `new URL()`; length and pattern params check the href.
// No `transform`: a URL object is never rewritten.

/** Read off `globalThis` so the published `.d.ts` needs neither `dom` nor `@types/node`; `never` without them. **/
type UrlInstance = typeof globalThis extends {URL: {prototype: infer I}} ? I : never;
export type UrlObjectParams = Omit<UrlParams, 'transform'>;
/** The brand is written inline, not through `TypeFormat`, so the root `TypeFormatBase` never names `URL`. **/
export type UrlObjectFormat<P extends object, BrandName extends string = never> = UrlInstance &
  FormatBrand<'nativeUrl', P> &
  ([BrandName] extends [never] ? unknown : NominalBrand<BrandName>);
/** A URL object, `Url<{maxLength: 200}>`; no pattern by default, so any URL `new URL()` accepts passes. **/
export type Url<P extends UrlObjectParams = {}, BrandName extends string = never> = UrlObjectFormat<P, BrandName>;
/** An HTTP(S) URL object, the `StringUrlHttp` defaults over its href. **/
export type UrlHttp<P extends Override<UrlObjectParams, 'pattern'> = {}> = UrlObjectFormat<
  FormatDefaults<DEFAULT_URL_HTTP_PARAMS, P>
>;
/** A file:// URL object, the `StringUrlFile` defaults over its href. **/
export type UrlFile<P extends Override<UrlObjectParams, 'pattern'> = {}> = UrlObjectFormat<
  FormatDefaults<DEFAULT_URL_FILE_PARAMS, P>
>;

/** Any RFC 3986 URI (`mailto:`, `urn:`, `tel:`), what `format: 'uri'` means; `StringUrl` is web addresses only. **/
export type Uri<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_URI_PARAMS, P>;
/** An RFC 3986 URI reference: a URI, or a relative one like `../a` or `#frag`. **/
export type UriReference<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_URI_REFERENCE_PARAMS, P>;
/** RFC 3987 IRI — a URI whose characters may be non-ASCII. **/
export type Iri<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_IRI_PARAMS, P>;
/** An IRI reference: an IRI, or a relative one. **/
export type IriReference<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_IRI_REFERENCE_PARAMS, P>;
/** RFC 6570 URI template — a URI with `{…}` expressions left to fill in. **/
export type UriTemplate<P extends Override<UrlParams, 'pattern'> = {}> = PresetFormat<'url', DEFAULT_URI_TEMPLATE_PARAMS, P>;
/** RFC 1123 host name. Unlike `Domain` a single label is fine (`localhost`),
 *  since a host name need not be a dotted public name. An `xn--` label is
 *  decoded and checked against the IDNA rules rather than taken on trust. **/
export type Hostname<P extends Override<DomainParams, 'pattern'> = {}> = PresetFormat<'domain', DEFAULT_HOSTNAME_PARAMS, P>;
/** Internationalized host name (RFC 5890) — the same rules as `Hostname` plus
 *  labels written in their own script (`実例.テスト`), including the contextual and
 *  bidirectional rules those bring with them. **/
export type IdnHostname<P extends Override<DomainParams, 'pattern'> = {}> = PresetFormat<
  'domain',
  DEFAULT_IDN_HOSTNAME_PARAMS,
  P
>;
/** RFC 3339 duration string (`P4DT12H30M5S`). A LENGTH of time, so it is not
 *  one of the Date/Time formats and takes no min/max bounds; those describe an
 *  instant. Note this grammar is stricter than the `now±P…` bound specs. **/
export type StringDuration<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_STRING_DURATION_PARAMS,
  P
>;
/** A string that is itself a usable ECMA-262 regular expression — what
 *  `format: 'regex'` asserts. Not to be confused with the `pattern` param,
 *  which is a regex the VALUE must match; here the value IS the regex. **/
export type RegexString<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_REGEX_PARAMS,
  P
>;
/** RFC 6901 JSON pointer (`/store/book/0/title`). The empty string is the
 *  whole document, and so is valid. **/
export type JsonPointer<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_JSON_POINTER_PARAMS,
  P
>;
/** RFC 6901 relative JSON pointer (`1/foo`, `2#`) — a hop count, then either a
 *  pointer or `#` for the key it landed on. **/
export type RelativeJsonPointer<P extends Override<StringParams, 'pattern'> & GeneratorOrSamples<P> = {}> = PresetFormat<
  'stringFormat',
  DEFAULT_RELATIVE_JSON_POINTER_PARAMS,
  P
>;
/* eslint-enable @typescript-eslint/no-empty-object-type */

// ───────────────────── Predefined string builders ───────────────────
// Each builder carries the CONCRETE alias above so its id converges with the type-first `createValidateFn<Email>()`.
// Each takes its type's optional params over the preset defaults, except UUID, whose only param is the pinned version.
// For constraints no preset covers, use `TF.string({…})`.

/** The one body behind every preset that takes params (`alpha`, `ip`, `email`…). The first argument is either a
 *  params bag or the injected entry. **/
// Each preset is its own overloaded function over this body, not a builder a generic factory returns: scriptc cannot
// compile a generic function that a call returns, nor this marker in a callable interface's plain signature.
export function presetFormat(tag: string, formatParamsOrId: unknown, id: unknown): unknown {
  const isParams = isParamsBag(formatParamsOrId);
  const injected: unknown = isParams ? id : (formatParamsOrId ?? id);
  return builderResult(injected as InjectRunTypeId<unknown> | undefined, {
    type: tag,
    formatParams: isParams ? formatParamsOrId : {},
  });
}

/** Alphabetic-only string (`Alpha`); `alpha({maxLength: 3})` adds bounds. **/
export function alpha(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof ALPHA_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof ALPHA_PATTERN}>>;
export function alpha<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof ALPHA_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof ALPHA_PATTERN}, P>>;
export function alpha(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Alphanumeric-only string (`AlphaNumeric`). **/
export function alphaNumeric(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof ALPHANUMERIC_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof ALPHANUMERIC_PATTERN}>>;
export function alphaNumeric<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof ALPHANUMERIC_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof ALPHANUMERIC_PATTERN}, P>>;
export function alphaNumeric(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Digits-only string (`Numeric`). **/
export function numeric(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof NUMERIC_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof NUMERIC_PATTERN}>>;
export function numeric<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof NUMERIC_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof NUMERIC_PATTERN}, P>>;
export function numeric(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Base64-encoded string (`Base64`) — JSON Schema `contentEncoding: 'base64'`. **/
export function base64(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE64_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE64_PATTERN}>>;
export function base64<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE64_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE64_PATTERN}, P>>;
export function base64(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Base32-encoded string (`Base32`) — JSON Schema `contentEncoding: 'base32'`. **/
export function base32(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE32_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE32_PATTERN}>>;
export function base32<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE32_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE32_PATTERN}, P>>;
export function base32(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Base16 / hex-encoded string (`Base16`) — JSON Schema `contentEncoding: 'base16'`. **/
export function base16(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE16_PATTERN}>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE16_PATTERN}>>;
export function base16<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {pattern: typeof BASE16_PATTERN}, P>>
): RunType<PresetFormat<'stringFormat', {pattern: typeof BASE16_PATTERN}, P>>;
export function base16(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** A JSON-parseable string (`JsonContent`) — JSON Schema
 *  `contentMediaType: 'application/json'`. **/
export function jsonContent(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_PARAMS>>;
export function jsonContent<const P extends Override<StringParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_PARAMS, P>>;
export function jsonContent(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** A base64-encoded JSON-parseable string (`JsonContentBase64`) — JSON Schema
 *  `contentMediaType: 'application/json'` + `contentEncoding: 'base64'`. **/
export function jsonContentBase64(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_BASE64_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_BASE64_PARAMS>>;
export function jsonContentBase64<const P extends Override<StringParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_BASE64_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_CONTENT_BASE64_PARAMS, P>>;
export function jsonContentBase64(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Lowercase string (`Lowercase`). The rewrite is applied only by `createFormatTransformFn` and mion's
 *  `sanitizeParams`; validate accepts any case. **/
export function lowercase(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {lowercase: true}}>>
): RunType<PresetFormat<'stringFormat', {transform: {lowercase: true}}>>;
export function lowercase<const P extends Override<StringParams, 'transform'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'transform'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {lowercase: true}}, P>>
): RunType<PresetFormat<'stringFormat', {transform: {lowercase: true}}, P>>;
export function lowercase(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Uppercase string (`Uppercase`). **/
export function uppercase(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {uppercase: true}}>>
): RunType<PresetFormat<'stringFormat', {transform: {uppercase: true}}>>;
export function uppercase<const P extends Override<StringParams, 'transform'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'transform'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {uppercase: true}}, P>>
): RunType<PresetFormat<'stringFormat', {transform: {uppercase: true}}, P>>;
export function uppercase(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** Capitalized string (`Capitalize`). **/
export function capitalize(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {capitalize: true}}>>
): RunType<PresetFormat<'stringFormat', {transform: {capitalize: true}}>>;
export function capitalize<const P extends Override<StringParams, 'transform'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'transform'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', {transform: {capitalize: true}}, P>>
): RunType<PresetFormat<'stringFormat', {transform: {capitalize: true}}, P>>;
export function capitalize(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}

/** Value-first twin of `Transform<T, P>`, converging on the type-first id; over `TF.string()` it is a
 *  `String<{transform: P}>`. Only this outer call resolves an id, the inner builder is the leaf. **/
export function transform<T extends string, const P extends TransformParamsOf<T>>(
  runType: RunType<T>,
  transformParams: CompTimeArgs<ExactParams<P, TransformParamsOf<T>>>,
  id?: InjectRunTypeId<Transform<T, P>>
): RunType<Transform<T, P>> {
  return builderResult(id, {type: 'transform', formatParams: {transform: transformParams}, inner: runType});
}

// The UUID builders take no params, deliberately: `version` is UUIDParams' only member and each alias
// exists to pin it, so an override could only ever turn one alias into another.
/** Version-agnostic UUID (`UUID`). **/
export const uuid = presetBuilder<UUID>('uuid');
/** UUID v4 (`UUIDv4`). **/
export const uuidv4 = presetBuilder<UUIDv4>('uuid');
/** UUID v7 (`UUIDv7`). **/
export const uuidv7 = presetBuilder<UUIDv7>('uuid');

/** IP address, any version (`IP`); `ip({allowLocalHost: true})` also accepts the
 *  hostname `localhost`. **/
export function ip(id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IP_PARAMS>>): RunType<PresetFormat<'ip', DEFAULT_IP_PARAMS>>;
export function ip<const P extends Override<IPParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IP_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IP_PARAMS, P>>;
export function ip(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}
/** IPv4 (`IPv4`); `ipv4({allowPort: true})` requires a trailing port. **/
export function ipv4(
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV4_PARAMS>>
): RunType<PresetFormat<'ip', DEFAULT_IPV4_PARAMS>>;
export function ipv4<const P extends Override<IPParams, 'version'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams, 'version'>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV4_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IPV4_PARAMS, P>>;
export function ipv4(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}
/** IPv6 (`IPv6`). **/
export function ipv6(
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV6_PARAMS>>
): RunType<PresetFormat<'ip', DEFAULT_IPV6_PARAMS>>;
export function ipv6<const P extends Override<IPParams, 'version'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams, 'version'>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV6_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IPV6_PARAMS, P>>;
export function ipv6(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}
/** IP (any) with port (`IPWithPort`). **/
export function ipWithPort(
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IP_PORT_PARAMS>>
): RunType<PresetFormat<'ip', DEFAULT_IP_PORT_PARAMS>>;
export function ipWithPort<const P extends Override<IPParams, 'allowPort'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams, 'allowPort'>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IP_PORT_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IP_PORT_PARAMS, P>>;
export function ipWithPort(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}
/** IPv4 with port (`IPv4WithPort`). **/
export function ipv4WithPort(
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV4_PORT_PARAMS>>
): RunType<PresetFormat<'ip', DEFAULT_IPV4_PORT_PARAMS>>;
export function ipv4WithPort<const P extends Override<IPParams, 'version' | 'allowPort'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams, 'version' | 'allowPort'>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV4_PORT_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IPV4_PORT_PARAMS, P>>;
export function ipv4WithPort(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}
/** IPv6 with port (`IPv6WithPort`). **/
export function ipv6WithPort(
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV6_PORT_PARAMS>>
): RunType<PresetFormat<'ip', DEFAULT_IPV6_PORT_PARAMS>>;
export function ipv6WithPort<const P extends Override<IPParams, 'version' | 'allowPort'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<IPParams, 'version' | 'allowPort'>>>,
  id?: InjectRunTypeId<PresetFormat<'ip', DEFAULT_IPV6_PORT_PARAMS, P>>
): RunType<PresetFormat<'ip', DEFAULT_IPV6_PORT_PARAMS, P>>;
export function ipv6WithPort(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('ip', formatParamsOrId, id);
}

/** Any RFC 3986 URI, any scheme (`Uri`). **/
export function uri(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URI_PARAMS>>;
export function uri<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URI_PARAMS, P>>;
export function uri(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** URI reference, relative allowed (`UriReference`). **/
export function uriReference(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_REFERENCE_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URI_REFERENCE_PARAMS>>;
export function uriReference<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_REFERENCE_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URI_REFERENCE_PARAMS, P>>;
export function uriReference(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** IRI — a URI with non-ASCII characters allowed (`Iri`). **/
export function iri(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_IRI_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_IRI_PARAMS>>;
export function iri<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_IRI_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_IRI_PARAMS, P>>;
export function iri(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** IRI reference, relative allowed (`IriReference`). **/
export function iriReference(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_IRI_REFERENCE_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_IRI_REFERENCE_PARAMS>>;
export function iriReference<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_IRI_REFERENCE_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_IRI_REFERENCE_PARAMS, P>>;
export function iriReference(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** RFC 6570 URI template (`UriTemplate`). **/
export function uriTemplate(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_TEMPLATE_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URI_TEMPLATE_PARAMS>>;
export function uriTemplate<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URI_TEMPLATE_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URI_TEMPLATE_PARAMS, P>>;
export function uriTemplate(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** RFC 1123 host name, single label allowed (`Hostname`). **/
export function hostname(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_HOSTNAME_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_HOSTNAME_PARAMS>>;
export function hostname<const P extends Override<DomainParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_HOSTNAME_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_HOSTNAME_PARAMS, P>>;
export function hostname(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}
/** Internationalized host name (`IdnHostname`). **/
export function idnHostname(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_IDN_HOSTNAME_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_IDN_HOSTNAME_PARAMS>>;
export function idnHostname<const P extends Override<DomainParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_IDN_HOSTNAME_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_IDN_HOSTNAME_PARAMS, P>>;
export function idnHostname(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}
/** RFC 3339 duration string (`StringDuration`). **/
export function stringDuration(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_STRING_DURATION_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_STRING_DURATION_PARAMS>>;
export function stringDuration<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_STRING_DURATION_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_STRING_DURATION_PARAMS, P>>;
export function stringDuration(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** A string that compiles as an ECMA-262 regular expression (`RegexString`). **/
export function regexString(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_REGEX_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_REGEX_PARAMS>>;
export function regexString<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_REGEX_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_REGEX_PARAMS, P>>;
export function regexString(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** RFC 6901 JSON pointer (`JsonPointer`). **/
export function jsonPointer(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_POINTER_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_POINTER_PARAMS>>;
export function jsonPointer<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_JSON_POINTER_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_JSON_POINTER_PARAMS, P>>;
export function jsonPointer(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}
/** RFC 6901 relative JSON pointer (`RelativeJsonPointer`). **/
export function relativeJsonPointer(
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_RELATIVE_JSON_POINTER_PARAMS>>
): RunType<PresetFormat<'stringFormat', DEFAULT_RELATIVE_JSON_POINTER_PARAMS>>;
export function relativeJsonPointer<const P extends Override<StringParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<StringParams, 'pattern'>> & GeneratorOrSamplesArg<P>>,
  id?: InjectRunTypeId<PresetFormat<'stringFormat', DEFAULT_RELATIVE_JSON_POINTER_PARAMS, P>>
): RunType<PresetFormat<'stringFormat', DEFAULT_RELATIVE_JSON_POINTER_PARAMS, P>>;
export function relativeJsonPointer(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('stringFormat', formatParamsOrId, id);
}

/** Domain name (`Domain`); `domain({maxLength: 100})` overrides bounds, keeping
 *  the built-in pattern. **/
export function domain(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PARAMS>>;
export function domain<const P extends Override<DomainParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainParams>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PARAMS, P>>;
export function domain(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}
/** Unicode domain (`DomainUnicode`). **/
export function domainUnicode(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_UNICODE_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_UNICODE_PARAMS>>;
export function domainUnicode<const P extends Override<DomainParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_UNICODE_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_UNICODE_PARAMS, P>>;
export function domainUnicode(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}
/** Punycode domain (`DomainPunycode`). **/
export function domainPunycode(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PUNYCODE_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PUNYCODE_PARAMS>>;
export function domainPunycode<const P extends Override<DomainParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PUNYCODE_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PUNYCODE_PARAMS, P>>;
export function domainPunycode(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}
/** Domain checked label by label (`DomainParts`). **/
export function domainParts(
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PARTS_PARAMS>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PARTS_PARAMS>>;
export function domainParts<const P extends Override<DomainPartsParams, 'names' | 'tld'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<DomainPartsParams, 'names' | 'tld'>>>,
  id?: InjectRunTypeId<PresetFormat<'domain', DEFAULT_DOMAIN_PARTS_PARAMS, P>>
): RunType<PresetFormat<'domain', DEFAULT_DOMAIN_PARTS_PARAMS, P>>;
export function domainParts(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('domain', formatParamsOrId, id);
}

/** Email (`Email`); `email({maxLength: 100})` overrides bounds, keeping the
 *  built-in pattern. **/
export function email(
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PARAMS>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PARAMS>>;
export function email<const P extends Override<EmailParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<EmailParams>>>,
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PARAMS, P>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PARAMS, P>>;
export function email(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('email', formatParamsOrId, id);
}
/** Full RFC 5321 address (`EmailAddress`). **/
export function emailAddress(
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_ADDRESS_PARAMS>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_ADDRESS_PARAMS>>;
export function emailAddress<const P extends Override<EmailParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<EmailParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_ADDRESS_PARAMS, P>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_ADDRESS_PARAMS, P>>;
export function emailAddress(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('email', formatParamsOrId, id);
}
/** Internationalized address (`IdnEmail`). **/
export function idnEmail(
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_IDN_EMAIL_PARAMS>>
): RunType<PresetFormat<'email', DEFAULT_IDN_EMAIL_PARAMS>>;
export function idnEmail<const P extends Override<EmailParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<EmailParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_IDN_EMAIL_PARAMS, P>>
): RunType<PresetFormat<'email', DEFAULT_IDN_EMAIL_PARAMS, P>>;
export function idnEmail(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('email', formatParamsOrId, id);
}
/** Punycode-domain email (`EmailPunycode`). **/
export function emailPunycode(
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PUNYCODE_PARAMS>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PUNYCODE_PARAMS>>;
export function emailPunycode<const P extends Override<EmailParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<EmailParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PUNYCODE_PARAMS, P>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PUNYCODE_PARAMS, P>>;
export function emailPunycode(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('email', formatParamsOrId, id);
}
/** Email checked part by part (`EmailParts`). **/
export function emailParts(
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PARTS_PARAMS>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PARTS_PARAMS>>;
export function emailParts<const P extends Override<EmailPartsParams, 'localPart' | 'domain'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<EmailPartsParams, 'localPart' | 'domain'>>>,
  id?: InjectRunTypeId<PresetFormat<'email', DEFAULT_EMAIL_PARTS_PARAMS, P>>
): RunType<PresetFormat<'email', DEFAULT_EMAIL_PARTS_PARAMS, P>>;
export function emailParts(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('email', formatParamsOrId, id);
}

/** URL string (`StringUrl`); `stringUrl({maxLength: 100})` overrides bounds, keeping the built-in pattern. **/
export function stringUrl(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URL_PARAMS>>;
export function stringUrl<const P extends Override<UrlParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URL_PARAMS, P>>;
export function stringUrl(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** HTTP(S) URL string (`StringUrlHttp`); `stringUrlHttp({maxLength: 100})` retunes the bound. **/
export function stringUrlHttp(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_HTTP_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URL_HTTP_PARAMS>>;
export function stringUrlHttp<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_HTTP_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URL_HTTP_PARAMS, P>>;
export function stringUrlHttp(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}
/** file:// URL string (`StringUrlFile`). **/
export function stringUrlFile(
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_FILE_PARAMS>>
): RunType<PresetFormat<'url', DEFAULT_URL_FILE_PARAMS>>;
export function stringUrlFile<const P extends Override<UrlParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlParams, 'pattern'>>>,
  id?: InjectRunTypeId<PresetFormat<'url', DEFAULT_URL_FILE_PARAMS, P>>
): RunType<PresetFormat<'url', DEFAULT_URL_FILE_PARAMS, P>>;
export function stringUrlFile(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('url', formatParamsOrId, id);
}

/** A URL object field (`Url`); `url({maxLength: 200})` checks its href. **/
export function url(id?: InjectRunTypeId<UrlInstance>): RunType<UrlInstance>;
export function url<const P extends UrlObjectParams>(
  formatParams: CompTimeArgs<ExactParams<P, UrlObjectParams>>,
  id?: InjectRunTypeId<Url<P>>
): RunType<Url<P>>;
export function url<const P extends UrlObjectParams, const B extends string>(
  formatParams: CompTimeArgs<ExactParams<P, UrlObjectParams>>,
  brandTag: BrandArg<B>,
  id?: InjectRunTypeId<Url<P, B>>
): RunType<Url<P, B>>;
export function url(
  formatParamsOrId?: UrlObjectParams | InjectRunTypeId<UrlInstance>,
  brandOrId?: BrandArg<string> | InjectRunTypeId<UrlInstance>,
  id?: InjectRunTypeId<UrlInstance>
): RunType<UrlInstance> {
  const formatParams = isParamsBag(formatParamsOrId) ? formatParamsOrId : {};
  return builderResult(lastInjectedId(formatParamsOrId, brandOrId, id), {type: 'nativeUrl', formatParams});
}

/** HTTP(S) URL object (`UrlHttp`); `urlHttp({maxLength: 100})` retunes the bound. **/
export function urlHttp(
  id?: InjectRunTypeId<UrlObjectFormat<DEFAULT_URL_HTTP_PARAMS>>
): RunType<UrlObjectFormat<DEFAULT_URL_HTTP_PARAMS>>;
export function urlHttp<const P extends Override<UrlObjectParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlObjectParams, 'pattern'>>>,
  id?: InjectRunTypeId<UrlObjectFormat<FormatDefaults<DEFAULT_URL_HTTP_PARAMS, P>>>
): RunType<UrlObjectFormat<FormatDefaults<DEFAULT_URL_HTTP_PARAMS, P>>>;
export function urlHttp(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('nativeUrl', formatParamsOrId, id);
}
/** file:// URL object (`UrlFile`). **/
export function urlFile(
  id?: InjectRunTypeId<UrlObjectFormat<DEFAULT_URL_FILE_PARAMS>>
): RunType<UrlObjectFormat<DEFAULT_URL_FILE_PARAMS>>;
export function urlFile<const P extends Override<UrlObjectParams, 'pattern'>>(
  formatParams: CompTimeArgs<ExactParams<P, Override<UrlObjectParams, 'pattern'>>>,
  id?: InjectRunTypeId<UrlObjectFormat<FormatDefaults<DEFAULT_URL_FILE_PARAMS, P>>>
): RunType<UrlObjectFormat<FormatDefaults<DEFAULT_URL_FILE_PARAMS, P>>>;
export function urlFile(formatParamsOrId?: unknown, id?: unknown): unknown {
  return presetFormat('nativeUrl', formatParamsOrId, id);
}

/** A string-date field (`StringDate`); `stringDate({format: 'DD-MM-YYYY'})`
 *  picks the layout and may add min/max bounds. **/
export function stringDate(id?: InjectRunTypeId<StringDate>): RunType<StringDate>;
export function stringDate<const P extends Partial<DateParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Partial<DateParams>>>,
  id?: InjectRunTypeId<StringDate<P>>
): RunType<StringDate<P>>;
export function stringDate(
  formatParamsOrId?: Partial<DateParams> | InjectRunTypeId<StringDate>,
  id?: InjectRunTypeId<StringDate>
): RunType<StringDate> {
  const formatParams = isParamsBag(formatParamsOrId) ? formatParamsOrId : {};
  const injectedId = typeof formatParamsOrId === 'string' ? formatParamsOrId : id;
  return builderResult(injectedId, {type: 'date', formatParams});
}

/** A string-time field (`StringTime`). **/
export function stringTime(id?: InjectRunTypeId<StringTime>): RunType<StringTime>;
export function stringTime<const P extends Partial<TimeParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Partial<TimeParams>>>,
  id?: InjectRunTypeId<StringTime<P>>
): RunType<StringTime<P>>;
export function stringTime(
  formatParamsOrId?: Partial<TimeParams> | InjectRunTypeId<StringTime>,
  id?: InjectRunTypeId<StringTime>
): RunType<StringTime> {
  const formatParams = isParamsBag(formatParamsOrId) ? formatParamsOrId : {};
  const injectedId = typeof formatParamsOrId === 'string' ? formatParamsOrId : id;
  return builderResult(injectedId, {type: 'time', formatParams});
}

/** A string-dateTime field (`StringDateTime`). **/
export function stringDateTime(id?: InjectRunTypeId<StringDateTime>): RunType<StringDateTime>;
export function stringDateTime<const P extends Partial<DateTimeParams>>(
  formatParams: CompTimeArgs<ExactParams<P, Partial<DateTimeParams>>>,
  id?: InjectRunTypeId<StringDateTime<P>>
): RunType<StringDateTime<P>>;
export function stringDateTime(
  formatParamsOrId?: Partial<DateTimeParams> | InjectRunTypeId<StringDateTime>,
  id?: InjectRunTypeId<StringDateTime>
): RunType<StringDateTime> {
  const formatParams = isParamsBag(formatParamsOrId) ? formatParamsOrId : {};
  const injectedId = typeof formatParamsOrId === 'string' ? formatParamsOrId : id;
  return builderResult(injectedId, {type: 'dateTime', formatParams});
}

// Single mock entry point for every string format, registered once for ReflectionKind.string and dispatching on
// the format name. The value-transform (lowercase/trim) is applied by the mock walker AFTER this returns, so the
// functions here produce the base valid value.

import {registerBuiltinMock} from './mockRegistry.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockOptions} from './mockTypes.ts';
import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import type {
  DomainPartParams,
  DomainPartsParams,
  EmailPartsParams,
  IPParams,
  UUIDParams,
  UrlParams,
  PatternParam,
  Samples,
  StringParams,
} from '../formats/string/stringFormats.ts';
import type {DateParams, DateTimeParams, TimeParams} from '../formats/datetime/stringDateTimeFormats.ts';
import {mockBoundedDate, mockBoundedTime, mockBoundedDateTime} from './mockDateTimeBounds.ts';
import {codePointLength} from './stringParamsAccept.ts';
import {mockFromGenerator} from './generators/index.ts';
import {samplingError} from './samplingError.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockCardNumber} from './mockCardDraw-pure-fns.ts';
import type {CardNumberDraw} from './mockCardDraw-pure-fns.ts';
import {mockChars, mockIp, mockPick} from './mockFormatDraws-pure-fns.ts';
import type {CharsDraw, IpDraw, Pick} from './mockFormatDraws-pure-fns.ts';
import type {CreditCardParams} from '../formats/string/credit-card-pure-fns.ts';

// Returns undefined for an unrecognised name so the walker falls back to the kind-default (a plain random string).
// `random` defaults to the shared native instance so a call without one still works.
function mockStringFormat(annotation: FormatAnnotation, random: MockRandom = nativeMockRandom, options?: MockOptions): unknown {
  const params = annotation.params ?? {};
  switch (annotation.name) {
    case 'stringFormat':
      return mockStringParams(params as StringParams, random);
    case 'uuid':
      // Every v4 is a valid `'any'` UUID; only `'7'` needs its own.
      return (params as Partial<UUIDParams>).version === '7' ? random.uuidV7() : random.uuidV4();
    case 'creditCard':
      return (getRTUtils().getPureFn(mockCardNumber) as CardNumberDraw)(
        random,
        (params as CreditCardParams).networks,
        options?.testCreditCards
      );
    case 'date': {
      const dateParams = params as Partial<DateParams>;
      return mockBoundedDate(dateParams.format ?? 'ISO', dateParams, random);
    }
    case 'time': {
      const timeParams = params as Partial<TimeParams>;
      return mockBoundedTime(timeParams.format ?? 'ISO', timeParams, random);
    }
    case 'dateTime':
      return mockBoundedDateTime(params as Partial<DateTimeParams>, random);
    case 'ip': {
      const {version, allowLocalHost, allowPort} = params as Partial<IPParams>;
      return (getRTUtils().getPureFn(mockIp) as IpDraw)(
        random,
        version === 4 || version === 6 ? version : 0,
        allowLocalHost === true,
        allowPort === true
      );
    }
    case 'domain':
      return lengthFiltered(params, () => mockDomain(params as DomainPartsParams, random));
    case 'email':
      return lengthFiltered(params, () => mockEmail(params as EmailPartsParams, random));
    case 'url':
      return lengthFiltered(params, () => mockUrl(params as UrlParams, random));
    default:
      return undefined;
  }
}

registerBuiltinMock(RunTypeKind.string, mockStringFormat);

// ─────────────────────────── StringFormat ───────────────────────────

function mockStringParams(params: StringParams, random: MockRandom): string {
  if (params.allowedValues) return pickSample(params.allowedValues.val, random) ?? '';
  if (params.generator !== undefined) return mockFromGenerator(params.generator, params, random);
  // A regex can't be reversed, so draw from the supplied samples, keeping only those satisfying the length bounds
  // (e.g. Alpha<{maxLength:3}> must not pick a 5-char sample).
  const sample = pickSample(
    filterSamplesByLength(
      params.mockSamples ?? patternSampleList(params.pattern) ?? toSampleList(params.disallowedValues?.mockSamples),
      params
    ),
    random
  );
  if (sample !== undefined) return sample;
  // `contentMediaType` needs a floor: a random string is not JSON, and a mock must satisfy its own validator.
  // The shipped JsonContent aliases carry a sample pool, so only a hand-written `String<{contentMediaType: …}>`
  // reaches here, and the emptiest valid document is the answer.
  if (params.contentMediaType === 'application/json') {
    return params.contentEncoding === 'base64' ? 'e30=' : '{}';
  }
  const charSet = params.allowedChars?.val ?? asCharString(params.disallowedChars?.mockSamples);
  const chars = getRTUtils().getPureFn(mockChars) as CharsDraw;
  if (charSet) return chars(random, Math.max(1, pickMockLength(params, random)), charSet);
  if (params.pattern !== undefined) {
    throw new Error(
      'StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — ' +
        'none survived (every sample violates length/minLength/maxLength), or none exist. The build ' +
        'auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) ' +
        'requires declaring mockSamples explicitly.'
    );
  }
  return chars(random, pickMockLength(params, random));
}

// patternSampleList returns a pattern's `mockSamples` as a string[]: the Go scanner emits an array even when the
// source literal was a single char-set string.
function patternSampleList(pattern: PatternParam | undefined): readonly string[] | undefined {
  const samples = (pattern as {mockSamples?: Samples} | undefined)?.mockSamples;
  return toSampleList(samples);
}

// Counts code points, as the validator does. All samples out of bounds → EMPTY, never the unfiltered list: they would
// fail the validator, so the caller falls through to a bounded synthesizer or throws.
function filterSamplesByLength(samples: readonly string[] | undefined, params: StringParams): readonly string[] | undefined {
  if (!samples || samples.length === 0) return samples;
  if (params.length === undefined && params.minLength === undefined && params.maxLength === undefined) return samples;
  return samples.filter((sample) => {
    const size = codePointLength(sample);
    if (params.length !== undefined && size !== params.length) return false;
    if (params.minLength !== undefined && size < params.minLength) return false;
    if (params.maxLength !== undefined && size > params.maxLength) return false;
    return true;
  });
}

// pickSample returns a random entry from a non-empty list, else undefined.
function pickSample(samples: readonly string[] | undefined, random: MockRandom): string | undefined {
  if (!samples || samples.length === 0) return undefined;
  return (getRTUtils().getPureFn(mockPick) as Pick)(random, samples);
}

function toSampleList(samples: Samples | undefined): readonly string[] | undefined {
  if (samples === undefined) return undefined;
  return typeof samples === 'string' ? [samples] : samples;
}

function asCharString(samples: Samples | undefined): string | undefined {
  return typeof samples === 'string' ? samples : undefined;
}

function pickMockLength(params: StringParams, random: MockRandom): number {
  if (params.length !== undefined) return params.length;
  if (params.maxLength !== undefined && params.minLength !== undefined) {
    return random.int(params.minLength, params.maxLength);
  }
  if (params.maxLength !== undefined) return random.int(0, params.maxLength);
  if (params.minLength !== undefined) return random.int(params.minLength, params.minLength + 8);
  return random.int(1, 16);
}

// negativeForStringFormat is the wrong value for a string format with a more interesting failure than "not a
// string"; undefined for every format without one, so the caller falls back to the generic inverse.
// For a card number that means a real number with ONE digit changed, which always breaks the Luhn sum, since
// `123` only exercises the base string check.
export function negativeForStringFormat(annotation: FormatAnnotation | undefined, value: unknown): unknown {
  if (annotation?.name !== 'creditCard' || typeof value !== 'string') return undefined;
  for (let i = value.length - 1; i >= 0; i--) {
    const charCode = value.charCodeAt(i);
    if (charCode < 48 || charCode > 57) continue;
    return value.slice(0, i) + String((charCode - 48 + 1) % 10) + value.slice(i + 1);
  }
  return 'not-a-card';
}

// Date / Time / DateTime mocking lives in ./mockDateTimeBounds.ts: honoring the min/max bounds (absolute or
// relative now±P) so the mock re-passes validate requires mirroring the validator's per-kind key scale.

// ─────────────────────────── Domain / Email ─────────────────────────

function mockDomain(params: DomainPartsParams, random: MockRandom): string {
  // The validator accepts only these exact domains, as in mockStringParams.
  if (params.allowedValues) {
    const allowed = pickSample(params.allowedValues.val, random);
    if (allowed !== undefined) return allowed;
  }
  // DomainParts: the samples live per part, not on the root.
  if (params.names || params.tld) {
    const name = pickSample(domainPartSamples(params.names), random) ?? 'example';
    const tld = pickSample(domainPartSamples(params.tld), random) ?? 'com';
    return `${name}.${tld}`;
  }
  return pickSample(params.mockSamples ?? patternSampleList(asPattern(params.pattern)), random) ?? 'example.com';
}

// domainPartSamples prefers a names/tld sub-format's own `mockSamples` over its `pattern.mockSamples`.
function domainPartSamples(part: DomainPartParams | undefined): readonly string[] | undefined {
  if (!part) return undefined;
  return toSampleList(part.mockSamples) ?? patternSampleList(asPattern(part.pattern));
}

// Named-family draws come from pattern sample pools predating any schema-sibling length bounds (the JSON Schema
// door REPLACES the brand's default bounds with the document's), so filter the draw so validate(mock()) holds.
// Bounds no pool entry satisfies are an authoring problem to surface, hence the loud exhaustion after the budget.
function lengthFiltered(params: object, draw: () => string): string {
  const {minLength, maxLength} = params as {minLength?: number; maxLength?: number};
  if (minLength === undefined && maxLength === undefined) return draw();
  for (let attempt = 0; attempt < 32; attempt++) {
    const candidate = draw();
    // Code points, matching the emitted validator's bounds: an astral character must not be filtered out over a
    // `.length` the validator never looks at.
    const size = codePointLength(candidate);
    if ((minLength === undefined || size >= minLength) && (maxLength === undefined || size <= maxLength)) {
      return candidate;
    }
  }
  throw samplingError(
    'Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit.'
  );
}

function mockEmail(params: EmailPartsParams, random: MockRandom): string {
  if (params.localPart || params.domain) {
    const local = params.localPart ? mockStringParams(params.localPart, random) : 'user';
    const domain = params.domain ? mockDomain(params.domain, random) : 'example.com';
    return `${local}@${domain}`;
  }
  return pickSample(params.mockSamples ?? patternSampleList(asPattern(params.pattern)), random) ?? 'john@example.com';
}

// ──────────────────────────────── URL ───────────────────────────────

/** A URL object for the native URL class, honouring a `nativeUrl` format's params. **/
export function mockUrlObject(annotation: FormatAnnotation | undefined, random: MockRandom = nativeMockRandom): URL {
  const params = (annotation?.name === 'nativeUrl' ? annotation.params : undefined) ?? {};
  // Bounds are checked on the href, which normalises the drawn text (a trailing slash, a lowercased host).
  return new URL(lengthFiltered(params, () => new URL(mockUrl(params as UrlParams, random)).href));
}

function mockUrl(params: UrlParams, random: MockRandom): string {
  // URL formats bake their scheme set into the pattern, which can't be reversed, so draw from its mockSamples.
  // The default only fits the generic URL.
  return pickSample(params.mockSamples ?? patternSampleList(asPattern(params.pattern)), random) ?? 'https://example.com';
}

// asPattern coerces a domain/email/url `pattern` param (`{source, flags}` or `{val: RegExp}`) to PatternParam:
// only the `mockSamples` field matters for mocking.
function asPattern(pattern: unknown): PatternParam | undefined {
  return pattern as PatternParam | undefined;
}

// Typecheck gate: every Go format maps to its params type here, and the options of both are the same and hold the same.
// The build refuses an option missing from ts-go-runtypes/pkg/schemadoc/format_params.go. The type-only values are
// referenced by `test` so lint leaves them.

import {expect, test} from 'vitest';
import type {FormatOptions} from '../../src/go-generated/formatErrorKeys.generated.ts';
import type {FormatErrorKeys as PublicFormatErrorKeys} from '@mionjs/run-types/formats';
import type {FormatName} from '../../src/go-generated/typeFormats.generated.ts';
import type {NumberParams} from '../../src/formats/numberFormats.ts';
import type {BigIntParams} from '../../src/formats/bigintFormats.ts';
import type {
  DomainPartsParams,
  EmailPartsParams,
  IPParams,
  StringParams,
  UrlObjectParams,
  UrlParams,
  UUIDParams,
} from '../../src/formats/string/stringFormats.ts';
import type {CreditCardParams} from '../../src/formats/string/credit-card-pure-fns.ts';
import type {DateParams, DateTimeParams, TimeParams} from '../../src/formats/datetime/stringDateTimeFormats.ts';
import type {NativeDateParams} from '../../src/formats/datetime/dateFormats.ts';
import type {TemporalFormatParamsByName} from '../../src/formats/datetime/temporalFormats.ts';
import type {FormattedCollectionParams, FormattedObjectParams} from '../../src/formats/structural.ts';

// A new format in the Go registry is a missing key here: add its params type.
type ParamsByFormat = Exhaustive<{
  numberFormat: NumberParams;
  bigintFormat: BigIntParams;
  stringFormat: StringParams;
  url: UrlParams;
  nativeUrl: UrlObjectParams;
  uuid: UUIDParams;
  ip: IPParams;
  creditCard: CreditCardParams;
  email: EmailPartsParams;
  domain: DomainPartsParams;
  date: DateParams;
  time: TimeParams;
  dateTime: DateTimeParams;
  nativeDate: NativeDateParams;
  temporalInstant: TemporalFormatParamsByName['temporalInstant'];
  temporalZonedDateTime: TemporalFormatParamsByName['temporalZonedDateTime'];
  temporalPlainDate: TemporalFormatParamsByName['temporalPlainDate'];
  temporalPlainTime: TemporalFormatParamsByName['temporalPlainTime'];
  temporalPlainDateTime: TemporalFormatParamsByName['temporalPlainDateTime'];
  temporalPlainYearMonth: TemporalFormatParamsByName['temporalPlainYearMonth'];
  formattedArray: FormattedCollectionParams;
  formattedSet: FormattedCollectionParams;
  formattedMap: FormattedCollectionParams;
  formattedObject: FormattedObjectParams;
}>;
type Exhaustive<Map extends Record<FormatName, object>> = Map;

// `contains`, `patternProperties` and `propertyNames` hold a type, and a list or a RegExp has no options inside.
type HoldsOptions<Value> = Value extends readonly unknown[] | RegExp
  ? never
  : Value extends object
    ? string extends keyof Value
      ? never
      : Value
    : never;
type OptionPaths<Params> = Params extends unknown
  ? {
      [Name in keyof Params & string]-?: [NonNullable<Params[Name]>] extends [never]
        ? never
        : Name | `${Name}.${OptionPaths<HoldsOptions<NonNullable<Params[Name]>>>}`;
    }[keyof Params & string]
  : never;

// A new option is listed here under its format: add it to the Go list, then regenerate.
type MissingInGo = {[Name in FormatName]: Exclude<OptionPaths<ParamsByFormat[Name]>, OptionPaths<FormatOptions[Name]>>};
type MissingInTypes = {[Name in FormatName]: Exclude<OptionPaths<FormatOptions[Name]>, OptionPaths<ParamsByFormat[Name]>>};
type None = {[Name in FormatName]: never};
const everyOptionListed: [None, None] = null as unknown as [MissingInGo, MissingInTypes];

test('the build knows the options the types have, and no other (checked by tsc)', () => {
  expect(everyOptionListed).toBeNull();
});

// Go names the values of a text option only where it takes no other, and never the values of a number.
type Loose<Value, AnyText> = Value extends string
  ? AnyText extends true
    ? string
    : Value
  : Value extends number
    ? number
    : Value extends boolean
      ? boolean
      : Value extends readonly (infer Item)[]
        ? readonly Loose<Item, true>[]
        : Value;
type Same<Loosened, InGo> = [Loosened, InGo] extends [InGo, Loosened] ? true : false;
type OtherKinds<Params, Go> = Params extends unknown
  ? {
      [Name in keyof Params & keyof Go & string]-?: unknown extends Go[Name]
        ? never
        : [Go[Name]] extends [string | number | bigint | boolean | readonly string[]]
          ? Same<Loose<NonNullable<Params[Name]>, string extends Go[Name] ? true : false>, Go[Name]> extends true
            ? never
            : Name
          : `${Name}.${OtherKinds<NonNullable<Params[Name]>, Go[Name]>}`;
    }[keyof Params & keyof Go & string]
  : never;
const everyOptionOfOneKind: None = null as unknown as {
  [Name in FormatName]: OtherKinds<ParamsByFormat[Name], FormatOptions[Name]>;
};

test('an option holds the same in the build and in the types (checked by tsc)', () => {
  expect(everyOptionOfOneKind).toBeNull();
});

// The public `/formats` subpath carries the same key table code built on run-types reads.
const publicKeys: Record<FormatName, string> = null as unknown as {[Name in FormatName]: PublicFormatErrorKeys[Name]};

test('FormatErrorKeys is exported from @mionjs/run-types/formats (checked by tsc)', () => {
  expect(publicKeys).toBeNull();
});

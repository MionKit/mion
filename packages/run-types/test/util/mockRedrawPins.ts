// The seeded values of each generator, redraw and sampling failure case, recorded on the walker before its code moved.

import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import type {GeneratedMockCase} from './generatedMockCase.ts';
import {mockedText} from './generatedMockNativeAsserts.ts';

/** `<mocks of seed 1 to 5> | <the draw after each>`: the next draw tells how many came before. */
export function redrawPinOf(testCase: GeneratedMockCase): string {
  const {runType} = testCase.static();
  const values: string[] = [];
  const next: string[] = [];
  for (let seed = 1; seed <= 5; seed++) {
    const random = new MockRandom(seed);
    const mocked = () => {
      const value = mockRunType(runType, {mock: {...defaultMockOptions, maxRandomItemsLength: 3, random}}, []);
      return value instanceof URL ? value.href : value;
    };
    values.push(mockedText(mocked));
    next.push(random.float().toFixed(6));
  }
  return `${values.join(' ~ ')} | ${next.join(' ')}`;
}

/** By case of test/suites/generated-mocks/Generator*.ts. */
export const REDRAW_PINS: Record<string, string> = {
  generator_all:
    '{city: string Buenos Aires, companyName: string Sullivan - Kaur, country: string Canada, email: string easy_brian@zoho.com, firstName: string Anthony, fullName: string Michael Morris, jobTitle: string Community Manager, lastName: string Sato, loremIpsum: string A convallis habitant mi sit nibh justo adipiscing faucibus ac., phoneCountryCode: string +966, phoneNumber: string +493680925115, phoneNumberLocal: string 7377038339, postcode: string 47162, state: string Massachusetts, streetAddress: string 771 Alex Circle} ~ {city: string Marseille, companyName: string Bailey and Robinson, country: string Netherlands, email: string wild_elena@yahoo.com, firstName: string Owen, fullName: string Henry Kowalski, jobTitle: string Community Manager, lastName: string Wilson, loremIpsum: string Nec vulputate arcu tortor amet vivamus blandit nisl nibh bibendum dui ipsum., phoneCountryCode: string +43, phoneNumber: string +353753493698, phoneNumberLocal: string 75683741, postcode: string 80360-7811, state: string South Dakota, streetAddress: string 9955 Carmen Street} ~ {city: string Accra, companyName: string Rodriguez Group, country: string Ukraine, email: string epic_naomi@yahoo.com, firstName: string Christian, fullName: string Brianna Sousa, jobTitle: string Teacher, lastName: string Hamilton, loremIpsum: string Pharetra est convallis dui fusce laoreet tincidunt diam eros., phoneCountryCode: string +62, phoneNumber: string +56240686429, phoneNumberLocal: string 902054947, postcode: string 38004, state: string Pennsylvania, streetAddress: string 8203 Amara Gardens} ~ {city: string Charlotte, companyName: string Walker Industries, country: string South Korea, email: string fast_maria@mail.com, firstName: string Chen, fullName: string Jordan Bell, jobTitle: string Financial Analyst, lastName: string Petrov, loremIpsum: string Posuere eleifend tellus lobortis consectetur lacinia libero., phoneCountryCode: string +971, phoneNumber: string +46701542809, phoneNumberLocal: string 44798110, postcode: string 58265, state: string North Dakota, streetAddress: string 1835 Kaur Highway} ~ {city: string Phoenix, companyName: string Flores and Anderson, country: string Japan, email: string giant_henry@yahoo.com, firstName: string Naomi, fullName: string Antonio Oliveira, jobTitle: string Event Planner, lastName: string Suzuki, loremIpsum: string Adipiscing accumsan laoreet elit pretium vestibulum proin enim tellus tristique scelerisque., phoneCountryCode: string +212, phoneNumber: string +32807614759, phoneNumberLocal: string 2565854590, postcode: string 54787-4948, state: string Arkansas, streetAddress: string 7148 Victoria Square} | 0.989345 0.056637 0.000995 0.875431 0.363561',
  generator_bounds:
    'string Cristina Wu ~ string Evelyn Bell ~ string Adam Petrov ~ string Brianna Liu ~ string Mateo Green | 0.343742 0.642853 0.713840 0.360750 0.233663',
  generator_length:
    'string 12973 ~ string 56506 ~ string 00977 ~ string 20693 ~ string 76422 | 0.055109 0.863556 0.325055 0.883925 0.942144',
  generator_length_empty: 'string  ~ string  ~ string  ~ string  ~ string  | 0.297642 0.622160 0.027443 0.073197 0.673863',
  generator_pattern:
    'string 2795 Oliveira Row ~ string 5508 Alexis Passage ~ string 1072 Armstrong Path ~ string 3694 Taylor Terrace ~ string 8112 Henry Crescent | 0.589724 0.395004 0.588891 0.246645 0.446386',
  generator_allowed_chars:
    'string Boadalanada ~ string Dasseille ~ string Accba ~ string Cbaslolde ~ string Sdoenic | 0.055109 0.026228 0.966798 0.883925 0.233663',
  generator_disallowed_chars:
    'string CzEch REpUblIc ~ string PhIlIppInEs ~ string BrAzIl ~ string NEw ZEAlAnd ~ string NIgErIA | 0.297642 0.622160 0.027443 0.073197 0.673863',
  generator_disallowed_values:
    'string North Carolina ~ string Mississippi ~ string Alaska ~ string Pennsylvania ~ string New York | 0.297642 0.622160 0.027443 0.073197 0.673863',
  generator_rewritten:
    'string ARMSTRONG ~ string JACKSON ~ string BELL ~ string DANIELS ~ string SANTOS | 0.297642 0.622160 0.027443 0.073197 0.673863',
  generator_no_value:
    "throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 0.919192 0.433311 0.988686 0.400715 0.773061",
  generator_custom:
    'string ant ~ string éléphant ~ string Badger ~ string Badger ~ string Badger | 0.973607 0.813155 0.194371 0.860878 0.492652',
  generator_custom_bounds:
    'string ant élé ~ string éléphan ~ string Badger ~ string Badger ~ string Badger | 0.199547 0.813155 0.194371 0.860878 0.492652',
  generator_unregistered:
    "throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. ~ throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. ~ throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. ~ throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. ~ throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. | 0.201164 0.767171 0.358518 0.427734 0.455966",
  generator_in_email:
    'string Catherine@mion.io ~ string Dominic@wiki.net ~ string Adam@domain.io ~ string Brianna@domain.net ~ string Mateo@wiki.org | 0.789917 0.026228 0.709279 0.932149 0.291285',
  generator_in_email_bounds:
    'string Owen@wiki.org ~ string Amy@domain.io ~ string Adam@domain.io ~ string Kevin@wiki.io ~ string Mateo@wiki.org | 0.737471 0.096468 0.709279 0.755021 0.291285',
  generator_custom_in_email:
    'string ant@mionkit.com ~ string ant@domain.io ~ string ant@mionkit.net ~ string ant@wiki.io ~ string ant@mionkit.com | 0.297642 0.096468 0.713840 0.360750 0.446386',
  nested_members:
    '{deep: {url: string https://example.com}, mail: undefined undefined, names: [], pair: [string b💩.dev, undefined undefined], word: string ant} ~ {deep: {url: undefined undefined}, mail: undefined undefined, names: [string Aiden Price, string Albert Liu], pair: [string b💩.dev, string Amber Kang], word: string éléphant} ~ {deep: {url: undefined undefined}, mail: string john@example.com, names: [], pair: [string b💩.dev, undefined undefined], word: string Badger} ~ {deep: {url: undefined undefined}, mail: undefined undefined, names: [string Stella Zhao], pair: [string b💩.dev, undefined undefined], word: string Badger} ~ {deep: {url: undefined undefined}, mail: string contact@test.org, names: [string Clara Ito, string Fatima Khan], pair: [string b💩.dev, undefined undefined], word: string Badger} | 0.478292 0.859550 0.325055 0.203677 0.157484',
  nested_index:
    '{} ~ {key0: string crocodile, key1: string crocodile, key2: string Matthew Ali} ~ {key0: string Zoe Foster} ~ {key0: string Badger} ~ {key0: string Edward Yang} | 0.973607 0.017789 0.578797 0.073197 0.048403',
  redrawn_domain:
    'string b💩.dev ~ string b💩.dev ~ string b💩.dev ~ string b💩.dev ~ string b💩.dev | 0.199547 0.813155 0.709279 0.299376 0.673863',
  redrawn_domain_parts:
    'string roberta.io ~ string roberta.io ~ string roberta.io ~ string roberta.io ~ string roberta.io | 0.343742 0.500897 0.713840 0.360750 0.471461',
  redrawn_email:
    'string john@example.com ~ string contact@test.org ~ string jane.doe@mion.io ~ string jane.doe@mion.io ~ string jane.doe@mion.io | 0.973607 0.813155 0.194371 0.860878 0.492652',
  redrawn_url:
    'string https://example.com ~ string http://mion.io/path ~ string http://mion.io/path ~ string http://mion.io/path ~ string http://mion.io/path | 0.973607 0.622160 0.194371 0.860878 0.492652',
  redrawn_never:
    'throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. | 0.393755 0.804509 0.958885 0.473193 0.672127',
  no_sample:
    'throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. | 0.201164 0.767171 0.358518 0.427734 0.455966',
  union_next_arm:
    'number 9737 ~ number 8980 ~ number 1943 ~ number 8609 ~ number 4927 | 0.199547 0.121302 0.008105 0.299376 0.790317',
  union_next_arm_generator:
    'boolean false ~ boolean false ~ boolean true ~ boolean true ~ boolean true | 0.973607 0.897969 0.194371 0.860878 0.492652',
  union_no_arm:
    "throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. ~ throws Mock generator `city`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 0.994274 0.443121 0.275326 0.253569 0.457371",
  union_middle:
    '{b: number 9737} ~ {c: boolean false} ~ {c: boolean false} ~ {c: boolean true} ~ {c: boolean false} | 0.199547 0.500897 0.958885 0.309037 0.843521',
  union_last:
    '{b: number 9737} ~ {b: number 8980} ~ {b: number 1943} ~ {b: number 8609} ~ {b: number 4927} | 0.199547 0.121302 0.008105 0.299376 0.790317',
  union_nested:
    'object null ~ object null ~ object null ~ object null ~ object null | 0.973607 0.786804 0.194371 0.860878 0.492652',
  union_other_error:
    "object null ~ throws Mock generator `caseUnregistered` is not registered; call registerMockGenerator('caseUnregistered', fn) before creating the mock. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. ~ throws StringFormat: a `pattern` needs `mockSamples` compatible with the length bounds to mock — none survived (every sample violates length/minLength/maxLength), or none exist. The build auto-generates them from the regex; building without the plugin/CLI (or with patternSampleCount 0) requires declaring mockSamples explicitly. | 0.973607 0.813155 0.194371 0.860878 0.492652",
  union_picked:
    '{b: number 3937} ~ {b: number 8132} ~ {b: number 9589} ~ {b: number 4732} ~ {b: number 4184} | 0.383760 0.500897 0.903597 0.620447 0.953635',
  union_in_lists:
    '[] ~ [object null, object null, object null] ~ [object null] ~ [object null] ~ [{word: string éléphant}] | 0.973607 0.283141 0.008105 0.473193 0.673863',
  union_recursive:
    'object null ~ object null ~ {name: string ant, next: object null} ~ {name: string crocodile, next: object null} ~ {name: string ant, next: {name: string éléphant, next: object null}} | 0.973607 0.897969 0.966798 0.359433 0.243806',
  redrawn_object:
    'string https://example.com/ ~ string http://mion.io/a/b ~ string https://example.com/ ~ string https://example.com/ ~ string https://example.com/ | 0.973607 0.813155 0.194371 0.860878 0.492652',
  redrawn_href:
    'string https://a.io/ ~ string https://a.io/ ~ string https://a.io/ ~ string https://a.io/ ~ string https://a.io/ | 0.973607 0.642853 0.194371 0.860878 0.492652',
  redrawn_object_never:
    'throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. ~ throws Cannot mock format: no sample satisfied the minLength/maxLength bounds after 32 attempts — widen the bounds or provide mockSamples that fit. | 0.146215 0.246173 0.837789 0.300359 0.425861',
  redrawn_object_union:
    'object null ~ object null ~ object null ~ object null ~ object null | 0.973607 0.523505 0.194371 0.860878 0.492652',
};

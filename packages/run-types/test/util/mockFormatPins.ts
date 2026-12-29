// The seeded values of each format form, recorded before the draws moved into pure functions.

import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import type {MockOptions} from '../../src/mocking/mockTypes.ts';
import type {GeneratedMockCase} from './generatedMockCase.ts';

/** Seeded, every method of MockRandom draws through `float`. **/
class CountingRandom extends MockRandom {
  draws = 0;

  override float(): number {
    this.draws++;
    return super.float();
  }
}

export function pinOf(testCase: GeneratedMockCase, options: Partial<MockOptions>): string {
  const {runType} = testCase.static();
  const values: string[] = [];
  const draws: number[] = [];
  for (let seed = 1; seed <= 5; seed++) {
    const random = new CountingRandom(seed);
    const value = mockRunType(runType, {mock: {...defaultMockOptions, ...options, random}}, []);
    values.push(value instanceof Date ? value.toISOString() : String(value));
    draws.push(random.draws);
  }
  return `${values.join(' ~ ')} | ${draws.join(' ')}`;
}

/** `<mocks of seed 1 to 5> | <draws of each>`, by case of test/suites/generated-mocks/Format*.ts. */
export const FORMAT_PINS: Record<string, string> = {
  letters: '8ms5 ~ YFMGbN1SyZbbm ~ mab7RS ~ 1seO5w2 ~ EWPDso6d | 5 14 7 8 9',
  letters_max: '8 ~ YFMG ~ ma ~ 1s ~ EW | 2 5 3 3 3',
  letters_min: '8ms5 ~ YFMGbN1Sy ~ mab7RS ~ 1seO5w ~ EWPDso6 | 5 10 7 7 8',
  letters_range: '8ms ~ YFMGb ~ mab ~ 1seO ~ EWPD | 4 6 4 5 5',
  letters_length: 'm8ms ~ VYFM ~ wmab ~ A1se ~ CEWP | 4 4 4 4 4',
  letters_empty: ' ~  ~  ~  ~  | 0 0 0 0 0',
  allowed_chars: 'caac ~ cbbbabccb ~ aaaccc ~ caabcb ~ bccbaac | 5 10 7 7 8',
  allowed_chars_length: 'xzxxzzy ~ zzyyyxy ~ yxxxzzz ~ yzxxyzy ~ yyzzyxx | 7 7 7 7 7',
  allowed_chars_max: 'b ~ bb ~ a ~ b ~ a | 2 3 2 2 2',
  allowed_chars_astral: '💩a ~ 💩bbba ~ aaa ~ 💩aa ~ b💩💩 | 3 6 4 4 4',
  unread_char_samples: 'caac ~ cbbbabccbcaaa ~ aaaccc ~ caabcbc ~ bccbaaca | 5 14 7 8 9',
  unread_value_samples: 'red ~ green ~ red ~ red ~ red | 1 1 1 1 1',
  disallowed_chars: '- ~ -ccca ~ aa ~ -b ~ b-c | 2 6 3 3 4',
  disallowed_values: 'ana ~ eve ~ bob ~ bob ~ bob | 1 1 1 1 1',
  disallowed_values_text: 'zoe ~ zoe ~ zoe ~ zoe ~ zoe | 1 1 1 1 1',
  allowed_values: 'red ~ blue ~ green ~ green ~ green | 1 1 1 1 1',
  allowed_value: 'only ~ only ~ only ~ only ~ only | 1 1 1 1 1',
  allowed_values_none: ' ~  ~  ~  ~  | 0 0 0 0 0',
  samples: 'a ~ ccc ~ bb ~ bb ~ bb | 1 1 1 1 1',
  samples_filtered: 'bb ~ 💩💩 ~ bb ~ bb ~ bb | 1 1 1 1 1',
  samples_one: 'solo ~ solo ~ solo ~ solo ~ solo | 1 1 1 1 1',
  samples_quoted: '"q" ~   ~ a\\b ~ a\\b ~ l1\nl2 | 1 1 1 1 1',
  pattern: 'ab-1 ~ ef-3 ~ cd-2 ~ cd-2 ~ cd-2 | 1 1 1 1 1',
  pattern_own_samples: 'zz_9 ~ yy_8 ~ zz_9 ~ zz_9 ~ zz_9 | 1 1 1 1 1',
  pattern_filtered: 'abc ~ World ~ Hello ~ Hello ~ Hello | 1 1 1 1 1',
  base64: ' ~ SGVsbG8= ~ QQ== ~ QQ== ~ QQ== | 1 1 1 1 1',
  json_content:
    '[] ~ [{"sku":"A-1","qty":2},{"sku":"B-7","qty":11}] ~ null ~ null ~ {"id":42,"name":"Ada Lovelace","active":true,"score":-1500} | 1 1 1 1 1',
  json: '{} ~ {} ~ {} ~ {} ~ {} | 0 0 0 0 0',
  json_base64: 'e30= ~ e30= ~ e30= ~ e30= ~ e30= | 0 0 0 0 0',
  lowercase: 'ab ~ ef ~ cd ~ cd ~ cd | 1 1 1 1 1',
  uppercase: '8M ~ YFMGBN1 ~ MAB ~ 1SEO ~ EWPD | 3 8 4 5 5',
  capitalize: 'Caa ~ Cbbbabcc ~ Aaacc ~ Caabc ~ Bccbaa | 4 9 6 6 7',
  trim: 'a ~ b ~ a ~ a ~ a | 1 1 1 1 1',
  replace: 'a_b-c ~ d ~ a_b-c ~ a_b-c ~ a_b-c | 1 1 1 1 1',
  replace_all: 'aa-aa ~ b ~ aa-aa ~ aa-aa ~ aa-aa | 1 1 1 1 1',
  uuid: '3f34ec50-7942-4b24-a72f-4a8d14dc3a8e ~ cd8980ad-b6d0-403e-965f-6a71d468de53 ~ 5300fbb5-997d-4b25-87da-780f6ad4c6e4 ~ 6d41ae5e-f3cc-4f36-a4b9-35322b8a6209 ~ 77ca743f-070a-4884-b789-5537dce26f90 | 31 31 31 31 31',
  uuid_v4:
    '3f34ec50-7942-4b24-a72f-4a8d14dc3a8e ~ cd8980ad-b6d0-403e-965f-6a71d468de53 ~ 5300fbb5-997d-4b25-87da-780f6ad4c6e4 ~ 6d41ae5e-f3cc-4f36-a4b9-35322b8a6209 ~ 77ca743f-070a-4884-b789-5537dce26f90 | 31 31 31 31 31',
  uuid_v7:
    '018bd018-e77b-734e-bc50-7942b24672f4 ~ 018bd0a9-cd4c-7898-90ad-b6d003e165f6 ~ 018bd041-2fd6-700f-bbb5-997db2587da7 ~ 018bd052-e7f7-741a-9e5e-f3ccf3664b93 ~ 018bd05a-2227-7ca7-b43f-070a88477895 | 20 20 20 20 20',
  ip: '::1 ~ 208.128.159.135 ~ 213:706:f77f:b592:b6bd:5336:942b:96c0 ~ ::1 ~ ca51:ac81:78b1:4a91:3bd1:f12f:c64:7245 | 3 5 10 3 10',
  ip_localhost:
    '::1 ~ localhost ~ 213:706:f77f:b592:b6bd:5336:942b:96c0 ~ ::1 ~ ca51:ac81:78b1:4a91:3bd1:f12f:c64:7245 | 3 2 10 3 10',
  ip_port:
    '[::1]:19506 ~ localhost:32826 ~ [213:706:f77f:b592:b6bd:5336:942b:96c0]:31092 ~ [::1]:4797 ~ [ca51:ac81:78b1:4a91:3bd1:f12f:c64:7245]:1862 | 4 3 11 4 11',
  ip_v4: '51.249.51.76 ~ 196.208.128.159 ~ 91.49.2.7 ~ 109.220.76.18 ~ 116.126.202.172 | 4 4 4 4 4',
  ip_v4_localhost: '249.51.76.235 ~ 208.128.159.135 ~ 49.2.7.247 ~ 220.76.18.165 ~ 126.202.172.120 | 5 5 5 5 5',
  ip_v4_port:
    '51.249.51.76:60251 ~ 196.208.128.159:34805 ~ 91.49.2.7:63360 ~ 109.220.76.18:42289 ~ 116.126.202.172:30897 | 5 5 5 5 5',
  ip_v6:
    'f93d:3315:4c31:eb5a:ca37:57ff:e1b:7a70 ~ d02a:803a:9f45:87f5:6b6:a491:dd11:b96f ~ 31c2:213:706:f77f:b592:b6bd:5336:942b ~ dc61:4ca3:12bc:a530:eea0:5c59:e247:fb77 ~ 7e1d:ca51:ac81:78b1:4a91:3bd1:f12f:c64 | 9 9 9 9 9',
  ip_v6_uppercase:
    'F93D:3315:4C31:EB5A:CA37:57FF:E1B:7A70 ~ D02A:803A:9F45:87F5:6B6:A491:DD11:B96F ~ 31C2:213:706:F77F:B592:B6BD:5336:942B ~ DC61:4CA3:12BC:A530:EEA0:5C59:E247:FB77 ~ 7E1D:CA51:AC81:78B1:4A91:3BD1:F12F:C64 | 9 9 9 9 9',
  ip_v6_port:
    '[f93d:3315:4c31:eb5a:ca37:57ff:e1b:7a70]:38648 ~ [d02a:803a:9f45:87f5:6b6:a491:dd11:b96f]:25886 ~ [31c2:213:706:f77f:b592:b6bd:5336:942b]:38593 ~ [dc61:4ca3:12bc:a530:eea0:5c59:e247:fb77]:16164 ~ [7e1d:ca51:ac81:78b1:4a91:3bd1:f12f:c64]:29254 | 10 10 10 10 10',
  domain: 'example.com ~ sub.example.co.uk ~ example.com ~ mionkit.io ~ mionkit.io | 1 1 1 1 1',
  domain_allowed: 'a.com ~ b.org ~ a.com ~ a.com ~ a.com | 1 1 1 1 1',
  domain_samples: 'a.dev ~ bcd.dev ~ a.dev ~ a.dev ~ a.dev | 1 1 1 1 1',
  domain_parts: 'mion.io ~ wiki.io ~ mion.com ~ example.io ~ example.org | 2 2 2 2 2',
  domain_parts_samples: 'ana.net ~ bob.net ~ ana.net ~ ana.net ~ ana.net | 2 2 2 2 2',
  domain_parts_empty: 'example.com ~ example.com ~ example.com ~ example.com ~ example.com | 0 0 0 0 0',
  email: 'john@example.com ~ contact@test.org ~ jane.doe@mion.io ~ jane.doe@mion.io ~ jane.doe@mion.io | 1 1 1 1 1',
  email_rfc: 'joe.bloggs@example.com ~ contact@test.org ~ jane@mion.io ~ jane@mion.io ~ jane@mion.io | 1 1 1 1 1',
  email_samples: 'ana@b.co ~ bob@d.co ~ ana@b.co ~ ana@b.co ~ ana@b.co | 1 1 1 1 1',
  email_parts:
    '_hl94ncswle3g@mion.org ~ 5tyubz72p6aah.don_qyrd6kpt79oi3jux_.frp9-fjfnu7lib@domain.net ~ hab_11mwws61fnvt6zrvb-p@wiki.io ~ 7lcz.o8-j54-hook2wimiff1vzqh@domain.net ~ t40slj.brbyutksttynnjr538gq.xb@mion.org | 16 53 26 31 33',
  email_parts_length: 'c@domain.org ~ cbbb@domain.net ~ aa@domain.io ~ ca@domain.net ~ bc@wiki.org | 4 7 5 5 5',
  string_url:
    'https://example.com ~ ftp://files.example.org ~ http://mion.io/path ~ http://mion.io/path ~ http://mion.io/path | 1 1 1 1 1',
  string_url_http:
    'https://example.com ~ http://mion.io/a/b ~ https://example.com ~ https://example.com ~ https://example.com | 1 1 1 1 1',
  string_url_samples: 'https://a.io ~ https://b.io/X ~ https://a.io ~ https://a.io ~ https://a.io | 1 1 1 1 1',
  uri_template:
    'http://example.com/{id} ~ {/path*} ~ http://example.com/~{username}/ ~ http://example.com/~{username}/ ~ http://example.com/~{username}/ | 1 1 1 1 1',
  card: '2320973045217129 ~ 625068738001903390 ~ 349773554871352 ~ 6223656938928790 ~ 6484229040655244565 | 15 19 16 13 19',
  'card testCreditCards':
    '2223003122003222 ~ 6200000000000005 ~ 378282246310005 ~ 6011000990139424 ~ 6011111111111117 | 2 2 2 2 2',
  card_strip: '2320973045217129 ~ 625068738001903390 ~ 349773554871352 ~ 6223656938928790 ~ 6484229040655244565 | 15 19 16 13 19',
  'card_strip testCreditCards':
    '2223003122003222 ~ 6200000000000005 ~ 378282246310005 ~ 6011000990139424 ~ 6011111111111117 | 2 2 2 2 2',
  card_visa: '4973045217126 ~ 4506873800190333 ~ 4977355487138 ~ 4693892879238 ~ 4422904065524456334 | 15 18 15 15 21',
  'card_visa testCreditCards': '4222222222222 ~ 4222222222222 ~ 4111111111111111 ~ 4222222222222 ~ 4012888888881881 | 2 2 2 2 2',
  card_mastercard:
    '2320973045217129 ~ 2471506873800199 ~ 5197735548713547 ~ 2370693892879230 ~ 5442290406552440 | 15 15 17 15 17',
  'card_mastercard testCreditCards':
    '2223003122003222 ~ 2223003122003222 ~ 5555555555554444 ~ 2223003122003222 ~ 5105105105105100 | 2 2 2 2 2',
  card_amex: '379730452171239 ~ 375068738001902 ~ 349773554871352 ~ 376938928792339 ~ 344229040655243 | 16 16 16 16 16',
  'card_amex testCreditCards':
    '378734493671000 ~ 378734493671000 ~ 378282246310005 ~ 378734493671000 ~ 371449635398431 | 2 2 2 2 2',
  card_discover:
    '6222859730452172 ~ 6225265068738001902 ~ 6011977355487136 ~ 6223656938928790 ~ 6484229040655244565 | 13 16 15 13 19',
  'card_discover testCreditCards':
    '6011000990139424 ~ 6011000990139424 ~ 6011111111111117 ~ 6011000990139424 ~ 6011111111111117 | 2 2 2 2 2',
  card_jcb: '35409730452171239 ~ 355950687380019036 ~ 3528977355487139 ~ 3546693892879237 ~ 357642290406552443 | 16 17 15 15 17',
  'card_jcb testCreditCards':
    '3566002020360505 ~ 3566002020360505 ~ 3530111333300000 ~ 3566002020360505 ~ 3530111333300000 | 2 2 2 2 2',
  card_diners: '389730452171237 ~ 39506873800190339 ~ 30097735548711 ~ 38693892879238 ~ 309542290406552445 | 16 18 14 15 17',
  'card_diners testCreditCards': '38520000023237 ~ 38520000023237 ~ 30569309025904 ~ 38520000023237 ~ 30569309025904 | 2 2 2 2 2',
  card_unionpay:
    '62973045217123411 ~ 625068738001903390 ~ 6297735548713544 ~ 6269389287923320 ~ 624229040655244562 | 18 19 17 17 19',
  'card_unionpay testCreditCards':
    '6200000000000005 ~ 6200000000000005 ~ 6200000000000005 ~ 6200000000000005 ~ 6200000000000005 | 2 2 2 2 2',
  card_maestro: '67619730452171 ~ 6759506873800193 ~ 502097735547 ~ 676169389282 ~ 58934229040655247 | 13 15 11 11 16',
  'card_maestro testCreditCards':
    '6304000000000000 ~ 6304000000000000 ~ 6759649826438453 ~ 6304000000000000 ~ 6759649826438453 | 2 2 2 2 2',
  card_two: '4973045217126 ~ 375068738001902 ~ 4977355487138 ~ 4693892879238 ~ 4422904065524456334 | 15 16 15 15 21',
  'card_two testCreditCards': '4222222222222 ~ 378734493671000 ~ 4111111111111111 ~ 4222222222222 ~ 4012888888881881 | 2 2 2 2 2',
  url: 'https://example.com/ ~ https://example.com/ ~ https://example.com/ ~ https://example.com/ ~ https://example.com/ | 0 0 0 0 0',
  url_http:
    'https://example.com/ ~ http://mion.io/a/b ~ https://example.com/ ~ https://example.com/ ~ https://example.com/ | 1 1 1 1 1',
  url_file: 'file:///etc/hosts ~ file:///var/log/app.log ~ file:///etc/hosts ~ file:///etc/hosts ~ file:///etc/hosts | 1 1 1 1 1',
  url_samples: 'https://a.io/ ~ https://b.io/X ~ https://a.io/ ~ https://a.io/ ~ https://a.io/ | 1 1 1 1 1',
  number: '-59766.605454071425 ~ 53433.60621974291 ~ -28296.107584442943 ~ -14453.077278763521 ~ -8806.811214088462 | 1 1 1 1 1',
  number_float:
    '-59766.605454071425 ~ 53433.60621974291 ~ -28296.107584442943 ~ -14453.077278763521 ~ -8806.811214088462 | 1 1 1 1 1',
  number_integer: '-59767 ~ 53434 ~ -28296 ~ -14453 ~ -8807 | 1 1 1 1 1',
  number_min: '20124.185633120593 ~ 76718.6314028434 ~ 35857.861027305946 ~ 42778.68402170879 ~ 45601.53473791992 | 1 1 1 1 1',
  number_max:
    '-79884.81436687941 ~ -23290.3685971566 ~ -64151.138972694054 ~ -57230.31597829121 ~ -54407.46526208008 | 1 1 1 1 1',
  number_range:
    '1.7011639843694866 ~ 2.2671707028057426 ~ 1.8585180472582579 ~ 1.9277338909450918 ~ 1.9559655035845935 | 1 1 1 1 1',
  number_exclusive:
    '3.408147890586406 ~ 7.370194919640198 ~ 4.509626330807805 ~ 4.994137236615643 ~ 5.191758525092155 | 1 1 1 1 1',
  number_exclusive_float:
    '1.2071407046820968 ~ 1.7618272887496278 ~ 1.3613476863130927 ~ 1.42917921312619 ~ 1.4568461935129018 | 1 1 1 1 1',
  number_exclusive_integer: '3 ~ 8 ~ 4 ~ 5 ~ 5 | 1 1 1 1 1',
  number_integer_fraction: '3 ~ 5 ~ 3 ~ 4 ~ 4 | 1 1 1 1 1',
  number_crossed:
    '5.798836015630513 ~ 5.232829297194257 ~ 5.641481952741742 ~ 5.572266109054908 ~ 5.5440344964154065 | 1 1 1 1 1',
  number_crossed_narrow:
    '5.103570352341048 ~ 5.380913644374814 ~ 5.180673843156546 ~ 5.214589606563095 ~ 5.228423096756451 | 1 1 1 1 1',
  number_crossed_integer: '6 ~ 6 ~ 6 ~ 6 ~ 6 | 1 1 1 1 1',
  number_past_default:
    '241428.14093641937 ~ 352365.45774992555 ~ 272269.53726261854 ~ 285835.842625238 ~ 291369.23870258033 | 1 1 1 1 1',
  number_past_default_max: '-359768 ~ -246566 ~ -328297 ~ -314453 ~ -308807 | 1 1 1 1 1',
  number_huge:
    '1.2071407046820968e+22 ~ 1.7618272887496277e+22 ~ 1.3613476863130928e+22 ~ 1.42917921312619e+22 ~ 1.4568461935129018e+22 | 1 1 1 1 1',
  number_largest:
    '1.7202362247979833e+308 ~ 1.7744252960616096e+308 ~ 1.7353011882511706e+308 ~ 1.7419278627480394e+308 ~ 1.7446307367941914e+308 | 1 1 1 1 1',
  number_tiny:
    '1.4023279687389732e-9 ~ 2.534341405611485e-9 ~ 1.7170360945165156e-9 ~ 1.8554677818901836e-9 ~ 1.911931007169187e-9 | 1 1 1 1 1',
  number_multiple: '20 ~ 75 ~ 35 ~ 40 ~ 45 | 1 1 1 1 1',
  number_multiple_open: '-59773 ~ 53431 ~ -28301 ~ -14455 ~ -8813 | 1 1 1 1 1',
  number_multiple_integer: '10 ~ 20 ~ 10 ~ 10 ~ 10 | 1 1 1 1 1',
  number_multiple_snapped: '10 ~ 10 ~ 10 ~ 10 ~ 10 | 1 1 1 1 1',
  number_multiple_exclusive: '20 ~ 20 ~ 20 ~ 20 ~ 20 | 1 1 1 1 1',
  number_multiple_fraction: '20.11 ~ 76.71 ~ 35.85 ~ 42.77 ~ 45.59 | 1 1 1 1 1',
  number_multiple_fraction_snapped: '0.3 ~ 0.4 ~ 0.3 ~ 0.3 ~ 0.3 | 1 1 1 1 1',
  number_multiple_tolerance: '-79880.9923 ~ -23275.7924 ~ -64144.3272 ~ -57222.1891 ~ -54398.802 | 1 1 1 1 1',
  number_schema_names: '5 ~ 8 ~ 6 ~ 6 ~ 6 | 1 1 1 1 1',
  currency: '10.058199218474329 ~ 38.35853514028713 ~ 17.925902362912893 ~ 21.386694547254592 ~ 22.798275179229677 | 1 1 1 1 1',
  int32: '-1283490914 ~ 1147489431 ~ -607660360 ~ -310380575 ~ -189126722 | 1 1 1 1 1',
  bigint: '-59767 ~ 53434 ~ -28296 ~ -14453 ~ -8807 | 1 1 1 1 1',
  bigint_range: '16 ~ 47 ~ 25 ~ 28 ~ 30 | 1 1 1 1 1',
  bigint_exclusive: '16 ~ 47 ~ 25 ~ 29 ~ 30 | 1 1 1 1 1',
  bigint_min_far: '240232 ~ 353433 ~ 271703 ~ 285546 ~ 291192 | 1 1 1 1 1',
  bigint_max_far: '-359767 ~ -246566 ~ -328296 ~ -314453 ~ -308807 | 1 1 1 1 1',
  bigint_safe_edge: '9007199254740199 ~ 9007199254740761 ~ 9007199254740355 ~ 9007199254740424 ~ 9007199254740452 | 1 1 1 1 1',
  bigint_past_safe: '9007199254740199 ~ 9007199254740761 ~ 9007199254740356 ~ 9007199254740424 ~ 9007199254740452 | 1 1 1 1 1',
  bigint_huge:
    '9100000000000040232 ~ 9100000000000153433 ~ 9100000000000071703 ~ 9100000000000085546 ~ 9100000000000091192 | 1 1 1 1 1',
  bigint_int64:
    '-5512551500343148544 ~ 4928429578650648576 ~ -2609881373275586560 ~ -1333074418938675200 ~ -812293085789683712 | 1 1 1 1 1',
  bigint_multiple: '-59766 ~ 53431 ~ -28294 ~ -14448 ~ -8806 | 1 1 1 1 1',
  bigint_multiple_snapped: '10 ~ 10 ~ 10 ~ 10 ~ 10 | 1 1 1 1 1',
  bigint_multiple_huge:
    '9100000000000000010 ~ 9100000000000000010 ~ 9100000000000000010 ~ 9100000000000000010 ~ 9100000000000000010 | 1 1 1 1 1',
  bigint_schema_names: '4 ~ 7 ~ 5 ~ 5 ~ 5 | 1 1 1 1 1',
};

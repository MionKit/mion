// What each mock generator drew before its code moved into pure functions, recorded on the old code.

import type {StringParams} from '../../src/formats/string/stringFormats.ts';
import {mockFromGenerator, registerMockGenerator} from '../../src/mocking/generators/index.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';

declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    pinAccents: true;
    pinEmoji: true;
    pinDigits: true;
    pinEmpty: true;
  }
}

registerMockGenerator('pinAccents', ({random}) => random.string(random.int(0, 9), 'éñß ab'));
registerMockGenerator('pinEmoji', ({random}) => ['💩a', 'x💩💩', '', 'Ünal'][random.int(0, 3)]!);
registerMockGenerator('pinDigits', ({random}) => String(random.int(0, 999)));
registerMockGenerator('pinEmpty', () => '');

const BUILTINS = [
  'city',
  'companyName',
  'country',
  'email',
  'firstName',
  'fullName',
  'jobTitle',
  'lastName',
  'loremIpsum',
  'phoneCountryCode',
  'phoneNumber',
  'phoneNumberLocal',
  'postcode',
  'state',
  'streetAddress',
];

/** The rules every generator is pinned under. */
const COMMON: Record<string, StringParams> = {
  plain: {},
  short: {maxLength: 3},
  long: {minLength: 40, maxLength: 60},
  exact: {length: 11},
  allowed: {allowedChars: {val: 'aeioustr '}, maxLength: 20},
  disallowed: {disallowedChars: {val: 'aeiou01 ', ignoreCase: true, mockSamples: 'x'}},
};

/** The rules only these generators are pinned under. */
const SOME = ['lastName', 'phoneNumber', 'loremIpsum', 'pinAccents', 'pinEmoji', 'pinDigits', 'pinEmpty'];
const MORE: Record<string, StringParams> = {
  allowed_any_case: {allowedChars: {val: 'STRABC', ignoreCase: true}},
  allowed_none: {allowedChars: {val: ''}, maxLength: 4},
  letters_only: {pattern: {source: '^\\p{L}+$', flags: 'u'}, minLength: 5},
  not_these: {disallowedValues: {val: ['smith', 'JONES', '5'], ignoreCase: true}, maxLength: 5},
  never: {pattern: {source: '^never$'}},
  never_then_unknown: {pattern: {source: '^never$'}, strange: 1} as StringParams,
  unknown: {maxLength: 4, strange: 1} as StringParams,
  unknown_then_never: {strange: 1, pattern: {source: '^never$'}} as StringParams,
  no_pattern: {pattern: undefined} as unknown as StringParams,
  json: {contentMediaType: 'application/json', maxLength: 3},
};

export interface GeneratorPinCase {
  key: string;
  name: string;
  params: StringParams;
}

export const GENERATOR_PIN_CASES: GeneratorPinCase[] = [];
for (const name of [...BUILTINS, 'pinAccents', 'pinEmoji', 'pinDigits', 'pinEmpty']) {
  for (const [rule, params] of Object.entries(COMMON)) GENERATOR_PIN_CASES.push({key: `${name} ${rule}`, name, params});
}
for (const name of SOME) {
  for (const [rule, params] of Object.entries(MORE)) GENERATOR_PIN_CASES.push({key: `${name} ${rule}`, name, params});
}
GENERATOR_PIN_CASES.push({key: 'pinNowhere unknown', name: 'pinNowhere', params: {strange: 1} as StringParams});

/** Seeds 1 and 2: the value or the error, then the random source's next number. */
export function generatorPin({name, params}: GeneratorPinCase): string {
  const parts: string[] = [];
  for (const seed of [1, 2]) {
    const random = new MockRandom(seed);
    let out: string;
    try {
      out = mockFromGenerator(name, params, random);
    } catch (error) {
      out = error instanceof Error ? `${error.name}: ${error.message}` : 'not an error';
    }
    parts.push(`${out} | ${random.int(0, 99999)}`);
  }
  return parts.join(' ~ ');
}

export const GENERATOR_PINS: Record<string, string> = {
  'city plain': 'Buenos Aires | 29764 ~ Marseille | 62215',
  'city short': 'Bue | 29764 ~ Mar | 62215',
  'city long': 'Buenos Aires Montevideo Nice Bilbao Genoa | 38062 ~ Marseille Atlanta San Diego Amsterdam Tokyo | 9646',
  'city exact': 'Guadalajara | 29764 ~ Mexico City | 62215',
  'city allowed': 'sueros aires | 78991 ~ tarseitse | 64285',
  'city disallowed': 'Bjynvskcnrqs | 29573 ~ Mrrspbllr | 86355',
  'companyName plain': 'Armstrong Enterprises | 34374 ~ Jackson, Bailey and Robinson | 39500',
  'companyName short': 'Arm | 34374 ~ Jac | 39500',
  'companyName long':
    'Armstrong Enterprises Kaur - Brown Ford and Castro | 98959 ~ Jackson, Bailey and Robinson Agarwal - White | 9646',
  'companyName exact': 'Gonzalez Co | 34374 ~ Khan and Li | 64285',
  'companyName allowed': 'artstrost itsustries | 12626 ~ tarssose rest atr tu | 63432',
  'companyName disallowed': 'krmstrcngnqntjrprdsts | 17448 ~ Jlckswn,bBbglyydlndkRzblnsrn | 45829',
  'country plain': 'Czech Republic | 29764 ~ Philippines | 62215',
  'country short': 'Cze | 29764 ~ Phi | 62215',
  'country long': 'Czech Republic South Africa India Canada | 74961 ~ Philippines Austria South Korea Netherlands | 1778',
  'country exact': 'Netherlands | 29764 ~ Philippines | 62215',
  'country allowed': 'srert resuttis | 12626 ~ ttisitrires | 39500',
  'country disallowed': 'CzjchyRvpkblcc | 47829 ~ Phrlpppbnrs | 86355',
  'email plain': 'electric_penelope@aol.com | 58972 ~ gentle_aiden@outlook.com | 39500',
  'email short': 'ele | 58972 ~ gen | 39500',
  'email long': 'electric_penelope@aol.com crisp_evan@gmail.com | 98959 ~ gentle_aiden@outlook.com active_theo@yahoo.com | 97093',
  'email exact': 'electric_pe | 58972 ~ gentle_aide | 39500',
  'email allowed': 'etestrisssiaiaotosor | 27699 ~ tertseaaiserattrotot | 8219',
  'email disallowed': 'qljctrdc_ptnflhpk@mfl.czm | 27699 ~ glntlw_bbdgn@ydtllkk.czm | 41646',
  'firstName plain': 'Catherine | 29764 ~ Dominic | 62215',
  'firstName short': 'Ava | 29764 ~ Kai | 62215',
  'firstName long': 'Catherine Penelope Kofi Arjun Evan Brian | 98959 ~ Dominic Aiden Matthew Abigail Theo Elena | 97093',
  'firstName exact': 'Christopher | 29764 ~ Christopher | 62215',
  'firstName allowed': 'satrerire | 34374 ~ totisit | 86355',
  'firstName disallowed': 'Cjthyrvnk | 5510 ~ Drmpnbc | 64285',
  'fullName plain': 'Catherine Sullivan | 34374 ~ Dominic Bailey | 64285',
  'fullName short': 'Cat | 34374 ~ Dom | 64285',
  'fullName long': 'Catherine Sullivan Kofi Brown Evan Castro | 98959 ~ Dominic Bailey Matthew Agarwal Theo Hayes | 97093',
  'fullName exact': 'Cristina Wu | 34374 ~ Evelyn Bell | 64285',
  'fullName allowed': 'tatserite sutsisar | 17448 ~ toririt raises | 19822',
  'fullName disallowed': 'CkthcrnnqjSdlltvfn | 27039 ~ DrmxntclBwblby | 19822',
  'jobTitle plain': 'Chief Technology Officer | 29764 ~ Operations Manager | 62215',
  'jobTitle short': 'Chi | 29764 ~ Ope | 62215',
  'jobTitle long':
    'Chief Technology Officer Systems Administrator | 34374 ~ Operations Manager Account Manager Solutions Architect | 39500',
  'jobTitle exact': 'Electrician | 29764 ~ QA Engineer | 62215',
  'jobTitle allowed': 'esrireerits tataser | 12626 ~ tartetist rarater | 82284',
  'jobTitle disallowed': 'ChjyfvTkchnclngyqjffdctr | 17448 ~ rpprbtrxnstMlnwgbr | 1778',
  'lastName plain': 'Armstrong | 29764 ~ Jackson | 62215',
  'lastName short': 'Cox | 29764 ~ Kim | 62215',
  'lastName long': 'Armstrong Sullivan Kaur Brown Ford Castro | 98959 ~ Jackson Bailey Robinson Agarwal White Hayes | 97093',
  'lastName exact': 'Armstrong S | 34374 ~ Jackson Bai | 64285',
  'lastName allowed': 'arsstrorr | 34374 ~ tatssot | 86355',
  'lastName disallowed': 'jrmstryng | 78991 ~ Jrckspn | 2622',
  'loremIpsum plain':
    'Condimentum tincidunt eu donec eget. | 46652 ~ Maecenas cursus porttitor accumsan quis justo morbi sit massa fermentum. | 76466',
  'loremIpsum short': 'At. | 91936 ~ Id. | 53109',
  'loremIpsum long':
    'Condimentum tincidunt eu donec habitant. | 46652 ~ Maecenas cursus porttitor accumsan quis justo morbi mi id a. | 76466',
  'loremIpsum exact': 'At a a a a. | 46652 ~ Id a a a a. | 38330',
  'loremIpsum allowed': 'tosrisettut a a a at | 9315 ~ a a a a a a a a a at | 24617',
  'loremIpsum disallowed':
    'Cmndfmznthmrtnncwdcntjxvgdsnpcyvgft. | 30962 ~ Mvhcnnqszcyrsdsmplrttytzrdgccdmsknnqxjsgjcstcqmxrbqtsdttmfssrhfhrmpntvm. | 77865',
  'phoneCountryCode plain': '+420 | 19954 ~ +27 | 50089',
  'phoneCountryCode short': '+86 | 19954 ~ +82 | 50089',
  'phoneCountryCode long': '+4205738091254336535825484514633824897156 | 17547 ~ +275221251966465497135319232335238042020 | 59378',
  'phoneCountryCode exact': '+4205738091 | 47829 ~ +2752212519 | 82284',
  'phoneCountryCode allowed': 'eiut | 34374 ~ rrr | 2622',
  'phoneCountryCode disallowed': '+42g | 29764 ~ +27 | 50089',
  'phoneNumber plain': '+420397304521 | 74961 ~ +27650687380 | 1778',
  'phoneNumber short': '+42 | 74961 ~ +27 | 1778',
  'phoneNumber long':
    '+4203973045216544192658328265971316572918737 | 4788 ~ +2765068738054133946408297293272559919912135822 | 4895',
  'phoneNumber exact': '+4539730452 | 12626 ~ +6565068738 | 2476',
  'phoneNumber allowed': 'seiooeuisrtai | 86291 ~ aeuaoiuosoat | 28200',
  'phoneNumber disallowed': '+42t3973f452h | 38062 ~ +2765b68738g | 93617',
  'phoneNumberLocal plain': '229730452 | 12626 ~ 565068738 | 2476',
  'phoneNumberLocal short': '229 | 12626 ~ 565 | 2476',
  'phoneNumberLocal long':
    '229730452223419265887265971370629187370281251333 | 95190 ~ 5650687382903394643458932729914399125822006957 | 11544',
  'phoneNumberLocal exact': '22973045217 | 17448 ~ 56506873800 | 19822',
  'phoneNumberLocal allowed': 'eseiooeui | 64480 ~ aaeuaoiuo | 63432',
  'phoneNumberLocal disallowed': '22973d452 | 74961 ~ 565b68738 | 1778',
  'postcode plain': '12973 | 5510 ~ 56506-3800 | 19822',
  'postcode short': '129 | 5510 ~ 565 | 19822',
  'postcode long':
    '1297352171419260287297137062973708812513906 | 73857 ~ 56506-3800 03394 08245-3272 99143-1213 22006-7171 | 64910',
  'postcode exact': '12973521714 | 51576 ~ 56506-3800a | 63432',
  'postcode allowed': 'aorie | 74961 ~ euaoiuosoa | 84058',
  'postcode disallowed': 'c2973 | 47829 ~ 565g6-38yd | 38330',
  'state plain': 'North Carolina | 29764 ~ Mississippi | 62215',
  'state short': 'Nor | 29764 ~ Mis | 62215',
  'state long': 'North Carolina West Virginia Ohio Arizona | 74961 ~ Mississippi Arkansas Rhode Island North Dakota | 1778',
  'state exact': 'Connecticut | 29764 ~ Mississippi | 62215',
  'state allowed': 'sortr rarotisa | 47829 ~ tississitsi | 64285',
  'state disallowed': 'NjrthyCvrklcnn | 58972 ~ Mrsspssbppr | 86355',
  'streetAddress plain': '2795 Oliveira Row | 58972 ~ 5508 Alexis Passage | 39500',
  'streetAddress short': '279 | 58972 ~ 550 | 39500',
  'streetAddress long':
    '2795 Oliveira Row 2136 Joao Close 6803 Barbara Passage | 21936 ~ 5508 Alexis Passage 1222 Wang Court 6708 Lima Grove | 85955',
  'streetAddress exact': '2795 Wu Row | 58972 ~ 5508 Li Way | 39500',
  'streetAddress allowed': 'ries osiseira rot | 46652 ~ otaa aseris sassate | 33455',
  'streetAddress disallowed': '2795qjldvtfrhkRmw | 17425 ~ 55l8wblbxgsyPdsslgk | 97093',
  'pinAccents plain': 'bñ | 29764 ~ a   é b | 72436',
  'pinAccents short': 'bñ | 29764 ~ a a | 72436',
  'pinAccents long': 'bñ ba éß  éa ñ ßñb    éñbaña b éññaaéa bé | 82289 ~ a   é b ßaééñbé ßbß ßébñß  bßñañ  b éßßbbéñéß | 52285',
  'pinAccents exact': 'bñ ba éß  é | 17448 ~ a   é b ßaé | 38330',
  'pinAccents allowed': 'sr | 78991 ~ a   r t | 82284',
  'pinAccents disallowed': 'bñ | 29764 ~ tlwbébb | 19822',
  'pinEmoji plain': '💩a | 97360 ~ Ünal | 81315',
  'pinEmoji short': '💩a | 97360 ~ Üna | 81315',
  'pinEmoji long':
    '💩a Ünal 💩a x💩💩 Ünal Ünal x💩💩 💩a x💩💩h 💩ae | 27039 ~ Ünal Ünalqawk Ünal 💩a 💩a 💩a Ünal 💩a x💩💩 x💩💩 | 97093',
  'pinEmoji exact': '💩a Ünal 💩aa | 91936 ~ Ünal Ünalqa | 64285',
  'pinEmoji allowed': 'ua | 19954 ~ rtat | 53109',
  'pinEmoji disallowed': '💩z | 19954 ~ Ünwl | 50089',
  'pinDigits plain': '201 | 97360 ~ 767 | 81315',
  'pinDigits short': '201 | 97360 ~ 767 | 81315',
  'pinDigits long': '20197319929791978934355478589295126749174 | 27039 ~ 767813500622531266428637243958222417198936 | 9646',
  'pinDigits exact': '20197319929 | 91936 ~ 76781350062 | 53109',
  'pinDigits allowed': 'uei | 91936 ~ trr | 53109',
  'pinDigits disallowed': '2zg | 29764 ~ 767 | 81315',
  'pinEmpty plain': ' | 20116 ~  | 76717',
  'pinEmpty short': ' | 20116 ~  | 76717',
  'pinEmpty long': 'fzfhxuibmphdtehjmezhqnvchwufroytdietuarh | 92320 ~ tvnqnaqwskvaafycjizkqlcvhknwxjftgnpzydlk | 91273',
  'pinEmpty exact': 'fzfhxuibmph | 12626 ~ tvnqnaqwskv | 2476',
  'pinEmpty allowed': 'e | 97360 ~ t | 81315',
  'pinEmpty disallowed': ' | 20116 ~  | 76717',
  'lastName allowed_any_case': 'Artstrabt | 5510 ~ Bacrsab | 86355',
  'lastName allowed_none': 'Cruz | 29764 ~ Khan | 62215',
  'lastName letters_only': 'Armstrong | 29764 ~ Jackson | 62215',
  'lastName not_these': 'Costa | 29764 ~ Meyer | 62215',
  'lastName never':
    "MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 91919 ~ MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 43331",
  'lastName never_then_unknown':
    "MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 91919 ~ MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 43331",
  'lastName unknown':
    "Error: Mock generator `lastName`: no run-time test for the string param 'strange'. | 29764 ~ Error: Mock generator `lastName`: no run-time test for the string param 'strange'. | 62215",
  'lastName unknown_then_never':
    "Error: Mock generator `lastName`: no run-time test for the string param 'strange'. | 29764 ~ Error: Mock generator `lastName`: no run-time test for the string param 'strange'. | 62215",
  'lastName no_pattern':
    "Error: Mock generator `lastName`: no run-time test for the string param 'pattern'. | 29764 ~ Error: Mock generator `lastName`: no run-time test for the string param 'pattern'. | 62215",
  'lastName json':
    "MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 91919 ~ MockSamplingError: Mock generator `lastName`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 43331",
  'phoneNumber allowed_any_case': 'sbbccbtbrrtab | 86291 ~ abtacctcrcat | 28200',
  'phoneNumber allowed_none': '+420 | 74961 ~ +276 | 1778',
  'phoneNumber letters_only': 'tehjmezhqnvch | 86291 ~ afycjizkqlcv | 28200',
  'phoneNumber not_these': '+4203 | 74961 ~ +2765 | 1778',
  'phoneNumber never':
    "MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 60972 ~ MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 46795",
  'phoneNumber never_then_unknown':
    "MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 60972 ~ MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 46795",
  'phoneNumber unknown':
    "Error: Mock generator `phoneNumber`: no run-time test for the string param 'strange'. | 74961 ~ Error: Mock generator `phoneNumber`: no run-time test for the string param 'strange'. | 1778",
  'phoneNumber unknown_then_never':
    "Error: Mock generator `phoneNumber`: no run-time test for the string param 'strange'. | 74961 ~ Error: Mock generator `phoneNumber`: no run-time test for the string param 'strange'. | 1778",
  'phoneNumber no_pattern':
    "Error: Mock generator `phoneNumber`: no run-time test for the string param 'pattern'. | 74961 ~ Error: Mock generator `phoneNumber`: no run-time test for the string param 'pattern'. | 1778",
  'phoneNumber json':
    "MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 60972 ~ MockSamplingError: Mock generator `phoneNumber`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 46795",
  'loremIpsum allowed_any_case':
    'Cascabactatttatcarabtaaasbabactacatb | 73747 ~ Baacarastcarsasctarttatarbaccatsarttaasabastassarbarsatbrassasbarrastatb | 26017',
  'loremIpsum allowed_none': 'A a. | 5510 ~ A a. | 86355',
  'loremIpsum letters_only':
    'Condimentummtincidunteeuzdonechegetq | 51576 ~ Maecenastcursusgporttitornaccumsanpquiszjustoymorbidsitlmassakfermentumx | 97881',
  'loremIpsum not_these': 'At a. | 5510 ~ Id a. | 86355',
  'loremIpsum never':
    "MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 7108 ~ MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 68552",
  'loremIpsum never_then_unknown':
    "MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 7108 ~ MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 68552",
  'loremIpsum unknown':
    "Error: Mock generator `loremIpsum`: no run-time test for the string param 'strange'. | 5510 ~ Error: Mock generator `loremIpsum`: no run-time test for the string param 'strange'. | 86355",
  'loremIpsum unknown_then_never':
    "Error: Mock generator `loremIpsum`: no run-time test for the string param 'strange'. | 46652 ~ Error: Mock generator `loremIpsum`: no run-time test for the string param 'strange'. | 76466",
  'loremIpsum no_pattern':
    "Error: Mock generator `loremIpsum`: no run-time test for the string param 'pattern'. | 46652 ~ Error: Mock generator `loremIpsum`: no run-time test for the string param 'pattern'. | 76466",
  'loremIpsum json':
    "MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 80966 ~ MockSamplingError: Mock generator `loremIpsum`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 79177",
  'pinAccents allowed_any_case': 'bt | 91936 ~ ascssab | 19822',
  'pinAccents allowed_none': 'bñ | 29764 ~ a  a | 72436',
  'pinAccents letters_only': 'bñhdt | 17448 ~ askvéab | 1778',
  'pinAccents not_these': 'bñ | 29764 ~ a   é | 72436',
  'pinAccents never':
    "MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 1134 ~ MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 49992",
  'pinAccents never_then_unknown':
    "MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 1134 ~ MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 49992",
  'pinAccents unknown':
    "Error: Mock generator `pinAccents`: no run-time test for the string param 'strange'. | 29764 ~ Error: Mock generator `pinAccents`: no run-time test for the string param 'strange'. | 72436",
  'pinAccents unknown_then_never':
    "Error: Mock generator `pinAccents`: no run-time test for the string param 'strange'. | 29764 ~ Error: Mock generator `pinAccents`: no run-time test for the string param 'strange'. | 72436",
  'pinAccents no_pattern':
    "Error: Mock generator `pinAccents`: no run-time test for the string param 'pattern'. | 29764 ~ Error: Mock generator `pinAccents`: no run-time test for the string param 'pattern'. | 72436",
  'pinAccents json':
    "MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 1134 ~ MockSamplingError: Mock generator `pinAccents`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 49992",
  'pinEmoji allowed_any_case': 'ta | 19954 ~ Crab | 53109',
  'pinEmoji allowed_none': '💩a | 97360 ~ Ünal | 81315',
  'pinEmoji letters_only': 'baxui | 47829 ~ Ünalq | 53109',
  'pinEmoji not_these': '💩a | 97360 ~ Ünal | 81315',
  'pinEmoji never':
    "MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 2731 ~ MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 77865",
  'pinEmoji never_then_unknown':
    "MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 2731 ~ MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 77865",
  'pinEmoji unknown':
    "Error: Mock generator `pinEmoji`: no run-time test for the string param 'strange'. | 97360 ~ Error: Mock generator `pinEmoji`: no run-time test for the string param 'strange'. | 81315",
  'pinEmoji unknown_then_never':
    "Error: Mock generator `pinEmoji`: no run-time test for the string param 'strange'. | 97360 ~ Error: Mock generator `pinEmoji`: no run-time test for the string param 'strange'. | 81315",
  'pinEmoji no_pattern':
    "Error: Mock generator `pinEmoji`: no run-time test for the string param 'pattern'. | 97360 ~ Error: Mock generator `pinEmoji`: no run-time test for the string param 'pattern'. | 81315",
  'pinEmoji json':
    "MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 2731 ~ MockSamplingError: Mock generator `pinEmoji`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 77865",
  'pinDigits allowed_any_case': 'tbb | 91936 ~ srr | 53109',
  'pinDigits allowed_none': '201 | 97360 ~ 767 | 81315',
  'pinDigits letters_only': 'ibmxu | 58972 ~ qwsna | 39500',
  'pinDigits not_these': '201 | 97360 ~ 767 | 81315',
  'pinDigits never':
    "MockSamplingError: Mock generator `pinDigits`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 2731 ~ MockSamplingError: Mock generator `pinDigits`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 77865",
  'pinDigits never_then_unknown':
    "MockSamplingError: Mock generator `pinDigits`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 2731 ~ MockSamplingError: Mock generator `pinDigits`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 77865",
  'pinDigits unknown':
    "Error: Mock generator `pinDigits`: no run-time test for the string param 'strange'. | 97360 ~ Error: Mock generator `pinDigits`: no run-time test for the string param 'strange'. | 81315",
  'pinDigits unknown_then_never':
    "Error: Mock generator `pinDigits`: no run-time test for the string param 'strange'. | 97360 ~ Error: Mock generator `pinDigits`: no run-time test for the string param 'strange'. | 81315",
  'pinDigits no_pattern':
    "Error: Mock generator `pinDigits`: no run-time test for the string param 'pattern'. | 97360 ~ Error: Mock generator `pinDigits`: no run-time test for the string param 'pattern'. | 81315",
  'pinDigits json': '201 | 97360 ~ 767 | 81315',
  'pinEmpty allowed_any_case': 'b | 97360 ~ s | 81315',
  'pinEmpty allowed_none': 'f | 97360 ~ t | 81315',
  'pinEmpty letters_only': 'fzfhx | 78991 ~ tvnqn | 2622',
  'pinEmpty not_these': ' | 20116 ~  | 76717',
  'pinEmpty never':
    "MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 20116 ~ MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 76717",
  'pinEmpty never_then_unknown':
    "MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 20116 ~ MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 76717",
  'pinEmpty unknown':
    "Error: Mock generator `pinEmpty`: no run-time test for the string param 'strange'. | 20116 ~ Error: Mock generator `pinEmpty`: no run-time test for the string param 'strange'. | 76717",
  'pinEmpty unknown_then_never':
    "Error: Mock generator `pinEmpty`: no run-time test for the string param 'strange'. | 20116 ~ Error: Mock generator `pinEmpty`: no run-time test for the string param 'strange'. | 76717",
  'pinEmpty no_pattern':
    "Error: Mock generator `pinEmpty`: no run-time test for the string param 'pattern'. | 20116 ~ Error: Mock generator `pinEmpty`: no run-time test for the string param 'pattern'. | 76717",
  'pinEmpty json':
    "MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 20116 ~ MockSamplingError: Mock generator `pinEmpty`: 64 values failed the format's pattern, allowedChars or disallowedChars; relax them or drop the generator. | 76717",
  'pinNowhere unknown':
    "Error: Mock generator `pinNowhere` is not registered; call registerMockGenerator('pinNowhere', fn) before creating the mock. | 20116 ~ Error: Mock generator `pinNowhere` is not registered; call registerMockGenerator('pinNowhere', fn) before creating the mock. | 76717",
};

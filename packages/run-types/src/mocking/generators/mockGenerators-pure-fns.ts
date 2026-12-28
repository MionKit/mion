// The generators, their word lists and their fit, once: for generated mock functions, for the walker, and by name for a
// hook's `node.generate`. Not in `sideEffects`: an app that never mocks holds none of it, and `index.ts` imports it by name.

import {registerPureFnFactory} from '../../runtypes/pureFn.ts';
import {
  cityShapesId,
  companyNameShapesId,
  countryShapesId,
  drawGeneratedId,
  emailShapesId,
  firstNameShapesId,
  fitGeneratedId,
  fullNameShapesId,
  generatorCountriesId,
  generatorFirstNamesId,
  generatorLastNamesId,
  jobTitleShapesId,
  lastNameShapesId,
  loremIpsumShapesId,
  mockGeneratedId,
  phoneCountryCodeShapesId,
  phoneNumberLocalShapesId,
  phoneNumberShapesId,
  postcodeShapesId,
  stateShapesId,
  streetAddressShapesId,
  stringAcceptsId,
} from '../../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../../runtypes/rtUtils.ts';
import {mockInt, mockSamplingError} from '../mockDraw-pure-fns.ts';
import type {NumberDraw, SamplingError} from '../mockDraw-pure-fns.ts';
import type {MockRandom} from '../mockRandom.ts';

/** One slot of a value: a fixed text, a word of a list, or a run of digits. Only the last two draw it. **/
export interface GeneratorPart {
  text?: string;
  list?: readonly string[];
  digits?: number;
  /** A digit run keeps its first digit off 0 unless this is set. **/
  leadingZero?: boolean;
  /** Set, the part is a whole number of `digits` to `maxDigits` digits. **/
  maxDigits?: number;
  /** Worked out on first use: the lengths it can have, and the words of each. **/
  lengths?: number[];
  words?: Map<number, string[]>;
}

export interface GeneratorShape {
  parts: GeneratorPart[];
  /** Worked out on first use: `reach[i]` is every length the parts from `i` on can add up to. **/
  reach?: number[][];
}

export interface GeneratorShapes {
  shapes: GeneratorShape[];
  /** Shapes in order of size, the size of a plain draw between these two. **/
  natural?: [number, number];
}

interface CharRule {
  val: string;
  ignoreCase?: boolean | undefined;
}

interface ValuesRule {
  val: readonly string[];
  ignoreCase?: boolean | undefined;
}

/** The string params a value is tested against. Not `StringParams`: typed output would copy it with a private symbol. **/
export interface StringRules {
  length?: number | undefined;
  minLength?: number | undefined;
  maxLength?: number | undefined;
  pattern?: {source: string; flags?: string | undefined} | undefined;
  allowedChars?: CharRule | undefined;
  disallowedChars?: CharRule | undefined;
  allowedValues?: ValuesRule | undefined;
  disallowedValues?: ValuesRule | undefined;
  isRegex?: boolean | undefined;
  contentMediaType?: string | undefined;
  contentEncoding?: string | undefined;
}

export type Words = () => readonly string[];
/** Name, calling code without the `+`, digits after it. **/
export type Countries = () => readonly (readonly [string, string, number])[];
export type ShapesOf = () => GeneratorShapes;
export type ShapesDraw = (set: GeneratorShapes, random: MockRandom, lo?: number, hi?: number) => string;
export type StringAccepts = (value: string, rules: StringRules) => boolean;
/** `bounded` is false for the extra values a too short one is padded with; `test` stands in for the rules when they hold a param nothing here tests. **/
export type FitGenerated = (
  name: string,
  draw: (bounded: boolean) => string,
  rules: StringRules,
  random: MockRandom,
  test?: (value: string) => boolean
) => string;
export type MockGenerated = (
  name: string,
  set: GeneratorShapes,
  rules: StringRules,
  random: MockRandom,
  test?: (value: string) => boolean
) => string;

/** Picks a shape, then each part's length among those that let the rest still reach [lo, hi], so any fitting value is found.
 *  Lengths are weighted by how many values they hold, so a draw with no bound is uniform over the whole list. **/
export const drawGenerated = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  // The lists are ASCII, so `.length` counts code points.
  const lengthsOf = (part: GeneratorPart): number[] => {
    if (part.lengths) return part.lengths;
    const lengths: number[] = [];
    if (part.list) {
      const words = new Map<number, string[]>();
      for (const word of part.list) {
        const same = words.get(word.length);
        if (same) same.push(word);
        else words.set(word.length, [word]);
      }
      part.words = words;
      for (const length of words.keys()) lengths.push(length);
      lengths.sort((left, right) => left - right);
    } else if (part.digits !== undefined) {
      for (let digits = part.digits; digits <= (part.maxDigits ?? part.digits); digits++) lengths.push(digits);
    } else lengths.push((part.text ?? '').length);
    part.lengths = lengths;
    return lengths;
  };
  const countOf = (part: GeneratorPart, length: number): number => {
    if (part.list) return part.words?.get(length)?.length ?? 0;
    if (part.digits === undefined) return 1;
    return (part.leadingZero ? 10 : 9) * 10 ** (length - 1);
  };
  const drawPart = (part: GeneratorPart, random: MockRandom, length: number): string => {
    if (part.list) {
      const words = part.words!.get(length)!;
      return words[int(random, 0, words.length - 1)]!;
    }
    if (part.digits === undefined) return part.text ?? '';
    if (part.maxDigits !== undefined) return String(int(random, 10 ** (length - 1), 10 ** length - 1));
    let out = String(int(random, part.leadingZero ? 0 : 1, 9));
    while (out.length < length) out += String(int(random, 0, 9));
    return out;
  };
  const reachOf = (shape: GeneratorShape): number[][] => {
    if (shape.reach) return shape.reach;
    const reach: number[][] = [[0]];
    for (let i = shape.parts.length - 1; i >= 0; i--) {
      const sums = new Set<number>();
      for (const length of lengthsOf(shape.parts[i]!)) for (const rest of reach[0]!) sums.add(length + rest);
      reach.unshift([...sums]);
    }
    shape.reach = reach;
    return reach;
  };
  const anyIn = (lengths: number[], lo: number, hi: number): boolean => lengths.some((length) => length >= lo && length <= hi);
  const fits = (shape: GeneratorShape, lo: number, hi: number): boolean => anyIn(reachOf(shape)[0]!, lo, hi);
  const drawShape = (shape: GeneratorShape, random: MockRandom, lo: number, hi: number): string => {
    const reach = reachOf(shape);
    let out = '';
    shape.parts.forEach((part, i) => {
      const options: number[] = [];
      let total = 0;
      for (const length of lengthsOf(part)) {
        if (!anyIn(reach[i + 1]!, lo - out.length - length, hi - out.length - length)) continue;
        options.push(length);
        total += countOf(part, length);
      }
      let roll = int(random, 0, total - 1);
      let chosen = options[options.length - 1]!;
      for (const length of options) {
        roll -= countOf(part, length);
        if (roll < 0) {
          chosen = length;
          break;
        }
      }
      out += drawPart(part, random, chosen);
    });
    return out;
  };
  return function _draw_generated(set: GeneratorShapes, random: MockRandom, lo: number = 0, hi: number = Infinity): string {
    const {shapes, natural} = set;
    if (!natural) {
      const fitting = shapes.filter((shape) => fits(shape, lo, hi));
      // The fit then pads or cuts a value no shape could size.
      if (fitting.length === 0) return drawShape(shapes[int(random, 0, shapes.length - 1)]!, random, 0, Infinity);
      return drawShape(fitting[int(random, 0, fitting.length - 1)]!, random, lo, hi);
    }
    const wanted = int(random, natural[0], natural[1]) - 1;
    let nearest = -1;
    for (let i = 0; i < shapes.length; i++) {
      const isNearer = nearest < 0 || Math.abs(i - wanted) < Math.abs(nearest - wanted);
      if (isNearer && fits(shapes[i]!, lo, hi)) nearest = i;
    }
    if (nearest >= 0) return drawShape(shapes[nearest]!, random, lo, hi);
    return drawShape(shapes[fits(shapes[0]!, 0, hi) ? shapes.length - 1 : 0]!, random, 0, Infinity);
  };
}, drawGeneratedId);

// MIRROR of the stringFormat validator (Go `stringConditions`), rebuilding its regexes: a value this accepts passes `validate`.
export const stringAccepts = registerPureFnFactory(function () {
  // The exact escape set of Go `regexpEscape` (formats/string/shared.go), so a literal char matches verbatim.
  const escape = (text: string): string => text.replace(/[/\-\\^$*+?.()|[\]{}]/g, '\\$&');
  const matches = (source: string, ignoreCase: boolean | undefined, value: string): boolean =>
    new RegExp(source, ignoreCase === true ? 'i' : '').test(value);
  const isOneOf = (rule: ValuesRule, value: string): boolean =>
    matches(`^(?:${rule.val.map(escape).join('|')})$`, rule.ignoreCase, value);
  const isRegexSource = (value: string): boolean => {
    try {
      new RegExp(value, 'u');
      return true;
    } catch {
      return false;
    }
  };
  const isJson = (value: string, isBase64: boolean): boolean => {
    try {
      JSON.parse(isBase64 ? atob(value) : value);
      return true;
    } catch {
      return false;
    }
  };
  return function _string_accepts(value: string, rules: StringRules): boolean {
    const {length, minLength, maxLength, pattern, allowedChars, disallowedChars, allowedValues, disallowedValues} = rules;
    if (length !== undefined || minLength !== undefined || maxLength !== undefined) {
      const size = [...value].length;
      if (length !== undefined && size !== length) return false;
      if (size < (minLength ?? 0) || size > (maxLength ?? Infinity)) return false;
    }
    // An empty set is no check, as in Go `ReadCharParam`.
    if (allowedChars?.val && !matches(`^[${escape(allowedChars.val)}]+$`, allowedChars.ignoreCase, value)) return false;
    if (disallowedChars?.val && matches(`[${escape(disallowedChars.val)}]`, disallowedChars.ignoreCase, value)) return false;
    if (allowedValues && allowedValues.val.length > 0 && !isOneOf(allowedValues, value)) return false;
    if (disallowedValues && disallowedValues.val.length > 0 && isOneOf(disallowedValues, value)) return false;
    if (pattern && !new RegExp(pattern.source, pattern.flags ?? '').test(value)) return false;
    if (rules.isRegex === true && !isRegexSource(value)) return false;
    return rules.contentMediaType !== 'application/json' || isJson(value, rules.contentEncoding === 'base64');
  };
}, stringAcceptsId);

/** Up to 64 draws; of each, the first candidate the rules accept, the most natural first. A candidate is made only after the
 *  one before it was refused, since making it draws. Go `GeneratorProblems` refuses the formats that leave nothing to use. **/
export const fitGenerated = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const sizeOf = (value: string): number => [...value].length;
  const accepts = utl.getPureFn(stringAccepts) as StringAccepts;
  const samplingError = utl.getPureFn(mockSamplingError) as SamplingError;
  const LETTERS: string = 'abcdefghijklmnopqrstuvwxyz';
  // Equal to Go `formats.MockReplacementChars`; a pure function reads no import, so a test pins the two.
  const REPLACEMENTS: string = ' 0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz';
  const isVowel = (char: string): boolean => 'aeiou'.includes(char.toLowerCase());
  // A cut never ends on the space a word pad added.
  const cut = (value: string, hi: number): string => {
    const chars = [...value];
    if (chars.length <= hi) return value;
    const kept = chars.slice(0, hi);
    if (kept[kept.length - 1] === ' ') kept[kept.length - 1] = 'a';
    return kept.join('');
  };
  return function _fit_generated(
    name: string,
    draw: (bounded: boolean) => string,
    rules: StringRules,
    random: MockRandom,
    test?: (value: string) => boolean
  ): string {
    const {allowedChars, disallowedChars, pattern} = rules;
    // `allowedChars` (`^[…]+$`) rejects '', so a value never shrinks below one char.
    const lo = Math.max(rules.length ?? rules.minLength ?? 0, allowedChars ? 1 : 0);
    const hi = rules.length ?? rules.maxLength ?? Infinity;
    const pick = (options: string[]): string => options[int(random, 0, options.length - 1)]!;
    // A char-class pattern (`Alpha`'s `^\p{L}+$`) judges a char alone too.
    const charRules: StringRules = {allowedChars, disallowedChars, pattern};
    const verdicts = new Map<string, boolean>();
    const keeps = (char: string): boolean => {
      const known = verdicts.get(char);
      if (known !== undefined) return known;
      const verdict = accepts(char, charRules);
      verdicts.set(char, verdict);
      return verdict;
    };
    const allowed = allowedChars?.val;
    // Both cases of an allowed char: `ignoreCase` accepts both, else `keeps` drops one.
    const source = allowed ? allowed + allowed.toUpperCase() + allowed.toLowerCase() : REPLACEMENTS;
    const pool = [...new Set(source)].filter(keeps);
    const letters = [...LETTERS].filter(keeps);
    const padding = letters.length > 0 ? letters : pool.length > 0 ? pool : [...LETTERS];
    // An empty extra (a custom generator returning '') adds one pad char instead, so padding always ends.
    const padTo = (value: string, joiner: string, digitsOnly: boolean): string => {
      let out = value;
      let size = sizeOf(value);
      while (size < lo) {
        const extra = draw(false);
        const next = digitsOnly ? extra.replace(/\D/g, '') : extra;
        const piece = next === '' ? pick(padding) : (out === '' ? '' : joiner) + next;
        out += piece;
        size += sizeOf(piece);
      }
      return cut(out, hi);
    };
    const replacement = (char: string): string => {
      const lower = char.toLowerCase();
      const upper = char.toUpperCase();
      // A one-char result only: `ß` upper-cases to `SS`, which would change the length.
      for (const other of [upper, lower]) if (other !== char && sizeOf(other) === 1 && keeps(other)) return other;
      if (lower === upper) return pick(padding);
      const sameKind = pool.filter((option) => /[a-z]/i.test(option) && isVowel(option) === isVowel(char));
      const sameCase = sameKind.filter((option) => option === (char === upper ? option.toUpperCase() : option.toLowerCase()));
      return pick(sameCase.length > 0 ? sameCase : sameKind.length > 0 ? sameKind : padding);
    };
    const isFit = (candidate: string): boolean => (test ? test(candidate) : accepts(candidate, rules));
    for (let attempt = 0; attempt < 64; attempt++) {
      const value = draw(true);
      const size = sizeOf(value);
      if (size < lo) {
        if (/^\+?\d+$/.test(value)) {
          const digits = padTo(value, '', true);
          if (isFit(digits)) return digits;
        }
        for (const joiner of [' ', '']) {
          const longer = padTo(value, joiner, false);
          if (isFit(longer)) return longer;
        }
      }
      let padded = value;
      for (let i = size; i < lo; i++) padded += pick(padding);
      const fitted = cut(padded, hi);
      if (isFit(fitted)) return fitted;
      if (pool.length === 0 || [...fitted].every(keeps)) continue;
      const replaced = [...fitted].map((char) => (keeps(char) ? char : replacement(char))).join('');
      if (isFit(replaced)) return replaced;
    }
    throw samplingError(
      `Mock generator \`${name}\`: 64 values failed the format's pattern, allowedChars or disallowedChars; ` +
        'relax them or drop the generator.'
    );
  };
}, fitGeneratedId);

/** A built-in generator's value. **/
export const mockGenerated = registerPureFnFactory(function (utl: RTUtils) {
  const drawSet = utl.getPureFn(drawGenerated) as ShapesDraw;
  const fit = utl.getPureFn(fitGenerated) as FitGenerated;
  return function _mock_generated(
    name: string,
    set: GeneratorShapes,
    rules: StringRules,
    random: MockRandom,
    test?: (value: string) => boolean
  ): string {
    const lo = rules.length ?? rules.minLength;
    const hi = rules.length ?? rules.maxLength;
    return fit(name, (bounded) => (bounded ? drawSet(set, random, lo, hi) : drawSet(set, random)), rules, random, test);
  };
}, mockGeneratedId);

// mion's own lists, ASCII only, so a value fits any plain char set; the names hold letters only, for `Alpha`.
export const generatorFirstNames = registerPureFnFactory(function () {
  const words: readonly string[] = [
    'Aaron',
    'Abigail',
    'Adam',
    'Adrian',
    'Aiden',
    'Aisha',
    'Alan',
    'Albert',
    'Alejandro',
    'Alex',
    'Alexander',
    'Alexis',
    'Alice',
    'Alicia',
    'Allison',
    'Amanda',
    'Amara',
    'Amber',
    'Amelia',
    'Amir',
    'Amy',
    'Ana',
    'Andre',
    'Andrea',
    'Andrew',
    'Angela',
    'Anna',
    'Anthony',
    'Antonio',
    'Aria',
    'Ariana',
    'Arjun',
    'Arthur',
    'Asher',
    'Ashley',
    'Aubrey',
    'Audrey',
    'Austin',
    'Ava',
    'Bailey',
    'Barbara',
    'Beatriz',
    'Benjamin',
    'Bianca',
    'Blake',
    'Brandon',
    'Brian',
    'Brianna',
    'Brooke',
    'Bruno',
    'Caleb',
    'Camila',
    'Cameron',
    'Carlos',
    'Carmen',
    'Caroline',
    'Carter',
    'Catherine',
    'Cecilia',
    'Charles',
    'Charlotte',
    'Chen',
    'Chloe',
    'Christian',
    'Christina',
    'Christopher',
    'Claire',
    'Clara',
    'Cole',
    'Colin',
    'Connor',
    'Cristina',
    'Daniel',
    'Daniela',
    'David',
    'Dawit',
    'Diana',
    'Diego',
    'Dmitri',
    'Dominic',
    'Dylan',
    'Edward',
    'Elena',
    'Eli',
    'Elias',
    'Elijah',
    'Elizabeth',
    'Ella',
    'Ellie',
    'Emily',
    'Emma',
    'Eric',
    'Erin',
    'Ethan',
    'Eva',
    'Evan',
    'Evelyn',
    'Fatima',
    'Felix',
    'Fernando',
    'Fiona',
    'Francesca',
    'Gabriel',
    'Gabriela',
    'Grace',
    'Hana',
    'Hannah',
    'Harper',
    'Harry',
    'Hassan',
    'Hazel',
    'Henry',
    'Hiroshi',
    'Hugo',
    'Ian',
    'Imani',
    'Ines',
    'Isaac',
    'Isabel',
    'Isabella',
    'Ivan',
    'Jack',
    'Jacob',
    'Jade',
    'James',
    'Jasmine',
    'Javier',
    'Jayden',
    'Jessica',
    'Joao',
    'Jonathan',
    'Jordan',
    'Jose',
    'Joseph',
    'Joshua',
    'Julia',
    'Julian',
    'Justin',
    'Kai',
    'Karen',
    'Katherine',
    'Kenji',
    'Kevin',
    'Kofi',
    'Laila',
    'Laura',
    'Lauren',
    'Layla',
    'Leah',
    'Leo',
    'Leon',
    'Liam',
    'Lily',
    'Lina',
    'Logan',
    'Lucas',
    'Lucia',
    'Luis',
    'Luka',
    'Luna',
    'Madison',
    'Maria',
    'Mariam',
    'Mark',
    'Marta',
    'Mason',
    'Mateo',
    'Matthew',
    'Maya',
    'Mei',
    'Mia',
    'Michael',
    'Miguel',
    'Mila',
    'Mohammed',
    'Nadia',
    'Naomi',
    'Natalie',
    'Nathan',
    'Nia',
    'Nicholas',
    'Nina',
    'Noah',
    'Nora',
    'Oliver',
    'Olivia',
    'Omar',
    'Oscar',
    'Owen',
    'Paula',
    'Pedro',
    'Penelope',
    'Priya',
    'Rachel',
    'Rafael',
    'Rahul',
    'Rebecca',
    'Ricardo',
    'Riley',
    'Robert',
    'Rosa',
    'Ruby',
    'Ryan',
    'Samir',
    'Samuel',
    'Sara',
    'Sarah',
    'Scarlett',
    'Sebastian',
    'Sofia',
    'Sophie',
    'Stella',
    'Stephen',
    'Taylor',
    'Theo',
    'Thomas',
    'Valentina',
    'Victoria',
    'Violet',
    'William',
    'Wyatt',
    'Yara',
    'Yusuf',
    'Zara',
    'Zoe',
  ];
  return function _generator_first_names(): readonly string[] {
    return words;
  };
}, generatorFirstNamesId);

export const generatorLastNames = registerPureFnFactory(function () {
  const words: readonly string[] = [
    'Abbott',
    'Adams',
    'Agarwal',
    'Ahmed',
    'Alexander',
    'Ali',
    'Allen',
    'Alvarez',
    'Anderson',
    'Andrews',
    'Armstrong',
    'Bailey',
    'Baker',
    'Banda',
    'Barnes',
    'Becker',
    'Bell',
    'Bennett',
    'Berg',
    'Bianchi',
    'Bishop',
    'Brooks',
    'Brown',
    'Bryant',
    'Butler',
    'Campbell',
    'Carter',
    'Castillo',
    'Castro',
    'Chan',
    'Chang',
    'Chavez',
    'Chen',
    'Clark',
    'Coleman',
    'Collins',
    'Cook',
    'Cooper',
    'Costa',
    'Cox',
    'Cruz',
    'Daniels',
    'Davies',
    'Davis',
    'Diaz',
    'Dubois',
    'Edwards',
    'Evans',
    'Ferrari',
    'Fischer',
    'Fisher',
    'Flores',
    'Ford',
    'Foster',
    'Garcia',
    'Gomez',
    'Gonzalez',
    'Graham',
    'Gray',
    'Green',
    'Griffin',
    'Gupta',
    'Hall',
    'Hamilton',
    'Hansen',
    'Harris',
    'Hayes',
    'Henderson',
    'Hernandez',
    'Hill',
    'Hoffmann',
    'Howard',
    'Hughes',
    'Hussain',
    'Ito',
    'Jackson',
    'James',
    'Jansen',
    'Jenkins',
    'Jensen',
    'Johnson',
    'Jones',
    'Kang',
    'Kaur',
    'Kelly',
    'Khan',
    'Kim',
    'King',
    'Kowalski',
    'Kumar',
    'Larsen',
    'Lee',
    'Lewis',
    'Li',
    'Lima',
    'Liu',
    'Long',
    'Lopez',
    'Martin',
    'Martinez',
    'Mason',
    'Meyer',
    'Miller',
    'Mitchell',
    'Moore',
    'Morales',
    'Morgan',
    'Morris',
    'Mueller',
    'Murphy',
    'Murray',
    'Nakamura',
    'Nguyen',
    'Nielsen',
    'Novak',
    'Okafor',
    'Oliveira',
    'Olsen',
    'Ortiz',
    'Owens',
    'Park',
    'Parker',
    'Patel',
    'Perez',
    'Perry',
    'Peters',
    'Petrov',
    'Phillips',
    'Powell',
    'Price',
    'Ramirez',
    'Ramos',
    'Reed',
    'Reyes',
    'Richardson',
    'Rivera',
    'Roberts',
    'Robinson',
    'Rodriguez',
    'Rogers',
    'Romano',
    'Rossi',
    'Ruiz',
    'Russell',
    'Sanchez',
    'Sanders',
    'Santos',
    'Sato',
    'Schmidt',
    'Schneider',
    'Scott',
    'Shah',
    'Silva',
    'Singh',
    'Smith',
    'Sousa',
    'Stewart',
    'Sullivan',
    'Suzuki',
    'Tanaka',
    'Taylor',
    'Thomas',
    'Thompson',
    'Torres',
    'Turner',
    'Walker',
    'Wang',
    'Ward',
    'Watson',
    'Weber',
    'White',
    'Williams',
    'Wilson',
    'Wood',
    'Wright',
    'Wu',
    'Yamamoto',
    'Yang',
    'Young',
    'Zhang',
    'Zhao',
    'Zimmermann',
  ];
  return function _generator_last_names(): readonly string[] {
    return words;
  };
}, generatorLastNamesId);

// One row per country, so the phone generators are uniform by country and agree on its calling code.
export const generatorCountries = registerPureFnFactory(function () {
  const rows: readonly (readonly [string, string, number])[] = [
    ['Argentina', '54', 10],
    ['Australia', '61', 9],
    ['Austria', '43', 10],
    ['Bangladesh', '880', 10],
    ['Belgium', '32', 9],
    ['Brazil', '55', 11],
    ['Canada', '1', 10],
    ['Chile', '56', 9],
    ['China', '86', 11],
    ['Colombia', '57', 10],
    ['Czech Republic', '420', 9],
    ['Denmark', '45', 8],
    ['Egypt', '20', 10],
    ['Finland', '358', 9],
    ['France', '33', 9],
    ['Germany', '49', 10],
    ['Greece', '30', 10],
    ['India', '91', 10],
    ['Indonesia', '62', 10],
    ['Ireland', '353', 9],
    ['Israel', '972', 9],
    ['Italy', '39', 10],
    ['Japan', '81', 10],
    ['Kenya', '254', 9],
    ['Malaysia', '60', 9],
    ['Mexico', '52', 10],
    ['Morocco', '212', 9],
    ['Netherlands', '31', 9],
    ['New Zealand', '64', 9],
    ['Nigeria', '234', 10],
    ['Norway', '47', 8],
    ['Pakistan', '92', 10],
    ['Peru', '51', 9],
    ['Philippines', '63', 10],
    ['Poland', '48', 9],
    ['Portugal', '351', 9],
    ['Saudi Arabia', '966', 9],
    ['Singapore', '65', 8],
    ['South Africa', '27', 9],
    ['South Korea', '82', 10],
    ['Spain', '34', 9],
    ['Sweden', '46', 9],
    ['Switzerland', '41', 9],
    ['Thailand', '66', 9],
    ['Turkey', '90', 10],
    ['Ukraine', '380', 9],
    ['United Arab Emirates', '971', 9],
    ['United Kingdom', '44', 10],
    ['United States', '1', 10],
    ['Vietnam', '84', 9],
  ];
  return function _generator_countries(): readonly (readonly [string, string, number])[] {
    return rows;
  };
}, generatorCountriesId);

export const cityShapes = registerPureFnFactory(function () {
  const set: GeneratorShapes = {
    shapes: [
      {
        parts: [
          {
            list: [
              'Accra',
              'Adelaide',
              'Amsterdam',
              'Ankara',
              'Athens',
              'Atlanta',
              'Auckland',
              'Austin',
              'Baltimore',
              'Bangalore',
              'Bangkok',
              'Barcelona',
              'Beijing',
              'Belfast',
              'Belgrade',
              'Berlin',
              'Bern',
              'Bilbao',
              'Birmingham',
              'Bogota',
              'Bologna',
              'Bordeaux',
              'Boston',
              'Brisbane',
              'Bristol',
              'Brussels',
              'Bucharest',
              'Budapest',
              'Buenos Aires',
              'Busan',
              'Cairo',
              'Calgary',
              'Cape Town',
              'Casablanca',
              'Charlotte',
              'Chicago',
              'Cologne',
              'Copenhagen',
              'Cordoba',
              'Dallas',
              'Delhi',
              'Denver',
              'Detroit',
              'Dhaka',
              'Dubai',
              'Dublin',
              'Durban',
              'Edinburgh',
              'Florence',
              'Frankfurt',
              'Fukuoka',
              'Geneva',
              'Genoa',
              'Glasgow',
              'Gothenburg',
              'Granada',
              'Guadalajara',
              'Hamburg',
              'Hanoi',
              'Havana',
              'Helsinki',
              'Houston',
              'Istanbul',
              'Jakarta',
              'Johannesburg',
              'Karachi',
              'Kiev',
              'Kingston',
              'Kolkata',
              'Krakow',
              'Kyoto',
              'Lagos',
              'Lahore',
              'Leeds',
              'Leipzig',
              'Lima',
              'Lisbon',
              'Liverpool',
              'London',
              'Los Angeles',
              'Lyon',
              'Madrid',
              'Malaga',
              'Manchester',
              'Manila',
              'Marseille',
              'Medellin',
              'Melbourne',
              'Memphis',
              'Mexico City',
              'Miami',
              'Milan',
              'Minneapolis',
              'Montevideo',
              'Montreal',
              'Mumbai',
              'Munich',
              'Nagoya',
              'Nairobi',
              'Nantes',
              'Naples',
              'Nashville',
              'New Orleans',
              'New York',
              'Nice',
              'Osaka',
              'Oslo',
              'Ottawa',
              'Palermo',
              'Paris',
              'Perth',
              'Philadelphia',
              'Phoenix',
              'Portland',
              'Porto',
              'Prague',
              'Pune',
              'Quito',
              'Reykjavik',
              'Riga',
              'Rio de Janeiro',
              'Rome',
              'Rotterdam',
              'San Diego',
              'San Francisco',
              'Santiago',
              'Sao Paulo',
              'Sapporo',
              'Seattle',
              'Seoul',
              'Seville',
              'Shanghai',
              'Singapore',
              'Sofia',
              'Stockholm',
              'Stuttgart',
              'Sydney',
              'Taipei',
              'Tallinn',
              'Tampa',
              'Tokyo',
              'Toronto',
              'Toulouse',
              'Turin',
              'Valencia',
              'Vancouver',
              'Venice',
              'Vienna',
              'Vilnius',
              'Warsaw',
              'Wellington',
              'Yokohama',
              'Zagreb',
              'Zurich',
            ],
          },
        ],
      },
    ],
  };
  return function _city_shapes(): GeneratorShapes {
    return set;
  };
}, cityShapesId);

export const companyNameShapes = registerPureFnFactory(function (utl: RTUtils) {
  const lastNames = (utl.getPureFn(generatorLastNames) as Words)();
  const suffixes: readonly string[] = [
    'Agency',
    'Associates',
    'Brothers',
    'Co',
    'Collective',
    'Corp',
    'Enterprises',
    'Group',
    'Holdings',
    'Inc',
    'Industries',
    'Labs',
    'LLC',
    'Ltd',
    'Partners',
    'Solutions',
    'Studio',
    'Systems',
    'Technologies',
    'Ventures',
  ];
  const set: GeneratorShapes = {
    shapes: [
      {parts: [{list: lastNames}, {text: ' '}, {list: suffixes}]},
      {parts: [{list: lastNames}, {text: ' - '}, {list: lastNames}]},
      {parts: [{list: lastNames}, {text: ' and '}, {list: lastNames}]},
      {parts: [{list: lastNames}, {text: ', '}, {list: lastNames}, {text: ' and '}, {list: lastNames}]},
    ],
  };
  return function _company_name_shapes(): GeneratorShapes {
    return set;
  };
}, companyNameShapesId);

export const countryShapes = registerPureFnFactory(function (utl: RTUtils) {
  const countries = (utl.getPureFn(generatorCountries) as Countries)();
  const set: GeneratorShapes = {shapes: [{parts: [{list: countries.map(([name]) => name)}]}]};
  return function _country_shapes(): GeneratorShapes {
    return set;
  };
}, countryShapesId);

export const emailShapes = registerPureFnFactory(function (utl: RTUtils) {
  const firstNames = (utl.getPureFn(generatorFirstNames) as Words)();
  const adjectives: readonly string[] = [
    'able',
    'active',
    'agile',
    'amber',
    'ancient',
    'bold',
    'brave',
    'breezy',
    'bright',
    'brisk',
    'calm',
    'candid',
    'clever',
    'cosmic',
    'crisp',
    'curious',
    'daring',
    'dawn',
    'dreamy',
    'eager',
    'early',
    'easy',
    'electric',
    'epic',
    'fancy',
    'fast',
    'fearless',
    'fierce',
    'fluffy',
    'fresh',
    'friendly',
    'frosty',
    'gentle',
    'giant',
    'glad',
    'golden',
    'grand',
    'happy',
    'hidden',
    'honest',
    'humble',
    'icy',
    'jolly',
    'keen',
    'kind',
    'lively',
    'lucky',
    'lunar',
    'mellow',
    'merry',
    'mighty',
    'misty',
    'modern',
    'noble',
    'odd',
    'proud',
    'quick',
    'quiet',
    'rapid',
    'rare',
    'royal',
    'rusty',
    'shiny',
    'silent',
    'silver',
    'simple',
    'smart',
    'snowy',
    'solar',
    'sunny',
    'swift',
    'tidy',
    'tiny',
    'vivid',
    'warm',
    'wild',
    'wise',
    'witty',
    'young',
    'zesty',
  ];
  const domains: readonly string[] = [
    'example.com',
    'example.net',
    'example.org',
    'mail.com',
    'gmail.com',
    'yahoo.com',
    'outlook.com',
    'hotmail.com',
    'icloud.com',
    'proton.me',
    'aol.com',
    'zoho.com',
    'gmx.com',
    'yandex.com',
    'fastmail.com',
    'live.com',
  ];
  const names = firstNames.map((name) => name.toLowerCase());
  const set: GeneratorShapes = {
    shapes: [{parts: [{list: adjectives}, {text: '_'}, {list: names}, {text: '@'}, {list: domains}]}],
  };
  return function _email_shapes(): GeneratorShapes {
    return set;
  };
}, emailShapesId);

export const firstNameShapes = registerPureFnFactory(function (utl: RTUtils) {
  const firstNames = (utl.getPureFn(generatorFirstNames) as Words)();
  const set: GeneratorShapes = {shapes: [{parts: [{list: firstNames}]}]};
  return function _first_name_shapes(): GeneratorShapes {
    return set;
  };
}, firstNameShapesId);

export const fullNameShapes = registerPureFnFactory(function (utl: RTUtils) {
  const firstNames = (utl.getPureFn(generatorFirstNames) as Words)();
  const lastNames = (utl.getPureFn(generatorLastNames) as Words)();
  const set: GeneratorShapes = {shapes: [{parts: [{list: firstNames}, {text: ' '}, {list: lastNames}]}]};
  return function _full_name_shapes(): GeneratorShapes {
    return set;
  };
}, fullNameShapesId);

export const jobTitleShapes = registerPureFnFactory(function () {
  const set: GeneratorShapes = {
    shapes: [
      {
        parts: [
          {
            list: [
              'Account Manager',
              'Accountant',
              'Architect',
              'Art Director',
              'Backend Developer',
              'Barista',
              'Brand Manager',
              'Business Analyst',
              'Chef',
              'Chief Executive Officer',
              'Chief Technology Officer',
              'Civil Engineer',
              'Community Manager',
              'Content Writer',
              'Copywriter',
              'Customer Success Manager',
              'Data Analyst',
              'Data Engineer',
              'Data Scientist',
              'Database Administrator',
              'Dentist',
              'Designer',
              'DevOps Engineer',
              'Electrician',
              'Engineering Manager',
              'Event Planner',
              'Financial Analyst',
              'Frontend Developer',
              'Graphic Designer',
              'HR Manager',
              'Interior Designer',
              'IT Support Specialist',
              'Journalist',
              'Lawyer',
              'Librarian',
              'Logistics Coordinator',
              'Machine Learning Engineer',
              'Marketing Manager',
              'Mechanical Engineer',
              'Mobile Developer',
              'Nurse',
              'Office Manager',
              'Operations Manager',
              'Pharmacist',
              'Photographer',
              'Physician',
              'Pilot',
              'Product Designer',
              'Product Manager',
              'Project Manager',
              'QA Engineer',
              'Real Estate Agent',
              'Recruiter',
              'Research Scientist',
              'Sales Manager',
              'Sales Representative',
              'Security Engineer',
              'Social Worker',
              'Software Engineer',
              'Solutions Architect',
              'Systems Administrator',
              'Teacher',
              'Technical Writer',
              'Translator',
              'UX Researcher',
              'Veterinarian',
              'Video Editor',
              'Web Developer',
            ],
          },
        ],
      },
    ],
  };
  return function _job_title_shapes(): GeneratorShapes {
    return set;
  };
}, jobTitleShapesId);

export const lastNameShapes = registerPureFnFactory(function (utl: RTUtils) {
  const lastNames = (utl.getPureFn(generatorLastNames) as Words)();
  const set: GeneratorShapes = {shapes: [{parts: [{list: lastNames}]}]};
  return function _last_name_shapes(): GeneratorShapes {
    return set;
  };
}, lastNameShapesId);

export const loremIpsumShapes = registerPureFnFactory(function () {
  const words: readonly string[] = [
    'a',
    'ac',
    'accumsan',
    'adipiscing',
    'aliquam',
    'aliquet',
    'amet',
    'ante',
    'arcu',
    'at',
    'augue',
    'bibendum',
    'blandit',
    'commodo',
    'condimentum',
    'consectetur',
    'consequat',
    'convallis',
    'cras',
    'cursus',
    'dapibus',
    'diam',
    'dictum',
    'dolor',
    'donec',
    'dui',
    'egestas',
    'eget',
    'eleifend',
    'elementum',
    'elit',
    'enim',
    'erat',
    'eros',
    'est',
    'et',
    'eu',
    'euismod',
    'facilisis',
    'fames',
    'faucibus',
    'felis',
    'fermentum',
    'feugiat',
    'fringilla',
    'fusce',
    'gravida',
    'habitant',
    'hendrerit',
    'iaculis',
    'id',
    'imperdiet',
    'in',
    'integer',
    'interdum',
    'ipsum',
    'justo',
    'lacinia',
    'lacus',
    'laoreet',
    'lectus',
    'leo',
    'libero',
    'ligula',
    'lobortis',
    'lorem',
    'luctus',
    'maecenas',
    'magna',
    'malesuada',
    'massa',
    'mattis',
    'mauris',
    'metus',
    'mi',
    'molestie',
    'mollis',
    'morbi',
    'nam',
    'nec',
    'neque',
    'nibh',
    'nisi',
    'nisl',
    'non',
    'nulla',
    'nunc',
    'odio',
    'orci',
    'ornare',
    'pellentesque',
    'pharetra',
    'placerat',
    'porta',
    'porttitor',
    'posuere',
    'pretium',
    'proin',
    'purus',
    'quam',
    'quis',
    'rhoncus',
    'risus',
    'rutrum',
    'sagittis',
    'sapien',
    'scelerisque',
    'sed',
    'sem',
    'semper',
    'sit',
    'sodales',
    'sollicitudin',
    'suscipit',
    'tellus',
    'tempor',
    'tempus',
    'tincidunt',
    'tortor',
    'tristique',
    'turpis',
    'ullamcorper',
    'ultrices',
    'urna',
    'ut',
    'varius',
    'vel',
    'velit',
    'vestibulum',
    'vitae',
    'vivamus',
    'viverra',
    'volutpat',
    'vulputate',
  ];
  const openings = words.map((word) => word.charAt(0).toUpperCase() + word.slice(1));
  // One shape per word count, at most 40, so the longest sentence stays bounded.
  const shapes: GeneratorShape[] = [];
  for (let count = 1; count <= 40; count++) {
    const parts: GeneratorPart[] = [{list: openings}];
    for (let i = 1; i < count; i++) parts.push({text: ' '}, {list: words});
    parts.push({text: '.'});
    shapes.push({parts});
  }
  const set: GeneratorShapes = {shapes, natural: [4, 12]};
  return function _lorem_ipsum_shapes(): GeneratorShapes {
    return set;
  };
}, loremIpsumShapesId);

export const phoneCountryCodeShapes = registerPureFnFactory(function (utl: RTUtils) {
  const countries = (utl.getPureFn(generatorCountries) as Countries)();
  const shapes: GeneratorShape[] = [];
  for (const [, code] of countries) shapes.push({parts: [{text: '+' + code}]});
  const set: GeneratorShapes = {shapes};
  return function _phone_country_code_shapes(): GeneratorShapes {
    return set;
  };
}, phoneCountryCodeShapesId);

export const phoneNumberShapes = registerPureFnFactory(function (utl: RTUtils) {
  const countries = (utl.getPureFn(generatorCountries) as Countries)();
  const shapes: GeneratorShape[] = [];
  for (const [, code, digits] of countries) shapes.push({parts: [{text: '+' + code}, {digits}]});
  const set: GeneratorShapes = {shapes};
  return function _phone_number_shapes(): GeneratorShapes {
    return set;
  };
}, phoneNumberShapesId);

export const phoneNumberLocalShapes = registerPureFnFactory(function (utl: RTUtils) {
  const countries = (utl.getPureFn(generatorCountries) as Countries)();
  const shapes: GeneratorShape[] = [];
  for (const [, , digits] of countries) shapes.push({parts: [{digits}]});
  const set: GeneratorShapes = {shapes};
  return function _phone_number_local_shapes(): GeneratorShapes {
    return set;
  };
}, phoneNumberLocalShapesId);

export const postcodeShapes = registerPureFnFactory(function () {
  const set: GeneratorShapes = {
    shapes: [
      {parts: [{digits: 5, leadingZero: true}]},
      {parts: [{digits: 5, leadingZero: true}, {text: '-'}, {digits: 4, leadingZero: true}]},
    ],
  };
  return function _postcode_shapes(): GeneratorShapes {
    return set;
  };
}, postcodeShapesId);

export const stateShapes = registerPureFnFactory(function () {
  const set: GeneratorShapes = {
    shapes: [
      {
        parts: [
          {
            list: [
              'Alabama',
              'Alaska',
              'Arizona',
              'Arkansas',
              'California',
              'Colorado',
              'Connecticut',
              'Delaware',
              'Florida',
              'Georgia',
              'Hawaii',
              'Idaho',
              'Illinois',
              'Indiana',
              'Iowa',
              'Kansas',
              'Kentucky',
              'Louisiana',
              'Maine',
              'Maryland',
              'Massachusetts',
              'Michigan',
              'Minnesota',
              'Mississippi',
              'Missouri',
              'Montana',
              'Nebraska',
              'Nevada',
              'New Hampshire',
              'New Jersey',
              'New Mexico',
              'New York',
              'North Carolina',
              'North Dakota',
              'Ohio',
              'Oklahoma',
              'Oregon',
              'Pennsylvania',
              'Rhode Island',
              'South Carolina',
              'South Dakota',
              'Tennessee',
              'Texas',
              'Utah',
              'Vermont',
              'Virginia',
              'Washington',
              'West Virginia',
              'Wisconsin',
              'Wyoming',
            ],
          },
        ],
      },
    ],
  };
  return function _state_shapes(): GeneratorShapes {
    return set;
  };
}, stateShapesId);

export const streetAddressShapes = registerPureFnFactory(function (utl: RTUtils) {
  const firstNames = (utl.getPureFn(generatorFirstNames) as Words)();
  const lastNames = (utl.getPureFn(generatorLastNames) as Words)();
  const suffixes: readonly string[] = [
    'Alley',
    'Avenue',
    'Boulevard',
    'Bridge',
    'Circle',
    'Close',
    'Court',
    'Crescent',
    'Drive',
    'Gardens',
    'Gate',
    'Grove',
    'Heights',
    'Highway',
    'Hill',
    'Lane',
    'Loop',
    'Parade',
    'Park',
    'Parkway',
    'Passage',
    'Path',
    'Place',
    'Plaza',
    'Road',
    'Row',
    'Square',
    'Street',
    'Terrace',
    'Trail',
    'View',
    'Walk',
    'Way',
  ];
  const set: GeneratorShapes = {
    shapes: [
      {parts: [{digits: 1, maxDigits: 4}, {text: ' '}, {list: [...firstNames, ...lastNames]}, {text: ' '}, {list: suffixes}]},
    ],
  };
  return function _street_address_shapes(): GeneratorShapes {
    return set;
  };
}, streetAddressShapesId);

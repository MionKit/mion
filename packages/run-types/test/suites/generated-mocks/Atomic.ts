import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

enum Letter {
  A = 'a',
  Quote = "it's",
}
enum Level {
  Low = -1,
  High = 2.5,
}
enum Perm {
  Read = 1 << 0,
  Write = 1 << 1,
  All = Read | Write,
}
enum Loud {
  Bell = '\x07',
  Endless = 1e999,
}
enum Mixed {
  Yes = 'yes',
  No = 0,
}
type Path = `/v${number}/${string}?big=${bigint}&any=${any}`;
type Escaped = `a'b\\c\${d}
${number}`;
type Rung = `\x07${number}`;
type Folded = `${number}|${1000000}|${-5}|${1.5}|${12n}|${true}`;
type BrandedPath = `id-${number}` & {readonly __brand: 'PathId'};
type BrandedLetter = Letter.A & {readonly __brand: 'LetterId'};

const letter = Letter.A as Letter;
const quote = Letter.Quote as const;
const level = Level.Low as Level;
const perm = Perm.All as Perm;
const mixed = Mixed.Yes as Mixed;
const text = 'x' as string;
const path = '/v1/x?big=1&any=x' as Path;

const strings: Partial<MockOptions>[] = [
  {stringLength: 0},
  {stringLength: 7},
  {maxRandomStringLength: 3},
  {stringCharSet: ''},
  {stringCharSet: 'ab💩'},
];
const numbers: Partial<MockOptions>[] = [
  {minNumber: -3, maxNumber: 3},
  {minNumber: 5, maxNumber: 5},
  {maxNumber: 1},
  // Both sides throw.
  {minNumber: 20000},
];
const enums: Partial<MockOptions>[] = [{enumIndex: 0}, {enumIndex: 1}, {enumIndex: 9}];

export const ATOMIC: Record<string, GeneratedMockCase> = {
  string: {
    title: 'string',
    kind: 'string',
    static: () => ({mock: createMockDataFn<string>(), runType: getRunType<string>()}),
    value: () => ({mock: createMockDataFn(text), runType: getRunType(text)}),
    options: strings,
  },
  number: {
    title: 'number',
    kind: 'number',
    static: () => ({mock: createMockDataFn<number>(), runType: getRunType<number>()}),
    value: () => ({mock: createMockDataFn(1 as number), runType: getRunType(1 as number)}),
    options: numbers,
  },
  bigint: {
    title: 'bigint',
    kind: 'bigint',
    static: () => ({mock: createMockDataFn<bigint>(), runType: getRunType<bigint>()}),
    value: () => ({mock: createMockDataFn(1n as bigint), runType: getRunType(1n as bigint)}),
    options: numbers,
  },
  boolean: {
    title: 'boolean',
    kind: 'boolean',
    static: () => ({mock: createMockDataFn<boolean>(), runType: getRunType<boolean>()}),
    value: () => ({mock: createMockDataFn(true as boolean), runType: getRunType(true as boolean)}),
  },
  symbol: {
    title: 'symbol',
    kind: 'symbol',
    static: () => ({mock: createMockDataFn<symbol>(), runType: getRunType<symbol>()}),
    value: () => ({mock: createMockDataFn(Symbol('x') as symbol), runType: getRunType(Symbol('x') as symbol)}),
    options: [
      {symbolName: 'fixed'},
      {symbolName: ''},
      {symbolLength: 4},
      {symbolCharSet: 'xyz'},
      {symbolLength: 0, symbolCharSet: ''},
    ],
  },
  any: {
    title: 'any',
    kind: 'any',
    static: () => ({mock: createMockDataFn<any>(), runType: getRunType<any>()}),
    value: () => ({mock: createMockDataFn(text as any), runType: getRunType(text as any)}),
    options: [{anyValuesList: ['only']}, {anyValuesList: [1, Symbol('pool'), null]}, {anyValuesList: []}],
  },
  unknown: {
    title: 'unknown',
    kind: 'unknown',
    static: () => ({mock: createMockDataFn<unknown>(), runType: getRunType<unknown>()}),
    value: () => ({mock: createMockDataFn(text as unknown), runType: getRunType(text as unknown)}),
    options: [{anyValuesList: ['only']}],
  },
  null: {
    title: 'null',
    kind: 'null',
    static: () => ({mock: createMockDataFn<null>(), runType: getRunType<null>()}),
    value: () => ({mock: createMockDataFn(null), runType: getRunType(null)}),
  },
  undefined: {
    title: 'undefined',
    kind: 'undefined',
    static: () => ({mock: createMockDataFn<undefined>(), runType: getRunType<undefined>()}),
    value: () => ({mock: createMockDataFn(undefined), runType: getRunType(undefined)}),
  },
  void: {
    title: 'void',
    kind: 'void',
    static: () => ({mock: createMockDataFn<void>(), runType: getRunType<void>()}),
    value: () => ({mock: createMockDataFn(undefined as void), runType: getRunType(undefined as void)}),
  },
  never: {
    title: 'never throws',
    kind: 'never',
    static: () => ({mock: createMockDataFn<never>(), runType: getRunType<never>()}),
    value: () => ({mock: createMockDataFn(text as never), runType: getRunType(text as never)}),
  },
  string_literal: {
    title: 'string literal with quotes, a backslash, `${` and a new line',
    kind: 'literal',
    static: () => ({
      mock: createMockDataFn<'it\'s "a" \\ ${x}\n'>(),
      runType: getRunType<'it\'s "a" \\ ${x}\n'>(),
    }),
    value: () => ({
      mock: createMockDataFn('it\'s "a" \\ ${x}\n' as const),
      runType: getRunType('it\'s "a" \\ ${x}\n' as const),
    }),
  },
  bell_literal: {
    title: 'string literal with a bell',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<'a\x07b'>(), runType: getRunType<'a\x07b'>()}),
    value: () => ({mock: createMockDataFn('a\x07b' as const), runType: getRunType('a\x07b' as const)}),
  },
  unprintable_literal: {
    title: 'string literal with an unprintable character past U+FFFF',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<'\u{E0067}'>(), runType: getRunType<'\u{E0067}'>()}),
    value: () => ({mock: createMockDataFn('\u{E0067}' as const), runType: getRunType('\u{E0067}' as const)}),
  },
  infinite_literal: {
    title: 'number literal past the largest number',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<1e999>(), runType: getRunType<1e999>()}),
    value: () => ({mock: createMockDataFn(-1e999 as const), runType: getRunType(-1e999 as const)}),
  },
  number_literal: {
    title: 'number literal',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<-1.5>(), runType: getRunType<-1.5>()}),
    value: () => ({mock: createMockDataFn(-1.5 as const), runType: getRunType(-1.5 as const)}),
  },
  bigint_literal: {
    title: 'bigint literal',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<-12n>(), runType: getRunType<-12n>()}),
    value: () => ({mock: createMockDataFn(-12n as const), runType: getRunType(-12n as const)}),
  },
  boolean_literal: {
    title: 'boolean literal',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<true>(), runType: getRunType<true>()}),
    value: () => ({mock: createMockDataFn(true as const), runType: getRunType(true as const)}),
  },
  enum_member_literal: {
    title: 'one member of a string enum',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<Letter.Quote>(), runType: getRunType<Letter.Quote>()}),
    value: () => ({mock: createMockDataFn(quote), runType: getRunType(quote)}),
  },
  string_enum: {
    title: 'string enum',
    kind: 'enum',
    static: () => ({mock: createMockDataFn<Letter>(), runType: getRunType<Letter>()}),
    value: () => ({mock: createMockDataFn(letter), runType: getRunType(letter)}),
    options: enums,
  },
  number_enum: {
    title: 'number enum',
    kind: 'enum',
    static: () => ({mock: createMockDataFn<Level>(), runType: getRunType<Level>()}),
    value: () => ({mock: createMockDataFn(level), runType: getRunType(level)}),
    options: enums,
  },
  computed_enum: {
    title: 'enum with computed values',
    kind: 'enum',
    static: () => ({mock: createMockDataFn<Perm>(), runType: getRunType<Perm>()}),
    value: () => ({mock: createMockDataFn(perm), runType: getRunType(perm)}),
    options: enums,
  },
  mixed_enum: {
    title: 'enum of strings and numbers',
    kind: 'enum',
    static: () => ({mock: createMockDataFn<Mixed>(), runType: getRunType<Mixed>()}),
    value: () => ({mock: createMockDataFn(mixed), runType: getRunType(mixed)}),
    options: enums,
  },
  respelled_enum: {
    title: 'enum of a bell and an infinite number',
    kind: 'enum',
    static: () => ({mock: createMockDataFn<Loud>(), runType: getRunType<Loud>()}),
    value: () => ({mock: createMockDataFn(Loud.Bell as Loud), runType: getRunType(Loud.Bell as Loud)}),
    options: enums,
  },
  branded_enum_member: {
    title: 'branded enum member',
    kind: 'literal',
    static: () => ({mock: createMockDataFn<BrandedLetter>(), runType: getRunType<BrandedLetter>()}),
    value: () => ({mock: createMockDataFn(Letter.A as BrandedLetter), runType: getRunType(Letter.A as BrandedLetter)}),
  },
  template_literal: {
    title: 'template literal with every kind of placeholder',
    kind: 'templateLiteral',
    static: () => ({mock: createMockDataFn<Path>(), runType: getRunType<Path>()}),
    value: () => ({mock: createMockDataFn(path), runType: getRunType(path)}),
    options: [...strings, ...numbers],
  },
  template_literal_escaped: {
    title: 'template literal with quotes, a backslash, `${` and a new line',
    kind: 'templateLiteral',
    static: () => ({mock: createMockDataFn<Escaped>(), runType: getRunType<Escaped>()}),
    value: () => ({mock: createMockDataFn("a'b\\c${d}\n1" as Escaped), runType: getRunType("a'b\\c${d}\n1" as Escaped)}),
  },
  template_literal_bell: {
    title: 'template literal with a bell',
    kind: 'templateLiteral',
    static: () => ({mock: createMockDataFn<Rung>(), runType: getRunType<Rung>()}),
    value: () => ({mock: createMockDataFn('\x071' as Rung), runType: getRunType('\x071' as Rung)}),
  },
  template_literal_folded: {
    title: 'template literal with literal placeholders',
    kind: 'templateLiteral',
    static: () => ({mock: createMockDataFn<Folded>(), runType: getRunType<Folded>()}),
    value: () => ({
      mock: createMockDataFn('1|1000000|-5|1.5|12|true' as Folded),
      runType: getRunType('1|1000000|-5|1.5|12|true' as Folded),
    }),
  },
  branded_template_literal: {
    title: 'branded template literal',
    kind: 'templateLiteral',
    static: () => ({mock: createMockDataFn<BrandedPath>(), runType: getRunType<BrandedPath>()}),
    value: () => ({mock: createMockDataFn('id-1' as BrandedPath), runType: getRunType('id-1' as BrandedPath)}),
  },
};

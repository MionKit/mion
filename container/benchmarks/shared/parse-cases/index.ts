// Single source of truth for the shared parse benchmark cases: `ParseCaseKey`
// drives per-competitor totality (`pnpm miondevx bench typecheck`) and
// `iterateParseCases()` drives the parse runner. Zero library imports.

import {REALWORLD} from './Realworld.ts';
import {OBJECTS} from './Objects.ts';
import {UNIONS} from './Unions.ts';
import {WIRE_TYPES} from './WireTypes.ts';
import {FORMATS} from './Formats.ts';
import type {SharedParseCase} from './types.ts';

const PARSE_SUITE = {
  REALWORLD,
  OBJECTS,
  UNIONS,
  WIRE_TYPES,
  FORMATS,
} as const;

type ParseGroup = keyof typeof PARSE_SUITE;

export type ParseCaseKey = {[G in ParseGroup]: `${G}.${keyof (typeof PARSE_SUITE)[G] & string}`}[ParseGroup];

interface IteratedParseCase {
  key: ParseCaseKey;
  group: ParseGroup;
  name: string;
  case: SharedParseCase;
}

const ALL: IteratedParseCase[] = [];
for (const [group, cases] of Object.entries(PARSE_SUITE)) {
  for (const [name, sharedCase] of Object.entries(cases as Record<string, SharedParseCase>)) {
    ALL.push({key: `${group}.${name}` as ParseCaseKey, group: group as ParseGroup, name, case: sharedCase});
  }
}

export function iterateParseCases(): readonly IteratedParseCase[] {
  return ALL;
}

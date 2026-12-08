// Single source of truth for the shared parse benchmark cases: `ParseCaseKey`
// drives per-competitor totality (`pnpm miondevx bench typecheck`) and
// `iterateParseCases()` drives the parse runner. Zero library imports.

import {REALWORLD} from './Realworld.ts';
import {OBJECTS} from './Objects.ts';
import {UNIONS} from './Unions.ts';
import {WIRE_TYPES} from './WireTypes.ts';
import {FORMATS} from './Formats.ts';
import type {SharedParseCase} from './types.ts';

export const PARSE_SUITE = {
  REALWORLD,
  OBJECTS,
  UNIONS,
  WIRE_TYPES,
  FORMATS,
} as const;

type GroupKeys<S> = {[G in keyof S]: `${G & string}.${keyof S[G] & string}`}[keyof S];

export type ParseCaseKey = GroupKeys<typeof PARSE_SUITE>;

export interface IteratedParseCase {
  key: ParseCaseKey;
  group: string;
  name: string;
  case: SharedParseCase;
}

const ALL: IteratedParseCase[] = [];
for (const [group, cases] of Object.entries(PARSE_SUITE)) {
  for (const [name, sharedCase] of Object.entries(cases as Record<string, SharedParseCase>)) {
    ALL.push({key: `${group}.${name}` as ParseCaseKey, group, name, case: sharedCase});
  }
}

export function iterateParseCases(): readonly IteratedParseCase[] {
  return ALL;
}

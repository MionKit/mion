// Contract every competitor satisfies for the `parse` benchmark suite.

import type {ParseCaseKey} from '../parse-cases/index.ts';
import {NOT_SUPPORTED, type NotSupported} from './types.ts';

export {NOT_SUPPORTED, type NotSupported};

/** Wire object in, decoded + validated runtime value out; throws on invalid input. */
export type ParseFn = (value: unknown) => unknown;

export interface ParseCaseBuilder {
  build: () => ParseFn;
  /** True when the parser mutates input objects in place (e.g. Mion `strategy: 'mutate'`).
   *  The harness builds a fresh cloned pool off the clock before each timed pass so no
   *  call ever sees an already-mutated input. */
  mutates?: boolean;
}

export type ParseCaseEntry = (() => ParseFn) | ParseCaseBuilder | NotSupported;

/** Total map over every shared parse case key, enforced by `pnpm miondevx bench typecheck`. */
export type ParseCompetitorCases = Record<ParseCaseKey, ParseCaseEntry>;

export interface ParseCompetitorModule {
  /** Column display name, e.g. 'mion (parse · clone)' or 'zod'. */
  name: string;
  /** Safe filename stem under results/parse/<slug>.json. */
  slug: string;
  cases: ParseCompetitorCases;
}

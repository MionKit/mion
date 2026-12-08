import type {ParseCaseKey} from '../parse-cases/index.ts';
import {NOT_SUPPORTED, type NotSupported} from './types.ts';

export {NOT_SUPPORTED};

/** Wire object in, decoded + validated runtime value out; throws on invalid input. */
export type ParseFn = (value: unknown) => unknown;

interface ParseCaseBuilder {
  build: () => ParseFn;
  /** Signals in-place input mutation so the harness clones fresh pools off the clock. */
  mutates: true;
}

export type ParseCaseEntry = (() => ParseFn) | ParseCaseBuilder | NotSupported;

/** Enforced total over ParseCaseKey by `pnpm miondevx bench typecheck`. */
export type ParseCompetitorCases = Record<ParseCaseKey, ParseCaseEntry>;

export interface ParseCompetitorModule {
  /** Column display name, e.g. 'mion (parse · clone)' or 'zod'. */
  name: string;
  /** Safe filename stem under results/parse/<slug>.json. */
  slug: string;
  cases: ParseCompetitorCases;
}

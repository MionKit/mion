import {STRING_FORMAT} from './StringFormat.ts';
import {NUMBER_FORMAT} from './NumberFormat.ts';
import {BIGINT_FORMAT} from './BigintFormat.ts';
import {DATETIME} from './DateTime.ts';
import {REALWORLD} from './Realworld.ts';

export const FORMAT_SERIALIZATION_SUITE = {
  REALWORLD,
  STRING_FORMAT,
  NUMBER_FORMAT,
  BIGINT_FORMAT,
  DATETIME,
} as const satisfies {
  REALWORLD: Readonly<Record<string, import('./types.ts').SerializationCaseRun>>;
  STRING_FORMAT: Readonly<Record<string, import('./types.ts').SerializationCaseRun>>;
  NUMBER_FORMAT: Readonly<Record<string, import('./types.ts').SerializationCaseRun>>;
  BIGINT_FORMAT: Readonly<Record<string, import('./types.ts').SerializationCaseRun>>;
  DATETIME: Readonly<Record<string, import('./types.ts').SerializationCaseRun>>;
};

export * from './types.ts';

// One process of the behaviour check: runs every type of one compiled corpus and writes what each function answered.
// Started by scripts/core/behaviour-compare.mjs with the path of a job file, once per side and variant.

import {hash} from 'node:crypto';
import {appendFileSync, mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import {STATIC_STREAM, callType, type CallCounts, type RecordRow} from './callType.ts';
import type {CorpusModule, CorpusType} from './corpus.ts';
import type {CallOptions} from './inputStreams.ts';

interface SideJob extends CallOptions {
  /** The corpus types, as JSON. **/
  types: string;
  /** Folder of the compiled corpus modules. **/
  modules: string;
  extension: 'js' | 'ts';
  /** One `TypeDigest` per line. **/
  digests: string;
  /** Holds the id of the type that is running, so a hang can be named. **/
  current: string;
  /** Only these types, each with its answers in full in `<id>.json` under `texts`. **/
  detail?: {ids: string[]; texts: string};
}

/** Stream, then function: a hash over the answers to every value of the stream, in order. **/
type DigestRows = Record<string, Record<string, string>>;

interface TypeDigest {
  type: string;
  counts: CallCounts;
  rows: DigestRows;
  /** Why the type's module did not load or run. **/
  broken?: string;
}

/** `[stream, index, site, text]`. **/
type DetailRow = [string, number, string, string];

const HASH_LENGTH = 16;
const NO_COUNTS: CallCounts = {calls: 0, returned: []};

/** Without the side's own folder, so a module that breaks the same way on both sides reads the same. **/
const errorText = (err: unknown, modules: string): string => String(err).replaceAll(modules, '<modules>');

/** A function that changed `Object.prototype` would change every later type too: named here, then undone. **/
function newPrototypeKeys(known: ReadonlySet<PropertyKey>): string {
  const added = Reflect.ownKeys(Object.prototype).filter((key) => !known.has(key));
  for (const key of added) Reflect.deleteProperty(Object.prototype, key);
  return added.map(String).join(' ');
}

async function runOne(type: CorpusType, job: SideJob, known: ReadonlySet<PropertyKey>): Promise<TypeDigest> {
  // No prototype: a function that writes to `Object.prototype` must not reach these.
  const emptyRows = (): Record<string, never> => Object.create(null) as Record<string, never>;
  const rows: DigestRows = emptyRows();
  const texts: DetailRow[] = [];
  const record: RecordRow = (stream, index, site, text) => {
    const sites = (rows[stream] ??= emptyRows());
    sites[site] = hash('sha256', `${sites[site] ?? ''} ${index} ${text}`);
    if (job.detail) texts.push([stream, index, site, text]);
  };
  let counts = NO_COUNTS;
  let broken: string | undefined;
  try {
    const url = pathToFileURL(path.join(job.modules, `${type.id}.${job.extension}`)).href;
    counts = callType(type, (await import(url)) as CorpusModule, job, record);
  } catch (err) {
    broken = errorText(err, job.modules);
    record(STATIC_STREAM, 0, 'running the module', broken);
  }
  record(STATIC_STREAM, 0, 'Object.prototype', newPrototypeKeys(known));
  for (const sites of Object.values(rows)) for (const site of Object.keys(sites)) sites[site] = sites[site].slice(0, HASH_LENGTH);
  if (job.detail) writeFileSync(path.join(job.detail.texts, `${type.id}.json`), JSON.stringify(texts));
  return {type: type.id, counts, rows, ...(broken === undefined ? {} : {broken})};
}

async function main(jobPath: string): Promise<void> {
  const job = JSON.parse(readFileSync(jobPath, 'utf8')) as SideJob;
  // A mock of a rejected promise nobody awaits.
  process.on('unhandledRejection', () => {});
  const known = new Set(Reflect.ownKeys(Object.prototype));
  const types = (JSON.parse(readFileSync(job.types, 'utf8')) as CorpusType[]).filter(
    ({id}) => !job.detail || job.detail.ids.includes(id)
  );
  if (job.detail) mkdirSync(job.detail.texts, {recursive: true});
  writeFileSync(job.digests, '');
  for (const type of types) {
    writeFileSync(job.current, type.id);
    appendFileSync(job.digests, `${JSON.stringify(await runOne(type, job, known))}\n`);
  }
  // A mocked promise may still hold a timer.
  process.exit(0);
}

await main(process.argv[2]);

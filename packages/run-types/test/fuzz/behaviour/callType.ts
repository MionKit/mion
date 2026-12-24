// Calls every function of one compiled type with every input and hands each answer, as text, to a recorder.
// What a call answers, throws and leaves behind in its input are one text.

import type {JsonValueStrategy} from '../../../src/createRTFunctions.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {ALL_SITES, INPUTS_ROW, STRATEGIES, type FnSite, type SiteKind} from '../core/fnSites.ts';
import {mutateWireKind} from '../type/wrongShapeOracle.ts';
import type {CorpusModule, CorpusType} from './corpus.ts';
import {encodeInput, encodeInputAfter, encodeOutcome, isEngineError, type Outcome} from './encodeResult.ts';
import {
  NO_VALUE,
  pumpStream,
  textStreams,
  valueStreams,
  type CallOptions,
  type Subject,
  type ValueStream,
} from './inputStreams.ts';

export const STATIC_STREAM = 'static';

export type RecordRow = (stream: string, index: number, site: string, text: string) => void;

export interface CallCounts {
  /** Calls made. **/
  calls: number;
  /** Calls that returned, per function in `ALL_SITES` order. **/
  returned: number[];
}

type AnyFn = (input?: unknown) => unknown;

const VALUE_KINDS: ReadonlySet<SiteKind> = new Set(['validate', 'copy', 'prepare', 'restore', 'parse', 'encode']);
/** What may be handed an already parsed JSON tree. **/
const TREE_KINDS: ReadonlySet<SiteKind> = new Set(['validate', 'copy', 'restore', 'parse']);
/** The streams whose encoded text goes back through the readers. **/
const WIRE_STREAMS: ReadonlySet<string> = new Set(['model', 'mock', 'mockData', 'mockFull', 'shared']);
const WRONG_WIRES = 2;

const sitesOf = (keep: (site: FnSite) => boolean): number[] => ALL_SITES.flatMap((site, at) => (keep(site) ? [at] : []));
const siteAt = (id: string): number => ALL_SITES.findIndex((site) => site.id === id);
const VALUE_SITES = sitesOf(({kind}) => VALUE_KINDS.has(kind));
// Every layout runs the same check of a string format, so one layout is enough.
const PUMP_SITES = VALUE_SITES.filter((at) => (ALL_SITES[at].strategy ?? 'clone') === 'clone');
const TREE_SITES = sitesOf(({kind}) => TREE_KINDS.has(kind));
const TEXT_SITES = sitesOf(({kind}) => kind === 'decode');
const readersOf = (wanted: JsonValueStrategy, kinds: readonly SiteKind[]): number[] =>
  sitesOf(({kind, strategy}) => strategy === wanted && kinds.includes(kind));

const capture = (run: () => unknown): Outcome => {
  try {
    return {returned: run()};
  } catch (err) {
    return {threw: err};
  }
};

/** What an encoder wrote, or undefined when it threw or wrote no JSON. **/
function jsonText(outcome: Outcome | null): string | undefined {
  if (!outcome || 'threw' in outcome || typeof outcome.returned !== 'string') return undefined;
  const text = outcome.returned;
  return 'returned' in capture(() => JSON.parse(text)) ? text : undefined;
}

class TypeCaller {
  readonly counts: CallCounts = {calls: 0, returned: ALL_SITES.map(() => 0)};
  private readonly fns: (AnyFn | null)[];
  private readonly record: RecordRow;

  constructor(module: CorpusModule, record: RecordRow) {
    this.record = record;
    this.fns = module.sites.map((build, at) => {
      const outcome = capture(build);
      record(STATIC_STREAM, 0, ALL_SITES[at].id, encodeOutcome(outcome, new Map()));
      return 'returned' in outcome ? (outcome.returned as AnyFn) : null;
    });
  }

  /** The factory's answer for `run`, recorded as a row of its own. **/
  static<T>(site: string, run: () => unknown): T | undefined {
    const outcome = capture(run);
    this.record(STATIC_STREAM, 0, site, encodeOutcome(outcome, new Map()));
    return 'returned' in outcome ? (outcome.returned as T) : undefined;
  }

  call(at: number, input?: unknown): Outcome | null {
    const fn = this.fns[at];
    if (!fn) return null;
    this.counts.calls++;
    const outcome = capture(() => fn(input));
    if ('returned' in outcome) this.counts.returned[at]++;
    return outcome;
  }

  /** One value through many functions. The value is built again after a call that changed it. **/
  value(stream: string, index: number, build: () => unknown, sites: readonly number[]): void {
    const first = capture(build);
    if ('threw' in first) return this.record(stream, index, INPUTS_ROW, encodeOutcome(first, new Map()));
    if (first.returned === NO_VALUE) return this.record(stream, index, INPUTS_ROW, 'no value');
    let input = first.returned;
    let before = encodeInput(input);
    this.record(stream, index, INPUTS_ROW, before.text);
    for (const at of sites) {
      const outcome = this.call(at, input);
      if (!outcome) continue;
      const answer = encodeOutcome(outcome, before.identities);
      // How far a walk around a cycle got before the engine stopped it depends on the size of the code, not its meaning.
      const cut = stream === 'cycle' && 'threw' in outcome && isEngineError(outcome.threw);
      const after = cut ? null : encodeInputAfter(input, before.identities);
      const changed = after !== before.text;
      const id = ALL_SITES[at].id;
      this.record(stream, index, id, changed && !cut ? `${answer}\ninput now ${after}` : answer);
      if (!changed) continue;
      input = build();
      before = encodeInput(input);
    }
  }

  /** Text through the string readers, and its parsed tree through the value readers. **/
  text(stream: string, index: number, text: string, stringSites: readonly number[], treeSites: readonly number[]): void {
    this.record(stream, index, INPUTS_ROW, text);
    for (const at of stringSites) {
      const outcome = this.call(at, text);
      if (outcome) this.record(stream, index, ALL_SITES[at].id, encodeOutcome(outcome, new Map()));
    }
    if ('returned' in capture(() => JSON.parse(text)))
      this.value(`${stream} parsed`, index, () => JSON.parse(text) as unknown, treeSites);
  }
}

/** What the type's own encoder and prepare functions write, whole and with one spot of another JSON kind, back through
 *  the readers of the same layout. **/
function callRoundTrips(caller: TypeCaller, {id, seed}: Subject, {name, count, build}: ValueStream): void {
  for (const strategy of STRATEGIES) {
    const encode = siteAt(`encode:${strategy}`);
    const prepare = siteAt(`prepare:${strategy}`);
    const stringSites = readersOf(strategy, ['decode']);
    const treeSites = readersOf(strategy, ['restore', 'parse']);
    for (let index = 0; index < count; index++) {
      const value = capture(build.bind(null, index));
      if ('threw' in value || value.returned === NO_VALUE) continue;
      const text = jsonText(caller.call(encode, value.returned));
      if (text !== undefined) {
        caller.text(`${name} wire:${strategy}`, index, text, stringSites, treeSites);
        for (let wrong = 0; wrong < WRONG_WIRES; wrong++) {
          const at = index * WRONG_WIRES + wrong;
          const mutated = withSeededRandom(mixSeed(seed, `${id}/${name}/${strategy}`, at), () =>
            mutateWireKind(text, Math.random)
          );
          if (mutated) caller.text(`${name} wrong wire:${strategy}`, at, mutated.wire, stringSites, treeSites);
        }
      }
      const prepared = (): unknown => {
        const outcome = caller.call(prepare, build(index));
        return outcome && 'returned' in outcome ? outcome.returned : NO_VALUE;
      };
      caller.value(`${name} prepared:${strategy}`, index, prepared, treeSites);
    }
  }
}

/** Past this a wire costs time per attack and reaches no new code. **/
const MAX_BASE_WIRE = 1500;

/** The tree the attacks land on: the richest small text the default encoder writes for one of `values`. **/
function baseWire(caller: TypeCaller, values: readonly unknown[]): string | undefined {
  const encode = siteAt('encode:clone');
  const texts = values.flatMap((value) => jsonText(caller.call(encode, value)) ?? []);
  texts.sort((left, right) => left.length - right.length);
  return texts.findLast((text) => text.length <= MAX_BASE_WIRE) ?? texts[0];
}

export function callType(type: CorpusType, module: CorpusModule, options: CallOptions, record: RecordRow): CallCounts {
  const caller = new TypeCaller(module, record);
  const schema = siteAt('jsonSchema');
  caller.static('jsonSchema document', () => {
    const outcome = caller.call(schema);
    if (outcome && 'threw' in outcome) throw outcome.threw;
    return outcome?.returned;
  });
  const runType = caller.static<RunType>('runType', () => module.runType());
  const mock = caller.static<NonNullable<Subject['mock']>>('mock', () => module.mock());
  const subject: Subject = {id: type.id, gen: type.gen, runType, mock, ...options};

  const streams = valueStreams(subject);
  for (const {name, count, build} of streams)
    for (let index = 0; index < count; index++) caller.value(name, index, () => build(index), VALUE_SITES);
  const pump = pumpStream(subject);
  if (pump) for (let index = 0; index < pump.count; index++) caller.value(pump.name, index, () => pump.build(index), PUMP_SITES);

  // Built anew for each use: an encoder may change its input.
  const valuesOf = (...names: string[]): unknown[] =>
    streams
      .filter(({name}) => names.includes(name))
      .flatMap(({count, build}) => Array.from({length: count}, (_, index) => capture(() => build(index))))
      .flatMap((value) => ('returned' in value && value.returned !== NO_VALUE ? [value.returned] : []));
  const wire = baseWire(caller, valuesOf('model', 'mockData', 'mockFull'));
  for (const {name, texts} of textStreams(subject, valuesOf('model', 'mockData', 'junk'), wire))
    texts.forEach((text, index) => caller.text(name, index, text, TEXT_SITES, TREE_SITES));
  for (const stream of streams) if (WIRE_STREAMS.has(stream.name)) callRoundTrips(caller, subject, stream);
  return caller.counts;
}

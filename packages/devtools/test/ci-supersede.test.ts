// Which older CI runs a new run keeps (scripts/ci/supersede.mjs). A wrong keep is harmless (waiters re-decide);
// a wrong defer waits on work nobody does, a wrong cancel throws away work the commit never touched.
import {spawn} from 'node:child_process';
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {
  deferredKeys,
  liveKeys,
  main,
  listRuns,
  newerDecisions,
  olderRuns,
  supersede,
  takenOver,
  waitForRun,
  watchStep,
  // @ts-expect-error — a plain .mjs repo script, no types.
} from '../../../scripts/ci/supersede.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {greenKey} from '../../../scripts/ci/lanes.mjs';

type Item = {run: boolean; hash: string; deferredTo?: number};
type Verdict = {run: boolean; hash: string; items?: Record<string, Item>; runItems?: string[]; deferredTo?: number};
type Decision = {lanes: Record<string, Verdict>; labels: string[]; baseRef?: string};
type Older = {runId: number; decision: Decision | null};

// go and js-fuzz run as one job per item (their shards), so their verdicts carry items as lanes.mjs decides them.
const sharded = (hash: string, names: string[], run: boolean): Verdict => ({
  run,
  hash,
  runItems: run ? names : [],
  items: Object.fromEntries(names.map((item) => [item, {run, hash}])),
});
const ci = (hashes: Partial<Record<'go' | 'js' | 'js-fuzz', string>> = {}, run = true): Decision => ({
  lanes: {
    go: sharded(hashes.go ?? 'g1', ['1', '2', '3'], run),
    'js-fuzz': sharded(hashes['js-fuzz'] ?? 'f1', ['sweep', 'lanes'], run),
    js: {run, hash: hashes.js ?? 'j1'},
  },
  labels: [],
});
const ciDeferred = (runId: number) => ({
  'go.1': runId,
  'go.2': runId,
  'go.3': runId,
  'js-fuzz.sweep': runId,
  'js-fuzz.lanes': runId,
  js: runId,
});
const benchLane = (hashes: Record<string, string>, runItems: string[]): Verdict => ({
  run: runItems.length > 0,
  hash: 'b',
  runItems,
  items: Object.fromEntries(Object.entries(hashes).map(([item, hash]) => [item, {run: runItems.includes(item), hash}])),
});
const bench = (hashes: Record<string, string>, runItems: string[], labels = ['bench']): Decision => ({
  lanes: {bench: benchLane(hashes, runItems)},
  labels,
});

describe('supersede', () => {
  it('keeps an older run whose every live lane is unchanged, and defers those lanes to it', () => {
    const plan = supersede({ours: ci(), older: [{runId: 7, decision: ci()}]});
    expect(plan).toMatchObject({keep: [7], cancel: [], deferred: ciDeferred(7)});
    expect(plan.lanes.go).toMatchObject({run: true, deferredTo: 7});
  });

  it('cancels an older run when one lane it is running changed', () => {
    const plan = supersede({ours: ci({js: 'j2'}), older: [{runId: 7, decision: ci()}]});
    expect(plan).toMatchObject({keep: [], cancel: [7], deferred: {}, reasons: {7: 'this commit changes js'}});
    expect(plan.lanes.go.deferredTo).toBeUndefined();
  });

  it('cancels every older run when this run carries skip-defaults, so the label still stops running jobs', () => {
    const ours = {...ci(), labels: ['skip-defaults']};
    expect(supersede({ours, older: [{runId: 7, decision: ci()}]})).toMatchObject({keep: [], cancel: [7]});
  });

  // pr-heavy starts a run for the skip-defaults label event too; its benchmark is not one of the defaults.
  it('keeps an older run of lanes skip-defaults does not turn off', () => {
    const plan = supersede({
      ours: bench({mion: 'm'}, ['mion'], ['bench', 'skip-defaults']),
      older: [{runId: 7, decision: bench({mion: 'm'}, ['mion'])}],
    });
    expect(plan).toMatchObject({keep: [7], cancel: [], deferred: {'bench.mion': 7}});
  });

  // A comment-only commit changes only the raw lanes' hashes; the code lanes keep waiting on the older run.
  it('keeps an older run when only a raw lane changed, defers the code lanes and reruns the raw one here', () => {
    const withStatic = (staticHash: string, hashes = {}): Decision => {
      const decision = ci(hashes);
      return {...decision, lanes: {...decision.lanes, 'js-static': {run: true, hash: staticHash}}};
    };
    const plan = supersede({ours: withStatic('s2'), older: [{runId: 7, decision: withStatic('s1')}]});
    expect(plan).toMatchObject({keep: [7], cancel: [], deferred: ciDeferred(7)});
    expect(plan.lanes['js-static']).toEqual({run: true, hash: 's2'});
    const codeToo = supersede({ours: withStatic('s2', {js: 'j2'}), older: [{runId: 7, decision: withStatic('s1')}]});
    expect(codeToo).toMatchObject({keep: [], cancel: [7], reasons: {7: 'this commit changes js'}});
  });

  it('cancels an older run of only a changed raw lane: nothing waits on it', () => {
    const only = (hash: string): Decision => ({lanes: {'js-static': {run: true, hash}}, labels: []});
    expect(supersede({ours: only('s2'), older: [{runId: 7, decision: only('s1')}]})).toMatchObject({keep: [], cancel: [7]});
  });

  // A comment-only commit changes only the raw lanes' hashes; the code lanes keep waiting on the older run.
  it('keeps an older run when only a raw lane changed, defers the code lanes and reruns the raw one here', () => {
    const withStatic = (staticHash: string, hashes = {}): Decision => {
      const decision = ci(hashes);
      return {...decision, lanes: {...decision.lanes, 'js-static': {run: true, hash: staticHash}}};
    };
    const plan = supersede({ours: withStatic('s2'), older: [{runId: 7, decision: withStatic('s1')}]});
    expect(plan).toMatchObject({keep: [7], cancel: [], deferred: ciDeferred(7)});
    expect(plan.lanes['js-static']).toEqual({run: true, hash: 's2'});
    const codeToo = supersede({ours: withStatic('s2', {js: 'j2'}), older: [{runId: 7, decision: withStatic('s1')}]});
    expect(codeToo).toMatchObject({keep: [], cancel: [7], reasons: {7: 'this commit changes js'}});
  });

  it('cancels an older run of only a changed raw lane: nothing waits on it', () => {
    const only = (hash: string): Decision => ({lanes: {'js-static': {run: true, hash}}, labels: []});
    expect(supersede({ours: only('s2'), older: [{runId: 7, decision: only('s1')}]})).toMatchObject({keep: [], cancel: [7]});
  });

  it('cancels an older run whose gate has not decided yet', () => {
    expect(supersede({ours: ci(), older: [{runId: 7, decision: null}]})).toMatchObject({keep: [], cancel: [7]});
  });

  it('cancels an older run that is running nothing', () => {
    expect(supersede({ours: ci(), older: [{runId: 7, decision: ci({}, false)}]})).toMatchObject({keep: [], cancel: [7]});
  });

  it('ignores a lane whose label was off in the older run: it neither blocks the keep nor gets deferred', () => {
    const older: Decision = {
      lanes: {website: {run: true, hash: 'w1'}, bench: benchLane({mion: 'm'}, ['mion'])},
      labels: ['bench'],
    };
    const ours: Decision = {
      lanes: {website: {run: true, hash: 'w2'}, bench: benchLane({mion: 'm'}, ['mion'])},
      labels: ['bench', 'website'],
    };
    const plan = supersede({ours, older: [{runId: 3, decision: older}]});
    expect(plan.keep).toEqual([3]);
    expect(plan.deferred).toEqual({'bench.mion': 3});
    expect(plan.lanes.website.deferredTo).toBeUndefined();
  });

  it('defers per item, and compares only the items the older run is running', () => {
    const plan = supersede({
      ours: bench({mion: 'm1', zod: 'z2'}, ['mion', 'zod']),
      older: [{runId: 4, decision: bench({mion: 'm1', zod: 'z1'}, ['mion'])}],
    });
    expect(plan.deferred).toEqual({'bench.mion': 4});
    expect(plan.lanes.bench.items.mion.deferredTo).toBe(4);
    expect(plan.lanes.bench.items.zod.deferredTo).toBeUndefined();
    expect(plan.lanes.bench.deferredTo).toBe(4);
  });

  it('cancels a newer unchanged run whose lanes all wait on an older one already', () => {
    expect(
      supersede({
        ours: ci(),
        older: [
          {runId: 9, decision: ci()},
          {runId: 5, decision: ci()},
        ],
      })
    ).toMatchObject({
      keep: [5],
      cancel: [9],
      reasons: {9: 'nothing it runs is still needed here'},
    });
  });

  // A label added mid-run, then a docs commit: the label's run builds the site, the first run the benchmark.
  it('keeps two unchanged runs when each runs a lane the other does not, and defers each lane to its own', () => {
    const first: Decision = {
      lanes: {website: {run: true, hash: 'w'}, bench: benchLane({mion: 'm'}, ['mion'])},
      labels: ['bench'],
    };
    const second: Decision = {...first, labels: ['bench', 'website']};
    const plan = supersede({
      ours: second,
      older: [
        {runId: 2, decision: second},
        {runId: 1, decision: first},
      ],
    });
    expect(plan.keep).toEqual([1, 2]);
    expect(plan.deferred).toEqual({'bench.mion': 1, website: 2});
    expect(plan.lanes.website.deferredTo).toBe(2);
  });

  it('counts drizzle as live on a pull request into prod, label or not', () => {
    const drizzle = (baseRef: string): Decision => ({
      lanes: {drizzle: {run: true, hash: 'd', runItems: ['pg'], items: {pg: {run: true, hash: 'p'}}}},
      labels: [],
      baseRef,
    });
    expect(liveKeys(drizzle('prod')).has('drizzle.pg')).toBe(true);
    expect(liveKeys(drizzle('main')).has('drizzle.pg')).toBe(false);
  });

  // Seeded, so a failure replays.
  it('only ever defers an unchanged live lane to a kept run, and only cancels for a reason', () => {
    let seed = 42;
    const random = () => (seed = (seed * 1103515245 + 12345) % 2 ** 31) / 2 ** 31;
    const pick = <Value>(values: Value[]): Value => values[Math.floor(random() * values.length)];
    const decision = (): Decision => ({
      lanes: Object.fromEntries(
        (['go', 'js-fuzz', 'js', 'js-static'] as const).map((lane) => [lane, {run: random() < 0.7, hash: pick(['a', 'b'])}])
      ),
      labels: random() < 0.1 ? ['skip-defaults'] : [],
    });
    for (let round = 0; round < 500; round++) {
      const ours = decision();
      const older: Older[] = [1, 2, 3].map((runId) => ({runId, decision: random() < 0.15 ? null : decision()}));
      const plan = supersede({ours, older});
      const runOf = (runId: number) => older.find((run) => run.runId === runId) as Older;
      for (const [key, runId] of Object.entries(plan.deferred) as [string, number][]) {
        expect(plan.keep).toContain(runId);
        expect(liveKeys(runOf(runId).decision).get(key)).toBe(ours.lanes[key].hash);
        expect(plan.lanes[key].run).toBe(true);
        expect(plan.lanes[key].run).toBe(true);
        expect(liveKeys(ours).has(key)).toBe(true);
      }
      for (const runId of plan.keep) expect(Object.values(plan.deferred), `run ${runId} kept for nothing`).toContain(runId);
      for (const runId of plan.cancel) {
        const run = runOf(runId);
        const live: Map<string, string> = run.decision ? liveKeys(run.decision) : new Map();
        const changed = [...live].some(([key, hash]) => key !== 'js-static' && ours.lanes[key].hash !== hash);
        const needed = [...live.keys()].some((key) => liveKeys(ours).has(key) && plan.deferred[key] === runId);
        expect(!run.decision || changed || !needed, `run ${runId} cancelled for no reason`).toBe(true);
      }
      expect(plan.cancel.length + plan.keep.length).toBe(older.length);
    }
  });
});

describe('deferredKeys', () => {
  it('waits for the lane marker of a plain lane and the item markers of an item lane, each on its own run', () => {
    const lanes: Record<string, Verdict> = {
      'go-static': {run: true, hash: 'g', deferredTo: 7},
      js: {run: true, hash: 'j'},
      bench: {...benchLane({mion: 'm', zod: 'z'}, ['mion', 'zod']), deferredTo: 6},
    };
    (lanes.bench.items as Record<string, Item>).mion.deferredTo = 6;
    expect(deferredKeys(lanes, ['go-static', 'js', 'bench'], {pr: false})).toEqual([
      {runId: 7, keys: [greenKey('go-static', 'g')]},
      {runId: 6, keys: [greenKey('bench.mion', 'm')]},
    ]);
    expect(deferredKeys(lanes, ['js'], {pr: false})).toEqual([]);
  });

  // The js suite on a pull request saves the narrower js-pr marker, so waiting only for `js` would outwait the job.
  it('takes the PR proof for js on a pull request only', () => {
    const lanes = {js: {run: true, hash: 'j', deferredTo: 7}};
    expect(deferredKeys(lanes, ['js'], {pr: true})[0].keys).toEqual([greenKey('js', 'j'), greenKey('js-pr', 'j')]);
    expect(deferredKeys(lanes, ['js'], {pr: false})[0].keys).toEqual([greenKey('js', 'j')]);
  });
});

describe('waitForRun', () => {
  // A fake gh: `answer` replies to each call; `polls` counts `gh run view` calls.
  const harness = (answer: (args: string[], polls: number) => {status: number; stdout: string}) => {
    let clock = 0;
    let polls = 0;
    const calls: string[][] = [];
    const gh = (args: string[]) => {
      calls.push(args);
      if (args[0] === 'run' && args[1] === 'view') polls += 1;
      return answer(args, polls);
    };
    return {
      gh,
      calls,
      sleep: (ms: number) => (clock += ms),
      now: () => clock,
      cancels: () => calls.filter((args) => args[1] === 'cancel'),
    };
  };
  const running = (jobs: {name: string; conclusion: string | null}[] = []) => ({
    status: 0,
    stdout: JSON.stringify({status: 'in_progress', jobs}),
  });
  const groups = [
    {runId: 7, keys: ['k1']},
    {runId: 7, keys: ['k2', 'k2-pr']},
  ];
  const jobs = ['go checks'];

  it('returns once every group has a marker, any key of the group counting', () => {
    const fake = harness((args, polls) =>
      args[0] === 'cache' ? {status: 0, stdout: polls >= 2 && args[3] !== 'k2' ? `${args[3]}\n` : ''} : running()
    );
    expect(waitForRun({groups, jobs, ...fake, deadline: 10 * 60_000})).toEqual(['proven', 'proven']);
    expect(fake.cancels()).toEqual([]);
  });

  it('returns when the older run finishes without the markers', () => {
    const fake = harness((args) =>
      args[0] === 'cache' ? {status: 0, stdout: ''} : {status: 0, stdout: JSON.stringify({status: 'completed', jobs: []})}
    );
    expect(waitForRun({groups, jobs, ...fake, deadline: 10 * 60_000})).toEqual(['finished', 'finished']);
  });

  it("stops when the older run fails one of this job's own jobs, and never cancels it", () => {
    const fake = harness((args) =>
      args[0] === 'cache' ? {status: 0, stdout: ''} : running([{name: 'go checks', conclusion: 'failure'}])
    );
    expect(waitForRun({groups, jobs, ...fake, deadline: 10 * 60_000})).toEqual(['failed', 'failed']);
    expect(fake.cancels()).toEqual([]);
  });

  // An amended commit message: the older run's commitlint failed, but its lanes are still worth waiting for.
  it('keeps waiting through a failed job of another lane', () => {
    const fake = harness((args, polls) =>
      args[0] === 'cache'
        ? {status: 0, stdout: polls >= 3 ? `${args[3]}\n` : ''}
        : running([{name: 'commit messages', conclusion: 'failure'}])
    );
    expect(waitForRun({groups, jobs, ...fake, deadline: 10 * 60_000})).toEqual(['proven', 'proven']);
  });

  it('keeps polling through gh errors and gives up at the deadline, polling less often after ten minutes', () => {
    const fake = harness(() => ({status: 1, stdout: ''}));
    expect(waitForRun({groups, jobs, ...fake, deadline: 16 * 60_000})).toEqual(['deadline', 'deadline']);
    expect(fake.now()).toBeLessThanOrEqual(16 * 60_000);
    // One poll per minute up to ten minutes (11 polls), then every three minutes (13, 16): one view each.
    expect(fake.calls.filter((args) => args[1] === 'view').length).toBe(13);
  });
});

// A kept older run's raw-lane step stops once a newer run re-runs the lane itself, never on a lane it waits for.
describe('takenOver', () => {
  const raw = (hashes: Record<string, string>, labels: string[] = []): Decision => ({
    lanes: Object.fromEntries(Object.entries(hashes).map(([lane, hash]) => [lane, {run: true, hash}])),
    labels,
  });
  const ours = raw({'go-static': 'g1', 'go-tools': 't1', 'js-static': 's1'}).lanes;
  const names = ['go-static', 'go-tools'];

  it('takes a lane over when a newer run runs it under another hash', () => {
    const taken = takenOver({ours, newer: [{runId: 9, decision: raw({'go-tools': 't2', 'go-static': 'g1'})}], names});
    expect([...taken]).toEqual([['go-tools', 9]]);
  });

  it('never takes over a lane the newer run runs under our hash, has off by label, or never decided', () => {
    const newer: Older[] = [
      {runId: 8, decision: raw({'go-static': 'g1', 'go-tools': 't1'})},
      {runId: 9, decision: raw({'go-static': 'g2', 'go-tools': 't2'}, ['skip-defaults'])},
      {runId: 10, decision: null},
      {runId: 11, decision: {lanes: {'go-tools': {run: false, hash: 't3'}}, labels: []}},
    ];
    expect(takenOver({ours, newer, names}).size).toBe(0);
  });

  it('counts only the lanes the step proves', () => {
    expect(takenOver({ours, newer: [{runId: 9, decision: raw({'js-static': 's2'})}], names}).size).toBe(0);
  });

  it('names the first newer run that took each lane', () => {
    const newer: Older[] = [
      {runId: 9, decision: raw({'go-static': 'g2'})},
      {runId: 12, decision: raw({'go-static': 'g3', 'go-tools': 't3'})},
    ];
    expect(Object.fromEntries(takenOver({ours, newer, names}))).toEqual({'go-static': 9, 'go-tools': 12});
  });
});

// One listing feeds the gate (older runs) and the watcher (newer runs).
const prEnv = {
  GITHUB_REF: 'refs/pull/42/merge',
  GITHUB_WORKFLOW_REF: 'MionKit/mion/.github/workflows/ci.yml@refs/pull/42/merge',
  GITHUB_REPOSITORY: 'MionKit/mion',
  GITHUB_HEAD_REF: 'feature',
  GITHUB_EVENT_NAME: 'pull_request',
  GITHUB_RUN_ID: '100',
};
const workflowRun = (id: number, extra: Record<string, unknown> = {}) => ({
  id,
  status: 'in_progress',
  conclusion: null,
  head_repository: {full_name: 'MionKit/mion'},
  pull_requests: [{number: 42}],
  ...extra,
});
const fakeGitHub = (runs: unknown[] | null, decisions: Record<number, string> = {}) => {
  const calls: string[][] = [];
  const gh = (args: string[]) => {
    calls.push(args);
    if (args[0] === 'api') return runs ? {status: 0, stdout: JSON.stringify({workflow_runs: runs})} : {status: 1, stdout: ''};
    const content = decisions[Number(args[2])];
    if (content === undefined) return {status: 1, stdout: ''};
    const target = args[args.indexOf('--dir') + 1];
    mkdirSync(target, {recursive: true});
    writeFileSync(path.join(target, 'decision.json'), content);
    return {status: 0, stdout: ''};
  };
  return {gh, calls, downloads: () => calls.filter((args) => args[1] === 'download').map((args) => Number(args[2]))};
};

describe('the run listing', () => {
  let dir: string;
  beforeEach(() => {
    dir = mkdtempSync(path.join(os.tmpdir(), 'run-listing-'));
    vi.spyOn(console, 'log').mockImplementation(() => {});
  });
  afterEach(() => {
    vi.restoreAllMocks();
    rmSync(dir, {recursive: true, force: true});
  });
  const decision = {lanes: {'go-tools': {run: true, hash: 't2'}}, labels: []};

  it("lists this workflow's runs on this branch and event, from this repository and this pull request only", () => {
    const {gh, calls} = fakeGitHub([
      workflowRun(99),
      workflowRun(101, {pull_requests: [{number: 7}]}),
      workflowRun(102, {head_repository: {full_name: 'fork/mion'}}),
    ]);
    expect(listRuns({gh, env: prEnv}).map((run: {id: number}) => run.id)).toEqual([99]);
    expect(calls[0]).toEqual(
      expect.arrayContaining(['repos/MionKit/mion/actions/workflows/ci.yml/runs', 'branch=feature', 'event=pull_request'])
    );
  });

  it('keeps every run of the branch off a pull request', () => {
    const push = {
      ...prEnv,
      GITHUB_REF: 'refs/heads/main',
      GITHUB_HEAD_REF: '',
      GITHUB_REF_NAME: 'main',
      GITHUB_EVENT_NAME: 'push',
    };
    const {gh, calls} = fakeGitHub([workflowRun(99, {pull_requests: []})]);
    expect(listRuns({gh, env: push})).toHaveLength(1);
    expect(calls[0]).toEqual(expect.arrayContaining(['branch=main', 'event=push']));
  });

  it('returns null for a listing it cannot read', () => {
    expect(listRuns({gh: fakeGitHub(null).gh, env: prEnv})).toBeNull();
    expect(listRuns({gh: () => ({status: 0, stdout: 'not json'}), env: prEnv})).toBeNull();
    expect(listRuns({gh: () => ({status: 0, stdout: '{}'}), env: prEnv})).toBeNull();
  });

  it('gives the gate the older active runs, counting an undownloadable or unreadable decision as none', () => {
    const {gh} = fakeGitHub(
      [workflowRun(90), workflowRun(91), workflowRun(92), workflowRun(93, {status: 'completed'}), workflowRun(101)],
      {90: JSON.stringify(decision), 91: '{not json', 93: JSON.stringify(decision)}
    );
    expect(olderRuns({gh, env: prEnv, dir})).toEqual([
      {runId: 90, decision},
      {runId: 91, decision: null},
      {runId: 92, decision: null},
    ]);
  });

  it('warns and gives the gate nothing to keep or cancel when the runs cannot be listed', () => {
    expect(olderRuns({gh: fakeGitHub(null).gh, env: prEnv, dir})).toEqual([]);
    expect(console.log).toHaveBeenCalledWith('::warning::could not list the older runs, so none is kept or cancelled');
  });

  it('gives the watcher the newer runs that were not cancelled', () => {
    const {gh} = fakeGitHub(
      [
        workflowRun(99),
        workflowRun(101),
        workflowRun(102, {status: 'completed', conclusion: 'cancelled'}),
        workflowRun(103, {status: 'completed', conclusion: 'success'}),
      ],
      {101: JSON.stringify(decision), 103: JSON.stringify(decision)}
    );
    expect(newerDecisions({gh, env: prEnv, dir})).toEqual([
      {runId: 101, decision},
      {runId: 103, decision},
    ]);
  });

  it('downloads a decision once across polls, retries one not uploaded yet, and gives up on a finished run without one', () => {
    const runs = [workflowRun(101), workflowRun(102, {status: 'completed', conclusion: 'failure'})];
    const decisions: Record<number, string> = {};
    const {gh, downloads} = fakeGitHub(runs, decisions);
    expect(newerDecisions({gh, env: prEnv, dir})).toEqual([
      {runId: 101, decision: null},
      {runId: 102, decision: null},
    ]);
    decisions[101] = JSON.stringify(decision);
    expect(newerDecisions({gh, env: prEnv, dir})).toEqual([{runId: 101, decision}]);
    newerDecisions({gh, env: prEnv, dir});
    expect(downloads()).toEqual([101, 102, 101]);
  });

  it('gives the watcher nothing when the runs cannot be listed', () => {
    expect(newerDecisions({gh: fakeGitHub(null).gh, env: prEnv, dir})).toEqual([]);
  });
});

// Real child processes: a `pid` file names what the command started, so a test can tell it is gone.
const gone = async (pid: number) => {
  for (let attempt = 0; attempt < 50; attempt++) {
    try {
      process.kill(pid, 0);
    } catch {
      return true;
    }
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  return false;
};
// The file exists before its id lands: an empty read is 0, and `kill(0, 0)` reaches this test's own group.
const waitForPid = async (file: string) => {
  for (let attempt = 0; attempt < 100; attempt++) {
    let pid = 0;
    try {
      pid = Number(readFileSync(file, 'utf8'));
    } catch {
      // Not created yet.
    }
    if (pid > 0) return pid;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error(`${file} never named a process`);
};
// Its grandchild ignores SIGTERM, so only the group SIGKILL can stop it.
const stubbornCommand = (pidFile: string) => {
  const grandchild = `process.on('SIGTERM', () => {}); require('fs').writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); setTimeout(() => {}, 60000)`;
  const child = `require('child_process').spawn(process.execPath, ['-e', ${JSON.stringify(grandchild)}], {stdio: 'inherit'}); setTimeout(() => {}, 60000)`;
  return [process.execPath, '-e', child];
};

describe('watchStep', () => {
  let dir: string;
  beforeEach(() => {
    dir = mkdtempSync(path.join(os.tmpdir(), 'watch-step-'));
  });
  afterEach(() => rmSync(dir, {recursive: true, force: true}));
  const node = (code: string) => [process.execPath, '-e', code];
  const taken = new Map([['go-tools', 9]]);

  it('waits past an empty pid file for the id the process writes into it', async () => {
    const pidFile = path.join(dir, 'pid');
    writeFileSync(pidFile, '');
    setTimeout(() => writeFileSync(pidFile, '4242'), 100);
    expect(await waitForPid(pidFile)).toBe(4242);
  });

  it('passes the command exit code through when nothing takes its lanes over', async () => {
    const result = await watchStep({command: node('process.exit(3)'), names: ['go-tools'], check: () => new Map(), pollMs: 5});
    expect(result).toEqual({code: 3, signal: null, taken: null});
  });

  it('stops the command and everything it started once every lane is taken over, even what ignores SIGTERM', async () => {
    const pidFile = path.join(dir, 'pid');
    let ready = false;
    const pending = watchStep({
      command: stubbornCommand(pidFile),
      names: ['go-tools'],
      check: () => (ready ? taken : new Map()),
      pollMs: 20,
    });
    const grandchild = await waitForPid(pidFile);
    ready = true;
    expect((await pending).taken).toBe(taken);
    expect(await gone(grandchild)).toBe(true);
  });

  it('keeps running while only some lanes are taken over, or the check throws', async () => {
    let polls = 0;
    const result = await watchStep({
      command: node('setTimeout(() => process.exit(0), 400)'),
      names: ['go-static', 'go-tools'],
      check: () => {
        polls += 1;
        if (polls % 2) throw new Error('gh down');
        return taken;
      },
      pollMs: 20,
    });
    expect(result).toEqual({code: 0, signal: null, taken: null});
    expect(polls).toBeGreaterThan(2);
  });

  it('never polls without a check, and reports a command that cannot start', async () => {
    expect(await watchStep({command: ['no-such-command-here'], names: ['go-tools'], check: null, pollMs: 5})).toMatchObject({
      code: 127,
    });
  });
});

describe('the supersede CLI', () => {
  let dir: string;
  const env = {...process.env};
  const file = (name: string, content?: unknown) => {
    const at = path.join(dir, name);
    if (content !== undefined) writeFileSync(at, typeof content === 'string' ? content : JSON.stringify(content));
    return at;
  };
  const githubEnv = () => ({
    ...prEnv,
    GITHUB_OUTPUT: file('output', ''),
    GITHUB_STEP_SUMMARY: file('summary', ''),
    GITHUB_ENV: file('env', ''),
    RUNNER_TEMP: dir,
  });
  beforeEach(() => {
    dir = mkdtempSync(path.join(os.tmpdir(), 'supersede-'));
    vi.spyOn(console, 'log').mockImplementation(() => {});
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });
  afterEach(() => {
    process.env = {...env};
    process.exitCode = 0;
    vi.restoreAllMocks();
    rmSync(dir, {recursive: true, force: true});
  });

  // The cancel step reads `cancel=` and nothing else: a typo there means no older run is ever cancelled.
  it('plans from the listed older runs, writing our lanes with their waits to --out and the runs to cancel as `cancel=`', () => {
    const {gh} = fakeGitHub([workflowRun(4), workflowRun(5), workflowRun(6), workflowRun(101)], {
      4: JSON.stringify(ci({js: 'old'})),
      5: JSON.stringify(ci()),
    });
    const ghEnv = githubEnv();
    const args = [
      '--plan',
      '--decision',
      file('ours.json', ci()),
      '--older-dir',
      path.join(dir, 'older'),
      '--out',
      file('final.json'),
      '--github',
    ];
    main(args, {gh, env: ghEnv});
    expect(JSON.parse(readFileSync(file('final.json'), 'utf8')).go).toMatchObject({deferredTo: 5});
    expect(readFileSync(ghEnv.GITHUB_OUTPUT, 'utf8')).toBe('cancel=4 6\n');
    expect(readFileSync(ghEnv.GITHUB_STEP_SUMMARY, 'utf8')).toContain(
      '| 5 | keep | go.1, go.2, go.3, js-fuzz.sweep, js-fuzz.lanes, js |'
    );
  });

  it('cancels nothing when the older runs cannot be listed', () => {
    const ghEnv = githubEnv();
    main(
      [
        '--plan',
        '--decision',
        file('ours.json', ci()),
        '--older-dir',
        path.join(dir, 'older'),
        '--out',
        file('final.json'),
        '--github',
      ],
      {
        gh: fakeGitHub(null).gh,
        env: ghEnv,
      }
    );
    expect(readFileSync(ghEnv.GITHUB_OUTPUT, 'utf8')).toBe('cancel=\n');
  });

  it('returns at once from --wait when nothing waits, without calling gh', () => {
    const {gh, calls} = fakeGitHub([]);
    main(['--wait', '--decision', file('lanes.json', ci().lanes), '--lanes', 'go', 'js', '--jobs', 'x', '--timeout', '60'], {gh});
    expect(console.log).toHaveBeenCalledWith('no lane of go js waits on an older run');
    expect(calls).toEqual([]);
  });

  it('skips a watched step whose lanes a newer run already took over', async () => {
    await main(['--watch', 'go-tools', '--', process.execPath, '-e', 'process.exit(5)'], {
      env: {...prEnv, MION_TAKEN_OVER: 'go-static go-tools'},
    });
    expect(console.log).toHaveBeenCalledWith('skipped: a newer run re-runs go-tools');
    expect(process.exitCode ?? 0).toBe(0);
  });

  it('runs a watched step as is off a pull request, exit code included', async () => {
    const {gh, calls} = fakeGitHub([]);
    await main(['--watch', 'go-tools', '--', process.execPath, '-e', 'process.exit(5)'], {
      gh,
      env: {...prEnv, GITHUB_EVENT_NAME: 'push'},
      pollMs: 5,
    });
    expect(process.exitCode).toBe(5);
    expect(calls).toEqual([]);
  });

  // The save steps read MION_TAKEN_OVER, so a missing line would save a marker for work that never finished.
  it('stops a step a newer run took over, exits 0, and records the lane for the steps below', async () => {
    const newer = {lanes: {'go-tools': {run: true, hash: 't2'}}, labels: []};
    const {gh} = fakeGitHub([workflowRun(101)], {101: JSON.stringify(newer)});
    const ghEnv = {
      ...githubEnv(),
      MION_LANES: JSON.stringify({'go-static': {run: true, hash: 'g1'}, 'go-tools': {run: true, hash: 't1'}}),
      MION_TAKEN_OVER: 'go-static',
    };
    await main(['--watch', 'go-tools', '--', process.execPath, '-e', 'setTimeout(() => process.exit(4), 60000)'], {
      gh,
      env: ghEnv,
      pollMs: 20,
    });
    expect(process.exitCode ?? 0).toBe(0);
    expect(readFileSync(ghEnv.GITHUB_ENV, 'utf8')).toBe('MION_TAKEN_OVER=go-static go-tools\n');
    expect(readFileSync(ghEnv.GITHUB_STEP_SUMMARY, 'utf8')).toBe(
      'stopped: newer run 101 re-runs go-tools, so this run saves no marker for it\n'
    );
  });

  // A cancelled job signals the step; the command sits in its own process group, so only the forward stops it.
  it('forwards a signal sent to the step to the whole command', async () => {
    const pidFile = path.join(dir, 'pid');
    const command = [
      process.execPath,
      '-e',
      `require('fs').writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); setTimeout(() => {}, 60000)`,
    ];
    const watcher = spawn(
      process.execPath,
      [path.resolve(__dirname, '../../../scripts/ci/supersede.mjs'), '--watch', 'go-tools', '--', ...command],
      {
        env: {...process.env, GITHUB_EVENT_NAME: 'push'},
        stdio: 'ignore',
      }
    );
    const exited = new Promise<number | null>((resolve) => watcher.on('exit', (code) => resolve(code)));
    const commandPid = await waitForPid(pidFile);
    watcher.kill('SIGTERM');
    expect(await exited).toBe(1);
    expect(await gone(commandPid)).toBe(true);
  });
});

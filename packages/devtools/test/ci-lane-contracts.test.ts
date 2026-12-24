// Contract tests for the CONTENT gate that decides which CI lanes run.
//
// The gate is easy to half-wire, and every half-wiring fails SILENTLY in the
// direction that costs coverage rather than time: a lane whose job never saves a
// green marker just re-runs forever (merely wasteful), but a lane gated on a
// marker some OTHER job writes, or saved by a job that was skipped, reports green
// having proved nothing. GitHub counts a skipped check as success, so nothing
// downstream would notice.
//
// These pin the three halves to each other: the lane table in scripts/ci/lanes.mjs,
// the `if:` that consults it, and the save step that writes the marker.
import {spawnSync} from 'node:child_process';
import {globSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {describe, expect, it, vi} from 'vitest';
import {
  LANES,
  FEEDS_NOTHING,
  candidateKeys,
  decide,
  greenKey,
  itemFeeds,
  laneHashes,
  laneLive,
  main as lanesMain,
  matches,
  refAndBaseHashes,
  unclassified,
  // @ts-expect-error — a plain .mjs repo script, no types.
} from '../../../scripts/ci/lanes.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {SWEEPS} from '../../../scripts/ci/check-tree.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {readProjects} from '../../../scripts/core/test-batches.mjs';

const REPO_ROOT = path.resolve(__dirname, '../../..');
const read = (rel: string): string => readFileSync(path.join(REPO_ROOT, rel), 'utf8');
const WORKFLOWS = {
  'ci.yml': ['go', 'js-fuzz', 'go-tools', 'go-static', 'js', 'js-static', 'scriptc', 'behaviour', 'smoke'],
  'pr-heavy.yml': ['website', 'bench', 'e2e'],
  'drizzle-e2e.yml': ['drizzle'],
} as const;

describe('the lane table', () => {
  it('classifies every tracked path, so nothing silently buys a skip', () => {
    const tracked = laneHashes('HEAD');
    expect(tracked.unknown, `classify these in scripts/ci/lanes.mjs: ${tracked.unknown.join(', ')}`).toEqual([]);
  });

  it('leaves the docs and agent trees feeding nothing, which is the whole point', () => {
    for (const dir of ['docs/', '.agents/', '.claude/', '.codex/', 'AGENTS.md', 'CLAUDE.md'])
      expect(FEEDS_NOTHING).toContain(dir);
    for (const lane of Object.values(LANES) as {paths: string[]}[]) {
      for (const ignored of FEEDS_NOTHING) expect(lane.paths, `${ignored} must feed no lane`).not.toContain(ignored);
    }
  });

  // A docs-only PR must still run check-code-imports: it alone fails a dangling <code-import> instead of rendering it.
  it('feeds the docs content and the examples into the js-static lane that checks them', () => {
    for (const fed of ['container/', 'packages/']) expect(LANES['js-static'].paths).toContain(fed);
  });

  it('skips instruction changes in tokens lanes while raw lanes keep checking scoped Markdown', () => {
    const source = {objectname: 'source', path: 'packages/run-types/src/a.ts'};
    const scopes = [
      '',
      'packages/run-types/src/builders/',
      'packages/devtools/',
      'ts-go-runtypes/',
      'container/website/',
      'new-scope/',
    ];
    const instructions = scopes.map((scope) => ({objectname: 'old', path: `${scope}CLAUDE.md`}));
    const renamed = scopes.map((scope) => ({objectname: 'new', path: `${scope}AGENTS.md`}));
    const config = ['.agents/skills/a/SKILL.md', '.claude/settings.json', '.codex/config.toml'].map((path) => ({
      objectname: 'agent',
      path,
    }));
    for (const mode of ['t', 'r']) {
      const digests = {mode, byKey: new Map()};
      const base = laneHashes(undefined, {entries: [source], digests});
      for (const entries of [
        [source, ...instructions],
        [source, ...renamed, ...config],
      ]) {
        const head = laneHashes(undefined, {entries, digests});
        expect(head.unknown).toEqual([]);
        const tokenLanes = Object.entries(LANES)
          .filter(([, lane]) => (lane as {hash: string}).hash === 'tokens')
          .map(([name]) => name);
        for (const name of tokenLanes) {
          expect(head.hashes[name]).toBe(base.hashes[name]);
          for (const item of Object.keys(LANES[name].items ?? {}))
            expect(head.hashes[`${name}.${item}`]).toBe(base.hashes[`${name}.${item}`]);
        }
        expect(head.hashes['js-static']).not.toBe(base.hashes['js-static']);
        expect(head.hashes['go-static']).not.toBe(base.hashes['go-static']);
        expect(head.hashes['go-tools']).not.toBe(base.hashes['go-tools']);
        for (const verdict of Object.values(decide(tokenLanes, {hashes: head.hashes, baseHashes: base.hashes}))) {
          expect((verdict as {run: boolean}).run).toBe(false);
        }
      }
      // Instruction names must not hide actual configuration, fixtures or an unknown input.
      for (const path of ['package.json', '.gitignore', 'packages/x/testdata/AGENTS.md.txt', 'new-scope/AGENTS.md.js']) {
        const changed = laneHashes(undefined, {entries: [source, {objectname: 'changed', path}], digests});
        expect(changed.hashes.js, path).not.toBe(base.hashes.js);
      }
    }
  });

  // The two trees read into each other: derive each direction from its reader, so neither rots into a silent skip.
  it('feeds every tsconfig the root typecheck compiles into the js-static lane', () => {
    const typecheck = JSON.parse(read('package.json')).scripts.typecheck as string;
    const projects = [...typecheck.matchAll(/tsc -p (\S+)/g)].map((match) => match[1]);
    expect(projects.length).toBeGreaterThan(2);
    for (const project of projects) {
      expect(
        matches(project, LANES['js-static'].paths),
        `${project} is typechecked by js-static but feeds no js-static path`
      ).toBe(true);
    }
  });

  // Every repo path a Go test reads goes through testfixtures repoLinks (pinned by its own Go test).
  it('feeds every repo path the Go suites read into the go lane', () => {
    const links = /var repoLinks = \[\]string\{\n([\s\S]*?)\n\}/.exec(read('ts-go-runtypes/pkg/testfixtures/repo.go'))?.[1] ?? '';
    const linked = [...links.matchAll(/"([^"]+)"/g)].map((match) => match[1]);
    expect(linked).toEqual(expect.arrayContaining(['packages/run-types', 'packages/core', 'version.json']));
    for (const path of linked)
      expect(
        matches(`${path}${path.includes('.') ? '' : '/'}`, LANES.go.paths),
        `${path} is read by the Go suites but feeds no go lane path`
      ).toBe(true);
  });

  it('gives each lane its own hash unless the two read the same inputs', () => {
    const {hashes} = laneHashes('HEAD');
    // js and scriptc share one input set with separate markers; every other lane must differ.
    expect(hashes.js).toBe(hashes.scriptc);
    expect(hashes['js-fuzz']).not.toBe(hashes.js);
    const distinct = new Set(
      Object.entries(hashes)
        .filter(([name]) => name in LANES && name !== 'scriptc')
        .map(([, hash]) => hash)
    );
    expect(distinct.size).toBe(Object.keys(LANES).length - 1);
  });

  // None of these reaches a binary the other lanes run, so only the lanes that run Go itself re-run.
  it('keeps Go tests, testdata and the generators out of every lane that only runs the binaries', () => {
    for (const path of [
      'ts-go-runtypes/pkg/reflection/kind_test.go',
      'ts-go-runtypes/pkg/cachegen/testdata/golden.json',
      'ts-go-runtypes/cmd/gen-ts-constants/main.go',
    ]) {
      for (const [name, lane] of Object.entries(LANES) as [string, {paths: unknown[]}][]) {
        expect(matches(path, lane.paths), `${name} reads ${path}`).toBe(['go', 'go-tools', 'go-static'].includes(name));
      }
    }
    for (const path of [
      'ts-go-runtypes/pkg/reflection/kind.go',
      'ts-go-runtypes/cmd/mion/main.go',
      'ts-go-runtypes/third_party/tsgolint',
    ]) {
      for (const [name, lane] of Object.entries(LANES) as [string, {paths: unknown[]}][]) {
        expect(matches(path, lane.paths), `${name} misses ${path}`).toBe(true);
      }
    }
  });

  // A change re-runs exactly the items that read it.
  it("feeds each item its own paths and the shared ones, never a sibling's", () => {
    const feeds = (lane: string, path: string): string[] =>
      Object.keys(LANES[lane].items).filter((item) => itemFeeds(LANES[lane], item, path));
    expect(feeds('drizzle', 'packages/drizzle-orm-pg-core/src/columns.ts')).toEqual(['pg']);
    expect(feeds('drizzle', 'packages/drizzle-orm-sqlite-core/src/columns.ts')).toEqual(['sqlite', 'd1', 'durable']);
    expect(feeds('drizzle', 'container/drizzle-e2e/cloudflare/Containerfile')).toEqual(['d1', 'durable']);
    expect(feeds('drizzle', 'packages/drizzle-orm/src/table.ts')).toEqual(['pg', 'mysql', 'sqlite', 'd1', 'durable']);
    expect(feeds('bench', 'packages/core/src/errors.ts')).toEqual(['mion', 'mion-scriptc']);
    expect(feeds('bench', 'ts-go-runtypes/pkg/reflection/kind.go')).toEqual(['mion', 'mion-scriptc']);
    expect(feeds('bench', 'container/benchmarks/scriptc/harness.ts')).toEqual(['mion-scriptc']);
    expect(feeds('bench', 'container/benchmarks/competitors/zod/cases.ts')).toEqual(['zod']);
    expect(feeds('bench', 'container/benchmarks/shared/cases/objects.ts')).toEqual([
      'mion',
      'mion-scriptc',
      'zod',
      'typebox',
      'ajv',
      'typia',
    ]);
    expect(feeds('e2e', 'container/pre-publish-e2e/host-smoke/src/main.ts')).toEqual(['host-smoke']);
    expect(feeds('e2e', 'packages/core/src/errors.ts')).toEqual(['matrix', 'mion', 'host-smoke']);
    expect(feeds('smoke', 'container/benchmarks/competitors/ajv/cases.ts')).toEqual(['bench']);
    expect(feeds('smoke', 'container/website/site-layers/shared/app/components/content/ServerBenchBars.vue')).toEqual([
      'website',
    ]);
    expect(feeds('smoke', 'container/website/content/index.md')).toEqual([]);
    // `bench smoke` builds the mion competitor with our packages, so a package edit re-runs it too.
    expect(feeds('smoke', 'packages/core/src/errors.ts')).toEqual(['website', 'bench']);
    // `website check` builds the playground assets with these scripts.
    expect(feeds('smoke', 'scripts/website/playground-overlay.mjs')).toEqual(['website']);
  });

  // A shard item claims no path: every input of its lane feeds every shard, so each shard hashes the whole lane.
  it('feeds every Go, fuzz and scriptc shard every input of its lane, and each shard hashes the lane', () => {
    const {hashes} = laneHashes('HEAD');
    for (const lane of ['go', 'js-fuzz', 'scriptc']) {
      const items = Object.keys(LANES[lane].items);
      for (const path of ['ts-go-runtypes/pkg/reflection/kind.go', 'packages/run-types/src/index.ts', 'pnpm-lock.yaml']) {
        expect(
          items.filter((item) => itemFeeds(LANES[lane], item, path)),
          `${lane} ${path}`
        ).toEqual(items);
      }
      for (const item of items) expect(hashes[`${lane}.${item}`], `${lane}.${item}`).toBe(hashes[lane]);
    }
    // The shard script decides what each Go runner runs, so editing it re-runs the suite.
    expect(matches('scripts/ci/go-shard.mjs', LANES.go.paths)).toBe(true);
  });

  it('runs only the Go shards not yet proven', () => {
    const hashes = {go: 'g', 'go.1': 'g', 'go.2': 'g', 'go.3': 'g'};
    const one = decide(['go'], {hashes, greenKeys: [greenKey('go.1', 'g'), greenKey('go.3', 'g')]}).go;
    expect(one.runItems).toEqual(['2']);
    expect(decide(['go'], {hashes, greenKeys: [greenKey('go', 'g')]}).go.run).toBe(false);
  });

  it('keeps page text and CSS out of the website lanes, and every other website file in', () => {
    const textAndStyle = [
      'container/website/content/01.rpc/01.intro.md',
      'container/website/content/01.rpc/_dir.yml',
      'container/website/site-layers/shared/app/assets/css/shared.css',
      'container/website/site-layers/shared/sites/rpc/theme.css',
    ];
    const siteCode = [
      'container/website/site-layers/shared/app/components/content/ServerBenchBars.vue',
      'container/website/site-layers/shared/app/plugins/theme.ts',
      'container/website/nuxt.config.ts',
      'container/website/site-layers/shared/content.config.ts',
      'container/website/_deps/package.json',
      'container/website/Containerfile',
      'container/website/site-layers/mion-io/public/_redirects',
      'website.config.json',
    ];
    const readers = (path: string): string[] => [
      ...['smoke', 'website'].filter((lane) => matches(path, LANES[lane].paths)),
      ...(itemFeeds(LANES.smoke, 'website', path) ? ['smoke.website'] : []),
    ];
    for (const path of textAndStyle) expect(readers(path), path).toEqual([]);
    for (const path of siteCode) expect(readers(path), path).toEqual(['smoke', 'website', 'smoke.website']);
    // Still read by js-static, so the code-import check keeps covering the pages.
    for (const path of textAndStyle) expect(matches(path, LANES['js-static'].paths), path).toBe(true);
  });

  // Only js-static's checks read page text (code imports, contracts, the link test), so a page edit runs nothing else.
  it('feeds page text to js-static only, and website code to every JS lane', () => {
    const ciLanes = WORKFLOWS['ci.yml'].filter((lane) => lane !== 'smoke');
    const readersOf = (path: string): string[] => ciLanes.filter((lane) => matches(path, LANES[lane].paths));
    for (const page of ['container/website/content/01.rpc/01.intro.md', 'container/website/content/01.rpc/_dir.yml'])
      expect(readersOf(page), page).toEqual(['js-static']);
    for (const code of [
      'container/website/site-layers/mion-io/app/playground/index.ts',
      'container/benchmarks/shared/cases/objects.ts',
    ])
      expect(readersOf(code), code).toEqual(['go-tools', 'js', 'js-static', 'scriptc']);
  });

  it('skips js-fuzz lanes on PRs unless fuzz/oracle files changed, and runs it on main', () => {
    const hashes = {
      'js-fuzz': 'f-new',
      'js-fuzz.sweep': 'f-new',
      'js-fuzz.lanes': 'f-new',
      'js-fuzz.lanes#pr': 'o-same',
    };
    const baseHashes = {
      'js-fuzz': 'f-old',
      'js-fuzz.sweep': 'f-old',
      'js-fuzz.lanes': 'f-old',
      'js-fuzz.lanes#pr': 'o-same',
    };
    // PR without oracle/fuzz changes: runs sweep only.
    expect(decide(['js-fuzz'], {hashes, pr: true, baseHashes})['js-fuzz'].runItems).toEqual(['sweep']);
    // PR with oracle/fuzz changes: runs both sweep and lanes.
    expect(
      decide(['js-fuzz'], {hashes: {...hashes, 'js-fuzz.lanes#pr': 'o-new'}, pr: true, baseHashes})['js-fuzz'].runItems
    ).toEqual(['sweep', 'lanes']);
    // Push to main after PR proved sweep: skips sweep and runs lanes.
    expect(decide(['js-fuzz'], {hashes, pr: false, greenKeys: [greenKey('js-fuzz.sweep', 'f-new')]})['js-fuzz'].runItems).toEqual(
      ['lanes']
    );
  });

  it('runs only the unproven items, and skips them all on the lane marker', () => {
    const hashes = {
      drizzle: 'lane',
      'drizzle.pg': 'p',
      'drizzle.mysql': 'm',
      'drizzle.sqlite': 's',
      'drizzle.d1': 'd',
      'drizzle.durable': 'u',
    };
    const none = decide(['drizzle'], {hashes}).drizzle;
    expect(none.run).toBe(true);
    expect(none.runItems).toEqual(['pg', 'mysql', 'sqlite', 'd1', 'durable']);
    const someGreen = decide(['drizzle'], {
      hashes,
      greenKeys: [greenKey('drizzle.pg', 'p'), greenKey('drizzle.d1', 'd')],
    }).drizzle;
    expect(someGreen.runItems).toEqual(['mysql', 'sqlite', 'durable']);
    expect(someGreen.items.pg).toEqual({run: false, hash: 'p'});
    // An item marker at an OLD hash proves nothing.
    expect(decide(['drizzle'], {hashes, greenKeys: [greenKey('drizzle.pg', 'old')]}).drizzle.items.pg.run).toBe(true);
    const laneGreen = decide(['drizzle'], {hashes, greenKeys: [greenKey('drizzle', 'lane')]}).drizzle;
    expect(laneGreen.run).toBe(false);
    expect(laneGreen.runItems).toEqual([]);
    const allItems = ['pg', 'mysql', 'sqlite', 'd1', 'durable'].map((item) =>
      greenKey(`drizzle.${item}`, hashes[`drizzle.${item}` as keyof typeof hashes])
    );
    expect(decide(['drizzle'], {hashes, greenKeys: allItems}).drizzle.run).toBe(false);
    expect(candidateKeys(['drizzle'], {hashes})).toEqual([greenKey('drizzle', 'lane'), ...allItems]);
  });

  // Exact keys, so a marker can never fall off the end of a long cache listing.
  it('names the exact marker keys decide reads, with the PR proof only on a pull request', () => {
    const hashes = {js: 'abc', 'go-static': 'def'};
    expect(candidateKeys(['js', 'go-static'], {hashes})).toEqual([greenKey('js', 'abc'), greenKey('go-static', 'def')]);
    expect(candidateKeys(['js'], {hashes, pr: true})).toEqual([greenKey('js', 'abc'), greenKey('js-pr', 'abc')]);
  });

  it('is fail-safe: an unclassified path joins every lane, and an unknown marker list runs everything', () => {
    expect(unclassified(['brand-new-dir/thing.ts'])).toEqual(['brand-new-dir/thing.ts']);
    const hashes = {js: 'abc'};
    expect(decide(['js'], {hashes, greenKeys: []}).js.run).toBe(true);
    expect(decide(['js'], {hashes, greenKeys: [greenKey('js', 'abc')]}).js.run).toBe(false);
    expect(decide(['js'], {hashes, greenKeys: [greenKey('js', 'def')]}).js.run).toBe(true);
  });

  // A PR's partial run must never let the push to main skip the full suite.
  it('a partial js-pr marker skips a pull request only, never a push', () => {
    const hashes = {js: 'abc'};
    const greenKeys = [greenKey('js-pr', 'abc')];
    expect(decide(['js'], {hashes, greenKeys, pr: true}).js.run).toBe(false);
    expect(decide(['js'], {hashes, greenKeys}).js.run).toBe(true);
    expect(decide(['js'], {hashes, greenKeys: [greenKey('js-pr', 'def')], pr: true}).js.run).toBe(true);
  });

  // A docs-only pull request merged onto an unproven main must not re-run the code lanes.
  it('skips a lane whose inputs equal the pull request base, items included, and runs the rest', () => {
    const hashes = {js: 'new', go: 'same', drizzle: 'same', 'drizzle.pg': 'same-pg', 'drizzle.mysql': 'new-mysql'};
    const baseHashes = {js: 'old', go: 'same', drizzle: 'same', 'drizzle.pg': 'same-pg', 'drizzle.mysql': 'old-mysql'};
    const lanes = decide(['js', 'go'], {hashes, baseHashes, pr: true});
    expect(lanes.js.run).toBe(true);
    expect(lanes.go.run).toBe(false);
    expect(decide(['go'], {hashes}).go.run).toBe(true);
    const drizzle = decide(['drizzle'], {hashes: {...hashes, drizzle: 'changed'}, baseHashes, pr: true}).drizzle;
    expect(drizzle.items.pg.run).toBe(false);
    expect(drizzle.items.mysql.run).toBe(true);
    expect(decide(['drizzle'], {hashes, baseHashes, pr: true}).drizzle.runItems).toEqual([]);
  });

  it('hashes a docs-only change identically to its base for every lane, and a source change differently', () => {
    const repo = mkdtempSync(path.join(os.tmpdir(), 'lanes-base-'));
    const git = (...args: string[]) =>
      spawnSync('git', ['-c', 'user.email=a@b.c', '-c', 'user.name=t', ...args], {cwd: repo, encoding: 'utf8'});
    try {
      git('init', '-q');
      mkdirSync(path.join(repo, 'docs/notes'), {recursive: true});
      mkdirSync(path.join(repo, 'packages/x'), {recursive: true});
      writeFileSync(path.join(repo, 'docs/notes/a.md'), 'a');
      writeFileSync(path.join(repo, 'packages/x/a.ts'), 'a');
      git('add', '.');
      git('commit', '-qm', 'base');
      writeFileSync(path.join(repo, 'docs/notes/a.md'), 'b');
      writeFileSync(path.join(repo, 'AGENTS.md'), 'b');
      for (const file of ['.agents/skills/example/SKILL.md', '.claude/settings.json', '.codex/config.toml']) {
        mkdirSync(path.dirname(path.join(repo, file)), {recursive: true});
        writeFileSync(path.join(repo, file), 'agent configuration');
      }
      git('add', '.');
      git('commit', '-qm', 'docs');
      writeFileSync(path.join(repo, 'packages/x/a.ts'), 'b');
      git('add', '.');
      git('commit', '-qm', 'src');
      const base = laneHashes('HEAD~2', {cwd: repo}).hashes;
      expect(laneHashes('HEAD~1', {cwd: repo}).hashes).toEqual(base);
      const changed = laneHashes('HEAD', {cwd: repo}).hashes;
      expect(changed.js).not.toBe(base.js);
      expect(changed.go).toBe(base.go);
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });
});

describe('the behaviour lane compares a pull request with its base', () => {
  const hashes = {behaviour: 'pair'};

  it('never runs on a push, and runs on a pull request until the pair is proven', () => {
    expect(decide(['behaviour'], {hashes}).behaviour.run).toBe(false);
    expect(decide(['behaviour'], {hashes, pr: true, baseHashes: {behaviour: 'other'}}).behaviour.run).toBe(true);
    expect(decide(['behaviour'], {hashes, pr: true, baseHashes: hashes}).behaviour.run).toBe(false);
    const greenKeys = [greenKey('behaviour', 'pair')];
    expect(decide(['behaviour'], {hashes, greenKeys, pr: true}).behaviour.run).toBe(false);
  });

  // Reverting a merged change brings back a head that was proven once, against an older base.
  it('hashes the pair, so a marker never proves the same head against another base', () => {
    const repo = mkdtempSync(path.join(os.tmpdir(), 'lanes-pair-'));
    const git = (...args: string[]) =>
      spawnSync('git', ['-c', 'user.email=a@b.c', '-c', 'user.name=t', ...args], {cwd: repo, encoding: 'utf8'});
    const commit = (text: string) => {
      mkdirSync(path.join(repo, 'ts-go-runtypes/pkg'), {recursive: true});
      writeFileSync(path.join(repo, 'ts-go-runtypes/pkg/a.go'), text);
      git('add', '.');
      git('commit', '-qm', text);
    };
    try {
      git('init', '-q');
      for (const text of ['first', 'second', 'third', 'second']) commit(text);
      const pair = (ref: string, base: string) => refAndBaseHashes(ref, base, {cwd: repo});
      const proven = pair('HEAD~2', 'HEAD~3');
      const revert = pair('HEAD', 'HEAD~1');
      expect(revert.hashes.go).toBe(proven.hashes.go);
      expect(revert.hashes.behaviour).not.toBe(proven.hashes.behaviour);
      const same = pair('HEAD', 'HEAD~2');
      expect(same.hashes.behaviour).toBe(same.baseHashes.behaviour);
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });

  it('looks its marker up with the base, which its hash needs', () => {
    expect(read('.github/actions/ci-lanes/action.yml')).toContain('--candidates $LANES $PR_FLAG $BASE_FLAG');
  });

  it('with the behaviour-change label, lists every difference, passes and saves no marker', () => {
    const job = jobOf(read('.github/workflows/ci.yml'), 'behaviour');
    expect(job).toContain("MION_ACCEPTED: ${{ contains(fromJSON(needs.lanes.outputs.labels), 'behaviour-change') }}");
    expect(job).toContain("${{ env.MION_ACCEPTED == 'true' && '--accept-differences' || '' }}");
    expect(job).toContain('--summary "$GITHUB_STEP_SUMMARY"');
    const save = job.slice(job.indexOf('- name: Record the behaviour check as green'));
    expect(save).toContain("if: success() && env.MION_ACCEPTED != 'true'");
  });
});

describe('js-suite and js-serial — the passed test lists', () => {
  const ci = read('.github/workflows/ci.yml');

  it('keeps a few of each list on main, where every pull request restores from', async () => {
    // @ts-expect-error plain ESM dev script, no types
    const {KEEP_ON_MAIN} = await import('../../../scripts/ci/cache-cleanup.mjs');
    expect(KEEP_ON_MAIN['mion-vitest-passed-']).toBeGreaterThan(0);
    expect(KEEP_ON_MAIN['mion-vitest-serial-passed-']).toBeGreaterThan(0);
  });

  // Vitest runs a `maxWorkers: 1` project one file at a time after every other file, hence js-serial beside the suite.
  it('splits off exactly the projects whose config sets maxWorkers: 1', () => {
    const oneWorker = (readProjects(REPO_ROOT) as {name: string; configPath: string}[])
      .filter((project) => /^\s*maxWorkers: 1,$/m.test(read(project.configPath)))
      .map((project) => project.name)
      .sort();
    expect(oneWorker.length).toBeGreaterThan(0);
    const named = (body: string, flag: string) =>
      commandsOf(body).map((line) => [...line.matchAll(new RegExp(`${flag} (\\S+)`, 'g'))].map((match) => match[1]).sort());
    const suiteRuns = named(jobOf(ci, 'js-suite'), '--skip-project');
    const serialRuns = named(jobOf(ci, 'js-serial'), '--project');
    expect(suiteRuns.length).toBeGreaterThan(0);
    expect(serialRuns.length).toBeGreaterThan(0);
    for (const names of suiteRuns) expect(names).toEqual(oneWorker);
    for (const names of serialRuns) expect(names).toEqual(oneWorker);
  });
});

describe('the gate job stands on its own', () => {
  const action = read('.github/actions/ci-lanes/action.yml');

  it('turns off the package-manager cache and never runs pnpm', () => {
    expect(action).toContain('package-manager-cache: false');
    const steps = action.slice(action.indexOf('runs:'));
    expect(steps, 'the gate job has no pnpm').not.toMatch(/run:.*\bpnpm\b/);
    for (const file of Object.keys(WORKFLOWS)) {
      const workflow = read(`.github/workflows/${file}`);
      const gate = workflow.slice(workflow.indexOf('\n  lanes:'), workflow.indexOf('\n\n  ', workflow.indexOf('\n  lanes:')));
      expect(gate, `${file}'s gate job has no pnpm`).not.toMatch(/run:.*\bpnpm\b/);
    }
  });
});

describe('the whole-tree sweeps run ungated', () => {
  const ci = read('.github/workflows/ci.yml');
  const start = ci.indexOf('\n  lanes:');
  const gate = ci.slice(start, start + 1 + ci.slice(start + 1).search(/\n {2}[\w-]+:\n/));

  it('runs check-tree in the gate job, which has no `if:` of its own', () => {
    expect(gate).toContain('run: node scripts/ci/check-tree.mjs');
    expect(gate, 'the gate job must never be conditional').not.toMatch(/^    if:/m);
    expect((SWEEPS as {name: string}[]).length).toBeGreaterThanOrEqual(4);
    for (const sweep of SWEEPS as {name: string; run: () => string[]}[]) expect(typeof sweep.run).toBe('function');
  });
});

describe('every workflow gates on the lanes it declares', () => {
  for (const [file, lanes] of Object.entries(WORKFLOWS)) {
    const workflow = read(`.github/workflows/${file}`);
    const declared = /uses: \.\/\.github\/actions\/ci-lanes\n\s+with:\n\s+lanes: (.+)/.exec(workflow)?.[1].trim().split(/\s+/);

    it(`${file} asks the gate for exactly the lanes it uses`, () => {
      expect(declared).toEqual([...lanes]);
      for (const lane of lanes) expect(Object.keys(LANES)).toContain(lane);
    });

    it(`${file} records each lane green with that lane's own hash`, () => {
      for (const lane of lanes) {
        const hash = lane.includes('-')
          ? `fromJSON(needs.lanes.outputs.lanes)['${lane}'].hash`
          : `fromJSON(needs.lanes.outputs.lanes).${lane}.hash`;
        expect(workflow).toMatch(
          new RegExp(
            `save-lane-green\\n\\s+with:\\n\\s+lane: ${lane}\\n\\s+hash: \\$\\{\\{ ${hash.replace(/[.()[\]$]/g, '\\$&')} \\}\\}`
          )
        );
      }
    });

    it(`${file} grants the gate job the permissions it needs`, () => {
      const job = workflow.slice(
        workflow.indexOf('\n  lanes:'),
        workflow.indexOf('\n    steps:', workflow.indexOf('\n  lanes:'))
      );
      expect(job, `${file}'s lanes job cannot list caches or cancel runs without actions: write`).toContain('actions: write');
      expect(job, `${file}'s lanes job cannot read the labels without pull-requests: read`).toContain('pull-requests: read');
    });
  }
});

describe('a marker is only ever written by work that actually ran and passed', () => {
  it('declares items only on lanes whose workflow reads runItems', () => {
    const workflows = Object.keys(WORKFLOWS)
      .map((file) => read(`.github/workflows/${file}`))
      .join('\n');
    for (const [name, lane] of Object.entries(LANES) as [string, {items?: object}][]) {
      if (lane.items)
        expect(workflows, `${name} has items nobody runs`).toContain(
          name.includes('-') ? `['${name}'].runItems` : `.${name}.runItems`
        );
    }
  });

  // A save sits mid-job so a later cancel keeps it; a run step after it must gate on another lane, or it claims unrun work.
  it('puts every save after the last step its lane gates', () => {
    const verdictsOf = (lane: string): string[] => {
      const [name, item] = lane.split('.');
      return item ? [`runItems, '${item}'`] : [`.${name}.run`, `['${name}'].run`];
    };
    let checked = 0;
    for (const file of Object.keys(WORKFLOWS)) {
      const workflow = read(`.github/workflows/${file}`);
      for (const job of workflow.split(/\n  (?=[\w-]+:\n)/)) {
        if (!job.includes('save-lane-green')) continue;
        checked += 1;
        const saved: string[] = [];
        for (const step of job.split('\n      - ')) {
          const lane = /save-lane-green\n\s+with:\n\s+lane: (\S+)/.exec(step)?.[1];
          if (lane) {
            saved.push(lane);
            continue;
          }
          if (!step.includes('\n        run: ') || saved.length === 0) continue;
          const guard = /\n {8}if: (.+)/.exec(step)?.[1] ?? '';
          for (const lane of saved) {
            for (const verdict of verdictsOf(lane)) {
              expect(guard.includes(verdict), `${file}: a step of ${lane} runs after its marker is saved`).toBe(false);
            }
          }
          expect(guard, `${file}: an ungated step runs after ${saved.join(', ')} is saved`).toMatch(/\.run|runItems/);
        }
      }
    }
    expect(checked).toBeGreaterThan(0);
  });
});

const commandsOf = (body: string): string[] => body.split('\n').filter((line) => /core test-pr|core test-skip/.test(line));

const jobOf = (workflow: string, name: string): string => {
  const start = workflow.indexOf(`\n  ${name}:\n`);
  const next = workflow.slice(start + 1).search(/\n {2}[\w-]+:\n/);
  return next === -1 ? workflow.slice(start) : workflow.slice(start, start + 1 + next);
};

describe('lane label gates match workflow job conditions', () => {
  const WAITERS = {
    'ci.yml': {
      'go-checks': ['go-static', 'go-tools'],
      'go-suite': ['go'],
      'js-fuzz-sweep': ['js-fuzz'],
      'js-fuzz-lanes': ['js-fuzz'],
      'js-static': ['js-static'],
      'js-suite': ['js'],
      'js-serial': ['js'],
      scriptc: ['scriptc'],
      behaviour: ['behaviour'],
      smoke: ['smoke'],
    },
    'pr-heavy.yml': {website: ['website'], bench: ['bench'], 'pre-publish-build': ['e2e']},
    'drizzle-e2e.yml': {build: ['drizzle']},
  } as const;
  const gates = LANES as Record<string, {gate: {label?: string; unless?: string; base?: string}}>;
  const labelsIn = (condition: string, negated: boolean) =>
    [...condition.matchAll(/(!?)contains\(fromJSON\(needs\.lanes\.outputs\.labels\), '([\w-]+)'\)/g)]
      .filter((match) => (match[1] === '!') === negated)
      .map((match) => match[2]);

  it("mirrors each job's label condition in its lanes' gate", () => {
    for (const [file, jobs] of Object.entries(WAITERS)) {
      const workflow = read(`.github/workflows/${file}`);
      for (const [job, lanes] of Object.entries(jobs)) {
        const condition = /^ {4}if: (.+)$/m.exec(jobOf(workflow, job))?.[1] ?? '';
        for (const lane of lanes) {
          const {gate} = gates[lane];
          const required = gate.base ? [] : gate.label ? [gate.label] : [];
          expect(labelsIn(condition, false), `${file}: ${job} for ${lane}`).toEqual(required);
          expect(labelsIn(condition, true), `${file}: ${job} for ${lane}`).toEqual(gate.unless ? [gate.unless] : []);
          if (gate.base) {
            expect(condition).toContain("needs.decide.outputs.run == 'true'");
            expect(jobOf(workflow, 'decide')).toContain(`contains(fromJSON(needs.lanes.outputs.labels), '${gate.label}')`);
          }
        }
      }
    }
    expect(laneLive('website', {labels: [], baseRef: ''})).toBe(false);
    expect(laneLive('go', {labels: ['skip-defaults'], baseRef: ''})).toBe(false);
  });
});

describe('lanes --out', () => {
  const decideInto = (extra: string[]) => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'lanes-out-'));
    const env = {...process.env};
    const log = vi.spyOn(console, 'log').mockImplementation(() => {});
    const err = vi.spyOn(console, 'error').mockImplementation(() => {});
    try {
      for (const name of ['output', 'summary', 'verdict.json']) writeFileSync(path.join(dir, name), '');
      process.env.GITHUB_OUTPUT = path.join(dir, 'output');
      process.env.GITHUB_STEP_SUMMARY = path.join(dir, 'summary');
      lanesMain(['--decide', 'js', ...extra.map((arg) => arg.replace('<dir>', dir))]);
      const contents = (name: string) => readFileSync(path.join(dir, name), 'utf8');
      const printed = log.mock.calls.filter(([first]) => String(first).startsWith('{')).length;
      return {printed, verdict: contents('verdict.json'), output: contents('output'), summary: contents('summary')};
    } finally {
      process.env = env;
      log.mockRestore();
      err.mockRestore();
      rmSync(dir, {recursive: true, force: true});
    }
  };

  it('writes the verdict to the file instead of printing it', () => {
    const result = decideInto(['--out', '<dir>/verdict.json']);
    expect(Object.keys(JSON.parse(result.verdict))).toEqual(['js']);
    expect(result.printed).toBe(0);
  });

  it('with --github, adds only the summary table and never a `lanes=` output', () => {
    const result = decideInto(['--out', '<dir>/verdict.json', '--github']);
    expect(result.summary).toContain('### CI lanes');
    expect(result.output).toBe('');
  });

  it('prints the verdict when there is no --out', () => {
    expect(decideInto([]).printed).toBe(1);
  });
});

describe('the gate keeps or cancels older runs safely', () => {
  const action = read('.github/actions/ci-lanes/action.yml');
  const scriptOf = (name: string) =>
    (/run: \|\n((?: {8}.*\n?)+)/.exec(action.slice(action.indexOf(`- name: ${name}`)))?.[1] ?? '').replace(/^ {8}/gm, '');

  it('never interpolates github.head_ref directly into a bash script', () => {
    expect(action).not.toMatch(/run: \|[\s\S]*\$\{\{ github\.head_ref/);
  });

  it('warns on a run that cannot be cancelled, and still succeeds', () => {
    const script = scriptOf('Cancel the older runs this commit makes stale').replace(
      '${{ steps.supersede.outputs.cancel }}',
      '41'
    );
    const result = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', `gh() { return 1; }\n${script}`], {
      encoding: 'utf8',
      env: {PATH: process.env.PATH, GITHUB_REPOSITORY: 'o/r'},
    });
    expect(result.status).toBe(0);
    expect(result.stdout).toContain('::warning::could not cancel run 41');
  });
});

describe('no workflow or action fetches submodules recursively', () => {
  it('avoids submodules: recursive across all workflows and actions', () => {
    const files = globSync('.github/{workflows,actions}/**/*.yml', {cwd: REPO_ROOT});
    expect(files.length).toBeGreaterThan(10);
    for (const file of files) expect(read(file), file).not.toMatch(/^\s*submodules:\s*(recursive|true)/m);
  });
});

describe('label gates read the live labels, never the event payload', () => {
  const LIVE_LABELS = 'fromJSON(needs.lanes.outputs.labels)';
  const action = read('.github/actions/ci-lanes/action.yml');
  const step = action.slice(action.indexOf('id: labels'));
  const labelScript = (/run: \|\n((?: {8}.*\n?)+)/.exec(step)?.[1] ?? '').replace(/^ {8}/gm, '');
  const runLabelScript = (prNumber: string, gh: string) => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'label-gate-'));
    try {
      const output = path.join(dir, 'output');
      writeFileSync(output, '');
      const env = {PATH: process.env.PATH, MION_PR_NUMBER: prNumber, GITHUB_OUTPUT: output};
      const script = `gh() { ${gh}; }\n${labelScript}`;
      const run = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', script], {env, encoding: 'utf8'});
      return {status: run.status, output: readFileSync(output, 'utf8')};
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  };

  it('no workflow or action reads labels from the event payload', () => {
    const files = globSync('.github/{workflows,actions}/**/*.yml', {cwd: REPO_ROOT});
    expect(files.length).toBeGreaterThan(10);
    for (const file of files) expect(read(file), file).not.toContain('github.event.pull_request.labels');
  });

  it('every job reading the labels needs the lanes job', () => {
    let checked = 0;
    for (const file of Object.keys(WORKFLOWS)) {
      for (const job of read(`.github/workflows/${file}`).split(/\n  (?=[\w-]+:\n)/)) {
        if (!job.includes(LIVE_LABELS)) continue;
        checked += 1;
        expect(/^ {4}needs: (.+)$/m.exec(job)?.[1], `${file}: ${job.slice(0, job.indexOf(':'))}`).toMatch(
          /^(lanes|\[.*\blanes\b.*\])$/
        );
      }
    }
    expect(checked).toBeGreaterThan(0);
  });

  it('emits the label names the API returns', () => {
    expect(runLabelScript('436', `echo '["bench","website"]'`)).toEqual({status: 0, output: 'labels=["bench","website"]\n'});
  });

  it('fails the gate when the API read fails, never emitting a guess', () => {
    const run = runLabelScript('436', 'echo boom >&2; return 1');
    expect(run.status).not.toBe(0);
    expect(run.output).toBe('');
  });
});

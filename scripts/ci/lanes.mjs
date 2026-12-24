// lanes.mjs — which CI lanes a commit needs, and whether that exact content
// already went green.
//
// THE PROBLEM this solves: every workflow used to decide by DIFF. ci.yml diffed
// the whole pull request against main (dorny/paths-filter's default on a
// `pull_request` event), so one touched file under packages/ pinned `pkg=true`
// for the life of the branch and a later docs-only commit re-ran ~33 runner
// minutes. pr-heavy.yml and drizzle-e2e.yml had no path gate at all: a label put
// their lanes on every commit forever.
//
// THE ANSWER is content, not diff. Each lane declares the paths that feed it; a
// lane's hash is the git object ids of exactly those paths in the tree being
// tested. A lane that passes saves a cache marker under its hash, so a later run
// whose hash matches KNOWS that content already passed and skips. On a pull
// request the tree is the MERGE ref, so the hash covers main too: main moving
// changes it and the lane re-runs, which a "diff since the last green sha" rule
// would have missed.
//
// In `hash: 'tokens'` lanes a code file hashes by its code (mion-bin/code-digest drops comments
// and blank lines), so a comment-only commit keeps their hashes; checks that read comments use `raw`
// lanes. A test reading a code file's comments or line numbers must read a raw path (TOKEN_HASHED)
// or run in js-static, or a comment edit can break it unseen.
//
// It is fail-safe in every direction: a cache miss runs the lane, an unclassified
// path runs every lane, and only a job that actually succeeded ever writes a
// marker.
//
// Usage (via `pnpm miondevx core lanes`, or `node scripts/ci/lanes.mjs …`):
//   lanes                             print the lane table with each lane's hash
//   lanes --decide <lane…>            decide those lanes, print the JSON verdict
//   lanes --candidates <lane…> [--pr] print the marker keys that could prove those lanes
//   lanes --green-keys <file>         the marker keys already recorded green
//   lanes --github                    also write a table to $GITHUB_STEP_SUMMARY
//   lanes --ref <ref>                 hash that tree instead of HEAD
//   lanes --base <ref>                skip every lane whose inputs equal that tree's (a pull request's base)
//   lanes --out <file>                write the verdict JSON there instead of printing it
import {createHash} from 'node:crypto';
import {appendFileSync, existsSync, readFileSync, writeFileSync} from 'node:fs';
import {CODE_DIGEST_BIN} from '../core/build.mjs';
import {REPO_ROOT} from '../lib/env.mjs';
import {isGoInput} from '../lib/go-inputs.mjs';
import {capture, die, note, noteErr, reportCliError} from '../lib/proc.mjs';

// Ignored paths are safe only while whole-tree sweeps stay in the always-on scripts/ci/check-tree.mjs gate.
export const FEEDS_NOTHING = ['docs/', 'tools/', 'assets/', '.agents/', '.claude/', '.codex/', '.vscode/', '.husky/', '.playwright/', '.git-blame-ignore-revs', 'CHANGELOG.md', 'AGENTS.md', 'CLAUDE.md', 'README.md', 'SETUP.md', 'LICENSE'];

// A lane that only RUNS the Go binaries skips what never compiles into them, and the cmd/gen-* codegen tools.
// code-digest only runs in the gate and the JS tests, so it feeds the JS lanes instead.
const GO_BUILD = {prefix: 'ts-go-runtypes/', keep: (path) => isGoInput(path) && !path.startsWith('ts-go-runtypes/cmd/gen-') && !path.startsWith(CODE_DIGEST)};
const CODE_DIGEST = 'ts-go-runtypes/cmd/code-digest/';

// js-static still checks page links and CSS imports; the release gate and prod deploy still build them.
// website.config.json names the site folder and the packages its code examples read.
const WEBSITE_CONFIG = 'website.config.json';
const WEBSITE_CODE = {prefix: 'container/website/', keep: (path) => !path.startsWith('container/website/content/') && !path.endsWith('.css')};

// Every lane hashes these: the Go binaries are the engine every lane runs (a submodule bump moves every hash).
// Repo-wide config changes rarely enough that the over-run costs nothing.
const REPO_CONFIG = ['package.json', 'pnpm-lock.yaml', 'pnpm-workspace.yaml', 'tsconfig.json', '.npmrc', '.editorconfig', '.prettierrc', '.prettierignore', '.gitignore', '.gitmodules', 'cliff.toml', 'commitlint.config.js', '.github/actions/'];
const WORKSPACE = [GO_BUILD, ...REPO_CONFIG];
const GO_TREE = ['ts-go-runtypes/', ...REPO_CONFIG];

// The JS half of the repo as js-static reads it.
// `container/` is in: code-import and link checks read its docs pages, the contract tests those and its benchmark maps.
const JS_STATIC = ['packages/', 'scripts/', 'container/', CODE_DIGEST, 'vitest.config.ts', 'version.json', WEBSITE_CONFIG, 'drizzle-dialects.json', 'drizzle-suites.pin.json', '.env.sample', '.oxlintrc.json', '.oxfmtrc.json', 'eslint.config.js', '.github/workflows/', ...WORKSPACE];
// The JS test, fuzz and Go-backed lanes read the same minus the page text, which only js-static's checks read.
const CONTAINER_CODE = {prefix: 'container/', keep: (path) => !path.startsWith('container/website/content/')};
const JS = JS_STATIC.map((entry) => (entry === 'container/' ? CONTAINER_CODE : entry));
// Narrowed inputs for JS fuzzing: only the compiler/runtime packages and fuzz suites it actually exercises.
const JS_FUZZ = [
  'packages/run-types/',
  'packages/devtools/',
  'packages/bin-compiler/',
  'packages/private-test-router-fuzz/',
  'packages/rpc-router/',
  'packages/core/',
  'packages/platform-node/',
  'scripts/miondevx.mjs',
  'scripts/core/fuzz',
  'scripts/core/build.mjs',
  'vitest.config.ts',
  'version.json',
  '.github/workflows/ci.yml',
  ...WORKSPACE,
];
// On a PR the per-lane fuzz job (~6 min) runs only when these fuzz tests or oracles change; main on any JS_FUZZ change.
const JS_FUZZ_ORACLES = ['packages/run-types/test/fuzz/', 'packages/private-test-router-fuzz/', 'scripts/core/fuzz'];
// What a lane that packs and installs the workspace reads. No container/ (those
// lanes name their own image dir) and no workflow files.
const PACKED = ['packages/', 'scripts/', 'version.json', ...WORKSPACE];

// The label that turns off ci.yml's heavy jobs, and stops any run already going.
export const SKIP_DEFAULTS = 'skip-defaults';

// Lane -> the paths whose CONTENT decides it. A lane hashes these and nothing
// else, so a file outside every entry cannot make it re-run.
//
// A lane is owned by exactly ONE piece of work, because that work is what proves
// it and saves its marker. A lane split over several jobs gives each job an item:
// `paths: []` feeds every lane input to every item, and a record job saves the
// lane marker once each item passed.
//
// `gate` mirrors the job `if:` labels (ci-lane-contracts.test.ts), so a newer run sees what an older one runs.
//
// `againstBase`: the lane compares the pull request with its base, so its marker proves the pair, and a push,
// which has no base, never runs it. A marker for the head alone would let a revert of a merged change skip.
// It lists what both sides read from the head: a change there cannot tell equal sides apart, but voids an old marker.
const DEFAULTS = {unless: SKIP_DEFAULTS};
export const LANES = {
  // ci.yml
  // The repo paths the Go suites read through pkg/testfixtures/testdata/repo (repoLinks).
  // One item per shard (scripts/ci/go-shard.mjs), each run by its own go-suite matrix job.
  go: {
    job: 'go suite',
    hash: 'tokens',
    gate: DEFAULTS,
    paths: ['scripts/ci/go-shard.mjs', 'version.json', 'packages/run-types/', 'packages/drizzle-orm', 'packages/private-drizzle-example-app/', 'packages/rpc-router/', 'packages/core/', 'packages/platform-node/', 'packages/devtools/src/core/go-generated/', ...GO_TREE],
    items: {1: {paths: []}, 2: {paths: []}, 3: {paths: []}},
  },
  // The sweep and the per-lane fuzz runs, each on its own runner.
  'js-fuzz': {
    job: 'js fuzz',
    hash: 'tokens',
    gate: DEFAULTS,
    paths: JS_FUZZ,
    items: {sweep: {paths: []}, lanes: {paths: [], prPaths: JS_FUZZ_ORACLES}},
  },
  // JS checks that need Go (codegen and drizzle-manifest drift, build-gate tests), so the JS jobs never set Go up.
  // Raw: the generators copy comments into what they emit (the diagnostic prose).
  'go-tools': {job: 'go checks · the Go-backed JS checks', hash: 'raw', gate: DEFAULTS, paths: [...JS, 'ts-go-runtypes/']},
  // gofmt and vet read comments (formatting, //go: directives).
  'go-static': {job: 'go checks · gofmt and vet', hash: 'raw', gate: DEFAULTS, paths: GO_TREE},
  js: {job: 'js suite', hash: 'tokens', gate: DEFAULTS, paths: JS},
  // Format, lint, typecheck, the docs checks and the contract tests all read comments.
  'js-static': {job: 'js lint', hash: 'raw', gate: DEFAULTS, paths: JS_STATIC},
  // The typed output built as native binaries (scripts/core/scriptc-suites.mjs); a comment changes neither half.
  scriptc: {
    job: 'scriptc suites',
    hash: 'tokens',
    gate: DEFAULTS,
    paths: JS,
    items: {1: {paths: []}, 2: {paths: []}, 3: {paths: []}, 4: {paths: []}},
  },
  // Base generator against head generator on the same random types (scripts/core/behaviour-compare.mjs).
  behaviour: {
    job: 'same behaviour as the base',
    hash: 'tokens',
    gate: DEFAULTS,
    againstBase: ['packages/run-types/src/'],
    paths: [
      'packages/run-types/test/fuzz/',
      'packages/run-types/test/util/',
      'scripts/core/behaviour-compare.mjs',
      'scripts/core/build.mjs',
      'scripts/lib/',
      'scripts/miondevx.mjs',
      '.github/workflows/ci.yml',
      ...WORKSPACE,
    ],
  },
  // Both halves build with our packages and Go (the site, and the mion competitor).
  smoke: {
    job: 'container smoke',
    hash: 'tokens',
    gate: DEFAULTS,
    paths: [WEBSITE_CODE, WEBSITE_CONFIG, 'container/benchmarks/', ...PACKED],
    items: {
      website: {paths: [WEBSITE_CODE, WEBSITE_CONFIG, 'packages/', 'scripts/website/', 'version.json', GO_BUILD]},
      bench: {paths: ['container/benchmarks/', 'packages/', 'version.json', GO_BUILD]},
    },
  },
  // pr-heavy.yml
  website: {job: 'build the docs site', hash: 'tokens', gate: {label: 'website'}, paths: [WEBSITE_CODE, WEBSITE_CONFIG, ...PACKED]},
  // One item per target: only mion and mion-scriptc depend on our packages and binary.
  bench: {
    job: 'validation benchmarks',
    hash: 'tokens',
    gate: {label: 'bench'},
    paths: ['container/benchmarks/', ...PACKED],
    items: {
      mion: {paths: ['container/benchmarks/competitors/mion/', 'container/benchmarks/_deps/competitors/mion/', 'packages/', 'version.json', GO_BUILD]},
      'mion-scriptc': {
        paths: [
          'container/benchmarks/scriptc/',
          'container/benchmarks/competitors/mion/parseCases.ts',
          'scripts/website/bench-data/scriptc-bench.mjs',
          'scripts/lib/scriptc.mjs',
          'packages/',
          'version.json',
          GO_BUILD,
        ],
      },
      ...Object.fromEntries(['zod', 'typebox', 'ajv', 'typia'].map((name) => [name, {paths: [`container/benchmarks/competitors/${name}/`, `container/benchmarks/_deps/competitors/${name}/`]}])),
    },
  },
  // Items match `release e2e`'s --no-matrix / --no-mion / --no-host-smoke; each installs every packed package.
  e2e: {
    job: 'pre-publish e2e',
    hash: 'tokens',
    gate: {label: 'pre-publish-e2e'},
    paths: ['container/pre-publish-e2e/', '.github/verdaccio.yaml', ...PACKED],
    items: {
      matrix: {paths: ['container/pre-publish-e2e/apps/', 'container/pre-publish-e2e/build-all.mjs', 'container/pre-publish-e2e/lint-all.mjs', 'container/pre-publish-e2e/test/', 'container/pre-publish-e2e/pure-fns/', 'container/pre-publish-e2e/_deps/']},
      mion: {paths: ['container/pre-publish-e2e/mion-consumer/', 'container/pre-publish-e2e/mion-api-types/', 'container/pre-publish-e2e/mion-bun/', 'container/pre-publish-e2e/mion-scriptc/', 'container/pre-publish-e2e/_deps-mion/']},
      'host-smoke': {paths: ['container/pre-publish-e2e/host-smoke/']},
    },
  },
  // drizzle-e2e.yml
  // d1 and durable are Cloudflare drivers over sqlite, so they share its package.
  drizzle: {
    job: 'drizzle suites against real databases',
    hash: 'tokens',
    // A PR into prod runs it without the label (drizzle-e2e.yml's `decide` job, which may still skip it).
    gate: {label: 'drizzle-e2e', base: 'prod'},
    paths: ['packages/drizzle-orm', 'packages/run-types/', 'packages/devtools/', 'packages/core/', 'packages/bin-compiler/', 'container/drizzle-e2e/', 'scripts/', 'drizzle-dialects.json', 'drizzle-suites.pin.json', ...WORKSPACE],
    items: {
      pg: {paths: ['packages/drizzle-orm-pg-core/', 'container/drizzle-e2e/pg/', 'container/drizzle-e2e/shared/runners/pg.', 'container/drizzle-e2e/shared/addendum/pg.', 'container/drizzle-e2e/shared/stubs/pg/']},
      mysql: {paths: ['packages/drizzle-orm-mysql-core/', 'container/drizzle-e2e/mysql/', 'container/drizzle-e2e/shared/runners/mysql.', 'container/drizzle-e2e/shared/addendum/mysql.']},
      sqlite: {paths: ['packages/drizzle-orm-sqlite-core/', 'container/drizzle-e2e/sqlite/', 'container/drizzle-e2e/shared/runners/sqlite.', 'container/drizzle-e2e/shared/addendum/sqlite.']},
      d1: {paths: ['packages/drizzle-orm-sqlite-core/', 'container/drizzle-e2e/cloudflare/', 'container/drizzle-e2e/shared/runners/d1.']},
      durable: {paths: ['packages/drizzle-orm-sqlite-core/', 'container/drizzle-e2e/cloudflare/', 'container/drizzle-e2e/shared/runners/durable-']},
    },
  },
};

// A bare name is a prefix on purpose: 'packages/drizzle-orm' also picks up the dialect packages.
const entryMatches = (path, entry) => (typeof entry === 'string' ? path.startsWith(entry) : path.startsWith(entry.prefix) && entry.keep(path));
export const matches = (path, entries) => entries.some((entry) => entryMatches(path, entry));

// A tracked path that matches no lane and no FEEDS_NOTHING entry is an unknown
// risk: it joins EVERY lane's hash, so adding a directory re-runs everything
// until someone classifies it. Never a free skip.
// Recognize both instruction names in either tree; formatting still reads scoped Markdown in raw lanes.
const agentInstruction = (path) => /(^|\/)(AGENTS|CLAUDE)\.md$/.test(path);
export const unclassified = (paths) => paths.filter((path) => !agentInstruction(path) && !matches(path, FEEDS_NOTHING) && !Object.values(LANES).some((lane) => matches(path, lane.paths)));

// Raw: text a test or the site reads (fixtures, snapshots, examples, `// case:` routes, e2e cli([...]), generated files).
// JSX (five e2e files, not worth the risk) and vendored trees too; cmd/code-digest/property_test.go copies RAW_CODE.
const CODE_FILE = /\.(ts|mts|cts|js|mjs|cjs|go)$/;
const RAW_CODE =
  /fixture|testdata|__snapshots__|(^|\/)(_deps|node_modules|third_party)\/|^packages\/private-examples\/|^packages\/private-drizzle-example-app\/src\/server\/|^container\/pre-publish-e2e\/(build|lint)-all\.mjs$|\.generated\.(ts|go)$/;
export const TOKEN_HASHED = (path) => CODE_FILE.test(path) && !RAW_CODE.test(path);
// The same blob can sit at a .ts and a .js path, so a digest is keyed by blob and language.
const digestKey = (entry) => `${entry.objectname} ${entry.path.endsWith('.go') ? 'go' : /\.[cm]?ts$/.test(entry.path) ? 'ts' : 'js'}`;

// One `git ls-tree` over the whole tree. Hashing the OBJECT IDS (not the bytes) keeps it to a single git call.
function treeEntries(ref = 'HEAD', {cwd = REPO_ROOT} = {}) {
  const listed = capture('git', ['ls-tree', '-r', ref, '--format=%(objectname) %(path)'], {cwd});
  if (listed.status !== 0) die(`git ls-tree ${ref} failed: ${listed.stderr.trim() || listed.error?.message}`);
  return listed.stdout
    .split('\n')
    .filter(Boolean)
    .map((line) => {
      const at = line.indexOf(' ');
      return {objectname: line.slice(0, at), path: line.slice(at + 1)};
    });
}

// Mode `r` when the tool is missing or fails, so a raw-hashed tokens lane never matches a token-mode marker.
export function codeDigests(entries, {cwd = REPO_ROOT, bin = CODE_DIGEST_BIN} = {}) {
  const raw = {mode: 'r', byKey: new Map()};
  if (!existsSync(bin)) return raw;
  const input = entries.filter((entry) => TOKEN_HASHED(entry.path)).map((entry) => `${entry.objectname} ${entry.path}\n`).join('');
  const result = capture(bin, ['-C', cwd], {cwd, input, timeout: 60_000, maxBuffer: 64 * 1024 * 1024});
  if (result.status !== 0) {
    noteErr(`code-digest failed, so the tokens lanes hash raw: ${result.stderr.trim() || result.error?.message}`);
    return raw;
  }
  const byKey = new Map();
  for (const line of result.stdout.split('\n')) {
    const [objectname, language, digest] = line.split(' ');
    if (digest && digest !== '-') byKey.set(`${objectname} ${language}`, digest);
  }
  return {mode: 't', byKey};
}

// `entries` and `digests` let a caller share one code-digest run across two trees.
export function laneHashes(ref = 'HEAD', {cwd = REPO_ROOT, entries = treeEntries(ref, {cwd}), digests = codeDigests(entries, {cwd})} = {}) {
  const unknown = unclassified(entries.map((entry) => entry.path));
  const unknownSet = new Set(unknown);
  const hashes = {};
  const hashOf = (feeds, tokens) => {
    const digest = createHash('sha256');
    for (const entry of entries) {
      if (tokens && agentInstruction(entry.path)) continue;
      if (!feeds(entry.path) && !unknownSet.has(entry.path)) continue;
      const id = (tokens && TOKEN_HASHED(entry.path) && digests.byKey.get(digestKey(entry))) || entry.objectname;
      digest.update(`${id} ${entry.path}\n`);
    }
    const hex = digest.digest('hex').slice(0, 32);
    return tokens ? `${digests.mode}${hex}` : hex;
  };
  for (const [name, lane] of Object.entries(LANES)) {
    const tokens = lane.hash === 'tokens';
    hashes[name] = hashOf((path) => matches(path, lane.paths), tokens);
    if (lane.againstBase) hashes[`${name}#shared`] = hashOf((path) => matches(path, lane.againstBase), tokens);
    for (const [item, spec] of Object.entries(lane.items ?? {})) {
      hashes[itemName(name, item)] = hashOf((path) => itemFeeds(lane, item, path), tokens);
      if (spec.prPaths) hashes[`${itemName(name, item)}#pr`] = hashOf((path) => matches(path, spec.prPaths), tokens);
    }
  }
  return {hashes, unknown, mode: digests.mode};
}

// An item is one independently provable piece of a lane (a database, a competitor); its own edits re-run only it.
const itemName = (lane, item) => `${lane}.${item}`;
export function itemFeeds(lane, item, path) {
  if (!matches(path, lane.paths)) return false;
  if (matches(path, lane.items[item].paths)) return true;
  return !Object.entries(lane.items).some(([other, spec]) => other !== item && matches(path, spec.paths));
}

// The cache key a lane's job writes once it passes, and the same key this reads
// back to decide. Nothing is ever stored UNDER it: the key existing IS the claim
// that this content passed, which is why a marker proven on another branch counts.
export const greenKey = (lane, hash) => `mion-lane-green-${lane}-${hash}`;

// Whether the run's labels and pull request base let the lane's job run at all.
export function laneLive(name, {labels, baseRef}) {
  const gate = LANES[name]?.gate ?? {};
  if (gate.unless && labels.includes(gate.unless)) return false;
  if (gate.label && !labels.includes(gate.label) && !(gate.base && gate.base === baseRef)) return false;
  return true;
}

// Narrower markers only a pull request accepts: `core test-pr` saves js-pr for its partial run.
// A push to main never accepts them, so main still runs the full suite once after the merge.
export const PR_PROOF = {js: 'js-pr'};

// The keys `decide` reads, so the caller can look each up exactly instead of listing every cache.
export function candidateKeys(wanted, {hashes, pr = false}) {
  return wanted.flatMap((name) => {
    if (!hashes[name]) die(`no such lane: ${name} (known lanes: ${Object.keys(LANES).join(', ')})`);
    const keys = [greenKey(name, hashes[name])];
    if (pr && PR_PROOF[name] !== undefined) keys.push(greenKey(PR_PROOF[name], hashes[name]));
    for (const item of Object.keys(LANES[name].items ?? {})) keys.push(greenKey(itemName(name, item), hashes[itemName(name, item)]));
    return keys;
  });
}

// Decide the asked-for lanes. Every unknown resolves to RUN: an unreadable or
// empty key list (a fork pull request has no token) skips nothing.
export function decide(wanted, {hashes, greenKeys = [], pr = false, baseHashes}) {
  const green = new Set(greenKeys);
  // A pull request that leaves a lane's inputs identical to its base cannot break it; the push to main proves the base.
  const unchangedFromBase = (key) => baseHashes !== undefined && baseHashes[key] === hashes[key];
  const provenGreen = (name) => green.has(greenKey(name, hashes[name])) || (pr && PR_PROOF[name] !== undefined && green.has(greenKey(PR_PROOF[name], hashes[name])));
  const lanes = {};
  for (const name of wanted) {
    const hash = hashes[name];
    if (!hash) die(`no such lane: ${name} (known lanes: ${Object.keys(LANES).join(', ')})`);
    const laneGreen = provenGreen(name);
    if (LANES[name].againstBase && !pr) {
      lanes[name] = {run: false, hash, reason: 'only a pull request has a base to compare with'};
      continue;
    }
    if (unchangedFromBase(name)) {
      const items = Object.fromEntries(Object.keys(LANES[name].items ?? {}).map((item) => [item, {run: false, hash: hashes[itemName(name, item)]}]));
      lanes[name] = {run: false, hash, reason: 'this pull request changes nothing the lane reads', items, runItems: []};
      continue;
    }
    const itemNames = Object.keys(LANES[name].items ?? {});
    if (itemNames.length === 0) {
      lanes[name] = {run: !laneGreen, hash, reason: laneGreen ? 'these exact inputs already passed' : 'inputs not proven green yet'};
      continue;
    }
    // A lane marker covers every item; otherwise each item answers for itself.
    // On a PR, an item with `prPaths` skips when its PR-only paths are unchanged from the base.
    const items = Object.fromEntries(
      itemNames.map((item) => {
        const key = itemName(name, item);
        const prOnlyUnchanged = pr && LANES[name].items[item].prPaths && unchangedFromBase(`${key}#pr`);
        return [item, {run: !laneGreen && !provenGreen(key) && !unchangedFromBase(key) && !prOnlyUnchanged, hash: hashes[key]}];
      })
    );
    const runItems = itemNames.filter((item) => items[item].run);
    const run = runItems.length > 0;
    const reason = !run ? 'these exact inputs already passed' : `not proven green yet: ${runItems.join(', ')}`;
    lanes[name] = {run, hash, reason, items, runItems};
  }
  return lanes;
}

export const flagValues = (args, flag) => {
  const at = args.indexOf(flag);
  if (at === -1) return [];
  const rest = args.slice(at + 1);
  const end = rest.findIndex((arg) => arg.startsWith('--'));
  return end === -1 ? rest : rest.slice(0, end);
};

// An unreadable base returns no entries, which skips nothing.
function readBaseEntries(base, cwd) {
  if (!base) return undefined;
  if (capture('git', ['rev-parse', '-q', '--verify', `${base}^{commit}`], {cwd}).status !== 0) {
    noteErr(`base ${base} is not available, so no lane is skipped for being unchanged`);
    return undefined;
  }
  return treeEntries(base, {cwd});
}

// The tree and its base from ONE code-digest run, so the two always hash in the same mode.
export function refAndBaseHashes(ref, base, {cwd = REPO_ROOT} = {}) {
  const entries = treeEntries(ref, {cwd});
  const baseEntries = readBaseEntries(base, cwd);
  const digests = codeDigests([...entries, ...(baseEntries ?? [])], {cwd});
  const baseHashes = baseEntries && laneHashes(undefined, {entries: baseEntries, digests}).hashes;
  const head = laneHashes(ref, {entries, digests});
  for (const [name, lane] of Object.entries(LANES)) {
    if (!lane.againstBase || !baseHashes) continue;
    const shared = head.hashes[`${name}#shared`];
    head.hashes[name] = pairHash(head.hashes[name], baseHashes[name], shared);
    baseHashes[name] = pairHash(baseHashes[name], baseHashes[name], shared);
  }
  return {...head, baseHashes};
}

// Equal inputs still give equal hashes, so `decide` reads a pair like any other hash.
const pairHash = (head, base, shared) => createHash('sha256').update(`${head} ${base} ${shared}`).digest('hex').slice(0, 32);

export function main(args) {
  const ref = flagValues(args, '--ref')[0] ?? 'HEAD';
  const {hashes, unknown, mode, baseHashes} = refAndBaseHashes(ref, flagValues(args, '--base')[0]);
  noteErr(mode === 't' ? 'code files hash by their code (comments and blank lines ignored) in the tokens lanes' : 'mion-bin/code-digest is unavailable, so every lane hashes raw');
  // stderr: --candidates prints keys on stdout for a shell loop to read.
  if (unknown.length > 0) noteErr(`${unknown.length} path(s) match no lane, so every lane hashes them: ${unknown.slice(0, 5).join(', ')}${unknown.length > 5 ? ' …' : ''}`);

  const candidates = flagValues(args, '--candidates');
  if (candidates.length > 0) {
    for (const key of candidateKeys(candidates, {hashes, pr: args.includes('--pr')})) console.log(key);
    return;
  }

  const wanted = flagValues(args, '--decide');
  if (wanted.length === 0) {
    note(`lane inputs at ${ref}:`);
    for (const [name, lane] of Object.entries(LANES)) {
      console.log(`  ${name.padEnd(16)} ${hashes[name]}  ${lane.hash.padEnd(6)}  ${lane.job}`);
      for (const item of Object.keys(lane.items ?? {})) console.log(`  ${itemName(name, item).padEnd(16)} ${hashes[itemName(name, item)]}`);
    }
    return;
  }

  const keyFile = flagValues(args, '--green-keys')[0];
  let greenKeys = [];
  try {
    if (keyFile) greenKeys = readFileSync(keyFile, 'utf8').split('\n').filter(Boolean);
  } catch {
    note(`could not read ${keyFile}, so every lane runs`);
  }
  const lanes = decide(wanted, {hashes, greenKeys, pr: args.includes('--pr'), baseHashes});
  for (const [name, lane] of Object.entries(lanes)) note(`${name.padEnd(16)} ${lane.run ? 'RUN ' : 'skip'}  ${lane.reason}`);
  const out = flagValues(args, '--out')[0];
  if (out) writeFileSync(out, JSON.stringify(lanes));
  else console.log(JSON.stringify(lanes, null, 2));
  if (!args.includes('--github')) return;

  const rows = Object.entries(lanes).flatMap(([name, lane]) => [
    `| ${name} | ${lane.run ? '**run**' : 'skip'} | ${lane.reason} | \`${lane.hash}\` |`,
    ...Object.entries(lane.items ?? {}).map(([item, verdict]) => `| ${itemName(name, item)} | ${verdict.run ? '**run**' : 'skip'} | | \`${verdict.hash}\` |`),
  ]);
  const modeLine = mode === 't' ? 'Code files hash by their code in the tokens lanes.' : 'code-digest was unavailable, so every lane hashed raw.';
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, ['### CI lanes', '', modeLine, '', '| lane | | why | inputs |', '| --- | --- | --- | --- |', ...rows, ''].join('\n'));
}

if (import.meta.main) {
  try {
    main(process.argv.slice(2));
  } catch (err) {
    reportCliError(err);
  }
}

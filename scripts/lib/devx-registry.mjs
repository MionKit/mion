// The miondevx command table: ONE registry that renders the help, builds the
// per-area usage lines, and tells the entry point whether a command needs the
// engine (mion-bin/mion + the marker/plugin dists) built first. A command exists only
// if it has a row here; the area dispatchers look their sub up in this table
// before running it, so help, usage and the build gate can never drift apart.
//
// Row shape:
//   name     the sub-command word (the area's own flags live on the area)
//   args     positional hint shown after the name, e.g. '<suite…>'
//   summary  one plain sentence, what it does
//   flags    [[spec, help]] pairs; a spec with a value reads '--one <name>'
//   build    the gate switch: false = never builds; a function of the args after
//            the sub = decided per call; absent = builds (the safe default)
//   commands nested verbs (bench servers <verb>) with the same row shape
// An area sets `bareHelp: true` when its no-sub form only prints its help (core,
// website, container, release, card), as opposed to being a real run (bench, env);
// such an area never builds on a bare call.
//
// Plain module, no side effects: the tests import it directly.

import {existsSync, readdirSync} from 'node:fs';
import {join} from 'node:path';
import {styleText} from 'node:util';
import {REPO_ROOT} from './env.mjs';

export const CLI = 'miondevx';
export const HELP_WIDTH = 100;
const NAME_COL_CAP = 28;
const SUMMARY_MIN = 40;
const HELP_FLAGS = new Set(['help', '-h', '--help']);

export const hasFlag = (args, ...names) => args.some((arg) => names.includes(arg));
export const isHelpFlag = (arg) => HELP_FLAGS.has(arg);

const noBuild = {build: false};
const bareHelp = {bareHelp: true};

// The e2e lanes consume the packed tarballs. In CI they run on a checkout with
// NO Go submodule (the tarballs come from the build job as an artifact), so the
// gate must not demand the engine there; on a dev host with no tarballs the
// lane packs them itself, which builds the @mionjs/* dists through the devtools
// plugin and so DOES need mion-bin/mion first. `tarballs` is injectable for the test.
export const tarballsPresent = () => {
  const dir = join(REPO_ROOT, 'tarballs');
  return existsSync(dir) && readdirSync(dir).some((file) => file.endsWith('.tgz'));
};
const flagValue = (args, flag) => {
  const at = args.findIndex((arg) => arg === flag || arg.startsWith(`${flag}=`));
  if (at === -1) return undefined;
  return args[at].includes('=') ? args[at].slice(flag.length + 1) : args[at + 1];
};
// e2e packs when asked (--pack) or when nothing is packed yet, except on the
// post-publish road (--backend npm), which installs the LIVE packages instead.
export const e2ePacksItself = (args, {tarballs = tarballsPresent()} = {}) => hasFlag(args, '--pack') || (!tarballs && flagValue(args, '--backend') !== 'npm');
// drizzle-e2e packs only when nothing is packed yet (it repacks stale tarballs
// on its own, which assumes a built host, as it always did).
export const drizzleE2ePacksItself = (args, {tarballs = tarballsPresent()} = {}) => !tarballs;

export const AREAS = {
  core: {
    summary: 'the engine (Go resolver + TS marker/plugin)',
    ...bareHelp,
    commands: [
      {
        name: 'build',
        args: '[targets…]',
        summary: 'build the binary + dev dists if stale (go|extract|digest|linux-go|linux-extract|marker-dist|plugin-dist|uws|all)',
        flags: [
          ['--trust-stamp', 'skip the reference build when mion-bin/.mion.stamp matches (the gate and the pre-hooks)'],
          ['--cache-key', 'print the CI cache key of the prebuilt Go binaries, build nothing (needs no Go)'],
          ['--digest-cache-key', 'print the CI cache key of mion-bin/code-digest, build nothing (needs no Go)'],
        ],
        ...noBuild,
      },
      {name: 'smoke', summary: 'end-to-end smoke of the resolver + devtools'},
      {
        name: 'lanes',
        args: '[lane…]',
        summary: 'which CI lanes this tree needs: one hash per lane over the paths that feed it',
        flags: [
          ['--decide <lane…>', 'decide those lanes and print the verdict as JSON'],
          ['--candidates <lane…>', 'print the marker keys that could prove those lanes green (CI looks each one up)'],
          ['--green-keys <file>', 'the marker keys already recorded green (CI passes the cache listing)'],
          ['--github', 'also write a table to $GITHUB_STEP_SUMMARY'],
          ['--out <file>', 'write the verdict JSON to a file instead of printing it'],
          ['--ref <ref>', 'hash that tree instead of HEAD'],
        ],
        ...noBuild,
      },
      {
        name: 'test-batches',
        summary: 'the batched whole vitest suite (what test:ci runs)',
        flags: [
          ['--check', 'gate the batches against vitest.config.ts (the CI drift gate, no build)'],
          ['--list', 'print the batches and stop'],
        ],
        build: (args) => !hasFlag(args, '--check', '--list'),
      },
      {
        name: 'test-pr',
        summary: 'vitest over only the packages a branch changed, plus every package that depends on them',
        flags: [
          ['--base <ref>', 'diff from its merge-base with HEAD (default origin/main); commits only'],
          ['--list', 'print the plan and stop'],
          ['--skip-passed', 'also skip the files already passed at their exact code (see test-skip)'],
          ['--project <name>', 'narrow the plan to this vitest project (repeatable, needs --skip-passed)'],
          ['--skip-project <name>', 'drop this vitest project from the plan (repeatable, needs --skip-passed)'],
        ],
        build: (args) => !hasFlag(args, '--list'),
      },
      {
        name: 'test-skip',
        args: '[filters…]',
        summary: 'vitest over only the files whose compiled code changed since they last passed',
        flags: [
          ['--project <name>', 'limit to a vitest project (repeatable)'],
          ['--skip-project <name>', 'leave a vitest project out (repeatable)'],
          ['--exclude <glob>', 'leave files out (repeatable)'],
          ['--store <file>', 'the passed list (default node_modules/.cache/mion/vitest-passed.json)'],
          ['--keys <file>', 'write every file key and why a file never caches, run nothing (debugging)'],
          ['--audit', 'run every file, and fail when one the passed list would have skipped fails (CI on main)'],
        ],
      },
      {
        name: 'output-compare',
        summary: 'render everything mion generates with the base and the head binary, compare every byte',
        flags: [
          ['--base <ref>', 'build the base binary from its merge-base with HEAD (default origin/main)'],
          ['--quick', 'only run-types code and ts, no warm pass'],
          ['--variant <program/variant>', 'only this run (repeatable; see --list)'],
          ['--no-warm', 'skip the warm pass on the disk cache the head run filled'],
          ['--jobs <n>', 'run at most n compiles at once (default: what memory and cores allow)'],
          ['--self-check', 'head against head: proves the runs are deterministic'],
          ['--keep', 'keep the results after SAME (always kept after DIFFERENT)'],
          ['--list', 'print the runs and stop'],
        ],
        build: (args) => !hasFlag(args, '--list'),
      },
      {
        name: 'behaviour-compare',
        summary: 'run the functions the base and the head binary generate for the same random types on the same values, fail on any other answer',
        flags: [
          ['--base <ref>', 'build the base binary from its merge-base with HEAD (default origin/main)'],
          ['--variant <name>', 'only this way of generating (repeatable; see --list)'],
          ['--seed <text>', 'draw other types and values (default mion)'],
          ['--types <n>', 'how many random types, beside the fixed ones (default 150)'],
          ['--type <id>', 'only this type of the corpus, as a report names it (repeatable)'],
          ['--jobs <n>', 'run at most n processes at once, never under 2 (default: what memory and cores allow)'],
          ['--self-check', 'head against head: proves the runs are deterministic'],
          ['--accept-differences', 'list every difference and pass, for a change that is meant'],
          ['--summary <file>', 'append the result to this markdown file'],
          ['--keep', 'keep the compiled corpus'],
          ['--list', 'print the variants and stop'],
        ],
        build: (args) => !hasFlag(args, '--list'),
      },
      {
        name: 'go-shard',
        args: '<i>/<n>',
        summary: 'shard i of n of the Go suite: the slow packages split by test, the rest whole (what CI runs)',
        flags: [['--list', "print the shard's go test commands and stop"]],
        build: (args) => !hasFlag(args, '--list'),
      },
      {
        name: 'test-bun',
        summary: "platform-bun's bun:test suites, gated so a swallowed file cannot read as green (what test:bun runs)",
      },
      {
        name: 'typecheck-coverage',
        summary: 'gate: every package under packages/ runs a typecheck:test script',
        flags: [['--check', 'gate only, no listing (what the root typecheck runs first)']],
        ...noBuild,
      },
      {
        name: 'tsgo-check',
        summary: 'gate: mion compile --no-emit (tsgo) reports no TypeScript error in any project a package or root script names with -p',
      },
      {
        name: 'fuzz',
        args: '<suite…>',
        summary: 'run fuzz lanes: unit|value|types|nondata|roundtrip|jsonsize|typedemit|cloning|elision|secjson|secformat|secgen|sechttp|sidecar|patterngen|convert|convertcli|apiids|apitypes|drizzletypes|all',
        flags: [
          ['--quick', 'the per-PR budget tier (ci.yml)'],
          ['--soak', 'the release tier (release-gate.yml / fuzz-soak.yml)'],
        ],
      },
      {
        name: 'fuzz-lanes',
        summary: "print the soak lane list as JSON (the workflows' matrix source)",
        flags: [['--all', 'include the lanes that soak in a workflow of their own (soakWorkflow)']],
        ...noBuild,
      },
      {
        name: 'codegen',
        args: '[all|<target>...]',
        summary: 'regenerate the Go→TS mirrors, the pure-fn ids and the sidecar bundle (one or more targets)',
        flags: [['--check', 'regenerate, then fail if a committed output drifted']],
      },
      {
        name: 'drizzle-manifest',
        summary: 'refresh the drizzle proxy column manifests from drizzle-orm',
        flags: [
          ['--check', 'CI gate: drift + pending entries + migrated-wrapper coverage'],
          ['--pending', 'list the entries awaiting review'],
        ],
        ...noBuild,
      },
      {
        name: 'converted-suites',
        summary: 'convert the suite tree into the builders form, run it, remove it',
        flags: [
          ['--target <form>', 'the form to convert into'],
          ['--keep', 'keep the converted tree afterwards'],
          ['--refusals-only', 'check the refusal count and that each is documented, skip the test run'],
        ],
      },
      {
        name: 'scriptc-suites',
        summary: 'build the covered suites as scriptc binaries, run them, compare with node',
        flags: [
          ['--suite <name>', 'only this suite (validation/Atomic, features/brand, or prefix ending in /)'],
          ['--fixed-tuples', 'run only the --fixed-tuples pass'],
          ['--strict', 'run only the strict scriptc (--target scriptc + --strict --tier static-only) pass'],
          ['--no-batch', 'build each feature suite in its own binary'],
          ['--recheck-flags', 'check whether pinned no-run / no-compile flags are still needed'],
          ['--keep', 'keep the copies, typed output and binaries afterwards'],
        ],
      },
      {
        name: 'drizzle-suites',
        summary: "fetch + sha256-verify drizzle's own integration suites at the pinned tag",
        flags: [
          ['--record', 're-pin at a new tag'],
          ['--check', 'verify the pin without downloading'],
        ],
        ...noBuild,
      },
      {
        name: 'drizzle-translate',
        summary: 'translate those suites onto the slim packages (no container, no database)',
        flags: [
          ['--to-types', 'convert the translated tree again onto the pure-type road'],
          ['--keep', 'keep the translated tree afterwards'],
        ],
      },
      {
        name: 'bump-tsgolint',
        args: '[<rev>]',
        summary: 'move the tsgolint/typescript-go pin (default: latest release), re-patch, rebuild + test',
        flags: [['--skip-tests', 'rebuild only, skip the test run']],
        ...noBuild,
      },
      {
        name: 'ensure-tsgolint',
        summary: 'check the submodule out to tsgolint.pin.json + re-apply the shim patches',
        flags: [['--check', 'verify only, change nothing']],
        ...noBuild,
      },
    ],
  },
  website: {
    summary: 'the docs site (one Nuxt install, three subsites: /rpc, /runtypes, /benchmarks)',
    ...bareHelp,
    commands: [
      {name: 'dev', summary: 'hot-reload docs server on :3000', flags: [['--agent', 'agent mode on :3100'], ['--notes', 'add the review notes tool (off by default)']]},
      {
        name: 'build',
        summary: 'build the docs site WITH the benchmarks',
        flags: [
          ['--no-bench', 'reuse the recorded benchmark data'],
          ['--quick', 'the short benchmark run'],
          ['--ssr', 'server build instead of static generate'],
          ['--skip-playground', 'skip the playground WASM build'],
          ['--notes', 'add the review notes tool (off by default)'],
        ],
      },
      {name: 'preview', summary: 'serve the static site locally, regenerating it first', flags: [['--no-build', 'serve the existing .output/public as-is'], ['--notes', 'add the review notes tool (off by default)']]},
      {
        name: 'check',
        summary: 'serves-a-page smoke of the dev container',
        flags: [
          ['--docs', 'also verify code-import + twoslash rendering'],
          ['--static', 'serve the BUILT site + assert every benchmark page renders (no build)'],
        ],
        build: (args) => !hasFlag(args, '--static'),
      },
      {name: 'test-counts', summary: "recount the homepage's test tiles (vitest list + go test -list)", flags: [['--check', 'fail instead of writing']]},
      {name: 'client-size', summary: "remeasure the home page's @mionjs/client size (bundled, minified, gzipped)", flags: [['--check', 'fail instead of writing']]},
      {name: 'container-build', summary: 'container-only prod build (not the full pipeline)', flags: [['--notes', 'add the review notes tool (off by default)']]},
      {name: 'shell', summary: 'debug shell inside the website container', ...noBuild},
    ],
  },
  bench: {
    summary: 'the validation benchmarks (bare = the default run)',
    flags: [
      ['--one <name>', 'one competitor'],
      ['--full', 'the full matrix'],
      ['--website', 'the website subset'],
      ['--build-only', 'build the lanes, measure nothing'],
      ['--quick', 'the short run'],
      ['--rounds <n>', 'interleaved rounds per competitor (default 3)'],
      ['--only <a,b>', 'only these competitors (the default run, typecheck, smoke and build)'],
    ],
    commands: [
      {name: 'audit', summary: 'audit every competitor map'},
      {name: 'typecheck', summary: 'compile every competitor map in the image (totality gate)'},
      {name: 'engine-check', summary: 'check the engine inside the image'},
      {name: 'typecost', summary: 'type-cost benchmark'},
      {name: 'compiletime', summary: 'compile-time benchmark'},
      {name: 'serialization', summary: 'serialization benchmark'},
      {name: 'parse', summary: 'parse benchmark (wire object decode + validate)'},
      {name: 'typed-validation', summary: 'typed-input validation benchmark (scriptc vs Node)'},
      {name: 'transform-wire', summary: 'the transform wire benchmark'},
      {name: 'smoke', summary: 'smoke the benchmark image'},
      {name: 'prep', summary: 'build the engine + the Linux ELFs the image mounts'},
      {name: 'build', args: '[name]', summary: 'build the lanes'},
      {name: 'capture-env', summary: 'record the machine the numbers came from'},
      {name: 'shell', summary: 'debug shell inside the benchmark container'},
      {
        name: 'servers',
        args: '<verb>',
        summary: 'the mion HTTP server benchmarks (own image)',
        flags: [
          ['--quick', 'one short round (noisy, never publish)'],
          ['--rounds <n>', 'rounds per lane (default 4, 3 on the ~4 MB payload); gcprobe: rounds per label (default 3)'],
        ],
        commands: [
          {name: 'one', args: '<app>', summary: 'one app'},
          {name: 'suite', args: '<key>', summary: 'one suite'},
          {name: 'sweep', args: '[app]', summary: 'the payload sizes for every app, or for one'},
          {name: 'repeat', args: '<app> [suite]', summary: "run one lane's rounds and fail when their spread passes MION_BENCH_TOLERANCE"},
          {
            name: 'gcprobe',
            summary: 'measure this build on memory with the V8 GC trace, saved under a label',
            flags: [
              ['--label <name>', 'name this run saves its rounds under (default current)'],
              ['--compare <a b>', 'print the range table for two saved labels, running nothing'],
              ['--lanes <a,b>', 'lanes to run (default mion,mion.bun)'],
              ['--sizes <a,b>', 'payload sizes to run (default huge)'],
            ],
          },
          {name: 'build', summary: 'build the mion app lanes'},
          {name: 'prep', summary: 'build the engine + the Linux ELF the image mounts'},
          {name: 'website', summary: 'the website subset'},
          {name: 'gen-docs', summary: 'regenerate the server benchmark docs', ...noBuild},
          {
            name: 'aggregate',
            summary: 'aggregate recorded runs',
            flags: [['--compare <before after>', 'print the change between two results dirs (before, after), lane by lane']],
            ...noBuild,
          },
          {name: 'shell', summary: 'debug shell inside the mion-bench container'},
          {name: 'build-image', summary: 'build the mion-bench image', ...noBuild},
          {name: 'login', summary: 'log in to GHCR', ...noBuild},
          {name: 'push', summary: 'push the mion-bench image', ...noBuild},
          {name: 'pull', summary: 'pull the mion-bench image', ...noBuild},
          {name: 'clean', summary: 'remove the run artifacts', ...noBuild},
        ],
      },
    ],
  },
  release: {
    summary: 'npm publish + the site build (CI stages to npm; a maintainer approves with 2FA)',
    ...bareHelp,
    commands: [
      // preflight (and so the chain) opens with a hard clean that wipes bin/ and the
      // dists, then builds them itself: gating it first would build to throw away.
      {
        name: 'all',
        summary: 'the chain: preflight -> npm publish -> site build (bare `release` only prints this help)',
        flags: [
          ['--preflight-only', 'stop after preflight'],
          ['--no-website', 'skip the site build'],
          ['--dry-run', 'print the plan, run nothing'],
        ],
        ...noBuild,
      },
      {name: 'preflight', summary: 'fresh install, engine build, then the full lint + test run before a publish', ...noBuild},
      {name: 'npm', summary: 'the interactive npm publish (bumps, commits, tags)', ...noBuild},
      {name: 'website', summary: 'the full site build (generate)'},
      {name: 'bump', args: '<version>', summary: 'bump the lockstep version', ...noBuild},
      {name: 'dists', summary: 'build every package dist'},
      {
        name: 'binaries',
        summary: 'cross-build the per-platform resolver binaries',
        flags: [
          ['--host-only', "only this machine's platform (the drizzle-e2e lane); a release needs all seven"],
          ['--cache-key', 'print the CI cache key of the selected binaries, build nothing (needs no Go)'],
        ],
        ...noBuild,
      },
      {name: 'pack', summary: 'pack the tarballs from the built dists', ...noBuild},
      {name: 'tarballs', summary: 'stage-publish the packed tarballs (the pnpm-free CI publish job)', ...noBuild},
      {name: 'unpublish', summary: 'unpublish one version', ...noBuild},
      {
        name: 'stage-approve',
        summary: 'approve the staged packages (one 2FA prompt, leaves first), then dispatch the site deploy',
        flags: [
          ['--dry-run', 'print what would be approved'],
          ['--no-deploy', 'skip the site deploy dispatch'],
          ['--deploy-only', 'only dispatch the site deploy'],
          ['--reuse-benchmarks', "have the site deploy reuse the dry run's benchmarks (same tree only)"],
        ],
        ...noBuild,
      },
      {name: 'verify-live', summary: "deploy guard: fail unless the tree's version is LIVE on npm (all packages)", ...noBuild},
      {name: 'notes', args: '<version>', summary: "print that version's CHANGELOG.md section (the GitHub Release body)", ...noBuild},
      {
        name: 'check-drizzle-versions',
        summary: 'guard: the drizzle package versions, peer ranges and manifests match the installed drizzle-orm',
        flags: [['--changes', 'also list which packages are due a patch bump']],
        ...noBuild,
      },
      {
        name: 'manual-publish',
        summary: 'first-publish bootstrap: build + npm login + publish everything LIVE (resumable)',
        flags: [
          ['--skip-build', 'publish what is built'],
          ['--dry-run', 'print the plan'],
          ['--yes', 'no prompts'],
        ],
        ...noBuild,
      },
      {
        name: 'e2e',
        summary: 'pre-publish e2e: containerized verdaccio + the bundler matrix + the mion consumer lanes + host smoke',
        build: (args) => e2ePacksItself(args),
        flags: [
          ['--backend <container|host-npx|npm>', 'where the registry runs; npm = the LIVE packages (post-publish)'],
          ['--pack', 'repack the tarballs first'],
          ['--registry <url>', 'registry for --backend npm'],
          ['--version <v>', 'version for --backend npm'],
          ['--no-matrix', 'skip the bundler matrix'],
          ['--no-mion', 'skip the @mionjs/* consumer + bun lanes'],
        ],
      },
      {
        name: 'drizzle-e2e',
        summary: "drizzle's own suites translated onto the slim packages, run against real postgres / mysql / sqlite",
        flags: [['--dialect <pg|mysql|sqlite|d1|durable>', 'one lane (default: all)']],
        build: (args) => drizzleE2ePacksItself(args),
      },
    ],
  },
  container: {
    summary: 'the podman images: website, e2e, mion-bench, drizzle-pg, drizzle-mysql, drizzle-sqlite, drizzle-cloudflare',
    ...noBuild,
    ...bareHelp,
    commands: [
      {name: 'build-image', args: '[target]', summary: 'build one image, or ALL SEVEN'},
      {name: 'ensure', args: '[target]', summary: 'pull or build the image if missing'},
      {name: 'login', summary: 'log in to GHCR'},
      {name: 'push', args: '[target]', summary: 'push one image, or ALL SEVEN'},
      {name: 'pull', args: '[target]', summary: 'pull one image, or ALL SEVEN'},
      {name: 'lock', summary: 'refresh the image lock file'},
      {name: 'clean', args: '[target]', summary: 'remove one image, or ALL SEVEN'},
    ],
  },
  card: {
    summary: 'shareable cards: Vue components rendered to PNG, or exported to the website',
    ...noBuild,
    ...bareHelp,
    commands: [
      {name: 'new', args: '<name>', summary: 'scaffold a code card in tools/code-card/cards/', flags: [['--tmp', 'in tmp/ instead (git ignores it)']]},
      {
        name: 'shot',
        args: '<name|path…>',
        summary: 'check the layout and render cards to PNG (2400px wide), next to each card by default',
        flags: [
          ['--all', 'every card in cards/'],
          ['--out <dir>', 'write the PNGs there'],
        ],
      },
      {
        name: 'serve',
        summary: 'preview service: a card list, live pages with play / pause / replay, PNG downloads',
        flags: [['--port <n>', 'port (default 4400)']],
      },
      {
        name: 'export',
        args: '<name…>',
        summary: 'write cards, their stylesheet, fonts and player to the website (container/website/site-layers/shared/app/data/cards/)',
        flags: [['--all', 'every card in cards/']],
      },
      {name: 'test', summary: 'type check + tests of tools/code-card (no CI lane runs them)'},
      {name: 'install-browser', summary: "install Playwright's Chromium if missing (both setups run it)"},
    ],
  },
  env: {
    summary: 'env var status (bare = every known var + the .env.sample mirror check)',
    flags: [['--create-env', 'create .env from .env.sample if it does not exist']],
    ...noBuild,
    commands: [
      {name: 'push-image', summary: 'verify the vars `container push` needs (GHCR token)'},
      {name: 'publish-npm', summary: 'info: NPM_TOKEN is for the local publish + the CI stage secret'},
      {name: 'deploy-website', summary: 'info: the Cloudflare secrets live in GitHub, not .env'},
    ],
  },
};

// Top-level verbs that are not areas.
export const TOP = [
  {name: 'verify', summary: 'build if stale, then lint + typecheck + format check'},
  {
    name: 'typecheck',
    summary: "typecheck every package against its specs (the slice of `verify` on its own)",
    flags: [['--package <name>', 'one package only, short or full name (router, @mionjs/router)']],
  },
  {name: 'fmt', summary: 'format (oxfmt + prettier + gofmt)', flags: [['--check', 'read-only']], ...noBuild},
  {
    name: 'clean',
    summary: 'hard clean: dists, caches, run artifacts + node_modules',
    flags: [
      ['--keep-deps', 'keep node_modules'],
      ['--dry-run', 'list, delete nothing'],
      ['--deep', 'reinstall afterwards'],
    ],
    ...noBuild,
  },
];

// ── lookup ──────────────────────────────────────────────────────────────────

const flagWord = (spec) => spec.split(' ')[0];
const flagTakesValue = (spec) => spec.includes(' ');

// The first positional after the area's own flags (a valued area flag swallows the
// token after it, so `<area> --flag value <command>` still finds the command).
function firstPositional(area, args) {
  const valued = new Set((area?.flags ?? []).filter(([spec]) => flagTakesValue(spec)).map(([spec]) => flagWord(spec)));
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (valued.has(arg)) {
      i++;
      continue;
    }
    if (arg.startsWith('-')) continue;
    return {sub: arg, rest: args.slice(i + 1)};
  }
  return {sub: undefined, rest: []};
}

export const commandNames = (area) => (AREAS[area]?.commands ?? []).map((row) => row.name);
export const lookup = (area, sub) => (AREAS[area]?.commands ?? []).find((row) => row.name === sub);

// The usage line for an area, built from the rows so it cannot disagree with them.
export const usage = (area) => `usage: ${CLI} ${area} <${commandNames(area).join('|')}>  (run \`pnpm ${CLI} ${area} --help\` for the flags)`;

// Every positional word is a codegen target, not just the first.
export const codegenTargets = (args, known) => {
  const words = args.filter((arg) => !arg.startsWith('-'));
  const names = words.length === 0 || words.includes('all') ? known : words;
  return {names, unknown: words.filter((word) => word !== 'all' && !known.includes(word))};
};

// A bare area word (`miondevx website`, nothing after it) prints that area's help
// when the area says so; bench and env keep their bare form as a real run.
export const bareShowsHelp = (verb, rest = []) => Boolean(AREAS[verb]?.bareHelp) && rest.length === 0;

// Does this invocation need the engine built first? An unknown area or command
// answers false: the dispatchers look every sub up in this table before running
// it, so an unregistered word can only end in the usage error, and building
// first would just make a typo cost a link. A bare area builds unless its bare
// form only prints help (`bareHelp`); a nested verb list (bench servers)
// inherits its parent.
export function needsEngine(verb, rest = []) {
  if (verb === undefined || isHelpFlag(verb)) return false;
  if (rest.some(isHelpFlag)) return false;
  const top = TOP.find((row) => row.name === verb);
  if (top) return rowNeedsEngine(top, rest, true);
  const area = AREAS[verb];
  if (!area) return false;
  if (area.build === false) return false;
  return commandsNeedEngine(area, area.commands, rest, true);
}

function commandsNeedEngine(scope, commands, args, fallback) {
  const {sub, rest} = firstPositional(scope, args);
  if (sub === undefined) return scope.bareHelp ? false : fallback;
  const row = commands.find((candidate) => candidate.name === sub);
  if (!row) return false;
  if (row.commands) return commandsNeedEngine(row, row.commands, rest, rowNeedsEngine(row, rest, true));
  return rowNeedsEngine(row, rest, true);
}

function rowNeedsEngine(row, args, fallback) {
  if (row.build === false) return false;
  if (typeof row.build === 'function') return Boolean(row.build(args));
  return fallback;
}

// ── help ────────────────────────────────────────────────────────────────────

// Wrap `text` to `width` columns, continuation lines indented by `indent`.
function wrap(text, width, indent) {
  const words = text.split(' ').flatMap((word) => splitLong(word, width));
  const lines = [];
  let line = '';
  for (const word of words) {
    if (line && line.length + 1 + word.length > width) {
      lines.push(line);
      line = word;
    } else line = line ? `${line} ${word}` : word;
  }
  if (line) lines.push(line);
  return lines.map((row, i) => (i === 0 ? row : `${' '.repeat(indent)}${row}`)).join('\n');
}

// A token wider than the line (the fuzz suite list) breaks after a '|'.
function splitLong(word, width) {
  if (word.length <= width || !word.includes('|')) return [word];
  const parts = [];
  let current = '';
  for (const piece of word.split('|')) {
    const next = current ? `${current}|${piece}` : piece;
    // +1: a broken part keeps its trailing '|'.
    if (current && next.length + 1 > width) {
      parts.push(`${current}|`);
      current = piece;
    } else current = next;
  }
  if (current) parts.push(current);
  return parts;
}

const label = (row) => (row.args ? `${row.name} ${row.args}` : row.name);

// The help palette: area words, command names, and the help text (summaries,
// flag help, the footer) each get their own look; flag specs stay plain, so the
// help text reads a shade darker than the options it describes. Widths and
// padding are always computed on the plain text, the paint goes on afterwards.
const PALETTE = {area: ['bold', 'cyan'], command: 'green', flag: [], text: 'dim', banner: 'bold'};
const painter = (color) => (kind, text) => (color && text && PALETTE[kind].length ? styleText(PALETTE[kind], text, {validateStream: false}) : text);
// Colour on when stdout is a colour terminal (styleText's own NO_COLOR / TTY check).
export const stdoutHasColor = () => styleText('dim', 'x', {stream: process.stdout}) !== 'x';

// `name args` with only the name painted, padded to `col` on the plain width.
function paintLabel(row, kind, col, paint) {
  const name = label(row);
  const shown = row.args ? `${paint(kind, row.name)} ${row.args}` : paint(kind, row.name);
  return `${shown}${' '.repeat(Math.max(0, col - name.length))}`;
}

// The name column of a listing: wide enough for every label and every flag spec
// (flags sit 4 deeper, nested verbs 4 deeper again), capped so one long label
// cannot push every summary to the right; a wider label overflows onto its own line.
function nameColumn(rows, flags = [], withFlags = true, depth = 0) {
  const widths = rows.map((row) => label(row).length + depth * 4);
  if (withFlags) {
    for (const [spec] of flags) widths.push(spec.length + 4 + depth * 4);
    for (const row of rows) {
      for (const [spec] of row.flags ?? []) widths.push(spec.length + 4 + depth * 4);
      if (row.commands) widths.push(nameColumn(row.commands, row.flags, true, depth + 1));
    }
  }
  return Math.min(NAME_COL_CAP, Math.max(...widths, 1));
}

// One `  name args   summary` line (+ its flag lines when `withFlags`). A label
// wider than the column pushes the summary to its own line under it.
function renderRow(row, col, withFlags, indent, paint) {
  const textCol = indent + col + 2;
  const width = Math.max(SUMMARY_MIN, HELP_WIDTH - textCol);
  const out = [];
  const summary = paint('text', wrap(row.summary, width, textCol));
  if (label(row).length > col) out.push(`${' '.repeat(indent)}${paintLabel(row, 'command', 0, paint)}`, `${' '.repeat(textCol)}${summary}`);
  else out.push(`${' '.repeat(indent)}${paintLabel(row, 'command', col, paint)}  ${summary}`);
  if (withFlags) for (const [spec, help] of row.flags ?? []) out.push(renderFlag(spec, help, col, indent, paint));
  if (withFlags && row.commands) for (const nested of row.commands) out.push(renderRow(nested, col - 4, true, indent + 4, paint));
  return out.join('\n');
}

function renderFlag(spec, help, col, indent, paint) {
  const flagIndent = indent + 4;
  const textCol = indent + col + 2;
  const width = Math.max(SUMMARY_MIN, HELP_WIDTH - textCol);
  const pad = Math.max(1, textCol - flagIndent - spec.length);
  const text = paint('text', wrap(help, width, textCol));
  if (spec.length + flagIndent >= textCol) return `${' '.repeat(flagIndent)}${paint('flag', spec)}\n${' '.repeat(textCol)}${text}`;
  return `${' '.repeat(flagIndent)}${paint('flag', spec)}${' '.repeat(pad)}${text}`;
}

function renderArea(name, area, withFlags, paint) {
  const rows = area.commands;
  const col = nameColumn(rows, area.flags, withFlags);
  const out = [`${paint('area', name)}${' '.repeat(Math.max(0, 9 - name.length))} ${paint('text', wrap(area.summary, HELP_WIDTH - 10, 10))}`];
  if (withFlags) for (const [spec, help] of area.flags ?? []) out.push(renderFlag(spec, help, col, 2, paint));
  for (const row of rows) out.push(renderRow(row, col, withFlags, 2, paint));
  return out.join('\n');
}

// No area: every area, one line per command, no flags. With an area: that area
// only, each command followed by one indented line per flag. Plain text unless
// `color` asks for the palette (the entry point passes stdoutHasColor()).
export function renderHelp(area, {color = false} = {}) {
  const paint = painter(color);
  if (area) {
    if (!AREAS[area]) throw new Error(`unknown area '${area}'`);
    return `${renderArea(area, AREAS[area], true, paint)}\n`;
  }
  const banner = `${paint('banner', CLI)} — the mion monorepo dev CLI  ${paint('text', `(run as: pnpm ${CLI} <area> <command>)`)}`;
  const sections = Object.entries(AREAS).map(([name, def]) => renderArea(name, def, false, paint));
  const col = nameColumn(TOP);
  const top = TOP.map((row) => renderRow(row, col, false, 0, paint)).join('\n');
  const footer = paint('text', `Every command builds mion-bin/mion + the dev dists first when it needs them.\nFlags: pnpm ${CLI} <area> --help, or a bare \`pnpm ${CLI} <area>\``);
  return `${banner}\n\n${sections.join('\n\n')}\n\n${top}\n\n${footer}\n`;
}

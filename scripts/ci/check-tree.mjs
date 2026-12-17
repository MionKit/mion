// check-tree.mjs — the repo hygiene sweeps that read EVERY tracked file. They run from the
// always-on `lanes` job (git plus node, no install, no build), never from a gated vitest lane:
// lanes skip by content (scripts/ci/lanes.mjs) and exclude the docs/, .claude/ and root prose
// paths a sweep reads. repo-contracts.test.ts unit-tests the rules by importing these functions.
// Usage: `pnpm run check:tree`, or `node scripts/ci/check-tree.mjs`.
import {closeSync, existsSync, openSync, readFileSync, readSync} from 'node:fs';
import {join, posix} from 'node:path';
import {staleCards} from '../lib/card-manifest.mjs';
import {REPO_ROOT} from '../lib/env.mjs';
import {lockstepDrift} from '../lib/workspace-dirs.mjs';
import {capture, die, note, reportCliError, success} from '../lib/proc.mjs';

// A path under docs/todos/ or docs/done/ (or a feature-<slug>/ folder in them) ending in a spec filename.
// Specs get deleted, so any reference to one rots; the rule is that nothing names them.
export const SPEC_REFERENCE = /docs\/(todos|done)\/(feature-[a-z0-9-]+\/)?[a-z0-9-]+\.md/;
// Where naming a spec is legitimate: the two spec directories themselves, the
// changelog (history), the vendored submodule and every isolated dependency tree.
export const SPEC_REFERENCE_EXEMPT = /^(docs\/(todos|done)\/|CHANGELOG\.md$|ts-go-runtypes\/third_party\/)|(^|\/)(_deps|node_modules)\//;

// Pure over (path, text) so the rule is testable without a checkout.
export const specReferenceOffenders = (entries) =>
  entries
    .filter(({file}) => !SPEC_REFERENCE_EXEMPT.test(file))
    .filter(({text}) => SPEC_REFERENCE.test(text))
    .map(({file}) => file);

// -I skips binaries, and git grep only sees tracked files, so ignored build output
// never trips any of this.
const grepFiles = (args) =>
  capture('git', ['grep', '-I', '-l', ...args], {cwd: REPO_ROOT})
    .stdout.trim()
    .split('\n')
    .filter(Boolean);

export function specReferences() {
  const candidates = grepFiles(['-E', SPEC_REFERENCE.source, '--', '.']);
  return specReferenceOffenders(candidates.map((file) => ({file, text: readFileSync(join(REPO_ROOT, file), 'utf8')})));
}

// The packages moved out of a separate repository and the old URL kept surviving in
// package.json fields and READMEs. docs/ is exempt: it records history. The needle is
// split so this file never matches itself.
export function oldRepoReferences() {
  return grepFiles([['MionKit', 'ts-run-types'].join('/'), '--', '.', ':!docs', ':!ts-go-runtypes/third_party']);
}

// A literal NUL makes git classify a file as BINARY: no line diffs, no auto-merge.
// Two files carried one, and the rtUtils.ts one blocked a rebase.
const NUL_SCANNED = ['*.ts', '*.tsx', '*.js', '*.mjs', '*.cjs', '*.go', '*.json', '*.md'];

export function nulBytes() {
  const listed = capture('git', ['ls-files', '-z', '--', ...NUL_SCANNED], {cwd: REPO_ROOT, maxBuffer: 64 * 1024 * 1024});
  if (listed.status !== 0) die(`git ls-files failed: ${listed.stderr.trim()}`);
  const files = listed.stdout
    .split('\0')
    .filter(Boolean)
    .filter((file) => !file.startsWith('ts-go-runtypes/third_party/') && !file.includes('/testdata/'));
  // A sweep that silently matched nothing would pass forever; the floor catches it.
  if (files.length < 500) die(`the NUL sweep listed only ${files.length} files, so its pathspecs stopped matching`);
  // git ls-files lists the INDEX, so a deleted but unstaged file is listed and absent from disk.
  return files.filter((file) => existsSync(join(REPO_ROOT, file)) && readFileSync(join(REPO_ROOT, file)).includes(0));
}

// A committed `go build` output (3.2 MB) once cost every clone until history was rewritten.
const EXECUTABLE_MAGIC = [
  [0x7f, 0x45, 0x4c, 0x46], // ELF
  [0xfe, 0xed, 0xfa, 0xce], // Mach-O 32-bit
  [0xfe, 0xed, 0xfa, 0xcf], // Mach-O 64-bit
  [0xce, 0xfa, 0xed, 0xfe], // Mach-O 32-bit, reversed byte order
  [0xcf, 0xfa, 0xed, 0xfe], // Mach-O 64-bit, reversed byte order
  [0xca, 0xfe, 0xba, 0xbe], // Mach-O universal
];

export function isCompiledExecutable(header, mode) {
  if (EXECUTABLE_MAGIC.some((magic) => magic.every((byte, i) => header[i] === byte))) return true;
  // `MZ` also opens ordinary text, so PE only counts with the executable bit.
  return mode === '100755' && header[0] === 0x4d && header[1] === 0x5a;
}

export function compiledExecutables() {
  const listed = capture('git', ['ls-files', '-z', '--stage'], {cwd: REPO_ROOT, maxBuffer: 64 * 1024 * 1024});
  if (listed.status !== 0) die(`git ls-files failed: ${listed.stderr.trim()}`);
  const entries = listed.stdout
    .split('\0')
    .filter(Boolean)
    .map((line) => {
      const [meta, file] = line.split('\t');
      return {mode: meta.split(' ')[0], file};
    })
    // Symlinks and submodule pointers have no bytes of their own to read.
    .filter(({mode}) => mode !== '120000' && mode !== '160000')
    .filter(({file}) => !file.startsWith('ts-go-runtypes/third_party/') && !/(^|\/)(_deps|node_modules)\//.test(file));
  if (entries.length < 500) die(`the executable sweep listed only ${entries.length} files, so git ls-files stopped matching`);
  const header = Buffer.alloc(4);
  return entries
    // Same reason as the NUL sweep: a staged-but-deleted path is listed and absent.
    .filter(({file}) => existsSync(join(REPO_ROOT, file)))
    .filter(({mode, file}) => {
      const fd = openSync(join(REPO_ROOT, file), 'r');
      try {
        return readSync(fd, header, 0, 4, 0) === 4 && isCompiledExecutable(header, mode);
      } finally {
        closeSync(fd);
      }
    })
    .map(({file}) => file);
}

// Miniflare names a modules worker `relative(modulesRoot, scriptPath)`, and modulesRoot defaults to cwd.
// So an unpaired scriptPath is green from the repo root and dies from a package dir, where workerd
// answers `can't use ".." to break out of starting directory`.
const MINIFLARE_CALL = 'new Miniflare(';
const MINIFLARE_SCANNED = ['*.ts', '*.tsx', '*.mts', '*.cts', '*.js', '*.mjs', '*.cjs'];

// Pure over (path, text) so the rule is testable without a checkout.
export const miniflareCwdOffenders = (entries) =>
  entries.filter(({text}) => miniflareArguments(text).some((args) => args.includes('scriptPath:') && !args.includes('modulesRoot:'))).map(({file}) => file);

// Paren-balanced and stripped of comments and strings: a bench worker is a template literal full of
// its own parens, and a quoted or commented-out `modulesRoot:` never reaches miniflare.
function miniflareArguments(text) {
  const slices = [];
  for (let found = text.indexOf(MINIFLARE_CALL); found !== -1; found = text.indexOf(MINIFLARE_CALL, found + 1)) {
    let code = '';
    let at = found + MINIFLARE_CALL.length;
    let depth = 1;
    while (at < text.length && depth > 0) {
      const char = text[at];
      if (char === '/' && (text[at + 1] === '/' || text[at + 1] === '*')) at = skipComment(text, at);
      else if (char === '"' || char === "'" || char === '`') at = skipQuoted(text, at);
      else {
        if (char === '(') depth++;
        else if (char === ')') depth--;
        if (depth > 0) code += char;
        at++;
      }
    }
    slices.push(code);
  }
  return slices;
}

function skipComment(text, at) {
  if (text[at + 1] === '/') {
    const end = text.indexOf('\n', at);
    return end === -1 ? text.length : end + 1;
  }
  const end = text.indexOf('*/', at + 2);
  return end === -1 ? text.length : end + 2;
}

function skipQuoted(text, at) {
  const quote = text[at];
  for (let cursor = at + 1; cursor < text.length; cursor++) {
    if (text[cursor] === '\\') cursor++;
    else if (text[cursor] === quote) return cursor + 1;
  }
  return text.length;
}

export function miniflareCwdWorkers() {
  // Source only: a markdown fence quoting the broken shape is documentation, not a call site.
  const candidates = grepFiles(['-F', MINIFLARE_CALL, '--', ...MINIFLARE_SCANNED, ':!**/node_modules/**', ':!**/_deps/**']);
  // A sweep that matched nothing would pass forever; the repo always has miniflare call sites.
  if (candidates.length === 0) die(`no file constructs a Miniflare, so the ${MINIFLARE_CALL} needle stopped matching`);
  return miniflareCwdOffenders(candidates.map((file) => ({file, text: readFileSync(join(REPO_ROOT, file), 'utf8')})));
}

// A script nothing runs breaks silently, as a bench script once did.
const SCRIPT_SCANNED = ['*.js', '*.mjs', '*.cjs'];

// `root` lets the test pass a fixture dir.
export const unparsedScriptOffenders = (files, root = REPO_ROOT) =>
  files.filter((file) => capture(process.execPath, ['--check', file], {cwd: root}).status !== 0);

export function unparsedScripts() {
  const listed = capture('git', ['ls-files', '--', ...SCRIPT_SCANNED], {cwd: REPO_ROOT});
  if (listed.status !== 0) die(`git ls-files failed: ${listed.stderr.trim()}`);
  const files = listed.stdout
    .trim()
    .split('\n')
    .filter(Boolean)
    .filter((file) => !file.startsWith('ts-go-runtypes/third_party/') && !/(^|\/)(_deps|node_modules|testdata)\//.test(file))
    .filter((file) => existsSync(join(REPO_ROOT, file)));
  if (files.length < 50) die(`the parse sweep listed only ${files.length} scripts, so its pathspecs stopped matching`);
  return unparsedScriptOffenders(files);
}

// Agent instructions are read whole into every session, so they stay short and narrow.
export const AGENT_DOC_MAX_LINES = 100;
export const AGENT_DOC_MAX_WIDTH = 120;
export const AGENT_DOC = /(^|\/)(AGENTS|CLAUDE)\.md$|^\.agents\/.*\.md$/;
const AGENT_DOC_EXEMPT = /^ts-go-runtypes\/third_party\/|(^|\/)(_deps|node_modules)\//;

// Pure over (path, text) so the rule is testable without a checkout; width counts characters, not bytes.
export const agentDocOffenders = (entries) =>
  entries
    .filter(({file}) => AGENT_DOC.test(file) && !AGENT_DOC_EXEMPT.test(file))
    .flatMap(({file, text}) => {
      const lines = text.replace(/\n$/, '').split('\n');
      const wide = lines.map((line, i) => ({at: i + 1, width: [...line].length})).filter(({width}) => width > AGENT_DOC_MAX_WIDTH);
      const problems = [];
      if (lines.length > AGENT_DOC_MAX_LINES) problems.push(`${lines.length} lines (max ${AGENT_DOC_MAX_LINES})`);
      if (wide.length > 0) problems.push(`${wide.length} line(s) over ${AGENT_DOC_MAX_WIDTH} chars, first at line ${wide[0].at}`);
      return problems.length > 0 ? [`${file}: ${problems.join(', ')}`] : [];
    });

export function agentDocs() {
  const listed = capture('git', ['ls-files', '-z', '--stage'], {cwd: REPO_ROOT, maxBuffer: 64 * 1024 * 1024});
  if (listed.status !== 0) die(`git ls-files failed: ${listed.stderr.trim()}`);
  // Mode 120000 is a symlink: .claude/skills points at .agents/skills, which is already listed.
  const files = listed.stdout
    .split('\0')
    .filter((row) => row && !row.startsWith('120000 '))
    .map((row) => row.slice(row.indexOf('\t') + 1))
    .filter((file) => AGENT_DOC.test(file) && existsSync(join(REPO_ROOT, file)));
  if (files.length < 10) die(`the agent doc sweep listed only ${files.length} files, so its pattern stopped matching`);
  return agentDocOffenders(files.map((file) => ({file, text: readFileSync(join(REPO_ROOT, file), 'utf8')})));
}

// A cycle makes `tsc --build` refuse the WHOLE graph (TS6202), so no package builds.
// This one arrived through a package referencing its own test fixture, invisible outside build mode.

// The "path" entries of a tsconfig `references` array. Regex, not JSON.parse: these files carry comments.
const referencePaths = (text) => {
  const references = /"references"\s*:\s*\[([\s\S]*?)\]/.exec(text);
  return references ? [...references[1].matchAll(/"path"\s*:\s*"([^"]+)"/g)].map((match) => match[1]) : [];
};

// The project graph as {config: [config]}, repo-root-relative; pure over `readText` so the test can pass a fixture.
export function referenceGraph(readText, root = 'tsconfig.json') {
  const graph = {};
  const pending = [root];
  while (pending.length > 0) {
    const config = pending.shift();
    if (graph[config]) continue;
    const text = readText(config);
    graph[config] = referencePaths(text ?? '').map((path) => {
      const target = posix.join(posix.dirname(config), path);
      return target.endsWith('.json') ? target : posix.join(target, 'tsconfig.json');
    });
    pending.push(...graph[config]);
  }
  return graph;
}

// Each cycle once: rotated to its alphabetically first project, so the same cycle found from two entry points is one line.
export function referenceCycles(graph) {
  const cycles = new Set();
  const walk = (config, stack) => {
    const start = stack.indexOf(config);
    if (start !== -1) {
      const cycle = stack.slice(start);
      const first = cycle.indexOf([...cycle].sort()[0]);
      const rotated = [...cycle.slice(first), ...cycle.slice(0, first)];
      return cycles.add(`${rotated.join(' -> ')} -> ${rotated[0]}`);
    }
    for (const next of graph[config] ?? []) walk(next, [...stack, config]);
  };
  for (const config of Object.keys(graph)) walk(config, []);
  return [...cycles];
}

export function tsconfigReferenceCycles() {
  const graph = referenceGraph((config) => {
    const file = join(REPO_ROOT, config);
    return existsSync(file) ? readFileSync(file, 'utf8') : undefined;
  });
  // A walk that found one node would pass forever; the root tsconfig always references the packages.
  if (Object.keys(graph).length < 2) die('the root tsconfig references no project, so the graph walk stopped matching');
  return referenceCycles(graph);
}

const DEPENDENCY_FIELDS = ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies'];

// Manifest path -> the workspace manifest paths it depends on. Pure over (path, text).
export function workspaceDependencyGraph(manifests) {
  const byName = new Map();
  for (const {file, text} of manifests) byName.set(JSON.parse(text).name, file);
  const graph = {};
  for (const {file, text} of manifests) {
    const manifest = JSON.parse(text);
    const names = DEPENDENCY_FIELDS.flatMap((field) => Object.keys(manifest[field] ?? {}));
    graph[file] = [...new Set(names.filter((name) => byName.has(name)).map((name) => byName.get(name)))];
  }
  return graph;
}

export function workspaceDependencyCycles() {
  const files = capture('git', ['ls-files', '--', 'packages/*/package.json', 'tools/*/package.json'], {cwd: REPO_ROOT})
    .stdout.trim()
    .split('\n')
    .filter(Boolean);
  if (files.length < 2) die('found fewer than two workspace manifests, so the dependency walk stopped matching');
  return referenceCycles(workspaceDependencyGraph(files.map((file) => ({file, text: readFileSync(join(REPO_ROOT, file), 'utf8')}))));
}

export const SWEEPS = [
  {name: 'no file outside docs/todos and docs/done names a spec', run: specReferences, fix: 'put the reasoning in the file that needs it; a spec gets deleted and the reference rots'},
  {name: 'no tracked file outside docs/ names the old repository', run: oldRepoReferences, fix: 'point it at MionKit/mion'},
  {name: 'no tracked source carries a literal NUL byte', run: nulBytes, fix: 'strip the NUL; git treats the file as binary and a rebase cannot merge it'},
  {name: 'no tracked file is a compiled executable', run: compiledExecutables, fix: 'git rm it and ignore the build output; a binary is rebuilt from source, never committed'},
  {name: 'no workspace package dependency cycle', run: workspaceDependencyCycles, fix: 'pnpm guesses the build and test order around a cycle; test the package on the other end with its built files read by path instead (see packages/devtools/AGENTS.md)'},
  {name: 'every lockstep workspace manifest carries the version.json version', run: () => lockstepDrift(REPO_ROOT), fix: "set it to version.json's version; the release bump stamps every manifest pnpm-workspace.yaml lists"},
  {name: 'no tsconfig project reference cycle', run: tsconfigReferenceCycles, fix: 'tsc --build refuses the WHOLE graph with TS6202, so nothing builds; move the code needing the back-reference into the package it points at'},
  {name: 'every AGENTS.md, CLAUDE.md and skill file stays short and narrow', run: agentDocs, fix: `keep it under ${AGENT_DOC_MAX_LINES} lines and ${AGENT_DOC_MAX_WIDTH} chars wide; split detail into smaller linked files the agent reads only when needed`},
  {name: 'every tracked JavaScript file parses', run: unparsedScripts, fix: 'run `node --check <file>` to see the syntax error'},
  {name: 'every code card on the website matches its sources', run: () => staleCards(REPO_ROOT), fix: 'run `pnpm miondevx card export <name>` (or `--all`) and commit the result'},
  {name: 'no miniflare worker depends on the directory it was started from', run: miniflareCwdWorkers, fix: "pass modulesRoot beside scriptPath; without it miniflare names the module relative to process.cwd() and workerd refuses a `..` name"},
];

export function main() {
  const failed = [];
  for (const sweep of SWEEPS) {
    const offenders = sweep.run();
    if (offenders.length === 0) continue;
    failed.push(sweep.name);
    note(`${sweep.name} — ${offenders.length} offender(s), ${sweep.fix}:`);
    for (const file of offenders) console.error(`  ${file}`);
  }
  if (failed.length > 0) die(`check-tree: ${failed.length} sweep(s) failed`);
  success(`check-tree: all ${SWEEPS.length} whole-tree sweeps clean`);
}

if (import.meta.main) {
  try {
    main();
  } catch (err) {
    reportCliError(err);
  }
}

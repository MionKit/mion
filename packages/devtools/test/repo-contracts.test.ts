// Repo-level packaging + env + docs-pipeline contracts. Each guards a hand-maintained mirror
// nothing else in CI checks (published READMEs, the .env registry, repository URLs, spec
// references, the twoslash VFS mounts, compiled executables), and each drifted before it existed.

import {describe, it, expect} from 'vitest';
import ts from 'typescript';
import {spawnSync} from 'node:child_process';
// @ts-expect-error — a plain .mjs repo script, no types.
import {isCompiledExecutable, miniflareCwdOffenders, specReferenceOffenders} from '../../../scripts/ci/check-tree.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {unparsedScriptOffenders} from '../../../scripts/ci/check-tree.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {agentDocOffenders, AGENT_DOC_MAX_LINES, AGENT_DOC_MAX_WIDTH} from '../../../scripts/ci/check-tree.mjs';
// @ts-expect-error — a plain .mjs bench script, no types.
import {hasParserApi} from '../../../container/benchmarks/_lib/extract-cases.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {referenceCycles, referenceGraph, tsconfigReferenceCycles} from '../../../scripts/ci/check-tree.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {workspaceDependencyCycles, workspaceDependencyGraph} from '../../../scripts/ci/check-tree.mjs';
import {readFileSync, existsSync, readdirSync, statSync, mkdirSync, mkdtempSync, writeFileSync, globSync, rmSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve, dirname, join, posix} from 'node:path';
import {tmpdir} from 'node:os';
// @ts-expect-error — a plain .mjs script, no types
import {sampleKeys, sampleMirrorDrift} from '../../../scripts/env/check.mjs';
// @ts-expect-error — a plain .mjs script, no types
import {REGISTRY} from '../../../scripts/lib/env.mjs';
// @ts-expect-error — a plain .mjs script, no types
import {releaseNotes} from '../../../scripts/release/release-notes.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {CARD_MANIFEST, CARDS_EXPORT_DIR, hashSources, staleCards} from '../../../scripts/lib/card-manifest.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {stripSourceCondition} from '../../../scripts/lib/publish-manifest.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {testsPerFile, swallowedFiles, bunTestArgs} from '../../../scripts/core/test-bun.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import * as coverage from '../../../scripts/core/typecheck-coverage.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import * as tsgoCheck from '../../../scripts/core/tsgo-check.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {unusedExamples, UNUSED_EXCEPTIONS} from '../../../scripts/check-code-imports.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {directiveFiles, failingDiagnostics} from '../../../scripts/core/lint-directives.mjs';
import {ALL_RULE_NAMES} from '../src/lint/diagnosticRouting.ts';
// @ts-expect-error — a plain .mjs repo script, no types.
import {showsSameSize, sizeLabel} from '../../../scripts/website/gen-client-size.mjs';

interface RegistryEntry {
  name: string;
  scope: 'secret' | 'dev' | 'internal';
  task: string;
  desc: string;
}

const HERE = dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = resolve(HERE, '../../..');
/** A scan of every tracked file (a git grep, or git ls-files plus a read of each) is not a 5 s job
 *  on a loaded machine: inside a test:ci batch the old-repository grep took 6 s and failed the
 *  batch, while it passes in 34 ms alone. */
const WHOLE_TREE_TIMEOUT = 60_000;

// The three packages that actually go to npm. The per-platform
// @mionjs/native-compiler-* packages are assembled at publish time by
// scripts/release/build-binaries.mjs, so they have no source directory here.
// All three are @mionjs/* now: run-types, devtools (the two devtools packages merged)
// and bin-compiler (the launcher, whose CLI command is `mion`).
const PUBLISHED_PACKAGE_DIRS = ['run-types', 'devtools', 'bin-compiler'];

// Headroom over the longest README today, so a wording tweak is free but a whole
// section coming back is not.
const THIN_README_MAX_LINES = 45;

// Every publishable workspace package, by manifest: non-private with a name.
function publishableManifests(): {
  dir: string;
  manifest: {name: string; files?: string[]; exports?: unknown; imports?: unknown};
}[] {
  const packagesDir = join(REPO_ROOT, 'packages');
  return readdirSync(packagesDir)
    .map((dir) => ({dir, file: join(packagesDir, dir, 'package.json')}))
    .filter(({file}) => existsSync(file))
    .map(({dir, file}) => ({dir, manifest: JSON.parse(readFileSync(file, 'utf8'))}))
    .filter(({manifest}) => !manifest.private && manifest.name);
}

describe('published tarballs never carry tsc build info', () => {
  // The root tsconfig is `incremental`, so even a `--noEmit` type-check writes a
  // .tsbuildinfo under the project's outDir, which is the dist dir the tarball
  // ships (`.dist/esm/tsconfig.tsbuildinfo` after `typecheck:test`, and
  // `dist/packages/devtools/tsconfig.test.tsbuildinfo` for devtools before its
  // test config went non-incremental). Every shipped dist dir excludes it.
  for (const {manifest} of publishableManifests()) {
    const distDirs = (manifest.files ?? []).filter((entry) => entry === 'dist' || entry === '.dist');
    if (distDirs.length === 0) continue;
    it(`${manifest.name} excludes *.tsbuildinfo from its shipped dist dir`, () => {
      for (const dir of distDirs) expect(manifest.files).toContain(`!${dir}/**/*.tsbuildinfo`);
    });
  }
});

// Nothing resolves the `source` condition unless a consumer asks for it by name, and the
// declaration maps that DID need `src` are excluded with it.
describe('published packages ship no sources', () => {
  for (const {manifest} of publishableManifests()) {
    const files = (manifest.files ?? []) as string[];

    it(`${manifest.name} lists no source entry in "files"`, () => {
      expect(files).not.toContain('src');
      expect(files).not.toContain('index.ts');
      expect(files.filter((entry) => entry.startsWith('!src'))).toEqual([]);
    });

    // A .d.ts.map names ../src/*.ts and embeds none of its own, so without src it resolves to nothing.
    const distDirs = files.filter((entry) => entry === 'dist' || entry === '.dist');
    if (distDirs.length === 0) continue;
    it(`${manifest.name} excludes *.d.ts.map from its shipped dist dir`, () => {
      for (const dir of distDirs) expect(files).toContain(`!${dir}/**/*.d.ts.map`);
    });
  }
});

// The workspace keeps the condition (the root tsconfig and the vitest configs resolve siblings
// through it); pack.mjs strips it from the tarball, where it would name a src/ that is gone.
describe('the `source` condition is a workspace-only thing', () => {
  const sourceKeys = (node: unknown): string[] => {
    if (!node || typeof node !== 'object') return [];
    return Object.entries(node as Record<string, unknown>).flatMap(([key, value]) =>
      key === 'source' ? [key] : sourceKeys(value)
    );
  };

  const sourceTargets = (node: unknown): string[] => {
    if (!node || typeof node !== 'object') return [];
    return Object.entries(node as Record<string, unknown>).flatMap(([key, value]) =>
      key === 'source' && typeof value === 'string' ? [value] : sourceTargets(value)
    );
  };

  it('points at a file that is really there, or in-repo resolution silently falls back to a stale dist', () => {
    const checked: string[] = [];
    for (const {dir, manifest} of publishableManifests()) {
      for (const target of [...sourceTargets(manifest.exports), ...sourceTargets(manifest.imports)]) {
        checked.push(`${manifest.name} ${target}`);
        expect(existsSync(join(REPO_ROOT, 'packages', dir, target)), `${manifest.name}: ${target}`).toBe(true);
      }
    }
    expect(checked.length).toBeGreaterThan(0);
  });

  // `imports` too: a package-private `#specifier` names src exactly as an export does, so a
  // condition left behind there points the consumer who asks for it at a file the tarball lacks.
  it('is gone from the manifest pack.mjs publishes, in exports and in imports', () => {
    for (const {manifest} of publishableManifests()) {
      const published = stripSourceCondition(manifest);
      expect(sourceKeys(published.exports), manifest.name).toEqual([]);
      expect(sourceKeys(published.imports), manifest.name).toEqual([]);
    }
  });

  it('changes nothing else about the manifest', () => {
    const manifest = {
      name: '@mionjs/x',
      files: ['dist'],
      exports: {'.': {source: './src/index.ts', types: './dist/index.d.ts'}},
      imports: {'#lazy': {source: './src/lazy.ts', default: './dist/lazy.js'}},
    };
    expect(stripSourceCondition(manifest)).toEqual({
      name: '@mionjs/x',
      files: ['dist'],
      exports: {'.': {types: './dist/index.d.ts'}},
      imports: {'#lazy': {default: './dist/lazy.js'}},
    });
  });
});

// The built-in bodies are stripped from the dist (scripts/core/hollow-builtin-purefns.mjs) and served
// from the artifact, so losing it leaves every consumer's validator with nothing to call.
describe('@mionjs/run-types publishes the artifact its built-in pure fns are served from', () => {
  const packageDir = join(REPO_ROOT, 'packages', 'run-types');
  const manifest = JSON.parse(readFileSync(join(packageDir, 'package.json'), 'utf8'));

  it('builds with the mion compiler, which is what writes the artifact', () => {
    expect(manifest.scripts.build).toContain('mion compile');
  });

  // `dist` in `files` ships it, so the only way to lose it is to stop emitting it there.
  it('ships it under a published dist dir', () => {
    expect(manifest.files).toContain('dist');
  });

  // Skipped on a host that has not built the package; CI builds it before this suite runs.
  it('holds one module per indexed id, on a built tree', () => {
    const indexFile = join(packageDir, 'dist', 'mion-pure-fns', 'index.json');
    if (!existsSync(indexFile)) return;
    const index = JSON.parse(readFileSync(indexFile, 'utf8'));
    expect(index.package).toBe('@mionjs/run-types');
    expect(index.pureFns.length).toBeGreaterThan(0);
    for (const row of index.pureFns) {
      const [owner, hash] = row.id.split(':');
      expect(existsSync(join(packageDir, 'dist', 'mion-pure-fns', ...owner.split('/'), `${hash}.js`))).toBe(true);
    }
  });
});

describe('published packages ship a README', () => {
  for (const dir of PUBLISHED_PACKAGE_DIRS) {
    const packageDir = join(REPO_ROOT, 'packages', dir);
    const manifest = JSON.parse(readFileSync(join(packageDir, 'package.json'), 'utf8'));

    // npm silently ignores a `files` entry that matches nothing, so a missing README publishes a blank page.
    it(`${manifest.name} lists README.md in "files" and the file exists`, () => {
      expect(manifest.files).toContain('README.md');
      expect(existsSync(join(packageDir, 'README.md'))).toBe(true);
    });

    // A published README cannot use repo-relative links: npm renders it outside
    // the repo, so `../../README.md` and `docs/…` resolve to nothing. Only
    // absolute URLs and in-page anchors are safe.
    it(`${manifest.name} README links are absolute URLs`, () => {
      const readme = readFileSync(join(packageDir, 'README.md'), 'utf8');
      const targets = [...readme.matchAll(/\]\(([^)]+)\)/g)].map((match) => match[1]);
      const relative = targets.filter((target) => !/^(https?:\/\/|#)/.test(target));
      expect(relative).toEqual([]);
    });

    // Duplicated docs drift; published READMEs must exclude internal options (packages/AGENTS.md README rule).
    it(`${manifest.name} README stays a description plus links`, () => {
      const readme = readFileSync(join(packageDir, 'README.md'), 'utf8');
      const lines = readme.split('\n');
      expect(lines.length).toBeLessThanOrEqual(THIN_README_MAX_LINES);
      // A separator row is what makes a markdown table a table.
      expect(lines.filter((line) => /^\s*\|\s*:?-{3,}/.test(line))).toEqual([]);
      expect(readme).not.toMatch(/\bMION_[A-Z0-9_]+\b|process\.env/);
      expect(readme).toContain('https://mion.io/runtypes');
    });
  }
});

const PACKAGES_DIR = join(REPO_ROOT, 'packages');
const WORKSPACE_MANIFESTS = readdirSync(PACKAGES_DIR)
  .filter((dir) => existsSync(join(PACKAGES_DIR, dir, 'package.json')))
  .map((dir) => ({dir, manifest: JSON.parse(readFileSync(join(PACKAGES_DIR, dir, 'package.json'), 'utf8'))}));

describe('private package folders start with private-', () => {
  it('every private package folder has the prefix', () => {
    const unprefixed = WORKSPACE_MANIFESTS.filter(({dir, manifest}) => manifest.private === true && !dir.startsWith('private-'));
    expect(unprefixed.map(({dir}) => dir)).toEqual([]);
  });

  it('no published package folder has it', () => {
    const prefixed = WORKSPACE_MANIFESTS.filter(({dir, manifest}) => manifest.private !== true && dir.startsWith('private-'));
    expect(prefixed.map(({dir}) => dir)).toEqual([]);
  });
});

describe('the root tsconfig maps every @mionjs name to its own folder', () => {
  const paths = ts.readConfigFile(join(REPO_ROOT, 'tsconfig.json'), ts.sys.readFile).config.compilerOptions.paths;

  // Bun follows the root `@mionjs/*` alias with no node_modules fallback, so a renamed folder needs its own entry.
  it('every package resolves to its folder', () => {
    const aliasOf = (name: string) => paths[name]?.[0] ?? paths['@mionjs/*'][0].replace('*', name.slice('@mionjs/'.length));
    const wrong = WORKSPACE_MANIFESTS.filter(({manifest}) => manifest.name?.startsWith('@mionjs/'))
      .filter(({dir, manifest}) => posix.normalize(aliasOf(manifest.name)) !== `packages/${dir}`)
      .map(({manifest}) => manifest.name);
    expect(wrong).toEqual([]);
  });

  it('every explicit alias names a package that exists', () => {
    const names = new Set(WORKSPACE_MANIFESTS.map(({manifest}) => manifest.name));
    expect(Object.keys(paths).filter((key) => key !== '@mionjs/*' && !names.has(key))).toEqual([]);
  });
});

const REPO_URL = 'https://github.com/MionKit/mion';

describe('published packages point at this repository', () => {
  const packagesDir = join(REPO_ROOT, 'packages');
  const published = readdirSync(packagesDir)
    .filter((dir) => existsSync(join(packagesDir, dir, 'package.json')))
    .map((dir) => ({dir, manifest: JSON.parse(readFileSync(join(packagesDir, dir, 'package.json'), 'utf8'))}))
    .filter(({manifest}) => !manifest.private && manifest.version);

  for (const {dir, manifest} of published) {
    it(`${manifest.name} repository and bugs fields name MionKit/mion`, () => {
      expect(manifest.repository?.url).toBe(`git+${REPO_URL}.git`);
      expect(manifest.bugs?.url).toBe(`${REPO_URL}/issues`);
      if (manifest.repository?.directory !== undefined) expect(manifest.repository.directory).toBe(`packages/${dir}`);
    });
  }

  it('the generated binary-package README links this repository', () => {
    const source = readFileSync(join(REPO_ROOT, 'scripts/release/build-binaries.mjs'), 'utf8');
    expect(source).toContain(`${REPO_URL})`);
    expect(source).toContain(`${REPO_URL}/blob/main/LICENSE`);
  });
});

describe('every code card on the website matches its sources', () => {
  const tree = () => {
    const root = mkdtempSync(join(tmpdir(), 'cards-'));
    mkdirSync(join(root, CARDS_EXPORT_DIR), {recursive: true});
    mkdirSync(join(root, 'tools'), {recursive: true});
    writeFileSync(join(root, 'tools/card.vue'), '<template />');
    writeFileSync(join(root, CARDS_EXPORT_DIR, 'demo.html'), '<div class="code-card"></div>');
    const sources = ['tools/card.vue'];
    const fragment = `${CARDS_EXPORT_DIR}/demo.html`;
    const outputs = {[fragment]: hashSources(root, [fragment])};
    writeFileSync(join(root, CARD_MANIFEST), JSON.stringify({demo: {hash: hashSources(root, sources), sources, outputs}}));
    return root;
  };

  it('passes a card exported from its current sources', () => {
    expect(staleCards(tree())).toEqual([]);
  });

  it('fails a card whose source changed, or is gone', () => {
    const changed = tree();
    writeFileSync(join(changed, 'tools/card.vue'), '<template><p /></template>');
    expect(staleCards(changed)).toEqual(['demo: its sources changed since the last export']);
    const gone = tree();
    rmSync(join(gone, 'tools/card.vue'));
    expect(staleCards(gone)).toEqual(['demo: its source tools/card.vue is gone']);
  });

  it('fails an exported file edited by hand, or missing', () => {
    const edited = tree();
    writeFileSync(join(edited, CARDS_EXPORT_DIR, 'demo.html'), '<div class="code-card">edited</div>');
    expect(staleCards(edited)).toEqual([`demo: ${CARDS_EXPORT_DIR}/demo.html was edited by hand`]);
    const missing = tree();
    rmSync(join(missing, CARDS_EXPORT_DIR, 'demo.html'));
    expect(staleCards(missing)).toEqual([`demo: ${CARDS_EXPORT_DIR}/demo.html is missing`]);
  });

  it('fails an exported card missing from the manifest', () => {
    const orphan = tree();
    writeFileSync(join(orphan, CARDS_EXPORT_DIR, 'other.html'), '');
    expect(staleCards(orphan)).toEqual([`${CARDS_EXPORT_DIR}/other.html: not in ${CARD_MANIFEST}`]);
  });
});

// CodeCard.vue renders an error box for a card never exported, and only a browser would notice.
describe('every code card a page shows is exported', () => {
  const CODE_CARD = join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/CodeCard.vue');

  it('every ::code-card name has its exported HTML', () => {
    const pages = globSync('container/website/content/**/*.md', {cwd: REPO_ROOT});
    const names = pages.flatMap((page) =>
      [...readFileSync(join(REPO_ROOT, page), 'utf8').matchAll(/^::code-card\{name="([^"]+)"\}/gm)].map((match) => match[1])
    );
    expect(names.length).toBeGreaterThan(0);
    for (const name of names) expect(existsSync(join(REPO_ROOT, CARDS_EXPORT_DIR, `${name}.html`)), name).toBe(true);
  });

  it('the adapter reads the exported folder and plays cards with the exported player', () => {
    const source = readFileSync(CODE_CARD, 'utf8');
    expect(source).toContain(`import.meta.glob<string>('../../data/cards/*.html'`);
    expect(source).toContain("import {arm, play} from '../../utils/codeCardPlayer'");
    expect(source).toContain("import '../../assets/css/code-card.css'");
  });
});

// The whole-tree sweeps run from scripts/ci/check-tree.mjs in the always-on `lanes` job, not here:
// the js lane gate excludes the docs/, .claude/ and root prose paths they read. Only the RULE is tested here.
describe('no file outside docs/todos and docs/done names a todo or done spec', () => {
  // Fixture paths are assembled so this file never names a spec itself.
  const spec = (dir: 'todos' | 'done', name: string): string => ['docs', dir, `${name}.md`].join('/');
  const doneRef = spec('done', 'some-finding');
  const todoRef = spec('todos', 'next-thing');

  it('fails on a reference in code, a workflow, a doc, a skill or a parked spec', () => {
    const text = `see ${doneRef} for why`;
    const files = [
      'packages/core/src/x.ts',
      '.github/workflows/ci.yml',
      'docs/FUZZING.md',
      '.agents/skills/foo/SKILL.md',
      'docs/maybe/parked.md',
      'ts-go-runtypes/pkg/x/x.go',
    ];
    expect(specReferenceOffenders(files.map((file) => ({file, text})))).toEqual(files);
    expect(specReferenceOffenders([{file: 'a.ts', text: todoRef}])).toEqual(['a.ts']);
  });

  it('ignores the specs themselves, the changelog, the submodule and dependency trees', () => {
    const text = `${todoRef} and ${doneRef}`;
    const files = [
      todoRef,
      doneRef,
      'CHANGELOG.md',
      'ts-go-runtypes/third_party/tsgolint/README.md',
      'container/website/_deps/zod/notes.md',
      'container/mion-bench/_deps/hono/index.ts',
      'node_modules/pkg/README.md',
      'packages/devtools/node_modules/pkg/index.js',
    ];
    expect(specReferenceOffenders(files.map((file) => ({file, text})))).toEqual([]);
  });

  it('a bare directory mention is not a reference', () => {
    const text = 'specs live under docs/todos/ and move to docs/done/ when shipped';
    expect(specReferenceOffenders([{file: 'AGENTS.md', text}])).toEqual([]);
  });
});

describe('every AGENTS.md, CLAUDE.md and skill file stays short and narrow', () => {
  const longText = (lines: number, width = 10): string => `${'x'.repeat(width)}\n`.repeat(lines);
  const max = AGENT_DOC_MAX_LINES as number;
  const wide = AGENT_DOC_MAX_WIDTH as number;

  it('caps lines at 100 and width at a reasonable prose limit', () => {
    expect(max).toBe(100);
    expect(wide).toBeGreaterThanOrEqual(80);
    expect(wide).toBeLessThanOrEqual(130);
  });

  it('reports a file with too many lines, and passes one at the limit', () => {
    expect(agentDocOffenders([{file: 'AGENTS.md', text: longText(max + 1)}])).toEqual([
      `AGENTS.md: ${max + 1} lines (max ${max})`,
    ]);
    expect(agentDocOffenders([{file: 'AGENTS.md', text: longText(max)}])).toEqual([]);
  });

  it('reports a line over the width, counting characters rather than bytes', () => {
    const text = `ok\n${'x'.repeat(wide + 1)}\n`;
    expect(agentDocOffenders([{file: 'CLAUDE.md', text}])).toEqual([`CLAUDE.md: 1 line(s) over ${wide} chars, first at line 2`]);
    expect(agentDocOffenders([{file: 'CLAUDE.md', text: `${'é'.repeat(wide)}\n`}])).toEqual([]);
  });

  it('reports both problems in one row', () => {
    const [row] = agentDocOffenders([{file: 'AGENTS.md', text: longText(max + 1, wide + 1)}]);
    expect(row).toContain(`${max + 1} lines`);
    expect(row).toContain(`${max + 1} line(s) over ${wide} chars, first at line 1`);
  });

  it('covers AGENTS.md and CLAUDE.md at any depth and markdown files under .agents/', () => {
    const files = [
      'AGENTS.md',
      '.agents/docs/git.md',
      'packages/core/AGENTS.md',
      'CLAUDE.md',
      '.agents/skills/foo/SKILL.md',
      '.agents/skills/foo/references/notes.md',
    ];
    expect(agentDocOffenders(files.map((file) => ({file, text: longText(max + 1)})))).toHaveLength(files.length);
  });

  it('ignores non-markdown files in .agents/, other docs, the submodule and dependency trees', () => {
    const files = [
      'README.md',
      'docs/AGENTS-notes.md',
      'packages/core/src/skills.ts',
      '.agents/skills/foo/setup.sh',
      '.agents/setup-antigravity.sh',
      '.agents/environment.json',
      'ts-go-runtypes/third_party/tsgolint/AGENTS.md',
      'node_modules/pkg/skills/SKILL.md',
      'container/website/_deps/zod/AGENTS.md',
    ];
    expect(agentDocOffenders(files.map((file) => ({file, text: longText(max + 1, wide + 1)})))).toEqual([]);
  });
});

describe('every tracked JavaScript file parses', () => {
  it('reports a script node --check rejects and passes the ones it accepts', () => {
    const dir = mkdtempSync(join(tmpdir(), 'parse-sweep-'));
    writeFileSync(join(dir, 'good.mjs'), "if (name !== 'mion') console.log(name);\n");
    writeFileSync(join(dir, 'good.cjs'), "module.exports = require('node:path');\n");
    writeFileSync(join(dir, 'bad.mjs'), "if (name !== 'mion's) console.log(name);\n");
    expect(unparsedScriptOffenders(['good.mjs', 'good.cjs', 'bad.mjs'], dir)).toEqual(['bad.mjs']);
  });
});

// Edge runtimes forbid `new Function`, and an app's emitMode never reaches a package's prebuilt modules.
describe('published packages ship live generated functions', () => {
  it('every public package that runs the mion vite plugin builds with emitMode both', () => {
    const offenders = globSync('packages/*/vite.config.ts', {cwd: REPO_ROOT}).filter((file) => {
      const config = readFileSync(join(REPO_ROOT, file), 'utf8');
      const isPublic = !JSON.parse(readFileSync(join(REPO_ROOT, dirname(file), 'package.json'), 'utf8')).private;
      return isPublic && config.includes('mionVitePlugin(') && !/emitMode:\s*'both'/.test(config);
    });
    expect(offenders).toEqual([]);
  });
});

// No CI lane runs the compile-time bench, so these pin the two things that broke it unseen.
describe('the compile-time bench loads what its lanes install', () => {
  const read = (file: string) => readFileSync(join(REPO_ROOT, file), 'utf8');

  it('imports the vite plugin from the subpath the mion lane uses, which the devtools export', () => {
    const subpath = /import \w+ from '@mionjs\/devtools(\/[^']+)'/.exec(
      read('container/benchmarks/compiletime/compiletime.mjs')
    )?.[1];
    expect(subpath).toBeDefined();
    expect(read('container/benchmarks/competitors/mion/vite.config.ts')).toContain(`from '@mionjs/devtools${subpath}'`);
    expect(JSON.parse(read('packages/devtools/package.json')).exports[`.${subpath}`]).toBeDefined();
  });

  it('skips a TypeScript with no parser API, such as the TypeScript 7 the typia lane installs', () => {
    expect(hasParserApi(ts)).toBe(true);
    expect(hasParserApi({default: ts})).toBe(true);
    expect(hasParserApi({default: {version: '7.0.2'}})).toBe(false);
    expect(hasParserApi({})).toBe(false);
  });
});

describe('check-code-imports fails on an example no page uses', () => {
  const src = 'packages/private-examples/src';
  const fixture = (files: Record<string, string>): string => {
    const root = mkdtempSync(join(tmpdir(), 'unused-examples-'));
    for (const [rel, text] of Object.entries(files)) {
      mkdirSync(dirname(join(root, rel)), {recursive: true});
      writeFileSync(join(root, rel), text);
    }
    return root;
  };

  it('reports an orphan but not a helper an imported example reaches', () => {
    const root = fixture({
      [`${src}/a/page.ts`]: "import {x} from '../b/helper.ts';\nimport type {Y} from './types';",
      [`${src}/a/types.ts`]: "export type {Z} from '../c/deep.js';",
      [`${src}/b/helper.ts`]: 'export const x = 1;',
      [`${src}/c/deep.ts`]: 'export type Z = 1;',
      [`${src}/c/orphan.ts`]: 'export const o = 1;',
    });
    expect(unusedExamples(root, new Set([`${src}/a/page.ts`]), {})).toEqual({
      unused: [`${src}/c/orphan.ts`],
      staleExceptions: [],
    });
  });

  it('an exception hides an orphan, and fails once it is missing or imported', () => {
    const root = fixture({[`${src}/page.ts`]: '', [`${src}/kept.ts`]: ''});
    const used = new Set([`${src}/page.ts`]);
    expect(unusedExamples(root, used, {[`${src}/kept.ts`]: 'why'})).toEqual({unused: [], staleExceptions: []});
    expect(unusedExamples(root, used, {[`${src}/gone.ts`]: 'why', [`${src}/page.ts`]: 'why'}).staleExceptions).toEqual([
      `${src}/gone.ts`,
      `${src}/page.ts`,
    ]);
  });

  it('every exception gives a reason', () => {
    for (const [file, reason] of Object.entries(UNUSED_EXCEPTIONS as Record<string, string>)) expect(reason, file).not.toBe('');
  });
});

describe('lint:directives reaches the directive comments the main lint ignores', () => {
  it(
    'lists the tracked test and example files that carry one, and nothing built',
    () => {
      const files: string[] = directiveFiles(REPO_ROOT);
      expect(files).toContain('packages/run-types/test/suites/validation/Atomic.ts');
      expect(files).toContain('packages/private-examples/src/guide/disabling-errors.ts');
      expect(files.filter((file) => !/^packages\/.+\.ts$/.test(file) || /\/(dist|node_modules)\//.test(file))).toEqual([]);
    },
    WHOLE_TREE_TIMEOUT
  );

  it('turns on every level rule, so no directive code can hide behind a disabled one', () => {
    const config = JSON.parse(readFileSync(join(REPO_ROOT, 'scripts/core/oxlint-directives.json'), 'utf8'));
    const rules = Object.keys(config.rules).map((rule) => rule.replace(/^mion\//, ''));
    expect(rules.sort()).toEqual([...ALL_RULE_NAMES].sort());
  });

  it('fails only on directive codes and engine failures', () => {
    const report = (message: string) => ({message, filename: 'a.ts', labels: []});
    const stdout = JSON.stringify({
      diagnostics: [
        report('[comment-expect-error-unused] Unused comment'),
        report('[comment-downgrade-error-already-warning] does nothing'),
        report('[validate-symbol-root] fixture'),
        report('[mion] resolver failed'),
      ],
    });
    expect(failingDiagnostics(stdout).map((diagnostic: {message: string}) => diagnostic.message)).toEqual([
      '[comment-expect-error-unused] Unused comment',
      '[comment-downgrade-error-already-warning] does nothing',
      '[mion] resolver failed',
    ]);
  });
});

describe('the tsconfig project-reference graph stays acyclic', () => {
  // A fixture graph, not the real tree.
  const graphOf = (tree: Record<string, string[]>) =>
    referenceGraph((config: string) =>
      tree[config] ? JSON.stringify({references: tree[config].map((path: string) => ({path}))}) : undefined
    );

  it('reports a two-project cycle once, whichever end it is found from', () => {
    const graph = graphOf({
      'tsconfig.json': ['./packages/a', './packages/b'],
      'packages/a/tsconfig.json': ['../b'],
      'packages/b/tsconfig.json': ['../a'],
    });
    expect(referenceCycles(graph)).toEqual(['packages/a/tsconfig.json -> packages/b/tsconfig.json -> packages/a/tsconfig.json']);
  });

  it('follows a reference that names a config file rather than a directory', () => {
    const graph = graphOf({
      'tsconfig.json': ['./packages/a/tsconfig.build.json'],
      'packages/a/tsconfig.build.json': ['../b'],
      'packages/b/tsconfig.json': ['../a/tsconfig.build.json'],
    });
    expect(referenceCycles(graph)).toHaveLength(1);
  });

  it('passes a diamond, where two projects share one dependency', () => {
    const graph = graphOf({
      'tsconfig.json': ['./packages/a', './packages/b'],
      'packages/a/tsconfig.json': ['../core'],
      'packages/b/tsconfig.json': ['../core'],
      'packages/core/tsconfig.json': [],
    });
    expect(referenceCycles(graph)).toEqual([]);
  });

  it('the real repo graph has no cycle', () => {
    expect(tsconfigReferenceCycles()).toEqual([]);
  });
});

describe('the workspace package dependency graph stays acyclic', () => {
  const manifest = (name: string, deps: Record<string, Record<string, string>> = {}) => JSON.stringify({name, ...deps});

  it('reports a cycle that runs through devDependencies', () => {
    const graph = workspaceDependencyGraph([
      {file: 'packages/a/package.json', text: manifest('a', {devDependencies: {b: 'workspace:*'}})},
      {file: 'packages/b/package.json', text: manifest('b', {devDependencies: {a: 'workspace:*'}})},
    ]);
    expect(referenceCycles(graph)).toEqual(['packages/a/package.json -> packages/b/package.json -> packages/a/package.json']);
  });

  it('ignores dependencies from outside the workspace', () => {
    const graph = workspaceDependencyGraph([
      {file: 'packages/a/package.json', text: manifest('a', {dependencies: {vite: '8.0.0'}})},
    ]);
    expect(graph).toEqual({'packages/a/package.json': []});
  });

  it('the real workspace has no cycle', () => {
    expect(workspaceDependencyCycles()).toEqual([]);
  });
});

// Type-only imports are erased from the built JS: runtimeOnly skips them.
const isTypeOnlyImport = (node: ts.ImportDeclaration | ts.ExportDeclaration): boolean => {
  // An empty `import {} from 'x'` still loads x.
  const allTypes = (elements: ts.NodeArray<ts.ImportSpecifier | ts.ExportSpecifier>): boolean =>
    elements.length > 0 && elements.every((element) => element.isTypeOnly);
  if (ts.isExportDeclaration(node)) {
    const clause = node.exportClause;
    return node.isTypeOnly || (!!clause && ts.isNamedExports(clause) && allTypes(clause.elements));
  }
  const clause = node.importClause;
  if (!clause) return false;
  if (clause.isTypeOnly) return true;
  const named = clause.namedBindings;
  return !clause.name && !!named && ts.isNamedImports(named) && allTypes(named.elements);
};

const importedModules = (file: string, runtimeOnly = false): string[] => {
  const source = ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (
      (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) &&
      node.moduleSpecifier &&
      ts.isStringLiteral(node.moduleSpecifier) &&
      !(runtimeOnly && isTypeOnlyImport(node))
    ) {
      found.push(node.moduleSpecifier.text);
    }
    const isImportCall =
      ts.isCallExpression(node) &&
      (node.expression.kind === ts.SyntaxKind.ImportKeyword ||
        (ts.isIdentifier(node.expression) && node.expression.text === 'require'));
    if (isImportCall && node.arguments[0] && ts.isStringLiteral(node.arguments[0])) found.push(node.arguments[0].text);
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
};

// devtools does not depend on run-types (the reverse does); fixture sources inside strings may still name it.
describe('devtools code never imports @mionjs/run-types', () => {
  // Parallel tests write scratch fixtures that import run-types on purpose; scanning them failed at random.
  const isScratchDir = (name: string): boolean => name === 'node_modules' || /^\.?tmp($|[-_.])/.test(name);
  const runTypesImports = (root: string): string[] =>
    globSync(['src/**/*.ts', 'test/**/*.ts', 'vitest*.ts'], {cwd: root, exclude: isScratchDir}).flatMap((file) =>
      importedModules(join(root, file))
        .filter((specifier) => specifier.startsWith('@mionjs/run-types') || /(^|\/)run-types\//.test(specifier))
        .map((specifier) => `${file}: ${specifier}`)
    );

  it('in src/, test/ and the vitest configs', () => {
    const devtools = join(REPO_ROOT, 'packages/devtools');
    expect(globSync(['src/**/*.ts', 'test/**/*.ts'], {cwd: devtools}).length).toBeGreaterThan(100);
    expect(runTypesImports(devtools)).toEqual([]);
  });

  it('skips scratch fixture dirs but still reports a real test file', () => {
    const root = mkdtempSync(join(tmpdir(), 'rt-import-contract-'));
    const offending = `import {getRunTypeId} from '@mionjs/run-types';\n`;
    for (const dir of ['test/tmp-fixture', 'test/.tmp-modules', 'test/tmp', 'test/nested/tmp_x', 'test/node_modules/pkg']) {
      mkdirSync(join(root, dir), {recursive: true});
      writeFileSync(join(root, dir, 'fixture.ts'), offending);
    }
    writeFileSync(join(root, 'test/real.test.ts'), offending);
    mkdirSync(join(root, 'test/tmpl'), {recursive: true});
    writeFileSync(join(root, 'test/tmpl/helper.ts'), offending);
    expect(runTypesImports(root).sort()).toEqual([
      'test/real.test.ts: @mionjs/run-types',
      'test/tmpl/helper.ts: @mionjs/run-types',
    ]);
  });
});

// The two verdaccio configs the release e2e runs on (host-npx lanes and the
// container lane). verdaccio parses them strictly: a repeated package key is a
// YAML error and it refuses the WHOLE file ("it does not look like a valid config")
// - which the host-npx backend used to report as a registry that "did not become
// ready", with nothing else to go on. The namespace rename produced exactly that: the
// old @ts-runtypes/* block became a second '@mionjs/*'. Both files must list each
// package pattern once, and the packages under test before the proxied catch-alls.
describe('verdaccio e2e registry configs', () => {
  const configs = [
    '.github/verdaccio.yaml',
    'container/pre-publish-e2e/registry/verdaccio.yaml',
    'container/drizzle-e2e/shared/registry/verdaccio.yaml',
  ];
  const packagePatterns = (file: string) => {
    const lines = readFileSync(join(REPO_ROOT, file), 'utf8').split('\n');
    const start = lines.findIndex((line) => /^packages:\s*$/.test(line));
    expect(start, `${file} has a packages: section`).toBeGreaterThan(-1);
    const patterns: string[] = [];
    for (const line of lines.slice(start + 1)) {
      if (/^\S/.test(line)) break; // next top-level key ends the section
      const match = line.match(/^  '([^']+)':\s*$/);
      if (match) patterns.push(match[1]);
    }
    return patterns;
  };

  for (const file of configs) {
    it(`${file} lists every package pattern once`, () => {
      const patterns = packagePatterns(file);
      expect(patterns.length).toBeGreaterThan(0);
      expect(new Set(patterns).size, `duplicate keys in ${patterns.join(', ')}`).toBe(patterns.length);
    });

    it(`${file} serves @mionjs/* locally, ahead of the proxied catch-alls`, () => {
      const patterns = packagePatterns(file);
      expect(patterns.indexOf('@mionjs/*')).toBe(0);
      expect(patterns.indexOf('@*/*')).toBeGreaterThan(0);
    });
  }
});

describe('.env.sample mirrors the env REGISTRY', () => {
  const sample = readFileSync(join(REPO_ROOT, '.env.sample'), 'utf8');

  it('has no drift today', () => {
    expect(sampleMirrorDrift(sample)).toEqual({missing: [], internal: [], unknown: []});
  });

  it('reads both live rows and commented-out knobs as declarations', () => {
    const keys = sampleKeys('GHCR_PAT=\n# MION_WEBSITE_PORT=3000\n# npm publish: reads it from here\n');
    expect([...keys].sort()).toEqual(['GHCR_PAT', 'MION_WEBSITE_PORT']);
  });

  it('flags a user-settable var that never reached .env.sample', () => {
    const registry = [{name: 'MION_NEW_KNOB', scope: 'dev', task: '-', desc: 'a knob nobody mirrored'}];
    expect(sampleMirrorDrift(sample, registry).missing).toEqual(['MION_NEW_KNOB']);
  });

  it('flags an internal var listed in .env.sample', () => {
    const registry = REGISTRY as RegistryEntry[];
    const internalName = registry.find((entry) => entry.scope === 'internal')!.name;
    const drifted = `${sample}\n# ${internalName}=/some/path\n`;
    expect(sampleMirrorDrift(drifted).internal).toEqual([internalName]);
  });

  it('flags a key in .env.sample that no registry row declares', () => {
    expect(sampleMirrorDrift(`${sample}\n# MION_GHOST_VAR=1\n`).unknown).toEqual(['MION_GHOST_VAR']);
  });
});

describe('twoslash VFS mounts the packages the examples import', () => {
  const EXAMPLES_SRC = join(REPO_ROOT, 'packages/private-examples/src');
  // What the endpoint mounts: a repo-relative `dir` and the npm `name` it sits under in the VFS (/node_modules/<name>/).
  const SITE_CONFIG = JSON.parse(readFileSync(join(REPO_ROOT, 'website.config.json'), 'utf8')) as {
    examples: {packages: {dir: string; name: string}[]; externalDeps: string[]; exampleDirs: string[]};
  };
  const PACKAGES = SITE_CONFIG.examples.packages;

  const mountedPackageNames = (): Set<string> => new Set(PACKAGES.map((pkg) => pkg.name));

  // The list lives in the config file alone: a second copy in the endpoint or the site script would drift.
  it('keeps the package list in website.config.json only', () => {
    expect(PACKAGES.length).toBeGreaterThan(10);
    expect(SITE_CONFIG.examples.exampleDirs).toEqual(['packages/private-examples/src']);
    for (const rel of [
      'container/website/site-layers/shared/server/api/twoslash.post.ts',
      'container/website/site-layers/shared/server/api/read-file.post.ts',
      'container/website/site-layers/shared/server/utils/code-import.ts',
      'container/website/site-layers/shared/server/utils/repo-root.ts',
      'container/website/site-layers/shared/nuxt.config.ts',
      'scripts/website/site.mjs',
    ]) {
      const source = readFileSync(join(REPO_ROOT, rel), 'utf8');
      for (const {name} of PACKAGES) expect(source, `${rel} names ${name}`).not.toMatch(new RegExp(`['"]${name}['"]`));
      expect(source, `${rel} names the examples folder`).not.toContain('private-examples');
      for (const dep of SITE_CONFIG.examples.externalDeps) expect(source, `${rel} names ${dep}`).not.toContain(`'${dep}'`);
    }
  });

  // The first-party package roots the docs examples actually import, e.g.
  // `@mionjs/run-types/formats` counts as the root `@mionjs/run-types`. Covers BOTH
  // scopes: one Nuxt install serves the runtypes site (RunTypes/* examples) and
  // the mion site (@mionjs/* examples) from the same twoslash endpoint.
  function importedPackageRoots(): Set<string> {
    const roots = new Set<string>();
    const walk = (dir: string): void => {
      for (const entry of readdirSync(dir)) {
        const full = join(dir, entry);
        if (statSync(full).isDirectory()) walk(full);
        else if (entry.endsWith('.ts')) {
          const source = readFileSync(full, 'utf8');
          for (const match of source.matchAll(/from\s+'(@(?:mion|mionjs)\/[^']+)'/g)) {
            const [scope, name] = match[1].split('/');
            roots.add(`${scope}/${name}`);
          }
        }
      }
    };
    walk(EXAMPLES_SRC);
    return roots;
  }

  it('mounts every first-party package the examples import', () => {
    const mounted = mountedPackageNames();
    const missing = [...importedPackageRoots()].filter((root) => !mounted.has(root)).sort();
    expect(missing).toEqual([]);
  });

  // What this guards is that a mount is a SCOPED npm name, never a bare directory
  // name. RunTypes/* is still one of those: devtools and bin keep that scope until
  // they fold into @mionjs/devtools, at which point it can come out of this list.
  // The mount also carries a `dir:` — the package DIRECTORY its .d.ts is read from.
  // The name-only checks above cannot see it, and a rename that moves a directory
  // leaves a mount pointing at nothing: twoslash then silently emits no hover markup,
  // which only the containerized docs smoke catches.
  it('every mounted package directory exists', () => {
    const dirs = PACKAGES.map((pkg) => pkg.dir);
    expect(dirs.length).toBeGreaterThan(0);
    const missing = dirs.filter((dir) => !existsSync(join(REPO_ROOT, dir)));
    expect(missing).toEqual([]);
  });

  it('mounts them under their scoped npm names, not the pre-scope directory names', () => {
    for (const name of mountedPackageNames()) expect(name).toMatch(/^@mionjs\//);
  });

  // twoslash.post.ts mounts the dir holding each `.` types entry: dists differ in layout, a wrong root renders an error.
  // Pinned: every manifest names an entry, the built dist holds it, example subpaths sit where classic resolution looks.
  const TYPES_SPELLINGS = 'exports["."].types or a top-level types';

  // Mirrors typesEntry() in twoslash.post.ts, but relative to the package dir.
  function declaredTypes(manifest: Record<string, any>, subpath: string): string | undefined {
    const entry = manifest.exports?.[subpath];
    const declared = typeof entry === 'string' ? entry : (entry?.types ?? (subpath === '.' ? manifest.types : undefined));
    return typeof declared === 'string' && declared.endsWith('.d.ts') ? posix.normalize(declared) : undefined;
  }

  function mountedPackages(): {dir: string; name: string; manifest: Record<string, any>}[] {
    return PACKAGES.map(({dir, name}) => ({
      dir,
      name,
      manifest: JSON.parse(readFileSync(join(REPO_ROOT, dir, 'package.json'), 'utf8')),
    }));
  }

  it('every mounted package names its `.` types entry, the file the mount root is derived from', () => {
    const packages = mountedPackages();
    expect(packages.length).toBeGreaterThan(0);
    const missing = packages.filter(({manifest}) => declaredTypes(manifest, '.') === undefined).map(({name}) => name);
    expect(missing, `no ${TYPES_SPELLINGS}`).toEqual([]);
  });

  // A built package must hold its entry where its manifest says. "Built" means what
  // the endpoint means: the root holds `.d.ts` files (it mounts nothing otherwise), so
  // a host that never built the package is skipped, and a build that emits a
  // different layout than the manifest declares (the drizzle shape, had the manifest
  // not followed it) fails. Not "the output dir exists": the root tsconfig is
  // incremental, so a package's `tsc --noEmit` typecheck (part of `pnpm run lint`)
  // leaves `.dist/esm/tsconfig.tsbuildinfo` behind with no types in it, which is
  // what an unbuilt CI checkout looks like.
  it('a built dist holds the entry the manifest declares', () => {
    const wrong: string[] = [];
    for (const {dir, name, manifest} of mountedPackages()) {
      const entry = declaredTypes(manifest, '.');
      if (!entry) continue;
      const root = join(REPO_ROOT, dir, posix.dirname(entry));
      if (!existsSync(root) || !hasDeclarations(root)) continue;
      if (!existsSync(join(REPO_ROOT, dir, entry))) wrong.push(`${name}: ${entry}`);
    }
    expect(wrong).toEqual([]);
  });

  function hasDeclarations(dir: string): boolean {
    for (const entry of readdirSync(dir)) {
      const full = join(dir, entry);
      if (statSync(full).isDirectory() ? hasDeclarations(full) : entry.endsWith('.d.ts')) return true;
    }
    return false;
  }

  // The endpoint resolves with classic node resolution (it ignores `exports`), so a
  // subpath import `@mionjs/x/sub` is found only as `<root>/sub.d.ts` or
  // `<root>/sub/index.d.ts` under the mounted root. Every subpath an example imports
  // must declare its types at one of those two places relative to the `.` entry.
  it('every first-party subpath the examples import sits where classic resolution finds it', () => {
    const byName = new Map(mountedPackages().map((pkg) => [pkg.name, pkg]));
    const subpaths = new Set<string>();
    const walk = (dir: string): void => {
      for (const entry of readdirSync(dir)) {
        const full = join(dir, entry);
        if (statSync(full).isDirectory()) walk(full);
        else if (entry.endsWith('.ts')) {
          for (const match of readFileSync(full, 'utf8').matchAll(/from\s+'(@mionjs\/[^'/]+)\/([^']+)'/g))
            subpaths.add(`${match[1]}\t${match[2]}`);
        }
      }
    };
    walk(EXAMPLES_SRC);
    expect(subpaths.size).toBeGreaterThan(0);
    const unreachable: string[] = [];
    for (const key of subpaths) {
      const [name, sub] = key.split('\t');
      const pkg = byName.get(name);
      if (!pkg) continue; // the mount-list test above reports it
      const root = posix.dirname(declaredTypes(pkg.manifest, '.') ?? '');
      const declared = declaredTypes(pkg.manifest, `./${sub}`);
      const reachable = [posix.join(root, `${sub}.d.ts`), posix.join(root, sub, 'index.d.ts')];
      if (!declared || !reachable.includes(declared))
        unreachable.push(`${name}/${sub}: types ${declared ?? '(none)'} is not one of ${reachable.join(' | ')}`);
    }
    expect(unreachable).toEqual([]);
  });
});

// `release all` publishes irreversibly, so help, a bare `release` and a typo must never reach it.
describe('miondevx release — help and typos never reach the publish umbrella', () => {
  const miondevx = (args: string[]): {status: number | null; stdout: string; stderr: string} => {
    const result = spawnSync(process.execPath, [join(REPO_ROOT, 'scripts/miondevx.mjs'), ...args], {encoding: 'utf8'});
    return {status: result.status, stdout: result.stdout ?? '', stderr: result.stderr ?? ''};
  };

  it('`release --help` prints the release usage and runs nothing', () => {
    const {status, stdout} = miondevx(['release', '--help']);
    expect(status).toBe(0);
    expect(stdout).toMatch(/^  e2e\b/m);
    // The umbrella's first step announces itself; its absence is the proof.
    expect(stdout).not.toContain('Fresh start');
    expect(stdout).not.toContain('preflight.mjs');
  });

  it('rejects a mistyped subcommand instead of running the umbrella', () => {
    const {status, stderr} = miondevx(['release', 'pacK']);
    expect(status).toBe(2);
    expect(stderr).toContain("unknown release command 'pacK'");
  });

  it('bare `release` prints help and does NOT start the chain', () => {
    const {status, stdout} = miondevx(['release']);
    expect(status).toBe(0);
    expect(stdout).toMatch(/^  all\b/m);
    expect(stdout).not.toContain('Fresh start');
  });

  it('the chain answers to `all`, with its flags intact', () => {
    const {status, stdout} = miondevx(['release', 'all', '--dry-run']);
    expect(status).toBe(0);
    expect(stdout).toContain('preflight.mjs');
    expect(stdout).toContain('publish.mjs');
  });

  it('rejects an unknown flag on the chain itself', () => {
    const {status, stderr} = miondevx(['release', 'all', '--oops']);
    expect(status).toBe(2);
    expect(stderr).toContain("unknown flag '--oops'");
  });

  // The exact command publish.yml and pre-publish.yml run, through the dispatcher.
  it('`release notes <newest>` prints that section and nothing else', () => {
    const changelog = readFileSync(join(REPO_ROOT, 'CHANGELOG.md'), 'utf8');
    const newest = /^## \[([^\]]+)\]/m.exec(changelog)?.[1] ?? '';
    const {status, stdout} = miondevx(['release', 'notes', newest]);
    expect(status).toBe(0);
    expect(stdout).toBe(releaseNotes(changelog, newest));
  });

  it('`release notes` of a version with no section fails with 1 and names it', () => {
    const {status, stdout, stderr} = miondevx(['release', 'notes', '9.9.9']);
    expect(status).toBe(1);
    expect(stdout).toBe('');
    expect(stderr).toContain('CHANGELOG.md has no "## [9.9.9]" section');
  });

  it('`release notes` with no version is a usage error', () => {
    const {status, stderr} = miondevx(['release', 'notes']);
    expect(status).toBe(2);
    expect(stderr).toContain('usage: miondevx release notes <version>');
  });

  it('`release --help` lists `notes <version>` from its registry row', () => {
    expect(miondevx(['release', '--help']).stdout).toMatch(/^ {2}notes <version> /m);
  });

  it('the package pre-hooks route every engine consumer through the trusted build check', () => {
    const scripts = JSON.parse(readFileSync(join(REPO_ROOT, 'package.json'), 'utf8')).scripts as Record<string, string>;
    expect(scripts.miondevx).toBe('node scripts/miondevx.mjs');
    expect(scripts.rtx).toBeUndefined();
    expect(scripts['check:builds']).toBe('node scripts/miondevx.mjs core build --trust-stamp');
    for (const hook of ['pretest', 'prelint', 'pretypecheck', 'pretest:bun', 'precheck-types-examples'])
      expect(scripts[hook], hook).toBe('pnpm run check:builds');
    const runTypes = JSON.parse(readFileSync(join(REPO_ROOT, 'packages/run-types/package.json'), 'utf8')).scripts as Record<
      string,
      string
    >;
    expect(runTypes.pretest).toBe('node ../../scripts/miondevx.mjs core build --trust-stamp');
  });

  it('build-free commands never touch the engine: no build lines on their output', () => {
    const lanes = miondevx(['core', 'fuzz-lanes']);
    expect(lanes.status).toBe(0);
    expect(lanes.stdout).not.toContain('Checking mion-bin/mion');
    expect(lanes.stderr).not.toContain('Checking mion-bin/mion');
    const env = miondevx(['env']);
    expect(`${env.stdout}${env.stderr}`).not.toContain('Checking mion-bin/mion');
  });

  it('every area prints its help and exits 0', () => {
    for (const area of ['core', 'website', 'bench', 'release', 'container', 'env', 'card']) {
      const {status, stdout} = miondevx([area, '--help']);
      expect(status, area).toBe(0);
      expect(stdout.split('\n')[0].startsWith(area), area).toBe(true);
    }
    expect(miondevx(['--help']).status).toBe(0);
    expect(miondevx([]).status).toBe(0);
  });

  it('an unknown command prints the usage built from the registry and exits 2', () => {
    for (const area of ['core', 'website']) {
      const {status, stderr} = miondevx([area, 'bogus']);
      expect(status, area).toBe(2);
      expect(stderr).toContain(`usage: miondevx ${area} <`);
      expect(stderr).toContain(`pnpm miondevx ${area} --help`);
    }
    const bench = miondevx(['bench', 'bogus']);
    expect(bench.status).toBe(2);
    expect(bench.stderr).toContain('usage: miondevx bench <');
  });

  it('keeps `miondevx --help` and `miondevx release --help` in sync (one source)', () => {
    // Both render from the registry: the full help carries every release command
    // (one line each), the area help adds the flags underneath.
    const full = miondevx(['--help']).stdout;
    const area = miondevx(['release', '--help']).stdout;
    const commands = area
      .split('\n')
      .filter((line) => /^  [a-z]/.test(line))
      .map((line) => line.trim().split(' ')[0]);
    expect(commands.length).toBeGreaterThan(10);
    for (const command of commands) expect(full).toContain(`  ${command}`);
    expect(area).toContain('--dry-run');
    expect(full).not.toContain('--dry-run');
  });
});

// MION_WEBSITE_CA_CERT is documented as "trust these certs in the image", but baking
// only helps an image we BUILD — the normal path pulls a prebuilt one from GHCR,
// which never saw this host's proxy CA. Its containers still reach the network at
// RUN time (verdaccio's uplink to npmjs), so the same certs must be mounted, as a
// FILE: NODE_EXTRA_CA_CERTS cannot take a directory.
describe('container CA plumbing — the run-time twin of the baked certs', () => {
  const caArgs = async (caSrc: string, dir: string): Promise<string[]> => {
    // @ts-expect-error — a plain .mjs script, no types
    const {caRunArgs} = await import('../../../scripts/container/image.mjs');
    return caRunArgs({caSrc, dir, mountOpts: ''}) as string[];
  };

  it('mounts a CA FILE and points Node at it', async () => {
    const dir = mkdtempSync(join(tmpdir(), 'rt-ca-'));
    const cert = join(dir, 'proxy.crt');
    writeFileSync(cert, '-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----\n');
    const args = await caArgs(cert, dir);
    expect(args).toContain('-v');
    expect(args.some((arg) => arg.startsWith(`${cert}:`) && arg.endsWith(':ro'))).toBe(true);
    const mount = args.find((arg) => arg.startsWith(`${cert}:`))!.split(':')[1];
    expect(args).toContain(`NODE_EXTRA_CA_CERTS=${mount}`);
  });

  it('concatenates a CA DIR into one bundle, since Node cannot take a dir', async () => {
    const dir = mkdtempSync(join(tmpdir(), 'rt-ca-'));
    const certsDir = join(dir, 'certs');
    mkdirSync(certsDir, {recursive: true});
    writeFileSync(join(certsDir, 'a.crt'), 'AAA\n');
    writeFileSync(join(certsDir, 'b.crt'), 'BBB\n');
    const args = await caArgs(certsDir, dir);
    const bundle = args[args.indexOf('-v') + 1].split(':')[0];
    expect(bundle.endsWith('.crt')).toBe(true);
    const written = readFileSync(bundle, 'utf8');
    expect(written).toContain('AAA');
    expect(written).toContain('BBB');
  });

  it('adds nothing when there is no CA to add', async () => {
    const dir = mkdtempSync(join(tmpdir(), 'rt-ca-'));
    expect(await caArgs(join(dir, 'missing.crt'), dir)).toEqual([]);
  });
});

// pnpm 11.1.1's bundled node-gyp fails behind an HTTP proxy, so a pin left behind breaks that image's native builds.
describe('every container image runs the workspace pnpm', () => {
  it('pins each Containerfile PNPM_VERSION and each _deps packageManager to the root packageManager', () => {
    const rootPnpm = JSON.parse(readFileSync(join(REPO_ROOT, 'package.json'), 'utf8')).packageManager;
    expect(rootPnpm).toMatch(/^pnpm@\d+\.\d+\.\d+$/);
    const skipDeps = (path: string) => path.includes('node_modules');
    const pins = [
      ...globSync('container/**/Containerfile', {cwd: REPO_ROOT, exclude: skipDeps}).flatMap((file) =>
        [...readFileSync(join(REPO_ROOT, file), 'utf8').matchAll(/^ARG PNPM_VERSION=(\S*)$/gm)].map((match) => ({
          file,
          pin: `pnpm@${match[1]}`,
        }))
      ),
      ...globSync('container/**/package.json', {cwd: REPO_ROOT, exclude: skipDeps}).flatMap((file) => {
        const packageManager = JSON.parse(readFileSync(join(REPO_ROOT, file), 'utf8')).packageManager;
        return packageManager?.startsWith('pnpm@') ? [{file, pin: packageManager}] : [];
      }),
    ];
    expect(pins.filter(({file}) => file.endsWith('Containerfile')).length).toBeGreaterThanOrEqual(7);
    expect(pins.filter(({pin}) => pin !== rootPnpm)).toEqual([]);
  });
});

// The serialization benchmark points the resolver at the MARKER package's own
// tsconfig, but the container mounts that package at
// <competitor>/node_modules/@mionjs/run-types — one path segment deeper than
// packages/run-types sits in the repo, because the scoped rename split the
// name in two. Its `extends` chain climbs OUT of the package (to the repo-root
// tsconfig), so that link lands on a container path holding nothing and the
// resolver dies with "tsconfig parse failed: Cannot read file
// …/node_modules/tsconfig.json" before scanning a single site. That is how the
// v0.11.0 website deploy failed. Same family as the twoslash mount-name drift
// above, and equally invisible from this repo's CI: the bench is containerized,
// so only a manual deploy run finds it.
describe('the serialization bench mounts the marker tsconfig chain', () => {
  const GEN_SERIALIZATION = join(REPO_ROOT, 'scripts/website/bench-data/gen-serialization.mjs');

  const bench = async (): Promise<{
    SERIALIZATION_TSCONFIG: string;
    serializationRunArgs: (cfg: {engine: string; image: string; mountOpts: string; runNetwork: string}, out: string) => string[];
    // @ts-expect-error — a plain .mjs script, no types
  }> => import('../../../scripts/website/bench-data/bench.mjs');

  // A tsconfig's `extends`, as a list (TS 5 allows an array). These configs are
  // JSONC, so strip comments and trailing commas before parsing. This lives here
  // and not in bench.mjs on purpose: the argv hard-codes the ONE mount the chain
  // needs today, and this is the independent check that the chain still ends
  // there. Production code stays a plain list of `-v` pairs.
  const tsconfigExtends = (file: string): string[] => {
    const text = readFileSync(file, 'utf8')
      .replace(/"(?:\\.|[^"\\])*"|\/\*[\s\S]*?\*\/|\/\/[^\n]*/g, (match) => (match.startsWith('"') ? match : ''))
      .replace(/,(\s*[}\]])/g, '$1');
    const extended = JSON.parse(text).extends;
    if (!extended) return [];
    return Array.isArray(extended) ? extended : [extended];
  };

  const runArgs = async (): Promise<string[]> => {
    const {serializationRunArgs} = await bench();
    return serializationRunArgs({engine: 'podman', image: 'tsrt-website:dev', mountOpts: '', runNetwork: ''}, '/tmp/bench-out');
  };

  // The container filesystem the stage's own argv defines: container path -> host path.
  const containerFs = (args: string[]): Map<string, string> => {
    const mounts = new Map<string, string>();
    for (let i = 0; i < args.length; i++) {
      if (args[i] !== '-v') continue;
      const [hostPath, containerPath] = args[i + 1].split(':');
      mounts.set(containerPath, hostPath);
    }
    return mounts;
  };

  // Longest-prefix translation back to the host — what a resolver running in the
  // container would actually find at `containerPath`.
  const toHost = (mounts: Map<string, string>, containerPath: string): string | undefined => {
    let best: string | undefined;
    for (const mount of mounts.keys()) {
      if (containerPath !== mount && !containerPath.startsWith(`${mount}/`)) continue;
      if (best === undefined || mount.length > best.length) best = mount;
    }
    return best === undefined ? undefined : join(mounts.get(best)!, containerPath.slice(best.length));
  };

  it('every link of the chain resolves to a real file inside the container', async () => {
    const {SERIALIZATION_TSCONFIG} = await bench();
    const args = await runArgs();
    const mounts = containerFs(args);
    // The plugin's cwd, taken from the argv rather than restated here.
    const packageRoot = args
      .find((arg) => arg.startsWith('MION_VALIDATION_BENCH_PACKAGE_ROOT='))
      ?.slice('MION_VALIDATION_BENCH_PACKAGE_ROOT='.length);
    expect(packageRoot).toBeTruthy();

    const unresolved: string[] = [];
    const seen = new Set<string>();
    const walk = (containerPath: string): void => {
      if (seen.has(containerPath)) return;
      seen.add(containerPath);
      const hostPath = toHost(mounts, containerPath);
      if (hostPath === undefined || !existsSync(hostPath)) {
        unresolved.push(containerPath);
        return;
      }
      for (const target of tsconfigExtends(hostPath)) {
        if (!target.startsWith('.')) continue; // bare specifier: the container's own node_modules
        // Container paths are always posix, whatever OS the test runs on.
        walk(posix.resolve(posix.dirname(containerPath), target.endsWith('.json') ? target : `${target}.json`));
      }
    };
    walk(`${packageRoot}/${SERIALIZATION_TSCONFIG}`);

    expect(unresolved).toEqual([]);
    // The chain has to actually leave the package — otherwise this passes for the
    // wrong reason and stops guarding anything.
    expect([...seen].some((path) => !path.startsWith(`${packageRoot}/`))).toBe(true);
  });

  it('pins the tsconfig gen-serialization.mjs actually hands the plugin', async () => {
    const {SERIALIZATION_TSCONFIG} = await bench();
    const passed = [...readFileSync(GEN_SERIALIZATION, 'utf8').matchAll(/tsconfig:\s*'([^']+)'/g)].map((match) => match[1]);
    expect(passed).toEqual([SERIALIZATION_TSCONFIG]);
  });

  // The marker package's test program deliberately contains Error-severity types
  // (the alwaysThrow suites), and buildStart scans everything the tsconfig
  // includes — so the strict default refuses to boot the project and the bench
  // dies with "build stopped on N mion errors" before measuring a
  // single case. Its vitest config opts out for exactly this reason; the bench
  // loads the same program through the same plugin and has to as well.
  it('downgrades every code, like the vitest config over the same program', () => {
    const call = /runtypesPlugin\(\{([^}]*)\}/.exec(readFileSync(GEN_SERIALIZATION, 'utf8'));
    expect(call).toBeTruthy();
    expect(call![1]).toMatch(/downgradeErrors:\s*'\*'/);
  });
});

// Nuxt Content orders pages by their numeric filename prefix, and it sorts them
// as TEXT: with single-digit prefixes a 10th entry lands second (1 < 10 < 2).
// That is how `10.linting.md` once rendered as the guide's second nav item —
// nothing errors, the diff looks fine, and only the rendered nav is wrong, so
// review cannot catch it. Two digits everywhere makes the trap unreachable, and
// the prefix is stripped from the URL, so padding costs no route changes.
describe('website-content-prefixes', () => {
  // One content tree, one dir per subsite (container/website/content/<NN>.<id>),
  // discovered rather than listed so a new subsite cannot slip the check.
  const CONTENT_ROOT = join(REPO_ROOT, 'container/website/content');
  const CONTENT_DIRS = readdirSync(CONTENT_ROOT)
    .filter((name) => /^\d+\./.test(name) && statSync(join(CONTENT_ROOT, name)).isDirectory())
    .map((name) => ({site: name, dir: join(CONTENT_ROOT, name)}));
  const PREFIXED = /^(\d+)\./;

  const entriesIn = (dir: string): string[] => readdirSync(dir);

  it('names no page with the word "index" in its file name, except a real index.md', () => {
    // Nuxt Content's navigation builder (runtime/internal/navigation.js) decides a file
    // is a folder index with an UNANCHORED /index/ match on the file name, so
    // "03.indexes-constraints.md" rendered as a folder with itself as its only child
    // in the sidebar. Until that check is anchored upstream, no slug may contain the word.
    const offenders: string[] = [];
    const visit = (dir: string): void => {
      for (const entry of readdirSync(dir, {withFileTypes: true})) {
        if (entry.isDirectory()) visit(join(dir, entry.name));
        else if (entry.name.endsWith('.md') && entry.name !== 'index.md' && /index/i.test(entry.name))
          offenders.push(join(dir, entry.name).replace(REPO_ROOT + '/', ''));
      }
    };
    visit(CONTENT_ROOT);
    expect(offenders).toEqual([]);
  });

  it('checks the three subsites', () => {
    expect(CONTENT_DIRS.map((entry) => entry.site)).toEqual(['01.rpc', '02.runtypes', '03.benchmarks']);
  });

  it('every numbered content entry uses a two-digit prefix', () => {
    const offenders: string[] = [];
    const visit = (dir: string, relative: string): void => {
      for (const name of entriesIn(dir)) {
        const prefix = PREFIXED.exec(name)?.[1];
        if (prefix !== undefined && prefix.length !== 2) offenders.push(posix.join(relative, name));
        if (statSync(join(dir, name)).isDirectory()) visit(join(dir, name), posix.join(relative, name));
      }
    };
    for (const {site, dir} of CONTENT_DIRS) visit(dir, site);
    expect(offenders).toEqual([]);
  });

  it('finds the numbered pages it claims to be checking', () => {
    for (const {dir} of CONTENT_DIRS) {
      const sections = entriesIn(dir).filter((name) => PREFIXED.test(name) && statSync(join(dir, name)).isDirectory());
      expect(sections.length).toBeGreaterThan(1);
      for (const section of sections) expect(entriesIn(join(dir, section)).some((name) => PREFIXED.test(name))).toBe(true);
    }
  });
});

// The homepage's test-count tiles are generated (scripts/website/gen-test-counts.mjs)
// because the hand-typed ones drifted by thousands of tests before anyone noticed.
// Nothing else checks the seam between the generated file, the component that reads
// it, and the content that names a count — and each end is in a different language.
describe('website-test-counts', () => {
  const COUNTS_FILE = join(REPO_ROOT, 'container/website/site-layers/shared/app/data/test-counts.json');
  const STAT_TILES = join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/StatTiles.vue');
  // The tiles live on the root landing (2026-09, moved off the runtypes home page:
  // the claim is about the whole project, not one package). Their list is authored in
  // HomeTestTiles.vue rather than in the page: on the landing collection a component's
  // frontmatter list collapses to its first key, silently.
  const HOME = join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/HomeTestTiles.vue');

  // The client tests' globalSetup starts a server in the listing process and logs its port on stdout,
  // so a stdout parse failed and the generator silently kept a count thousands of tests stale.
  it('reads the declared-test listing from a file, never from stdout', () => {
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/gen-test-counts.mjs'), 'utf8');
    expect(generator).toContain("'scripts/website/list-declared-tests.mjs'), file]");
    expect(generator).not.toMatch(/JSON\.parse\(listed\.stdout\)/);
  });

  // `vitest list` drops skipped tests and suites skip per host, so the release gate's count failed --check.
  it('counts skipped tests too, so the number never moves with the host', () => {
    const dir = mkdtempSync(join(tmpdir(), 'declared-tests-'));
    try {
      writeFileSync(join(dir, 'vitest.config.mjs'), "export default {test: {globals: true, include: ['*.test.mjs']}};\n");
      writeFileSync(
        join(dir, 'a.test.mjs'),
        "it('runs', () => {});\nit.skip('skipped', () => {});\nit.skipIf(true)('host-gated', () => {});\ndescribe.skip('off', () => { it('inner', () => {}); });\n"
      );
      const out = join(dir, 'tests.json');
      const listed = spawnSync(process.execPath, [join(REPO_ROOT, 'scripts/website/list-declared-tests.mjs'), out], {
        cwd: dir,
        encoding: 'utf8',
      });
      expect(listed.status, listed.stderr).toBe(0);
      expect(JSON.parse(readFileSync(out, 'utf8'))).toHaveLength(4);
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  });

  it('the release gate builds the playground wasm before the suite, so it runs the engine tests', () => {
    const gate = readFileSync(join(REPO_ROOT, '.github/workflows/release-gate.yml'), 'utf8');
    const build = gate.indexOf('run: node container/website/site-layers/mion-io/scripts/build-playground.mjs');
    expect(build).toBeGreaterThan(-1);
    expect(build).toBeLessThan(gate.indexOf('run: pnpm test'));
  });

  it('ships a committed count the component can import', () => {
    expect(existsSync(COUNTS_FILE)).toBe(true);
    const counts = JSON.parse(readFileSync(COUNTS_FILE, 'utf8'));
    // Sanity, not exactness: the numbers move on every PR. A zero or a missing
    // branch means the generator fell back to nothing and the tile would read "0".
    expect(counts.frontEnd.tests).toBeGreaterThan(1000);
    expect(counts.frontEnd.files).toBeGreaterThan(100);
    expect(counts.go.tests).toBeGreaterThan(100);
  });

  it('every `source` the homepage names is one the component can resolve', () => {
    const known = [...readFileSync(STAT_TILES, 'utf8').matchAll(/^\s{2}(\w+): testCounts\./gm)].map((match) => match[1]);
    expect(known.length).toBeGreaterThan(0);
    const used = [...readFileSync(HOME, 'utf8').matchAll(/source: '(\w+)'/g)].map((match) => match[1]);
    expect(used.length).toBeGreaterThan(0);
    expect(used.filter((source) => !known.includes(source))).toEqual([]);
  });

  it('the landing page names the tiles component instead of authoring the list', () => {
    // The regression this guards: the same YAML that renders three tiles on a docs
    // page arrives on the landing collection as ONE tile carrying only `source`, with
    // no error anywhere. Keeping the list in the component is what makes it render.
    const landing = readFileSync(join(REPO_ROOT, 'container/website/content/index.md'), 'utf8');
    expect(landing).toContain(':home-test-tiles');
    expect(landing, 'the tile list is back in the page').not.toContain('stat-tiles');
  });

  it('the fuzzing tile links a harness that exists', () => {
    // The tile's only outbound link, and the one number on the block that is not
    // generated: a moved harness would leave the homepage pointing at a 404.
    const action = /to: 'https:\/\/github\.com\/MionKit\/mion\/tree\/main\/([^']+)'/.exec(readFileSync(HOME, 'utf8'));
    expect(action, 'the fuzz tile names a harness path').not.toBeNull();
    expect(existsSync(join(REPO_ROOT, action![1])), `${action![1]} exists`).toBe(true);
  });

  it('the test-count tiles carry no hand-typed number', () => {
    // Guards the regression this replaced: a literal `value:` next to the generated
    // tiles is a number nothing updates. The non-numeric tiles (the "∞" fuzzing one)
    // are still allowed to be literal.
    const tiles = readFileSync(HOME, 'utf8');
    const numericLiterals = [...tiles.matchAll(/value: '([\d,]+)'/g)].map((match) => match[1]);
    expect(numericLiterals).toEqual([]);
  });
});

// Same seam as the test counts: a generated file, a component reading it and a page naming the
// component, each in a different language and nothing else checking they still meet.
describe('website-client-size', () => {
  const SIZE_FILE = join(REPO_ROOT, 'container/website/site-layers/shared/app/data/client-size.json');
  const COMPONENT = join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/ClientSize.vue');
  const RPC_HOME = join(REPO_ROOT, 'container/website/content/01.rpc/01.introduction/01.about-mion-rpc.md');

  it('ships a committed size the component can import', () => {
    expect(existsSync(SIZE_FILE)).toBe(true);
    const size = JSON.parse(readFileSync(SIZE_FILE, 'utf8'));
    // Sanity, not exactness: a zero means the generator fell back to nothing and the page claims the client is free.
    expect(size.client.gzipped).toBeGreaterThan(1000);
    expect(size.client.minified).toBeGreaterThan(size.client.gzipped);
  });

  // A version bump moved the gzipped size by 4 bytes without changing the shown 19.9 kB, and the
  // exact-bytes check failed a release gate over it.
  it('the release check passes while the page would show the same size', () => {
    const committed = {minified: 61190, gzipped: 20408};
    expect(showsSameSize({minified: 61190, gzipped: 20412}, committed)).toBe(true);
    expect(showsSameSize({minified: 61190, gzipped: 20500}, committed)).toBe(false);
    expect(showsSameSize({minified: 61400, gzipped: 20408}, committed)).toBe(false);
    expect(showsSameSize(committed, null)).toBe(false);
  });

  it('the check and the component format the size the same way', () => {
    expect(sizeLabel(20412)).toBe('19.9 kB');
    expect(readFileSync(COMPONENT, 'utf8')).toContain('`${(bytes.value / 1024).toFixed(1)} kB`');
  });

  it('the component reads the generated file rather than a literal', () => {
    const component = readFileSync(COMPONENT, 'utf8');
    expect(component).toContain("from '../../data/client-size.json'");
  });

  it('the page carries no hand-typed size beside the component', () => {
    // The line is off the page for now; the generator, the committed file and the release gate stay.
    const home = readFileSync(RPC_HOME, 'utf8');
    if (!home.includes(':client-size')) return;
    expect(home).toMatch(/Your app ships less/);
    expect(home.replace(/:client-size/g, ''), 'a literal size crept into the page').not.toMatch(/\d+(\.\d+)?\s*kB/);
  });
});

// A mock generator has no place in a browser bundle that only calls routes, and one re-export on
// the barrel puts it back in every bundle that touches a format.
describe('run-types mocking subpath', () => {
  const RUN_TYPES = join(REPO_ROOT, 'packages/run-types');

  it('the main entry exports no mock name', () => {
    const barrel = readFileSync(join(RUN_TYPES, 'src/index.ts'), 'utf8');
    const reexports = [...barrel.matchAll(/^export .*from '(\.\/mocking\/[^']+)';$/gm)].map((match) => match[1]);
    expect(reexports).toEqual([]);
  });

  it('the formats entry does not drag the mock registrations in', () => {
    const formats = readFileSync(join(RUN_TYPES, 'src/formats/index.ts'), 'utf8');
    // createMockData.ts already registers these; a copy here is what shipped them.
    expect(formats).not.toMatch(/^import '\.\.\/mocking\//m);
  });

  it('publishes the subpath the docs and examples import', () => {
    const exports = JSON.parse(readFileSync(join(RUN_TYPES, 'package.json'), 'utf8')).exports;
    expect(Object.keys(exports)).toContain('./mocking');
    expect(exports['./mocking'].source).toBe('./src/mocking/index.ts');
    expect(existsSync(join(RUN_TYPES, 'src/mocking/index.ts'))).toBe(true);
  });
});

// Nothing under test/ may reach the client's tarball: those files import vitest and node:child_process.
describe('client published surface', () => {
  // Checks the resolved file list, not `exclude`: these tsconfigs are JSONC, and `extends` can lose an exclude.
  it('the build program excludes the test tree', () => {
    const config = join(REPO_ROOT, 'packages/rpc-client/tsconfig.build.json');
    const parsed = ts.getParsedCommandLineOfConfigFile(
      config,
      {},
      {
        ...ts.sys,
        onUnRecoverableConfigFileDiagnostic: (diagnostic) =>
          expect.fail(ts.flattenDiagnosticMessageText(diagnostic.messageText, ' ')),
      }
    );
    const inTestTree = (parsed?.fileNames ?? []).filter((file) => file.includes('/packages/rpc-client/test/'));
    expect(inTestTree).toEqual([]);
    expect(parsed?.fileNames.length, 'the build program matched nothing, so the check stopped meaning anything').toBeGreaterThan(
      10
    );
  });

  it('no client source module is a test helper', () => {
    // The build excludes only *.spec.ts, so a test helper under src/ ships in the tarball (testUtils.ts once did).
    const strays = globSync('src/**/*{testUtils,testHelpers,mocks}*.ts', {cwd: join(REPO_ROOT, 'packages/rpc-client')});
    expect(strays).toEqual([]);
  });
});

// Own entries, so an installer never pulls the router in and no main barrel grows per middleware.
describe('core, client and router publish their middlewares on a ./middlewares subpath', () => {
  const PACKAGES = ['packages/core', 'packages/rpc-client', 'packages/rpc-router'];

  it('each declares the subpath and keeps it off the main barrel', () => {
    for (const dir of PACKAGES) {
      const exports = JSON.parse(readFileSync(join(REPO_ROOT, dir, 'package.json'), 'utf8')).exports;
      expect(exports['./middlewares']?.source, dir).toBe('./middlewares.ts');
      expect(readFileSync(join(REPO_ROOT, dir, 'index.ts'), 'utf8'), dir).not.toMatch(/middlewares(\.ts)?['"]/);
    }
  });

  it('the client installers import the router for types only', () => {
    const dir = join(REPO_ROOT, 'packages/rpc-client/src/middlewares');
    const files = [join(REPO_ROOT, 'packages/rpc-client/middlewares.ts')];
    if (existsSync(dir)) files.push(...readdirSync(dir).map((file) => join(dir, file)));
    for (const file of files) {
      const source = readFileSync(file, 'utf8');
      expect(source, file).not.toMatch(/^import\s+(?!type\b)[^;]*from\s+'@mionjs\/router/m);
    }
  });
});

// A cache reset belongs to a test run, never to a shipped bundle, and `export *` put these two on
// the barrel every client imports.
describe('core keeps test helpers off the barrel', () => {
  const CORE = join(REPO_ROOT, 'packages/core');
  const TEST_ONLY = ['resetJitFnCaches', 'resetJitFunctionsCache'];

  it('publishes them on the ./testing subpath instead', () => {
    const exports = JSON.parse(readFileSync(join(CORE, 'package.json'), 'utf8')).exports;
    expect(Object.keys(exports)).toContain('./testing');
    const entry = readFileSync(join(CORE, 'testing.ts'), 'utf8');
    for (const name of TEST_ONLY) expect(entry, name).toContain(name);
  });

  it('the modules the barrel re-exports define none of them', () => {
    // index.ts uses `export *`, so a definition in either module is a barrel export.
    for (const file of ['src/routerUtils.ts', 'src/runtypes/mionAdapter.ts']) {
      const source = readFileSync(join(CORE, file), 'utf8');
      for (const name of TEST_ONLY)
        expect(source, `${file} defines ${name}`).not.toMatch(new RegExp(`export function ${name}\\b`));
    }
  });
});

// ── mion server benchmarks (container/mion-bench) ──────────────────────────────
//
// Three hand-maintained mirrors, none of which any other check covers, and each of
// which fails SILENTLY — as a missing table column or a page that renders "not
// generated yet" long after the deploy went green:
//
//   - apps registry <-> app sources <-> _deps manifests <-> Containerfile install
//     layers. The image is deps-only, so an app added to the registry without a
//     manifest AND a COPY+install layer has no node_modules and never runs.
//   - the docs pages name datasets (`bench="servers-<suite>"`) that only exist if
//     the driver runs that suite and the generator emits it.
//   - the bars shell ServerBenchBars renders is what check-static greps for.
describe('mion server benchmarks stay wired end to end', () => {
  const BENCH_DIR = join(REPO_ROOT, 'container/mion-bench');
  const CONTAINERFILE = readFileSync(join(BENCH_DIR, 'Containerfile'), 'utf8');
  const MION_VITE_CONFIG = readFileSync(join(BENCH_DIR, 'apps/mion/vite.config.ts'), 'utf8');
  const MION_CONTENT = join(REPO_ROOT, 'container/website/content');

  async function loadApps() {
    return (await import(join(BENCH_DIR, 'shared/apps.mjs'))) as {APPS: AppEntry[]};
  }
  interface AppEntry {
    name: string;
    dir: string;
    entry: string;
    runtime: string;
    family: string;
    versionOf: string;
    wire?: string;
    twinOf?: string;
  }

  it('every app has its source entry, its own _deps manifest and an image install layer', async () => {
    const {APPS} = await loadApps();
    expect(APPS.length).toBeGreaterThan(5);
    for (const app of APPS) {
      // The mion lanes share one project and are BUILT, so their entry is a dist
      // artifact that only exists after a run; the rest ship their entry as source.
      if (app.family !== 'mion') {
        expect(existsSync(join(BENCH_DIR, 'apps', app.dir, app.entry)), `${app.name}: missing apps/${app.dir}/${app.entry}`).toBe(
          true
        );
      }
      expect(
        existsSync(join(BENCH_DIR, '_deps', app.dir, 'package.json')),
        `${app.name}: missing _deps/${app.dir}/package.json`
      ).toBe(true);
      expect(CONTAINERFILE, `${app.name}: Containerfile has no install layer for _deps/${app.dir}`).toContain(
        `_deps/${app.dir}/package.json`
      );
    }
  });

  it('every mion lane runs a bundle the mion build emits', async () => {
    // The mion entries are dist artifacts, so the check above cannot see one with no vite input.
    const {APPS} = await loadApps();
    for (const app of APPS.filter((entry) => entry.family === 'mion')) {
      const name = /^dist\/(.+)\.mjs$/.exec(app.entry)?.[1];
      expect(name, `${app.name}: entry ${app.entry} is not a dist bundle`).toBeTruthy();
      expect(MION_VITE_CONFIG, `${app.name}: apps/mion/vite.config.ts has no '${name}' input`).toContain(`'${name}': resolve(`);
    }
  });

  it('a compact lane has its codec built and a real lane to be compared against', async () => {
    const {APPS} = await loadApps();
    const compact = APPS.filter((app) => app.wire === 'compact');
    expect(compact.map((app) => app.name)).toEqual(['mion.compact']);
    expect(MION_VITE_CONFIG, 'the harness imports dist/compact-wire.mjs, which nothing builds').toContain(
      "'compact-wire': resolve("
    );
    expect(readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8')).toContain('dist/compact-wire.mjs');
    for (const app of APPS.filter((entry) => entry.twinOf)) {
      expect(
        APPS.some((entry) => entry.name === app.twinOf && !entry.twinOf),
        `${app.name}: twinOf '${app.twinOf}' is not a lane`
      ).toBe(true);
    }
  });

  it('the harness project is baked too (it holds the sampler)', () => {
    expect(existsSync(join(BENCH_DIR, '_deps/harness/package.json'))).toBe(true);
    expect(CONTAINERFILE).toContain('_deps/harness/package.json');
    const manifest = JSON.parse(readFileSync(join(BENCH_DIR, '_deps/harness/package.json'), 'utf8'));
    expect(Object.keys(manifest.dependencies ?? {})).toContain('pidusage');
  });

  // A node-based load generator competes with the server on the same box and tops out before a bun server does.
  it('the load generator is wrk, installed in the image', () => {
    expect(CONTAINERFILE, 'the image never installs wrk, so every lane would fail on PATH').toMatch(
      /apt-get install[^\n]*\bwrk\b/
    );
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    expect(harness).toContain("spawn('wrk'");
  });

  it('the wrk script ships beside the harness and is mounted into the container', () => {
    expect(existsSync(join(BENCH_DIR, 'harness/wrk.lua'))).toBe(true);
    const driver = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/mion-bench.mjs'), 'utf8');
    // The image is deps-only: a script that is not mounted simply is not there at run time.
    expect(driver, 'harness/wrk.lua is never bind-mounted').toContain('harness/wrk.lua');
    expect(driver, 'harness/wire.mjs is never bind-mounted').toContain('harness/wire.mjs');
  });

  it('every request carries a fresh id', () => {
    // A framework that memoized on the body would otherwise be measured serving its cache.
    // wrk builds requests in Lua, so run.mjs splits one body around its id and the script
    // stamps a new one between the halves.
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    expect(harness, 'run.mjs no longer splits the body around its id').toContain('bodyTemplate(body, id)');
    const lua = readFileSync(join(BENCH_DIR, 'harness/wrk.lua'), 'utf8');
    expect(lua).toContain('randomId');
    expect(lua, 'the body prefix/suffix halves are not read from the job dir').toContain('body.prefix');
    // Upstream pasted the JSON bodies into its Lua script, which left a second copy to
    // drift from the payload builders and could not express the payload-size sweep at all.
    expect(lua, 'a payload literal came back into the Lua script').not.toContain('john_smith');
  });

  it('every dataset the mion pages ask for is one the generator emits', async () => {
    const {SUITE_KEYS} = (await import(join(BENCH_DIR, 'shared/suites.mjs'))) as {SUITE_KEYS: string[]};
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-servers-docs.mjs'), 'utf8');

    // What the content tree fetches, from every component that reads a server dataset.
    const referenced = new Set<string>();
    const twinsAsked: string[] = [];
    const walk = (dir: string) => {
      for (const entry of readdirSync(dir, {withFileTypes: true})) {
        const full = join(dir, entry.name);
        if (entry.isDirectory()) {
          walk(full);
          continue;
        }
        if (!entry.name.endsWith('.md')) continue;
        const markdown = readFileSync(full, 'utf8');
        for (const match of markdown.matchAll(/:server-bench-bars\{([^}]*)\}/g)) {
          const bench = /bench=['"]([^'"]+)['"]/.exec(match[1])?.[1];
          if (bench) referenced.add(bench);
          const twins = /twins=['"]([^'"]+)['"]/.exec(match[1])?.[1];
          if (twins) twinsAsked.push(twins);
        }
        // The root landing's summary names its server dataset as `servers="…"`.
        for (const match of markdown.matchAll(/:home-bench-table\{([^}]*)\}/g)) {
          const bench = /servers=['"]([^'"]+)['"]/.exec(match[1])?.[1];
          if (bench) referenced.add(bench);
        }
      }
    };
    walk(MION_CONTENT);
    expect(referenced.size).toBeGreaterThan(0);

    // Everything the runner can produce: the three suites plus the sweep.
    const emitted = new Set([...SUITE_KEYS, 'payload-sizes'].map((suite) => `servers-${suite}`));
    const unknown = [...referenced].filter((bench) => !emitted.has(bench)).sort();
    expect(unknown, 'the mion pages reference datasets no benchmark suite produces').toEqual([]);
    // And each of those suites has a label in the generator, or the page renders a
    // heading named after a raw key.
    for (const bench of referenced)
      expect(generator, `gen-servers-docs.mjs has no SUITE_META for ${bench}`).toContain(`'${bench.replace('servers-', '')}':`);

    // Asking for twins of a lane with none silently draws the base alone.
    const {APPS} = await loadApps();
    const bases = new Set(APPS.map((app) => app.twinOf).filter(Boolean));
    expect(twinsAsked.length, 'no page draws the compact lane').toBeGreaterThan(0);
    expect(twinsAsked.filter((base) => !bases.has(base))).toEqual([]);
  });

  it('every reader of a server dataset hides the twin lanes unless asked', () => {
    // Twins share the datasets, so a reader that skips the filter puts them on every chart.
    const component = (name: string) =>
      readFileSync(join(REPO_ROOT, `container/website/site-layers/shared/app/components/content/${name}.vue`), 'utf8');
    for (const name of ['ServerBenchBars', 'HomeBenchTable'])
      expect(component(name), `${name} reads server rows without visibleRows`).toMatch(
        /import \{[^}]*visibleRows[^}]*\} from '\.\.\/\.\.\/utils\/serverBenchRows'/
      );
    expect(component('ServerBenchBars')).toContain('visibleRows(source, props.twins)');
    expect(component('HomeBenchTable')).toContain('visibleRows(serversIndex.value?.rows ?? [])');
  });

  it('the benchmark geometric means are computed in one place, for the pages and the home summary', () => {
    // BenchTable's "Overall" row and HomeBenchTable's headline for the same dataset must agree.
    const shared = join(REPO_ROOT, 'container/website/site-layers/shared/app/utils/benchAggregate.js');
    expect(existsSync(shared)).toBe(true);
    for (const name of ['BenchTable', 'HomeBenchTable', 'RuntypesBenchBars']) {
      const component = readFileSync(
        join(REPO_ROOT, `container/website/site-layers/shared/app/components/content/${name}.vue`),
        'utf8'
      );
      expect(component, `${name} imports the shared helpers`).toContain("from '../../utils/benchAggregate'");
      expect(component, `${name} carries its own geomean`).not.toMatch(
        /function (geomean|rowMeans|meanWithWorstFill|caseSupported|aggregateRows)\(/
      );
    }
  });

  it('the benchmark numbers are formatted in one place, for the tables and the charts', () => {
    // Same reason as the geomeans: a value must not read "1.2M/s" on the chart and
    // "1200000" in the table, and the two disagreed on which metrics are
    // lower-is-better before this was shared (bytes counted as higher-is-better).
    const shared = join(REPO_ROOT, 'container/website/site-layers/shared/app/utils/benchFormat.ts');
    expect(existsSync(shared)).toBe(true);
    for (const name of ['BenchTable', 'RuntypesBenchBars']) {
      const component = readFileSync(
        join(REPO_ROOT, `container/website/site-layers/shared/app/components/content/${name}.vue`),
        'utf8'
      );
      expect(component, `${name} imports the shared formatters`).toContain("from '../../utils/benchFormat'");
      expect(component, `${name} carries its own formatter`).not.toMatch(/function (formatValue|strategyOf|shortVersion)\(/);
    }
  });

  it('every benchmark group resolves to the case file its chart links', async () => {
    // Each chart links its group's cases on GitHub from a `source` the generators
    // resolve. One resolver serves both, so a renamed case file fails the run rather
    // than shipping a chart whose link 404s.
    const {sourceFileIn} = (await import(join(REPO_ROOT, 'scripts/website/bench-data/sources.mjs'))) as {
      sourceFileIn: (dir: string, group: string) => string;
    };
    const suites: [string, string[]][] = [
      ['container/benchmarks/shared/cases/validation', ['ATOMIC', 'CIRCULAR_REFS', 'TYPE_MAPPINGS', 'DATETIME', 'JSON_SCHEMA']],
      ['container/benchmarks/shared/cases/format-validation', ['STRING_FORMAT', 'BIGINT_FORMAT', 'DATETIME']],
      // authored as a whole directory: the group lives in the dir's index.ts
      ['container/benchmarks/shared/cases/realworld', ['REALWORLD']],
      ['container/benchmarks/shared/cases/strict', ['STRICT']],
      ['packages/run-types/test/suites/serialization', ['LARGE_OBJECTS', 'UTILITY_TYPES', 'REALWORLD']],
      ['packages/run-types/test/suites/format-serialization', ['NUMBER_FORMAT', 'REALWORLD']],
    ];
    for (const [dir, groups] of suites) {
      for (const group of groups) {
        const file = join(REPO_ROOT, dir, sourceFileIn(join(REPO_ROOT, dir), group));
        expect(existsSync(file), `${group} in ${dir}`).toBe(true);
        expect(readFileSync(file, 'utf8'), `${file} declares ${group}`).toMatch(new RegExp(`^export const ${group}\\b`, 'm'));
      }
    }
    expect(() => sourceFileIn(join(REPO_ROOT, 'container/benchmarks/shared/cases/validation'), 'NOT_A_GROUP')).toThrow();
    // Neither generator keeps a private copy of the mapping.
    for (const generator of ['gen-docs.mjs', 'gen-serialization.mjs']) {
      const source = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data', generator), 'utf8');
      expect(source, `${generator} imports the resolver`).toContain("from './sources.mjs'");
      expect(source, `${generator} carries its own groupToFile`).not.toMatch(/function groupToFile\(/);
    }
    // Both ride into the benchmark image beside their importer: a missing sibling there is a hard ERR_MODULE_NOT_FOUND.
    expect(readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'), 'utf8')).toContain(
      "'sources.mjs')}:${tsgo}/sources.mjs"
    );
    expect(readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'), 'utf8')).toContain(
      "'ops-timer.mjs')}:${tsgo}/ops-timer.mjs"
    );
  });

  it('every benchmark dataset has one column list, held by the driver, the generator and the gate', async () => {
    // The generator once took every results/*.json it found, so a result file left by
    // an older run became an extra, empty column (twice for a library measured in two
    // files). columns.mjs is the single list: bench.mjs runs it, gen-docs refuses
    // anything outside it, check-static demands it in full with no empty column.
    const {BENCH_COLUMNS, COMPETITORS, columnProblems} = (await import(
      join(REPO_ROOT, 'scripts/website/bench-data/columns.mjs')
    )) as {
      BENCH_COLUMNS: Record<string, string[]>;
      COMPETITORS: string[];
      columnProblems: (bench: string, columns: string[], options?: {requireAll?: boolean}) => string[];
    };
    // every ::bench-table dataset the content names has a list
    const referenced = new Set<string>();
    const walk = (dir: string) => {
      for (const entry of readdirSync(dir, {withFileTypes: true})) {
        const full = join(dir, entry.name);
        if (entry.isDirectory()) walk(full);
        else if (entry.name.endsWith('.md'))
          // both components read a dataset by slug: the tables and the bar charts
          for (const match of readFileSync(full, 'utf8').matchAll(/(?:::bench-table|:runtypes-bench-bars)\{([^}]*)\}/g)) {
            const bench = /bench=['"]([^'"]+)['"]/.exec(match[1])?.[1];
            if (bench) referenced.add(bench);
          }
      }
    };
    walk(MION_CONTENT);
    expect(
      [...referenced].filter((bench) => !BENCH_COLUMNS[bench]),
      'datasets with no column list'
    ).toEqual([]);
    // the rules themselves
    expect(columnProblems('validation', COMPETITORS, {requireAll: true})).toEqual([]);
    expect(columnProblems('validation', ['mion', 'zod', 'zod', 'ts-runtypes'])).toEqual([
      "column 'zod' listed twice",
      "unknown column 'ts-runtypes' (allowed: mion, zod, typebox, ajv, typia)",
    ]);
    expect(columnProblems('validation', ['mion'], {requireAll: true}).length).toBe(COMPETITORS.length - 1);
    expect(columnProblems('nope', [])).toHaveLength(1);
    // the three readers
    expect(readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'), 'utf8')).toContain(
      "import {COMPETITORS} from './columns.mjs'"
    );
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-docs.mjs'), 'utf8');
    for (const bench of ['validation', 'alignment', 'typecost', 'compiletime'])
      expect(generator, `gen-docs asserts ${bench}`).toContain(`assertColumns('${bench}'`);
    const gate = readFileSync(join(REPO_ROOT, 'scripts/website/check-static.mjs'), 'utf8');
    expect(gate).toContain('columnProblems(bench, competitors, {requireAll: true})');
    expect(gate).toContain('emptyColumns');
    // the serialization round-trips are authored in-container (gen-serialization.mjs),
    // so the list is pinned by reading that file rather than importing it
    const serialization = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-serialization.mjs'), 'utf8');
    const block = serialization.slice(
      serialization.indexOf('const ROUNDTRIPS'),
      serialization.indexOf('];', serialization.indexOf('const ROUNDTRIPS'))
    );
    expect([...block.matchAll(/key: '([^']+)'/g)].map((match) => match[1])).toEqual(BENCH_COLUMNS.serialization);
  });

  it('the bars shell ServerBenchBars renders is the one check-static greps for', () => {
    // The bars replaced a chart library and the results tables (2026-09): one HTML
    // component, no dependency, and the gate greps its root class in the prerendered HTML.
    const component = readFileSync(
      join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/ServerBenchBars.vue'),
      'utf8'
    );
    const gate = readFileSync(join(REPO_ROOT, 'scripts/website/check-static.mjs'), 'utf8');
    expect(component).toContain('<div class="server-bench-bars">');
    expect(gate).toContain('class="server-bench-bars"');
    // Its runtypes twin (2026-09), which replaced the per-case tables on those pages.
    const runtypesBars = readFileSync(
      join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/RuntypesBenchBars.vue'),
      'utf8'
    );
    expect(runtypesBars).toContain('<div class="runtypes-bench-bars">');
    expect(gate).toContain('class="runtypes-bench-bars"');
    expect(gate, 'the gate proves each chart names a case file that exists').toContain('requireSource');
    for (const gone of ['BenchChart.vue', 'ServerBenchTable.vue', 'PerfBars.vue'])
      expect(
        existsSync(join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content', gone)),
        `${gone} came back`
      ).toBe(false);
    const deps = JSON.parse(readFileSync(join(REPO_ROOT, 'container/website/_deps/package.json'), 'utf8')) as {
      dependencies: Record<string, string>;
    };
    expect(deps.dependencies['billboard.js'], 'the chart library came back').toBeUndefined();
  });

  // Both of these guard the payload sweep, where the 4 MB lanes run a p99 near the ten
  // seconds a load generator typically allows, and every one of the three failed on
  // TIMEOUTS with zero non-2xx: the generator gave up on requests the servers answered.
  it('the load generator is told how long to wait before calling a request a timeout', () => {
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    expect(harness, 'run.mjs never passes --timeout to wrk, so a slow 4 MB lane fails on the clock').toMatch(
      /'--timeout',\s*`\$\{TIMEOUT\}s`/
    );
    const fallback = /MION_BENCH_TIMEOUT \|\| (\d+)/.exec(harness);
    expect(fallback, 'MION_BENCH_TIMEOUT has no numeric default in run.mjs').not.toBeNull();
    // Well above the ten seconds the 4 MB lanes were dying on.
    expect(Number(fallback![1])).toBeGreaterThan(10);
  });

  it('the published method line describes the run that actually happened', () => {
    // Upstream added wrk beside autocannon and left its report generator naming
    // autocannon, so its tables printed `autocannon -c 100 -d 4.1 -p 1` under numbers wrk
    // had produced. Here the line is assembled from the record, and the record says wrk.
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-servers-docs.mjs'), 'utf8');
    expect(generator, 'the method line still names autocannon').not.toMatch(/method:\s*`autocannon/);
    expect(generator, 'the method line does not name wrk').toMatch(/method: \[\s*'wrk'/);
    // Threads are part of how wrk was driven, so a line without them underdescribes the run.
    expect(generator).toContain('threads');
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    expect(harness, 'the record carries no threads count for the method line to read').toMatch(/threads[,:]/);
  });

  it('the repeatability tolerance reaches the pages from the record', () => {
    // "The rounds land within N%" is only worth printing if the number comes from the
    // same place `bench servers repeat` enforces, not from prose someone typed.
    const driver = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/mion-bench.mjs'), 'utf8');
    expect(driver).toMatch(/MION_BENCH_TOLERANCE \|\| (\d+)/);
    expect(driver, 'the merged record no longer carries the tolerance').toContain('mergeRounds(rounds, {tolerance:');
    expect(driver, 'repeat no longer checks the round spread against the tolerance').toContain(
      'record.spread > record.tolerance'
    );
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-servers-docs.mjs'), 'utf8');
    expect(generator).toContain('tolerance');
    expect(generator, 'the rows lose their per-round numbers').toContain('rounds: (result.rounds');
    const bars = readFileSync(
      join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/ServerBenchBars.vue'),
      'utf8'
    );
    expect(bars).toContain('meta.tolerance');
    expect(bars, 'the bars no longer show the round spread').toContain('row.spread');
  });

  it('the harness measures one round and leaves the median to the driver', () => {
    // The page number is the median of interleaved rounds. A harness that merged on its own,
    // or wrote the published file, would publish one round as if it were the whole lane.
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    expect(harness).toContain('roundFile(laneDir(');
    expect(harness, 'the harness reads the round lengths from env again, not from the driver').not.toMatch(
      /MION_BENCH_(DURATION|WARMUP)/
    );
    const driver = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/mion-bench.mjs'), 'utf8');
    expect(driver).toContain('schedule(lanes, apps)');
  });

  it('the sweep caps bytes in flight, so only the biggest payload drops connections', async () => {
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    const {SWEEP_SIZES} = (await import(join(BENCH_DIR, 'shared/payloads.mjs'))) as {SWEEP_SIZES: {key: string; bytes: number}[]};
    const connections = Number(/MION_BENCH_CONNECTIONS \|\| (\d+)/.exec(harness)![1]);
    const budget = Number(
      /MION_BENCH_INFLIGHT_BUDGET \|\| ([\d *]+)\)/
        .exec(harness)![1]
        .split('*')
        .reduce((a, b) => a * Number(b), 1)
    );
    const forSize = (bytes: number) => Math.max(1, Math.min(connections, Math.floor(budget / bytes)));

    // 100 connections x 4 MB was ~400 MB in flight: a few sockets died with `write
    // EPIPE` and p99 hit 9-12s, while req/s matched a quarter of the concurrency.
    const biggest = [...SWEEP_SIZES].sort((a, b) => b.bytes - a.bytes)[0];
    expect(forSize(biggest.bytes), `${biggest.key} should run below the full connection count`).toBeLessThan(connections);
    // Every smaller size is unaffected, so their published numbers do not move.
    for (const size of SWEEP_SIZES.filter((entry) => entry.key !== biggest.key))
      expect(forSize(size.bytes), `${size.key} should keep the full connection count`).toBe(connections);
  });

  it('the payload sweep runs every app, not just the mion adapters', async () => {
    // It started mion-only (how mion's own body handling scales across the 512 KiB
    // socket-read threshold), but every competitor already raises its body limit for
    // exactly these sizes, and the question a reader has is how the frameworks compare
    // as the body grows. A filtered list here would silently drop them again.
    const driver = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/mion-bench.mjs'), 'utf8');
    const apps = readFileSync(join(BENCH_DIR, 'shared/apps.mjs'), 'utf8');
    expect(apps, 'the mion-only app list came back').not.toContain('MION_APPS');
    expect(driver).not.toContain('MION_APPS');
    // Both sweeps (the standalone `sweep` command and the website subset) run every size.
    expect(driver).toContain('SWEEP_SIZES.map((size) => ({key:');
    expect(driver).toContain('runLanes(apps, sweepLanes(), roundRunner(cfg))');
    expect(driver).toContain('runLanes(APPS, [...suiteLanes(), ...sweepLanes()], roundRunner(cfg))');
    const page = readFileSync(join(MION_CONTENT, '03.benchmarks/02.rpc/04.payload-sizes.md'), 'utf8');
    expect(page, 'the page still claims only mion runs').not.toMatch(/Only the mion adapters/);
  });

  it('each sweep section carries its own run metadata', () => {
    // The dataset-level "wrk -c N" line comes from the FIRST section, so once
    // concurrency varies by size it would misdescribe every other one.
    const generator = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/gen-servers-docs.mjs'), 'utf8');
    const bars = readFileSync(
      join(REPO_ROOT, 'container/website/site-layers/shared/app/components/content/ServerBenchBars.vue'),
      'utf8'
    );
    expect(generator, 'gen-servers-docs no longer emits per-section meta').toMatch(/meta:\s*metaFrom\(results\)/);
    expect(bars, "ServerBenchBars ignores a section's own meta").toMatch(/section\.value\?\.meta/);
  });

  it('one --quick shortens BOTH benchmark families, not just the runtypes half', () => {
    // The two drivers own separate arg spaces and separate knobs, so the flag has to
    // be handed across explicitly. Without it `miondevx bench --website --quick` ran the
    // mion half at full 20s windows while claiming to be quick.
    const driver = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/bench.mjs'), 'utf8');
    const mion = readFileSync(join(REPO_ROOT, 'scripts/website/bench-data/mion-bench.mjs'), 'utf8');
    expect(driver, "website-bench hands the mion family a bare 'website' with no quick flag").toMatch(
      /mionBenchMain\(\['website',[^)]*MION_VALIDATION_BENCH_QUICK[^)]*\]\)/
    );
    // And the receiving end still understands the flag it is handed.
    expect(mion, 'mion-bench.mjs no longer parses --quick').toContain("'--quick'");
    expect(mion, 'mion-bench.mjs no longer reads MION_BENCH_QUICK').toContain('MION_BENCH_QUICK');
  });

  it('a lane that fails its own quality gate leaves no record for the site to publish', () => {
    const harness = readFileSync(join(BENCH_DIR, 'harness/run.mjs'), 'utf8');
    const gate = harness.indexOf('during the measured run');
    const write = harness.indexOf('writeFileSync(recordFile');
    expect(gate, 'the non-2xx/errors gate is gone from run.mjs').toBeGreaterThan(-1);
    expect(write, 'run.mjs no longer writes the record through recordFile').toBeGreaterThan(-1);
    // Writing BEFORE the gate is what let a timed-out lane's degraded numbers reach
    // gen-servers-docs, with only the driver's exit code holding them back.
    expect(write, 'the record is written before the gate runs, so a failed lane still publishes').toBeGreaterThan(gate);
    // And a record an earlier good run left behind must go, or it is published as fresh.
    expect(harness, 'a failing lane does not remove a stale record').toMatch(/rmSync\(recordFile/);
  });

  it('the mion benchmark pages carry no hand-written numbers', () => {
    // The whole point of the migration: a results table in markdown is a number that
    // cannot be regenerated, and the previous one claimed mion 0.6.2 for years.
    const RPC_BENCHMARKS = join(MION_CONTENT, '03.benchmarks/02.rpc');
    for (const file of readdirSync(RPC_BENCHMARKS)) {
      if (!file.endsWith('.md')) continue;
      const markdown = readFileSync(join(RPC_BENCHMARKS, file), 'utf8');
      expect(markdown, `${file}: has a markdown table of results - use :server-bench-bars instead`).not.toMatch(
        /\|\s*Req \(R\/s\)/
      );
      expect(markdown, `${file}: names a machine in prose - the run metadata comes from the dataset`).not.toMatch(/__Machine:__/);
    }
  });
});

// The docs site's pictures go through Nuxt Image's transformer (/_ipx/...), which
// needs sharp with a loadable binary. The website pinned an @nuxt/image 1.x whose
// ipx 2 wanted sharp 0.32 (binary fetched by an install script the allowlist blocks,
// no JS fallback) while Docus already brought @nuxt/image 2.x (ipx 3, sharp 0.34,
// binary shipped as @img/sharp-<platform> optional deps). Nuxt loaded the project's
// copy, so every transformed picture answered HTTP 500 in the container and the
// prerender shipped pages with broken pictures while the build stayed green.
describe('website pictures: Nuxt Image resolves to a sharp that loads under the allowlist', () => {
  const depsDir = join(REPO_ROOT, 'container/website/_deps');
  const manifest = JSON.parse(readFileSync(join(depsDir, 'package.json'), 'utf8')) as {dependencies: Record<string, string>};
  const lockfile = readFileSync(join(depsDir, 'pnpm-lock.yaml'), 'utf8');
  const policy = readFileSync(join(depsDir, 'pnpm-workspace.yaml'), 'utf8');

  it('the site pins the same @nuxt/image Docus resolves, so only one copy loads', () => {
    const pinned = manifest.dependencies['@nuxt/image'];
    expect(pinned, '_deps/package.json has no @nuxt/image pin').toMatch(/^\d+\.\d+\.\d+$/);
    // The snapshot block of the pinned docus version lists the @nuxt/image it depends on.
    const docusVersion = manifest.dependencies.docus;
    const snapshot = new RegExp(`^  docus@${docusVersion.replace(/\\./g, '\\\\.')}\\([^\\n]*\\):\\n([\\s\\S]*?)\\n\\n`, 'm').exec(
      lockfile
    );
    expect(snapshot, `no snapshot for docus@${docusVersion} in _deps/pnpm-lock.yaml`).not.toBeNull();
    const docusImage = /'@nuxt\/image': (\d+\.\d+\.\d+)/.exec(snapshot![1])?.[1];
    expect(docusImage, `docus@${docusVersion} lists no @nuxt/image dependency`).toBeDefined();
    expect(pinned, 'the website pins a different @nuxt/image than Docus: two copies install and Nuxt loads the project one').toBe(
      docusImage
    );
    // And the lockfile carries exactly that one @nuxt/image.
    const locked = [...lockfile.matchAll(/^  '@nuxt\/image@(\d+\.\d+\.\d+)':/gm)].map((match) => match[1]);
    expect(locked).toEqual([pinned]);
  });

  it('every sharp in the lockfile ships its binary as optional deps, which is what `sharp: false` in allowBuilds assumes', () => {
    expect(policy).toMatch(/^\s+sharp: false\b/m);
    const versions = [...lockfile.matchAll(/^  sharp@(\d+)\.(\d+)\.\d+:/gm)].map((match) => ({
      major: Number(match[1]),
      minor: Number(match[2]),
      raw: match[0],
    }));
    expect(versions.length, 'no sharp in the website lockfile (Nuxt Image needs one)').toBeGreaterThan(0);
    for (const version of versions) {
      // sharp 0.33 moved the binary into @img/sharp-<platform> optional deps; before that
      // an install script fetched it, and blocking the script leaves nothing to load.
      expect(version.major > 0 || version.minor >= 33, `${version.raw.trim()} has no binary without its install script`).toBe(
        true
      );
    }
    expect(lockfile).toMatch(/^  '@img\/sharp-linux-x64@/m);
  });

  // The subsite homes are served at /<id> by a frontmatter `path:`; a gate that derived their route from the file
  // name asked for a page the build no longer has and refused the deploy (2026-10).
  it('check-static looks every page up at the route the site serves it at', async () => {
    // @ts-expect-error — a plain .mjs script, no types
    const {pageRoute} = (await import('../../../scripts/website/check-static.mjs')) as {
      pageRoute: (source: string, markdown: string) => string;
    };
    const content = join(REPO_ROOT, 'container/website/content');
    for (const [id, file] of [
      ['rpc', '01.rpc/01.introduction/01.about-mion-rpc.md'],
      ['runtypes', '02.runtypes/01.introduction/01.about-mion-runtypes.md'],
      ['benchmarks', '03.benchmarks/01.introduction/01.mion-benchmarks.md'],
    ]) {
      expect(pageRoute(file, readFileSync(join(content, file), 'utf8')), file).toBe(`/${id}`);
    }
    const guide = '02.runtypes/02.guide/03.validation.md';
    expect(pageRoute(guide, readFileSync(join(content, guide), 'utf8'))).toBe('/runtypes/guide/validation');
    // a `path:` inside an MDC block in the body is not the page's route
    expect(pageRoute('01.rpc/x.md', '---\ntitle: X\n---\n\n::code-card\n---\npath: a/b.ts\n---\n::\n')).toBe('/rpc/x');
  });

  it('check-static extracts every same-origin picture a page references, and nothing else', async () => {
    // @ts-expect-error — a plain .mjs script, no types
    const {imageSources} = (await import('../../../scripts/website/check-static.mjs')) as {
      imageSources: (html: string) => string[];
    };
    const html = [
      '<img src="/_ipx/_/tools.png" alt="Seamless Integration" class="mx-auto">',
      '<IMG srcset="/_ipx/w_320/platforms.png 320w, /_ipx/w_640/platforms.png 640w" src="/_ipx/_/platforms.png">',
      '<img src="https://cdn.example.com/external.png">',
      '<img src="//cdn.example.com/protocol-relative.png">',
      '<img src="data:image/png;base64,AAAA">',
      '<img alt="no source">',
      '<img src="/a.png?x=1&amp;y=2"/>',
      '<img src="/_ipx/_/tools.png">',
    ].join('\n');
    expect(imageSources(html)).toEqual([
      '/_ipx/_/tools.png',
      '/_ipx/_/platforms.png',
      '/_ipx/w_320/platforms.png',
      '/_ipx/w_640/platforms.png',
      '/a.png?x=1&y=2',
    ]);
    expect(imageSources('<p>no pictures</p>')).toEqual([]);
  });

  it('the playground fetches exactly the assets build-playground stages', async () => {
    // The bug this pins: the staging loop shipped mion.wasm.gz while both browser
    // consumers asked for ts-runtypes.wasm.gz (the ts-runtypes to mion rename), so the
    // page rendered and then 404'd on its engine with nothing failing the build.
    // @ts-expect-error — a plain .mjs script, no types
    const {PLAYGROUND_ASSETS, PLAYGROUND_DIR} = (await import('../../../scripts/website/playground-assets.mjs')) as {
      PLAYGROUND_ASSETS: {file: string; required: boolean; what: string}[];
      PLAYGROUND_DIR: string;
    };
    const staged = PLAYGROUND_ASSETS.map((asset) => asset.file);
    // The builder stages FROM the manifest rather than its own literals.
    const builder = readFileSync(join(REPO_ROOT, 'container/website/site-layers/mion-io/scripts/build-playground.mjs'), 'utf8');
    expect(builder).toContain('PLAYGROUND_ASSETS');
    // Both browser consumers are bundled inside the Nuxt root and cannot import the
    // manifest, so their URL literals are matched against it here instead.
    const consumers = [
      'container/website/site-layers/mion-io/app/playground/wasmLoader.ts',
      'container/website/site-layers/mion-io/app/components/playground/PlaygroundStage.client.vue',
    ];
    const sources = consumers.map((rel) => readFileSync(join(REPO_ROOT, rel), 'utf8'));
    for (const [index, source] of sources.entries()) {
      const asked = [...source.matchAll(new RegExp(`${PLAYGROUND_DIR}/([\\w.-]+)`, 'g'))].map((match) => match[1]);
      expect(asked.length, `${consumers[index]} fetches no playground asset`).toBeGreaterThan(0);
      for (const file of asked) expect(staged, `${consumers[index]} fetches ${file}, which nothing stages`).toContain(file);
    }
    // And nothing is staged that no consumer ever asks for.
    const all = sources.join('\n');
    for (const file of staged) expect(all, `${file} is staged but nothing fetches it`).toContain(`${PLAYGROUND_DIR}/${file}`);
    // The post-build gate proves the required ones actually shipped.
    const gate = readFileSync(join(REPO_ROOT, 'scripts/website/check-static.mjs'), 'utf8');
    expect(gate).toContain('PLAYGROUND_ASSETS');
    expect(gate).toContain('/runtypes/playground');
  });

  it('check-static runs the picture check on every page, the landing pages included', () => {
    const gate = readFileSync(join(REPO_ROOT, 'scripts/website/check-static.mjs'), 'utf8');
    // ONE gate walks every content page (every index.md among them, routed to its
    // dir), so the picture check runs once per page inside that walk.
    expect(gate).toMatch(/failures \+= await checkImages\(base, page, res\.body\)/);
    expect(gate).toMatch(/if \(segments\[segments\.length - 1\] === 'index'\) segments\.pop\(\)/);
    expect(gate).not.toMatch(/checkHome|CHECKS = \{/);
  });
});

// ############# the mion API runs in vite's own process #############
// The preset mounts the API in the SAME vite process, so nothing in the tree needs `vite-node`.
// It is a heavy dependency to re-acquire by accident (a second module runner in every consumer
// install), so pin that neither manifest declares it.

describe('every published package declares the Node >= 24 floor', () => {
  // The packages ship ESM only; a CommonJS consumer loads them through require(esm), safe from Node 24.
  it('engines.node starts at 24 (platform-bun runs on Bun only)', () => {
    const offenders = readdirSync(join(REPO_ROOT, 'packages'))
      .map((dir) => join(REPO_ROOT, 'packages', dir, 'package.json'))
      .filter((file) => existsSync(file))
      .map((file) => JSON.parse(readFileSync(file, 'utf8')))
      .filter((manifest) => !manifest.private && manifest.name !== '@mionjs/platform-bun')
      .filter((manifest) => !/^>=24\b/.test(manifest.engines?.node ?? ''))
      .map((manifest) => manifest.name);
    expect(offenders).toEqual([]);
  });
});

describe('no manifest declares vite-node', () => {
  it('neither the root nor the devtools package pulls it in', () => {
    for (const manifest of ['package.json', 'packages/devtools/package.json']) {
      const pkg = JSON.parse(readFileSync(join(REPO_ROOT, manifest), 'utf8')) as Record<string, Record<string, string>>;
      for (const field of ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies']) {
        expect(Object.keys(pkg[field] ?? {}), `${manifest} ${field}`).not.toContain('vite-node');
      }
    }
  });
});

// Loading TypeScript's JS API would tie the Vite plugin to one TypeScript major.
describe('devtools never loads TypeScript', () => {
  it('no src file imports typescript', () => {
    const devtools = join(REPO_ROOT, 'packages/devtools');
    const importers = globSync('src/**/*.ts', {cwd: devtools}).filter((file) =>
      importedModules(join(devtools, file)).some((specifier) => specifier === 'typescript' || specifier.startsWith('typescript/'))
    );
    expect(importers).toEqual([]);
  });

  it('and declares no typescript peer, so any TypeScript version installs beside it', () => {
    const pkg = JSON.parse(readFileSync(join(REPO_ROOT, 'packages/devtools/package.json'), 'utf8'));
    expect(Object.keys(pkg.peerDependencies ?? {})).not.toContain('typescript');
  });
});

// platform-bun's loader is not published, so the compiler would only add 25 MB to production installs.
describe('platform-bun installs without the compiler', () => {
  it('depends on core and router only', () => {
    const pkg = JSON.parse(readFileSync(join(REPO_ROOT, 'packages/platform-bun/package.json'), 'utf8'));
    expect(Object.keys(pkg.dependencies ?? {}).sort()).toEqual(['@mionjs/core', '@mionjs/router']);
  });
});

// The user's function runs on the functions framework, so the adapter only borrows its express types.
describe('platform-gcloud leaves the functions framework to the user', () => {
  const gcloud = join(REPO_ROOT, 'packages/platform-gcloud');

  it('declares it as a peer, never a dependency', () => {
    const pkg = JSON.parse(readFileSync(join(gcloud, 'package.json'), 'utf8'));
    expect(Object.keys(pkg.dependencies ?? {})).not.toContain('@google-cloud/functions-framework');
    expect(pkg.peerDependencies?.['@google-cloud/functions-framework']).toBeDefined();
  });

  it('no published source loads express or the framework at runtime', () => {
    const files = globSync(['index.ts', 'src/**/*.ts'], {cwd: gcloud});
    expect(files.length).toBeGreaterThan(1);
    const offenders = files.filter((file) =>
      importedModules(join(gcloud, file), true).some(
        (specifier) => specifier === 'express' || specifier.startsWith('@google-cloud/functions-framework')
      )
    );
    expect(offenders).toEqual([]);
  });

  it('the runtime filter keeps value imports and drops type-only ones', () => {
    const dir = mkdtempSync(join(tmpdir(), 'gcloud-contract-'));
    const file = join(dir, 'probe.ts');
    writeFileSync(
      file,
      [
        "import {Request} from 'value-import';",
        "import {} from 'empty-import';",
        "import type {Response} from 'type-import';",
        "import {type Next} from 'inline-type-import';",
        "export {type Handler} from 'inline-type-export';",
      ].join('\n')
    );
    try {
      expect(importedModules(file, true)).toEqual(['value-import', 'empty-import']);
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  });
});

// A peer floor promises what CI proves: the oldest vite any lane installs is the e2e matrix's rolldown-vite.
describe('devtools vite peer floor matches the oldest tested vite', () => {
  it('floor major equals the lowest vite major a lane pins', () => {
    const major = (spec: string): number => Number(/(\d+)\./.exec(spec)?.[1]);
    const lanes = globSync('container/**/package.json', {cwd: REPO_ROOT, exclude: (name) => name === 'node_modules'})
      .map((file) => JSON.parse(readFileSync(join(REPO_ROOT, file), 'utf8')))
      .map((pkg) => pkg.dependencies?.vite ?? pkg.devDependencies?.vite)
      .filter((spec): spec is string => typeof spec === 'string');
    const devtools = JSON.parse(readFileSync(join(REPO_ROOT, 'packages/devtools/package.json'), 'utf8'));
    expect(lanes.length).toBeGreaterThan(0);
    expect(major(devtools.peerDependencies.vite)).toBe(Math.min(...lanes.map(major)));
  });
});

// vite-plugin-dts falls back to the vite outDir when outDirs is missing, so every types entry would break.
describe('vite-built packages emit their .d.ts where exports point', () => {
  const configs = globSync('packages/*/vite.config.ts', {cwd: REPO_ROOT}).filter((config) =>
    readFileSync(join(REPO_ROOT, config), 'utf8').includes('dts(')
  );

  it('finds the dts-built packages', () => {
    expect(configs.length).toBeGreaterThan(10);
  });

  it.each(configs)('%s', (config) => {
    const outDirs = /\boutDirs:\s*'([^']+)'/.exec(readFileSync(join(REPO_ROOT, config), 'utf8'))?.[1];
    const pkg = JSON.parse(readFileSync(join(REPO_ROOT, dirname(config), 'package.json'), 'utf8'));
    expect(pkg.exports['.'].types).toMatch(new RegExp(`^\\./${outDirs}/`));
  });
});

// src/ is not published, so a map that only points at it warns in every consumer's dev server.
describe('tsc-built packages embed their sources in the published maps', () => {
  it.each(['packages/run-types/tsconfig.build.json', 'packages/devtools/tsconfig.build.json'])('%s', (config) => {
    const parsed = ts.parseConfigFileTextToJson(config, readFileSync(join(REPO_ROOT, config), 'utf8'));
    expect(parsed.config?.compilerOptions?.inlineSources).toBe(true);
  });
});

describe('no tracked file is a compiled executable', () => {
  const header = (...bytes: number[]): Buffer => Buffer.from(bytes);

  it('flags an ELF or Mach-O header whatever the mode, and a PE header on an executable file', () => {
    expect(isCompiledExecutable(header(0x7f, 0x45, 0x4c, 0x46), '100644')).toBe(true);
    expect(isCompiledExecutable(header(0xcf, 0xfa, 0xed, 0xfe), '100644')).toBe(true);
    expect(isCompiledExecutable(header(0xca, 0xfe, 0xba, 0xbe), '100755')).toBe(true);
    expect(isCompiledExecutable(header(0x4d, 0x5a, 0x90, 0x00), '100755')).toBe(true);
  });

  it('passes a script, a plain file that happens to start with MZ, and a wasm module', () => {
    expect(isCompiledExecutable(Buffer.from('#!/u'), '100755')).toBe(false);
    expect(isCompiledExecutable(Buffer.from('MZ h'), '100644')).toBe(false);
    expect(isCompiledExecutable(header(0x00, 0x61, 0x73, 0x6d), '100644')).toBe(false);
  });
});

describe('miniflare workers boot from any directory', () => {
  // Unit test for the rule check-tree.mjs runs over the whole tree.
  // An unpaired scriptPath is green from the repo root and dies under `pnpm --filter <pkg> test`.
  const call = (body: string): string => `const mf = new Miniflare({${body}});`;

  it('flags a scriptPath with no modulesRoot beside it', () => {
    const text = call("modules: true, scriptPath: BUNDLE, d1Databases: {DB: 'notes'},");
    expect(miniflareCwdOffenders([{file: 'packages/p/src/a.spec.ts', text}])).toEqual(['packages/p/src/a.spec.ts']);
  });

  it('passes the pair, and a worker passed as source text', () => {
    const paired = call('modules: true, scriptPath: BUNDLE, modulesRoot: BUNDLE_DIR,');
    const inline = call("modules: true, script: 'export default {fetch() {return new Response(null);}};',");
    expect(
      miniflareCwdOffenders([
        {file: 'a.ts', text: paired},
        {file: 'b.ts', text: inline},
      ])
    ).toEqual([]);
  });

  it('reads each call site on its own, and ends the argument list past parens inside strings', () => {
    // A bench worker is a template literal full of parens: stopping at the first `)` would read the next call site.
    const templated = 'const a = new Miniflare({script: `addEventListener((e) => f(e));`});\n' + call('scriptPath: BUNDLE,');
    expect(miniflareCwdOffenders([{file: 'c.ts', text: templated}])).toEqual(['c.ts']);
  });

  it('does not count a commented-out modulesRoot', () => {
    const text = call('scriptPath: BUNDLE, // modulesRoot: BUNDLE_DIR,');
    expect(miniflareCwdOffenders([{file: 'd.ts', text}])).toEqual(['d.ts']);
  });

  it('the cloudflare storage spec, the one that regressed, pairs them', () => {
    const file = 'packages/platform-cloudflare/test/cloudflareStorage.workers.spec.ts';
    const text = readFileSync(join(REPO_ROOT, file), 'utf8');
    expect(text).toContain('new Miniflare(');
    expect(miniflareCwdOffenders([{file, text}])).toEqual([]);
  });
});

describe('Go build outputs under ts-go-runtypes are ignored', () => {
  // --no-index answers for a hypothetical path, so no binary has to exist to check the rule.
  const ignored = (path: string): boolean =>
    spawnSync('git', ['check-ignore', '-q', '--no-index', path], {cwd: REPO_ROOT}).status === 0;

  it('ignores a binary at the module root or inside its cmd/ dir', () => {
    for (const path of [
      'ts-go-runtypes/gen-run-type-kind',
      'ts-go-runtypes/mion',
      'ts-go-runtypes/cmd/mion/mion',
      'ts-go-runtypes/cmd/mion/mion.exe',
    ]) {
      expect(ignored(path), path).toBe(true);
    }
  });

  it('keeps every source, config and fixture path', () => {
    for (const path of [
      'ts-go-runtypes/go.mod',
      'ts-go-runtypes/AGENTS.md',
      'ts-go-runtypes/cmd/mion/main.go',
      'ts-go-runtypes/cmd/mion/testdata/fixture',
      'ts-go-runtypes/pkg/reflection/x.go',
    ]) {
      expect(ignored(path), path).toBe(false);
    }
  });
});

describe('bun test files never build the router at evaluation time', () => {
  const BUN_PACKAGE = join(REPO_ROOT, 'packages/platform-bun');

  // Bun evaluates all describe bodies before any hook in one process, so a router built there hits a sibling's once-guard.
  // The throw skips that whole file and the summary still reads `0 fail`.
  // Indentation is the nesting test: 0 is module level, 2 a describe body, deeper runs after the reset.
  // Calling `createMionRouter` or the factory `withTypes<T>()` returns builds; `withTypes<T>()` alone does not.
  // Inline or via a const, matched on the whole source: a `<{...}>` type argument may span lines.
  const evaluationTimeCalls = (source: string): string[] => {
    const factory = 'createMionRouter';
    const typed = `${factory}\\s*\\.\\s*withTypes\\s*(?:<[^]*?>)?\\s*\\(\\s*\\)`;
    const held = [...source.matchAll(new RegExp(`(\\w+)\\s*=\\s*${typed}\\s*;`, 'g'))].map((match) => match[1]);
    const builds = new RegExp(`\\b(?:${[factory, ...held].join('|')})\\s*\\(|\\b${typed}\\s*\\(`, 'g');
    const lines = source.split('\n');
    return [...source.matchAll(builds)]
      .map((match) => source.slice(0, match.index).split('\n').length)
      .filter((number) => /^ {0,2}\S/.test(lines[number - 1]) && !/^\s*(\/\/|\*)/.test(lines[number - 1]))
      .map((number) => `${number}: ${lines[number - 1].trim()}`);
  };

  const bunTestFiles = globSync('**/*.{test,spec}.ts', {cwd: BUN_PACKAGE, exclude: (name) => name === 'node_modules'});

  it('finds the bun test files to check', () => {
    expect(bunTestFiles.length).toBeGreaterThan(0);
  });

  it.each(bunTestFiles)('%s builds its router inside a hook or a test', (file) => {
    expect(evaluationTimeCalls(readFileSync(join(BUN_PACKAGE, file), 'utf8'))).toEqual([]);
  });

  it('spots a router built in a describe body', () => {
    const offending = "describe('x', () => {\n  const mion = createMionRouter();\n});";
    expect(evaluationTimeCalls(offending)).toEqual(['2: const mion = createMionRouter();']);
  });

  it('spots a router built in every form', () => {
    const inline = "describe('x', () => {\n  const mion = createMionRouter({sharedDataFactory: f});\n});";
    expect(evaluationTimeCalls(inline)).toEqual(['2: const mion = createMionRouter({sharedDataFactory: f});']);
    const multiLine =
      "describe('x', () => {\n  const mion = createMionRouter.withTypes<{\n    handler: Map<string, number>;\n  }>()({});\n});";
    expect(evaluationTimeCalls(multiLine)).toEqual(['2: const mion = createMionRouter.withTypes<{']);
    const held = "const createApp = createMionRouter.withTypes<T>();\ndescribe('x', () => {\n  const mion = createApp({});\n});";
    expect(evaluationTimeCalls(held)).toEqual(['3: const mion = createApp({});']);
  });

  it('lets a module-level createMionRouter.withTypes<T>() alone through: it builds no router', () => {
    expect(evaluationTimeCalls('const createApp = createMionRouter.withTypes<{handler: H}>();\n')).toEqual([]);
  });
});

describe('every package keeps its tests under test/', () => {
  const TEST_FILE = /\.(spec|test|stub)\.tsx?$/;

  it('no test file sits beside the package code', () => {
    const tracked = spawnSync('git', ['ls-files', 'packages'], {cwd: REPO_ROOT, encoding: 'utf8'}).stdout.split('\n');
    const offenders = tracked.filter((file) => TEST_FILE.test(file) && !/^packages\/[^/]+\/test\//.test(file));
    expect(offenders).toEqual([]);
  });
});

// CI's bun 1.3 reaches source via root tsconfig `paths` without the flag, so the bun suite cannot catch a dropped flag.
describe('the bun lane loads framework source, never a built dist', () => {
  it('test:bun passes the source condition', () => {
    expect(bunTestArgs([], 'r.xml')[0]).toBe('--conditions=source');
  });

  it("platform-bun's own test scripts pass it too", () => {
    const {scripts} = JSON.parse(readFileSync(join(REPO_ROOT, 'packages/platform-bun/package.json'), 'utf8'));
    expect(scripts.test).toBe('bun --conditions=source test');
    expect(scripts['dev:test']).toBe('bun --conditions=source test --watch');
  });
});

describe('the bun lane fails when a test file contributes no tests', () => {
  const healthy = `<testsuites tests="3">
      <testsuite name="src/a.test.ts" file="src/a.test.ts" tests="2">
        <testsuite name="a should" file="src/a.test.ts" tests="2" />
      </testsuite>
      <testsuite name="src/b.test.ts" file="src/b.test.ts" tests="1" />
    </testsuites>`;
  // What bun writes when a describe body threw: the file is absent from the report.
  const swallowedB = `<testsuites tests="2">
      <testsuite name="src/a.test.ts" file="src/a.test.ts" tests="2" />
    </testsuites>`;

  it('counts the outermost suite of each file, not the nested ones', () => {
    expect([...testsPerFile(healthy)]).toEqual([
      ['src/a.test.ts', 2],
      ['src/b.test.ts', 1],
    ]);
  });

  it('passes when every expected file reported tests', () => {
    expect(swallowedFiles(['src/a.test.ts', 'src/b.test.ts'], testsPerFile(healthy))).toEqual([]);
  });

  it('names the file bun never reported', () => {
    expect(swallowedFiles(['src/a.test.ts', 'src/b.test.ts'], testsPerFile(swallowedB))).toEqual(['src/b.test.ts']);
  });

  it('names a file that reported zero tests', () => {
    const empty = '<testsuites tests="0"><testsuite name="src/b.test.ts" file="src/b.test.ts" tests="0" /></testsuites>';
    expect(swallowedFiles(['src/b.test.ts'], testsPerFile(empty))).toEqual(['src/b.test.ts']);
  });
});

describe('every package under packages/ runs a type check over everything it ships', () => {
  // `pnpm -r` silently skips a package with no such script, which is how platform-uws shipped a call with no import.
  // Only the gate's rules are unit-tested here; a whole-tree sweep does not belong in a gated vitest lane.
  it('no package is skipped, and no exemption is stale', () => {
    expect(coverage.coverageDrift(coverage.readPackages(REPO_ROOT), coverage.EXEMPT)).toEqual({unchecked: [], staleExempt: []});
  });

  it('spots a package with no script, and an exemption for a package that has one', () => {
    const packages = [
      {dir: 'covered', scripts: {'typecheck:test': 'tsc'}},
      {dir: 'bare', scripts: {}},
    ];
    expect(coverage.coverageDrift(packages, {})).toEqual({unchecked: ['bare'], staleExempt: []});
    expect(coverage.coverageDrift(packages, {bare: 'no sources'})).toEqual({unchecked: [], staleExempt: []});
    expect(coverage.coverageDrift(packages, {covered: 'stale'})).toEqual({unchecked: ['bare'], staleExempt: ['covered']});
    expect(coverage.coverageDrift(packages, {gone: 'no such package'})).toEqual({unchecked: ['bare'], staleExempt: ['gone']});
  });

  // A package may need several programs (examples splits src/ three ways), and the root scripts name some of them.
  it('collects the projects from the package scripts and the root ones alike', () => {
    const own = {'typecheck:test': 'tsc -p tsconfig.json --noEmit', 'check-types': 'tsc --noEmit -p tsconfig.drizzle.json'};
    const root = {
      typecheck: 'pnpm run typecheck:test && tsc -p packages/private-examples/tsconfig.runtypes.json',
      other: 'tsc -p packages/rpc-router/tsconfig.json',
    };
    expect(coverage.projectsOf('private-examples', own, root)).toEqual([
      'tsconfig.json',
      'tsconfig.drizzle.json',
      'tsconfig.runtypes.json',
    ]);
    expect(coverage.projectsOf('rpc-router', {}, root)).toEqual(['tsconfig.json']);
    expect(coverage.projectsOf('rpc-router', {build: 'vite build'}, {})).toEqual([]);
  });

  it('every deliberate omission still names a file that exists', () => {
    expect(coverage.staleOmissions(REPO_ROOT, coverage.NOT_CHECKED)).toEqual([]);
    expect(coverage.staleOmissions(REPO_ROOT, {'core/src/no-such-file.ts': 'gone'})).toEqual(['core/src/no-such-file.ts']);
  });

  it('the two JavaScript packages are checked as JavaScript, not skipped for having no .ts', () => {
    for (const config of ['packages/bin-compiler/tsconfig.json', 'packages/bin-uws/tsconfig.json']) {
      expect(readFileSync(join(REPO_ROOT, config), 'utf8'), config).toMatch(/"checkJs":\s*true/);
    }
  });
});

describe('mion compile (tsgo) checks the same projects tsc does', () => {
  // tsgo rejects some code tsc accepts (a write through `readonly || mutable`); consumers' `mion compile` hit it first.
  it('the root typecheck runs the tsgo gate', () => {
    const scripts = JSON.parse(readFileSync(join(REPO_ROOT, 'package.json'), 'utf8')).scripts;
    expect(scripts.typecheck).toContain('pnpm run check:tsgo');
    expect(scripts['check:tsgo']).toBe('node scripts/miondevx.mjs core tsgo-check');
  });

  it('checks every project a script names', () => {
    const root = JSON.parse(readFileSync(join(REPO_ROOT, 'package.json'), 'utf8')).scripts;
    const named = coverage
      .readPackages(REPO_ROOT)
      .flatMap(({dir, scripts}: {dir: string; scripts: Record<string, string>}) =>
        coverage.projectsOf(dir, scripts, root).map((config: string) => `${dir}/${config}`)
      );
    const listed = tsgoCheck.projects(REPO_ROOT).map(({dir, config}: {dir: string; config: string}) => `${dir}/${config}`);
    expect(listed).toContain('rpc-router/tsconfig.json');
    expect(listed.sort()).toEqual(named.sort());
  });

  it('fails on a TypeScript error or a crash, not on RunType diagnostics alone', () => {
    const tsLine = 'a.ts(1,1): error TS2542: Index signature only permits reading.';
    expect(tsgoCheck.failureLines(0, tsLine)).toEqual([tsLine]);
    expect(tsgoCheck.failureLines(1, 'b.ts(10,23): error marker-comptime-arg-forbidden-construct: forbidden construct.')).toEqual(
      []
    );
    expect(tsgoCheck.failureLines(1, 'panic: nil map')).toEqual(['panic: nil map']);
    expect(tsgoCheck.failureLines(0, 'mion: checked 2 file(s)')).toEqual([]);
  });

  it('counts TypeScript errors only, not RunType diagnostics or warnings', () => {
    const output = [
      'a.ts(77,3): error TS2542: Index signature only permits reading.',
      'b.ts(10,23): error marker-comptime-arg-forbidden-construct: literal contains a forbidden construct.',
      'c.ts(5,56): warning validate-symbol-root: Type `Symbol` can never be validated.',
      'mion: checked 2 file(s), wrote nothing (--no-emit)',
    ].join('\n');
    expect(tsgoCheck.tsErrors(output)).toEqual(['a.ts(77,3): error TS2542: Index signature only permits reading.']);
  });
});

// Docs-website layer contracts. container/website is one shared Nuxt layer (site-layers/shared) plus mion.io's
// own layer on top, so a site in another repo can extend the shared one without becoming mion.io. No CI here
// builds such a second site, so these read the files to pin the rules that keep it possible: a layer
// never reaches into the consuming site (Nuxt resolves `~/`, `@/`, `~~/` against the site, not the
// layer) and carries no site identity (Nuxt merges it into every site), the shared layer goes LAST in
// `extends`, and the website scripts take the site from website.config.json and write under it.

import {afterAll, describe, it, expect, vi} from 'vitest';
import {spawnSync} from 'node:child_process';
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs';
import {stripTypeScriptTypes} from 'node:module';
import {crc32} from 'node:zlib';
import {fileURLToPath, pathToFileURL} from 'node:url';
import {tmpdir} from 'node:os';
import {dirname, join, posix, resolve} from 'node:path';
// @ts-expect-error — a plain .mjs repo script, no types.
import {loadSite, outputDir, publicRoot} from '../../../scripts/website/site-config.mjs';
// @ts-expect-error — a plain .mjs repo script, no types.
import {contextDirs, envArgs, homeTwoslashPaths, mountArgs} from '../../../scripts/website/site.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const WEBSITE = join(REPO_ROOT, 'container/website');
const LAYERS_DIR = join(WEBSITE, 'site-layers');
// The layers any site may extend.
const LAYERS = ['shared'];
// mion.io's own files: only mion.io extends it.
const SITE_LAYER = 'mion-io';
const SITE_LAYER_DIR = join(LAYERS_DIR, SITE_LAYER);

// Hand-written source files of a tree, as repo-relative posix paths.
function sources(dir: string): string[] {
  const out: string[] = [];
  const visit = (current: string): void => {
    for (const name of readdirSync(current)) {
      const full = join(current, name);
      if (statSync(full).isDirectory()) {
        // generated: the vendored dist, the staged playground bundle, the Go-emitted catalog
        if (!['.vendor', 'playground-app', 'go-generated', 'node_modules', '.nuxt'].includes(name)) visit(full);
      } else if (/\.(vue|ts|mts|mjs|js|css)$/.test(name)) out.push(posix.relative(REPO_ROOT, full.split('\\').join('/')));
    }
  };
  visit(dir);
  return out;
}

const read = (rel: string): string => readFileSync(join(REPO_ROOT, rel), 'utf8');
const layerConfig = (layer: string): string => read(`container/website/site-layers/${layer}/nuxt.config.ts`);

// The website's TypeScript needs Nuxt's tsconfig, generated only inside the container, so Vite cannot transform it here.
const SCRATCH = mkdtempSync(join(tmpdir(), 'mion-website-modules-'));
afterAll(() => rmSync(SCRATCH, {recursive: true, force: true}));
async function load<T>(rel: string): Promise<T> {
  const file = join(SCRATCH, `${rel.replace(/[^\w]/g, '_')}.mjs`);
  writeFileSync(file, stripTypeScriptTypes(read(rel)));
  return (await import(/* @vite-ignore */ pathToFileURL(file).href)) as T;
}

describe('website-layers', () => {
  it('holds exactly the shared layer and mion.io own one, each named and with an app/ folder', () => {
    expect(
      readdirSync(LAYERS_DIR)
        .filter((name) => statSync(join(LAYERS_DIR, name)).isDirectory())
        .sort()
    ).toEqual([...LAYERS, SITE_LAYER].sort());
    expect(layerConfig(SITE_LAYER)).toContain(`$meta: { name: '${SITE_LAYER}' }`);
    for (const layer of LAYERS) {
      // `#layers/<name>/` is the import path other layers and sites use
      expect(layerConfig(layer), layer).toContain(`$meta: { name: 'mion-${layer}' }`);
      // Nuxt UI scans each layer's app/ for class names: a layer without one ships unstyled
      expect(existsSync(join(LAYERS_DIR, layer, 'app')), `${layer}/app`).toBe(true);
    }
    // Nuxt extends every `<site>/layers/*` by itself, which would load both for any site
    expect(existsSync(join(WEBSITE, 'layers'))).toBe(false);
  });

  it('never reaches into the consuming site from a layer', () => {
    const files = LAYERS.flatMap((layer) => sources(join(LAYERS_DIR, layer)));
    expect(files.length).toBeGreaterThan(60);
    // mion.io's own layer follows the same rule: it is a layer too
    files.push(...sources(SITE_LAYER_DIR));
    const offenders: string[] = [];
    for (const rel of files) {
      read(rel)
        .split('\n')
        .forEach((line, i) => {
          if (/(['"`(]|url\()(~~?|@)\//.test(line)) offenders.push(`${rel}:${i + 1}: ${line.trim().slice(0, 100)}`);
        });
    }
    expect(offenders, 'use a relative path or #layers/mion-<layer>/…').toEqual([]);
  });

  it('imports across layers through the #layers alias of a layer that exists', () => {
    for (const rel of [...LAYERS.flatMap((layer) => sources(join(LAYERS_DIR, layer))), ...sources(SITE_LAYER_DIR)]) {
      for (const [, name, path] of read(rel).matchAll(/['"]#layers\/([\w-]+)\/([^'"]+)['"]/g)) {
        const layer = name === SITE_LAYER ? SITE_LAYER : name!.replace(/^mion-/, '');
        expect([...LAYERS, SITE_LAYER], `${rel}: unknown layer ${name}`).toContain(layer);
        const target = join(LAYERS_DIR, layer, path!);
        const found = ['', '.ts', '.js', '.vue'].some((ext) => existsSync(target + ext));
        expect(found, `${rel}: #layers/${name}/${path} is not a file`).toBe(true);
      }
    }
  });

  it('keeps site identity out of every layer', () => {
    for (const layer of LAYERS) {
      const config = layerConfig(layer).replace(/\/\/.*$/gm, '');
      expect(config, `${layer}: site name / address`).not.toMatch(/^\s*site:\s*\{/m);
      expect(config, `${layer}: prerender routes`).not.toContain('prerender');
      expect(config, `${layer}: an address`).not.toMatch(/https?:\/\//);
      expect(existsSync(join(LAYERS_DIR, layer, 'content')), `${layer}: content/`).toBe(false);
      expect(existsSync(join(LAYERS_DIR, layer, 'public/_redirects')), `${layer}: _redirects`).toBe(false);
      expect(existsSync(join(LAYERS_DIR, layer, 'public/bench-data')), `${layer}: bench-data`).toBe(false);
    }
    // A page in a layer is a route on every site that extends it. The one page is the docs catch-all.
    const pages = LAYERS.flatMap((layer) => {
      const dir = join(LAYERS_DIR, layer, 'app/pages');
      return existsSync(dir) ? sources(dir) : [];
    });
    expect(pages).toEqual(['container/website/site-layers/shared/app/pages/[[lang]]/[...slug].vue']);
    const sharedAppConfig = read('container/website/site-layers/shared/app/app.config.ts');
    for (const key of ['github:', 'seo:', 'socials:', 'mion.io']) expect(sharedAppConfig, key).not.toContain(key);
  });

  it('aliases @mionjs/run-types in mion.io own layer only', () => {
    // the alias swaps the package for the WHOLE build of any site that loads the layer
    expect(layerConfig(SITE_LAYER)).toMatch(/alias:\s*\[/);
    for (const rel of ['container/website/nuxt.config.ts', 'container/website/site-layers/shared/nuxt.config.ts'])
      expect(read(rel), rel).not.toContain('alias');
  });

  it('lists the shared layer last in the mion.io site, with Docus pulled in by it alone', () => {
    const site = read('container/website/nuxt.config.ts');
    const list = /extends:\s*\[([^\]]*)\]/.exec(site)?.[1] ?? '';
    const entries = [...list.matchAll(/'([^']+)'/g)].map((match) => match[1]);
    // `./` matters: a bare `site-layers/shared` is read as an npm package name
    expect(entries).toEqual(['./site-layers/mion-io', './site-layers/shared']);
    expect(layerConfig('shared')).toContain("extends: ['docus']");
    expect(layerConfig('shared'), 'the startup guard').toContain('if (orderProblem) throw new Error(orderProblem)');
    expect(layerConfig(SITE_LAYER)).not.toContain('extends:');
  });

  it('refuses a layer order where Docus is not the lowest layer', async () => {
    const {layerOrderProblem} = await load<{layerOrderProblem(dirs: string[]): string | undefined}>(
      'container/website/site-layers/shared/layer-order.ts'
    );
    const docus = '/app/node_modules/.pnpm/docus@5.9.0/node_modules/docus';
    expect(layerOrderProblem(['/app', '/app/site-layers/mion-io', '/app/site-layers/shared', docus])).toBeUndefined();
    expect(layerOrderProblem(['/app', '/app/site-layers/shared', `${docus}/`])).toBeUndefined();
    expect(layerOrderProblem(['/app', '/app/site-layers/shared', docus, '/app/site-layers/mion-io'])).toMatch(
      /must be the LAST entry/
    );
    expect(layerOrderProblem(['/app', '/app/site-layers/shared'])).toMatch(/found no Docus layer/);
  });

  it('drops the dev server @fs links to Nuxt CSS templates, keeping every other link', async () => {
    // importing the plugin only calls this global; its callback never runs here
    vi.stubGlobal('defineNitroPlugin', (plugin: unknown) => plugin);
    const {dropFsCssLinks} = await load<{dropFsCssLinks(html: string, hrefStart: string): string}>(
      'container/website/site-layers/shared/server/dev/drop-template-css-links.ts'
    ).finally(() => vi.unstubAllGlobals());
    const hrefStart = '/_assets/@fs/app/.nuxt/';
    const link = (href: string, rel = 'stylesheet') => `<link rel="${rel}" href="${href}" crossorigin>`;
    const kept = [
      link('/_assets/virtual:nuxt:.nuxt%2Fdocus.css'),
      link('/_assets/@fs/app/site-layers/shared/app/assets/css/shared.css'),
      link('/_assets/@fs/app/.nuxt-other/a.css'),
      link('/_assets/@fs/app/.nuxt/entry.js', 'modulepreload'),
    ];
    const dropped = [link('/_assets/@fs/app/.nuxt/docus.css'), link('/_assets/@fs/app/.nuxt/nuxt-fonts-global.css')];
    expect(dropFsCssLinks([...kept, ...dropped].join('\n'), hrefStart)).toBe([...kept, '', ''].join('\n'));
    // both lines inside the dev block (whose body holds no `}`); Nitro never scans server/dev/ on its own
    expect(layerConfig('shared')).toMatch(
      /if \(isDev\) \{[^}]*runtimeConfig\.buildDirFsHref = join\(app\.baseURL, app\.buildAssetsDir, '@fs', nuxt\.options\.buildDir, '\/'\)[^}]*addServerPlugin\(fileURLToPath\(new URL\('\.\/server\/dev\/drop-template-css-links\.ts'/
    );
  });

  it('keeps onServerPrefetch in the client bundle, so useId ids match the prerendered ones', async () => {
    const {keepServerPrefetch} = await load<{
      keepServerPrefetch(composables: Record<string, string[]>): Record<string, string[]>;
    }>('container/website/site-layers/shared/client-tree-shake.ts');
    // Nuxt 4.5's default client list
    const nuxtDefault = {
      vue: ['onRenderTracked', 'onRenderTriggered', 'onServerPrefetch'],
      '#app': ['definePayloadReducer', 'definePageMeta', 'onPrehydrate'],
    };
    expect(keepServerPrefetch(nuxtDefault)).toEqual({
      vue: ['onRenderTracked', 'onRenderTriggered'],
      '#app': ['definePayloadReducer', 'definePageMeta', 'onPrehydrate'],
    });
    expect(keepServerPrefetch({})).toEqual({vue: []});
    expect(layerConfig('shared')).toContain(
      'const composables = nuxt.options.optimization.treeShake.composables\n      composables.client = keepServerPrefetch(composables.client)'
    );
  });

  it('reads the content of the consuming site, never the layer', () => {
    const content = read('container/website/site-layers/shared/content.config.ts');
    expect(content).toContain("join(useNuxt().options.rootDir, 'content')");
    expect(existsSync(join(WEBSITE, 'content.config.ts')), 'the site adds no collection of its own').toBe(false);
  });

  it('leaves mion.io only its identity: its own layer, the content and the public files', () => {
    expect(existsSync(join(SITE_LAYER_DIR, 'app/app.config.ts'))).toBe(true);
    expect(sources(join(SITE_LAYER_DIR, 'app/pages'))).toEqual([
      'container/website/site-layers/mion-io/app/pages/runtypes/playground.vue',
    ]);
    // one app folder per layer and none beside them: every source file sits under site-layers/
    for (const shared of ['app', 'server', 'sites', 'scripts', 'public'])
      expect(existsSync(join(WEBSITE, shared)), shared).toBe(false);
    // no shared layer may pull mion.io's own layer in
    for (const layer of LAYERS) expect(layerConfig(layer), layer).not.toContain(SITE_LAYER);
  });
});

interface Subsite {
  id: string;
  path: string;
  external: boolean;
  homeTitle?: string;
  theme?: string;
}
interface SectionEntry {
  id: string;
  label: string;
  title: string;
  url: string;
  icon: string;
  description: string;
  homeTitle?: string;
  theme?: string;
}
interface SubsitesModule {
  menuColumns(
    subsites: Subsite[],
    columns?: {label: string; ids: string[]}[]
  ): {columns: {label?: string; entries: Subsite[]}[]; unknown: string[]};
  resolveSubsites(origin: string, entries: SectionEntry[]): Subsite[];
  subsiteForPath(path: string, subsites: Subsite[]): Subsite | undefined;
  pageWidthClass(path: string, subsites: Subsite[], wide: RegExp[], flush: RegExp[]): string;
  subsiteSidebar(
    navigation: object[] | null | undefined,
    subsite: Subsite | undefined
  ): {title: string; path: string; children?: object[]}[];
}

describe('website-section-links', async () => {
  const {menuColumns, resolveSubsites, subsiteForPath, subsiteSidebar, pageWidthClass} = await load<SubsitesModule>(
    'container/website/site-layers/shared/app/utils/subsites.ts'
  );
  vi.stubGlobal('defineAppConfig', (config: object) => config);
  const mionConfig = (
    await load<{default: {shared: {sections: SectionEntry[]; widePages: string[]; flushPages: string[]}}}>(
      'container/website/site-layers/mion-io/app/app.config.ts'
    )
  ).default.shared;
  vi.unstubAllGlobals();
  const entry = (id: string, url: string, extra: Partial<SectionEntry> = {}): SectionEntry => ({
    id,
    label: id,
    title: id,
    url,
    icon: 'i',
    description: 'd',
    ...extra,
  });
  // Another site lists its whole menu itself: one link to mion.io instead of mion.io's sections.
  const PRO_SECTIONS = [
    entry('pro', 'https://pro.mion.io'),
    entry('mion', 'https://mion.io', {theme: 'rpc'}),
    entry('cloud', '/cloud'),
  ];
  const mionList = (): Subsite[] => resolveSubsites('https://mion.io', mionConfig.sections);
  const byId = (list: Subsite[]): Record<string, Subsite> => Object.fromEntries(list.map((item) => [item.id, item]));

  it("shows mion.io's own entries only, as local links, and no link to the unpublished pro site", () => {
    expect(mionList().map((item) => item.id)).toEqual(['rpc', 'runtypes', 'benchmarks']);
    for (const item of mionList()) expect(item, item.id).toMatchObject({path: `/${item.id}`, external: false});
    expect(JSON.stringify(mionConfig)).not.toContain('pro.mion.io');
  });

  it('builds a site menu from its own list alone, the entries under its address local', () => {
    const pro = resolveSubsites('https://pro.mion.io/', PRO_SECTIONS);
    expect(pro.map((item) => item.id)).toEqual(['pro', 'mion', 'cloud']);
    expect(byId(pro).pro).toMatchObject({path: '/', external: false});
    expect(byId(pro).mion).toMatchObject({path: 'https://mion.io', external: true, theme: 'rpc'});
    expect(byId(pro).cloud).toMatchObject({path: '/cloud', external: false});
    // an external entry never becomes the current section, even one at mion.io's root
    expect(subsiteForPath('/', pro)).toMatchObject({id: 'pro'});
    expect(existsSync(join(REPO_ROOT, 'container/website/site-layers/shared/sites/rpc/theme.css'))).toBe(true);
  });

  it('splits the section menu into the columns a site asks for, in order, and names the ids that match none', () => {
    const all = resolveSubsites('https://pro.mion.io', PRO_SECTIONS);
    expect(menuColumns(all)).toEqual({columns: [{entries: all}], unknown: []});
    const ids = (columns: {entries: Subsite[]}[]) => columns.map((column) => column.entries.map((item) => item.id));
    const split = menuColumns(all, [
      {label: 'mion', ids: ['mion']},
      {label: 'mion pro', ids: ['pro', 'cloud']},
    ]);
    expect(split.columns.map((column) => column.label)).toEqual(['mion', 'mion pro']);
    expect(ids(split.columns)).toEqual([['mion'], ['pro', 'cloud']]);
    expect(split.unknown).toEqual([]);
    const typo = menuColumns(all, [{label: 'a', ids: ['cloud', 'pro', 'enrichmnt']}]);
    expect(ids(typo.columns)).toEqual([['cloud', 'pro']]);
    expect(typo.unknown).toEqual(['enrichmnt']);
  });

  it('never matches a sibling address that only starts the same', () => {
    // https://mion.io must not claim https://mion.io.example/… nor pro.mion.io
    const list = byId(
      resolveSubsites('https://mion.io', [entry('x', 'https://mion.io.example/docs'), entry('pro', 'https://pro.mion.io')])
    );
    expect(list.x).toMatchObject({external: true});
    expect(list.pro).toMatchObject({external: true});
  });

  it('keeps every entry external when the site has no address, and a local path local', () => {
    const list = byId(resolveSubsites('', [entry('rpc', 'https://mion.io/rpc'), entry('cloud', '/cloud')]));
    expect(list.rpc!.external).toBe(true);
    expect(list.cloud).toMatchObject({path: '/cloud', external: false});
  });

  it('reads an entry with a trailing slash as the same section', () => {
    for (const url of ['/cloud/', 'https://pro.mion.io/cloud/']) {
      const pro = resolveSubsites('https://pro.mion.io', [entry('pro', 'https://pro.mion.io'), entry('cloud', url)]);
      expect(subsiteForPath('/cloud/setup', pro), url).toMatchObject({id: 'cloud', path: '/cloud'});
    }
  });

  it('gives mion.io the same page widths as before the layers', () => {
    const width = (path: string): string =>
      pageWidthClass(
        path,
        mionList(),
        mionConfig.widePages.map((source) => new RegExp(source)),
        mionConfig.flushPages.map((source) => new RegExp(source))
      );
    for (const path of ['/rpc', '/runtypes', '/benchmarks', '/runtypes/introduction/quick-start', '/runtypes/guide'])
      expect(width(path), path).toBe('rt-wide-page');
    expect(width('/benchmarks/rpc-server')).toBe('rt-flush-page');
    for (const path of ['/', '/rpc/routes', '/runtypes/playground', '/runtypes/guidelines']) expect(width(path), path).toBe('');
    // another site: its root section's home is wide, a section it links to elsewhere is not
    const pro = resolveSubsites('https://pro.mion.io', [...PRO_SECTIONS, entry('rpc', 'https://mion.io/rpc')]);
    expect(pageWidthClass('/', pro, [], [])).toBe('rt-wide-page');
    expect(pageWidthClass('/rpc', pro, [], [])).toBe('');
  });

  it('picks the longest local section for a route', () => {
    const mion = mionList();
    expect(subsiteForPath('/rpc/routes', mion)?.id).toBe('rpc');
    expect(subsiteForPath('/runtypes', mion)?.id).toBe('runtypes');
    expect(subsiteForPath('/rpcx', mion), 'a prefix that is not a path segment').toBeUndefined();
    expect(subsiteForPath('/', mion), 'the root landing belongs to no section').toBeUndefined();
    const pro = resolveSubsites('https://pro.mion.io', PRO_SECTIONS);
    expect(subsiteForPath('/anything', pro)?.id).toBe('pro');
    expect(subsiteForPath('/cloud/setup', pro)?.id).toBe('cloud');
  });

  it('builds the sidebar of a section, and hands a root section the whole tree', () => {
    const tree = [
      {
        title: 'RPC',
        path: '/rpc',
        children: [{title: 'Intro', path: '/rpc/intro', children: [{title: 'Start', path: '/rpc/intro/start'}]}],
      },
      {title: 'RunTypes', path: '/runtypes', children: []},
    ];
    const mion = byId(mionList());
    const rpc = subsiteSidebar(tree, mion.rpc);
    expect(rpc.map((item) => item.title)).toEqual(['Intro']);
    expect((rpc[0]!.children as {title: string; path: string}[])[0]).toEqual({title: mion.rpc!.homeTitle, path: '/rpc'});
    expect(subsiteSidebar(tree, mion.runtypes)).toEqual([]);
    expect(subsiteSidebar(tree, undefined)).toEqual([]);
    const pro = byId(resolveSubsites('https://pro.mion.io', PRO_SECTIONS));
    expect(subsiteSidebar(tree, pro.pro)).toBe(tree);
    // a section with no home title keeps its sections as they are
    const {homeTitle: _dropped, ...plainRpc} = mion.rpc!;
    expect(subsiteSidebar(tree, plainRpc)).toBe(tree[0]!.children);
  });
});

interface RepoRootModule {
  resolveInRoots(repoRoot: string, roots: string[], relPath: string): string;
  pathInsideRoot(repoRoot: string, roots: string[], relPath: string): string | undefined;
  resolveImportableDoc(repoRoot: string, docs: Record<string, string>, name: string): string;
  loadExampleTool(siteRoot: string): {repoRoot: string; packages: object[]; exampleDirs: string[]; readRoots: string[]};
}

describe('website-example-paths', async () => {
  const {resolveInRoots, pathInsideRoot, resolveImportableDoc, loadExampleTool} = await load<RepoRootModule>(
    'container/website/site-layers/shared/server/utils/repo-root.ts'
  );
  const repo = resolve('/repo');

  it('resolves a path inside a listed folder', () => {
    expect(resolveInRoots(repo, ['packages'], 'packages/core/src/a.ts')).toBe(join(repo, 'packages/core/src/a.ts'));
    expect(resolveInRoots(repo, ['docs', 'examples/src'], 'examples/src/a.ts')).toBe(join(repo, 'examples/src/a.ts'));
  });

  it('refuses everything outside the listed folders', () => {
    for (const path of [
      'packages/../.env',
      '../outside/a.ts',
      '/etc/passwd',
      '.env',
      // a sibling folder that only starts with the same letters
      'packages-private/a.ts',
      'examples/a.ts',
    ])
      expect(() => resolveInRoots(repo, ['packages', 'examples/src'], path), path).toThrow(/not allowed/);
    expect(() => resolveInRoots(repo, [], 'packages/a.ts'), 'no folder listed').toThrow(/not allowed/);
  });

  it('splits a path by the listed folder it sits in', () => {
    expect(pathInsideRoot(repo, ['packages/private-examples/src'], 'packages/private-examples/src/rpc/a.ts')).toBe('rpc/a.ts');
    expect(pathInsideRoot(repo, ['packages/private-examples/src'], 'packages/core/a.ts')).toBeUndefined();
  });

  it('inlines only a document named in the list', () => {
    expect(resolveImportableDoc(repo, {spec: 'docs/spec.md'}, 'spec')).toBe(join(repo, 'docs/spec.md'));
    expect(() => resolveImportableDoc(repo, {spec: 'docs/spec.md'}, '../.env')).toThrow(/Unknown document/);
  });

  it('gives a site without a config file an empty tool', () => {
    const dir = mkdtempSync(join(tmpdir(), 'mion-site-'));
    try {
      vi.stubEnv('MION_REPO_ROOT', undefined);
      expect(loadExampleTool(dir)).toMatchObject({repoRoot: dir, packages: [], exampleDirs: [], readRoots: []});
      // the config file the scripts mount at the site root, and the repo mount they name
      writeFileSync(
        join(dir, 'website.config.json'),
        JSON.stringify({examples: {exampleDirs: ['examples'], readRoots: ['src']}})
      );
      expect(loadExampleTool(dir)).toMatchObject({repoRoot: dir, exampleDirs: ['examples'], readRoots: ['src'], packages: []});
      vi.stubEnv('MION_REPO_ROOT', '/repo-context');
      expect(loadExampleTool(dir).repoRoot).toBe(resolve('/repo-context'));
    } finally {
      vi.unstubAllEnvs();
      rmSync(dir, {recursive: true, force: true});
    }
  });
});

describe('website-site-config', () => {
  const MION_SITE = realpathSync(WEBSITE);

  it("runs mion.io from this checkout's own config file", () => {
    const site = loadSite({}, REPO_ROOT);
    expect(site.configPath).toBe(join(REPO_ROOT, 'website.config.json'));
    expect(realpathSync(site.siteDir)).toBe(MION_SITE);
    expect(site.isMion).toBe(true);
    expect(site.containerBase).toBe('tsrt-website');
    expect(realpathSync(site.layersDir)).toBe(join(MION_SITE, 'site-layers'));
    expect(site.benchData).toBe('');
    // a working directory with no config file above it falls back to the same site
    expect(loadSite({}, tmpdir()).configPath).toBe(join(REPO_ROOT, 'website.config.json'));
  });

  it('runs another repo site from its config file, with every output under that site', () => {
    const repo = realpathSync(mkdtempSync(join(tmpdir(), 'other-repo-')));
    try {
      mkdirSync(join(repo, 'docs-site/content'), {recursive: true});
      writeFileSync(
        join(repo, 'website.config.json'),
        JSON.stringify({
          site: 'docs-site',
          benchData: 'data/bench',
          examples: {exampleDirs: ['examples'], readRoots: ['examples']},
        })
      );
      const site = loadSite({}, join(repo, 'docs-site/content'));
      expect(site.configPath).toBe(join(repo, 'website.config.json'));
      expect(site.siteDir).toBe(join(repo, 'docs-site'));
      expect(site.repoContext).toBe(repo);
      expect(site.isMion).toBe(false);
      expect(site.containerBase).toMatch(/^other-repo-.*-website$/);
      expect(site.benchData).toBe(join(repo, 'data/bench'));
      expect(site.examples).toEqual({
        packages: [],
        exampleDirs: ['examples'],
        readRoots: ['examples'],
        externalDeps: [],
        importableDocs: {},
      });
      // the layers are always the ones of the checkout the scripts live in
      expect(realpathSync(site.layersDir)).toBe(join(MION_SITE, 'site-layers'));
      expect(outputDir(site)).toBe(join(repo, 'docs-site/.output'));
      expect(publicRoot(site)).toBe(join(repo, 'docs-site/.output/public'));
      // the two overrides that already existed still win
      const overridden = loadSite({MION_WEBSITE_CONTAINER: 'mine', MION_WEBSITE_REPO_CONTEXT: tmpdir()}, repo);
      expect(overridden.containerBase).toBe('mine');
      expect(overridden.repoContext).toBe(resolve(tmpdir()));
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });

  it('refuses a config file it cannot read as written', () => {
    const repo = mkdtempSync(join(tmpdir(), 'other-repo-'));
    try {
      const config = join(repo, 'website.config.json');
      writeFileSync(config, '{"site": ');
      expect(() => loadSite({}, repo)).toThrow(/website\.config\.json: not valid JSON/);
      writeFileSync(config, JSON.stringify({examples: {exampleDirs: 'examples'}}));
      expect(() => loadSite({}, repo)).toThrow(/examples\.exampleDirs must be a list/);
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });

  it('mounts only the folders the config names, outermost only', () => {
    const examples = {
      readRoots: ['packages', 'packages-x'],
      exampleDirs: ['packages/examples/src'],
      packages: [{dir: 'packages/core', name: 'core'}],
      importableDocs: {spec: 'docs/specs/spec.md', readme: 'README.md'},
    };
    // a folder inside a listed one rides its mount, a sibling that only starts the same does not
    expect(contextDirs(examples)).toEqual(['packages', 'packages-x', 'docs/specs']);
  });

  it('gives mion.io both of its layers, writable, in one mount', () => {
    const site = loadSite({}, REPO_ROOT);
    const cfg = {
      site,
      repoContext: REPO_ROOT,
      mountOpts: '',
      docdataDir: join(REPO_ROOT, '.docdata'),
      volNuxt: 'n',
      volData: 'd',
      volCache: 'c',
    };
    expect(site.siteLayers).toEqual([]);
    const layerMounts = (mountArgs(cfg) as string[]).filter((arg) => arg.includes(':/app/site-layers'));
    expect(layerMounts).toEqual([`${site.layersDir}:/app/site-layers`]);
    expect(envArgs(cfg)).toContain('MION_WEBSITE_LAYERS=/app/site-layers');
  });

  it("refuses another repo site layer named like one of mion's", () => {
    for (const name of ['shared', 'mion-io']) {
      const repo = realpathSync(mkdtempSync(join(tmpdir(), 'other-repo-')));
      try {
        mkdirSync(join(repo, 'docs-site/site-layers', name), {recursive: true});
        writeFileSync(join(repo, 'website.config.json'), JSON.stringify({site: 'docs-site'}));
        expect(() => loadSite({}, repo)).toThrow(
          `site layer '${join(repo, 'docs-site/site-layers', name)}' uses the name of a mion layer`
        );
      } finally {
        rmSync(repo, {recursive: true, force: true});
      }
    }
  });

  it("gives another repo site its own layers beside mion's shared one (read-only), its own folders and no mion folder", () => {
    const repo = realpathSync(mkdtempSync(join(tmpdir(), 'other-repo-')));
    try {
      for (const dir of [
        'docs-site/content',
        'docs-site/site-layers/pro',
        'docs-site/site-layers/extra',
        'examples',
        'docs',
        'data/bench',
      ]) {
        mkdirSync(join(repo, dir), {recursive: true});
      }
      // a loose file under site-layers/ is not a layer
      writeFileSync(join(repo, 'docs-site/site-layers/README.md'), '# layers');
      writeFileSync(join(repo, 'docs/spec.md'), '# spec');
      writeFileSync(join(repo, 'docs-site/content/index.md'), '  path: examples/a.ts\n  path: elsewhere/b.ts\n');
      const config = {site: 'docs-site', examples: {exampleDirs: ['examples'], importableDocs: {spec: 'docs/spec.md'}}};
      writeFileSync(join(repo, 'website.config.json'), JSON.stringify(config));
      const site = loadSite({}, repo);
      const cfg = {
        site,
        repoContext: repo,
        mountOpts: '',
        docdataDir: join(repo, '.docdata'),
        volNuxt: 'n',
        volData: 'd',
        volCache: 'c',
      };
      const mounts = (mountArgs(cfg) as string[]).filter((arg) => arg !== '-v');
      expect(mounts).toEqual([
        `${join(repo, 'docs-site/content')}:/app/content`,
        `${join(repo, 'website.config.json')}:/app/website.config.json:ro`,
        `${join(site.layersDir, 'shared')}:/app/site-layers/shared:ro`,
        `${join(repo, 'docs-site/site-layers/extra')}:/app/site-layers/extra`,
        `${join(repo, 'docs-site/site-layers/pro')}:/app/site-layers/pro`,
        `${join(repo, 'examples')}:/repo-context/examples:ro`,
        `${join(repo, 'docs')}:/repo-context/docs:ro`,
        'n:/app/.nuxt',
        'd:/app/.data',
        'c:/app/node_modules/.cache',
      ]);
      expect(existsSync(join(repo, '.docdata')), 'no stray folder in the other repo').toBe(false);
      // the path a site's nuxt.config.ts can extend mion's shared layer through
      expect(envArgs(cfg)).toContain('MION_WEBSITE_LAYERS=/app/site-layers');
      expect((envArgs(cfg) as string[]).join(' ')).not.toContain('MION_WEBSITE_BENCH_DATA');
      // bench data is opt-in
      writeFileSync(join(repo, 'website.config.json'), JSON.stringify({...config, benchData: 'data/bench'}));
      const withBench = {...cfg, site: loadSite({}, repo)};
      expect(mountArgs(withBench)).toContain(`${join(repo, 'data/bench')}:/bench-data:ro`);
      expect(envArgs(withBench)).toContain('MION_WEBSITE_BENCH_DATA=/bench-data');
      // the docs check renders only the examples from the site's own example folders
      expect(homeTwoslashPaths(site)).toEqual(['examples/a.ts']);
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });

  it("loads the website commands from another repo's mion submodule, which has no node_modules", () => {
    // Another repo runs these through third_party/mion with no install: a third-party import at load time breaks it.
    const repo = realpathSync(mkdtempSync(join(tmpdir(), 'other-repo-')));
    try {
      cpSync(join(REPO_ROOT, 'scripts'), join(repo, 'third_party/mion/scripts'), {recursive: true});
      writeFileSync(join(repo, 'website.config.json'), JSON.stringify({site: 'site'}));
      const modules = ['site.mjs', 'build.mjs', 'check-static.mjs', 'serve.mjs'];
      const code = modules.map((m) => `await import('./third_party/mion/scripts/website/${m}');`).join('\n');
      const res = spawnSync(process.execPath, ['--input-type=module', '-e', code], {cwd: repo, encoding: 'utf8'});
      expect(res.stderr).toBe('');
      expect(res.status).toBe(0);
    } finally {
      rmSync(repo, {recursive: true, force: true});
    }
  });

  it('keeps the site folder out of the website scripts', () => {
    // One source for the folder: a second literal would build mion.io when asked for another site.
    for (const rel of [
      'scripts/website/site.mjs',
      'scripts/website/build.mjs',
      'scripts/website/serve.mjs',
      'scripts/website/check-static.mjs',
    ]) {
      const code = read(rel).replace(/\/\/.*$/gm, '');
      expect(code, rel).not.toMatch(
        /['"`]container\/website(\/(?!site-layers\/mion-io\/scripts\/build-playground)[^'"`]*)?['"`]/
      );
      // mion.io's public files live in its layer, the site folder has no public/.
      expect(code, rel).not.toMatch(/siteDir,\s*['"`]public/);
    }
  });
});

describe('website-review-notes', () => {
  const SHARED = 'container/website/site-layers/shared';

  it('passes the notes switch into the container only when it is on', () => {
    const cfg = {site: loadSite({}, REPO_ROOT)};
    expect((envArgs(cfg) as string[]).join(' ')).not.toContain('MION_WEBSITE_NOTES');
    expect(envArgs({...cfg, notes: true})).toContain('MION_WEBSITE_NOTES=1');
    expect(read('scripts/website/site.mjs')).toContain("notes: env.MION_WEBSITE_NOTES === '1',");
  });

  it('adds the notes tool only behind the switch, from outside app/ so Nuxt never auto-loads it', () => {
    const config = layerConfig('shared');
    expect(config).toMatch(
      /if \(process\.env\.MION_WEBSITE_NOTES === '1'\) \{\s*addPlugin\(\{ src: [^\n]*'\.\/review-notes\/plugin\.client\.ts'/
    );
    expect(config.match(/review-notes/g)).toHaveLength(1);
    const offenders = [...sources(join(LAYERS_DIR, 'shared')), ...sources(SITE_LAYER_DIR)].filter(
      (rel) =>
        !rel.startsWith(`${SHARED}/review-notes/`) &&
        rel !== `${SHARED}/nuxt.config.ts` &&
        /review-notes|modern-screenshot/.test(read(rel))
    );
    expect(offenders).toEqual([]);
  });

  it('records only the first slide of a sliding title, skips hidden parts, keeps it short', async () => {
    type Fake = {nodeType: number; textContent?: string; display?: string; childNodes: Fake[]};
    type TextModule = {nearestHeading: (element: Fake) => string; elementText: (element: Fake) => string};
    const text = (value: string): Fake => ({nodeType: 3, textContent: value, childNodes: [], contains: () => false}) as Fake;
    const tag = (display: string, attrs: Record<string, string>, ...childNodes: Fake[]): Fake =>
      ({
        nodeType: 1,
        display,
        childNodes,
        getAttribute: (name: string) => attrs[name] ?? null,
        hasAttribute: (name: string) => name in attrs,
        compareDocumentPosition: () => 4,
      }) as Fake;
    let headings: Fake[] = [];
    try {
      vi.stubGlobal('Node', {ELEMENT_NODE: 1, TEXT_NODE: 3, DOCUMENT_POSITION_FOLLOWING: 4});
      vi.stubGlobal('getComputedStyle', (node: Fake) => ({display: node.display}));
      vi.stubGlobal('document', {querySelectorAll: () => headings});
      const {nearestHeading, elementText} = await load<TextModule>(`${SHARED}/review-notes/text.ts`);
      const headingOver = (heading: Fake) => {
        headings = [heading];
        return nearestHeading(text('picked'));
      };
      const slides = ['In One Line', 'Dark Mode With No Extra Work', 'Every Value Is A Token'].map((title, index) =>
        tag('block', index ? {'aria-hidden': 'true'} : {}, text(title))
      );
      const hero = tag('block', {}, tag('block', {}, text('User Interface Rebrand')), tag('block', {}, ...slides));
      expect(headingOver(hero)).toBe('User Interface Rebrand In One Line');
      expect(elementText(hero)).toBe('User Interface Rebrand In One Line');
      expect(headingOver(tag('block', {}, text('The '), tag('inline', {}, text('Router')), text('s')))).toBe('The Routers');
      const hidden = tag('block', {}, text('Shown'), tag('block', {hidden: ''}, text('Gone')), tag('none', {}, text('Gone')));
      expect(headingOver(hidden)).toBe('Shown');
      expect(headingOver(tag('block', {}, text('Word '.repeat(60))))).toBe('Word '.repeat(24).trim());
      expect(elementText(tag('block', {}, text('a'.repeat(299) + ' b')))).toBe('a'.repeat(299));
      const own = tag('block', {}, text('Section 20'));
      headings = [tag('block', {}, text('Section 19')), own];
      expect(nearestHeading({contains: (node: Fake) => node === own} as unknown as Fake)).toBe('Section 20');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('lists each note in notes.md, with the drawn box only on a box note', async () => {
    type Files = {screenshot: string | null; attachments: string[]};
    type MarkdownModule = {
      notesMarkdown: (notes: object[], files: Files[]) => string;
      attachmentPath: (note: number, n: number, attachment: {name: string; type: string}) => string;
      notesJson: (notes: object[], files: Files[]) => Record<string, unknown>[];
      imageAttachments: (files: {name: string; type: string}[]) => {name: string; type: string; data: unknown}[];
    };
    const {notesMarkdown, attachmentPath, notesJson, imageAttachments} = await load<MarkdownModule>(
      `${SHARED}/review-notes/markdown.ts`
    );
    const base = {createdAt: '2026-11-29T00:00:00Z', url: 'http://localhost:3000/rpc', title: 'RPC', heading: 'Intro', text: ''};
    const markdown = notesMarkdown(
      [
        {...base, selector: 'main > h1', note: 'Element note'},
        {...base, selector: 'main', note: 'Box note', area: {x: 256, y: 300, width: 512, height: 102}, updatedAt: 'later'},
      ],
      [
        {screenshot: 'images/note-001.png', attachments: []},
        {screenshot: null, attachments: ['images/note-002-added-1.jpg']},
      ]
    );
    expect(markdown).toContain('2 notes, exported');
    const [first, second] = markdown.split(/^## /m).slice(1);
    expect(first).toContain('- Element: `main > h1`');
    expect(first).not.toContain('Drawn box');
    expect(first).toContain('![note 1](images/note-001.png)');
    expect(second).toContain('- Drawn box: 512x102 at x 256, y 300 (page pixels)');
    expect(second).not.toContain('![note 2](');
    expect(second).toContain('- Edited: later');
    expect(second).toContain('![note 2, added image 1](images/note-002-added-1.jpg)');
    expect(attachmentPath(1, 0, {name: 'Shot.JPEG', type: 'image/jpeg'})).toBe('images/note-002-added-1.jpeg');
    expect(attachmentPath(0, 2, {name: 'image', type: 'image/svg+xml'})).toBe('images/note-001-added-3.svg');
    expect(attachmentPath(0, 0, {name: 'pasted', type: 'image/png'})).toBe('images/note-001-added-1.png');
    expect(attachmentPath(0, 0, {name: 'capture 10.15', type: 'image/png'})).toBe('images/note-001-added-1.png');
    const image = {name: 'shot.png', type: 'image/png', data: 'bytes'};
    expect(
      notesJson(
        [
          {id: 1, note: 'a', screenshot: 'blob', attachments: [image]},
          {id: 2, note: 'b', screenshot: null},
        ],
        [
          {screenshot: 'images/note-001.png', attachments: ['images/note-001-added-1.png']},
          {screenshot: null, attachments: []},
        ]
      )
    ).toEqual([
      {
        id: 1,
        note: 'a',
        screenshot: 'images/note-001.png',
        attachments: [{name: 'shot.png', type: 'image/png', path: 'images/note-001-added-1.png'}],
      },
      {id: 2, note: 'b', screenshot: null, attachments: []},
    ]);
    const pasted = {name: '', type: 'image/png'};
    const added = imageAttachments([pasted, {name: 'notes.txt', type: 'text/plain'}, {name: 'a.jpg', type: 'image/jpeg'}]);
    expect(added.map(({name, type}) => ({name, type}))).toEqual([
      {name: 'pasted.png', type: 'image/png'},
      {name: 'a.jpg', type: 'image/jpeg'},
    ]);
    expect(added[0]!.data).toBe(pasted);
  });

  it('turns a drag into a drawn box: clamped to the window, a slip under 8px, rounded page pixels', async () => {
    type Rect = {left: number; top: number; width: number; height: number};
    type BoxModule = {
      clampToViewport: (x: number, y: number) => {x: number; y: number};
      pageArea: (box: Rect, scrollX: number, scrollY: number) => Rect | null;
      clearQuestion: (count: number) => string;
      outlineRect: (box: Rect, left: number, top: number, scale: number) => number[];
    };
    try {
      vi.stubGlobal('document', {documentElement: {clientWidth: 1000, clientHeight: 700}});
      const box = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
      expect(box.clampToViewport(-20, 900)).toEqual({x: 0, y: 700});
      expect(box.clampToViewport(1200, 50)).toEqual({x: 1000, y: 50});
      expect(box.pageArea({left: 10, top: 10, width: 7, height: 100}, 0, 0)).toBeNull();
      expect(box.pageArea({left: 10, top: 10, width: 100, height: 7.9}, 0, 0)).toBeNull();
      expect(box.pageArea({left: 10.4, top: 20.6, width: 100.5, height: 8}, 0, 300)).toEqual({
        x: 10,
        y: 321,
        width: 101,
        height: 8,
      });
      expect(box.clearQuestion(1)).toBe('Delete all 1 note from this browser, on every page? This cannot be undone.');
      expect(box.clearQuestion(3)).toContain('Delete all 3 notes');
      expect(box.outlineRect({left: 100, top: 100, width: 50, height: 20}, 0, -500, 2)).toEqual([200, 1200, 100, 40]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('finds the element under a drawn box (never the tool or <html>) and the smallest one holding it', async () => {
    type Fake = {name: string; parentElement: Fake | null; getBoundingClientRect: () => object};
    const rect = (left: number, top: number, right: number, bottom: number) => ({left, top, right, bottom});
    const node = (name: string, parentElement: Fake | null, box: object): Fake => ({
      name,
      parentElement,
      getBoundingClientRect: () => box,
    });
    const root = node('html', null, rect(0, 0, 1000, 700));
    const body = node('body', root, rect(0, 0, 1000, 700));
    const main = node('main', body, rect(200, 0, 1000, 700));
    const card = node('card', main, rect(300, 100, 600, 300));
    const text = node('text', card, rect(320, 120, 400, 140));
    const host = node('host', body, rect(0, 0, 0, 0));
    let under: Fake[] = [];
    try {
      vi.stubGlobal('document', {documentElement: root, body, elementsFromPoint: () => under});
      type BoxModule = {elementAt: (box: object, host: Fake) => Fake; holderOf: (start: Fake, box: object) => Fake};
      const {elementAt, holderOf} = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
      const drawn = (left: number, top: number, width: number, height: number) => ({
        left,
        top,
        width,
        height,
        right: left + width,
        bottom: top + height,
      });
      under = [host, text, card, main, body, root];
      expect(elementAt(drawn(310, 110, 20, 20), host).name).toBe('text');
      under = [root];
      expect(elementAt(drawn(310, 110, 20, 20), host).name).toBe('body');
      under = [];
      expect(elementAt(drawn(310, 110, 20, 20), host).name).toBe('body');
      expect(holderOf(text, drawn(310, 110, 200, 100)).name).toBe('card');
      expect(holderOf(text, drawn(100, 110, 200, 100)).name).toBe('body');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('moves the cloned root so the picture starts at the region, corrected by where the clone laid the anchor', async () => {
    type Corner = {left: number; top: number};
    type BoxModule = {
      rootShift: (root: Corner, region: Corner, anchor: Corner, inClone: Corner | null) => {x: number; y: number};
    };
    const {rootShift} = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
    const root = {left: 100, top: -5000};
    const region = {left: 100, top: -300};
    const anchor = {left: 120, top: 0};
    // Laid out as on the page: the region's offset in the root.
    expect(rootShift(root, region, anchor, {left: 20, top: 5000})).toEqual({x: 0, y: -4700});
    // The clone put the anchor 20px higher: move 20px less.
    expect(rootShift(root, region, anchor, {left: 20, top: 4980})).toEqual({x: 0, y: -4680});
    expect(rootShift(root, region, anchor, null)).toEqual({x: 0, y: -4700});
  });

  it('waits for a painted frame before the busy work starts', async () => {
    const frames: (() => void)[] = [];
    try {
      vi.stubGlobal('requestAnimationFrame', (callback: () => void) => frames.push(callback));
      const {afterPaint} = await load<{afterPaint: () => Promise<void>}>(`${SHARED}/review-notes/box.ts`);
      let done = false;
      const painted = afterPaint().then(() => (done = true));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(done).toBe(false);
      frames.forEach((frame) => frame());
      await painted;
      expect(done).toBe(true);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('pictures only the region around a drawn box or a picked element, inside its root', async () => {
    type Edges = {left: number; top: number; right: number; bottom: number};
    class FakeRect {
      constructor(
        readonly left: number,
        readonly top: number,
        readonly width: number,
        readonly height: number
      ) {}
      get right() {
        return this.left + this.width;
      }
      get bottom() {
        return this.top + this.height;
      }
    }
    const edges = (r: Edges) => ({left: r.left, top: r.top, right: r.right, bottom: r.bottom});
    try {
      vi.stubGlobal('window', {innerHeight: 800});
      vi.stubGlobal('DOMRect', FakeRect);
      type BoxModule = {captureRegion: (root: Edges, around: Edges, drawn: boolean) => Edges};
      const {captureRegion} = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
      const root = {left: 0, top: -2000, right: 1000, bottom: 4000};
      // A drawn box keeps 32px around it, never past its root.
      expect(edges(captureRegion(root, {left: 100, top: 100, right: 300, bottom: 200}, true))).toEqual({
        left: 68,
        top: 68,
        right: 332,
        bottom: 232,
      });
      expect(edges(captureRegion(root, {left: 10, top: 100, right: 300, bottom: 200}, true)).left).toBe(0);
      // A picked element: the root's width, one screen around it.
      expect(edges(captureRegion(root, {left: 100, top: 100, right: 300, bottom: 200}, false))).toEqual({
        left: 0,
        top: -250,
        right: 1000,
        bottom: 550,
      });
      // A tall one stops at a screen and a half.
      const tall = captureRegion(root, {left: 0, top: 0, right: 100, bottom: 3000}, false);
      expect([tall.top, tall.bottom]).toEqual([0, 1200]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('clones nothing a hidden or outside box holds, drops inline parts that cannot move what comes before', async () => {
    type Edges = {left: number; top: number; right: number; bottom: number};
    class FakeElement {
      parentElement: FakeElement | null = null;
      constructor(
        readonly display: string,
        readonly top: number,
        readonly bottom: number,
        readonly whiteSpace = 'normal',
        readonly textContent = '',
        readonly namespaceURI = 'http://www.w3.org/1999/xhtml'
      ) {}
      getBoundingClientRect() {
        return {left: 0, right: 500, top: this.top, bottom: this.bottom};
      }
    }
    const under = (parentElement: FakeElement | null) => ({parentElement});
    let scroll = 0;
    const view = {
      scrollX: 0,
      get scrollY() {
        return scroll;
      },
      getComputedStyle: (node: FakeElement) => ({display: node.display, whiteSpace: node.whiteSpace}),
    };
    try {
      vi.stubGlobal('Element', FakeElement);
      type BoxModule = {insideOnly: (region: Edges, view: object) => (node: object) => boolean};
      const {insideOnly} = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
      const keep = insideOnly({left: 0, top: 0, right: 500, bottom: 300}, view);
      // What a parent holds: emptied when hidden or outside the region, kept for inline and contents.
      const parents = [
        new FakeElement('block', 100, 200),
        new FakeElement('block', 900, 1000),
        new FakeElement('none', 100, 200),
        new FakeElement('inline', -900, -800),
        new FakeElement('contents', 0, 0),
        new FakeElement('inline', 900, 1000, 'normal', '', 'http://www.w3.org/2000/svg'),
      ];
      expect(parents.map((parent) => keep(under(parent)))).toEqual([true, false, false, true, true, false]);
      expect(keep(under(null))).toBe(true);
      // Inline elements themselves: below the region, or a code line above it without its line end, are dropped.
      expect(keep(new FakeElement('inline', 900, 920))).toBe(false);
      expect(keep(new FakeElement('inline', -100, -80))).toBe(true);
      expect(keep(new FakeElement('inline', -100, -80, 'pre', 'token'))).toBe(false);
      expect(keep(new FakeElement('inline', -100, -80, 'pre', 'line\n'))).toBe(true);
      expect(keep(new FakeElement('block', 900, 920))).toBe(true);
      // Scrolled 800px down while it runs: a block now at 100..200 was below the region.
      scroll = 800;
      expect(keep(under(new FakeElement('block', 100, 200)))).toBe(false);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('places the part of an iframe inside the region, in canvas and iframe pixels', async () => {
    type Edges = {left: number; top: number; right: number; bottom: number};
    type Part = {at: {x: number; y: number}; inner: {left: number; top: number; width: number; height: number}} | null;
    try {
      vi.stubGlobal(
        'DOMRect',
        class {
          constructor(
            readonly left: number,
            readonly top: number,
            readonly width: number,
            readonly height: number
          ) {}
        }
      );
      type BoxModule = {frameRegion: (view: Edges, region: Edges, scale: number) => Part};
      const {frameRegion} = await load<BoxModule>(`${SHARED}/review-notes/box.ts`);
      const region = {left: 100, top: 100, right: 600, bottom: 400};
      // Iframe from 300,50 to 900,700: its visible part starts at its own 0,50, drawn 200,0 into the picture.
      const part = frameRegion({left: 300, top: 50, right: 900, bottom: 700}, region, 2);
      expect(part?.at).toEqual({x: 400, y: 0});
      expect({...part?.inner}).toEqual({left: 0, top: 50, width: 300, height: 300});
      expect(frameRegion({left: 700, top: 50, right: 900, bottom: 700}, region, 2)).toBeNull();
      expect(frameRegion({left: 300, top: 50, right: 300, bottom: 700}, region, 2)).toBeNull();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('stores a drawn box with its note, saves an edit in place and deletes every note at once', async () => {
    type Store = {
      addNote: (note: object) => Promise<unknown>;
      putNote: (note: object) => Promise<unknown>;
      editedNote: (note: object, text: string, attachments: object[], now?: Date) => Record<string, unknown>;
      allNotes: () => Promise<{id: number; note: string; area?: object; attachments?: {name: string}[]}[]>;
      deleteAllNotes: () => Promise<unknown>;
    };
    const {IDBFactory} = await import('fake-indexeddb');
    try {
      vi.stubGlobal('indexedDB', new IDBFactory());
      const store = await load<Store>(`${SHARED}/review-notes/store.ts`);
      const base = {createdAt: '', url: '', title: '', heading: '', selector: 'main', text: '', screenshot: null};
      await store.addNote({...base, note: 'element'});
      await store.addNote({...base, note: 'box', area: {x: 1, y: 2, width: 30, height: 40}});
      const saved = await store.allNotes();
      expect(saved.map(({note, area}) => ({note, area}))).toEqual([
        {note: 'element', area: undefined},
        {note: 'box', area: {x: 1, y: 2, width: 30, height: 40}},
      ]);
      const attachments = [{name: 'shot.png', type: 'image/png', data: 'png bytes'}];
      await store.putNote({...saved[1], note: 'box, edited', attachments});
      const edited = await store.allNotes();
      expect(edited.map(({id, note, attachments: added}) => ({id, note, added: added?.map((file) => file.name)}))).toEqual([
        {id: saved[0]!.id, note: 'element', added: undefined},
        {id: saved[1]!.id, note: 'box, edited', added: ['shot.png']},
      ]);
      const now = new Date('2026-12-01T00:00:00Z');
      const withImages = {...base, id: 7, area: {x: 1, y: 2, width: 3, height: 4}, note: 'old', attachments};
      expect(store.editedNote(withImages, 'new', [], now)).toEqual({
        ...base,
        id: 7,
        area: {x: 1, y: 2, width: 3, height: 4},
        note: 'new',
        updatedAt: '2026-12-01T00:00:00.000Z',
      });
      expect(store.editedNote(withImages, 'new', attachments, now).attachments).toBe(attachments);
      await store.deleteAllNotes();
      expect(await store.allNotes()).toEqual([]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('writes a zip any unzip tool reads back', async () => {
    const {zip} = await load<{zip: (entries: {name: string; data: Uint8Array}[]) => Blob}>(`${SHARED}/review-notes/zip.ts`);
    const files = [
      {name: 'notes.md', data: new TextEncoder().encode('# Review notes\nhello')},
      {name: 'images/note-001.png', data: new Uint8Array([137, 80, 78, 71, 0, 255])},
    ];
    const bytes = new Uint8Array(await zip(files).arrayBuffer());
    const view = new DataView(bytes.buffer);
    const end = bytes.length - 22;
    expect(view.getUint32(end, true)).toBe(0x06054b50);
    expect(view.getUint16(end + 10, true)).toBe(files.length);
    let at = view.getUint32(end + 16, true);
    for (const file of files) {
      expect(view.getUint32(at, true)).toBe(0x02014b50);
      const nameLength = view.getUint16(at + 28, true);
      expect(new TextDecoder().decode(bytes.subarray(at + 46, at + 46 + nameLength))).toBe(file.name);
      const local = view.getUint32(at + 42, true);
      expect(view.getUint32(local, true)).toBe(0x04034b50);
      const start = local + 30 + view.getUint16(local + 26, true);
      expect(bytes.subarray(start, start + view.getUint32(local + 18, true))).toEqual(file.data);
      at += 46 + nameLength;
    }
    expect(view.getUint32(14, true)).toBe(crc32(files[0]!.data));
  });
});

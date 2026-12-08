// Docs-website colour-scheme + subsite contracts. The website is containerized, so
// nothing in this repo's CI renders it; these pin the seams by reading the files:
//
//   - No site colour in the SHARED tree. The two sites once shared one olive green that
//     lived in ~20 components as hex fallbacks, rgba() washes and HSL hue constants,
//     so `ui.colors.primary` alone moved a fraction of a page. Every shared consumer
//     now reads the subsite's tokens (sites/<id>/theme.css); a literal creeping back
//     in would silently give one subsite another's colour.
//   - ONE `brand` palette, filled per subsite: shared.css declares the @theme block as
//     pure references and each theme.css fills the shades + tokens under its
//     `[data-site='<id>']` selector (a missing shade falls through to Tailwind's stock
//     palette, which is exactly the off-brand 950 the old green ramp shipped with).
//   - The section list (the shared layer's app/utils/subsites.ts) matches the theme files, and
//     mion's own sections match the content tree and the landing pages.
//   - The animated title gradient sits on the section h2 titles, never on the card
//     h3 titles inside them (the inversion this scheme landed with).
//   - No raw colour in any app/ folder outside the token layer (custom properties in shared.css's
//     :root, :root.dark, :root.light blocks), so one file shows every colour the shared tree paints.

import {describe, it, expect} from 'vitest';
import {existsSync, readdirSync, readFileSync, statSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {dirname, join, posix, resolve} from 'node:path';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const WEBSITE = join(REPO_ROOT, 'container/website');
const LAYERS_DIR = join(WEBSITE, 'site-layers');
const SHARED_LAYER = join(LAYERS_DIR, 'shared');
const SITES_DIR = join(SHARED_LAYER, 'sites');
const CONTENT_DIR = join(WEBSITE, 'content');
const SHARED_CSS = join(SHARED_LAYER, 'app/assets/css/shared.css');
// Every app/ folder the site is built from: its own and one per layer.
const APP_DIRS = [WEBSITE, ...readdirSync(LAYERS_DIR).map((layer) => join(LAYERS_DIR, layer))]
  .map((dir) => join(dir, 'app'))
  .filter((dir) => existsSync(dir));

// Every subsite dir that carries a theme (discovered, so a new one cannot slip the check).
const SITES = readdirSync(SITES_DIR).filter((site) => statSync(join(SITES_DIR, site)).isDirectory());

// mion.io's section menu ids, in order.
const SECTIONS_FILE = readFileSync(join(LAYERS_DIR, 'mion-io/app/app.config.ts'), 'utf8');
const SUBSITES_SOURCE = SECTIONS_FILE.slice(
  SECTIONS_FILE.indexOf('sections: ['),
  SECTIONS_FILE.indexOf('\n    ],\n', SECTIONS_FILE.indexOf('sections: ['))
);
const subsiteField = (id: string, field: string): string =>
  new RegExp(`id: '${id}',[\\s\\S]*?${field}: '([^']+)'`).exec(SUBSITES_SOURCE)?.[1] ?? '';
const SUBSITE_IDS = [...SUBSITES_SOURCE.matchAll(/^\s*id: '([a-z]+)',$/gm)].map((match) => match[1]!);
const MION_IDS = SUBSITE_IDS.filter((id) => subsiteField(id, 'url').startsWith('https://mion.io/'));

// Walk a tree, yielding repo-relative posix paths of files matching `keep`.
function walk(dir: string, keep: (name: string) => boolean, skipDirs: string[] = []): string[] {
  const out: string[] = [];
  const visit = (current: string): void => {
    for (const name of readdirSync(current)) {
      const full = join(current, name);
      if (statSync(full).isDirectory()) {
        if (!skipDirs.includes(name)) visit(full);
      } else if (keep(name)) out.push(posix.relative(REPO_ROOT, full.split('\\').join('/')));
    }
  };
  visit(dir);
  return out;
}

const hex = (value: string): boolean => /^#[0-9a-f]{6}$/i.test(value);

// Raw colour scan.
const NAMED_COLOURS = `aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown
  burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray
  darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue
  darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite
  forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory
  khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen
  lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime
  limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue
  mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive
  olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peru pink plum powderblue
  purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue
  slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow
  yellowgreen`.split(/\s+/);
const HEX_COLOUR = /(?<![&\w])#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![\w-])/gi;
const COLOUR_FN = /\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(/gi;
const NAMED_COLOUR = new RegExp(`(?<![\\w.#@$-])(?:${NAMED_COLOURS.join('|')})(?![\\w-])`, 'gi');
// `prop: value` up to `;` or `}`: a selector's `a:hover {` ends at `{` and never matches.
const DECLARATION = /(?<=[{;]\s*)-{0,2}[a-z][\w-]*\s*:(?!:)([^;{}]*)(?=[;}])/gi;
const TOKEN_BLOCK = /^:root(?:\.dark|\.light)? \{[^{}]*\}/gm;
const VAR_FALLBACK = /var\(\s*--[\w-]+\s*,/g;

// Same length, newlines kept, so offsets and line numbers survive.
const blank = (text: string): string => text.replace(/[^\n]/g, ' ');

const stripComments = (source: string): string =>
  source
    .replace(/\/\*[\s\S]*?\*\//g, blank)
    .replace(/<!--[\s\S]*?-->/g, blank)
    .replace(/(^|[^:\w'"`])(\/\/.*)$/gm, (_, lead: string, comment: string) => lead + blank(comment));

// The text inside the parens opening at `open`, up to the matching one or the end of the line.
function callArgs(text: string, open: number): string {
  let depth = 0;
  for (let i = open; i < text.length; i++) {
    if (text[i] === '\n') return text.slice(open + 1, i);
    if (text[i] === '(') depth++;
    else if (text[i] === ')' && --depth === 0) return text.slice(open + 1, i);
  }
  return text.slice(open + 1);
}

// A colour function reading any var() is no literal: hsl(var(--site-hue) 50% 50%) is a token hue.
const literalOffsets = (text: string): number[] => [
  ...[...text.matchAll(HEX_COLOUR)].map((m) => m.index),
  ...[...text.matchAll(COLOUR_FN)].filter((m) => !callArgs(text, m.index + m[0].length - 1).includes('var(')).map((m) => m.index),
];

// A name inside a string (a data: URI mask, `content`) is not a colour value.
const namedOffsets = (value: string): number[] =>
  [...value.replace(/(['"])[\s\S]*?\1/g, blank).matchAll(NAMED_COLOUR)].map((m) => m.index);

// 1-based lines of `source` holding a raw colour outside the token layer, or a var() fallback to one anywhere.
function rawColourLines(source: string, kind: 'css' | 'vue' | 'ts', tokenLayer = false): number[] {
  const code = stripComments(source);
  let css = kind === 'css' ? code : blank(code);
  if (kind === 'vue')
    for (const m of code.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)) {
      const start = m.index + m[0].length - '</style>'.length - m[1].length;
      css = css.slice(0, start) + m[1] + css.slice(start + m[1].length);
    }
  const tokenBlocks = tokenLayer ? [...code.matchAll(TOKEN_BLOCK)].map((m) => [m.index, m.index + m[0].length]) : [];
  const lineOf = (offset: number): number => code.slice(0, offset).split('\n').length;
  const lineText = (offset: number): string => code.slice(code.lastIndexOf('\n', offset) + 1).split('\n')[0];
  const isToken = (offset: number): boolean =>
    tokenBlocks.some(([start, end]) => offset > start && offset < end) && /^\s*--[\w-]+\s*:/.test(lineText(offset));
  const raw = literalOffsets(code);
  for (const m of css.matchAll(DECLARATION)) {
    const valueStart = m.index + m[0].length - m[1].length;
    raw.push(...namedOffsets(m[1]).map((offset) => valueStart + offset));
  }
  const fallbacks = [...code.matchAll(VAR_FALLBACK)]
    .filter((m) => {
      const fallback = callArgs(code, m.index + 3).replace(/^[^,]*,/, '');
      return literalOffsets(fallback).length + namedOffsets(fallback).length > 0;
    })
    .map((m) => m.index);
  const lines = [...raw.filter((offset) => !isToken(offset)), ...fallbacks].map(lineOf);
  return [...new Set(lines)].sort((a, b) => a - b);
}

describe('website-colour-tokens', () => {
  const SHARED_CSS_REL = 'container/website/site-layers/shared/app/assets/css/shared.css';
  const FILES = APP_DIRS.flatMap((dir) => walk(dir, (name) => /\.(css|vue|ts)$/.test(name), ['data', 'go-generated', '.vendor']));
  // `pnpm miondevx card export` writes these, stamped on their first line
  const generated = (rel: string): boolean =>
    /never edit by hand/.test(readFileSync(join(REPO_ROOT, rel), 'utf8').split('\n')[0]!);
  const SCANNED = FILES.filter((rel) => !generated(rel));
  const flagged = (source: string, kind: 'css' | 'vue' | 'ts' = 'css', tokenLayer = false): boolean =>
    rawColourLines(source, kind, tokenLayer).length > 0;

  it('scans every hand-written app file, skipping only the generated card exports', () => {
    expect(FILES.filter(generated).sort()).toEqual([
      'container/website/site-layers/shared/app/assets/css/code-card.css',
      'container/website/site-layers/shared/app/utils/codeCardPlayer.ts',
    ]);
    for (const rel of [
      SHARED_CSS_REL,
      'container/website/site-layers/shared/app/components/content/BenchTable.vue',
      'container/website/site-layers/shared/app/components/global/mermaid.vue',
      'container/website/site-layers/mion-io/app/components/playground/PlaygroundStage.client.vue',
      'container/website/site-layers/mion-io/app/playground/engine.ts',
    ])
      expect(SCANNED).toContain(rel);
  });

  it('keeps every raw colour in the shared.css token layer', () => {
    const offenders = SCANNED.flatMap((rel) => {
      const source = readFileSync(join(REPO_ROOT, rel), 'utf8');
      const lines = source.split('\n');
      const kind = rel.endsWith('.css') ? 'css' : rel.endsWith('.vue') ? 'vue' : 'ts';
      return rawColourLines(source, kind, rel === SHARED_CSS_REL).map(
        (lineNumber) => `${rel}:${lineNumber}: ${lines[lineNumber - 1]!.trim().slice(0, 100)}`
      );
    });
    expect(
      offenders,
      "declare the colour as a token in shared.css's :root / :root.dark / :root.light, read it with var()"
    ).toEqual([]);
  });

  it('flags raw colours and literal fallbacks, never token reads', () => {
    for (const source of [
      'a { color: #fff; }',
      'a { box-shadow: 0 0 2px rgba(0, 0, 0, 0.5); }',
      'a { color: hsl(0deg 70% 45%); }',
      'a {\n  color: white;\n}',
      'a { background: linear-gradient(red, var(--x)); }',
      'a { color: var(--ui-text, #fff); }',
    ])
      expect(flagged(source), source).toBe(true);
    expect(flagged("const bg = '#1e1e1e';", 'ts')).toBe(true);
    expect(flagged('<template><path fill="#007acc" /></template>', 'vue')).toBe(true);
    expect(flagged('<style>\na { color: black; }\n</style>', 'vue')).toBe(true);
    // the token layer: a custom property in a root block, never a plain property, another selector or a fallback
    expect(flagged(':root.dark {\n  --x: #fff;\n}', 'css', true)).toBe(false);
    expect(flagged(':root.dark {\n  --x: #fff;\n}')).toBe(true);
    expect(flagged(':root.dark {\n  color: #fff;\n}', 'css', true)).toBe(true);
    expect(flagged(':root.dark header {\n  --x: #fff;\n}', 'css', true)).toBe(true);
    expect(flagged(':root {\n  --x: var(--y, #fff);\n}', 'css', true)).toBe(true);
    for (const source of [
      'a { color: var(--ui-primary); }',
      'a { background: color-mix(in srgb, var(--color-brand-500) 12%, transparent); }',
      'a { color: hsl(var(--site-hue) var(--mion-pastel-s) var(--mion-pastel-l)); }',
      'a { color: hsl(198 var(--mion-pastel-s) var(--mion-pastel-l)); }',
      'a { white-space: nowrap; color: var(--color-red-500); }',
      '/* #fff on white */ a { color: currentColor; }',
      `a { mask-image: url("data:image/svg+xml,<svg stroke='black'/>"); }`,
    ])
      expect(flagged(source), source).toBe(false);
    expect(flagged('<template><p>green = fastest</p></template>', 'vue')).toBe(false);
    expect(flagged("const html = '&#8594;'; // was #fff", 'ts')).toBe(false);
  });
});

describe('website-theme-tokens', () => {
  const THEMES = SITES.map((site) => ({site, file: join(SITES_DIR, site, 'theme.css')}));
  const SHADES = [50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950];
  const COLOUR_TOKENS = ['--site-accent', '--site-gradient-from', '--site-gradient-to', '--site-gradient-mix'];
  const HUE_TOKENS = ['--site-hue', '--site-hue-good'];
  const value = (css: string, name: string): string | undefined => css.match(new RegExp(`${name}:\\s*([^;]+);`))?.[1].trim();
  // The body of the first `selector {` … `}` block, comments stripped.
  const block = (css: string, selector: string): string => {
    const clean = css.replace(/\/\*[\s\S]*?\*\//g, '');
    const start = clean.indexOf(`${selector} {`);
    if (start === -1) return '';
    return clean.slice(start, clean.indexOf('}', start));
  };

  it('every subsite carries a theme, and only a theme', () => {
    expect(THEMES.length).toBe(4);
    for (const {site, file} of THEMES) {
      expect(existsSync(file), site).toBe(true);
      expect(readdirSync(join(SITES_DIR, site)), `${site}: sites/<id>/ holds the theme and nothing else`).toEqual(['theme.css']);
    }
  });

  it('fills the full brand ramp and the tokens under its data-site selector', () => {
    for (const {site, file} of THEMES) {
      const css = readFileSync(file, 'utf8');
      const main = block(css, `[data-site='${site}']`);
      expect(main, `${site}: no [data-site='${site}'] block`).not.toBe('');
      for (const shade of SHADES) expect(hex(value(main, `--site-brand-${shade}`) ?? ''), `${site} brand-${shade}`).toBe(true);
      for (const token of COLOUR_TOKENS) expect(hex(value(main, token) ?? ''), `${site} ${token}`).toBe(true);
      for (const token of HUE_TOKENS) expect(value(main, token), `${site} ${token}`).toMatch(/^\d+$/);
      // A theme never declares the Tailwind names itself: the @theme block in shared.css
      // owns them, so a stray --color-brand-N here would shadow it for one subsite only.
      expect(css, `${site}: declares --color-brand-*`).not.toMatch(/--color-brand-\d+:/);
      expect(css, `${site}: has a :root or @theme block`).not.toMatch(/^\s*(:root|@theme)\b/m);
    }
  });

  it('gives the subsites different colours', () => {
    const primaries = THEMES.map(({file}) => value(readFileSync(file, 'utf8'), '--site-brand-500'));
    expect(new Set(primaries).size).toBe(THEMES.length);
  });

  it('declares the one brand palette as references in the Tailwind root, and imports every theme', () => {
    const css = readFileSync(SHARED_CSS, 'utf8');
    const themeBlocks = [...css.matchAll(/^@theme static \{([^}]*)\}/gm)];
    expect(themeBlocks.length, 'exactly one @theme block').toBe(1);
    const body = themeBlocks[0]![1]!;
    for (const shade of SHADES)
      expect(value(body, `--color-brand-${shade}`), `brand-${shade}`).toBe(`var(--site-brand-${shade})`);
    expect(body, 'no hex in the @theme block').not.toMatch(/#[0-9a-f]{3,8}/i);
    for (const site of SITES) expect(css).toContain(`@import '../../../sites/${site}/theme.css';`);
    expect(css).not.toContain('#site/');
  });
});

// A subsite's home page: the first page of its first section (its about page).
function homeFile(dir: string): string {
  const intro = join(
    dir,
    readdirSync(dir)
      .filter((name) => /^\d\d\./.test(name))
      .sort()[0]!
  );
  return join(
    intro,
    readdirSync(intro)
      .filter((name) => name.endsWith('.md'))
      .sort()[0]!
  );
}
const frontmatter = (file: string): string => /^---\n([\s\S]*?)\n---/.exec(readFileSync(file, 'utf8'))?.[1] ?? '';

describe('website-subsites', () => {
  it('names the same sections in the section list, the theme dirs, the content tree and the landing pages', () => {
    expect([...SITES].sort()).toEqual([...SUBSITE_IDS, 'pro'].sort());
    expect(MION_IDS).toEqual(SUBSITE_IDS);
    const contentDirs = readdirSync(CONTENT_DIR).filter((name) => /^\d\d\./.test(name));
    expect(contentDirs.map((name) => name.replace(/^\d\d\./, ''))).toEqual(MION_IDS);
    for (const [i, id] of MION_IDS.entries()) {
      const dir = join(CONTENT_DIR, `0${i + 1}.${id}`);
      const home = homeFile(dir);
      const meta = frontmatter(home);
      expect(subsiteField(id, 'url'), `${id}: section address`).toBe(`https://mion.io/${id}`);
      expect(meta, `${id}: home served at the subsite root`).toMatch(new RegExp(`^path: /${id}$`, 'm'));
      expect(meta, `${id}: home out of the generated tree (subsiteSidebar lists it)`).toMatch(/^navigation: false$/m);
      expect(meta, `${id}: homeTitle is the home page's title`).toContain(`\ntitle: ${subsiteField(id, 'homeTitle')}\n`);
      expect(existsSync(join(dir, 'index.md')), `${id}: a landing index.md would shadow the home page`).toBe(false);
      expect(existsSync(join(dir, '.navigation.yml')), `${id}: navigation title`).toBe(true);
      expect(
        existsSync(join(LAYERS_DIR, 'mion-io/app/pages', id, 'index.vue')),
        `${id}: an app route would shadow the home page`
      ).toBe(false);
      const slug = home
        .slice(dir.length)
        .replace(/\/\d+\./g, '/')
        .replace(/\.md$/, '');
      expect(readFileSync(join(LAYERS_DIR, 'mion-io/public/_redirects'), 'utf8'), `${id}: static redirect`).toMatch(
        new RegExp(`^/${id}${slug}\\s+/${id}\\s+301$`, 'm')
      );
    }
    expect(existsSync(join(CONTENT_DIR, 'index.md')), 'the root landing page').toBe(true);
  });

  it('pins the docs page override to the installed docus version', () => {
    const page = readFileSync(join(SHARED_LAYER, 'app/pages/[[lang]]/[...slug].vue'), 'utf8');
    const copied = page.match(/copied from docus (\d+\.\d+\.\d+)/)?.[1];
    const deps = JSON.parse(readFileSync(join(WEBSITE, '_deps/package.json'), 'utf8')) as {dependencies: Record<string, string>};
    expect(copied, 'the override names the docus version it was copied from').toBeDefined();
    expect(
      copied,
      'docus was bumped: re-diff the shared layer copy of app/pages/[[lang]]/[...slug].vue against the new upstream file'
    ).toBe(deps.dependencies.docus);
  });
});

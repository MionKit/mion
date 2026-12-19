// check-static.mjs — post-build gate for the docs site: serve the PRERENDERED
// artifact (<site>/.output/public) and prove it is not hollow.
//
// Every content page must have prerendered, and every benchmark component on it must
// have the data it fetches at runtime:
//
//   `::bench-table` (the runtypes benchmark pages) fetches /bench-data/<bench>/*.json on mount and shows a
//     "not generated yet" notice when it is missing, so a dead benchmark stage ships empty pages on a green build.
//     The table only appears after hydration, so the gate replays the fetch over HTTP: shell in the HTML,
//     index.json cells renderable (BenchTable's own cell logic), one hover-panel detail file per section.
//   `:server-bench-bars` (the rpc benchmark pages) fetches /bench-data/<bench>/index.json
//     the same way: the component's shell is in the HTML and the dataset (or each
//     named section of it) has rows.
//   `:home-bench-table` (the root landing, the about pages, the benchmarks page) reads a
//     server dataset (checked like a chart's, rows present) and/or the validation one
//     (checked like a ::bench-table's, cells renderable), and its shell must be in the HTML.
//
// The /runtypes/playground page is checked the same way. It is a Nuxt route rather
// than a content page, and its engine is fetched at runtime from /playground-app/, so
// the prerendered HTML carries only the client-only shell. An asset that is missing or
// staged under a name the loader does not ask for ships a page that renders, then 404s
// on its own engine and can never run anything (exactly what the ts-runtypes to mion
// rename did to it). The names live in scripts/website/playground-assets.mjs.
//
// Every page also proves its PICTURES shipped: every same-origin <img> must answer from
// the artifact. Nuxt Image routes markdown pictures and <nuxt-img> through its
// transformer (/_ipx/...), and the prerender only materialises those files when the
// transformer works, so a broken one ships pages with broken pictures while the build
// stays green. That happened: the site pinned an @nuxt/image whose sharp had no usable
// binary in the container.
//
// No code sample may carry the `// <example file>` line `nuxt dev` adds for writers: one in the build means a
// sample was parsed in dev mode (a dev-filled parse cache, once).
//
// Usage:  node scripts/website/check-static.mjs [publicDir]
//         pnpm miondevx website check --static
// Runs automatically as the last stage of `pnpm miondevx website build` (generate).

import {existsSync, readdirSync, readFileSync} from 'node:fs';
import {join, relative} from 'node:path';
import {loadEnv, REPO_ROOT} from '../lib/env.mjs';
import {die, note, reportCliError, warn} from '../lib/proc.mjs';
import {createStaticServer, hasBuild} from './serve.mjs';
import {loadSite, publicRoot} from './site-config.mjs';
import {columnProblems} from './bench-data/columns.mjs';
import {PLAYGROUND_ASSETS, playgroundAssetUrl} from './playground-assets.mjs';

// ── page discovery ───────────────────────────────────────────────────────────

// Nuxt Content drops the numeric ordering prefix from every path segment.
const routeSegment = (name) => name.replace(/^\d+\./, '').replace(/\.md$/, '');

/** The route of a content file: `index.md` is the landing page of its dir (`/` at the
 *  root; a subsite home is its about page, a docs page); every other file/dir contributes one
 *  prefix-stripped segment. */
function routeOf(source) {
  const segments = source.split('/').map(routeSegment);
  if (segments[segments.length - 1] === 'index') segments.pop();
  return `/${segments.join('/')}`;
}

/** The route the site serves a page at: a frontmatter `path:` (the subsite homes, served at
 *  `/<id>`) overrides the file-derived one, as it does for Nuxt Content. */
export function pageRoute(source, markdown) {
  const frontmatter = /^---\n([\s\S]*?)\n---/.exec(markdown)?.[1] ?? '';
  return /^path: (\S+)$/m.exec(frontmatter)?.[1] ?? routeOf(source);
}

// The `::bench-table{bench="x" metric="y"}` components on one page, in order.
function benchTables(markdown) {
  const tables = [];
  for (const match of markdown.matchAll(/^::bench-table\{([^}]*)\}/gm)) {
    const props = {};
    for (const attr of match[1].matchAll(/([\w-]+)="([^"]*)"/g)) props[attr[1]] = attr[2];
    tables.push(props);
  }
  return tables;
}

/** Every .md page in the content tree, as {source, route, tables, charts, serverTables}. */
function allPages(contentRoot) {
  const pages = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir, {withFileTypes: true}).sort((a, b) => a.name.localeCompare(b.name))) {
      const full = join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(full);
        continue;
      }
      if (!entry.name.endsWith('.md')) continue;
      const source = relative(contentRoot, full);
      const markdown = readFileSync(full, 'utf8');
      // `:server-bench-bars{bench="x" metric="y" section="z"}` — inline MDC, either
      // quote style. It fetches /bench-data/<bench>/index.json at runtime, so the
      // datasets it names are what this gate has to prove actually shipped.
      const charts = [...markdown.matchAll(/:server-bench-bars\{([^}]*)\}/g)].map((match) => ({
        bench: /bench=['"]([^'"]+)['"]/.exec(match[1])?.[1],
        metric: /metric=['"]([^'"]+)['"]/.exec(match[1])?.[1],
        section: /section=['"]([^'"]+)['"]/.exec(match[1])?.[1],
      }));
      // `:runtypes-bench-bars{bench="x" metric="a,b"}` — inline MDC. It draws the
      // dataset's summary rows as bars, one chart per named metric, so the metrics it
      // names are what this gate proves rather than the table's own selection.
      const barCharts = [...markdown.matchAll(/:runtypes-bench-bars\{([^}]*)\}/g)].map((match) => ({
        bench: /bench=['"]([^'"]+)['"]/.exec(match[1])?.[1],
        metric: /metric=['"]([^'"]+)['"]/.exec(match[1])?.[1],
      }));
      // `:home-bench-table{servers="x" validation="y"}`: the HTML bars, a server
      // dataset and/or a validation dataset.
      const homeTables = [...markdown.matchAll(/:home-bench-table\{([^}]*)\}/g)].map((match) => ({
        servers: /servers=['"]([^'"]+)['"]/.exec(match[1])?.[1],
        validation: /validation=['"]([^'"]+)['"]/.exec(match[1])?.[1],
      }));
      pages.push({source, route: pageRoute(source, markdown), tables: benchTables(markdown), charts, barCharts, homeTables});
    }
  };
  walk(contentRoot);
  return pages;
}

// ── the cell logic BenchTable renders with (kept in sync with BenchTable.vue) ──

/** A bench whose metrics carry a client-derived round-trip renders ONE stacked
 *  "verdict" block instead of one block per metric (the serialization pages). */
const isVerdict = (index) => (index.metrics ?? []).some((metric) => metric.derived === 'roundtrip');

/** Metric keys a page paints cells for: the derived round-trip on a verdict bench,
 *  the `metric` prop when the page pins one, else every metric in the index. */
function displayedMetrics(index, props) {
  const metrics = index.metrics ?? [];
  if (isVerdict(index)) return metrics.filter((metric) => metric.derived === 'roundtrip');
  if (props.metric) return metrics.filter((metric) => metric.key === props.metric);
  return metrics;
}

/** True when this competitor's cell shows a number rather than `n-a` / `FAIL` / `—`.
 *  Round-trip is DERIVED client-side from encode + decode, so it needs both. */
function rendersValue(perMetric, metricKey, metric) {
  if (!perMetric) return false;
  if (metric?.derived === 'roundtrip') {
    const encode = perMetric.encdec?.valid;
    const decode = perMetric.encdec?.invalid;
    return typeof encode === 'number' && encode > 0 && typeof decode === 'number' && decode > 0;
  }
  const result = perMetric[metricKey];
  if (!result || result.status === 'fail' || result.status === 'not-supported') return false;
  return (typeof result.valid === 'number' && result.valid >= 0) || (typeof result.invalid === 'number' && result.invalid > 0);
}

// ── HTTP helpers (against our own static server) ──────────────────────────────

async function get(base, path) {
  try {
    const res = await fetch(`${base}${path}`);
    return {ok: res.ok, status: res.status, body: res.ok ? await res.text() : ''};
  } catch (err) {
    return {ok: false, status: 0, body: '', error: err.message};
  }
}

// HEAD, not GET: the biggest playground asset is ~8 MiB of gzipped wasm and only its
// status matters here.
async function head(base, path) {
  try {
    const res = await fetch(`${base}${path}`, {method: 'HEAD'});
    return {ok: res.ok, status: res.status};
  } catch (err) {
    return {ok: false, status: 0, error: err.message};
  }
}

async function getJson(base, path) {
  const res = await get(base, path);
  if (!res.ok) return {ok: false, status: res.status, reason: res.error ? `request failed (${res.error})` : `HTTP ${res.status}`};
  try {
    return {ok: true, data: JSON.parse(res.body)};
  } catch {
    return {ok: false, status: res.status, reason: 'response is not valid JSON'};
  }
}

// ── the checks ───────────────────────────────────────────────────────────────

const pass = (msg) => console.log(`  PASS  ${msg}`);
const fail = (msg) => (console.error(`  FAIL  ${msg}`), 1);

// ── images: every picture a page references must ship with the build ─────────

/** The same-origin image URLs a prerendered page references: every `<img src>` plus
 *  every `srcset` candidate, deduplicated, in document order. External and inline
 *  (`data:`) sources are not the build's to ship, so they are left out. */
export function imageSources(html) {
  const sources = new Set();
  const add = (url) => {
    const clean = url.replace(/&amp;/g, '&').trim();
    if (clean.startsWith('/') && !clean.startsWith('//')) sources.add(clean);
  };
  for (const tag of html.matchAll(/<img\b[^>]*>/gi)) {
    const src = /\ssrc=["']([^"']+)["']/i.exec(tag[0])?.[1];
    if (src) add(src);
    const srcset = /\ssrcset=["']([^"']+)["']/i.exec(tag[0])?.[1];
    if (srcset) for (const candidate of srcset.split(',')) add(candidate.trim().split(/\s+/)[0] ?? '');
  }
  return [...sources];
}

/** The dev-only lines naming an example file (`// <exampleDir>/x.ts`) left in a page's code samples.
 *  Only `nuxt dev` adds them, so one in the build means a sample was parsed in dev mode. */
export function devPathLines(html, exampleDirs) {
  const lines = new Set();
  for (const match of html.matchAll(/>\/\/ ([^<\s]+)\s*</g)) {
    if (exampleDirs.some((dir) => match[1].startsWith(`${dir}/`))) lines.add(`// ${match[1]}`);
  }
  return [...lines];
}

/** Every picture on the page answers from the artifact. A `/_ipx/` source that 404s
 *  means the transformer never produced the file at prerender time (sharp missing or
 *  broken in the container): the page shows a broken image where the picture was. */
async function checkImages(base, page, html) {
  const sources = imageSources(html);
  if (sources.length === 0) return 0;
  const missing = [];
  for (const src of sources) {
    const res = await get(base, src);
    if (!res.ok) missing.push(`${src} (HTTP ${res.status}${res.error ? `, ${res.error}` : ''})`);
  }
  if (missing.length > 0) {
    const hint = missing.some((entry) => entry.startsWith('/_ipx/')) ? ' - a /_ipx/ source that is missing means Nuxt Image could not transform it at build time (is sharp loadable in the container?)' : '';
    return fail(`${page.route}: ${missing.length} of ${sources.length} picture${sources.length === 1 ? '' : 's'} missing from the build: ${missing.join(', ')}${hint}`);
  }
  pass(`${page.route}: all ${sources.length} picture${sources.length === 1 ? '' : 's'} shipped`);
  return 0;
}

/** The dataset a benchmark component fetches: present, well-formed and actually
 *  populated. `metrics` overrides which metric blocks are proved (the bar charts name
 *  their own, and never the derived round-trip a table would collapse to);
 *  `requireSource` additionally demands every section name a case file that exists. */
async function checkBenchTable(base, page, props, options = {}) {
  const bench = props.bench;
  const indexPath = `/bench-data/${bench}/index.json`;
  const index = await getJson(base, indexPath);
  if (!index.ok) {
    return fail(`${page.route}: ${indexPath} - ${index.reason}. The page renders "Benchmark data not generated yet" (the benchmark stage produced nothing).`);
  }
  const data = index.data;
  const competitors = data.competitors ?? [];
  const sections = data.sections ?? [];
  const cases = sections.flatMap((section) => section.cases ?? []);
  if (competitors.length === 0) return fail(`${page.route}: ${indexPath} has no competitors - the table would render column-less`);
  if (cases.length === 0) return fail(`${page.route}: ${indexPath} has no cases - the table would render empty`);
  // The columns are exactly the dataset's list (columns.mjs): nothing extra, nothing
  // twice, nothing missing. Stale result files once shipped a library twice and two
  // empty form columns on the validation pages.
  const badColumns = columnProblems(bench, competitors, {requireAll: true});
  if (badColumns.length > 0) return badColumns.reduce((count, problem) => count + fail(`${page.route}: ${indexPath} ${problem}`), 0);
  // Each chart links its group's cases on GitHub from the section's `source`, a
  // repo-relative path, so a file that has since moved would ship a link to a 404.
  // A section may carry none: a group whose cases come from more than one file has no
  // single place to point at (typecost merges the two DATETIME groups, one per suite).
  // A group that MOVED cannot slip through as an absent link either, because the
  // generator's resolver throws rather than emitting nothing.
  if (options.requireSource) {
    const named = sections.filter((section) => section.source);
    const broken = named.filter((section) => !existsSync(join(REPO_ROOT, section.source)));
    if (broken.length > 0)
      return broken.reduce((count, section) => count + fail(`${page.route}: ${indexPath} section '${section.key}' names a case file that is gone: ${section.source}`), 0);
    pass(`${page.route}: ${indexPath} ${named.length}/${sections.length} sections link a case file that exists`);
  }

  const metrics = options.metrics ? options.metrics(data) : displayedMetrics(data, props);
  if (metrics.length === 0) {
    const known = (data.metrics ?? []).map((metric) => metric.key).join(', ') || 'none';
    return fail(`${page.route}: metric="${props.metric ?? ''}" is not in ${indexPath} (has: ${known})`);
  }
  pass(`${page.route}: ${indexPath} (${competitors.length} competitors, ${sections.length} sections, ${cases.length} cases)`);

  let failures = 0;
  for (const metric of metrics) {
    // Every section must paint at least one real number. A section of pure `n-a`
    // is the "table rendered but says nothing" failure the deploy has to catch.
    const empty = [];
    let filled = 0;
    for (const section of sections) {
      const rendered = (section.cases ?? []).filter((kase) => competitors.some((comp) => rendersValue(kase.results?.[comp], metric.key, metric)));
      filled += rendered.length;
      if (rendered.length === 0) empty.push(section.key);
    }
    if (empty.length > 0) {
      failures += fail(`${page.route}: metric '${metric.key}' renders n-a for every case in section${empty.length === 1 ? '' : 's'} ${empty.join(', ')}`);
      continue;
    }
    // And every column paints at least one number, unless every case says the library
    // declines the metric on purpose (status "not-supported": zod has no is-valid path).
    // A column with no data at all is a competitor whose run produced nothing, not a
    // comparison; it once shipped as n-a all the way down.
    const declined = (comp) => cases.every((kase) => kase.results?.[comp]?.[metric.key]?.status === 'not-supported');
    const emptyColumns = competitors.filter((comp) => !declined(comp) && !cases.some((kase) => rendersValue(kase.results?.[comp], metric.key, metric)));
    if (emptyColumns.length > 0) {
      failures += fail(`${page.route}: metric '${metric.key}' renders n-a in every case for column${emptyColumns.length === 1 ? '' : 's'} ${emptyColumns.join(', ')}`);
      continue;
    }
    pass(`${page.route}: metric '${metric.key}' renders values in ${filled}/${cases.length} cases, all ${sections.length} sections covered`);
  }

  // The hover panel lazy-fetches <case>.json per row; sample the first case of each
  // section. Pages that disable the panel (show-code="false") never fetch them.
  if ((props['show-code'] ?? props.showCode) === 'false') return failures;
  let detailFailures = 0;
  for (const section of sections) {
    const first = (section.cases ?? [])[0];
    if (!first) continue;
    const detail = await getJson(base, `/bench-data/${bench}/${first.key}.json`);
    if (!detail.ok) {
      detailFailures += fail(`${page.route}: /bench-data/${bench}/${first.key}.json - ${detail.reason} (the row's hover panel would error)`);
      continue;
    }
    if (!Array.isArray(detail.data.competitors)) detailFailures += fail(`${page.route}: /bench-data/${bench}/${first.key}.json has no competitors array`);
  }
  if (detailFailures === 0) pass(`${page.route}: hover-panel detail present for all ${sections.length} sections`);
  return failures + detailFailures;
}

/** A row without its rounds would print a median nobody can check, and its spread would silently disappear. */
export function roundsProblem(rows, meta) {
  const bad = rows.filter((row) => !Number.isFinite(row.requests));
  if (bad.length > 0) return `${bad.map((row) => row.app).join(', ')} without a requests number`;
  // meta.rounds is the fastest row's, so the rows are checked against each other too.
  const counts = [...new Set(rows.map((row) => row.rounds?.length ?? 0))];
  if (counts.length > 1) return `rows ran different round counts (${counts.join(', ')}) - mixed runs`;
  const rounds = meta?.rounds ?? 0;
  if (rounds < 2) return null;
  const short = rows.filter((row) => row.rounds?.length !== rounds || !Number.isFinite(row.spread));
  return short.length > 0 ? `${short.map((row) => row.app).join(', ')} without ${rounds} rounds and a spread` : null;
}

/** The datasets the charts and server tables fetch, checked once each across the whole site. */
async function checkChartDatasets(base, datasets) {
  let failures = 0;
  for (const [bench, sections] of datasets) {
    const path = `/bench-data/${bench}/index.json`;
    const index = await getJson(base, path);
    if (!index.ok) {
      failures += fail(`${path}: ${index.reason} - every chart and table reading it renders "not generated yet"`);
      continue;
    }
    const data = index.data;
    if (sections.size > 0) {
      // A sectioned dataset (the payload sweep): each named section must exist and
      // carry rows, or that one heading on the page is silently blank.
      const have = new Map((data.sections ?? []).map((section) => [section.key, section]));
      const bad = [...sections].filter((key) => !(have.get(key)?.rows ?? []).length);
      if (bad.length > 0) {
        failures += fail(`${path}: section${bad.length === 1 ? '' : 's'} ${bad.join(', ')} missing or empty (has: ${[...have.keys()].join(', ') || 'none'})`);
        continue;
      }
      const broken = [...have.values()]
        .map((section) => [section.key, roundsProblem(section.rows, section.meta)])
        .filter(([, problem]) => problem);
      if (broken.length > 0) {
        failures += fail(`${path}: ${broken.map(([key, problem]) => `section ${key}: ${problem}`).join('; ')}`);
        continue;
      }
      pass(`${path}: ${have.size} sections, all ${sections.size} referenced ones populated`);
      continue;
    }
    if (!(data.rows ?? []).length) {
      failures += fail(`${path}: no rows - the table and charts would render empty`);
      continue;
    }
    const problem = roundsProblem(data.rows, data.meta);
    if (problem) {
      failures += fail(`${path}: ${problem}`);
      continue;
    }
    pass(`${path}: ${data.rows.length} rows`);
  }
  return failures;
}

// ── the playground: a Nuxt route whose engine is fetched at runtime ──────────

const PLAYGROUND_ROUTE = '/runtypes/playground';

/** The playground page shipped, and every asset its loader fetches answers from the
 *  artifact. `rt-playground-embed` is the wrapper's root class: the heavy stage is
 *  client-only, so that shell is all the prerendered HTML can carry. */
async function checkPlayground(base) {
  const page = await get(base, PLAYGROUND_ROUTE);
  if (!page.ok)
    return fail(`${PLAYGROUND_ROUTE}: HTTP ${page.status}${page.error ? ` (${page.error})` : ''} - the playground page is missing from the build`);
  if (!page.body.includes('rt-playground-embed'))
    return fail(`${PLAYGROUND_ROUTE}: no rt-playground-embed markup in the prerendered HTML - the playground component never made it into the page`);

  let failures = 0;
  for (const asset of PLAYGROUND_ASSETS) {
    const url = playgroundAssetUrl(asset.file);
    const res = await head(base, url);
    if (res.ok) continue;
    const detail = `${url} (HTTP ${res.status}${res.error ? `, ${res.error}` : ''}) - ${asset.what}`;
    if (!asset.required) {
      warn(`${PLAYGROUND_ROUTE}: optional asset missing: ${detail}`);
      continue;
    }
    failures += fail(
      `${PLAYGROUND_ROUTE}: ${detail}. The page renders and then cannot load its engine. build-playground.mjs stages these (needs the Go toolchain + bootstrapped submodule).`
    );
  }
  const required = PLAYGROUND_ASSETS.filter((asset) => asset.required).length;
  if (failures === 0) pass(`${PLAYGROUND_ROUTE}: prerendered with all ${required} required playground assets`);
  return failures;
}

/** Every page prerendered with its pictures and its benchmark components; every
 *  dataset those components read actually shipped with rows in it. */
async function checkSite(base, contentRoot, site) {
  const pages = allPages(contentRoot);
  if (pages.length === 0) die(`check-static: no .md pages under ${contentRoot}`);
  note(`check-static: checking ${pages.length} pages`);
  let failures = 0;
  let charts = 0;
  let tables = 0;
  const datasets = new Map(); // bench -> the sections its chart components ask for

  for (const page of pages) {
    const res = await get(base, page.route);
    if (!res.ok) {
      failures += fail(`${page.route}: HTTP ${res.status}${res.error ? ` (${res.error})` : ''} - page missing from the build (${page.source})`);
      continue;
    }
    // The bars are drawn client-side (ServerBenchBars.vue fetches the dataset on
    // mount), so the prerendered HTML carries the component's shell, class
    // `server-bench-bars`, and not the rows. No shell means the component never made it
    // into the page: an unregistered or renamed component, or an MDC typo.
    const shells = (res.body.match(/class="server-bench-bars"/g) ?? []).length;
    const missingCharts = page.charts.filter((chart) => !chart.bench || !chart.metric);
    if (missingCharts.length > 0 || shells < page.charts.length) {
      failures += fail(`${page.route}: ${page.charts.length} :server-bench-bars in ${page.source}, ${shells} rendered shell${shells === 1 ? '' : 's'}${missingCharts.length ? ', some without bench= or metric=' : ''}`);
      continue;
    }
    // The table is client-rendered, so the prerendered HTML carries the component's
    // shell (and its loading notice), not the rows. A missing shell means the page
    // shipped without the component at all (unregistered / renamed / MDC typo).
    if (page.tables.length > 0 && !res.body.includes('bench-table')) {
      failures += fail(`${page.route}: no bench-table markup in the prerendered HTML (${page.source})`);
      continue;
    }
    // Same story for the runtypes bar charts: client-rendered, so the HTML carries
    // one shell per component and not the bars.
    const barShells = (res.body.match(/class="runtypes-bench-bars"/g) ?? []).length;
    const namelessBars = page.barCharts.filter((chart) => !chart.bench || !chart.metric);
    if (namelessBars.length > 0 || barShells < page.barCharts.length) {
      failures += fail(
        `${page.route}: ${page.barCharts.length} :runtypes-bench-bars in ${page.source}, ${barShells} rendered shell${barShells === 1 ? '' : 's'}${namelessBars.length ? ', some without bench= or metric=' : ''}`
      );
      continue;
    }
    if (page.homeTables.length > 0 && !res.body.includes('home-bench')) {
      failures += fail(`${page.route}: no home-bench-table markup in the prerendered HTML (${page.source})`);
      continue;
    }
    for (const component of page.charts) {
      if (!component.bench) continue;
      if (!datasets.has(component.bench)) datasets.set(component.bench, new Set());
      if (component.section) datasets.get(component.bench).add(component.section);
    }
    // The home summary's server half is a chart-style dataset (rows); its validation
    // half is checked below with the ::bench-table logic on the metric it quotes.
    for (const component of page.homeTables) {
      if (!component.servers && !component.validation) {
        failures += fail(`${page.route}: a :home-bench-table in ${page.source} names no dataset (servers="…" and/or validation="…")`);
        continue;
      }
      if (component.servers && !datasets.has(component.servers)) datasets.set(component.servers, new Set());
      // It never opens a hover panel, so the per-case detail files are not required here.
      if (component.validation) failures += await checkBenchTable(base, page, {bench: component.validation, metric: 'validate', 'show-code': 'false'});
    }
    // The metrics the page names, resolved against the dataset: an unknown key is a
    // chart that would render nothing, and checkBenchTable reports it by name.
    for (const component of page.barCharts) {
      const wanted = component.metric.split(',').map((key) => key.trim());
      failures += await checkBenchTable(base, page, {bench: component.bench, metric: component.metric, 'show-code': 'false'}, {
        requireSource: true,
        // EVERY metric the page names must exist: the component silently draws one
        // chart fewer for a key the dataset does not carry, so a typo would ship.
        metrics: (data) => {
          const known = (data.metrics ?? []).filter((metric) => wanted.includes(metric.key));
          return known.length === wanted.length ? known : [];
        },
      });
    }
    charts += page.charts.length;
    tables += page.tables.length;
    const parts = [];
    if (page.charts.length) parts.push(`${page.charts.length} chart${page.charts.length === 1 ? '' : 's'}`);
    if (page.tables.length) parts.push(`${page.tables.length} bench-table${page.tables.length === 1 ? '' : 's'}`);
    pass(`${page.route}: prerendered${parts.length ? ` with ${parts.join(' + ')}` : ''}`);
    failures += await checkImages(base, page, res.body);
    const pathLines = devPathLines(res.body, site.examples.exampleDirs);
    if (pathLines.length > 0) failures += fail(`${page.route}: code samples carry dev-only example paths: ${pathLines.join(', ')}`);
    for (const props of page.tables) {
      if (!props.bench) {
        failures += fail(`${page.route}: a ::bench-table in ${page.source} has no bench="…" prop`);
        continue;
      }
      failures += await checkBenchTable(base, page, props);
    }
  }

  failures += await checkChartDatasets(base, datasets);
  // Only mion's own site ships the playground page.
  if (site.isMion) failures += await checkPlayground(base);
  return {
    failures,
    summary: `every page prerendered (${pages.length} pages, ${tables} bench-tables, ${charts} charts, ${datasets.size} chart datasets)${site.isMion ? ' and the playground has its engine' : ''}`,
  };
}

export async function main(args) {
  const positional = args.filter((arg) => !arg.startsWith('-'));
  const site = loadSite();
  const contentDir = join(site.siteDir, 'content');
  const root = positional[0] ?? publicRoot(site);
  if (!hasBuild(root)) die(`check-static: no prerendered site at ${root} - run 'pnpm miondevx website build' first.`);
  if (!existsSync(contentDir)) die(`check-static: no content tree at ${contentDir}`);

  const server = createStaticServer(root);
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const base = `http://127.0.0.1:${server.address().port}`;
  note(`check-static: serving ${root}`);

  let result;
  try {
    result = await checkSite(base, contentDir, site);
  } finally {
    // close() alone leaves fetch's keep-alive sockets open, which would hold the
    // process (and the CI step) past the last check.
    server.close();
    server.closeAllConnections();
  }

  if (result.failures > 0) {
    die(`check-static: FAIL - ${result.failures} check${result.failures === 1 ? '' : 's'} failed. The built site would ship pages that render nothing; do NOT deploy it.`);
  }
  note(`check-static: PASS - ${result.summary}`);
}

if (import.meta.main) {
  loadEnv();
  try {
    await main(process.argv.slice(2));
  } catch (err) {
    reportCliError(err);
  }
}

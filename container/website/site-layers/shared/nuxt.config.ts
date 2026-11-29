import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { addPlugin, addServerPlugin, addVitePlugin } from 'nuxt/kit'
import { processCodeImports, processMarkdownImports, exampleWatcherPlugin } from './server/utils/code-import'
import { loadExampleTool } from './server/utils/repo-root'
import { processFunctionCatalog } from './server/utils/function-catalog'
import { layerOrderProblem } from './layer-order'
import { keepServerPrefetch } from './client-tree-shake'

const isDev = process.env.NODE_ENV !== 'production'

// Bind mounts on macOS/VM hosts deliver no fs events into the container: scripts/website/site.mjs sets this to poll.
const usePolling = process.env.CHOKIDAR_USEPOLLING === 'true'

// Everything both sites use: Docus, the look, the section menu, the example tool, benchmark tables, cards, tiles.
// It carries NO site identity (name, address, routes, content): the consuming site sets those.
export default defineNuxtConfig({
  $meta: { name: 'mion-shared' },
  extends: ['docus'],
  css: [
    // Order matters: mion-pages.css overrides rules of shared.css with the same weight.
    fileURLToPath(new URL('./app/assets/css/shared.css', import.meta.url)),
    '@shikijs/twoslash/style-rich.css',
    fileURLToPath(new URL('./app/assets/css/mion-pages.css', import.meta.url)),
  ],
  colorMode: {
    preference: 'dark',
  },
  modules: [
    '@nuxt/content',
    '@nuxt/eslint',
    '@nuxt/image',
    '@nuxt/scripts',
    '@nuxt/ui',
    (_options, nuxt) => {
      const orderProblem = layerOrderProblem(nuxt.options._layers.map((layer) => layer.config.rootDir))
      if (orderProblem) throw new Error(orderProblem)

      // A component calling onServerPrefetch (Nuxt Icon in CSS mode) shifts every later useId id; Nuxt strips the call
      // from the client bundle by default, so the prerendered ids and the browser's differ: a hydration mismatch.
      const treeShake = nuxt.options.optimization.treeShake.composables
      treeShake.client = keepServerPrefetch(treeShake.client)

      // Section links that start with the site's own address become local links (app/utils/subsites.ts).
      const siteUrl = (nuxt.options as { site?: { url?: string } }).site?.url
      const appConfig = nuxt.options.appConfig as { shared?: { origin?: string } }
      appConfig.shared = { origin: siteUrl ?? '', ...appConfig.shared }

      // The example tool's values come from the consuming site's website.config.json.
      const tool = loadExampleTool(nuxt.options.rootDir)
      nuxt.options.runtimeConfig.exampleTool = tool
      nuxt.hook('content:file:beforeParse' as never, ((ctx: { file: { id: string, body: string } }) => {
        const { file } = ctx
        if (!file.id.endsWith('.md')) return
        // markdown-import first: an inlined document may itself contain <code-import> blocks.
        file.body = processMarkdownImports(tool, file.body, isDev)
        file.body = processCodeImports(tool, file.body, isDev)
        file.body = processFunctionCatalog(file.body)
      }) as never)
      if (isDev) {
        addVitePlugin(exampleWatcherPlugin(tool, join(nuxt.options.rootDir, 'content'), usePolling))
        // Drops the dev server's 404 / duplicate `@fs` links to Nuxt's CSS templates (the plugin says why).
        const app = nuxt.options.app
        nuxt.options.runtimeConfig.buildDirFsHref = join(app.baseURL, app.buildAssetsDir, '@fs', nuxt.options.buildDir, '/')
        addServerPlugin(fileURLToPath(new URL('./server/dev/drop-template-css-links.ts', import.meta.url)))
      }

      // `--notes` only: without the env, no review notes code reaches the build.
      if (process.env.MION_WEBSITE_NOTES === '1') {
        addPlugin({ src: fileURLToPath(new URL('./review-notes/plugin.client.ts', import.meta.url)), mode: 'client' })
      }

      // Opt-in benchmark data: scripts/website/site.mjs mounts the site's `benchData` folder and sets this env.
      const benchData = process.env.MION_WEBSITE_BENCH_DATA
      if (benchData) {
        nuxt.options.nitro.publicAssets ||= []
        nuxt.options.nitro.publicAssets.push({ dir: benchData, baseURL: '/bench-data' })
      }
    },
  ],
  content: {
    watch: {
      enabled: isDev,
    },
  },
  vite: {
    server: usePolling ? { watch: { usePolling: true, interval: 300 } } : {},
  },
  nitro: {
    // scripts/website/site.mjs copies /app/.output out of the container.
    output: {
      publicDir: '.output/public',
    },
  },
})

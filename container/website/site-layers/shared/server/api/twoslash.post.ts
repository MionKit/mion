import { createHighlighter } from 'shiki'
import { transformerTwoslash, rendererRich, defaultHoverInfoProcessor } from '@shikijs/twoslash'
// `twoslash` is a transitive dep here; we reach it through `twoslash-vue` (a direct dep)
// which re-exports its own `createTwoslasher`. Functionally identical for non-Vue code.
import { createTwoslasher } from 'twoslash-vue'
import { readFileSync, readdirSync, statSync, existsSync } from 'fs'
import { join, relative, resolve, dirname } from 'path'
import { createRequire } from 'module'
import { pathInsideRoot, resolveInRoots, type ExampleToolContext } from '../utils/repo-root'
import { resolveSubpathImports, subpathImports } from '../utils/subpath-imports'

const nodeRequire = createRequire(import.meta.url)

/**
 * Patterns to match native type signatures that should be filtered out from hover popups.
 * Returns empty string to hide the popup for these native types.
 */
const NATIVE_PATTERNS = [
  /^var console:/,
  /^var JSON:/,
  /^var Math:/,
  /^interface Console\b/,
  /^interface JSON\b/,
  /^interface Math\b/,
  /^interface Array\b/,
  /^interface Object\b/,
  /^interface String\b/,
  /^interface Number\b/,
  /^interface Boolean\b/,
  /^interface Date\b/,
  /^interface RegExp\b/,
  /^interface Error\b/,
  /^interface Promise\b/,
  /^interface Map\b/,
  /^interface Set\b/,
  /^namespace console\b/,
  /^namespace JSON\b/,
  /^namespace Math\b/,
  /^module "console"/,
  /^module "fs"/,
  /^module "path"/,
  /^module "http"/,
  /^module "https"/,
  /^module "url"/,
  /^module "util"/,
  /^module "events"/,
  /^module "stream"/,
  /^module "buffer"/,
  /^module "crypto"/,
  /^module "os"/,
  /^module "child_process"/,
  /^module "cluster"/,
  /^module "dgram"/,
  /^module "dns"/,
  /^module "net"/,
  /^module "readline"/,
  /^module "repl"/,
  /^module "tls"/,
  /^module "tty"/,
  /^module "v8"/,
  /^module "vm"/,
  /^module "zlib"/,
]

/**
 * Custom hover info processor that filters out native types
 */
function filterNativeHoverInfo(info: string): string {
  // First apply the default processing
  const processed = defaultHoverInfoProcessor(info)

  // Check if this matches any native patterns
  for (const pattern of NATIVE_PATTERNS) {
    if (pattern.test(info) || pattern.test(processed)) {
      return '' // Return empty to hide the popup
    }
  }

  // Check for console.* method signatures
  if (info.includes('Console.') || info.includes('console.')) {
    return ''
  }

  return processed
}

const isDev = import.meta.dev

// Cache the highlighter instance
let highlighterPromise: ReturnType<typeof createHighlighter> | null = null

// Cache for fsMap (loaded once at startup)
let fsMapCache: Map<string, string> | null = null

// Cache for the twoslasher instance: fsMap is read only at create-time,
// so the VFS of package d.ts files must be baked in here, not passed per-call.
let twoslasherInstance: ReturnType<typeof createTwoslasher> | null = null

// Cache for rendered twoslash results (avoids re-rendering on hot reload)
const resultCache = new Map<string, { html: string }>()

function getCacheKey(code: string, path: string | undefined, hoverMode: string | undefined): string {
  return `${path || ''}:${hoverMode || 'default'}:${code}`
}

async function getHighlighter() {
  if (!highlighterPromise) {
    highlighterPromise = createHighlighter({
      themes: ['github-dark', 'github-light'],
      langs: ['typescript', 'javascript', 'ts', 'js'],
    })
  }
  return highlighterPromise
}

/**
 * Recursively find files matching a pattern in a directory
 */
function findFiles(dir: string, pattern: RegExp, files: string[] = []): string[] {
  if (!existsSync(dir)) return files
  const entries = readdirSync(dir)
  for (const entry of entries) {
    const fullPath = join(dir, entry)
    const stat = statSync(fullPath)
    if (stat.isDirectory()) {
      findFiles(fullPath, pattern, files)
    } else if (pattern.test(entry)) {
      files.push(fullPath)
    }
  }
  return files
}

/** Mirrored by declaredTypes() in repo-contracts.test.ts. */
function typesEntry(pkgDir: string): string | undefined {
  const manifestPath = join(pkgDir, 'package.json')
  if (!existsSync(manifestPath)) return undefined
  const manifest = JSON.parse(readFileSync(manifestPath, 'utf-8'))
  const root = manifest.exports?.['.']
  // A `types` object holds conditions: `default` is plain TypeScript's, `scriptc` the native build's.
  const types = typeof root?.types === 'object' ? root.types.default : root?.types
  const declared: unknown = typeof root === 'string' ? root : (types ?? manifest.types)
  if (typeof declared !== 'string' || !declared.endsWith('.d.ts')) return undefined
  return resolve(pkgDir, declared)
}

/** Loads the site's package types, third-party types and example sources into a virtual file system. */
function loadPackageTypes(tool: ExampleToolContext): Map<string, string> {
  if (fsMapCache) return fsMapCache

  const fsMap = new Map<string, string>()

  // TypeScript lib files (lib.es5.d.ts, lib.dom.d.ts, etc.): required for built-in
  // globals like Date, Set, console. The VFS-backed env has no real filesystem
  // access, so we have to load them ourselves at `/lib.<name>.d.ts`.
  // (Avoid ts.getDefaultLibFilePath: under Nitro's ESM bundle it touches __filename
  // and crashes; resolve typescript via createRequire instead.)
  const tsLibDir = dirname(nodeRequire.resolve('typescript'))
  for (const f of readdirSync(tsLibDir)) {
    if (/^lib\..*\.d\.ts$/.test(f) || f === 'lib.d.ts') {
      fsMap.set('/' + f, readFileSync(join(tsLibDir, f), 'utf-8'))
    }
  }

  const repoRoot = tool.repoRoot

  // `name` MUST be the PUBLISHED npm name bare imports resolve against: a wrong one mounts and nothing imports it.
  // The mount ROOT is the dir of the package's own `.` types entry (typesEntry): the dists are not laid out alike.
  // Subpath imports resolve via the sibling `<sub>.d.ts` / `<sub>/index.d.ts` under classic node resolution.
  const packageConfigs = tool.packages

  for (const pkg of packageConfigs) {
    const pkgDir = join(repoRoot, pkg.dir)
    const entry = typesEntry(pkgDir)
    if (!entry) {
      console.warn(`[twoslash] ${pkg.name}: package.json declares no types entry, not mounted`)
      continue
    }
    const pkgDistDir = dirname(entry)
    const imports = subpathImports(pkgDir)
    const dtsFiles = findFiles(pkgDistDir, /\.d\.ts$/)
    if (dtsFiles.length === 0) {
      console.warn(`[twoslash] ${pkg.name}: no .d.ts under ${relative(repoRoot, pkgDistDir)} (not built?), not mounted`)
      continue
    }

    // Synthetic package.json so TS resolves an example's bare import to the entry.
    const entryFile = relative(pkgDistDir, entry)
    fsMap.set(
      `/node_modules/${pkg.name}/package.json`,
      JSON.stringify({ name: pkg.name, types: entryFile, main: entryFile }),
    )

    for (const dtsFile of dtsFiles) {
      const relativePath = relative(pkgDistDir, dtsFile)
      const virtualPath = `/node_modules/${pkg.name}/${relativePath}`

      try {
        let content = readFileSync(dtsFile, 'utf-8')
        // Our .d.ts files import `./types.ts` (tsc keeps the source spelling), but the VFS holds only .d.ts.
        content = content.replace(/(from\s+['"])([^'"]+)\.ts(['"])/g, '$1$2$3')
        fsMap.set(virtualPath, resolveSubpathImports(content, dtsFile, imports))
      } catch (e) {
        console.warn(`Failed to read ${dtsFile}:`, e)
      }
    }
  }

  // Keep the list short: every entry copies a whole .d.ts tree into the VFS. A missing dir (no full install) is skipped.
  const externalDeps = tool.externalDeps
  for (const dep of externalDeps) {
    const depDir = join(repoRoot, 'node_modules', dep)
    if (!existsSync(depDir)) continue
    const depImports = subpathImports(depDir)
    for (const dtsFile of findFiles(depDir, /\.d\.ts$/)) {
      try {
        // Same `.ts` suffix rewrite as the first-party types: a mion package installed from npm keeps the source spelling.
        const content = readFileSync(dtsFile, 'utf-8').replace(/(from\s+['"])([^'"]+)\.ts(['"])/g, '$1$2$3')
        fsMap.set(`/node_modules/${dep}/${relative(depDir, dtsFile)}`, resolveSubpathImports(content, dtsFile, depImports))
      } catch (e) {
        console.warn(`Failed to read ${dtsFile}:`, e)
      }
    }
    const depManifest = join(depDir, 'package.json')
    if (existsSync(depManifest)) fsMap.set(`/node_modules/${dep}/package.json`, readFileSync(depManifest, 'utf-8'))
  }

  // The VFS path mirrors the path inside the example folder, so relative imports between examples (./user.ts) resolve.
  const exampleOwner = new Map<string, string>()
  for (const exampleDir of tool.exampleDirs) {
    const examplesDir = join(repoRoot, exampleDir)
    for (const srcFile of findFiles(examplesDir, /\.ts$/)) {
      const virtualPath = `/${relative(examplesDir, srcFile)}`
      const owner = exampleOwner.get(virtualPath)
      // Two folders share one VFS root: a same-named file would silently type-check against the wrong sibling.
      if (owner) throw new Error(`[twoslash] example folders ${owner} and ${exampleDir} both hold ${virtualPath.slice(1)}: rename one`)
      exampleOwner.set(virtualPath, exampleDir)
      try {
        fsMap.set(virtualPath, readFileSync(srcFile, 'utf-8'))
      } catch (e) {
        console.warn(`Failed to read ${srcFile}:`, e)
      }
    }
  }

  fsMapCache = fsMap
  if (isDev) console.log(`Loaded ${fsMap.size} files for twoslash (d.ts + examples)`)
  return fsMap
}

function readCodeFromPath(tool: ExampleToolContext, path: string): string {
  // Only the site's example folders are served; `..` traversal and absolute paths fail the same check.
  const filePath = resolveInRoots(tool.repoRoot, tool.exampleDirs, path)

  if (!existsSync(filePath)) {
    throw new Error(`File not found: ${path}`)
  }

  const content = readFileSync(filePath, 'utf-8').trimEnd()
  // Dev only: names the file to edit. Never on the built site.
  return isDev ? `// ${path}\n${content}` : content
}

export default defineEventHandler(async (event) => {
  const body = await readBody(event)
  const tool = useRuntimeConfig().exampleTool as ExampleToolContext
  // 'explicit' (the default): only the annotations written in the code render; no
  // hover on every identifier, which read as noise on the docs pages.
  const { code: rawCode, lang = 'ts', path = '', hoverMode = 'explicit' } = body

  // Get code from either direct input or file path
  let code: string
  if (rawCode) {
    code = rawCode
  } else if (path) {
    try {
      code = readCodeFromPath(tool, path)
    } catch (err) {
      throw createError({
        statusCode: 400,
        message: err instanceof Error ? err.message : 'Failed to read file',
      })
    }
  } else {
    throw createError({
      statusCode: 400,
      message: 'Either code or path is required',
    })
  }

  // Use path for relative import resolution (filePath for backwards compat)
  const filePath = path

  // Check cache first to avoid re-rendering on hot reload
  const cacheKey = getCacheKey(code, path, hoverMode)
  const cached = resultCache.get(cacheKey)
  if (cached) {
    if (isDev) console.log(`[twoslash] ${path || 'inline'} (cached)`)
    return cached
  }

  try {
    if (isDev) console.log(`[twoslash] ${path || 'inline'} (${code.length} chars)`)
    const highlighter = await getHighlighter()
    const fsMap = loadPackageTypes(tool)
    if (!twoslasherInstance) {
      twoslasherInstance = createTwoslasher({
        fsMap,
        compilerOptions: {
          // Node module resolution so TS resolves .d.ts files (and subpath
          // exports like @mionjs/run-types/formats) for bare imports
          // out of the VFS. Bundler resolution doesn't resolve .d.ts re-exports.
          target: 99, // ESNext
          module: 99, // ESNext
          moduleResolution: 2, // Node (classic node resolution)
          strict: false,
          esModuleInterop: true,
          skipLibCheck: true,
          noEmit: true,
        },
      })
    }

    // The path inside its example folder is the VFS path; its directory siblings go in so relative imports resolve.
    let extraFiles: Record<string, string> | undefined
    const relativePath = filePath ? pathInsideRoot(tool.repoRoot, tool.exampleDirs, filePath) : undefined
    if (relativePath) {
      const fileDir = relativePath.substring(0, relativePath.lastIndexOf('/'))

      extraFiles = {}
      const prefix = `/${fileDir}/`
      for (const [path, content] of fsMap.entries()) {
        if (path.startsWith(prefix) && !path.endsWith(relativePath)) {
          const fileName = path.substring(prefix.length)
          extraFiles[`./${fileName}`] = content
        }
      }
    }

    // One text processor for hovers and queries alike (the renderer runs it on both);
    // explicit mode removes the hover nodes themselves (filterNode below), so the
    // query boxes keep their type text.
    const hoverInfoProcessor = filterNativeHoverInfo

    let html = highlighter.codeToHtml(code, {
      lang,
      themes: {
        dark: 'github-dark',
        light: 'github-light',
      },
      transformers: [
        transformerTwoslash({
          // Use our own twoslasher so the fsMap of package d.ts files is in the VFS.
          // @shikijs/twoslash's default creates an FS-backed twoslasher (real node_modules).
          twoslasher: twoslasherInstance,
          explicitTrigger: false,
          renderer: rendererRich({
            processHoverInfo: hoverInfoProcessor,
          }),
          twoslashOptions: {
            extraFiles,
            // Enable custom annotation tags like @log, @error, @warn, @annotate
            customTags: ['log', 'error', 'warn', 'annotate'],
            // Explicit mode: drop the hover nodes before rendering, so nothing appears on
            // hover. The queries (^?) still need the type text collected, so hovers are
            // filtered out rather than never collected; completions (^|), errors and the
            // custom tags are their own node types and pass through.
            ...(hoverMode === 'explicit' ? { filterNode: (node: { type: string }) => node.type !== 'hover' } : {}),
          },
        }),
      ],
    })

    // Remove newlines between </span> and <span class="line"> to avoid double line spacing
    // Shiki outputs formatted HTML with newlines for readability, but in <pre> they become visible
    // Keep the empty <span class="line"></span> elements for intentional blank lines in source code
    html = html.replace(/(<\/span>)\n(<span class="line">)/g, '$1$2')

    const result = { html }
    resultCache.set(cacheKey, result)
    return result
  } catch (error) {
    console.error('Twoslash rendering error:', error)
    throw createError({
      statusCode: 500,
      message: error instanceof Error ? error.message : 'Unknown error',
    })
  }
})


// Dev only: Nuxt links each absolute `css` entry again as `<buildAssetsURL>@fs/<path>`, its `buildDir` templates too,
// though their virtual id already links them. Docus' `.nuxt/docus.css` is never written, so that link 404s;
// a written template loads twice, the copy last, over every later stylesheet.
import { join } from 'node:path'

/** Href prefix of the dev server's `@fs` links to files under `buildDir`. */
export function buildDirFsHref(buildAssetsURL: string, buildDir: string): string {
  return join(buildAssetsURL, '@fs', buildDir, '/')
}

export function dropFsCssLinks(html: string, hrefStart: string): string {
  return html.replace(/<link\b[^>]*>/g, (tag) => {
    const href = tag.match(/\bhref="([^"]*)"/)?.[1]
    return href?.startsWith(hrefStart) && /\brel="stylesheet"/.test(tag) ? '' : tag
  })
}

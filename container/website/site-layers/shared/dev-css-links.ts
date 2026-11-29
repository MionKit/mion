// Dev only: Nuxt links each absolute `css` entry a second time as `<buildAssetsURL>@fs/<path>`, its own templates under
// `buildDir` too, though their virtual id already links them. Docus' `.nuxt/docus.css` is never written to disk, so
// that second link answers 404; a template that is written loads twice, the copy last, over every later stylesheet.
import { join } from 'node:path'

/** The href start of every `@fs` link the dev server makes to a file under `buildDir`. */
export function buildDirFsHref(buildAssetsURL: string, buildDir: string): string {
  return join(buildAssetsURL, '@fs', buildDir, '/')
}

/** `html` without its stylesheet `<link>` tags whose href starts with `hrefStart`. */
export function dropFsCssLinks(html: string, hrefStart: string): string {
  return html.replace(/<link\b[^>]*>/g, (tag) => {
    const href = tag.match(/\bhref="([^"]*)"/)?.[1]
    return href?.startsWith(hrefStart) && /\brel="stylesheet"/.test(tag) ? '' : tag
  })
}

// Dev only, registered by nuxt.config.ts: Nuxt links each absolute `css` entry again as `<buildAssetsURL>@fs/<path>`,
// its `buildDir` templates too, though their virtual id already links them. Docus' `.nuxt/docus.css` is never written,
// so that link 404s; a written template loads twice, the copy last, over every later stylesheet.
export function dropFsCssLinks(html: string, hrefStart: string): string {
  return html.replace(/<link\b[^>]*>/g, (tag) => {
    const href = tag.match(/\bhref="([^"]*)"/)?.[1]
    return href?.startsWith(hrefStart) && /\brel="stylesheet"/.test(tag) ? '' : tag
  })
}

export default defineNitroPlugin((nitroApp) => {
  const hrefStart = useRuntimeConfig().buildDirFsHref as string
  nitroApp.hooks.hook('render:html', (html) => {
    html.head = html.head.map((chunk) => dropFsCssLinks(chunk, hrefStart))
  })
})

// Added by the shared layer in dev only (nuxt.config.ts): strips the duplicate links dev-css-links.ts explains.
import { dropFsCssLinks } from '../../dev-css-links'

export default defineNitroPlugin((nitroApp) => {
  const hrefStart = useRuntimeConfig().buildDirFsHref as string
  nitroApp.hooks.hook('render:html', (html) => {
    html.head = html.head.map((chunk) => dropFsCssLinks(chunk, hrefStart))
  })
})

// Registered in dev only by nuxt.config.ts; dev-css-links.ts explains the links it strips.
import { dropFsCssLinks } from '../../dev-css-links'

export default defineNitroPlugin((nitroApp) => {
  const hrefStart = useRuntimeConfig().buildDirFsHref as string
  nitroApp.hooks.hook('render:html', (html) => {
    html.head = html.head.map((chunk) => dropFsCssLinks(chunk, hrefStart))
  })
})

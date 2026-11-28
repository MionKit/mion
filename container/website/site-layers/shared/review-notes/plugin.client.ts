// Added by the shared layer's nuxt.config.ts only when MION_WEBSITE_NOTES=1 (`--notes`): never in a normal build.
import { defineNuxtPlugin } from '#app'
import { mountReviewNotes } from './ui'

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.hook('app:mounted', () => {
    const notes = mountReviewNotes()
    nuxtApp.hook('page:finish', () => setTimeout(notes.refresh, 100))
  })
})

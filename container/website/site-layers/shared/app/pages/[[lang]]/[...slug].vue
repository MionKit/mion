<script setup lang="ts">
// Local override of docus/app/pages/[[lang]]/[...slug].vue, copied from docus 5.15.0
// (packages/devtools/test/website-theme-contracts.test.ts pins that version to
// _deps/package.json, so a docus bump forces a re-diff against upstream). The
// deliberate changes, each marked where it sits:
//   - the docs title template ends with the subsite's name, not always "- mion";
//   - the page carries its subsite (data-site) in its own markup;
//   - a subsite home (its about page) renders without the page header;
//   - no "edit this page / report an issue" footer;
//   - no prev/next cards (and no surround query): the sidebar is the navigation.
// `kebabCase` from scule is replaced by a local key (scule is not a direct dep here), and docus'
// `getLocaleKey` by its one-line body (a docus-internal file, not a public export).
import type { ContentNavigationItem, Collections, DocsCollectionItem } from '@nuxt/content'
import { findPageHeadline } from '@nuxt/content/utils'

definePageMeta({
  layout: 'docs',
})

const route = useRoute()
const { locale, isEnabled } = useDocusI18n()
const navigation = inject<Ref<ContentNavigationItem[]>>('navigation')
const { isOpen } = useAssistant()
const { theme: subsite, subsite: current } = useSubsite()
// A page outside every section ends its title with the site's name.
const titleSuffix = current.value?.title ?? useSiteConfig().name
// A subsite home (its about page, served at the subsite root) is a docs page so it sits
// inside the sidebar, but it brings its own hero: no page header above it (the fourth deliberate change).
const isSubsiteHome = computed(() => page.value?.path === subsite.value.path)

const collectionName = computed(() => isEnabled.value ? `docs_${locale.value.toLowerCase().replace(/-/g, '_')}` : 'docs')
const pageKey = route.path.replace(/[^a-z0-9]+/gi, '-')

// No prev/next cards (the sixth deliberate change): the sidebar is the navigation, so
// the surround query is gone with the component that showed it.
const { data: page } = await useAsyncData(pageKey, () => queryCollection(collectionName.value as keyof Collections).path(route.path).first() as Promise<DocsCollectionItem>)

if (!page.value) {
  throw createError({ statusCode: 404, statusMessage: 'Page not found', fatal: true })
}

const title = page.value.seo?.title || page.value.title
const description = page.value.seo?.description || page.value.description

const headline = ref(findPageHeadline(navigation?.value, page.value?.path))
const breadcrumbs = computed(() => findPageBreadcrumbs(navigation?.value, page.value?.path || ''))

useSeo({
  title,
  description,
  type: 'article',
  modifiedAt: (page.value as unknown as Record<string, unknown>).modifiedAt as string | undefined,
  breadcrumbs,
})
useHead({ titleTemplate: `%s - ${titleSuffix}` })
watch(() => navigation?.value, () => {
  headline.value = findPageHeadline(navigation?.value, page.value?.path) || headline.value
})

defineOgImage('Docs', {
  headline: headline.value,
  title: formatOgTitle(title),
  description: formatOgDescription(title, description),
})

// No "edit this page / report an issue" footer (the fifth deliberate change): the
// site's pages end with their content and the prev/next links.
</script>

<template>
  <!-- data-site on the page markup itself (the third deliberate change): the page
       paints in its subsite's colours from its own DOM, not only from <html>. -->
  <div
    v-if="page"
    :data-site="subsite.id"
    class="site-page"
  >
  <UPage
    :ui="isOpen ? { center: 'lg:col-span-10' } : undefined"
  >
    <UPageHeader
      v-if="!isSubsiteHome"
      :title="page.title"
      :description="page.description"
      :headline="headline"
      :ui="{
        wrapper: 'flex-row items-center flex-wrap justify-between',
      }"
    >
      <template #links>
        <UButton
          v-for="(link, index) in (page as DocsCollectionItem).links"
          :key="index"
          size="sm"
          v-bind="link"
        />

        <LazyDocsPageHeaderLinks hydrate-on-idle />
      </template>
    </UPageHeader>

    <UPageBody>
      <ContentRenderer
        v-if="page"
        :value="page"
      />

    </UPageBody>

    <template
      v-if="!isOpen"
      #right
    >
      <DocsAsideRight
        :page="page"
      />
    </template>
  </UPage>
  </div>
</template>

<!-- Local override of docus/app/components/docs/DocsAsideLeftBody.vue: docus's subsite tree leaves out the
     subsite home, at the subsite root, not in a section (app/utils/subsites.ts → subsiteSidebar). -->
<script setup lang="ts">
import type {ContentNavigationItem} from '@nuxt/content'

const navigation = inject<Ref<ContentNavigationItem[]>>('navigation')
const {sidebar} = useSubsite()
const sections = computed(() => sidebar(navigation?.value))
</script>

<template>
  <UContentNavigation
    highlight
    variant="link"
    :navigation="sections"
  />
</template>

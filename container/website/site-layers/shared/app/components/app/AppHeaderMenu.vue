<!-- Slot a site fills with a same-named file in its layer; phone twin: AppHeaderBodyMenu.vue.
     Renders nothing: an element would add a gap in the bar. -->
<script lang="ts">
import { defineComponent } from 'vue'

// Not an empty <template>: production SSR renders it as no node, the browser as a comment, a hydration mismatch.
// `null` renders a comment on both.
export default defineComponent({ render: () => null })
</script>

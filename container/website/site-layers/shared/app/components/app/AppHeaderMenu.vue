<!-- Slot a site fills with a same-named file in its layer; phone twin: AppHeaderBodyMenu.vue.
     Renders nothing: an element would add a gap in the bar. -->
<script lang="ts">
import { defineComponent } from 'vue'

// A render function, not an empty <template>: in production the server renders that as no node and the browser as
// an empty comment, a hydration mismatch on every page. `null` is an empty comment on both.
export default defineComponent({ render: () => null })
</script>

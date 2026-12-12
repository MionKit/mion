<script setup lang="ts">
/** The badge classes are shared with DiagnosticCatalog. */
const levels = [
  {
    key: 'error',
    label: 'Error',
    text: 'mion could not build the code at all, so there is nothing to ship for it. The build stops there, everywhere, and nothing you write or set turns it off.',
  },
  {
    key: 'runtime',
    label: 'RuntimeError',
    text: "What you wrote is fine, but setup, config, a dependency or a version breaks the built code. Dev mode keeps running; a production build fails so you don't ship it.",
  },
  {
    key: 'dev',
    label: 'DevError',
    text: 'You wrote something mion does not allow. The code is still built so you keep working, but the refused part throws or uses defaults. Dev mode keeps running; a production build fails.',
  },
  {
    key: 'warning',
    label: 'Warning',
    text: 'Expected behaviour you should look at: a property a JSON function skips because it cannot be JSON, a clone that shares a value. It never stops anything.',
  },
  {
    key: 'info',
    label: 'Info',
    text: 'mion works as documented: a method a validator skips, a validator on a type you wrote as any. Hidden unless you set levels to all.',
  },
];
</script>

<template>
  <div class="diag-levels">
    <div v-for="level in levels" :key="level.key" class="diag-levels__card">
      <span :class="['diag-badge', `diag-badge--${level.key}`]">{{ level.label }}</span>
      <p>{{ level.text }}</p>
    </div>
  </div>
</template>

<style scoped>
.diag-levels {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
  gap: 0.9rem;
  margin: 1rem 0 1.5rem;
}

@media (max-width: 900px) {
  .diag-levels {
    grid-template-columns: 1fr;
  }
}

.diag-levels__card {
  padding: 0.9rem 1rem;
  border: 1px solid var(--ui-border);
  border-radius: 0.6rem;
  background: color-mix(in oklab, var(--ui-bg-elevated) 60%, transparent);
}

.diag-levels__card p {
  margin: 0.55rem 0 0;
  font-size: 0.9rem;
  line-height: 1.55;
  color: var(--ui-text-muted);
}
</style>

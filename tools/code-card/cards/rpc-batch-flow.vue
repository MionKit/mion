<script setup lang="ts">
// End-to-end flow for batch-input-from.ts: client composes, build compiles, one HTTP request, server chains.
const flow = {
  code: [
    "const o = routes.orders.getById('O-1');",
    'const m = inputFrom(o, (x) => x!.userId);',
    'const u = routes.users.getById(m.asArg());',
    'batch([o, u]).call();',
  ],
  id: 'b_7Kq2',
  routes: ['orders.getById', 'users.getById'] as [string, string],
  mapper: '(x) => x!.userId',
  mappedValue: 'o.userId',
  result: '[[order], [user]]',
};
</script>

<template>
  <CardFrame
    subtitle="Compose routes on the client. One HTTP request runs them and chains output on the server."
    badge="@mionjs/client"
    step="0.35s"
  >
    <template #title>One request, <em>server-side chaining</em></template>
    <CardWindow file="batch-flow.ts">
      <CardBatchFlow v-bind="flow" />
    </CardWindow>
  </CardFrame>
</template>

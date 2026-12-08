<script setup lang="ts">
// Matches batch-input-from.ts and getBatchExecutionChain in packages/rpc-router/src/batches.ts. The id is made up.
const batch = {
  code: [
    "const o = routes.orders.getById('O-1');",
    'const m = inputFrom(o, (x) => x!.userId);',
    'const u = routes.users.getById(m.asArg());',
    'batch([o, u]).call();',
  ],
  id: 'b_7Kq2',
  routes: ['orders.getById', 'users.getById'] as [string, string],
  mapping: 'orders → users (arg 0)',
  mapper: '(x) => x!.userId',
  middleware: 'auth',
};
const scenes = [{scene: 'build'}, {scene: 'merge'}];
</script>

<template>
  <CardFrame subtitle="The build compiles the plan and mapper. First request merges routes + middleware once." badge="@mionjs/client">
    <template #title>Batches compile <em>at build time</em></template>
    <CardWindow file="batch.ts">
      <CardLoop v-slot="{item}" :items="scenes" hold="8s" :still="1">
        <CardBatchCompile v-bind="{...batch, ...item}" />
      </CardLoop>
    </CardWindow>
  </CardFrame>
</template>

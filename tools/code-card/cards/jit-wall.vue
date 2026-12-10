<script setup lang="ts">
const jit = {
  label: 'JIT validators, like Zod 4',
  detail: 'build their code while the app runs',
  steps: [
    {label: 'schema object', value: 'z.object({…})'},
    {label: 'string of code', value: '"return …"'},
    {label: 'made into a function', value: 'new Function(…)'},
  ],
  packet: '"…"',
  result: 'not compiled',
  note: 'slow path, or stops working',
};

const runTypes = {
  label: 'RunTypes',
  detail: 'builds its code before the app starts',
  steps: [
    {label: 'TypeScript type', value: 'type User'},
    {label: 'compiled at build time', value: 'createValidateFn<User>()'},
  ],
  packet: 'isUser',
  result: 'native code',
  note: 'compiled into the binary',
};

const stepTitles: [string, string] = [
  'Runtime code strings hit the AOT wall',
  'Build-time TypeScript compiles to native',
];
const scenes: {scene: 'jit' | 'runtypes'}[] = [{scene: 'jit'}, {scene: 'runtypes'}];
</script>

<template>
  <CardFrame
    subtitle="Ahead-of-time TypeScript compilers can't compile code an app builds from strings while it runs."
    footer="Native AOT: scriptc (--target scriptc). JS-runtime targets: Porffor, Perry, Bun."
    badge="@mionjs/run-types"
  >
    <template #title>JIT validators <em>won't be enough</em></template>
    <CardWindow file="compile to a native binary">
      <CardLoop v-slot="{item}" :items="scenes" hold="6s" :still="1">
        <CardJitWall
          :scene="item.scene"
          gate="AOT compiler"
          outcome="In the binary"
          :step-titles="stepTitles"
          :jit="jit"
          :run-types="runTypes"
        />
      </CardLoop>
    </CardWindow>
  </CardFrame>
</template>

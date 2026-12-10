<script setup lang="ts">
const jit = [
  {label: 'schema object', value: 'z.object({…})'},
  {label: 'string of code', value: '"return …"'},
  {label: 'made into a function', value: 'new Function(…)'},
];
const runTypes = [
  {label: 'TypeScript type', value: 'type User'},
  {label: 'compiled at build time', value: 'createValidateFn<User>()'},
];
const stepLabels = ['1 · JIT validators', '2 · RunTypes'] as const;
const scenes = [
  {step: 0, title: 'Runtime code strings hit the AOT wall'},
  {step: 1, title: 'Build-time TypeScript compiles to native'},
] as const;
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
        <CardLanes gate="AOT compiler" outcome="In the binary" :steps="stepLabels" :active-step="item.step" :step-title="item.title">
          <CardLane
            label="JIT validators, like Zod 4"
            detail="build their code while the app runs"
            :steps="jit"
            packet='"…"'
            result="not compiled"
            note="slow path, or stops working"
            stopped
            :state="item.step === 0 ? 'active' : 'settled'"
          />
          <CardLane
            label="RunTypes"
            detail="builds its code before the app starts"
            :steps="runTypes"
            packet="isUser"
            result="native code"
            note="compiled into the binary"
            :state="item.step === 1 ? 'active' : 'wait'"
          />
        </CardLanes>
      </CardLoop>
    </CardWindow>
  </CardFrame>
</template>

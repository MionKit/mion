<script setup lang="ts">
// Illustrates the generated scriptc fast path from typed JSON.parse to single-pass clone and typed JSON.stringify.
const stages = [
  {
    pill: '1 · JSON string',
    title: '1 · Raw JSON string enters the boundary',
    label: 'Input wire payload',
    expr: `'{"id":1,"name":"Ada","createdAt":"..."}'`,
    file: 'app.ts',
    code: [
      'type User = {id: number; name: string; createdAt: Date};',
      'const parseUser = createJsonParseFn<User>();',
      'const encodeUser = createJsonEncoderFn<User>();',
      'const user = parseUser(rawJson);',
    ],
    note: 'One type drives both parse and encode',
  },
  {
    pill: '2 · Typed parse',
    title: '2 · JSON.parse(s) as W_<id> builds a typed wire struct',
    label: 'Typed wire parse',
    expr: 'w = JSON.parse(s) as W_OMOvTMe',
    file: '.mion/types/Nz4X_OMOvTMe.ts',
    code: [
      'let w: unknown;',
      'try { w = JSON.parse(s) as W_OMOvTMe; }',
      'catch (e) { if (!(e instanceof TypeError)) throw e;',
      '  w = JSON.parse(s); // fallback for invalid input',
      '}',
    ],
    note: 'Typed wire struct on valid JSON, same errors on bad JSON',
  },
  {
    pill: '3 · Single-pass build',
    title: '3 · Single-pass const r0: T_<id> = { ... } builds the struct',
    label: 'Typed object clone',
    expr: 'const r0: T_OMOvTMe = {id, name, createdAt}',
    file: '.mion/types/JzPz_OMOvTMe.ts',
    code: [
      'const r0: T_OMOvTMe = {',
      '  id: v.id,',
      '  name: v.name,',
      '  createdAt: new Date(v.createdAt),',
      '};',
    ],
    note: 'No empty {} object or dynamic property mutation',
  },
  {
    pill: '4 · Typed stringify',
    title: '4 · Typed JSON.stringify(w) on W_<id> keeps the fast path',
    label: 'Typed wire stringify',
    expr: 'JSON.stringify(w) // w: W_OMOvTMe',
    file: '.mion/types/tx9T_OMOvTMe.ts',
    code: [
      'const w: W_OMOvTMe = {',
      '  id: v.id, name: v.name,',
      '  createdAt: v.createdAt.toISOString(),',
      '};',
      'return JSON.stringify(w);',
    ],
    note: 'Zero dynamic any fallback on the happy path',
  },
] as const;

const scenes = [{step: 0}, {step: 1}, {step: 2}, {step: 3}] as const;
</script>

<template>
  <CardFrame
    subtitle="Typed wire structs and single-pass object builds keep valid data off dynamic any."
    footer="Emitted by mion compile --target scriptc"
    badge="@mionjs/run-types"
  >
    <template #title>How RunTypes hits the <em>scriptc fast path</em></template>
    <CardWindow file=".mion/types/">
      <CardLoop v-slot="{item}" :items="scenes" hold="5.5s" :still="3">
        <CardScriptcFastPath :step="item.step" :stages="stages" />
      </CardLoop>
    </CardWindow>
  </CardFrame>
</template>

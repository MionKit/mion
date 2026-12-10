<script setup lang="ts">
// Four-step scriptc fast-path scene for CardLoop: shows each pipeline stage and its generated TS.
import {at, highlightSnippet} from './shared.ts';

type FastPathStage = {
  pill: string;
  title: string;
  label: string;
  expr: string;
  file: string;
  code: readonly string[];
  note: string;
};

const props = defineProps<{
  step: 0 | 1 | 2 | 3;
  stages: readonly [FastPathStage, FastPathStage, FastPathStage, FastPathStage];
}>();

if (props.stages.length !== 4)
  throw new Error(`CardScriptcFastPath: needs 4 stages, got ${props.stages.length}`);
if (!Number.isInteger(props.step) || props.step < 0 || props.step >= props.stages.length)
  throw new Error(`CardScriptcFastPath: step ${props.step} is not a stage index`);

for (const [i, stage] of props.stages.entries()) {
  for (const key of ['pill', 'title', 'label', 'expr', 'file', 'note'] as const) {
    if (!stage[key]?.trim()) throw new Error(`CardScriptcFastPath: stage ${i} needs a ${key}`);
  }
  if (stage.code.length < 1 || stage.code.length > 5 || !stage.code.join('').trim())
    throw new Error(`CardScriptcFastPath: stage ${i} code holds 1 to 5 non-empty lines`);
}

const active = props.stages[props.step];
const codeHtml = await highlightSnippet(active.code.join('\n'));
</script>

<template>
  <div class="cc-sfp">
    <div class="cc-sfp-steps">
      <template v-for="(stage, i) in stages" :key="i">
        <i v-if="i > 0">→</i>
        <b :class="{'cc-step-now': i === step, 'cc-step-done': i < step}" data-check="one-line">{{ stage.pill }}</b>
      </template>
    </div>

    <div class="cc-sfp-title" data-cc-at :style="at(0.02)">
      <span data-check="one-line">{{ active.title }}</span>
    </div>

    <div class="cc-sfp-grid">
      <div class="cc-sfp-flow">
        <div
          v-for="(stage, i) in stages"
          :key="i"
          class="cc-sfp-node"
          :class="{'cc-sfp-node-now': i === step, 'cc-sfp-node-done': i < step, 'cc-sfp-node-wait': i > step}"
          :data-cc-at="i === step ? '' : undefined"
          :style="i === step ? at(0.08) : undefined"
        >
          <div class="cc-sfp-node-head">
            <b>{{ i + 1 }}</b>
            <span>{{ stage.label }}</span>
          </div>
          <code data-check="one-line">{{ stage.expr }}</code>
        </div>
      </div>

      <div class="cc-sfp-panel">
        <div class="cc-sfp-code" data-cc-at :style="at(0.18)">
          <span class="cc-sfp-file" data-check="one-line">{{ active.file }}</span>
          <div class="cc-shiki" data-check="no-overflow" v-html="codeHtml"></div>
        </div>
        <div class="cc-sfp-note" :class="{'cc-sfp-ok': step === stages.length - 1}" data-cc-at :style="at(0.42)">
          <code data-check="one-line"><b>✓</b>{{ active.note }}</code>
        </div>
      </div>
    </div>
  </div>
</template>

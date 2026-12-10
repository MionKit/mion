<script setup lang="ts">
// One gate (a compiler, a check) drawn as a wall, which each CardLane passes or is stopped at.
import {provide} from 'vue';
import {GATE_KEY, type Gate, nextStep} from './shared.ts';

const props = withDefaults(
  defineProps<{
    gate: string;
    outcome?: string;
    /** Optional step pills for a CardLoop scene; enables loop timing on child CardLane items. */
    steps?: readonly string[];
    activeStep?: number;
    stepTitle?: string;
  }>(),
  {outcome: '', steps: undefined, activeStep: undefined, stepTitle: ''}
);
defineSlots<{default(): unknown}>();
if (!props.gate.trim()) throw new Error('CardLanes: the gate needs a name');

const loop = props.steps !== undefined;
if (loop) {
  if (props.steps.length < 2 || props.steps.some((label) => !label.trim()))
    throw new Error('CardLanes: steps needs at least 2 non-empty labels');
  if (props.activeStep === undefined || !Number.isInteger(props.activeStep) || props.activeStep < 0 || props.activeStep >= props.steps.length)
    throw new Error(`CardLanes: activeStep ${String(props.activeStep)} is not a step index`);
  if (!props.stepTitle.trim()) throw new Error('CardLanes: loop mode needs a stepTitle');
}

const step = loop ? {'--cc-i': 0} : nextStep();
provide<Gate>(GATE_KEY, {name: props.gate, step, loop});
</script>

<template>
  <div class="cc-lanes-wrap">
    <div v-if="loop && steps" class="cc-lanes-steps">
      <template v-for="(label, i) in steps" :key="i">
        <i v-if="i > 0">→</i>
        <b :class="{'cc-step-now': i === activeStep, 'cc-step-done': i < (activeStep ?? 0)}">{{ label }}</b>
      </template>
      <span data-check="one-line">{{ stepTitle }}</span>
    </div>
    <div class="cc-lanes">
      <i class="cc-wall" :data-cc="loop ? undefined : 'wall'" :style="loop ? undefined : step"></i>
      <div class="cc-lanes-head" :data-cc="loop ? undefined : 'fade'" data-check="apart" :style="loop ? undefined : step">
        <span class="cc-gate-name" data-check="one-line">{{ gate }}</span
        ><span v-if="outcome" class="cc-outcome" data-check="one-line">{{ outcome }}</span>
      </div>
      <slot />
    </div>
  </div>
</template>

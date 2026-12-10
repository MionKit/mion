<script setup lang="ts">
// Two-step CardLoop scene contrasting JIT runtime codegen against RunTypes build-time codegen.
import {at} from './shared.ts';

export type JitLaneSpec = {
  label: string;
  detail: string;
  steps: {label: string; value: string}[];
  packet: string;
  result: string;
  note: string;
};

const props = defineProps<{
  scene: 'jit' | 'runtypes';
  gate: string;
  outcome: string;
  stepTitles: [string, string];
  jit: JitLaneSpec;
  runTypes: JitLaneSpec;
}>();

if (props.scene !== 'jit' && props.scene !== 'runtypes')
  throw new Error(`CardJitWall: scene is jit or runtypes, got "${props.scene}"`);
if (!props.gate.trim()) throw new Error('CardJitWall: the gate needs a name');
if (!props.outcome.trim()) throw new Error('CardJitWall: needs an outcome');
if (props.stepTitles.length !== 2 || props.stepTitles.some((t) => !t.trim()))
  throw new Error('CardJitWall: needs 2 step titles');

for (const [name, lane] of [
  ['jit', props.jit],
  ['runTypes', props.runTypes],
] as const) {
  if (!lane.label.trim() || !lane.result.trim()) throw new Error(`CardJitWall: ${name} needs a label and a result`);
  if (lane.steps.length < 1 || lane.steps.length > 3)
    throw new Error(`CardJitWall: ${name} holds 1 to 3 steps, got ${lane.steps.length}`);
  for (const s of lane.steps) {
    if (!s.label?.trim() || !s.value?.trim())
      throw new Error(`CardJitWall: ${name} every step needs a label and a value`);
  }
  if ([...lane.packet].length > 8)
    throw new Error(`CardJitWall: ${name} packet "${lane.packet}" is over 8 characters`);
}

const isJit = props.scene === 'jit';
</script>

<template>
  <div class="cc-jw">
    <div class="cc-jw-steps">
      <b :class="{'cc-jw-now': isJit, 'cc-jw-done': !isJit}">1 · JIT validators</b>
      <i>→</i>
      <b :class="{'cc-jw-now': !isJit}">2 · RunTypes</b>
      <span data-check="one-line">{{ isJit ? stepTitles[0] : stepTitles[1] }}</span>
    </div>

    <div class="cc-lanes cc-jw-lanes">
      <i class="cc-wall"></i>
      <div class="cc-lanes-head" data-check="apart">
        <span class="cc-gate-name" data-check="one-line">{{ gate }}</span
        ><span class="cc-outcome" data-check="one-line">{{ outcome }}</span>
      </div>

      <!-- Step 1: JIT lane -->
      <div class="cc-lane cc-stopped" :class="{'cc-jw-settled': !isJit}">
        <div class="cc-lane-name" :data-cc-at="isJit ? '' : undefined" :style="isJit ? at(0.02) : undefined">
          <b data-check="one-line">{{ jit.label }}</b><span>{{ jit.detail }}</span>
        </div>
        <div class="cc-lane-path">
          <div class="cc-lane-steps">
            <div
              v-for="(step, i) in jit.steps"
              :key="i"
              class="cc-step"
              :data-cc-at="isJit ? '' : undefined"
              :style="isJit ? at(0.08 + i * 0.1) : undefined"
            >
              <span>{{ step.label }}</span><code data-check="one-line">{{ step.value }}</code>
            </div>
            <div class="cc-lane-track">
              <i
                class="cc-lane-line"
                :data-cc-at="isJit ? 'grow' : undefined"
                :style="isJit ? at(0.38, 0.56) : undefined"
              ></i
              ><span
                v-if="isJit"
                class="cc-packet cc-jw-packet"
                data-cc-at="travel"
                :style="at(0.38, 0.58)"
                ><b>{{ jit.packet }}</b></span
              >
            </div>
          </div>
        </div>
        <div class="cc-gate">
          <i class="cc-gate-hit" :data-cc-at="isJit ? '' : undefined" :style="isJit ? at(0.56) : undefined"></i>
          <b class="cc-stamp" :data-cc-at="isJit ? '' : undefined" :style="isJit ? at(0.58) : undefined">✕</b>
        </div>
        <div class="cc-lane-end" :data-cc-at="isJit ? '' : undefined" :style="isJit ? at(0.66) : undefined">
          <b data-check="one-line">{{ jit.result }}</b><span>{{ jit.note }}</span>
        </div>
      </div>

      <!-- Step 2: RunTypes lane -->
      <div class="cc-lane" :class="{'cc-jw-wait': isJit}">
        <div class="cc-lane-name" :data-cc-at="!isJit ? '' : undefined" :style="!isJit ? at(0.02) : undefined">
          <b data-check="one-line">{{ runTypes.label }}</b><span>{{ runTypes.detail }}</span>
        </div>
        <div class="cc-lane-path">
          <div class="cc-lane-steps">
            <div
              v-for="(step, i) in runTypes.steps"
              :key="i"
              class="cc-step"
              :data-cc-at="!isJit ? '' : undefined"
              :style="!isJit ? at(0.1 + i * 0.12) : undefined"
            >
              <span>{{ step.label }}</span><code data-check="one-line">{{ step.value }}</code>
            </div>
            <div class="cc-lane-track">
              <i
                class="cc-lane-line"
                :data-cc-at="!isJit ? 'grow' : undefined"
                :style="!isJit ? at(0.36, 0.56) : undefined"
              ></i
              ><span
                v-if="!isJit"
                class="cc-packet cc-jw-packet"
                data-cc-at="travel"
                :style="at(0.36, 0.58)"
                ><b>{{ runTypes.packet }}</b></span
              >
            </div>
          </div>
        </div>
        <div class="cc-gate">
          <i class="cc-gate-hit" :data-cc-at="!isJit ? '' : undefined" :style="!isJit ? at(0.56) : undefined"></i>
          <i
            class="cc-gate-pass"
            :data-cc-at="!isJit ? 'grow' : undefined"
            :style="!isJit ? at(0.58, 0.68) : undefined"
          ></i>
        </div>
        <div class="cc-lane-end" :data-cc-at="!isJit ? '' : undefined" :style="!isJit ? at(0.68) : undefined">
          <b data-check="one-line">{{ runTypes.result }}</b><span>{{ runTypes.note }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

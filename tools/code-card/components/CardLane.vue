<script setup lang="ts">
// One lane of CardLanes: its steps enter, a packet runs to the gate, then passes through or bounces off it.
import {inject} from 'vue';
import {at, GATE_KEY, type Gate, nextStep} from './shared.ts';

type Step = {label: string; value: string};
const props = withDefaults(
  defineProps<{
    label: string;
    detail?: string;
    /** 1 to 3 steps before the gate; `value` is code, one line. */
    steps: readonly Step[];
    result: string;
    note?: string;
    /** The packet bounces off the gate and the lane greys out. */
    stopped?: boolean;
    /** What runs to the gate, a few characters. */
    packet?: string;
    /** Loop state when inside a looping CardLanes: active animates this turn, wait dims, settled stays complete. */
    state?: 'active' | 'wait' | 'settled';
  }>(),
  {detail: '', note: '', stopped: false, packet: '●', state: undefined}
);

const gate = inject<Gate | null>(GATE_KEY, null);
if (!gate) throw new Error(`CardLane "${props.label}": put it inside a CardLanes`);
if (!props.label.trim() || !props.result.trim()) throw new Error('CardLane: needs a label and a result');
if (props.steps.length < 1 || props.steps.length > 3)
  throw new Error(`CardLane "${props.label}": holds 1 to 3 steps, got ${props.steps.length}`);
for (const step of props.steps)
  if (!step.label?.trim() || !step.value?.trim()) throw new Error(`CardLane "${props.label}": every step needs a label and a value`);
if ([...props.packet].length > 8) throw new Error(`CardLane "${props.label}": packet "${props.packet}" is over 8 characters`);
if (props.state !== undefined && !gate.loop)
  throw new Error(`CardLane "${props.label}": state is only used inside a looping CardLanes`);

const loop = Boolean(gate.loop);
const active = loop && props.state === 'active';

// Beats in play order (one-shot mode only; loop mode uses --cc-at).
const head = loop ? undefined : nextStep();
const stepBeats = loop ? [] : props.steps.map(() => nextStep());
const run = loop ? undefined : nextStep();
const hit = loop ? undefined : nextStep();
const end = loop ? undefined : nextStep();
</script>

<template>
  <div class="cc-lane" :class="{'cc-stopped': stopped, 'cc-lane-wait': state === 'wait', 'cc-lane-settled': state === 'settled'}">
    <div
      class="cc-lane-name"
      :data-cc="loop ? undefined : 'rise'"
      :data-cc-at="active ? '' : undefined"
      :style="loop ? (active ? at(0.02) : undefined) : head"
    >
      <b data-check="one-line">{{ label }}</b><span v-if="detail">{{ detail }}</span>
    </div>
    <div class="cc-lane-path" :data-cc="!loop && stopped ? 'dim' : undefined" :style="end">
      <div class="cc-lane-steps" :data-cc="!loop && stopped ? 'shake' : undefined" :style="hit">
        <div
          v-for="(step, i) in steps"
          :key="i"
          class="cc-step"
          :data-cc="loop ? undefined : 'pop'"
          :data-cc-at="active ? '' : undefined"
          :style="loop ? (active ? at(0.08 + i * 0.1) : undefined) : stepBeats[i]"
        >
          <span>{{ step.label }}</span><code data-check="one-line">{{ step.value }}</code>
        </div>
        <div class="cc-lane-track">
          <i
            class="cc-lane-line"
            :data-cc="loop ? undefined : 'grow'"
            :data-cc-at="active ? 'grow' : undefined"
            :style="loop ? (active ? at(0.36, 0.56) : undefined) : run"
          ></i
          ><span
            v-if="!loop || active"
            class="cc-packet"
            :data-cc="loop ? undefined : stopped ? 'bounce' : 'travel'"
            :data-cc-at="active ? 'travel' : undefined"
            :style="loop ? at(0.36, 0.58) : run"
            ><b>{{ packet }}</b></span
          >
        </div>
      </div>
    </div>
    <div class="cc-gate">
      <i
        class="cc-gate-hit"
        :data-cc="loop ? undefined : 'hit'"
        :data-cc-at="active ? '' : undefined"
        :style="loop ? (active ? at(0.56) : undefined) : hit"
      ></i>
      <b
        v-if="stopped"
        class="cc-stamp"
        :data-cc="loop ? undefined : 'stamp'"
        :data-cc-at="active ? '' : undefined"
        :style="loop ? (active ? at(0.58) : undefined) : hit"
        >✕</b
      >
      <i
        v-else
        class="cc-gate-pass"
        :data-cc="loop ? undefined : 'grow'"
        :data-cc-at="active ? 'grow' : undefined"
        :style="loop ? (active ? at(0.58, 0.68) : undefined) : hit"
      ></i>
    </div>
    <div
      class="cc-lane-end"
      :data-cc="loop ? undefined : 'pop'"
      :data-cc-at="active ? '' : undefined"
      :style="loop ? (active ? at(0.66) : undefined) : end"
    >
      <b data-check="one-line">{{ result }}</b><span v-if="note">{{ note }}</span>
    </div>
  </div>
</template>

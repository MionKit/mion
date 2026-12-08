<script setup lang="ts">
// Four-step batch flow: client composes -> build compiles plan -> one HTTP request -> server runs & chains.
import {highlightSnippet, nextStep} from './shared.ts';

const props = defineProps<{
  /** Client code composing the batch, 1 to 4 lines. */
  code: string[];
  /** Batch id, up to 8 characters. */
  id: string;
  /** Route names in execution order (2 routes). */
  routes: [string, string];
  /** Inline mapper code copied to the server. */
  mapper: string;
  /** Label for the value fed from route 1 to route 2, e.g. `o.userId`. */
  mappedValue: string;
  /** Single combined result expression, e.g. `[[order], [user]]`. */
  result: string;
}>();

if (props.code.length < 1 || props.code.length > 4)
  throw new Error(`CardBatchFlow: code holds 1 to 4 lines, got ${props.code.length}`);
if (!props.code.join('').trim()) throw new Error('CardBatchFlow: the code is empty');
if (!/^\S{1,8}$/u.test(props.id)) throw new Error(`CardBatchFlow: id "${props.id}" needs 1 to 8 characters, no spaces`);
if (props.routes.length !== 2 || props.routes.some((route) => !route.trim()))
  throw new Error('CardBatchFlow: needs 2 route names');
for (const key of ['mapper', 'mappedValue', 'result'] as const)
  if (!props[key].trim()) throw new Error(`CardBatchFlow: needs a ${key}`);

const s1 = nextStep();
const s1Arrow = nextStep();
const s2 = nextStep();
const s3 = nextStep();
const s3Arrow = nextStep();
const s4 = nextStep();
const s4Out = nextStep();

const [codeHtml, mapperHtml] = await Promise.all([
  highlightSnippet(props.code.join('\n')),
  highlightSnippet(props.mapper),
]);
</script>

<template>
  <div class="cc-bf">
    <div class="cc-bf-row">
      <div class="cc-bf-card" data-cc="rise" :style="s1">
        <div class="cc-bf-head"><b>1</b><span>Client composes routes + mapper</span></div>
        <div class="cc-shiki" data-check="no-overflow" v-html="codeHtml"></div>
      </div>

      <div class="cc-bf-arrow" data-cc="fade" :style="s1Arrow">
        <span>build</span>
        <div class="cc-bf-line" data-cc="grow" :style="s1Arrow"></div>
      </div>

      <div class="cc-bf-card cc-bf-accent" data-cc="rise" :style="s2">
        <div class="cc-bf-head"><b>2</b><span>Build compiles plan</span><i class="cc-bf-id">{{ id }}</i></div>
        <div class="cc-bf-plan">
          <code data-check="one-line">{{ routes[0] }} → map → {{ routes[1] }}</code>
          <div class="cc-shiki cc-bf-inline" data-check="no-overflow" v-html="mapperHtml"></div>
        </div>
      </div>
    </div>

    <div class="cc-bf-row">
      <div class="cc-bf-card" data-cc="rise" :style="s3">
        <div class="cc-bf-head"><b>3</b><span>One HTTP request</span></div>
        <code class="cc-bf-req" data-check="one-line">POST /mion-batch?id={{ id }}</code>
        <span class="cc-bf-note">sends only the batch id + route inputs</span>
      </div>

      <div class="cc-bf-arrow" data-cc="fade" :style="s3Arrow">
        <span>id only</span>
        <div class="cc-bf-line" data-cc="grow" :style="s3Arrow"></div>
      </div>

      <div class="cc-bf-card cc-bf-ok" data-cc="rise" :style="s4">
        <div class="cc-bf-head"><b>4</b><span>Server runs routes &amp; chains output</span></div>
        <div class="cc-bf-exec">
          <code data-check="one-line">{{ routes[0] }}</code>
          <em>→</em>
          <b class="cc-bf-pill">{{ mappedValue }}</b>
          <em>→</em>
          <code data-check="one-line">{{ routes[1] }}</code>
        </div>
        <div class="cc-bf-out" data-cc="pop" :style="s4Out">
          <code data-check="one-line"><b>✓</b>{{ result }}</code>
          <span>one round trip</span>
        </div>
      </div>
    </div>
  </div>
</template>

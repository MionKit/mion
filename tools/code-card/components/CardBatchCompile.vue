<script setup lang="ts">
// Two scenes of batch compilation for a CardLoop:
// `build` compiles the plan + copies the inline mapper into the server;
// `merge` merges routes + middleware into one cached execution chain on first request (getBatchExecutionChain).
import {at, highlightSnippet} from './shared.ts';

const props = defineProps<{
  scene: 'build' | 'merge';
  /** The client code holding the batch, 1 to 4 lines. */
  code: string[];
  /** The batch id, up to 8 characters. */
  id: string;
  /** The batch's routes, in run order. */
  routes: string[];
  /** Human-readable mapping summary, e.g. `orders → users (arg 0)`. */
  mapping: string;
  /** The inline inputFrom mapper the build copies, one line of code. */
  mapper: string;
  /** Shared middleware name deduplicated when the chain merges, e.g. `auth`. */
  middleware: string;
}>();

if (props.scene !== 'build' && props.scene !== 'merge')
  throw new Error(`CardBatchCompile: scene is build or merge, got "${props.scene}"`);
if (props.code.length < 1 || props.code.length > 4)
  throw new Error(`CardBatchCompile: code holds 1 to 4 lines, got ${props.code.length}`);
if (!props.code.join('').trim()) throw new Error('CardBatchCompile: the code is empty');
if (!/^\S{1,8}$/u.test(props.id)) throw new Error(`CardBatchCompile: id "${props.id}" needs 1 to 8 characters, no spaces`);
if (!props.routes.length || props.routes.some((route) => !route.trim()))
  throw new Error('CardBatchCompile: needs routes, each with a name');
for (const key of ['mapping', 'mapper', 'middleware'] as const)
  if (!props[key].trim()) throw new Error(`CardBatchCompile: needs a ${key}`);

const build = props.scene === 'build';
const [codeHtml, mapperHtml] = await Promise.all([
  highlightSnippet(props.code.join('\n')),
  highlightSnippet(props.mapper),
]);
</script>

<template>
  <div class="cc-bc">
    <div class="cc-bc-steps">
      <b :class="{'cc-bc-now': build}">1 · Build time</b><i>→</i><b :class="{'cc-bc-now': !build}">2 · First request</b
      ><span>{{ build ? 'compiles the plan and copies the mapper' : 'merges routes + middleware once per id' }}</span>
    </div>
    <div class="cc-bc-cols">
      <span>{{ build ? 'client code' : 'route chains' }}</span
      ><span>{{ build ? 'server build' : 'cached chain' }}</span>
    </div>

    <div v-if="build" class="cc-bc-row">
      <div class="cc-bc-box cc-bc-code" data-cc-at :style="at(0.04)">
        <div class="cc-shiki" data-check="no-overflow" v-html="codeHtml"></div>
        <b class="cc-bc-id" data-cc-at :style="at(0.16)">id {{ id }}</b>
      </div>
      <div class="cc-bc-wire">
        <span class="cc-bc-say" data-cc-at :style="at(0.24)">plan + mapper</span>
        <div class="cc-bc-track">
          <i class="cc-bc-line" data-cc-at="grow" :style="at(0.24, 0.38)"></i
          ><span class="cc-bc-packet" data-cc-at="travel" :style="at(0.24, 0.4)"><b>{{ id }}</b></span>
        </div>
      </div>
      <div class="cc-bc-side">
        <div class="cc-bc-box cc-bc-table">
          <span class="cc-bc-head">compiled batch plan</span>
          <div class="cc-bc-entry" data-cc-at :style="at(0.42)">
            <b>{{ id }}</b><code data-check="one-line">{{ routes.join(' → ') }}</code>
          </div>
          <div class="cc-bc-entry" data-cc-at :style="at(0.54)">
            <span>map</span><code data-check="one-line">{{ mapping }}</code>
          </div>
        </div>
        <div class="cc-bc-box cc-bc-mapper" data-cc-at :style="at(0.66)">
          <span class="cc-bc-head">copied to server · rpc/pf/</span>
          <div class="cc-shiki" data-check="no-overflow" v-html="mapperHtml"></div>
        </div>
      </div>
    </div>

    <div v-else class="cc-bc-row">
      <div class="cc-bc-side">
        <div v-for="(route, i) in routes" :key="route" class="cc-bc-box" data-cc-at :style="at(0.04 + i * 0.1)">
          <div class="cc-bc-chain">
            <i class="cc-bc-mw">{{ middleware }}</i
            ><em>→</em><code data-check="one-line">{{ route }}</code>
          </div>
          <span>separate route chain</span>
        </div>
      </div>
      <div class="cc-bc-wire">
        <span class="cc-bc-say" data-cc-at :style="at(0.24)">merges once</span>
        <div class="cc-bc-track">
          <i class="cc-bc-line" data-cc-at="grow" :style="at(0.24, 0.38)"></i
          ><span class="cc-bc-packet" data-cc-at="travel" :style="at(0.24, 0.4)"><b>{{ id }}</b></span>
        </div>
      </div>
      <div class="cc-bc-side">
        <div class="cc-bc-box cc-bc-table" data-cc-at :style="at(0.42)">
          <span class="cc-bc-head">one execution chain · {{ id }}</span>
          <div class="cc-bc-merged">
            <i class="cc-bc-mw" data-cc-at :style="at(0.48)">{{ middleware }}</i>
            <template v-for="(route, i) in routes" :key="route">
              <em data-cc-at :style="at(0.54 + i * 0.14)">→</em>
              <code data-check="one-line" data-cc-at :style="at(0.54 + i * 0.14)">{{ route }}</code>
              <template v-if="i === 0 && routes.length > 1">
                <em data-cc-at :style="at(0.62)">→</em>
                <b class="cc-bc-map-pill" data-cc-at :style="at(0.62)">map</b>
              </template>
            </template>
          </div>
          <span data-cc-at :style="at(0.72)">middleware runs once, mapper inline</span>
        </div>
        <div class="cc-bc-box cc-bc-ok" data-cc-at :style="at(0.78)">
          <code data-check="one-line"><b>✓</b>cached for {{ id }}</code>
          <span>reused on every call</span>
        </div>
      </div>
    </div>
  </div>
</template>

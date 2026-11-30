<script lang="ts">
export type Pose = 'wave' | 'carry' | 'peek' | 'cart' | 'search' | 'pet'
</script>

<script setup lang="ts">
// Kadrik, the mascot: a fixed pose next to a hint or in an empty state. No idle motion on purpose.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useSettings } from '@/stores/settings'

const props = withDefaults(defineProps<{ pose: Pose; size?: 'sm' | 'md' | 'lg'; flip?: boolean }>(), { size: 'md' })
const settings = useSettings()

const art = import.meta.glob<string>('@/assets/kadrik/*.svg', { query: '?raw', import: 'default', eager: true })
const svg = (p: Pose) => art[`/src/assets/kadrik/${p}.svg`] ?? ''
const width = { sm: 56, md: 72, lg: 96 }

const el = ref<HTMLElement>()
const petting = ref(false)
const shown = computed(() => (petting.value ? 'pet' : props.pose))
const OUT = 'cubic-bezier(.23,1,.32,1)'
// the global reduced-motion CSS rule does not stop element.animate()
const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches

function squash() {
  if (still()) return
  el.value?.animate([
    { transform: 'scale(1.09, .91)' },
    { transform: 'scale(.97, 1.03)' },
    { transform: 'none' },
  ], { duration: 280, easing: OUT })
}

// also replays when the setting is switched back on: that is a fresh appearance too
watch(el, (e) => {
  if (!e || still()) return
  e.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 200, easing: OUT })
  squash()
})
watch(() => props.pose, squash)

let last = 0
let timer: ReturnType<typeof setTimeout> | undefined
function pet() {
  if (Date.now() - last < 3000) return
  last = Date.now()
  petting.value = true
  if (!still()) el.value?.animate([
    { transform: 'rotate(0)' }, { transform: 'rotate(4deg)' }, { transform: 'rotate(-4deg)' }, { transform: 'rotate(0)' },
  ], { duration: 320, easing: 'ease-in-out' })
  timer = setTimeout(() => (petting.value = false), 1200)
}
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div v-if="settings.kadrik" ref="el" aria-hidden="true" class="kadrik shrink-0 select-none" :style="{ width: `${width[size]}px` }" @click="pet">
    <div :class="{ '-scale-x-100': flip }" v-html="svg(shown)" />
  </div>
</template>

<style scoped>
.kadrik { transform-origin: 50% 100%; }
.kadrik :deep(svg) { display: block; width: 100%; height: auto; overflow: visible; }
</style>

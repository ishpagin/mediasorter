<script setup lang="ts">
// A hint said by Kadrik: him plus a bubble. With Kadrik off it is just a muted paragraph.
import Kadrik, { type Pose } from '@/components/Kadrik.vue'
import { useSettings } from '@/stores/settings'

withDefaults(defineProps<{ pose: Pose; side?: 'left' | 'right' }>(), { side: 'left' })
const settings = useSettings()
</script>

<template>
  <div v-if="settings.kadrik" class="flex items-end gap-2.5" :class="{ 'flex-row-reverse': side === 'right' }">
    <Kadrik :pose="pose" />
    <p class="mb-3.5 min-w-0 rounded-xl bg-muted px-3 py-2 text-[13px]"><slot /></p>
  </div>
  <p v-else class="text-sm text-muted-foreground"><slot /></p>
</template>

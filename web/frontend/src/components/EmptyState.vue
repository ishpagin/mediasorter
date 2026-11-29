<script setup lang="ts">
// A page with nothing to show yet: why, and what to do about it.
import type { Component } from 'vue'
import StatusAction from '@/components/StatusAction.vue'
import type { Action } from '@/lib/scan'

defineProps<{ icon: Component; title: string; detail?: string; action?: Action }>()
</script>

<template>
  <div class="mx-auto flex max-w-md flex-col items-center gap-2 px-3 py-16 text-center">
    <component :is="icon" class="size-8 text-muted-foreground" aria-hidden="true" />
    <p class="font-medium">{{ title }}</p>
    <p v-if="detail" class="text-sm text-muted-foreground [overflow-wrap:anywhere]">{{ detail }}</p>
    <StatusAction v-if="action" :action="action" variant="default" class="mt-2" />
  </div>
</template>

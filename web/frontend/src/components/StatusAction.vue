<script setup lang="ts">
// The one button of the analysis status (sidebar block and empty states).
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import type { Action } from '@/lib/scan'
import { useJobs } from '@/stores/jobs'

const props = defineProps<{ action: Action; variant?: 'default' | 'outline' | 'secondary' }>()
const jobs = useJobs()
const hint = computed(() => props.action.kind === 'scan'
  ? `Найти новые и изменённые фото и разобрать их. Это и так делается само ${jobs.desk ? 'при запуске программы' : 'каждую ночь'}`
  : undefined)
</script>

<template>
  <Button v-if="action.kind === 'connect'" as-child size="sm" :variant="variant ?? 'outline'" class="w-fit max-w-full">
    <RouterLink to="/connect">{{ action.label }}</RouterLink>
  </Button>
  <Button v-else size="sm" :variant="variant ?? 'outline'" class="w-fit max-w-full" :title="hint" :disabled="!!jobs.job?.running"
          @click="action.kind === 'drive' ? jobs.driveSignIn() : jobs.start('scan')">
    {{ action.label }}
  </Button>
</template>

<script setup lang="ts">
// Progress of the long job of the analysis (scan, people, stacks, quality), and the load mode of the scan.
import { computed, ref, watch } from 'vue'
import { Gauge, Leaf } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { api } from '@/api'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter,
  AlertDialogHeader, AlertDialogTitle, AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { useJobs } from '@/stores/jobs'

const jobs = useJobs()
const scanning = computed(() => !!jobs.job?.running && jobs.job.name === 'scan')
const mode = ref<'eco' | 'max' | null>(null) // null: the analysis runs on another machine, nothing to switch

watch(scanning, async (on) => {
  if (!on) return
  try { mode.value = (await api.load()).mode } catch { mode.value = null }
}, { immediate: true })

async function setLoad(m: 'eco' | 'max') {
  try { mode.value = (await api.setLoad(m)).mode } catch (e) { toast.error((e as Error).message) }
}
</script>

<template>
  <div v-if="jobs.job?.running" class="flex flex-col gap-1.5 text-sm" aria-live="polite">
    <span class="whitespace-nowrap">{{ jobs.label(jobs.job.name) }}… {{ Math.round(jobs.job.progress * 100) }}%</span>
    <Progress :model-value="Math.round(jobs.job.progress * 100)" class="h-1.5 max-w-md" />
    <span v-if="jobs.job.message" class="truncate text-xs text-muted-foreground" :title="jobs.job.message">{{ jobs.job.message }}</span>

    <div v-if="scanning && mode === 'eco'" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <Leaf class="size-3.5" />Экономный режим: компьютер не тормозит, но разбор идёт медленнее.
      <AlertDialog>
        <AlertDialogTrigger as-child>
          <Button size="sm" variant="outline" class="h-7"><Gauge />Быстрее</Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Включить максимальную скорость?</AlertDialogTitle>
            <AlertDialogDescription>
              Разбор займёт все ресурсы компьютера: процессор, видеокарту и память. Другие программы могут тормозить,
              поэтому лучше ничего не запускать параллельно. Уже разобранные файлы заново не считаются.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Отмена</AlertDialogCancel>
            <AlertDialogAction @click="setLoad('max')">Включить</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
    <div v-else-if="scanning && mode === 'max'" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <Gauge class="size-3.5" />Максимальная скорость: лучше ничего не запускать параллельно.
      <Button size="sm" variant="ghost" class="h-7" @click="setLoad('eco')"><Leaf />Экономнее</Button>
    </div>
  </div>
</template>

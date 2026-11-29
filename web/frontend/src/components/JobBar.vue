<script setup lang="ts">
// Sidebar status of the photo analysis: always shown, says what it is doing or how the last scan ended,
// with at most one action. Also the load mode of a running scan.
import { computed, ref, watch } from 'vue'
import { Gauge, Leaf, Pause } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { api } from '@/api'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter,
  AlertDialogHeader, AlertDialogTitle, AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import StatusAction from '@/components/StatusAction.vue'
import { useJobs } from '@/stores/jobs'

const jobs = useJobs()
const s = computed(() => jobs.status)
const mode = ref<'eco' | 'max' | null>(null) // null: the analysis runs on another machine, nothing to switch
// not for Google Drive: there the download is the limit, max measured only ~1.2x faster than eco
const slowEco = computed(() => mode.value === 'eco' && (jobs.eta ?? 0) > 60 * 60_000 && !jobs.job?.source?.startsWith('Google Drive'))

watch(() => !!jobs.job?.running, async (on) => {
  if (!on) return
  try { mode.value = (await api.load()).mode } catch { mode.value = null }
}, { immediate: true })

async function setLoad(m: 'eco' | 'max') {
  try { mode.value = (await api.setLoad(m)).mode } catch (e) { toast.error((e as Error).message) }
}

async function pause() {
  try {
    await api.stopJob()
    void jobs.check()
  } catch (e) {
    toast.error((e as Error).message)
  }
}

async function copyError() {
  try {
    await navigator.clipboard.writeText(s.value.error ?? '')
    toast.success('Текст ошибки скопирован')
  } catch (e) {
    toast.error((e as Error).message)
  }
}
</script>

<template>
  <section class="flex min-w-0 flex-col gap-1.5 text-sm" aria-label="Разбор фото">
    <p class="font-medium [overflow-wrap:anywhere]">{{ s.title }}</p>
    <!-- announce stage changes only, not every count tick of the title -->
    <p class="sr-only" aria-live="polite">{{ s.live ?? s.title }}</p>
    <template v-if="s.bar !== undefined">
      <div v-if="s.bar === null" class="relative h-1.5 overflow-hidden rounded-full bg-muted">
        <div class="busy-bar absolute inset-y-0 w-1/3 rounded-full bg-primary" />
      </div>
      <Progress v-else :model-value="Math.round(s.bar * 100)" class="h-1.5" />
    </template>
    <p v-if="s.detail" class="text-xs text-muted-foreground [overflow-wrap:anywhere]">{{ s.detail }}</p>
    <Button v-if="s.error" variant="link" size="xs" class="h-auto w-fit p-0 text-muted-foreground" @click="copyError">
      Скопировать текст ошибки
    </Button>

    <div v-if="jobs.scanning && mode === 'eco'" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <template v-if="slowEco">
        В экономном режиме это надолго. На максимальной скорости заметно быстрее.
      </template>
      <template v-else><Leaf class="size-3.5" />Экономный режим: компьютер не тормозит, но разбор идёт медленнее.</template>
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
    <div v-else-if="jobs.scanning && mode === 'max'" class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <Gauge class="size-3.5" />Максимальная скорость: лучше ничего не запускать параллельно.
      <Button size="sm" variant="ghost" class="h-7" @click="setLoad('eco')"><Leaf />Экономнее</Button>
    </div>

    <!-- mode is null when the analysis runs on another machine: nothing to pause from here -->
    <Button v-if="jobs.job?.running && mode && jobs.job.stage !== 'pausing'" size="sm" variant="outline" class="h-7 w-fit" @click="pause">
      <Pause />Пауза
    </Button>
    <StatusAction v-if="s.action" :action="s.action" />
  </section>
</template>

<style scoped>
.busy-bar { animation: slide 1.1s var(--ms-ease) infinite; }
@keyframes slide { from { left: -33%; } to { left: 100%; } }
@media (prefers-reduced-motion: reduce) { .busy-bar { animation-duration: 3s; } }
</style>

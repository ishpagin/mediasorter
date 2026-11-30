<script setup lang="ts">
// Picking a Google Drive folder as a photo source: sign in if needed, walk the folders, take one.
import { ref, watch } from 'vue'
import { ChevronRight, Folder, Loader2, TriangleAlert } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import KadrikHint from '@/components/KadrikHint.vue'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { desktop, type DriveFolder } from '@/api'
import { DRIVE_SIGN_IN_HINT } from '@/lib/scan'

const props = defineProps<{ connected: boolean }>()
const emit = defineEmits<{ add: [source: string, label: string]; connected: []; failed: [] }>()
const open = defineModel<boolean>('open', { required: true })

const path = ref<DriveFolder[]>([{ id: 'root', name: 'Мой диск' }])
const folders = ref<DriveFolder[]>([])
const busy = ref(false)
const error = ref('')

async function run(f: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try {
    await f()
  } catch (e) {
    error.value = (e as Error).message
    emit('failed') // the sign-in may have expired: the page re-reads the state and shows "Войти" again
  } finally {
    busy.value = false
  }
}

const list = (id: string) => run(async () => { folders.value = await desktop.driveFolders(id) })

watch(open, (o) => {
  if (!o) return
  path.value = [path.value[0]!]
  folders.value = []
  if (props.connected) void list('root')
})

const connect = () => run(async () => {
  await desktop.driveConnect()
  emit('connected')
  folders.value = await desktop.driveFolders('root')
})

// the folder joins the path only once it lists, so a failed one is not offered in the breadcrumb or footer
const enter = (f: DriveFolder) => run(async () => {
  folders.value = await desktop.driveFolders(f.id)
  path.value.push(f)
})

function back(i: number) {
  path.value = path.value.slice(0, i + 1)
  void list(path.value[i]!.id)
}

const take = () => run(async () => {
  const { source, label } = await desktop.driveAdd(path.value[path.value.length - 1]!.id)
  emit('add', source, label)
  open.value = false
})
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>Папка в Google Drive</DialogTitle>
        <DialogDescription>
          Файлы скачиваются по одному только для разбора и сразу удаляются: на диске остаются превью и результаты.
          Оригинал скачается снова, когда ты его откроешь.
        </DialogDescription>
      </DialogHeader>

      <div v-if="!connected" class="flex flex-col items-start gap-3 text-sm">
        <KadrikHint pose="peek">Сначала войди в Google. {{ DRIVE_SIGN_IN_HINT }}</KadrikHint>
        <Button :disabled="busy" @click="connect"><Loader2 v-if="busy" class="animate-spin" />Войти в Google</Button>
      </div>

      <template v-else>
        <nav class="flex flex-wrap items-center gap-1 text-sm" aria-label="Путь в Google Drive">
          <template v-for="(p, i) in path" :key="p.id">
            <ChevronRight v-if="i" class="size-3.5 text-muted-foreground" />
            <button class="rounded px-1 hover:bg-accent" :class="i === path.length - 1 ? 'font-medium' : 'text-muted-foreground'"
                    :disabled="busy" @click="back(i)">{{ p.name }}</button>
          </template>
        </nav>
        <ul class="flex max-h-72 flex-col gap-0.5 overflow-y-auto">
          <li v-for="f in folders" :key="f.id">
            <button class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent" :disabled="busy" @click="enter(f)">
              <Folder class="size-4 shrink-0 text-muted-foreground" /><span class="truncate">{{ f.name }}</span>
            </button>
          </li>
          <li v-if="!busy && !folders.length" class="px-2 py-1.5 text-sm text-muted-foreground">Внутри нет папок</li>
          <li v-if="busy" class="flex items-center gap-2 px-2 py-1.5 text-sm text-muted-foreground"><Loader2 class="size-4 animate-spin" />Загружаю…</li>
        </ul>
      </template>

      <p v-if="error" class="flex items-start gap-2 text-sm text-destructive" role="alert"><TriangleAlert class="mt-0.5 size-4 shrink-0" />{{ error }}</p>

      <DialogFooter v-if="connected">
        <Button :disabled="busy" @click="take">Разбирать "{{ path[path.length - 1]!.name }}"</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script setup lang="ts">
// Desktop app: where the photos are sorted: on this computer (folders + one-time download of the models)
// or on a Mediasorter server on the network. Opened at start (?start=1 goes on by itself if already set up).
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Cloud, FolderPlus, Laptop, Loader2, Server, Trash2, TriangleAlert } from '@lucide/vue'
import DriveDialog from '@/components/DriveDialog.vue'
import KadrikHint from '@/components/KadrikHint.vue'
import { useSettings } from '@/stores/settings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { desktop, type DesktopState } from '@/api'
import { toast } from 'vue-sonner'
import { useJobs } from '@/stores/jobs'

const route = useRoute()
const jobs = useJobs()
const settings = useSettings()
const router = useRouter()
const st = ref<DesktopState | null>(null)
const notDesktop = ref(false)
const mode = ref<'local' | 'remote'>('local')
const sources = ref<string[]>([])
const server = ref('')
const busy = ref(false)
const error = ref('')
const driveOpen = ref(false)
const hasDrive = computed(() => sources.value.some((s) => s.startsWith('gdrive://')))
let timer: ReturnType<typeof setTimeout> | null = null
let alive = true

async function load() {
  try {
    st.value = await desktop.state()
  } catch {
    notDesktop.value = true
    return
  }
  if (timer) clearTimeout(timer)
  if (st.value.setup.running) timer = setTimeout(load, 700)
}

onMounted(async () => {
  await load()
  const s = st.value
  if (!s) return
  sources.value = [...s.sources]
  server.value = s.server
  if (s.mode) mode.value = s.mode
  if (route.query.start) { // app start: go on where the user was
    if (s.mode === 'local' && s.sources.length) return void router.replace('/people')
    if (s.mode === 'remote' && s.server) await connect()
  }
})
onBeforeUnmount(() => { alive = false; if (timer) clearTimeout(timer) })

async function addFolder() {
  error.value = ''
  const { path } = await desktop.pick()
  if (path && !sources.value.includes(path)) sources.value.push(path)
}

function addDrive(source: string, label: string) {
  if (st.value) st.value.labels = { ...st.value.labels, [source]: label }
  if (!sources.value.includes(source)) sources.value.push(source)
}

async function setCache(e: Event) {
  const gb = Number((e.target as HTMLInputElement).value)
  try {
    if (st.value) st.value.gdrive = await desktop.driveCache(gb)
  } catch (err) {
    error.value = (err as Error).message
  }
}

async function startLocal() {
  busy.value = true
  error.value = ''
  try {
    const wasScanning = jobs.scanning
    await desktop.local(sources.value) // 409 with a text error when the scan could not start
    toast.success(wasScanning ? 'Папки сохранены. Разбор начнётся заново, уже разобранное не потеряется.' : 'Папки сохранены, начинаю разбор')
    // models may be downloading: stay busy here and show it until ready or error, stop if the user left
    while (alive) {
      st.value = await desktop.state()
      if (st.value.setup.ready || st.value.setup.error) break
      await new Promise((r) => setTimeout(r, 700))
    }
    if (alive && st.value?.setup.ready) { void jobs.check(); void router.replace('/people') } // check: follow the scan the backend started
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function connect() {
  busy.value = true
  error.value = ''
  try {
    const { url } = await desktop.remote(server.value)
    location.href = url
  } catch (e) {
    error.value = (e as Error).message
    busy.value = false
  }
}

const setup = computed(() => st.value?.setup)
const pct = computed(() => Math.round((setup.value?.progress ?? 0) * 100))
// Kadrik hints only before the first setup; they go away by themselves as the state moves on
const pickHint = computed(() => !st.value?.mode && !sources.value.length)
const startHint = computed(() => !st.value?.mode && !!sources.value.length && !busy.value && !setup.value?.running)
const pickRing = computed(() => (pickHint.value && settings.kadrik ? 'ring-2 ring-[#c2702e]/40 dark:ring-[#c2702e]/60' : ''))
</script>

<template>
  <div class="flex min-h-full items-center justify-center overflow-y-auto bg-muted/40 px-4 py-10">
    <div class="w-full max-w-2xl">
      <div class="mb-8 flex items-center gap-3">
        <img src="/mark.svg" alt="" class="size-10" />
        <div>
          <h1 class="text-2xl font-semibold tracking-tight">Mediasorter</h1>
          <p class="text-sm text-muted-foreground">Где разбирать фото?</p>
        </div>
      </div>

      <p v-if="notDesktop" class="rounded-xl border bg-card p-5 text-sm">
        Эта страница — для приложения Mediasorter на компьютере. В браузере просто открой
        <RouterLink to="/people" class="underline">людей</RouterLink>.
      </p>

      <template v-else-if="st">
        <div class="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-label="Где разбирать фото">
          <button v-for="o in [
                    { v: 'local', icon: Laptop, t: 'На этом компьютере', d: 'Фото в папках здесь или на NAS. Нейросети скачаются один раз (~2 ГБ).' },
                    { v: 'remote', icon: Server, t: 'Сервер в сети', d: 'Mediasorter уже работает на NAS или другом компьютере дома.' },
                  ] as const" :key="o.v" role="radio" :aria-checked="mode === o.v"
                  class="flex flex-col gap-1.5 rounded-xl border bg-card p-4 text-left transition hover:border-foreground/30"
                  :class="mode === o.v ? 'border-[var(--ms-pick)] ring-2 ring-[var(--ms-pick)]/25' : ''"
                  @click="mode = o.v; error = ''">
            <component :is="o.icon" class="size-5" />
            <span class="font-medium">{{ o.t }}</span>
            <span class="text-[13px] leading-snug text-muted-foreground">{{ o.d }}</span>
          </button>
        </div>

        <section v-if="mode === 'local'" class="mt-5 flex flex-col gap-3 rounded-xl border bg-card p-5">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 class="font-medium">Папки с фото и видео</h2>
            <div class="flex gap-2">
              <Button v-if="st.gdrive?.enabled" size="sm" variant="outline" :class="pickRing" :disabled="busy || setup?.running" @click="driveOpen = true"><Cloud />Google Drive</Button>
              <Button size="sm" variant="outline" :class="pickRing" :disabled="busy || setup?.running" @click="addFolder"><FolderPlus />Добавить папку</Button>
            </div>
          </div>
          <DriveDialog v-model:open="driveOpen" :connected="!!st.gdrive?.connected" @add="addDrive"
                       @connected="st.gdrive && (st.gdrive.connected = true)" @failed="load" />
          <KadrikHint v-if="pickHint" pose="wave" side="right">
            Покажи, где лежат фото: нажми "Добавить папку"{{ st.gdrive?.enabled ? ' или "Google Drive"' : '' }}. Подпапки я найду сам.
          </KadrikHint>
          <p v-else-if="!sources.length" class="text-sm text-muted-foreground">
            Выбери одну или несколько папок — подпапки войдут сами. Сетевую папку NAS тоже можно.
          </p>
          <ul class="flex flex-col gap-1">
            <li v-for="(s, i) in sources" :key="s" class="flex items-center gap-2 rounded-md bg-muted/60 px-3 py-1.5 text-sm">
              <span class="min-w-0 flex-1 truncate" :title="s">{{ st.labels?.[s] ?? s }}</span>
              <Button size="icon-sm" variant="ghost" :aria-label="`Убрать ${s}`" :disabled="busy || setup?.running" @click="sources.splice(i, 1)"><Trash2 /></Button>
            </li>
          </ul>
          <p class="text-xs text-muted-foreground">
            Из этих папок программа только читает. Файлы меняются лишь по твоим действиям (удаление, подборки), и
            удалённое можно вернуть.
          </p>
          <label v-if="hasDrive" class="flex items-center gap-2 text-xs text-muted-foreground">
            Открытые оригиналы из Google Drive хранятся до
            <input type="number" min="1" max="1000" :value="st.gdrive?.cacheGB ?? 2" class="w-16 rounded-md border bg-background px-2 py-0.5 text-foreground"
                   @change="setCache" />
            ГБ, старые удаляются сами.
          </label>
          <p v-if="st.gdrive && hasDrive && !st.gdrive.connected" class="flex items-start gap-2 text-sm text-destructive">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />Вход в Google Drive устарел: нажми "Google Drive" и войди заново.
          </p>
          <div v-if="setup?.running || (busy && !setup?.ready)" class="flex flex-col gap-1.5" aria-live="polite">
            <div class="flex items-center gap-2 text-sm"><Loader2 class="size-4 animate-spin" />{{ setup?.message || 'Подготовка…' }}</div>
            <Progress :model-value="pct" class="h-1.5" />
            <p class="text-xs text-muted-foreground">Можно закрыть окно — скачивание продолжится со следующего запуска.</p>
          </div>
          <p v-if="setup?.error" class="flex items-start gap-2 text-sm text-destructive"><TriangleAlert class="mt-0.5 size-4 shrink-0" />{{ setup.error }}</p>
          <div class="flex items-center justify-end gap-2">
            <KadrikHint v-if="startHint" pose="carry" class="mr-auto min-w-0">Папки на месте. Жми "Начать", дальше я сам.</KadrikHint>
            <Button v-if="st.mode === 'local' && st.sources.length && !busy" variant="ghost" @click="router.replace('/people')">Отмена</Button>
            <Button :disabled="!sources.length || busy || setup?.running" @click="startLocal">
              {{ st.mode === 'local' ? 'Сохранить и обновить' : 'Начать' }}
            </Button>
          </div>
        </section>

        <form v-else class="mt-5 flex flex-col gap-3 rounded-xl border bg-card p-5" @submit.prevent="connect">
          <label for="srv" class="font-medium">Адрес сервера</label>
          <Input id="srv" v-model="server" placeholder="http://192.168.1.10:8501" autocomplete="url" spellcheck="false" />
          <div v-if="st.recent?.length" class="flex flex-wrap gap-2">
            <button v-for="r in st.recent" :key="r" type="button" class="rounded-full border px-3 py-1 text-xs hover:bg-accent"
                    @click="server = r">{{ r }}</button>
          </div>
          <p class="text-xs text-muted-foreground">Тот же адрес, что открываешь в браузере. Вернуться сюда — меню «Mediasorter → Подключение…» (Ctrl+K).</p>
          <div class="flex justify-end">
            <Button type="submit" :disabled="!server.trim() || busy"><Loader2 v-if="busy" class="animate-spin" />Подключиться</Button>
          </div>
        </form>

        <p v-if="error" class="mt-3 flex items-start gap-2 text-sm text-destructive" role="alert"><TriangleAlert class="mt-0.5 size-4 shrink-0" />{{ error }}</p>
      </template>
    </div>
  </div>
</template>

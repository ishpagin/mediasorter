import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'
import { api, desktop, type DesktopState, type Job } from '@/api'
import { describe, DRIVE_SIGN_IN_HINT, num } from '@/lib/scan'
import { useActions } from './actions'

const LABELS: Record<string, string> = {
  scan: 'Разбор фото', cluster: 'Пересчёт людей', tag: 'Сюжеты', stacks_build: 'Сборка стопок',
  stacks_score: 'Оценка качества', speech: 'Распознавание речи', speech_setup: 'Распознавание речи', speech_all: 'Речь во всех видео',
}
const MIN = 60_000
const ETA_WINDOW = 15 * MIN
const STALL = 15 * MIN

// the long job of the analysis (one at a time): start, follow the progress, refresh lists at the end,
// and what it is doing in plain words (lib/scan.ts)
export const useJobs = defineStore('jobs', () => {
  const job = ref<Job | null>(null)
  const desk = ref<DesktopState | null>(null) // null: the web build, no desktop API
  const now = ref(Date.now())
  const changedAt = ref(Date.now()) // last time the job moved
  const eta = ref<number | null>(null)
  const actions = useActions()
  let timer: ReturnType<typeof setTimeout> | null = null
  let seq = 0 // bumped by every job read, so a late answer from an older one is dropped
  let lastKey = ''
  let samples: { t: number; done: number }[] = [] // analyze stage only; [0] is where we started watching

  function track(j: Job) {
    const t = Date.now()
    now.value = t
    const key = `${j.running}|${j.name}|${j.stage}|${j.done}|${j.progress}`
    if (key !== lastKey) { lastKey = key; changedAt.value = t }
    if (!j.running || j.stage !== 'analyze' || !j.total) { samples = []; eta.value = null; return }
    const done = j.done ?? 0
    if (samples.length && done < samples[samples.length - 1].done) samples = []
    samples.push({ t, done })
    samples = samples.filter((s, k) => k === 0 || t - s.t <= ETA_WINDOW) // the first one gates, the rest is the window
    const start = samples[0]
    if (t - start.t < 3 * MIN || done - start.done < 20) { eta.value = null; return }
    const from = t - start.t <= ETA_WINDOW ? start : samples[1]
    const rate = t > from.t ? (done - from.done) / (t - from.t) : 0
    eta.value = rate > 0 ? (j.total - done) / rate : null
  }

  function set(j: Job) { job.value = j; track(j) }

  // the only poll chain: every caller goes through here, so there is at most one timer
  function schedule(ms: number) {
    if (timer) clearTimeout(timer)
    timer = setTimeout(poll, ms)
  }

  // 1.5 s while a job runs; 30 s when idle, to notice scans the backend starts by itself (nightly, mail import)
  async function poll() {
    const my = ++seq
    const was = job.value?.running
    let j: Job
    try {
      j = await api.job()
    } catch {
      if (my === seq) schedule(5000) // keep the last job, the analysis side may be restarting
      return
    }
    if (my !== seq) return
    set(j)
    schedule(j.running ? 1500 : 30_000)
    if (j.running || !was) return
    if (j.name === 'scan' && j.last) {
      const s = status.value
      const show = s.tone === 'error' ? toast.error : s.tone === 'warn' ? toast.warning : s.tone === 'info' ? toast.info : toast.success
      show(s.title, { description: s.detail || undefined })
      void actions.loadMeta() // file and people counts in the sidebar
    } else if (j.error) toast.error(`${label(j.name)}: ошибка`, { description: j.error })
    else if (j.name) toast.success(`${label(j.name)}: готово`)
    actions.version++
    if (j.name?.startsWith('speech')) void actions.loadMeta() // the speech offer goes away
  }

  async function start(name: string) {
    try {
      const j = await api.startJob(name)
      seq++
      set(j)
      schedule(1000)
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  async function check() { // a job started before this page was opened, or by the backend (folders saved)
    desktop.state().then((s) => { desk.value = s }, () => { desk.value = null })
    now.value = Date.now() // "сегодня в 14:20" turns into "вчера" after midnight even if the read fails
    await poll()
  }

  if (typeof document !== 'undefined') {
    const wake = () => { if (document.visibilityState === 'visible') void check() }
    document.addEventListener('visibilitychange', wake)
    window.addEventListener('focus', wake)
  }

  async function driveSignIn() {
    toast.info('Вход в Google', { description: DRIVE_SIGN_IN_HINT, duration: 20_000 })
    try {
      await desktop.driveConnect()
    } catch (e) {
      toast.error((e as Error).message)
      return
    }
    await start('scan')
  }

  const label = (name: string | null) => LABELS[name ?? ''] ?? 'Задача'
  const scanning = computed(() => !!job.value?.running && job.value.name === 'scan')
  const noSources = computed(() => !!desk.value && desk.value.mode !== 'remote' && !desk.value.sources.length)
  const status = computed(() => describe({
    job: job.value, label: label(job.value?.name ?? null), noSources: noSources.value, desktop: !!desk.value,
    eta: eta.value, stalled: !!job.value?.running && (job.value.stage === 'analyze' || job.value.stage === 'speech') && now.value - changedAt.value > STALL, now: new Date(now.value),
  }))
  // "1 200 из 4 434" while a scan runs and the backend knows the total, else ''
  const scanCount = computed(() => (scanning.value && job.value?.total ? `${num(job.value.done)} из ${num(job.value.total)}` : ''))

  return { job, desk, eta, status, scanning, noSources, scanCount, start, check, driveSignIn, label }
})

// What the photo analysis is doing, in plain words: the sidebar status block, the final toast and the empty states.
import type { Job, ScanResult, ScanStage } from '@/api'

export type ActionKind = 'scan' | 'connect' | 'drive'
export interface Action { kind: ActionKind; label: string }
export interface Status {
  title: string
  detail: string
  bar?: number | null // 0..1; null = indeterminate; absent = no bar
  live?: string // the title without the live count, for screen readers; absent = the title
  action?: Action
  error?: string // the full error text to copy
  tone?: 'info' | 'warn' | 'error' // for the final toast; absent = success
}
export interface StatusInput {
  job: Job | null
  label: string // the job's name in Russian, for jobs without a stage
  noSources: boolean
  desktop: boolean
  eta: number | null // ms
  stalled: boolean
  now: Date
}

const STAGES: Partial<Record<ScanStage, string>> = {
  prepare: 'Готовлюсь к разбору', embed: 'Готовлю поиск по картинкам', people: 'Раскладываю лица по людям',
  scenes: 'Раскладываю по сюжетам', stacks: 'Собираю похожие снимки в стопки', quality: 'Выбираю лучшие кадры',
  load: 'Переключаю скорость', pausing: 'Ставлю на паузу',
}

export const num = (x = 0) => x.toLocaleString('ru')
const scan = (label: string): Action => ({ kind: 'scan', label })
const connect = (label: string): Action => ({ kind: 'connect', label })

export const NO_SOURCES: Status = { title: 'Папки с фото не выбраны', detail: 'Выбери, что разбирать', action: connect('Выбрать папки') }

export function describe(i: StatusInput): Status {
  const j = i.job
  if (j?.running) return running(j, i)
  if (i.noSources) return NO_SOURCES
  if (!j?.last) return { title: 'Архив ещё не разобран', detail: '', action: scan('Разобрать') }
  return finished(j.last, i)
}

function running(j: Job, i: StatusInput): Status {
  const count = j.total ? `${num(j.done)} из ${num(j.total)}` : ''
  const bar = j.total ? (j.done ?? 0) / j.total : null
  let s: Status
  if (j.stage === 'listing') {
    s = {
      title: j.source?.startsWith('Google Drive') ? 'Смотрю, что лежит в Google Drive' : 'Смотрю, какие есть файлы',
      detail: j.done ? `Нашёл ${num(j.done)} фото и видео` : '', bar: null,
    }
  } else if (j.stage === 'analyze') {
    const parts = [
      i.eta !== null && `Осталось ${formatEta(i.eta)}`,
      j.faces && `Нашёл лица на ${num(j.faces)} фото`,
      j.unreadable && `Не открылись: ${num(j.unreadable)}`,
    ].filter(Boolean)
    s = { title: count ? `Разбираю фото: ${count}` : 'Разбираю фото', live: 'Разбираю фото', detail: parts.join('. '), bar }
  } else if (j.stage === 'speech') {
    s = { title: count ? `Слушаю видео: ${count}` : 'Слушаю видео', live: 'Слушаю видео', detail: '', bar }
  } else if (j.stage === 'restart') {
    s = { title: 'Папки поменялись, начинаю заново', detail: 'Уже разобранное заново не считается', bar: null }
  } else if (j.stage) {
    s = { title: STAGES[j.stage] ?? i.label, detail: '', bar }
  } else { // jobs other than the scan, or an older backend
    s = { title: count ? `${i.label}: ${count}` : `${i.label}…`, live: `${i.label}…`, detail: '', bar: j.total ? bar : j.progress || null }
  }
  if (i.stalled) s.detail = 'Долго разбираю один файл, длинные видео бывают медленными'
  return s
}

function finished(r: ScanResult, i: StatusInput): Status {
  const when = whenText(r.at, i.now)
  const refresh = scan('Обновить архив')
  const retry = scan('Повторить')
  if (r.status === 'ok') {
    if (!r.total) return { title: 'Фото не нашлось', detail: 'В выбранных папках нет фото и видео', action: i.desktop ? connect('Изменить папки') : refresh, tone: 'warn' }
    if (!r.files) return { title: 'Всё разобрано, нового нет', detail: `Проверил ${when}`, action: refresh }
    return { title: 'Архив разобран', detail: `${when[0].toUpperCase()}${when.slice(1)}. Новых файлов: ${num(r.files)}, людей: ${num(r.people)}`, action: refresh }
  }
  if (r.status === 'stopped' || r.status === 'paused')
    return { title: r.of ? `Разбор на паузе: ${num(r.done)} из ${num(r.of)}` : 'Разбор на паузе', detail: '', action: scan('Продолжить'), tone: 'info' }
  if (r.code === 'no_sources') return { ...NO_SOURCES, tone: 'warn' }
  if (r.code === 'drive_relogin' || r.failed?.some((f) => f.code === 'drive_relogin'))
    return { title: 'Google Drive просит войти заново', detail: 'Без этого его фото не разобрать', action: { kind: 'drive', label: 'Войти в Google' }, tone: 'error' }
  if (r.status === 'partial') {
    const labels = (r.failed ?? []).map((f) => f.label)
    const detail = labels.length > 1 ? `${labels.join(', ')} были недоступны, их фото не разобраны`
      : labels.length ? `${labels[0]} был недоступен, его фото не разобраны` : 'Часть папок была недоступна'
    return { title: 'Разобрано, но не всё', detail, action: retry, tone: 'error' }
  }
  if (r.code === 'drive_offline') {
    const done = r.of ? `Разобрано ${num(r.done)} из ${num(r.of)}. ` : ''
    return { title: 'Нет связи с Google Drive', detail: `${done}Продолжу, когда появится интернет`, action: retry, tone: 'error' }
  }
  if (r.code === 'folder_missing')
    return { title: 'Папка недоступна', detail: `${r.failed?.[0]?.label ?? 'Папка'}: похоже, диск не подключён`, action: retry, tone: 'error' }
  return { title: 'Разбор остановился из-за ошибки', detail: (r.error ?? '').split('\n')[0], error: r.error || undefined, action: retry, tone: 'error' }
}

// "сегодня в 14:20", "вчера в 9:05", "30 ноября"
export function whenText(iso: string, now: Date): string {
  const d = new Date(iso)
  const time = `${d.getHours()}:${String(d.getMinutes()).padStart(2, '0')}`
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const days = Math.round((day(now) - day(d)) / 864e5)
  if (days === 0) return `сегодня в ${time}`
  if (days === 1) return `вчера в ${time}`
  return d.toLocaleDateString('ru', { day: 'numeric', month: 'long', ...(d.getFullYear() !== now.getFullYear() ? { year: 'numeric' } : {}) })
}

export function formatEta(ms: number): string {
  const min = ms / 60000
  if (min < 1) return 'меньше минуты'
  if (min < 57.5) return `около ${min < 10 ? Math.round(min) : Math.round(min / 5) * 5} мин`
  if (min < 24 * 60) return `около ${Math.max(1, Math.round(min / 60))} ч`
  return 'больше суток'
}

// plural(5, ['файл', 'файла', 'файлов']) -> 'файлов'
export function plural(x: number, forms: [string, string, string]): string {
  const a = x % 100, b = x % 10
  return forms[a > 10 && a < 20 ? 2 : b === 1 ? 0 : b >= 2 && b <= 4 ? 1 : 2]
}

// What Google shows an unverified app (it is one: verification costs a yearly audit), and how to get through.
export const DRIVE_SIGN_IN_HINT = 'Откроется браузер. Google предупредит, что не проверил приложение, это нормально: нажми "Дополнительно", потом "Перейти в Mediasorter". На следующем экране разреши доступ к Google Drive.'

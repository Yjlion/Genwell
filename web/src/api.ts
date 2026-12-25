import { useSyncExternalStore } from 'react'
import type { Picture, State } from './types'

let state: State | null = null
let live = false
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((f) => f())

const put = <T extends { id: string }>(list: T[], item: T, front = false) =>
  list.some((x) => x.id === item.id) ? list.map((x) => (x.id === item.id ? item : x)) : front ? [item, ...list] : [...list, item]

function connect() {
  const es = new EventSource('/api/events')
  es.onmessage = (e) => {
    const { type, data } = JSON.parse(e.data)
    live = true
    // A tab left open while Genwell was updated still runs the old page.
    if (type === 'state' && state && state.version !== data.version) return location.reload()
    if (type === 'state') state = data
    else if (state) {
      if (type === 'conn') state = { ...state, conn: data }
      if (type === 'prefs') state = { ...state, prefs: data }
      if (type === 'job') state = { ...state, jobs: put(state.jobs, data) }
      if (type === 'job-gone') state = { ...state, jobs: state.jobs.filter((j) => j.id !== data) }
      if (type === 'image') state = { ...state, images: put(state.images, data, true) }
      if (type === 'images') {
        const changed = new Map((data as Picture[]).map((i) => [i.id, i]))
        state = { ...state, images: state.images.map((i) => changed.get(i.id) ?? i) }
      }
      if (type === 'images-deleted') {
        const gone = new Set<string>(data)
        state = { ...state, images: state.images.filter((i) => !gone.has(i.id)) }
      }
    }
    changed()
  }
  es.onerror = () => {
    live = false
    changed()
    if (es.readyState === EventSource.CLOSED) setTimeout(connect, 1500)
  }
}
connect()

const subscribe = (f: () => void) => (listeners.add(f), () => void listeners.delete(f))
export const useApp = () => useSyncExternalStore(subscribe, () => state)
export const useLive = () => useSyncExternalStore(subscribe, () => live)

export async function post<T = unknown>(path: string, body: unknown = {}, signal?: AbortSignal): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api/' + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal })
  } catch (e) {
    if (signal?.aborted) throw e
    throw new Error('Genwell has stopped. Start the program again.')
  }
  const data = await res.json().catch(() => ({ error: 'Something went wrong' }))
  if (!res.ok) throw new Error(data.error ?? 'Something went wrong')
  return data
}

// Short messages at the bottom of the window.
let toast: { text: string; bad: boolean } | null = null
let timer = 0
export function say(text: string, bad = false) {
  toast = { text: text.charAt(0).toUpperCase() + text.slice(1), bad }
  clearTimeout(timer)
  timer = window.setTimeout(hush, bad ? 9000 : 3500)
  changed()
}
export const hush = () => { toast = null; changed() }
export const useToast = () => useSyncExternalStore(subscribe, () => toast)

/** Runs something and shows the error, if any, in plain sight. */
export async function attempt<T>(f: () => Promise<T>): Promise<T | undefined> {
  try {
    return await f()
  } catch (e) {
    if ((e as Error).name !== 'AbortError') say((e as Error).message, true)
  }
}

import { useSyncExternalStore } from 'react'
import type { Chat, Done, Message, Picture, State } from './types'

let state: State | null = null
let live = false
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((f) => f())

const put = <T extends { id: string }>(list: T[], item: T, front = false) =>
  list.some((x) => x.id === item.id) ? list.map((x) => (x.id === item.id ? item : x)) : front ? [item, ...list] : [...list, item]

/** A job that is tried again is no longer over. */
const without = (done: Done[], jobs: { id: string }[]) => (done.some((d) => jobs.some((j) => j.id === d.id)) ? done.filter((d) => !jobs.some((j) => j.id === d.id)) : done)

// The conversation on screen. Only titles of the others are kept here.
let chat: Chat | null = null
let wanted = ''
let early: ((c: Chat) => Chat)[] = [] // what happened while it was still being fetched
const inChat = (id: string, f: (c: Chat) => Chat) => {
  if (id !== wanted) return
  if (chat) chat = f(chat)
  else early.push(f)
}
export async function openChat(id: string) {
  wanted = id
  chat = null
  early = []
  if (!id) return changed()
  const mine = early
  const got = await get<Chat>('chats/' + id)
  if (early !== mine) return // another one was opened meanwhile
  chat = mine.reduce((c, f) => f(c), got)
  changed()
}

/** Keeps the form for the next time Images is opened, without waiting for the program. */
export function keepDraft(draft: unknown) { if (state) state = { ...state, draft } }

function connect() {
  const es = new EventSource('/api/events')
  es.onmessage = (e) => {
    const { type, data } = JSON.parse(e.data)
    live = true
    // A tab left open while Genwell was updated still runs the old page.
    if (type === 'state' && state && state.version !== data.version) return location.reload()
    if (type === 'state') {
      state = data
      if (wanted) openChat(wanted).catch(() => {}) // some of it may have been missed
    }
    else if (state) {
      if (type === 'conn') state = { ...state, conn: data }
      if (type === 'prefs') state = { ...state, prefs: data }
      if (type === 'job') state = { ...state, jobs: put(state.jobs, data), done: data.status === 'failed' ? state.done : without(state.done, [data]) }
      if (type === 'job-gone') state = { ...state, jobs: state.jobs.filter((j) => j.id !== data) }
      if (type === 'jobs-done') state = { ...state, done: [...without(state.done, data), ...data].slice(-200) }
      if (type === 'image') state = { ...state, images: put(state.images, data, true) }
      if (type === 'images') {
        const changed = new Map((data as Picture[]).map((i) => [i.id, i]))
        state = { ...state, images: state.images.map((i) => changed.get(i.id) ?? i) }
      }
      if (type === 'character') state = { ...state, characters: put(state.characters, data, true) }
      if (type === 'character-gone') state = { ...state, characters: state.characters.filter((c) => c.id !== data) }
      if (type === 'comic') state = { ...state, comics: [data, ...state.comics.filter((c) => c.id !== data.id)] }
      if (type === 'comic-gone') state = { ...state, comics: state.comics.filter((c) => c.id !== data) }
      if (type === 'chat') {
        state = { ...state, chats: [data, ...state.chats.filter((c) => c.id !== data.id)] }
        inChat(data.id, (c) => ({ ...c, ...data }))
      }
      if (type === 'chat-gone') state = { ...state, chats: state.chats.filter((c) => c.id !== data) }
      if (type === 'message') inChat(data.chat, (c) => ({ ...c, messages: put<Message>(c.messages, data.message) }))
      if (type === 'message-gone') inChat(data.chat, (c) => ({ ...c, messages: c.messages.filter((m) => m.id !== data.message) }))
      if (type === 'reply') state = { ...state, replies: [...state.replies.filter((r) => r.chat !== data.chat), data] }
      if (type === 'reply-gone') {
        state = { ...state, replies: state.replies.filter((r) => r.chat !== data.chat) }
        if (data.error) say(data.error, true)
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
export const useChat = () => useSyncExternalStore(subscribe, () => chat)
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

export async function get<T>(path: string): Promise<T> {
  const res = await fetch('/api/' + path).catch(() => { throw new Error('Genwell has stopped. Start the program again.') })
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

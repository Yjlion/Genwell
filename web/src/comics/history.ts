import { useEffect, useRef, useState } from 'react'
import { attempt, post, restore } from '../api'
import type { Doc } from './page'

type Whole = { title: string; doc: Doc }
/** Pictures that went to the trash with a step, because their panels did. */
type Gone = { panels: Set<string>; trash: Promise<string> }
type Step = Whole & { gone?: Gone }

const most = 100
const isText = (e: EventTarget | null) => e instanceof HTMLTextAreaElement || (e instanceof HTMLInputElement && !['range', 'checkbox', 'radio', 'button'].includes(e.type))

/**
 * A comic with undo. What belongs together is one step: everything during one
 * drag or click, and typing in one field without a long pause.
 * bin moves the pictures of panels to the trash and returns where they are.
 */
export function useHistory(start: Whole, bin: (panels: Set<string>) => Promise<string>) {
  const all = useRef({ now: start, past: [] as Step[], future: [] as Step[] })
  const [, redraw] = useState(0)
  const source = useRef({ kind: '', target: null as EventTarget | null, n: 0, held: false })
  const last = useRef({ n: -1, at: 0 })
  const holding = useRef(false)
  const moving = useRef(false)
  const moved = useRef({ n: 0, from: start.doc.pages }) // counts undo and redo, and has the pages before the last

  // Finds out what the person is doing, before the change it leads to.
  useEffect(() => {
    const src = source.current
    const fresh = (kind: string, target: EventTarget | null) => { src.kind = kind; src.target = target; src.n++ }
    const down = (e: Event) => { fresh('pointer', e.target); src.held = true }
    const up = () => { src.held = false }
    const typed = (e: Event) => {
      if (src.held && !isText(e.target)) return // a slider
      const button = e.type === 'keydown' && ['Enter', ' '].includes((e as KeyboardEvent).key) && !isText(e.target)
      if (button || src.kind !== 'keys' || src.target !== e.target || Date.now() - last.current.at > 1000) fresh('keys', e.target)
    }
    const list: [string, (e: Event) => void][] = [['pointerdown', down], ['pointerup', up], ['pointercancel', up], ['keydown', typed], ['input', typed]]
    list.forEach(([name, f]) => addEventListener(name, f, true))
    return () => list.forEach(([name, f]) => removeEventListener(name, f, true))
  }, [])

  const change = (f: (w: Whole) => Whole) => {
    const h = all.current
    const next = f(h.now)
    if (next.title === h.now.title && next.doc === h.now.doc) return
    if (!holding.current && last.current.n !== source.current.n) {
      h.past = [...h.past, h.now].slice(-most)
      last.current.n = source.current.n
    }
    last.current.at = Date.now()
    h.future = []
    h.now = next
    redraw((n) => n + 1)
  }
  /** Makes one step of all that changes until end is called. */
  const begin = () => {
    const h = all.current
    h.past = [...h.past, h.now].slice(-most)
    h.future = []
    holding.current = true
    return () => { holding.current = false; last.current.n = -1 }
  }
  /** Moves pictures to the trash as a part of the latest step. */
  const discard = (panels: Set<string>) => {
    const step = all.current.past.at(-1)
    if (step) step.gone = { panels: new Set([...(step.gone?.panels ?? []), ...panels]), trash: bin(panels) }
  }

  const move = (back: boolean) => attempt(async () => {
    const h = all.current
    const step = (back ? h.past : h.future).at(-1)
    if (!step || holding.current || moving.current) return
    moving.current = true // the next one waits until the pictures are where they should be
    try {
      if (back) h.past = h.past.slice(0, -1)
      else h.future = h.future.slice(0, -1)
      const { gone } = step
      const other: Step = { ...h.now, gone }
      if (back) h.future = [...h.future, other]
      else h.past = [...h.past, other]
      h.now = { title: step.title, doc: step.doc }
      last.current.n = -1
      moved.current = { n: moved.current.n + 1, from: other.doc.pages }
      redraw((n) => n + 1)
      if (gone && back) {
        const trash = await gone.trash.catch(() => '')
        if (trash) await restore(trash)
      } else if (gone) {
        gone.trash = bin(gone.panels)
        await gone.trash
      }
    } finally {
      moving.current = false
    }
  })
  const undo = () => move(true), redo = () => move(false)

  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || isText(e.target) || document.querySelector('dialog[open]')) return
      const k = e.key.toLowerCase()
      if (k !== 'z' && !(k === 'y' && !e.shiftKey)) return
      e.preventDefault()
      if (k === 'z' && !e.shiftKey) undo()
      else redo()
    }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  })
  const { now, past, future } = all.current
  return { now, change, begin, discard, undo, redo, moved: moved.current, canUndo: past.length > 0 && !holding.current, canRedo: future.length > 0 && !holding.current }
}

/** Moves pictures to the trash without a message. */
export const binPictures = async (ids: string[]) => (ids.length ? (await post<{ trash: string }>('delete', { ids })).trash : '')

import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { Failed, Progress, type Stack } from '../Gallery'
import type { Picture } from '../types'
import { drawPage, fontReady, lay, papers, rects, shownAs, type Bubble, type Page, type Panel, type Rect, type Sheet } from './page'

const kept = new Map<string, HTMLImageElement>() // pictures never change
const W = 1400 // the page is drawn this wide and shown smaller

const clamp = (v: number) => Math.max(0, Math.min(1, v))

type Props = {
  page: Page; sheet: Sheet; selected: string; onSelect: (panel: string) => void
  pictureOf: (p: Panel) => Picture | undefined; stackOf: (p: Panel) => Stack | undefined
  onPanel: (id: string, change: Partial<Panel>) => void
}

/** A page as it will be exported, with handles on top. */
export function PageView({ page, sheet, pictureOf, stackOf, selected, onSelect, onPanel }: Props) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const [, redraw] = useState(0)
  const [boxes, setBoxes] = useState<Record<string, Rect>>({})
  const H = Math.round(W * papers[sheet.paper].ratio)
  const places = rects(page, W, sheet)
  const ids = page.panels.map((p) => pictureOf(p)?.id ?? '')

  useEffect(() => { fontReady().then(() => redraw((n) => n + 1)) }, [])
  useEffect(() => {
    const c = canvas.current!.getContext('2d')!
    drawPage(c, page, W, sheet, (p) => {
      const pic = pictureOf(p)
      if (!pic) return undefined
      let im = kept.get(pic.id)
      if (!im) {
        kept.set(pic.id, (im = new Image()))
        if (kept.size > 40) kept.delete(kept.keys().next().value!)
        im.src = `/api/images/${pic.id}/file`
      }
      if (!im.complete) { im.addEventListener('load', () => redraw((n) => n + 1), { once: true }); return undefined }
      return im.naturalWidth ? im : undefined
    })
    const next: typeof boxes = {}
    places.forEach((r, i) => page.panels[i]?.bubbles.forEach((b) => { if (b.text.trim()) next[b.id] = lay(c, b, r, { W, look: sheet.look }).box }))
    setBoxes((old) => (JSON.stringify(old) === JSON.stringify(next) ? old : next))
  })

  const pct = ([x, y, w, h]: Rect) => ({ left: `${(x / W) * 100}%`, top: `${(y / H) * 100}%`, width: `${(w / W) * 100}%`, height: `${(h / H) * 100}%` })
  const setBubble = (p: Panel, id: string, change: Partial<Bubble>) => onPanel(p.id, { bubbles: p.bubbles.map((b) => (b.id === id ? { ...b, ...change } : b)) })

  /** Follows the pointer and reports how far it moved, as fractions of the panel. */
  function drag(e: PointerEvent, r: Rect, move: (dx: number, dy: number) => void) {
    if (e.button) return
    e.preventDefault()
    e.stopPropagation()
    const el = e.currentTarget as HTMLElement
    el.focus()
    el.setPointerCapture(e.pointerId)
    const k = W / canvas.current!.getBoundingClientRect().width
    const [sx, sy] = [e.clientX, e.clientY]
    const on = (m: globalThis.PointerEvent) => move(((m.clientX - sx) * k) / r[2], ((m.clientY - sy) * k) / r[3])
    const off = () => { el.removeEventListener('pointermove', on); el.removeEventListener('pointerup', off); el.removeEventListener('pointercancel', off) }
    el.addEventListener('pointermove', on)
    el.addEventListener('pointerup', off)
    el.addEventListener('pointercancel', off)
  }
  const arrows = (e: KeyboardEvent, move: (dx: number, dy: number) => void) => {
    const d = { ArrowLeft: [-0.02, 0], ArrowRight: [0.02, 0], ArrowUp: [0, -0.02], ArrowDown: [0, 0.02] }[e.key]
    if (d) { e.preventDefault(); move(d[0], d[1]) }
  }

  return (
    <div className="sheetview" style={{ aspectRatio: `${W} / ${H}`, ['--ratio' as string]: W / H }}>
      <canvas ref={canvas} width={W} height={H} role="img" aria-label="Comic page" data-pictures={ids.join(' ')} />
      {places.map((r, i) => {
        const p = page.panels[i]
        if (!p) return null
        const st = stackOf(p)
        const job = st?.making ?? st?.fixing
        const pic = pictureOf(p)
        const on = p.id === selected
        return (
          <div key={p.id} className={'cell' + (on ? ' on' : '')} style={pct(r)}>
            <button className="hit" aria-label={`Panel ${i + 1}`} aria-pressed={on} title={on && pic ? 'Drag to move the picture inside the panel' : ''}
              onClick={() => onSelect(p.id)}
              onPointerDown={(e) => {
                if (!on || !pic) return
                // How much of the picture is outside the panel, in panels.
                const k = Math.max(r[2] / pic.settings.width, r[3] / pic.settings.height)
                const ox = (pic.settings.width * k) / r[2] - 1, oy = (pic.settings.height * k) / r[3] - 1
                drag(e, r, (dx, dy) => onPanel(p.id, { px: ox > 0.01 ? clamp(p.px - dx / ox) : p.px, py: oy > 0.01 ? clamp(p.py - dy / oy) : p.py }))
              }} />
            {job && (job.status === 'failed' ? <Failed job={job} /> : <Progress job={job} />)}
            {!job && !pic && <span className="scene">{p.scene || 'Empty panel'}</span>}
          </div>
        )
      })}
      {places.flatMap((r, i) => (page.panels[i]?.bubbles ?? []).filter((b) => boxes[b.id]).map((b) => {
        const p = page.panels[i]
        const name = b.text.length > 30 ? b.text.slice(0, 29) + '…' : b.text
        return [
          <button key={b.id} className="grip" style={pct(boxes[b.id])} aria-label={`Move “${name}”`} title="Drag to move"
            onFocus={() => p.id !== selected && onSelect(p.id)}
            onPointerDown={(e) => drag(e, r, (dx, dy) => setBubble(p, b.id, { x: clamp(b.x + dx), y: clamp(b.y + dy), tx: clamp(b.tx + dx), ty: clamp(b.ty + dy) }))}
            onKeyDown={(e) => arrows(e, (dx, dy) => setBubble(p, b.id, { x: clamp(b.x + dx), y: clamp(b.y + dy), tx: clamp(b.tx + dx), ty: clamp(b.ty + dy) }))} />,
          p.id === selected && !['caption', 'title'].includes(shownAs(b.kind, sheet.look)) && (
            <button key={b.id + 't'} className="tip" aria-label={`Point “${name}”`} title="Drag to whoever is speaking" style={{ left: `${((r[0] + b.tx * r[2]) / W) * 100}%`, top: `${((r[1] + b.ty * r[3]) / H) * 100}%` }}
              onPointerDown={(e) => drag(e, r, (dx, dy) => setBubble(p, b.id, { tx: clamp(b.tx + dx), ty: clamp(b.ty + dy) }))}
              onKeyDown={(e) => arrows(e, (dx, dy) => setBubble(p, b.id, { tx: clamp(b.tx + dx), ty: clamp(b.ty + dy) }))} />
          ),
        ]
      }))}
    </div>
  )
}

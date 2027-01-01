import { useState } from 'react'
import { attempt, post } from './api'
import type { Picture } from './types'

const sides = ['left', 'top', 'right', 'bottom'] as const
type Side = (typeof sides)[number]
const names: Record<Side, string> = { left: 'Left', top: 'Top', right: 'Right', bottom: 'Bottom' }

/** Chooses where a picture grows, and shows how much. */
export function Extend({ pic, disabled, onDone }: { pic: Picture; disabled: boolean; onDone: () => void }) {
  const [on, setOn] = useState<Side[]>(['left', 'right'])
  const [by, setBy] = useState(25)
  const [words, setWords] = useState('')
  const { width, height } = pic.settings
  const add = Object.fromEntries(sides.map((x) => [x, on.includes(x) ? by : 0])) as Record<Side, number>
  const w = width * (1 + (add.left + add.right) / 100), h = height * (1 + (add.top + add.bottom) / 100)
  const large = Math.max(w, h) > 4096
  const send = () => attempt(async () => { await post(`images/${pic.id}/extend`, { ...add, words }); onDone() })
  return <>
    <div className="fit extend" style={{ aspectRatio: `${w} / ${h}`, ['--ratio' as string]: w / h }}>
      <img src={`/api/images/${pic.id}/file`} alt={pic.title} style={{ left: `${(width * add.left) / w}%`, top: `${(height * add.top) / h}%`, width: `${(width / w) * 100}%`, height: `${(height / h) * 100}%` }} />
    </div>
    <div className="paintbar">
      <div className="row wrap" role="group" aria-label="Sides to extend">
        {sides.map((x) => <button key={x} aria-pressed={on.includes(x)} onClick={() => setOn(on.includes(x) ? on.filter((y) => y !== x) : [...on, x])}>{names[x]}</button>)}
        <span className="grow" />
        <label className="switch">Add <select value={by} onChange={(e) => setBy(+e.target.value)}><option value={12}>a little</option><option value={25}>a quarter</option><option value={50}>half</option></select></label>
      </div>
      <form className="row" onSubmit={(e) => { e.preventDefault(); send() }}>
        <input aria-label="What should be there?" value={words} onChange={(e) => setWords(e.target.value)} placeholder="What should be there? Leave empty to let the scene go on" autoFocus />
        <button className="primary" disabled={disabled || !on.length || large} title={large ? 'The result would be larger than 4096 pixels' : ''}>Extend</button>
      </form>
    </div>
  </>
}

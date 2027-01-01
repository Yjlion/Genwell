import { attempt, post } from '../api'
import { Badge, Failed, Progress, type Stack } from '../Gallery'
import type { Picture, State } from '../types'
import { newID, shownAs, type Bubble, type Doc, type Kind, type Panel } from './page'

const kinds: [Kind, string][] = [['speech', 'Speech'], ['thought', 'Thought'], ['shout', 'Shout'], ['caption', 'Caption'], ['title', 'Title']]
const shots = ['Wide shot', 'Medium shot', 'Close-up', 'From above', 'From below']

type Props = {
  s: State; doc: Doc; panel: Panel; stack?: Stack; picture?: Picture; number: number; canDraw: boolean
  onChange: (c: Partial<Panel>) => void; onOpen: (id: string) => void; onDraw: () => void
}

export function PanelForm({ s, doc, panel: p, stack, picture, number, canDraw, onChange, onOpen, onDraw }: Props) {
  const magazine = doc.look === 'magazine'
  const offered = kinds.filter(([k]) => shownAs(k, doc.look) === k)
  const job = stack?.making ?? stack?.fixing
  const setBubble = (id: string, c: Partial<Bubble>) => onChange({ bubbles: p.bubbles.map((b) => (b.id === id ? { ...b, ...c } : b)) })
  const add = (kind: Kind) => onChange({ bubbles: [...p.bubbles, { id: newID(), kind, who: kind === 'caption' || kind === 'title' ? '' : p.cast[0] ?? '', text: kind === 'title' ? 'Title' : 'Write here', x: 0.5, y: 0.2, w: kind === 'title' ? 0.86 : 0.42, tx: 0.5, ty: 0.55, size: 1 }] })
  return <>
    <h3>Panel {number}</h3>
    {picture && <button className="shot" aria-label="Open the picture" title="Check, fix, paint and compare versions" onClick={() => onOpen(picture.id)}><img src={`/api/images/${picture.id}/thumb`} alt="" /><Badge pic={picture} checking={stack?.checking} /></button>}
    {job && (job.status === 'failed' ? <Failed job={job} /> : <div className="working"><div><Progress job={job} /></div><button onClick={() => attempt(() => post('cancel', { job: job.id }))}>Cancel</button></div>)}
    <button className={'wide' + (picture ? '' : ' primary')} disabled={!canDraw || (!!job && job.status !== 'failed')} onClick={onDraw}>{picture ? 'Draw again' : 'Draw this panel'}</button>
    {picture && <small>Open the picture to change, fix or paint it, or to go back to an earlier version.</small>}
    <div className="field"><label htmlFor="scene">What the picture shows</label>
      <textarea id="scene" rows={4} value={p.scene} onChange={(e) => onChange({ scene: e.target.value })} placeholder="Mira unties the boat in the rain, looking over her shoulder" /></div>
    <div className="field"><label htmlFor="shot">View</label>
      <input id="shot" list="shots" value={p.shot} onChange={(e) => onChange({ shot: e.target.value })} placeholder="Wide shot" /><datalist id="shots">{shots.map((x) => <option key={x} value={x} />)}</datalist></div>
    {doc.cast.length > 0 && <div className="field"><span>Who is in it</span><div className="chips">
      {doc.cast.filter((c) => c.name).map((c) => { const on = p.cast.includes(c.name); return <button key={c.id} aria-pressed={on} onClick={() => onChange({ cast: on ? p.cast.filter((x) => x !== c.name) : [...p.cast, c.name] })}>{c.name}</button> })}
    </div></div>}
    <div className="field">
      <span>Lettering</span>
      {p.bubbles.map((b) => (
        <div key={b.id} className="bubble">
          <div className="row">
            <select aria-label="Kind" value={shownAs(b.kind, doc.look)} onChange={(e) => setBubble(b.id, { kind: e.target.value as Kind })}>{offered.map(([k, n]) => <option key={k} value={k}>{n}</option>)}</select>
            <button className="quiet small" onClick={() => onChange({ bubbles: p.bubbles.filter((x) => x.id !== b.id) })}>Remove</button>
          </div>
          <textarea aria-label="Text" rows={2} value={b.text} onChange={(e) => setBubble(b.id, { text: e.target.value })} />
          <label className="row"><small>Width</small><input type="range" min={0.15} max={0.95} step={0.01} value={b.w} onChange={(e) => setBubble(b.id, { w: +e.target.value })} /></label>
          <label className="row"><small>Size</small><input type="range" min={0.6} max={2} step={0.05} value={b.size} onChange={(e) => setBubble(b.id, { size: +e.target.value })} /></label>
        </div>
      ))}
      <div className="chips">{offered.map(([k, n]) => <button key={k} onClick={() => add(k)}>+ {n}</button>)}</div>
      {p.bubbles.length > 0 && <small>{magazine ? 'Drag the captions on the page to move them.' : 'Drag the bubbles on the page, and their tips to whoever is speaking.'}</small>}
    </div>
    <details open={!!p.prompt || undefined}>
      <summary>Write the prompt myself</summary>
      <div className="field">
        <textarea aria-label="Own prompt" rows={5} value={p.prompt} onChange={(e) => onChange({ prompt: e.target.value })} />
        <small>Used as it is, instead of the description, cast and style.</small>
        {picture?.prompt && !p.prompt && <button className="small" onClick={() => onChange({ prompt: picture.prompt })}>Start from the last prompt</button>}
        {s.conn.usesNegative && p.prompt && <small>The usual negative prompt is added.</small>}
      </div>
    </details>
  </>
}

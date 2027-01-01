import { useState } from 'react'
import type { Lore } from './types'

const words = (t: string) => t.split(/[,;\n]/).map((w) => w.trim()).filter(Boolean)
const blank: Lore = { name: '', keys: [], text: '' }

/** The entries of a lorebook. Each change is passed on by itself: the place of the entry (one past the last for a new one), and what it is now, or null to delete it. */
export function LoreList({ list, onChange }: { list: Lore[]; onChange: (at: number, was: string, now: Lore | null) => Promise<unknown> | void }) {
  const [open, setOpen] = useState<number | 'new' | null>(null)
  const [was, setWas] = useState('') // its name when it was opened
  const edit = (at: number | 'new') => { setWas(at === 'new' ? '' : list[at].name); setOpen(at) }
  const save = async (now: Lore | null) => { if (await onChange(open === 'new' ? list.length : open!, was, now) !== undefined) setOpen(null) }
  return (
    <div className="lore">
      {!!list.length && <ul aria-label="Lorebook entries">
        {list.map((e, at) => (
          <li key={at} className={e.off ? 'off' : ''}>
            {open === at ? <Entry start={e} onSave={save} onCancel={() => setOpen(null)} /> : <>
              <div className="row">
                <b>{e.name || e.keys[0] || 'Unnamed'}</b>
                <small className="grow">{e.off ? 'Off' : e.always ? 'Always used' : ''}</small>
                <button type="button" className="quiet small" aria-label={`Edit entry ${e.name || at + 1}`} onClick={() => edit(at)}>Edit</button>
              </div>
              <p>{e.text}</p>
              {!e.always && <small>{e.keys.length ? `Comes up with: ${e.keys.join(', ')}` : 'No words bring this up, so it is never used.'}</small>}
            </>}
          </li>
        ))}
      </ul>}
      {open === 'new' ? <div className="new"><Entry start={blank} onSave={save} onCancel={() => setOpen(null)} /></div>
        : <button type="button" onClick={() => edit('new')}>Add an entry</button>}
    </div>
  )
}

function Entry({ start, onSave, onCancel }: { start: Lore; onSave: (e: Lore | null) => void; onCancel: () => void }) {
  const [e, setE] = useState(start)
  const [keys, setKeys] = useState(start.keys.join(', '))
  const [also, setAlso] = useState((start.also ?? []).join(', '))
  const now = { ...e, name: e.name.trim(), text: e.text.trim(), keys: words(keys), also: words(also) }
  const ready = !!now.name && !!now.text && (now.always || now.keys.length > 0)
  return (
    <div className="entry">
      <label className="field"><span>Name of the entry</span><input value={e.name} autoFocus onChange={(x) => setE({ ...e, name: x.target.value })} placeholder="The Grey Gull" /></label>
      <label className="field"><span>What is true about it</span><textarea rows={4} value={e.text} onChange={(x) => setE({ ...e, text: x.target.value })} /></label>
      <label className="switch"><input type="checkbox" checked={!!e.always} onChange={(x) => setE({ ...e, always: x.target.checked })} />Always use it</label>
      {!e.always && <label className="field"><span>Words that bring it up</span><input value={keys} onChange={(x) => setKeys(x.target.value)} placeholder="ship, Gull" /><small>Separated by commas. It is used when the latest messages have one of them.</small></label>}
      {!e.always && !!start.also?.length && <label className="field"><span>Only together with one of</span><input value={also} onChange={(x) => setAlso(x.target.value)} /></label>}
      <label className="switch"><input type="checkbox" checked={!e.off} onChange={(x) => setE({ ...e, off: !x.target.checked })} />Entry is on</label>
      <div className="row">
        <button type="button" className="primary" disabled={!ready} onClick={() => onSave(now)}>Save entry</button>
        <button type="button" onClick={onCancel}>Cancel</button>
        <span className="grow" />
        {start !== blank && <button type="button" className="quiet" onClick={() => confirm(`Delete the entry ${start.name}?`) && onSave(null)}>Delete entry</button>}
      </div>
    </div>
  )
}

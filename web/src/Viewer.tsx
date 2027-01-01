import { useEffect, useRef, useState, type PointerEvent } from 'react'
import { attempt, post, say, toTrash } from './api'
import { Dialog } from './Connect'
import { InCollections } from './Collections'
import { Extend } from './Extend'
import { Badge, Failed, Progress, type Stack } from './Gallery'
import type { Box, Picture, Proposal, State } from './types'

type Tool = 'look' | 'compare' | 'paint' | 'extend'

export function Viewer({ s, all, shown, id, onOpen, onReuse, use }: { s: State; all: Stack[]; shown: Stack[]; id: string; onOpen: (id: string | null) => void; onReuse?: (p: Picture) => void; use?: { label: string; chosen?: string; onUse: (p: Picture) => void } }) {
  const at = all.findIndex((x) => x.versions.some((v) => v.id === id))
  const st = all[at]
  const pic = st?.versions.find((v) => v.id === id)
  const [tool, setTool] = useState<Tool>('look')
  const [box, setBox] = useState<Box | undefined>()
  const [words, setWords] = useState('')
  const count = useRef(0)

  useEffect(() => { setTool('look'); setBox(undefined); setWords('') }, [id])
  // When a fix of what is on screen arrives, show it.
  useEffect(() => {
    if (!st) return
    const last = st.versions.at(-1)!
    if (count.current && st.versions.length > count.current && last.parent === id) onOpen(last.id)
    count.current = st.versions.length
  }, [st?.versions.length])
  useEffect(() => { count.current = st?.versions.length ?? 0 }, [st?.key])

  const go = (d: number) => {
    // Walks the full list, so that it still works if this picture no longer matches the filter.
    for (let i = at + d; i >= 0 && i < all.length; i += d) if (all[i].versions.length && shown.includes(all[i])) return onOpen(all[i].versions.at(-1)!.id)
  }
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest('input, textarea, select') || tool === 'paint' || tool === 'extend') return
      if (e.key === 'ArrowLeft') go(-1)
      if (e.key === 'ArrowRight') go(1)
    }
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  })
  if (!st || !pic) return null
  const parent = s.images.find((i) => i.id === pic.parent)
  const online = s.conn.status === 'online'
  const job = st.fixing
  const longest = Math.max(pic.settings.width, pic.settings.height)
  const { maxSide, name, wordsOnly } = s.conn.profile
  const tooLarge = longest > 1365 ? 'Too large for the image model. Load an upscaler in koboldcpp to go further.'
    : maxSide && longest * 1.5 > maxSide ? `${name} draws larger pictures badly. Load an upscaler in koboldcpp to make this one larger.` : ''
  const upscale = (times: number) => attempt(() => post(`images/${pic.id}/upscale`, { times }))

  return (
    <Dialog title={pic.title} onClose={() => onOpen(null)}>
      <div className="viewer">
        <div className="canvas">
          {tool === 'compare' && parent ? <Compare before={parent} after={pic} />
            : tool === 'paint' ? <Paint key={pic.id} pic={pic} box={box} words={words} onWords={setWords} disabled={!online} onDone={() => setTool('look')} />
            : tool === 'extend' ? <Extend key={pic.id} pic={pic} disabled={!online || !!job} onDone={() => setTool('look')} />
            : <Picture pic={pic} />}
          <div className="tools">
            <button onClick={() => go(-1)}>Previous</button>
            <button onClick={() => go(1)}>Next</button>
            <span className="grow" />
            {parent && <button aria-pressed={tool === 'compare'} onClick={() => setTool(tool === 'compare' ? 'look' : 'compare')}>Before and after</button>}
            <button aria-pressed={tool === 'paint'} disabled={wordsOnly} title={wordsOnly ? `${s.conn.caps.imageModel} draws from words only, and cannot change a picture` : ''} onClick={() => { setBox(undefined); setTool(tool === 'paint' ? 'look' : 'paint') }}>Paint an area to redo</button>
            <button aria-pressed={tool === 'extend'} disabled={wordsOnly} title={wordsOnly ? `${s.conn.caps.imageModel} draws from words only, and cannot change a picture` : 'Add more around the picture'} onClick={() => setTool(tool === 'extend' ? 'look' : 'extend')}>Extend</button>
          </div>
        </div>

        <div className="info">
          {st.versions.length > 1 && (
            <div className="versions" role="group" aria-label="Versions">
              {st.versions.map((v, n) => (
                <button key={v.id} aria-pressed={v.id === id} onClick={() => onOpen(v.id)} title={v.fixNote || 'Original'}>
                  <img src={`/api/images/${v.id}/thumb`} alt="" /><span>{n ? `Version ${n + 1}` : 'Original'}</span>
                </button>
              ))}
            </div>
          )}
          {pic.fixNote && <p className="hint">{pic.fixNote}</p>}

          {job && (job.status === 'failed' ? <Failed job={job} /> : (
            <div className="working">
              {job.progress?.preview && <img src={job.progress.preview} alt="" />}
              <div><b>Making a new version</b><Progress job={job} /></div>
              <button onClick={() => attempt(() => post('cancel', { job: job.id }))}>Cancel</button>
            </div>
          ))}

          <CheckPanel s={s} st={st} pic={pic} onAdjust={(p) => { setBox(p.box); setWords(p.areaPrompt ?? ''); setTool('paint') }} />

          {tool !== 'paint' && tool !== 'extend' && <EditWords key={pic.id} s={s} pic={pic} />}

          {use && <button className="primary" disabled={use.chosen === pic.id} onClick={() => use.onUse(pic)}>{use.chosen === pic.id ? 'In use' : use.label}</button>}
          <div className="row wrap">
            <button aria-pressed={!!pic.favourite} onClick={() => attempt(() => post('favourite', { ids: [pic.id], on: !pic.favourite }))}><span aria-hidden="true">{pic.favourite ? '★' : '☆'}</span> Favourite</button>
            {pic.prompt && <>
              <button disabled={!online} onClick={() => attempt(async () => { await post(`images/${pic.id}/more`, { count: 4 }); say('Four more are on their way') })}>More like this</button>
              {onReuse && <button title="Put its idea, prompt, shape and seed back in the form" onClick={() => onReuse(pic)}>Use again</button>}
            </>}
            {online && s.conn.caps.kind === 'kobold' && (s.conn.caps.upscaler
              ? [2, 4].map((n) => <button key={n} disabled={!!job || longest * n > 4096} title={longest * n > 4096 ? 'The result would be larger than 4096 pixels' : ''} onClick={() => upscale(n)}>Upscale {n}×</button>)
              : s.conn.caps.image && <button disabled={!!job || !!tooLarge} title={tooLarge || 'The image model redraws it, so small details may change. With an upscaler in koboldcpp, they stay the same.'} onClick={() => upscale(0)}>Upscale 1.5×</button>)}
            <a className="button" href={`/api/images/${pic.id}/file`} download={fileName(pic)}>Download</a>
            <button onClick={() => attempt(() => post(`images/${pic.id}/reveal`))}>Show file</button>
            <button onClick={() => attempt(() => toTrash('delete', { ids: [pic.id] }, 'The picture is in the trash'))}>Delete</button>
          </div>

          <InCollections s={s} ids={st.versions.map((v) => v.id)} has={st.versions.flatMap((v) => v.collections ?? [])} />

          {(pic.settings.steps > 0 || pic.model) && <details>
            <summary>How it was made</summary>
            <dl>
              {pic.prompt && <><dt>Prompt</dt><dd>{pic.prompt}</dd></>}
              {pic.negative && <><dt>Kept out</dt><dd>{pic.negative}</dd></>}
              <dt>Model</dt><dd>{pic.model}</dd>
              <dt>Settings</dt><dd>{pic.settings.width} × {pic.settings.height}{pic.settings.steps > 0 && `, ${pic.settings.steps} steps, CFG ${pic.settings.cfg}`}{pic.settings.guidance ? `, guidance ${pic.settings.guidance}` : ''}{pic.settings.sampler ? `, ${pic.settings.sampler}` : ''}</dd>
              <dt>Seed</dt><dd>{pic.seed}</dd>
            </dl>
            {pic.prompt && <button className="quiet" onClick={() => navigator.clipboard.writeText(pic.prompt).then(() => say('Prompt copied'))}>Copy prompt</button>}
          </details>}
        </div>
      </div>
    </Dialog>
  )
}

/** What a downloaded copy is called. */
export const fileName = (p: Picture) => (p.title.replace(/\.(png|jpe?g|webp|gif|avif|bmp)$/i, '').replace(/[\\/:*?"<>|]+/g, ' ').trim() || 'picture') + '.png'

const fit = (p: Picture) => ({ aspectRatio: `${p.settings.width} / ${p.settings.height}`, ['--ratio' as string]: p.settings.width / p.settings.height })

function Picture({ pic }: { pic: Picture }) {
  const spots = pic.check?.issues.filter((i) => i.local) ?? []
  return (
    <div className="fit" style={fit(pic)}>
      <img src={`/api/images/${pic.id}/file`} alt={pic.title} />
      {spots.map((i, n) => <i key={n} className="spot" title={i.problem} style={{ left: `${i.box.left}%`, top: `${i.box.top}%`, right: `${100 - i.box.right}%`, bottom: `${100 - i.box.bottom}%` }} />)}
    </div>
  )
}

function Compare({ before, after }: { before: Picture; after: Picture }) {
  const [x, setX] = useState(50)
  // An extended picture shows the one it was made from where it was.
  const { extended: e, settings: { width: w, height: h } } = after
  const inside = e && { left: `${(e.left / w) * 100}%`, top: `${(e.top / h) * 100}%`, width: `${(1 - (e.left + e.right) / w) * 100}%`, height: `${(1 - (e.top + e.bottom) / h) * 100}%` }
  return (
    <div className="fit compare" style={fit(after)}>
      <img src={`/api/images/${after.id}/file`} alt="After" />
      <div className="before" style={{ clipPath: `inset(0 ${100 - x}% 0 0)` }}><img src={`/api/images/${before.id}/file`} alt="Before" style={inside} /></div>
      <i style={{ left: `${x}%` }} />
      <span className="badge l">Before</span><span className="badge r">After</span>
      <input type="range" min={0} max={100} value={x} onChange={(e) => setX(+e.target.value)} aria-label="Move between before and after" />
    </div>
  )
}

function CheckPanel({ s, st, pic, onAdjust }: { s: State; st: Stack; pic: Picture; onAdjust: (p: Proposal) => void }) {
  const [p, setP] = useState(pic.check?.proposal)
  useEffect(() => setP(pic.check?.proposal), [pic.check])
  const c = pic.check
  const vision = s.conn.status === 'online' && s.conn.caps.vision
  const checking = st.checking?.imageId === pic.id
  const action = { edit: 'Edits the picture', area: 'Redraws one area', reprompt: 'Makes a new picture', redraw: 'Redraws the picture' }
  return (
    <section className="check">
      <div className="row">
        {c || checking ? <Badge pic={pic} checking={st.checking} /> : <span className="hint">Not checked yet</span>}
        <span className="grow" />
        <button className="quiet" disabled={!vision || checking} title={vision ? '' : 'Needs a vision model in koboldcpp, or an online service'} onClick={() => attempt(() => post(`images/${pic.id}/check`))}>{c ? 'Check again' : 'Check'}</button>
      </div>
      {c?.status === 'failed' && <p className="hint">{c.error}.</p>}
      {c?.summary && <p>{c.summary}</p>}
      {!!c?.issues.length && <ul>{c.issues.map((i, n) => <li key={n}>{i.problem}{i.confidence === 'low' && <small> (not sure)</small>}</li>)}</ul>}
      {p && (
        <div className="proposal">
          <h3>{action[p.kind]}</h3>
          <p className="hint">{p.why}{p.change ? ' ' + p.change : ''}</p>
          {p.kind === 'edit' && <textarea aria-label="Instruction" rows={3} value={p.instruction} onChange={(e) => setP({ ...p, instruction: e.target.value })} />}
          {p.kind === 'area' && <textarea aria-label="What the area should show" rows={2} value={p.areaPrompt} onChange={(e) => setP({ ...p, areaPrompt: e.target.value })} />}
          {(p.kind === 'redraw' || (p.kind === 'reprompt' && !p.newSeed)) && <textarea aria-label="New prompt" rows={6} value={p.prompt ?? ''} onChange={(e) => setP({ ...p, prompt: e.target.value })} />}
          <div className="row">
            <button className="primary" disabled={s.conn.status !== 'online' || !!st.fixing} onClick={() => attempt(() => post(`images/${pic.id}/fix`, p))}>Fix</button>
            {p.kind === 'area' && <button onClick={() => onAdjust(p)}>Adjust the area</button>}
          </div>
        </div>
      )}
    </section>
  )
}

function EditWords({ s, pic }: { s: State; pic: Picture }) {
  const [words, setWords] = useState('')
  const { edits, wordsOnly } = s.conn.profile
  const stuck = wordsOnly && pic.mode === 'import'
  const send = () => attempt(async () => { await post(`images/${pic.id}/edit`, { words }); setWords('') })
  return (
    <form className="field" onSubmit={(e) => { e.preventDefault(); if (words.trim()) send() }}>
      <label htmlFor="words">Change something</label>
      <div className="row"><input id="words" value={words} onChange={(e) => setWords(e.target.value)} placeholder="Make it night" disabled={stuck} /><button disabled={stuck || !words.trim() || s.conn.status !== 'online'}>Change</button></div>
      <small>{edits ? 'Edits this picture and keeps the rest.'
        : stuck ? `${s.conn.caps.imageModel} draws from words only, and cannot change your picture. Choose another image model under Connection.`
        : wordsOnly ? `${s.conn.caps.imageModel} draws from words only, so this makes a similar picture with a changed prompt.`
        : pic.mode === 'import' ? 'Redraws your picture with this change, so details everywhere will shift. To keep the rest exactly, paint an area instead.'
        : `${s.conn.profile.name} cannot edit pictures, so this makes a similar one with a changed prompt. To keep the rest exactly, paint an area instead.`}</small>
    </form>
  )
}

function Paint({ pic, box, words, onWords, onDone, disabled }: { pic: Picture; box?: Box; words: string; onWords: (w: string) => void; onDone: () => void; disabled: boolean }) {
  const ref = useRef<HTMLCanvasElement>(null)
  const [size, setSize] = useState(12)
  const [erase, setErase] = useState(false)
  const [alot, setAlot] = useState(false)
  const [marked, setMarked] = useState(!!box)
  const last = useRef<[number, number] | null>(null)
  const { width: w, height: h } = pic.settings

  useEffect(() => {
    const c = ref.current!.getContext('2d')!
    c.clearRect(0, 0, w, h)
    if (!box) return
    c.fillStyle = '#f2c14e'
    c.beginPath()
    c.roundRect((box.left * w) / 100, (box.top * h) / 100, ((box.right - box.left) * w) / 100, ((box.bottom - box.top) * h) / 100, Math.min(w, h) / 40)
    c.fill()
  }, [box])

  function stroke(e: PointerEvent<HTMLCanvasElement>) {
    const r = e.currentTarget.getBoundingClientRect()
    const p: [number, number] = [((e.clientX - r.left) / r.width) * w, ((e.clientY - r.top) / r.height) * h]
    const c = ref.current!.getContext('2d')!
    c.globalCompositeOperation = erase ? 'destination-out' : 'source-over'
    c.strokeStyle = '#f2c14e'
    c.lineCap = c.lineJoin = 'round'
    c.lineWidth = (size / 100) * Math.min(w, h)
    c.beginPath()
    c.moveTo(...(last.current ?? p))
    c.lineTo(p[0] + (last.current ? 0 : 0.1), p[1]) // a line without length would leave no dot
    c.stroke()
    last.current = p
    if (!erase) setMarked(true)
  }

  async function send() {
    const src = ref.current!.getContext('2d')!.getImageData(0, 0, w, h)
    let any = false
    for (let i = 0; i < src.data.length; i += 4) {
      const on = src.data[i + 3] > 127
      any ||= on
      src.data[i] = src.data[i + 1] = src.data[i + 2] = on ? 255 : 0
      src.data[i + 3] = 255
    }
    if (!any) return say('Paint over the part to redo first', true)
    const out = document.createElement('canvas')
    out.width = w
    out.height = h
    out.getContext('2d')!.putImageData(src, 0, 0)
    const ok = await attempt(() => post(`images/${pic.id}/edit`, { words, aLot: alot, mask: out.toDataURL('image/png').split(',')[1] }))
    if (ok) onDone()
  }

  return (
    <>
      <div className="fit" style={fit(pic)}>
        <img src={`/api/images/${pic.id}/file`} alt={pic.title} draggable={false} />
        <canvas ref={ref} width={w} height={h} aria-label="Paint over the part to redo"
          onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); last.current = null; stroke(e) }}
          onPointerMove={(e) => e.buttons === 1 && stroke(e)} onPointerUp={() => (last.current = null)} />
      </div>
      <div className="paintbar">
        <div className="row wrap">
          <button aria-pressed={!erase} onClick={() => setErase(false)}>Brush</button>
          <button aria-pressed={erase} onClick={() => setErase(true)}>Eraser</button>
          <button onClick={() => { ref.current!.getContext('2d')!.clearRect(0, 0, w, h); setMarked(false) }}>Clear</button>
          <label className="switch">Size<input type="range" min={3} max={40} value={size} onChange={(e) => setSize(+e.target.value)} /></label>
          <span className="grow" />
          <label className="switch">Change it <select value={alot ? 1 : 0} onChange={(e) => setAlot(e.target.value === '1')}><option value={0}>a little</option><option value={1}>a lot</option></select></label>
        </div>
        <form className="row" onSubmit={(e) => { e.preventDefault(); send() }}>
          <input aria-label="What should this area show?" value={words} onChange={(e) => onWords(e.target.value)} placeholder="What should this area show?" autoFocus />
          <button className="primary" disabled={disabled || !words.trim() || !marked}>Redo this area</button>
        </form>
      </div>
    </>
  )
}

import { useState } from 'react'
import { attempt, post, toTrash } from './api'
import { AddTo, collect, Manage } from './Collections'
import type { Job, Picture, State } from './types'

/** All versions of one picture, oldest first, plus whatever is happening to it. */
export type Stack = { key: string; batch: string; index: number; versions: Picture[]; making?: Job; fixing?: Job; checking?: Job }

export function stacks(images: Picture[], jobs: Job[]): Stack[] {
  const map = new Map<string, Stack>()
  const at = (batch: string, index: number) => {
    const key = batch + '/' + index
    if (!map.has(key)) map.set(key, { key, batch, index, versions: [] })
    return map.get(key)!
  }
  // Newest batches first; queued work has no picture yet, so it leads.
  for (const j of jobs) if (j.kind === 'image') at(j.batch, j.index).making = j
  const known = new Set(images.map((i) => i.batch))
  const fresh = [...map.values()].filter((s) => !known.has(s.batch)).map((s) => s.batch)
  for (const i of images) at(i.batch, i.index).versions.push(i)
  for (const j of jobs) {
    if (j.kind === 'fix') at(j.batch, j.index).fixing = j
    if (j.kind === 'check') at(j.batch, j.index).checking = j
  }
  const age = new Map<string, number>()
  for (const i of images) age.set(i.batch, Math.min(age.get(i.batch) ?? Infinity, Date.parse(i.created)))
  fresh.forEach((b) => age.has(b) || age.set(b, 1e15 + fresh.indexOf(b)))
  const list = [...map.values()].filter((s) => s.versions.length || s.making)
  list.forEach((s) => s.versions.sort((a, b) => Date.parse(a.created) - Date.parse(b.created)))
  return list.sort((a, b) => age.get(b.batch)! - age.get(a.batch)! || a.batch.localeCompare(b.batch) || a.index - b.index)
}

export function Badge({ pic, checking }: { pic: Picture; checking?: Job }) {
  if (checking && checking.imageId === pic.id) return <span className="badge">{checking.status === 'running' ? 'Checking…' : 'Check waiting'}</span>
  if (!pic.check) return null
  if (pic.check.status === 'failed') return <span className="badge" title={pic.check.error}>Not checked</span>
  const n = pic.check.issues.length
  return n ? <span className="badge warn">{n === 1 ? '1 issue' : `${n} issues`}</span> : <span className="badge good">No issues found</span>
}

export function Progress({ job }: { job: Job }) {
  const p = job.progress
  const text = job.status === 'queued' ? 'Waiting' : job.status === 'paused' ? 'Paused' : p?.note ?? (p?.steps ? `Step ${p.step} of ${p.steps}` : 'Starting')
  const eta = job.status === 'running' && p && p.eta > 1 ? `, ${p.eta > 90 ? Math.round(p.eta / 60) + ' min' : Math.round(p.eta) + ' s'} left` : ''
  return <div className="progress"><div><i style={{ width: `${Math.round((p?.fraction ?? 0) * 100)}%` }} /></div><span>{text}{eta}</span></div>
}

const PAGE = 30

/** What the gallery shows. picked holds stack keys while selecting, and is null otherwise. */
export type Filter = { text: string; favourites: boolean; everything: boolean; collection: string; picked: Set<string> | null }
export const noFilter: Filter = { text: '', favourites: false, everything: false, collection: '', picked: null }

export function matches(st: Stack, f: Filter) {
  if (f.favourites && !st.versions.some((v) => v.favourite)) return false
  if (f.collection && !st.versions.some((v) => v.collections?.includes(f.collection))) return false
  const words = f.text.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return true
  const text = [st.making?.title, st.making?.prompt, ...st.versions.flatMap((v) => [v.title, v.request, v.prompt, v.model])].join(' ').toLowerCase()
  return words.every((w) => text.includes(w))
}

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

export function Finder({ s, shown, filter, onFilter, others }: { s: State; shown: Stack[]; filter: Filter; onFilter: (f: Filter) => void; others: boolean }) {
  const { picked } = filter
  const able = shown.filter((st) => st.versions.length)
  const chosen = able.filter((st) => picked?.has(st.key)) // only what can be seen
  const files = chosen.flatMap((st) => st.versions)
  const starred = chosen.length > 0 && chosen.every((st) => st.versions.some((v) => v.favourite))
  const inside = s.collections.find((c) => c.id === filter.collection)
  const pick = (p: Set<string> | null) => onFilter({ ...filter, picked: p })

  const favourite = () => attempt(() => post('favourite', { ids: starred ? files.map((v) => v.id) : chosen.map((st) => st.versions.at(-1)!.id), on: !starred }))
  const remove = () => {
    const extra = files.length > chosen.length ? `, with all their versions (${files.length} files)` : ''
    const done = `${count(chosen.length, 'picture')}${extra} ${files.length === 1 ? 'is' : 'are'} in the trash`
    attempt(async () => { await toTrash('delete', { ids: files.map((v) => v.id) }, done); pick(null) })
  }
  return (
    <div className="finder">
      <input type="search" aria-label="Search pictures" placeholder="Search pictures" value={filter.text} onChange={(e) => onFilter({ ...filter, text: e.target.value })} />
      <button aria-pressed={filter.favourites} onClick={() => onFilter({ ...filter, favourites: !filter.favourites })}>Favourites</button>
      {others && <button aria-pressed={filter.everything} title="Also show avatars, comic panels and pictures from chats" onClick={() => onFilter({ ...filter, everything: !filter.everything })}>From all apps</button>}
      {s.collections.length > 0 && <select aria-label="Collection" value={filter.collection} onChange={(e) => onFilter({ ...filter, collection: e.target.value })}><option value="">All collections</option>{s.collections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select>}
      {inside && !picked && <Manage c={inside} onGone={() => onFilter({ ...filter, collection: '' })} />}
      <span className="grow" />
      {picked ? <>
        <span className="hint" role="status">{chosen.length} selected</span>
        <button onClick={() => pick(chosen.length === able.length ? new Set() : new Set(able.map((st) => st.key)))}>{able.length && chosen.length === able.length ? 'Select none' : `Select all ${able.length}`}</button>
        <button disabled={!chosen.length} onClick={favourite}>{starred ? 'Remove from favourites' : 'Add to favourites'}</button>
        <AddTo s={s} ids={files.map((v) => v.id)} disabled={!chosen.length} />
        {inside && <button disabled={!chosen.length} onClick={() => collect(inside, files.map((v) => v.id), false)}>Take out of {inside.name}</button>}
        <button disabled={!chosen.length} onClick={remove}>Delete selected</button>
        <button className="primary" onClick={() => pick(null)}>Done</button>
      </> : <button onClick={() => pick(new Set())}>Select</button>}
    </div>
  )
}

export function Gallery({ s, all, filter, onFilter, onOpen, empty }: { s: State; all: Stack[]; filter: Filter; onFilter: (f: Filter) => void; onOpen: (id: string) => void; empty: boolean }) {
  const [limit, setLimit] = useState(PAGE)
  const { picked } = filter
  const toggle = picked && ((key: string) => {
    const next = new Set(picked)
    if (!next.delete(key)) next.add(key)
    onFilter({ ...filter, picked: next })
  })
  const batches: Stack[][] = []
  for (const st of all) {
    if (batches.at(-1)?.[0].batch === st.batch) batches.at(-1)!.push(st)
    else batches.push([st])
  }
  if (!batches.length) {
    if (filter.text.trim() || filter.favourites || filter.collection) {
      return <div className="empty"><h2>No pictures match</h2><p>{filter.favourites ? 'Open a picture and press Favourite to keep it here.' : filter.collection && !filter.text.trim() ? 'Select pictures and add them to this collection.' : 'Try fewer or different words.'}</p><button onClick={() => onFilter({ ...filter, text: '', favourites: false, collection: '' })}>Show everything</button></div>
    }
    return empty ? (
      <div className="empty">
        <h2>Your pictures appear here</h2>
        <p>Describe an idea on the left and press <b>Generate</b>. <b>Improve my prompt</b> first rewrites it the way {s.conn.caps.image && s.conn.status === 'online' ? s.conn.profile.name : 'your image model'} likes it.</p>
        <p>To change a photo or drawing of your own, press <b>Add a picture</b>, or drop it here.</p>
      </div>
    ) : null
  }
  return (
    <>
      {batches.slice(0, limit).map((b) => {
        const pic = b.find((x) => x.versions.length)?.versions[0]
        const active = b.some((x) => x.making && x.making.status !== 'failed')
        const mode = pic?.mode === 'sequence' ? 'Sequence' : pic?.mode === 'variations' ? 'Variations' : ''
        const own = pic?.mode === 'import' && 'Your picture'
        return (
          <section className="batch" key={b[0].batch}>
            <header>
              <h3 title={pic?.request || pic?.title}>{pic ? pic.request || pic.title : b[0].making?.title}</h3>
              <span>{[mode, own, pic && when(pic.created)].filter(Boolean).join(', ')}</span>
              {active && <button className="quiet" onClick={() => attempt(() => post('cancel', { batch: b[0].batch }))}>Stop</button>}
            </header>
            <div className="grid">{b.map((st) => <Tile key={st.key} st={st} titled={!!mode} onOpen={onOpen} picked={picked?.has(st.key)} onPick={toggle} />)}</div>
          </section>
        )
      })}
      {batches.length > limit && <button className="more" onClick={() => setLimit(limit + PAGE)}>Show older pictures</button>}
    </>
  )
}

function Tile({ st, titled, onOpen, picked, onPick }: { st: Stack; titled: boolean; onOpen: (id: string) => void; picked?: boolean; onPick: ((key: string) => void) | null }) {
  const pic = st.versions.at(-1)
  const job = st.making ?? st.fixing
  const size = pic?.settings ?? st.making!
  const ratio = size.width / size.height
  return (
    <figure className={'tile' + (picked ? ' picked' : '')} style={{ width: Math.round(230 * Math.sqrt(ratio)), }}>
      <div className="frame" style={{ aspectRatio: `${size.width} / ${size.height}` }}>
        {pic && <button className="open" onClick={() => onOpen(pic.id)} aria-label={`Open ${pic.title}`}><img src={`/api/images/${pic.id}/thumb`} alt={pic.title} loading="lazy" /></button>}
        {job?.status === 'running' && job.progress?.preview && <img className="preview" src={job.progress.preview} alt="" />}
        {job && job.status !== 'failed' && <Progress job={job} />}
        {job?.status === 'failed' && <Failed job={job} />}
        {pic && onPick && <button className="pick" role="checkbox" aria-checked={!!picked} aria-label={`Select ${pic.title}`} onClick={() => onPick(st.key)}><i>{picked && '✓'}</i></button>}
        {st.versions.some((v) => v.favourite) && <span className="badge star" title="Favourite" role="img" aria-label="Favourite">★</span>}
        {pic && !job && <div className="badges"><Badge pic={pic} checking={st.checking} />{st.versions.length > 1 && <span className="badge">{st.versions.length} versions</span>}</div>}
      </div>
      {titled && <figcaption>{st.index + 1}. {pic?.title ?? st.making?.title}</figcaption>}
    </figure>
  )
}

export function Failed({ job }: { job: Job }) {
  return (
    <div className="failed">
      <p>{job.error}</p>
      <div className="row"><button onClick={() => attempt(() => post('retry', { job: job.id }))}>Try again</button><button onClick={() => attempt(() => post('cancel', { job: job.id }))}>Dismiss</button></div>
    </div>
  )
}

function when(iso: string) {
  const d = new Date(iso)
  const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  return d.toDateString() === new Date().toDateString() ? time : d.toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric' })
}

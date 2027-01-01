import { attempt, post } from './api'
import { Dialog } from './Connect'
import { Progress } from './Gallery'
import { appOf, apps, go } from './nav'
import { LastTime } from './Shared'
import { OverLimit } from './Data'
import type { Done, Job, State } from './types'

const what = (j: Job | Done) => {
  const app = j.app && apps.find((a) => a.id === appOf(j.app))?.name
  const kind = { image: 'New picture', fix: 'New version', check: 'Check' }[j.kind]
  return app ? `${kind}, ${app}` : kind
}
const outcomes = { done: 'Done', failed: 'Failed', stopped: 'Stopped' }

/** What is waiting, and what is over since Genwell started. */
export function Jobs({ s, onClose }: { s: State; onClose: () => void }) {
  const pending = s.jobs.filter((j) => j.status !== 'failed' && j.status !== 'paused').sort((a, b) => Number(b.status === 'running') - Number(a.status === 'running'))
  const over = [...s.done].reverse()

  /** Where its picture can be seen, if that still exists. */
  const place = (d: Done): (() => void) | undefined => {
    if (!d.picture || !s.images.some((i) => i.id === d.picture)) return
    if (!d.app) return () => go('images', d.picture)
    const owners = { characters: s.characters, chat: s.chats, assistant: s.chats, comics: s.comics }[d.app]
    return owners?.some((o) => o.id === d.owner) ? () => go(appOf(d.app), d.owner) : undefined
  }

  return (
    <Dialog title="Jobs" side onClose={onClose}>
      <LastTime s={s} />
      <OverLimit s={s} />
      <section className="jobs" aria-label="Pending">
        <header><h3>Pending ({pending.length})</h3><button disabled={!pending.length} onClick={() => attempt(() => post('cancel'))}>Stop all</button></header>
        {!pending.length && <p className="hint">Nothing is waiting.</p>}
        <ul>
          {pending.map((j) => (
            <li key={j.id}>
              <div><b title={j.title}>{j.title}</b><small>{what(j)}</small><Progress job={j} /></div>
              <button className="small" aria-label={`Stop ${j.title}`} onClick={() => attempt(() => post('cancel', { job: j.id }))}>Stop</button>
            </li>
          ))}
        </ul>
      </section>
      <section className="jobs" aria-label="Completed">
        <header><h3>Completed ({over.length})</h3></header>
        <p className="hint">{over.length ? 'Since Genwell started, newest first.' : 'Nothing has finished since Genwell started.'}</p>
        <ul>
          {over.map((d) => {
            const open = place(d)
            const again = d.status === 'failed' && s.jobs.some((j) => j.id === d.id)
            return (
              <li key={d.id}>
                {s.images.some((i) => i.id === d.picture) && <img src={`/api/images/${d.picture}/thumb`} alt="" loading="lazy" />}
                <div>
                  <b title={d.title}>{d.title}</b>
                  <small><span className={'is-' + d.status}>{outcomes[d.status]}</span> {new Date(d.ended).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}. {what(d)}</small>
                  {d.status === 'failed' && <small>{d.error}</small>}
                </div>
                {again ? <button className="small" onClick={() => attempt(() => post('retry', { job: d.id }))}>Try again</button>
                  : open && <button className="small" aria-label={`Open ${d.title}`} onClick={() => { onClose(); open() }}>Open</button>}
              </li>
            )
          })}
        </ul>
      </section>
    </Dialog>
  )
}

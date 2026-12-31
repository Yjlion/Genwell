import { useRef, useState } from 'react'
import { attempt, post } from './api'
import type { Costs, State } from './types'

const dollars = (n: number) => '$' + n.toFixed(n > 0 && n < 0.1 ? 4 : 2)

/** What was spent today and this month. */
export function Spending({ s }: { s: State }) {
  const { costs } = s
  const [limit, setLimit] = useState(costs.limit ? String(costs.limit) : '')
  const used = s.prefs.services.filter((x) => costs.month[x.id])
  const told = (list: Costs['today'], id: string) => {
    const x = list[id]
    if (!x) return 'nothing'
    const n = `${x.requests} request${x.requests === 1 ? '' : 's'}`
    if (x.unknown === x.requests) return `${n}, cost not told`
    return `${x.unknown ? 'at least ' : ''}${dollars(x.dollars)} for ${n}`
  }
  if (!used.length && !costs.limit && !s.prefs.services.some((x) => x.hasKey && !x.own)) return null
  const save = () => { const n = Math.max(0, parseFloat(limit.replace(',', '.')) || 0); setLimit(n ? String(n) : ''); if (n !== costs.limit) attempt(() => post('options', { limit: n })) }
  return (
    <section className="field costs" aria-label="Costs">
      <span>Costs</span>
      {used.length ? <ul>{used.map((x) => <li key={x.id}><b>{x.name}</b> <span>Today {told(costs.today, x.id)}. This month {told(costs.month, x.id)}.</span></li>)}</ul> : <small>Nothing was used this month.</small>}
      <label className="field"><span>Daily limit in dollars</span>
        <input inputMode="decimal" value={limit} placeholder="None" onChange={(e) => setLimit(e.target.value)} onBlur={save} onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()} /></label>
      <small>Pictures and checks that cost money then wait until midnight. Chats are not stopped, and a picture that has begun can go slightly over. Only OpenRouter says what a request costs, so the limit cannot count the others.</small>
    </section>
  )
}

/** Tells why paid jobs do not go on. */
export function OverLimit({ s, onChange }: { s: State; onChange?: () => void }) {
  if (!s.costs.reached || !s.jobs.some((j) => j.status === 'queued')) return null
  return <div className="note"><span>Today's limit of {dollars(s.costs.limit)} is reached. Whatever costs money waits until midnight.</span>{onChange && <button onClick={onChange}>Change the limit</button>}</div>
}

type Restored = { pictures: number; characters: number; chats: number; comics: number; known: number; damaged: number }

export function Backup() {
  const file = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState('')
  const restore = async (f?: File) => {
    if (!f) return
    setBusy(true)
    setDone('')
    await attempt(async () => {
      const res = await fetch('/api/restore', { method: 'POST', headers: { 'Content-Type': 'application/zip' }, body: f }).catch(() => { throw new Error('The backup could not be sent to Genwell.') })
      const r = await res.json() as Restored & { error?: string }
      if (!res.ok) throw new Error(r.error)
      const some = (n: number, one: string, many = one + 's') => (n ? [`${n} ${n === 1 ? one : many}`] : [])
      const got = [...some(r.pictures, 'picture'), ...some(r.characters, 'character'), ...some(r.chats, 'chat'), ...some(r.comics, 'comic')]
      setDone([got.length ? `Added ${got.join(', ')}.` : 'Nothing new was in it.', r.known ? `${r.known} were here already and stayed as they are.` : '', r.damaged ? `${r.damaged} could not be read.` : ''].filter(Boolean).join(' '))
    })
    setBusy(false)
  }
  return (
    <section className="field" aria-label="Backup">
      <span>Backup</span>
      <div className="row wrap">
        <a className="button" href="/api/backup" download>Save a backup</a>
        <button disabled={busy} onClick={() => file.current!.click()}>{busy ? <><i className="spin" />Restoring…</> : 'Restore a backup'}</button>
        <input ref={file} type="file" accept=".zip,application/zip" hidden aria-label="Backup file" onChange={(e) => { restore(e.target.files?.[0]); e.target.value = '' }} />
      </div>
      {done && <p role="status">{done}</p>}
      <small>One file with all pictures, characters, chats and comics. It has no passwords or API keys, but anyone who has it can read your chats. Restoring only adds, and never replaces what is here.</small>
    </section>
  )
}

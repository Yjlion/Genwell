import { useEffect, useRef, useState, type ReactNode } from 'react'
import { attempt, post } from './api'
import { checker, type Tab } from './Connect'
import { chargesFor, checksCost, payee } from './costs'
import { OverLimit } from './Data'
import type { Character, Picture, State } from './types'

const cap = (t: string) => t.charAt(0).toUpperCase() + t.slice(1)

/** What stands in the way of working, if anything. Every app shows it. */
export function Notes({ s, onConnect, pictures = true }: { s: State; onConnect: (tab?: Tab) => void; pictures?: boolean }) {
  const { conn } = s
  const online = conn.status === 'online'
  const paid = payee(s, conn.service)
  const own = !!conn.service && !paid
  return <>
    <LastTime s={s} />
    <OverLimit s={s} onChange={() => onConnect('general')} />
    {conn.status === 'loading' && <p className="note">koboldcpp is loading the other models. This can take a few minutes.</p>}
    {!online && conn.status !== 'connecting' && conn.status !== 'loading' && (
      <div className="note">
        <span>
          {paid && conn.status === 'password' ? `${paid.name} needs your API key${paid.hasKey ? ', and did not accept the last one' : ' again, because it was not remembered'}.`
            : paid && conn.status === 'offline' ? `${paid.name} cannot be reached. Check your internet connection. Genwell keeps trying.`
            : own ? (conn.status === 'password' ? 'Your own server needs an API key.' : 'Your own server cannot be reached. Start it, and Genwell connects by itself.')
            : conn.status === 'password' ? 'This koboldcpp server needs a password.'
            : conn.status === 'error' ? cap(conn.error ?? '') + '.'
            : <>No answer from <b>{conn.url}</b>. Start koboldcpp with {pictures ? 'an image model' : 'a text model'}, and Genwell connects by itself.</>}
        </span>
        <button onClick={() => onConnect('drawing')}>{conn.status === 'password' ? (conn.service ? 'Enter key' : 'Enter password') : paid ? 'Change connection' : 'Change address'}</button>
      </div>
    )}
    {conn.thinker?.error && (
      <div className="note"><span>{conn.thinker.name} cannot improve or check: {conn.thinker.error}.</span><button onClick={() => onConnect('writing')}>Enter key</button></div>
    )}
    {online && pictures && !conn.caps.image && (
      <div className="note"><span>{own ? 'Your own server only writes. Pictures need koboldcpp or an online service.' : 'koboldcpp is running without an image model.'}</span><button onClick={() => onConnect('drawing')}>{own ? 'Choose one' : 'What to load'}</button></div>
    )}
    {conn.speaker?.error && !pictures && (
      <div className="note"><span>{conn.speaker.name} cannot read aloud or take dictation: {conn.speaker.error}.</span><button onClick={() => onConnect('speech')}>Enter key</button></div>
    )}
    {online && !pictures && !conn.caps.text && !conn.thinker && (
      <div className="note"><span>Chatting needs a text model in koboldcpp, a server of your own, or an online service.</span><button onClick={() => onConnect('writing')}>What to load</button></div>
    )}
    {online && pictures && conn.askKind && <AskKind s={s} />}
  </>
}

/** Two servers on the same one take turns, because they share its graphics card. */
const computer = (address = '') => {
  const host = URL.parse(address)?.hostname ?? address
  return /^(localhost|127\..*|\[::1\])$/.test(host) ? 'here' : host
}

/** Whether a request to the text model has to wait for a picture: not if a service writes and something else draws. */
export function waitsForPicture(s: State) {
  const { thinker, service, url } = s.conn
  const own = s.prefs.services.find((x) => x.own && x.id === thinker?.service)
  const apart = thinker && !thinker.error && thinker.service !== service && !(own && !service && computer(own.address) === computer(url))
  return !apart && s.jobs.some((j) => j.status === 'running')
}

/** What was still waiting when Genwell last closed. */
export function LastTime({ s }: { s: State }) {
  const left = s.jobs.filter((j) => j.status === 'paused')
  if (!left.length) return null
  const checks = left.filter((j) => j.kind === 'check').length
  const pictures = left.length - checks
  const some = (n: number, one: string) => (n ? `${n} ${one}${n === 1 ? '' : 's'}` : '')
  const draws = payee(s, s.conn.service)
  const looks = checker(s)
  const cost = [pictures && draws ? chargesFor(draws, 'picture') : '', checks && looks ? checksCost(looks) : ''].filter(Boolean)
  return (
    <div className="note">
      <span>{[some(pictures, 'picture'), some(checks, 'check')].filter(Boolean).join(' and ')} {left.length === 1 ? 'was' : 'were'} waiting when Genwell closed.{cost.map((c) => ` ${c}.`)}</span>
      <span className="row">
        <button onClick={() => attempt(() => post('continue'))}>Continue</button>
        <button className="quiet" onClick={() => attempt(() => post('discard'))}>Discard</button>
      </span>
    </div>
  )
}

/** The switches for looking over new pictures. */
export function Checks({ s }: { s: State }) {
  const { conn, prefs } = s
  const online = conn.status === 'online'
  const looks = checker(s)
  return <>
    <label className="switch" title={!conn.caps.vision ? 'Needs a vision model in koboldcpp, or an online service' : 'Look at each new picture for mistakes' + (looks ? `. ${checksCost(looks)}` : '')}>
      <input type="checkbox" checked={prefs.autoCheck} disabled={online && !conn.caps.vision}
        onChange={(e) => attempt(() => post('auto', { check: e.target.checked, fix: prefs.autoFix }))} />
      Check pictures
    </label>
    <label className="switch" title="Fix clear mistakes without asking, at most twice per picture">
      <input type="checkbox" checked={prefs.autoFix} disabled={!prefs.autoCheck || (online && !conn.caps.vision)}
        onChange={(e) => attempt(() => post('auto', { check: prefs.autoCheck, fix: e.target.checked }))} />
      Auto-fix
    </label>
  </>
}

function AskKind({ s }: { s: State }) {
  const [family, setFamily] = useState('other')
  return (
    <div className="note">
      <span>What kind of model is <b>{s.conn.caps.imageModel}</b>? Genwell does not recognise it, and the answer decides the best settings.</span>
      <select value={family} onChange={(e) => setFamily(e.target.value)} aria-label="Kind of model">
        {s.families.map((f) => <option key={f.id} value={f.id}>{f.id === 'other' ? 'Not sure' : f.name}</option>)}
      </select>
      <button onClick={() => attempt(() => post('model', { family, fast: s.conn.detection.fast, override: s.conn.override }))}>Save</button>
    </div>
  )
}

/** The chosen picture of a character, or else the first one made. */
export function avatarOf(s: State, c?: Character): Picture | undefined {
  if (!c) return undefined
  return s.images.find((i) => i.id === c.avatar) ?? s.images.findLast((i) => i.app === 'characters' && i.owner === c.id)
}

export function Face({ s, c, name, large }: { s: State; c?: Character; name?: string; large?: boolean }) {
  const pic = avatarOf(s, c)
  const text = c?.name || name || '?'
  return <span className={'face' + (large ? ' large' : '')} aria-hidden="true">{pic ? <img src={`/api/images/${pic.id}/thumb`} alt="" /> : [...text][0].toUpperCase()}</span>
}

/** Suggestions that fill in a text field. */
export function Chips({ options, value, onPick }: { options: string[]; value: string; onPick: (v: string) => void }) {
  return <div className="chips">{options.map((o) => <button type="button" key={o} aria-pressed={value === o} onClick={() => onPick(value === o ? '' : o)}>{o}</button>)}</div>
}

export function Empty({ title, children }: { title: string; children: ReactNode }) {
  return <div className="empty"><h2>{title}</h2>{children}</div>
}

/**
 * Saves a moment after the last change, one save at a time, and at once when
 * leaving. Failures are shown, and tried again with the next change.
 */
export function useAutosave<T>(value: T, save: (v: T) => Promise<unknown>) {
  const saved = useRef(value)
  const latest = useRef(value)
  const how = useRef(save)
  const busy = useRef(false)
  latest.current = value
  how.current = save
  const flush = async () => {
    if (busy.current) return
    busy.current = true
    while (saved.current !== latest.current) {
      const v = latest.current
      const ok = await attempt(async () => { await how.current(v); return true })
      if (!ok) break
      saved.current = v
    }
    busy.current = false
  }
  useEffect(() => {
    const timer = setTimeout(flush, 500)
    return () => clearTimeout(timer)
  }, [value])
  useEffect(() => {
    addEventListener('pagehide', flush)
    return () => { removeEventListener('pagehide', flush); flush() }
  }, [])
  return flush
}

/** What is left in a message box once a message was sent: all that was typed since. */
export const unsent = (now: string, sent: string) => (now.startsWith(sent) ? now.slice(sent.length).trimStart() : now)

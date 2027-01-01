import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { attempt, hush, post, useApp, useLive, useToast } from './api'
import { Advanced } from './Advanced'
import { Characters } from './characters/Characters'
import { Chat } from './chat/Chat'
import { Comics } from './comics/Comics'
import { Connect, modelName, type Tab } from './Connect'
import { Home } from './Home'
import { Images } from './Images'
import { Jobs } from './Jobs'
import { apps, go, useRoute } from './nav'
import { Trash } from './Trash'
import { Roleplay } from './roleplay/Roleplay'
import { otherTheme, useTheme } from './theme'

export function App() {
  const s = useApp()
  const live = useLive()
  const toast = useToast()
  const [route, id, part] = useRoute()
  const [connecting, setConnecting] = useState<Tab | null>(null)
  const [advanced, setAdvanced] = useState(false)
  const [jobs, setJobs] = useState(false)
  const [trash, setTrash] = useState(false)
  const last = s?.prefs.app
  const app = route || last || 'home'

  useTheme(s?.prefs.theme)

  // Opens with the app used last.
  useEffect(() => {
    if (route && last !== undefined && route !== last) attempt(() => post('options', { app: route }))
  }, [route, last === undefined])

  if (!s) return <main className="blank">{live ? '' : 'Starting…'}</main>
  const { conn } = s
  const online = conn.status === 'online'
  const waiting = s.jobs.filter((j) => j.status !== 'failed' && j.status !== 'paused').length
  const connect = (tab: Tab = 'drawing') => setConnecting(tab)

  return (
    <div className="app">
      <header className="bar">
        <button className="home" aria-label="Genwell home" aria-current={app === 'home' ? 'page' : undefined} onClick={() => go('home')}>
          <img src="/icon.svg" alt="" width="26" height="26" /><strong className="brand">Genwell</strong>
        </button>
        <nav aria-label="Apps">
          {apps.map((a) => <a key={a.id} href={'#' + a.id} aria-current={app === a.id ? 'page' : undefined}>{a.name}</a>)}
        </nav>
        <span className="grow" />
        {(s.jobs.length > 0 || s.done.length > 0) && (
          <button className="quiet" title="What is waiting and what is finished" onClick={() => setJobs(true)}>{waiting ? `Jobs (${waiting})` : 'Jobs'}</button>
        )}
        {online && conn.caps.image && (
          <button className="quiet" onClick={() => setAdvanced(true)}>{conn.profile.name} settings</button>
        )}
        {s.trash.length > 0 && (
          <button className="quiet icon" aria-label="Trash" title="Trash" onClick={() => setTrash(true)}>
            <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path d="M4 6.5h16M9.5 6V4h5v2M6 6.5l1 13.5h10l1-13.5M10 10.5v6M14 10.5v6" /></svg>
          </button>
        )}
        <button className="quiet icon" aria-label="Switch between light and dark" title="Switch between light and dark" onClick={() => otherTheme(s.prefs.theme)}>
          <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><circle cx="12" cy="12" r="8.5" /><path d="M12 3.5a8.5 8.5 0 0 1 0 17z" className="full" /></svg>
        </button>
        <button className="pill" onClick={() => connect()} title="Connection">
          <i className={'dot ' + conn.status} />
          {online ? (conn.caps.image ? modelName(conn) : conn.caps.textModel || modelName(conn)) : statusText(conn.status)}
        </button>
      </header>
      {!live && <p className="note bad stopped">Genwell has stopped. Start the program again to continue.</p>}
      {s.dataNote && app === 'home' && <p className="note stopped">{s.dataNote}</p>}

      {app === 'images' ? <Images s={s} id={id} onConnect={connect} />
        : app === 'characters' ? <Characters s={s} id={id} onConnect={connect} />
        : app === 'chat' ? <Chat s={s} id={id} message={part} onConnect={connect} />
        : app === 'roleplay' ? <Roleplay s={s} id={id} message={part} onConnect={connect} />
        : app === 'comics' ? <Comics s={s} id={id} onConnect={connect} />
        : <Home s={s} onConnect={connect} />}

      {jobs && <Jobs s={s} onClose={() => setJobs(false)} />}
      {trash && <Trash s={s} onClose={() => setTrash(false)} />}
      {advanced && <Advanced s={s} onClose={() => setAdvanced(false)} />}
      {connecting && <Connect s={s} start={connecting} onClose={() => setConnecting(null)} />}
      {toast && <Toast key={toast.n} {...toast} />}
    </div>
  )
}

type Told = { text: string; bad: boolean; action?: { label: string; run: () => void } }

/** Inside the open dialog, if there is one, because nothing outside it can be clicked. */
function Toast(told: Told) {
  const top = () => [...document.querySelectorAll<HTMLElement>('dialog:modal')].at(-1) ?? document.body
  const [host, setHost] = useState(top)
  useEffect(() => {
    const look = new MutationObserver(() => setHost(top()))
    look.observe(document.body, { childList: true, subtree: true, attributeFilter: ['open'] })
    return () => look.disconnect()
  }, [])
  return createPortal(<Bubble {...told} />, host)
}

/** A popover, because dialogs would otherwise cover it. */
function Bubble({ text, bad, action }: Told) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => { ref.current?.showPopover() }, [])
  return (
    <div ref={ref} popover="manual" className={'toast' + (bad ? ' bad' : '')} role={bad ? 'alert' : 'status'}>
      <span>{text}</span>{action && <button onClick={() => { hush(); action.run() }}>{action.label}</button>}<button className="quiet" onClick={hush}>Dismiss</button>
    </div>
  )
}

const statusText = (st: string) => ({ connecting: 'Connecting…', loading: 'Loading models…', offline: 'Not connected', password: 'Password needed', error: 'Not connected' })[st] ?? st

import { useEffect, useMemo, useRef, useState } from 'react'
import { attempt, hush, post, say, useApp, useLive, useToast } from './api'
import { Advanced } from './Advanced'
import { Composer, PlanSheet, type Plan, type Reuse } from './Composer'
import { Connect, checker, modelName } from './Connect'
import { Finder, Gallery, matches, noFilter, stacks } from './Gallery'
import { Import } from './Import'
import { Viewer } from './Viewer'
import type { Picture } from './types'

export function App() {
  const s = useApp()
  const live = useLive()
  const toast = useToast()
  const [connecting, setConnecting] = useState(false)
  const [advanced, setAdvanced] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  const [plan, setPlan] = useState<Plan | null>(null)
  const [reuse, setReuse] = useState<Reuse | null>(null)
  const all = useMemo(() => (s ? stacks(s.images, s.jobs) : []), [s?.images, s?.jobs])

  const [filter, setFilter] = useState(noFilter)
  const shown = useMemo(() => all.filter((st) => matches(st, filter)), [all, filter])

  useEffect(() => {
    if (open && s && !s.images.some((i) => i.id === open)) setOpen(null)
  }, [s?.images, open])

  if (!s) return <main className="blank">{live ? '' : 'Starting…'}</main>
  const { conn, prefs } = s
  const online = conn.status === 'online'
  const waiting = s.jobs.filter((j) => j.status !== 'failed')
  const paid = prefs.services.find((x) => x.id === conn.service)?.name
  const looks = checker(s)

  function again(pic: Picture) {
    // An edit or a redrawn area cannot be repeated from the prompt. The picture it was made from can.
    let from: Picture | undefined = pic
    while (from && ['edit', 'area', 'upscale'].includes(from.fixKind ?? '')) from = s!.images.find((i) => i.id === from!.parent)
    if (from?.mode === 'import') from = undefined // drawn over a photo, which the form cannot do
    setReuse({ pic, seed: from?.seed ?? 0 })
    setOpen(null)
    if (pic.model !== conn.caps.imageModel) say(`This was made with ${pic.model}, so the result will differ`)
    else if (from !== pic) say('Later edits to this picture are not included')
  }

  return (
    <div className="app">
      <header className="bar">
        <img src="/icon.svg" alt="" width="26" height="26" />
        <strong className="brand">Genwell</strong>
        <button className="pill" onClick={() => setConnecting(true)} title="Connection">
          <i className={'dot ' + conn.status} />
          {online ? modelName(conn) : statusText(conn.status)}
        </button>
        {online && conn.caps.image && (
          <button className="quiet" onClick={() => setAdvanced(true)}>{conn.profile.name} settings</button>
        )}
        <span className="grow" />
        {waiting.length > 0 && (
          <button className="quiet" onClick={() => attempt(() => post('cancel'))}>Stop everything ({waiting.length})</button>
        )}
        <label className="switch" title={!conn.caps.vision ? 'Needs a vision model in koboldcpp, or a paid service' : 'Look at each new picture for mistakes' + (looks ? `. ${looks} charges for every check` : '')}>
          <input type="checkbox" checked={prefs.autoCheck} disabled={online && !conn.caps.vision}
            onChange={(e) => attempt(() => post('auto', { check: e.target.checked, fix: prefs.autoFix }))} />
          Check pictures
        </label>
        <label className="switch" title="Fix clear mistakes without asking, at most twice per picture">
          <input type="checkbox" checked={prefs.autoFix} disabled={!prefs.autoCheck || (online && !conn.caps.vision)}
            onChange={(e) => attempt(() => post('auto', { check: prefs.autoCheck, fix: e.target.checked }))} />
          Auto-fix
        </label>
        <Import onOpen={setOpen} />
        <button className="quiet" onClick={() => attempt(() => post('folder'))}>Open folder</button>
      </header>

      <Composer s={s} plan={plan} onPlan={setPlan} reuse={reuse} />

      <main className="stage">
        {!live && <p className="note bad">Genwell has stopped. Start the program again to continue.</p>}
        {s.dataNote && <p className="note">{s.dataNote}</p>}
        {conn.status === 'loading' && <p className="note">koboldcpp is loading the other models. This can take a few minutes.</p>}
        {!online && conn.status !== 'connecting' && conn.status !== 'loading' && (
          <div className="note">
            <span>
              {paid && conn.status === 'password' ? `${paid} needs your API key${prefs.services.find((x) => x.id === conn.service)!.hasKey ? ', and did not accept the last one' : ' again, because it was not remembered'}.`
                : paid && conn.status === 'offline' ? `${paid} cannot be reached. Check your internet connection. Genwell keeps trying.`
                : conn.status === 'password' ? 'This koboldcpp server needs a password.'
                : conn.status === 'error' ? cap(conn.error ?? '') + '.'
                : <>No answer from <b>{conn.url}</b>. Start koboldcpp with an image model, and Genwell connects by itself.</>}
            </span>
            <button onClick={() => setConnecting(true)}>{conn.status === 'password' ? (paid ? 'Enter key' : 'Enter password') : paid ? 'Change connection' : 'Change address'}</button>
          </div>
        )}
        {conn.thinker?.error && (
          <div className="note"><span>{conn.thinker.name} cannot improve or check: {conn.thinker.error}.</span><button onClick={() => setConnecting(true)}>Enter key</button></div>
        )}
        {online && !conn.caps.image && (
          <div className="note"><span>koboldcpp is running without an image model.</span><button onClick={() => setConnecting(true)}>What to load</button></div>
        )}
        {online && conn.askKind && <AskKind s={s} />}
        {plan && <PlanSheet s={s} plan={plan} onChange={setPlan} />}
        {s.images.length > 0 && <Finder shown={shown} filter={filter} onFilter={setFilter} />}
        <Gallery s={s} all={shown} filter={filter} onFilter={setFilter} onOpen={setOpen} empty={!plan && !all.length} />
      </main>

      {open && <Viewer s={s} all={all} shown={shown} id={open} onOpen={setOpen} onReuse={again} />}
      {advanced && <Advanced s={s} onClose={() => setAdvanced(false)} />}
      {connecting && <Connect s={s} onClose={() => setConnecting(false)} />}
      {toast && <Toast key={toast.text} {...toast} />}
    </div>
  )
}

/** A popover, because dialogs would otherwise cover it. */
function Toast({ text, bad }: { text: string; bad: boolean }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => { ref.current?.showPopover() }, [])
  return (
    <div ref={ref} popover="manual" className={'toast' + (bad ? ' bad' : '')} role={bad ? 'alert' : 'status'}>
      <span>{text}</span><button className="quiet" onClick={hush}>Dismiss</button>
    </div>
  )
}

const cap = (t: string) => t.charAt(0).toUpperCase() + t.slice(1)
const statusText = (st: string) => ({ connecting: 'Connecting…', loading: 'Loading models…', offline: 'Not connected', password: 'Password needed', error: 'Not connected' })[st] ?? st

function AskKind({ s }: { s: NonNullable<ReturnType<typeof useApp>> }) {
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

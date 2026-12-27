import { useEffect, useRef, useState, type ReactNode } from 'react'
import { attempt, post, say } from './api'
import type { Conn, State } from './types'

export const modelName = (c: Conn) => c.caps.imageModel || (c.caps.image ? 'Image model' : 'No image model')

/** A modal that uses the browser's own dialog, so focus and Esc just work. */
export function Dialog({ title, onClose, children, side }: { title: string; onClose: () => void; children: ReactNode; side?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current!
    if (!d.open) d.showModal()
  }, [])
  return (
    <dialog ref={ref} className={side ? 'side' : ''} onClose={onClose} onMouseDown={(e) => e.target === ref.current && onClose()} aria-label={title}>
      <div className="dialog">
        <header><h2>{title}</h2><button className="quiet" onClick={onClose}>Close</button></header>
        {children}
      </div>
    </dialog>
  )
}

export function Connect({ s, onClose }: { s: State; onClose: () => void }) {
  const { conn, prefs } = s
  const horde = conn.caps.kind === 'horde'
  const [url, setUrl] = useState(conn.url)
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(prefs.remember)
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function go(extra: object = {}, to = url) {
    setBusy(true)
    setError('')
    try {
      const keepPassword = password === '' && to === conn.url && prefs.hasPassword
      await post('connect', { url: to, password, keepPassword, remember, ...extra })
      setConsent(false)
      say('Connected')
    } catch (e) {
      const m = (e as Error).message
      if (m === 'horde-consent') setConsent(true)
      else setError(m.charAt(0).toUpperCase() + m.slice(1) + '.')
    }
    setBusy(false)
  }

  const c = conn.caps
  const online = conn.status === 'online'
  return (
    <Dialog title="Connection" onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); go() }}>
        <label className="field">
          <span>Address</span>
          <input value={url} list="recent" autoFocus spellCheck={false} onChange={(e) => { setUrl(e.target.value); setConsent(false) }} placeholder="http://127.0.0.1:5001" />
          <datalist id="recent">{['http://127.0.0.1:5001', 'https://lite.koboldai.net/', ...prefs.recent].filter((u, i, l) => l.indexOf(u) === i).map((u) => <option key={u} value={u} />)}</datalist>
          <small>Your own koboldcpp, one elsewhere on your network, a tunnel address, or lite.koboldai.net.</small>
        </label>
        <label className="field">
          <span>Password or AI Horde key</span>
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="off"
            placeholder={prefs.hasPassword ? 'Leave empty to keep the current one' : 'Only if the server has one'} />
        </label>
        <label className="switch"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />Remember the password</label>
        {remember && <small className="indent">It is stored unencrypted in Genwell's folder, so anyone with the USB disk could read it.</small>}
        {error && <p className="error" role="alert">{error}</p>}
        {consent ? (
          <div className="consent">
            <h3>This uses other people's computers</h3>
            <p>lite.koboldai.net has no server of its own. It runs on AI Horde, a network of volunteers' PCs. Your prompts, and any pictures you check, fix or change, including your own photos, are sent to strangers and are <b>not private</b>. Queues can be long.</p>
            <div className="row"><button type="button" className="primary" disabled={busy} onClick={() => go({ consent: true })}>Use AI Horde</button><button type="button" onClick={() => setConsent(false)}>Cancel</button></div>
          </div>
        ) : <div className="row"><button className="primary" disabled={busy || !url.trim()}>{busy ? 'Connecting…' : 'Connect'}</button></div>}
      </form>

      {online && (
        <ul className="checks">
          <Row ok={c.image} name="Image model" value={c.imageModel} help="In koboldcpp's launcher, open Image Gen and choose an image model, then launch again." />
          <Row ok={c.text} name="Text model" value={c.textModel} help={horde ? 'No volunteer offers one right now.' : 'Needed to improve prompts and plan sets. Choose a GGUF text model on koboldcpp’s first page.'} />
          <Row ok={c.vision} name="Vision" value={c.vision ? 'Can look at pictures' : ''} help={horde ? 'No volunteer offers it right now.' : 'Needed to check pictures. Use a text model that supports vision, and choose its matching mmproj file in koboldcpp under Loaded Files.'} />
        </ul>
      )}
      {online && !horde && (c.admin ? <Switch onDone={onClose} />
        : <small>To change models from here, turn on admin mode in koboldcpp and choose a folder with your saved settings files (.kcpps).</small>)}
      {online && horde && c.models && (
        <label className="field">
          <span>Image model on AI Horde</span>
          <select value={c.imageModel} disabled={busy} onChange={(e) => go({ hordeModel: e.target.value }, conn.url)}>{c.models.map((m) => <option key={m}>{m}</option>)}</select>
          <small>The models most volunteers offer come first.</small>
        </label>
      )}
      <label className="field">
        <span>Open Genwell in</span>
        <select value={prefs.openTab ? 'tab' : 'window'} onChange={(e) => attempt(() => post('options', { openTab: e.target.value === 'tab' }))}>
          <option value="window">Its own window</option>
          <option value="tab">A browser tab</option>
        </select>
      </label>
      <small>From the next start. Its address is {location.origin}, which works while it is running, in any browser Genwell has opened before.</small>
      {s.tray && (
        <label className="switch"><input type="checkbox" checked={!prefs.quitOnClose} onChange={(e) => attempt(() => post('options', { quitOnClose: !e.target.checked }))} />Keep running in the tray when the window is closed</label>
      )}
      <small>Genwell {s.version}. {c.version && `koboldcpp ${c.version}. `}Pictures are kept in {s.dataDir}.</small>
    </Dialog>
  )
}

/** Lets koboldcpp restart with another of its saved settings files. */
function Switch({ onDone }: { onDone: () => void }) {
  const [list, setList] = useState<string[] | null>(null)
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [ask, setAsk] = useState(false)
  const [error, setError] = useState('')

  async function show(tried: boolean) {
    setError('')
    try {
      setList((await post<{ configs: string[] }>('configs', { password })).configs)
      setAsk(false)
    } catch (e) {
      const m = (e as Error).message
      if (m === 'admin-password') { setAsk(true); if (tried) setError('That admin password was not accepted.') }
      else setError(m.charAt(0).toUpperCase() + m.slice(1) + '.')
    }
  }
  useEffect(() => { show(false) }, [])
  const load = async () => { if (await attempt(() => post('switch', { name }))) onDone() }

  return (
    <section className="field">
      {ask && (
        <form className="field" onSubmit={(e) => { e.preventDefault(); show(true) }}>
          <label htmlFor="admin">Admin password, to change models</label>
          <div className="row"><input id="admin" type="password" autoComplete="off" value={password} onChange={(e) => setPassword(e.target.value)} /><button disabled={!password}>Show</button></div>
        </form>
      )}
      {list && <>
        <label htmlFor="setup">Change models</label>
        <div className="row">
          <select id="setup" value={name} onChange={(e) => setName(e.target.value)}>
            <option value="" disabled>Choose saved settings…</option>
            {list.map((n) => <option key={n} value={n}>{n === 'initial_model' ? 'What koboldcpp was started with' : n.replace(/\.kcpp[st]$/i, '')}</option>)}
          </select>
          <button disabled={!name} onClick={load}>Load</button>
        </div>
        <small>{list.some((n) => n !== 'initial_model') ? 'koboldcpp restarts with these, for everyone who uses it.' : 'koboldcpp’s admin folder has no saved settings files (.kcpps) yet.'}</small>
      </>}
      {error && <p className="error" role="alert">{error}</p>}
    </section>
  )
}

function Row({ ok, name, value, help }: { ok: boolean; name: string; value: string; help: string }) {
  return <li className={ok ? 'ok' : 'missing'}><b>{name}</b><span>{ok ? value || 'Ready' : help}</span></li>
}

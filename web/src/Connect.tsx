import { useEffect, useRef, useState, type ReactNode } from 'react'
import { attempt, post, say } from './api'
import type { Conn, Service, State } from './types'

/** The service that looks at pictures, if any. */
export const checker = (s: State) => s.prefs.services.find((x) => x.id === (s.conn.thinker?.service ?? s.conn.service))

export const modelName = (c: Conn) => c.caps.imageModel || (c.caps.image ? 'Image model' : 'No image model')

const hordeURL = 'https://lite.koboldai.net/'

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
  const home = conn.url || prefs.url // the last server that needed no API key
  const [draw, setDraw] = useState(conn.service ?? (home === hordeURL ? 'horde' : ''))
  const [think, setThink] = useState(conn.thinker?.service ?? '')
  const [url, setUrl] = useState(home === hordeURL ? prefs.recent.find((u) => u !== hordeURL) ?? 'http://127.0.0.1:5001' : home)
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(prefs.remember)
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function go(extra: object = {}, to = draw === 'horde' ? hordeURL : url) {
    setBusy(true)
    setError('')
    try {
      const keepPassword = password === '' && to === home && prefs.hasPassword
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
  const service = (id: string) => prefs.services.find((x) => x.id === id)
  const choices = prefs.services.map((x) => <option key={x.id} value={x.id}>{x.known ? `${x.name} (${x.known})` : x.name}</option>)
  return (
    <Dialog title="Connection" onClose={onClose}>
      <label className="field">
        <span>Draw with</span>
        <select value={draw} onChange={(e) => { setDraw(e.target.value); setPassword(''); setConsent(false); setError('') }}>
          <option value="">koboldcpp</option>
          <option value="horde">lite.koboldai.net (AI Horde)</option>
          <optgroup label="Services that need a key">{choices}</optgroup>
        </select>
      </label>
      {service(draw) && <Paid key={'draw' + draw} service={service(draw)!} path="cloud" active={conn.service === draw && conn.status !== 'password'} model={c.imageModel} models={c.models} checks={!conn.thinker} />}
      {(!draw || draw === 'horde') && <form onSubmit={(e) => { e.preventDefault(); go() }}>
        {!draw && <label className="field">
          <span>Address</span>
          <input value={url} list="recent" autoFocus spellCheck={false} onChange={(e) => { setUrl(e.target.value); setConsent(false) }} placeholder="http://127.0.0.1:5001" />
          <datalist id="recent">{['http://127.0.0.1:5001', ...prefs.recent].filter((u, i, l) => u !== hordeURL && l.indexOf(u) === i).map((u) => <option key={u} value={u} />)}</datalist>
          <small>Your own koboldcpp, one elsewhere on your network, or a tunnel address.</small>
        </label>}
        <label className="field">
          <span>{draw ? 'AI Horde API key' : 'Password'}</span>
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="off"
            placeholder={prefs.hasPassword && (draw ? hordeURL : url) === home ? 'Leave empty to keep the current one' : draw ? 'Optional. Without one you wait longer' : 'Only if the server has one'} />
        </label>
        <label className="switch"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />{draw ? 'Remember the key' : 'Remember the password'}</label>
        {remember && <small className="indent">It is stored unencrypted in Genwell's folder, so anyone with the USB disk could read it.</small>}
        {error && <p className="error" role="alert">{error}</p>}
        {consent ? (
          <div className="consent">
            <h3>This uses other people's computers</h3>
            <p>lite.koboldai.net has no server of its own. It runs on AI Horde, a network of volunteers' PCs. Your prompts, chats, characters and comic scripts, and any pictures you check, fix or change, including your own photos, are sent to strangers and are <b>not private</b>. Queues can be long.</p>
            <div className="row"><button type="button" className="primary" disabled={busy} onClick={() => go({ consent: true })}>Use AI Horde</button><button type="button" onClick={() => setConsent(false)}>Cancel</button></div>
          </div>
        ) : <div className="row"><button className="primary" disabled={busy || (!draw && !url.trim())}>{busy ? 'Connecting…' : 'Connect'}</button></div>}
      </form>}

      <label className="field">
        <span>Improve and check with</span>
        <select value={think} onChange={(e) => {
          setThink(e.target.value)
          if (!e.target.value && conn.thinker) attempt(() => post('think', {}))
        }}>
          <option value="">The same as drawing</option>
          <optgroup label="Services that need a key">{choices}</optgroup>
        </select>
        <small>Writes prompts, plans sets and looks for mistakes.</small>
      </label>
      {service(think) && <Paid key={'think' + think} service={service(think)!} path="think" active={conn.thinker?.service === think && !conn.thinker.error} model={conn.thinker?.model ?? ''} models={conn.thinker?.models} checks />}

      {online && (
        <ul className="checks">
          <Row ok={c.image} name="Image model" value={c.imageModel} help="In koboldcpp's launcher, open Image Gen and choose an image model, then launch again." />
          <Row ok={c.text} name="Text model" value={c.textModel} help={conn.thinker?.error ? 'Needs your API key again.' : horde ? 'No volunteer offers one right now.' : 'Needed to improve prompts and plan sets. Choose a GGUF text model on koboldcpp’s first page.'} />
          <Row ok={c.vision} name="Vision" value={c.vision ? 'Can look at pictures' : ''} help={conn.thinker?.error ? 'Needs your API key again.' : horde ? 'No volunteer offers it right now.' : 'Needed to check pictures. Use a text model that supports vision, and choose its matching mmproj file in koboldcpp under Loaded Files.'} />
        </ul>
      )}
      {online && !horde && !conn.service && !draw && (c.admin ? <Switch onDone={onClose} />
        : <small>To change models from here, turn on admin mode in koboldcpp and choose a folder with your saved settings files (.kcpps).</small>)}
      {online && horde && (!draw || draw === 'horde') && c.models && (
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

/** Chooses a service, for drawing ("cloud") or for writing and checking ("think"). */
function Paid({ service, path, active, model, models, checks }: { service: Service; path: 'cloud' | 'think'; active: boolean; model: string; models?: string[]; checks: boolean }) {
  const { id, name, regions, plan, passes } = service
  const [key, setKey] = useState('')
  const [region, setRegion] = useState(service.region || regions?.[0].id || '')
  const [remember, setRemember] = useState(service.kept)
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function go(extra: object = {}) {
    setBusy(true)
    setError('')
    try {
      await post(path, { service: id, key, region, remember, ...extra })
      setConsent(false)
      setKey('')
      say(path === 'cloud' ? `${name} draws your pictures now` : `${name} improves and checks now`)
    } catch (e) {
      const m = (e as Error).message
      if (m === 'cloud-consent') setConsent(true)
      else setError(m.charAt(0).toUpperCase() + m.slice(1) + '.')
    }
    setBusy(false)
  }
  const changed = key.trim() !== '' || region !== (service.region || regions?.[0].id || '') || remember !== service.kept

  return (
    <form onSubmit={(e) => { e.preventDefault(); go() }}>
      <label className="field">
        <span>{name} API key</span>
        <input type="password" value={key} onChange={(e) => setKey(e.target.value)} autoComplete="off"
          placeholder={service.hasKey ? 'Leave empty to keep the current one' : 'From your account with ' + name} />
        <small>{plan ? `Requests count towards your ${name} plan. The free plan can write and check, but not draw.` : passes ? `${name} charges your account for API use.` : `${name} charges your account for API use. A subscription to its app normally does not cover it.`}</small>
      </label>
      {regions && (
        <label className="field">
          <span>Region</span>
          <select value={region} onChange={(e) => setRegion(e.target.value)}>{regions.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}</select>
          <small>A key only works in the region it was made in.</small>
        </label>
      )}
      <label className="switch"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />Remember the key</label>
      {remember && <small className="indent">It is stored unencrypted in Genwell's folder, so anyone with the USB disk could read it and {plan ? 'use up your plan' : 'spend your money'}.</small>}
      {active && models && models.length > 0 && (
        <label className="field">
          <span>{path === 'cloud' ? 'Image model' : 'Text and vision model'}</span>
          <select value={model} disabled={busy} onChange={(e) => go({ [path === 'cloud' ? 'imageModel' : 'chatModel']: e.target.value, remember: service.kept })}>{models.map((m) => <option key={m}>{m}</option>)}</select>
        </label>
      )}
      {error && <p className="error" role="alert">{error}</p>}
      {consent ? (
        <div className="consent">
          <h3>This sends your work to {name} and {plan ? 'uses your plan' : 'costs money'}</h3>
          <p>Your prompts{checks || path === 'think' ? ', chats, characters and comic scripts' : ' and character portraits'}, and any pictures you {path === 'think' ? 'check' : checks ? 'edit, fix or check' : 'edit or fix'}, including your own photos, are sent to {name}, whose terms and privacy policy apply.{passes && ' It passes them on to the company behind the model you choose, which has its own.'} Every {path === 'cloud' ? checks ? 'picture, piece of writing, chat reply and check' : 'picture' : 'piece of writing, chat reply and check'} {plan ? 'counts towards your plan' : 'is charged to your account'} there.</p>
          {checks && <p>Automatic checks will be switched off, so pictures are only checked when you ask. You can switch them back on at the top of the window.</p>}
          <div className="row wrap"><button type="button" className="primary" disabled={busy} onClick={() => go({ consent: true })}>{busy ? 'Connecting…' : `Agree and use ${name}`}</button><button type="button" onClick={() => setConsent(false)}>Cancel</button></div>
        </div>
      ) : (!active || changed) && <div className="row"><button className="primary" disabled={busy || (!key.trim() && !service.hasKey)}>{busy ? 'Connecting…' : active ? 'Save' : `Use ${name}`}</button></div>}
    </form>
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

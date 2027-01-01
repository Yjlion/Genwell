import { useEffect, useRef, useState, type ReactNode } from 'react'
import { attempt, post, say } from './api'
import { Backup, Spending } from './Data'
import { Own } from './Own'
import { setTheme } from './theme'
import type { Conn, Service, State, Theme } from './types'

/** The service that looks at pictures, if any. */
export const checker = (s: State) => s.prefs.services.find((x) => x.id === (s.conn.thinker?.service ?? s.conn.service) && !x.own)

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

export type Tab = 'drawing' | 'writing' | 'speech' | 'general'
const tabs: [Tab, string][] = [['drawing', 'Drawing'], ['writing', 'Writing'], ['speech', 'Speech'], ['general', 'General']]

export function Connect({ s, start, onClose }: { s: State; start: Tab; onClose: () => void }) {
  const { conn, prefs } = s
  const [tab, setTab] = useState(start)
  const panel = (id: Tab) => ({ id: 'for-' + id, className: 'part', role: 'tabpanel', 'aria-labelledby': 'tab-' + id, hidden: tab !== id })
  const horde = conn.caps.kind === 'horde'
  const home = conn.url || prefs.url // the last server that needed no API key
  const [draw, setDraw] = useState(conn.service ?? (home === hordeURL ? 'horde' : ''))
  const [think, setThink] = useState(conn.thinker?.service ?? '')
  const [speak, setSpeak] = useState(conn.speaker?.service ?? '')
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
  const own = prefs.services.find((x) => x.own)!
  const choices = prefs.services.filter((x) => !x.own).map((x) => <option key={x.id} value={x.id}>{x.known ? `${x.name} (${x.known})` : x.name}</option>)
  return (
    <Dialog title="Connection" onClose={onClose}>
      <div className="tabs" role="tablist" aria-label="Settings">
        {tabs.map(([id, name]) => <button key={id} id={'tab-' + id} role="tab" aria-selected={tab === id} aria-controls={'for-' + id} onClick={() => setTab(id)}>{name}</button>)}
      </div>
      {/* All of them stay, so that a key typed in one is still there after a look at another. */}
      <section {...panel('drawing')}>
        <label className="field">
          <span>Draw with</span>
          <select value={draw} onChange={(e) => { setDraw(e.target.value); setPassword(''); setConsent(false); setError('') }}>
            <option value="">koboldcpp</option>
            <option value="horde">lite.koboldai.net (AI Horde)</option>
            <optgroup label="Services that need a key">{choices}</optgroup>
            <option value={own.id}>Nothing, only write with my own server</option>
          </select>
        </label>
        {draw === own.id && <Own service={own} path="cloud" uses={conn.service === own.id && online ? { model: c.textModel, models: c.textModels, blind: c.blind, unsure: c.unsure } : null} />}
        {service(draw) && draw !== own.id && <Paid key={'draw' + draw} service={service(draw)!} path="cloud" active={conn.service === draw && conn.status !== 'password'} checks={!conn.thinker} part="key" picks={[
          { label: 'Image model', name: 'imageModel', value: c.imageModel, list: c.models, adult: c.adult, all: prefs.showAdult, help: conn.thinker ? '' : 'The text model is under Writing.' },
        ]} />}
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
        {online && horde && (!draw || draw === 'horde') && c.models && (
          <label className="field">
            <span>Image model on AI Horde</span>
            <select value={c.imageModel} disabled={busy} onChange={(e) => go({ hordeModel: e.target.value }, conn.url)}>{c.models.filter((m) => prefs.showAdult || m === c.imageModel || !c.adult?.includes(m)).map((m) => <option key={m}>{m}</option>)}</select>
            <small>The models most volunteers offer come first.</small>
          </label>
        )}
        {online && !conn.service && !(horde && c.models) && (
          <ul className="checks">
            <Row ok={c.image} name="Image model" value={c.imageModel} help="In koboldcpp's launcher, open Image Gen and choose an image model, then launch again." />
          </ul>
        )}
        {online && !horde && !conn.service && !draw && (c.admin ? <Switch onDone={onClose} />
          : <small>To change models from here, turn on admin mode in koboldcpp and choose a folder with your saved settings files (.kcpps).</small>)}
      </section>

      <section {...panel('writing')}>
        <label className="field">
          <span>Improve and check with</span>
          <select value={think} onChange={(e) => {
            setThink(e.target.value)
            if (!e.target.value && conn.thinker) attempt(() => post('think', {}))
          }}>
            <option value="">The same as drawing</option>
            <option value={own.id}>{own.name} ({own.known})</option>
            <optgroup label="Services that need a key">{choices}</optgroup>
          </select>
          <small>Writes prompts, plans sets, chats and looks for mistakes.{!think && conn.service === own.id && ' Your own server does this now. Its model is under Drawing.'}</small>
        </label>
        {think === own.id && <Own service={own} path="think" uses={conn.thinker?.service === own.id && !conn.thinker.error ? conn.thinker : null} />}
        {service(think) && think !== own.id && <Paid key={'think' + think} service={service(think)!} path="think" active={conn.thinker?.service === think && !conn.thinker.error} subscribed={conn.thinker?.subscribed} picks={
          writers({ text: conn.thinker?.model ?? '', talk: conn.thinker?.talk, eye: conn.thinker?.eye, list: conn.thinker?.models, blind: conn.thinker?.blind, adult: conn.thinker?.adult, all: prefs.showAdult })
        } />}
        {!think && !conn.thinker && conn.service && conn.service !== own.id && conn.status !== 'password' && <Paid key={'write' + conn.service} service={service(conn.service)!} path="cloud" active checks part="writing" subscribed={c.subscribed} picks={
          writers({ text: c.textModel, talk: c.talkModel, eye: c.eyeModel, list: c.textModels, blind: c.blind, adult: c.adult, all: prefs.showAdult })
        } />}
        {online && horde && !think && !conn.thinker && c.textModels && <>
          <Choice pick={{ label: 'Text model on AI Horde', name: 'hordeText', value: c.textModel, list: c.textModels, blind: c.blind, adult: c.adult, all: prefs.showAdult }} busy={busy} onPick={(m) => go({ hordeText: m }, conn.url)} />
          {error && <p className="error" role="alert">{error}</p>}
        </>}
        {online && (
          <ul className="checks">
            <Row ok={c.text} name="Text model" value={c.textModel} help={conn.thinker?.error ? 'Needs your API key again.' : horde ? 'No volunteer offers one right now.' : 'Needed to improve prompts and plan sets. Choose a GGUF text model on koboldcpp’s first page.'} />
            <Row ok={c.vision} name="Vision" value={c.vision ? (c.eyeModel ? `${c.eyeModel} looks at pictures` : 'Can look at pictures') : ''} help={conn.thinker?.error ? 'Needs your API key again.' : (conn.thinker?.service ?? conn.service) === own.id ? 'Needed to check pictures. Choose another text model.' : conn.thinker || conn.service ? 'Needed to check pictures. Choose a picture model above.' : horde ? 'No volunteer offers it right now.' : 'Needed to check pictures. Use a text model that supports vision, and choose its matching mmproj file in koboldcpp under Loaded Files.'} />
          </ul>
        )}
      </section>

      <section {...panel('speech')}>
        <label className="field">
          <span>Speech with</span>
          <select value={speak} onChange={(e) => {
            setSpeak(e.target.value)
            if (!e.target.value && conn.speaker) attempt(() => post('speech', {}))
          }}>
            <option value="">koboldcpp</option>
            <optgroup label="Services that need a key">{prefs.services.filter((x) => x.speech).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</optgroup>
          </select>
          <small>Reads replies aloud, and writes down what you say.{!speak && ' In koboldcpp, this needs a text-to-speech model and a speech-to-text model.'}</small>
        </label>
        {service(speak) && <Paid key={'speak' + speak} service={service(speak)!} path="speech" active={conn.speaker?.service === speak && !conn.speaker.error} picks={[
          { label: 'Voice model', name: 'voiceModel', value: conn.speaker?.voice ?? '', list: conn.speaker?.voices },
          { label: 'Dictation model', name: 'earModel', value: conn.speaker?.ear ?? '', list: conn.speaker?.ears, none: 'No dictation' },
        ]} />}
      </section>

      <section {...panel('general')}>
        <Spending s={s} />
        <Backup />
        <div className="field">
          <label className="switch"><input type="checkbox" checked={prefs.showAdult} onChange={(e) => attempt(() => post('options', { showAdult: e.target.checked }))} />Show uncensored and NSFW models</label>
          <small>Adds them to the lists of models. They may write or draw things for adults, even unasked. Some well-known models are marked by their service too, because they allow it.</small>
        </div>
        <label className="field">
          <span>Colours</span>
          <select value={prefs.theme} onChange={(e) => setTheme(e.target.value as Theme)}>
            <option value="">Like the system</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </select>
        </label>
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
      </section>
    </Dialog>
  )
}

/** One thing to choose for a service: the name of its setting, what is in use, and what there is. Those in adult are hidden unless all is set. */
type Pick = { label: string; name: string; value: string; list?: string[]; blind?: string[]; none?: string; help?: string; adult?: string[]; all?: boolean; brief?: boolean }

/** The models that write, by purpose. Only the first has to be chosen. */
function writers({ text, talk, eye, list, blind = [], adult, all }: { text: string; talk?: string; eye?: string; list?: string[]; blind?: string[]; adult?: string[]; all: boolean }): Pick[] {
  const cannot = blind.includes(text) && !eye
  const rest = { none: 'Same as the text model', adult, all, brief: true }
  return [
    { label: 'Text model', name: 'chatModel', value: text, list, blind, adult, all, help: `Writes prompts, characters, comics and lorebooks.${cannot ? ' This one cannot look at pictures. Choose a picture model below to have them checked.' : ''}` },
    { ...rest, label: 'Chat model', name: 'talkModel', value: talk ?? '', list, blind, help: 'Writes the replies in Chat and Roleplay.' },
    { ...rest, label: 'Picture model', name: 'eyeModel', value: eye ?? '', list: list?.filter((m) => !blind.includes(m)), help: 'Looks at pictures: checks them, describes them, and answers in Chat when there are any.' },
  ]
}

const uses = {
  cloud: { now: 'draws your pictures now', every: 'picture' },
  think: { now: 'improves and checks now', every: 'piece of writing, chat reply and check' },
  speech: { now: 'reads aloud and takes dictation now', every: 'message read aloud and every dictation' },
}

/** Chooses a service, for drawing ("cloud"), for writing and checking ("think") or for speech.
 *  One that draws and writes is in two places: its key under Drawing (part "key"), and how it writes under Writing (part "writing"). */
function Paid({ service, path, active, picks, checks, subscribed, part }: { service: Service; path: keyof typeof uses; active: boolean; picks: Pick[]; checks?: boolean; subscribed?: boolean; part?: 'key' | 'writing' }) {
  const { id, name, regions, plan, passes } = service
  const [key, setKey] = useState('')
  const [region, setRegion] = useState(service.region || regions?.[0].id || '')
  const [remember, setRemember] = useState(service.kept)
  const speech = path === 'speech'
  const kept = speech ? service.freeSpeech : service.onlyFree
  const [free, setFree] = useState(kept)
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const writes = path === 'think' || !!checks
  const canFree = !!service.free && (speech || writes)
  useEffect(() => setFree(kept), [kept])
  const canInclude = !!service.offer && writes && part !== 'key' && active && (!!subscribed || service.included)

  async function go(extra: object = {}) {
    setBusy(true)
    setError('')
    try {
      await post(path, { service: id, key, region, remember, ...(canFree && { [speech ? 'freeSpeech' : 'free']: free }), ...extra })
      setConsent(false)
      setKey('')
      say(`${name} ${uses[path].now}`)
    } catch (e) {
      const m = (e as Error).message
      if (m === 'cloud-consent') setConsent(true)
      else setError(m.charAt(0).toUpperCase() + m.slice(1) + '.')
      if (m !== 'cloud-consent') setFree(kept)
    }
    setBusy(false)
  }
  const changed = key.trim() !== '' || region !== (service.region || regions?.[0].id || '') || remember !== service.kept
  const nothing = canFree && free && path !== 'cloud' // costs nothing
  const every = path === 'cloud' && checks && !free ? 'picture, piece of writing, chat reply and check' : uses[path].every

  return (
    <form onSubmit={(e) => { e.preventDefault(); go() }}>
      {part !== 'writing' && <>
      <label className="field">
        <span>{name} API key</span>
        <input type="password" value={key} onChange={(e) => setKey(e.target.value)} autoComplete="off"
          placeholder={service.hasKey ? 'Leave empty to keep the current one' : 'From your account with ' + name} />
        <small>{plan ? `Requests count towards your ${name} plan. The free plan can write and check, but not draw.` : service.free ? `${name} charges your account for API use, except for its free models.` : passes ? `${name} charges your account for API use.` : `${name} charges your account for API use. A subscription to its app normally does not cover it.`}</small>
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
      </>}
      {canFree && !(part === 'key' && active) && <>
        <label className="switch"><input type="checkbox" checked={free} disabled={busy} onChange={(e) => {
          setFree(e.target.checked)
          if (active) go({ [speech ? 'freeSpeech' : 'free']: e.target.checked, remember: service.kept })
        }} />{speech ? 'Only free voices' : 'Only free text models'}</label>
        <small className="indent">{speech ? 'Dictation has no free models. It stays off unless you choose one that costs money.' : `Which models are free changes from day to day. ${name} allows about 20 free requests a minute and 50 a day, or 1,000 a day once you have bought 10 credits.${path === 'cloud' ? ' Pictures still cost money.' : ''}`}</small>
      </>}
      {canInclude && <>
        <label className="switch"><input type="checkbox" checked={service.included} disabled={busy} onChange={(e) => go({ included: e.target.checked, remember: service.kept })} />Only text models in my subscription</label>
        <small className="indent">{!subscribed && `${name} says you have no subscription at the moment, so they are charged. `}Pictures and speech still cost money. Past the limits of your subscription, {name} may charge your balance, depending on the settings of your account there.</small>
      </>}
      {active && picks.map((p) => p.list && p.list.length > 0 && <Choice key={p.name} pick={p} busy={busy} onPick={(v) => go({ [p.name]: v, remember: service.kept })} />)}
      {error && <p className="error" role="alert">{error}</p>}
      {consent ? (
        <div className="consent" ref={bringIntoView}>
          <h3>This sends your work to {name}{nothing ? '' : plan ? ' and uses your plan' : ' and costs money'}</h3>
          <p>{speech ? 'Messages you have read aloud, what you dictate, and sounds you attach' : <>Your prompts{writes ? ', chats, characters and comic scripts' : ' and character portraits'}, and any pictures you {path === 'think' ? 'check' : checks ? 'edit, fix or check' : 'edit or fix'}, including your own photos,</>} are sent to {name}, whose terms and privacy policy apply.{passes && ' It passes them on to the company behind the model you choose, which has its own.'} {nothing ? 'Only free models are used.' : `Every ${every} ${plan ? 'counts towards your plan' : 'is charged to your account'} there.`}{canFree && free && ' Companies that offer free models may keep what you send, and train on it.'}</p>
          {writes && <p>Automatic checks will be switched off, so pictures are only checked when you ask. You can switch them back on at the top of the window.</p>}
          <div className="row wrap"><button type="button" className="primary" disabled={busy} onClick={() => go({ consent: true })}>{busy ? 'Connecting…' : `Agree and use ${name}`}</button><button type="button" onClick={() => setConsent(false)}>Cancel</button></div>
        </div>
      ) : part !== 'writing' && (!active || changed) && <div className="row"><button className="primary" disabled={busy || (!key.trim() && !service.hasKey)}>{busy ? 'Connecting…' : active ? 'Save' : `Use ${name}`}</button></div>}
    </form>
  )
}

/** The question must not open below the visible part of the dialog. */
const bringIntoView = (e: HTMLElement | null) => e?.scrollIntoView({ block: 'nearest' })

const LONG = 25 // more than this is easier to search than to scroll through

/** Chooses a model. A long list can be searched by typing. */
function Choice({ pick, busy, onPick }: { pick: Pick; busy: boolean; onPick: (v: string) => void }) {
  const { label, name, value, blind, none, help, adult = [], all, brief } = pick
  const hidden = (m: string) => !all && m !== value && adult.includes(m)
  const list = (pick.list ?? []).filter((m) => !hidden(m))
  const kept = (pick.list ?? []).length - list.length
  const [typed, setTyped] = useState<string | null>(null) // null = not being changed
  const note = (m: string) => (blind?.includes(m) ? 'cannot look at pictures' : '')
  const choose = (v: string) => {
    const got = v.trim()
    if (got && hidden(got) && pick.list?.includes(got)) return say(`${got} is uncensored. Turn on “Show uncensored and NSFW models” under General first`, true)
    if (got && got !== value && !list.includes(got) && got !== none) return say(`There is no model called ${got}`, true)
    setTyped(null)
    if (got && got !== (value || none)) onPick(got === none ? 'none' : got)
  }
  return (
    <label className="field">
      <span>{label}</span>
      {list.length <= LONG ? (
        <select value={value || none} disabled={busy} onChange={(e) => choose(e.target.value)}>
          {none && <option>{none}</option>}
          {list.map((m) => <option key={m} value={m}>{note(m) ? `${m} (${note(m)})` : m}</option>)}
        </select>
      ) : <>
        {/* Emptied while it is used, because only what matches is suggested. */}
        <input value={typed ?? (value || none)} placeholder={value || none} list={'list-' + name} disabled={busy} spellCheck={false} autoComplete="off"
          onFocus={() => setTyped('')} onBlur={() => (typed && list.includes(typed) ? choose(typed) : setTyped(null))}
          onChange={(e) => {
            const how = (e.nativeEvent as InputEvent).inputType
            if ((!how || how === 'insertReplacementText') && (list.includes(e.target.value) || e.target.value === none)) { choose(e.target.value); e.target.blur() } else setTyped(e.target.value)
          }}
          onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); choose(typed ?? '') } }} />
        <datalist id={'list-' + name}>{none && <option value={none} />}{list.map((m) => <option key={m} value={m}>{note(m)}</option>)}</datalist>
      </>}
      <small>{list.length > LONG && `${list.length} to choose from. Type a part of the name, then choose one or press Enter. `}{name === 'hordeText' && note(value) && 'This one cannot look at pictures, so it cannot check them. '}{help}{kept > 0 && !brief && ` ${kept === 1 ? '1 uncensored model is' : `${kept} uncensored models are`} hidden.`}</small>
    </label>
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

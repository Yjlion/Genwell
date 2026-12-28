import { useEffect, useRef, useState } from 'react'
import { attempt, get, openChat, post, say, useChat } from '../api'
import { Dialog } from '../Connect'
import { stacks } from '../Gallery'
import { useIncoming } from '../Import'
import { go } from '../nav'
import { Notes, useAutosave } from '../Shared'
import { Viewer } from '../Viewer'
import type { Attachment, Chat as Whole, Message, Shape, State } from '../types'
import { base64, MOST_FILES, soundUpload, toUpload, type Upload } from './Attach'
import { Drawn, Edit, useFollow, Versions } from './Conversation'
import { copy, Markdown } from './Markdown'
import { chooseVoice, chosenVoice, clock, useRecorder } from './Sound'

const ME = 'assistant'

/** What is written but not sent, for each chat. It is lost only when the window closes. */
type Draft = { text: string; files: Upload[]; web: boolean; draw: boolean; shape: Shape }
const blank: Draft = { text: '', files: [], web: false, draw: false, shape: 'square' }
const drafts = new Map<string, Draft>()

export function Chat({ s, id, onConnect }: { s: State; id: string; onConnect: () => void }) {
  const chat = useChat()
  const chats = s.chats.filter((c) => c.kind === 'assistant')
  const known = chats.some((c) => c.id === id)
  useEffect(() => { attempt(() => openChat(known ? id : '')) }, [id, known])
  useEffect(() => () => { openChat('') }, [])
  const open = chat && chat.id === id ? chat : null

  return (
    <div className="split chatting">
      <aside className="composer">
        <a className="button primary wide" href="#chat">New chat</a>
        <nav className="chats" aria-label="Chats">
          {chats.map((c) => (
            <a key={c.id} href={'#chat/' + c.id} aria-current={c.id === id ? 'page' : undefined}>
              <span><b>{c.title || 'New chat'}</b><small>{s.replies.some((r) => r.chat === c.id) ? 'Writing…' : new Date(c.updated).toLocaleDateString([], { day: 'numeric', month: 'short' })}</small></span>
            </a>
          ))}
        </nav>
      </aside>
      {open ? <Talk key={id} s={s} chat={open} onConnect={onConnect} />
        : known ? <main className="stage" />
        : <Talk key="" s={s} onConnect={onConnect} />}
    </div>
  )
}

function Talk({ s, chat, onConnect }: { s: State; chat?: Whole; onConnect: () => void }) {
  const [options, setOptions] = useState(false)
  const [editing, setEditing] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const messages = chat?.messages ?? []
  const path = 'chats/' + chat?.id
  const reply = s.replies.find((r) => r.chat === chat?.id)
  const online = s.conn.status === 'online'
  const writes = online && s.conn.caps.text
  const said = messages.filter((m) => !m.picture)
  const last = messages.at(-1)
  const mine = (x: { app?: string; owner?: string }) => x.app === ME && x.owner === chat?.id
  const pics = stacks(s.images.filter(mine), s.jobs.filter(mine))
  const { list, follow, down, onScroll } = useFollow([chat?.messages, reply?.text, reply?.step, !reply, s.jobs, s.images])
  useEffect(() => { if (open && !s.images.some((i) => i.id === open)) setOpen(null) }, [s.images, open])

  const change = (m: Message, body: object) => attempt(async () => { await post(path + '/message', { message: m.id, ...body }); setEditing('') })
  const again = (m: Message, text: string) => {
    const later = messages.slice(messages.indexOf(m) + 1).length
    if (later > 1 && !confirm(`Ask again and delete the ${later} messages after this one? This cannot be undone.`)) return
    follow.current = true
    change(m, { text, again: true })
  }
  const waiting = reply?.step ? reply.step + '…' : reply && s.jobs.some((j) => j.status === 'running') ? 'Waiting for the current picture…' : 'Thinking…'
  /** The question an answer belongs to. */
  const asked = (at: number) => messages.slice(0, at).findLast((m) => !m.who && !m.picture && !m.draw)

  return (
    <main className="room">
      <header>
        <h2>{chat ? chat.title || 'New chat' : 'New chat'}</h2><span className="grow" />
        {chat && <>
          <a className="button quiet" href={`/api/${path}/export`} download title="The whole chat as a Markdown file">Download chat</a>
          <button className="quiet" onClick={() => setOptions(true)}>Chat settings</button>
        </>}
      </header>
      <div className="messages" ref={list} role="log" aria-label="Messages" tabIndex={0} onScroll={onScroll}>
        <Notes s={s} onConnect={onConnect} pictures={false} />
        {!messages.length && <div className="empty"><h2>What can I help with?</h2><p>Ask a question, or attach pictures, documents and sound. You can also drop or paste them here.</p></div>}
        {messages.map((m, at) => {
          if (m.picture) return <Drawn key={m.id} s={s} m={m} pics={pics} alt="The drawn picture" onOpen={setOpen} onLoad={down} onRemove={() => change(m, { delete: true })} />
          const anew = reply?.message === m.id
          const shown = anew ? reply!.text : m.texts[m.at] ?? ''
          if (!m.who) return (
            <article key={m.id} className="mine" aria-label="You">
              <div className="says">
                {!!m.files?.length && <Files s={s} chat={chat!.id} files={m.files} onOpen={setOpen} onLoad={down} />}
                {editing === m.id ? <Edit text={shown} label="Save and ask again" empty={!!m.files?.length} onCancel={() => setEditing('')} onSave={(t) => again(m, t)} /> : shown && <p>{shown}</p>}
                {editing !== m.id && !reply && <div className="acts">
                  {!m.draw && <button className="quiet small" disabled={!writes} onClick={() => setEditing(m.id)}>Edit</button>}
                  <button className="quiet small" onClick={() => confirm('Delete this message?') && change(m, { delete: true })}>Delete</button>
                </div>}
              </div>
            </article>
          )
          return (
            <article key={m.id} className="answer" aria-label="Answer" aria-busy={anew}>
              <div className="says">
                {shown ? <Markdown text={shown} /> : <p className="hint">{waiting}</p>}
                {!anew && <Sources of={asked(at)} />}
                {!anew && m.note && <p className="hint">{m.note}</p>}
                {!reply && <div className="acts">
                  <Versions m={m} onPick={(at) => change(m, { at })} />
                  <button className="quiet small" onClick={() => copy(shown)}>Copy</button>
                  {m === said.at(-1) && <button className="quiet small" disabled={!writes} onClick={() => { follow.current = true; change(m, { rewrite: true }) }}>Regenerate</button>}
                  <button className="quiet small" onClick={() => confirm('Delete this message?') && change(m, { delete: true })}>Delete</button>
                  <Aloud key={m.at + shown} s={s} path={path} m={m} />
                </div>}
              </div>
            </article>
          )
        })}
        {reply && !reply.message && (
          <article className="answer" aria-label="Answer" aria-busy="true">
            <div className="says">{reply.text ? <Markdown text={reply.text} /> : <p className="hint"><i className="spin" />{waiting}</p>}</div>
          </article>
        )}
        {!reply && last && !last.who && !last.picture && !last.draw && (
          <div className="row"><span className="hint">No answer yet.</span><button className="small" disabled={!writes} onClick={() => { follow.current = true; attempt(() => post(path + '/speak', { who: ME })) }}>Try again</button></div>
        )}
      </div>
      <Input s={s} chat={chat?.id ?? ''} writing={!!reply} onSent={() => { follow.current = true }} onStop={() => attempt(() => post(path + '/stop'))} />
      {options && chat && <Options s={s} chat={chat} onClose={() => setOptions(false)} />}
      {open && <Viewer s={s} all={pics} shown={pics} id={open} onOpen={setOpen} />}
    </main>
  )
}

const size = (n: number) => (n > 1e6 ? `${(n / 1e6).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1e3))} kB`)

function Files({ s, chat, files, onOpen, onLoad }: { s: State; chat: string; files: Attachment[]; onOpen: (id: string) => void; onLoad: () => void }) {
  return (
    <div className="files">
      {files.map((f) => {
        const url = `/api/files/${chat}/${f.id}`
        if (f.kind === 'picture') return s.images.some((i) => i.id === f.id)
          ? <button key={f.id} className="thumb" aria-label={`Open ${f.name}`} onClick={() => onOpen(f.id)}><img src={`/api/images/${f.id}/thumb`} alt={f.name} onLoad={onLoad} /></button>
          : <small key={f.id}>{f.name} was deleted</small>
        if (f.kind === 'sound') return (
          <div key={f.id} className="sound">
            <audio controls preload="metadata" src={url + '?play'} aria-label={f.name} />
            {f.heard && <small>{f.said ? `“${f.said}”` : 'No speech was recognised.'}</small>}
          </div>
        )
        return <a key={f.id} className="button small file" href={url} download={f.name} title="Download"><span>{f.name}</span><small>{size(f.size)}</small></a>
      })}
    </div>
  )
}

/** Where an answer comes from, if the web was searched for it. */
function Sources({ of }: { of?: Message }) {
  if (!of?.query) return null
  return (
    <section className="sources" aria-label="Sources">
      <small>{of.found?.length ? `Searched the web for “${of.query}”` : `Nothing was found on the web for “${of.query}”`}</small>
      {!!of.found?.length && <ol>{of.found.map((f) => <li key={f.url}><a href={f.url} target="_blank" rel="noreferrer">{f.title || f.url}</a> <small>{new URL(f.url).hostname}</small></li>)}</ol>}
    </section>
  )
}

/** Reads an answer aloud. */
function Aloud({ s, path, m }: { s: State; path: string; m: Message }) {
  const [sound, setSound] = useState('')
  const [busy, setBusy] = useState<AbortController | null>(null)
  const running = useRef<AbortController | null>(null)
  useEffect(() => () => running.current?.abort(), [])
  useEffect(() => () => { if (sound) URL.revokeObjectURL(sound) }, [sound])
  const able = s.conn.status === 'online' && s.conn.caps.speak
  const start = async () => {
    const stop = running.current = new AbortController()
    setBusy(stop)
    const got = await attempt(() => post<{ sound: string }>(path + '/aloud', { message: m.id, voice: chosenVoice() }, stop.signal))
    if (stop.signal.aborted) return
    setBusy(null)
    if (got) setSound(URL.createObjectURL(new Blob([Uint8Array.from(atob(got.sound), (c) => c.charCodeAt(0))], { type: 'audio/wav' })))
  }
  if (sound) return <span className="sound"><audio controls autoPlay src={sound} aria-label="Read aloud" /><a className="button quiet small" href={sound} download="answer.wav">Download sound</a></span>
  if (busy) return <button className="quiet small" onClick={() => { busy.abort(); setBusy(null) }}><i className="spin" />Stop reading</button>
  return <button className="quiet small" disabled={!able} title={able ? '' : 'Needs a text-to-speech model in koboldcpp'} onClick={start}>Read aloud</button>
}

const shapes: [Shape, string][] = [['square', 'Square'], ['portrait', 'Portrait'], ['landscape', 'Landscape'], ['wide', 'Wide']]

function Input({ s, chat, writing, onSent, onStop }: { s: State; chat: string; writing: boolean; onSent: () => void; onStop: () => void }) {
  const [d, setD] = useState(drafts.get(chat) ?? blank)
  const [busy, setBusy] = useState('')
  const picker = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLTextAreaElement>(null)
  const rec = useRecorder()
  const [purpose, setPurpose] = useState<'dictate' | 'attach'>('dictate')
  const recording = rec.seconds !== null
  // Kept outside, because a file can finish loading after another chat was opened.
  const edit = (f: (d: Draft) => Draft) => { const next = f(drafts.get(chat) ?? blank); drafts.set(chat, next); setD(next) }

  const { caps } = s.conn
  const online = s.conn.status === 'online'
  const hears = caps.hear || caps.transcribe
  const has = (kind: Upload['kind']) => d.files.some((f) => f.kind === kind)
  const problem = !online ? ''
    : d.draw ? (!caps.image ? 'Drawing needs an image model in koboldcpp, or a paid service.' : d.files.length > 1 || has('file') || has('sound') ? 'A picture can be made from words and one other picture. Remove the other files.' : '')
    : has('picture') && !caps.vision ? 'This text model cannot look at pictures. Load a vision model in koboldcpp, or remove the picture.'
    : has('sound') && !hears ? 'Nothing here can listen to sound. Load a speech-to-text model in koboldcpp, or remove the sound.'
    : d.web && !caps.search ? 'Searching the web needs koboldcpp, started with WebSearch enabled.' : ''
  const ready = online && !busy && !recording && !writing && !problem && (d.draw ? !!d.text.trim() : caps.text && (!!d.text.trim() || d.files.length > 0))

  const add = async (files: File[]) => {
    if (busy) return say('Wait until the last file is ready', true)
    for (const [n, f] of files.entries()) {
      if ((drafts.get(chat)?.files.length ?? 0) >= MOST_FILES) { say(`A message can have at most ${MOST_FILES} files`, true); break }
      setBusy(files.length > 1 ? `Reading file ${n + 1} of ${files.length}…` : `Reading ${f.name}…`)
      const up = await attempt(() => toUpload(f))
      if (up) edit((d) => ({ ...d, files: [...d.files, up] }))
    }
    setBusy('')
  }
  const over = useIncoming(add)

  const send = async () => {
    if (!ready) return
    setBusy('Sending…')
    onSent()
    await attempt(async () => {
      const id = chat || (await post<{ id: string }>('chats/new', { kind: ME })).id
      try {
        await post(`chats/${id}/ask`, { text: d.text, files: d.files.map(({ name, kind, data, text }) => ({ name, kind, data, text })), web: d.web, draw: d.draw, shape: d.shape })
      } catch (e) {
        if (!chat) await post(`chats/${id}/delete`).catch(() => {})
        throw e
      }
      edit((d) => ({ ...d, text: '', files: [], draw: false }))
      if (!chat) {
        if (d.web) drafts.set(id, { ...blank, web: true })
        drafts.delete('')
        go('chat', id)
      }
    })
    setBusy('')
  }

  const finish = async () => {
    setBusy(purpose === 'dictate' ? 'Writing down what you said…' : 'Preparing the recording…')
    await attempt(async () => {
      const wav = await rec.done()
      if (purpose === 'attach') {
        const time = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }).replace(/:/g, '.')
        const up = await soundUpload(wav, `Recording ${time}.wav`)
        edit((d) => ({ ...d, files: [...d.files, up] }))
      } else {
        const { text } = await post<{ text: string }>('chats/dictate', { sound: await base64(wav) })
        edit((d) => ({ ...d, text: (d.text.trimEnd() + ' ' + text).trimStart() }))
      }
    })
    setBusy('')
    box.current?.focus()
  }
  const record = (p: 'dictate' | 'attach') => { setPurpose(p); rec.start() }

  return (
    <footer>
      {d.files.length > 0 && (
        <ul className="files" aria-label="Attached">
          {d.files.map((f) => (
            <li key={f.key}>
              {f.kind === 'picture' && <img src={'data:image/png;base64,' + f.data} alt="" />}
              <span><b title={f.name}>{f.name}</b><small>{f.kind === 'sound' ? 'Sound, ' : ''}{size(f.size)}</small></span>
              <button className="quiet small" aria-label={`Remove ${f.name}`} disabled={!!busy} onClick={() => edit((d) => ({ ...d, files: d.files.filter((x) => x !== f) }))}>Remove</button>
            </li>
          ))}
        </ul>
      )}
      {problem && <p className="hint" role="status">{problem}</p>}
      <textarea ref={box} aria-label="Your message" rows={3} value={d.text} autoFocus
        placeholder={d.draw ? (d.files.length ? 'What should change in the picture?' : 'Describe the picture') : 'Ask anything'} onChange={(e) => edit((d) => ({ ...d, text: e.target.value }))}
        onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send() } }} />
      <div className="row wrap">
        {recording ? <>
          <span role="status"><i className="dot rec" /> Recording {clock(rec.seconds!)}</span>
          <button className="primary" onClick={finish}>{purpose === 'dictate' ? 'Write it down' : 'Attach recording'}</button>
          <button onClick={rec.cancel}>Cancel</button>
        </> : <>
          <button disabled={!!busy} title="Pictures, sound, text, PDF and Word files. You can also drop or paste them." onClick={() => picker.current!.click()}>Attach</button>
          <button disabled={!!busy || !online || !caps.transcribe} title={caps.transcribe ? 'Speak, and it is written into the message' : 'Needs a speech-to-text model in koboldcpp'} onClick={() => record('dictate')}>Dictate</button>
          <button disabled={!!busy || !online || !hears} title={hears ? 'Record a sound and attach it' : 'Needs a speech-to-text model in koboldcpp, or a text model that can hear'} onClick={() => record('attach')}>Record</button>
          <button aria-pressed={d.web && !d.draw} disabled={!d.web && (d.draw || !online || !caps.search)} title={caps.search ? 'koboldcpp searches the web before the answer is written' : 'Needs koboldcpp, started with WebSearch enabled'} onClick={() => edit((d) => ({ ...d, web: !d.web }))}>Search the web</button>
          <button aria-pressed={d.draw} disabled={!d.draw && (!online || !caps.image)} title={caps.image ? 'Answer with a picture, or change the attached one' : 'Needs an image model in koboldcpp, or a paid service'} onClick={() => edit((d) => ({ ...d, draw: !d.draw, web: false }))}>Draw</button>
          {d.draw && !d.files.length && <select className="auto" aria-label="Shape" value={d.shape} onChange={(e) => edit((d) => ({ ...d, shape: e.target.value as Shape }))}>{shapes.map(([v, name]) => <option key={v} value={v}>{name}</option>)}</select>}
          <span className="hint" role="status">{busy}</span>
        </>}
        <span className="grow" />
        {writing ? <button onClick={onStop}><i className="spin" />Stop</button> : <button className="primary" disabled={!ready} onClick={send}>Send</button>}
      </div>
      <input ref={picker} type="file" multiple hidden aria-label="Files to attach" onChange={(e) => { add([...e.target.files!]); e.target.value = '' }} />
      {over && <div className="dropping">Drop to attach</div>}
    </footer>
  )
}

function Options({ s, chat, onClose }: { s: State; chat: Whole; onClose: () => void }) {
  const [v, setV] = useState({ title: chat.title, instructions: chat.instructions ?? '' })
  const [voices, setVoices] = useState<string[]>([])
  const [voice, setVoice] = useState(chosenVoice())
  const speaks = s.conn.status === 'online' && s.conn.caps.speak
  useAutosave(v, (x) => post(`chats/${chat.id}/change`, x))
  useEffect(() => { if (speaks) attempt(async () => setVoices((await get<{ voices: string[] | null }>('voices')).voices ?? [])) }, [speaks])
  return (
    <Dialog title="Chat settings" onClose={onClose} side>
      <div className="settings">
        <label className="field"><span>Title</span><input value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} /></label>
        <label className="field"><span>Instructions</span><textarea rows={5} value={v.instructions} onChange={(e) => setV({ ...v, instructions: e.target.value })} placeholder="Answer briefly, in plain words" /><small>The model follows them in this chat only.</small></label>
        <label className="field"><span>Voice for reading aloud</span>
          <select value={voices.includes(voice) ? voice : ''} disabled={!voices.length} onChange={(e) => { setVoice(e.target.value); chooseVoice(e.target.value) }}>
            <option value="">koboldcpp's own choice</option>{voices.map((x) => <option key={x}>{x}</option>)}
          </select>
          <small>{speaks ? 'Used in every chat.' : 'Needs a text-to-speech model in koboldcpp.'}</small>
        </label>
        <button onClick={() => confirm('Delete this chat with its pictures and files? This cannot be undone.') && attempt(async () => { await post(`chats/${chat.id}/delete`); drafts.delete(chat.id); onClose(); go('chat') })}>Delete chat</button>
      </div>
    </Dialog>
  )
}

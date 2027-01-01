import { Fragment, useEffect, useRef, useState } from 'react'
import { attempt, openChat, post, say, toTrash, useChat } from '../api'
import { Dialog } from '../Connect'
import { Branch, Drawn, Edit, useFollow, Versions } from '../chat/Conversation'
import { Aloud, canSpeak, joined, Mic, readsReplies, usualVoice, Voice } from '../chat/Sound'
import { chargesFor, payee } from '../costs'
import { stacks } from '../Gallery'
import { go } from '../nav'
import { avatarOf, Chips, Empty, Face, Notes, unsent, useAutosave, waitsForPicture } from '../Shared'
import { Search, useFound } from '../chat/Search'
import { styles } from '../characters/Characters'
import { Lorebook, tidy, type Book } from '../characters/Lorebook'
import { Viewer } from '../Viewer'
import type { Character, Chat, Me as Who, Message, State } from '../types'

type Props = { s: State; id: string; message: string; onConnect: () => void }

export function Roleplay({ s, id, message, onConnect }: Props) {
  const chat = useChat()
  const chats = s.chats.filter((c) => !c.kind)
  const [picking, setPicking] = useState(false)
  const [me, setMe] = useState(false)
  const known = chats.some((c) => c.id === id)
  useEffect(() => { attempt(() => openChat(known ? id : '')) }, [id, known])
  useEffect(() => () => { openChat('') }, [])

  return (
    <div className="split chatting">
      <aside className="composer">
        <button className="primary wide" onClick={() => setPicking(true)}>New chat</button>
        <Search kind=""><nav className="chats" aria-label="Chats">
          {chats.map((c) => (
            <a key={c.id} href={'#roleplay/' + c.id} aria-current={c.id === id ? 'page' : undefined}>
              <span className="faces">{c.members.slice(0, 3).map((m) => <Face key={m} s={s} c={s.characters.find((x) => x.id === m)} name={c.names[m]} />)}</span>
              <span><b>{c.title}</b><small>{s.replies.some((r) => r.chat === c.id) ? 'Writing…' : new Date(c.updated).toLocaleDateString([], { day: 'numeric', month: 'short' })}</small></span>
            </a>
          ))}
        </nav></Search>
        <div className="actions"><button className="wide" onClick={() => setMe(true)}>About you{s.prefs.me.name && `: ${s.prefs.me.name}`}</button></div>
      </aside>
      {chat && chat.id === id ? <Room key={id} s={s} chat={chat} message={message} onConnect={onConnect} /> : (
        <main className="stage">
          <Notes s={s} onConnect={onConnect} pictures={false} />
          {!known && <Empty title={chats.length ? 'Choose a chat' : 'Who would you like to talk to?'}>
            <p>{s.characters.length ? 'Start a new chat with one character, or with several at once.' : 'Build a character first, or import a card. Then you can chat with them here.'}</p>
            <button className="primary" onClick={() => (s.characters.length ? setPicking(true) : go('characters'))}>{s.characters.length ? 'New chat' : 'Go to Characters'}</button>
          </Empty>}
        </main>
      )}
      {picking && <Picker s={s} onClose={() => setPicking(false)} onPick={(members, persona) => attempt(async () => { go('roleplay', (await post<{ id: string }>('chats/new', { members, persona })).id); setPicking(false) })} />}
      {me && <Me s={s} onClose={() => setMe(false)} />}
    </div>
  )
}

function Picker({ s, onClose, onPick }: { s: State; onClose: () => void; onPick: (ids: string[], persona: string) => void }) {
  const [ids, setIds] = useState<string[]>([])
  const [persona, setPersona] = useState('')
  const shown = s.characters.find((c) => c.id === ids.at(-1))
  const me = (s.prefs.personas.find((p) => p.id === persona) ?? s.prefs.me).name
  return (
    <Dialog title="New chat" onClose={onClose}>
      {s.characters.length ? <p className="hint">Choose one character, or several for a group.</p> : <p>There are no characters yet. <a href="#characters">Build one</a> first.</p>}
      {s.characters.length > 0 && <div className="pick">
        <Members s={s} ids={ids} onChange={setIds} bios={me} />
        {shown ? <Bio key={shown.id} s={s} c={shown} me={me} /> : <p className="hint bio">Choose somebody to read about them.</p>}
      </div>}
      <Persona s={s} value={persona} onChange={setPersona} />
      <button className="primary wide" disabled={!ids.length} onClick={() => onPick(ids, persona)}>Start{ids.length > 1 ? ` with ${ids.length} characters` : ''}</button>
    </Dialog>
  )
}

/** Cards call the two of you {{char}} and {{user}}. */
const named = (c: Character, me: string, text: string) => text.replace(/\{\{char\}\}|<bot>/gi, () => c.name || 'Unnamed').replace(/\{\{user\}\}|<user>/gi, () => me || 'You').trim()

/** Who somebody is, to decide whether to talk to them. */
function Bio({ s, c, me }: { s: State; c: Character; me: string }) {
  const pic = avatarOf(s, c)
  const parts = [['About', c.about || c.idea || ''], ['Personality', c.personality], ['Situation', c.scenario], ['First message', c.greeting]]
    .map(([title, text]) => [title, named(c, me, text)]).filter(([, text]) => text)
  return (
    <section className="bio" aria-label={`About ${c.name || 'Unnamed'}`} tabIndex={0}>
      <header>{pic && <img src={`/api/images/${pic.id}/thumb`} alt="" />}<h3>{c.name || 'Unnamed'}</h3></header>
      {parts.length ? parts.map(([title, text]) => <div key={title}><b>{title}</b><Text text={text} /></div>) : <p className="hint">Not described yet.</p>}
    </section>
  )
}

/** bios is who the person is, to say a little about each character too. */
function Members({ s, ids, onChange, bios }: { s: State; ids: string[]; onChange: (ids: string[]) => void; bios?: string }) {
  return (
    <div className="members">
      {s.characters.map((c) => (
        <label key={c.id} className="switch">
          <input type="checkbox" aria-label={c.name || 'Unnamed'} aria-describedby={bios !== undefined ? 'bio-' + c.id : undefined} checked={ids.includes(c.id)} disabled={!ids.includes(c.id) && ids.length >= 8} onChange={(e) => onChange(e.target.checked ? [...ids, c.id] : ids.filter((x) => x !== c.id))} />
          <Face s={s} c={c} /><span>{c.name || 'Unnamed'}{bios !== undefined && <small id={'bio-' + c.id}>{named(c, bios, c.about || c.idea || c.personality) || 'Not described yet'}</small>}</span>
        </label>
      ))}
    </div>
  )
}

/** Who the person is in a chat, if they have made up more than one. */
function Persona({ s, value, onChange }: { s: State; value: string; onChange: (id: string) => void }) {
  const list = s.prefs.personas
  if (!list.length) return null
  return (
    <label className="field"><span>You are</span>
      <select value={list.some((p) => p.id === value) ? value : ''} onChange={(e) => onChange(e.target.value)}>
        <option value="">{s.prefs.me.name || 'You'}</option>
        {list.map((p) => <option key={p.id} value={p.id}>{p.name || 'Unnamed'}</option>)}
      </select></label>
  )
}

function Choice<T extends string>({ label, value, options, onChange, help }: { label: string; value: T; options: [T, string][]; onChange: (v: T) => void; help?: string }) {
  return (
    <div className="field" role="group" aria-label={label}>
      <span>{label}</span>
      <div className="chips">{options.map(([id, name]) => <button key={id} type="button" aria-pressed={value === id} onClick={() => onChange(id)}>{name}</button>)}</div>
      {help && <small>{help}</small>}
    </div>
  )
}

function Me({ s, onClose }: { s: State; onClose: () => void }) {
  const [list, setList] = useState<(Who & { id: string; key: number })[]>([{ id: '', ...s.prefs.me, key: 0 }, ...s.prefs.personas.map((p, i) => ({ ...p, key: i + 1 }))])
  const [at, setAt] = useState(0)
  const now = list[at]
  const set = (change: Partial<Who>) => setList(list.map((p, i) => (i === at ? { ...p, ...change } : p)))
  const label = (p: Who, i: number) => p.name.trim() || (i ? 'Unnamed' : 'You')
  return (
    <Dialog title="About you" onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); attempt(async () => {
        const [me, ...others] = list.map(({ id, name, about }) => ({ id, name, about }))
        await post('options', { me: { name: me.name, about: me.about }, personas: others.filter((p) => p.name.trim() || p.about.trim()) })
        onClose()
      }) }}>
        <p className="hint">What characters know about you. It can be made up. Add another to be someone else in some chats.</p>
        <div className="chips" role="group" aria-label="Who you are">
          {list.map((p, i) => <button key={p.key} type="button" aria-pressed={i === at} onClick={() => setAt(i)}>{label(p, i)}</button>)}
          <button type="button" onClick={() => { setList([...list, { id: '', name: '', about: '', key: Math.max(...list.map((p) => p.key)) + 1 }]); setAt(list.length) }}>Add another</button>
        </div>
        <label className="field"><span>Your name</span><input key={now.key} value={now.name} onChange={(e) => set({ name: e.target.value })} placeholder="You" autoFocus={at > 0} /></label>
        <label className="field"><span>Who you are</span><textarea rows={4} value={now.about} onChange={(e) => set({ about: e.target.value })} placeholder="A ship's doctor, tall, with a grey coat and a bad leg" /></label>
        <p className="hint">{at ? 'Choose this one in a new chat, or under Chat settings.' : 'This is who you are unless you choose someone else for a chat.'}
          {at > 0 && <> <button type="button" className="quiet small" onClick={() => { setList(list.filter((_, i) => i !== at)); setAt(0) }}>Remove</button></>}</p>
        <button className="primary wide">Save</button>
      </form>
    </Dialog>
  )
}

/** *What somebody does* in italics, **emphasis** in bold. Everything else stays as it is. */
function Text({ text }: { text: string }) {
  return <p>{text.split(/(\*\*[^*\n]+\*\*|\*[^*\n]+\*)/).map((t, i) => (
    i % 2 === 0 ? <Fragment key={i}>{t}</Fragment> : t.startsWith('**') ? <b key={i}>{t.slice(2, -2)}</b> : <em key={i}>{t.slice(1, -1)}</em>
  ))}</p>
}

function Room({ s, chat, message, onConnect }: { s: State; chat: Chat; message: string; onConnect: () => void }) {
  const [text, setText] = useState('')
  const [options, setOptions] = useState(false)
  const [editing, setEditing] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const [mic, setMic] = useState(false) // dictation is going on
  const box = useRef<HTMLTextAreaElement>(null)
  const path = 'chats/' + chat.id
  const reply = s.replies.find((r) => r.chat === chat.id)
  const online = s.conn.status === 'online' && s.conn.caps.text
  const said = chat.messages.filter((m) => !m.picture)
  const last = said.at(-1)
  const group = chat.members.length > 1
  const mine = (x: { app?: string; owner?: string }) => x.app === 'chat' && x.owner === chat.id
  const pics = stacks(s.images.filter(mine), s.jobs.filter(mine))
  const person = (id: string) => s.characters.find((c) => c.id === id)
  const nameOf = (id: string) => (id ? person(id)?.name || chat.names[id] || 'Unnamed' : (s.prefs.personas.find((p) => p.id === chat.persona) ?? s.prefs.me).name || 'You')
  const { list, follow, down, onScroll } = useFollow([chat.messages, reply?.text, reply?.who, s.jobs, s.images])
  useFound(message, true, follow)

  useEffect(() => { if (open && !s.images.some((i) => i.id === open)) setOpen(null) }, [s.images, open])

  // New replies wait here to be read aloud, one after the other.
  const [queue, setQueue] = useState<string[]>([])
  const version = (m: Message) => `${m.id} ${m.texts.length}`
  const known = useRef(new Set(chat.messages.map(version)))
  useEffect(() => {
    const fresh = chat.messages.filter((m) => !known.current.has(version(m)))
    fresh.forEach((m) => known.current.add(version(m)))
    const read = fresh.filter((m) => m.who && !m.picture && m.texts[m.at]).map((m) => m.id)
    if (read.length && readsReplies.get() && canSpeak(s)) setQueue((q) => [...q, ...read])
  }, [chat.messages])
  const next = queue.find((id) => chat.messages.some((m) => m.id === id))
  const wasRead = (id: string, stopped: boolean) => { if (id === next) setQueue((q) => (stopped ? [] : q.filter((x) => x !== id))) }

  const send = () => {
    if (!text.trim() || mic || reply || !online) return
    follow.current = true
    attempt(async () => { await post(path + '/say', { text }); setText((now) => unsent(now, text)) })
  }
  const speak = (who: string) => { follow.current = true; attempt(() => post(path + '/speak', { who })) }
  const change = (m: Message, body: object) => attempt(async () => { await post(path + '/message', { message: m.id, ...body }); setEditing('') })

  const remove = (m: Message, what: string) => attempt(() => toTrash(path + '/message', { message: m.id, delete: true }, `${what} is in the trash`))

  const waiting = reply && waitsForPicture(s) ? 'Waiting for the current picture…' : 'Thinking…'
  return (
    <main className="room">
      <header>
        <span className="faces">{chat.members.slice(0, 4).map((m) => <Face key={m} s={s} c={person(m)} name={chat.names[m]} />)}</span>
        <h2>{chat.title}</h2><span className="grow" />
        <a className="button quiet" href={`/api/${path}/export`} download title="The whole chat as a Markdown file">Download chat</a>
        <button className="quiet" onClick={() => setOptions(true)}>Chat settings</button>
      </header>
      <div className="messages" ref={list} role="log" aria-label="Messages" tabIndex={0} onScroll={onScroll}>
        <Notes s={s} onConnect={onConnect} pictures={false} />
        {chat.scenario && <p className="scene hint">{chat.scenario}</p>}
        {!chat.messages.length && <p className="scene hint">Write the first message.</p>}
        {chat.messages.map((m) => {
          if (m.picture) return <Drawn key={m.id} s={s} m={m} pics={pics} onOpen={setOpen} onLoad={down} onRemove={() => remove(m, 'The picture')} />
          const again = reply?.message === m.id
          const shown = again ? reply!.text : m.texts[m.at] ?? ''
          const name = nameOf(m.who)
          return (
            <article key={m.id} id={'m-' + m.id} className={m.who ? '' : 'mine'} aria-label={name}>
              <Face s={s} c={person(m.who)} name={name} />
              <div className="says">
                <b>{name}</b>
                {editing === m.id ? <Edit text={shown} onCancel={() => setEditing('')} onSave={(t) => change(m, { text: t })} /> : shown ? <Text text={shown} /> : <p className="hint">{waiting}</p>}
                {!again && !!m.lore?.length && <small className="used">Lore used: {m.lore.join(', ')}</small>}
                {editing !== m.id && !again && <div className="acts">
                  {!reply && <>
                  <Versions m={m} onPick={(at) => change(m, { at })} />
                  {m === last && m.who && <button className="quiet small" disabled={!online} onClick={() => { follow.current = true; change(m, { rewrite: true }) }}>Regenerate</button>}
                  <button className="quiet small" onClick={() => setEditing(m.id)}>Edit</button>
                  <Branch chat={chat} m={m} app="roleplay" />
                  <button className="quiet small" onClick={() => remove(m, 'The message')}>Delete</button>
                  </>}
                  {m.who && shown && <Aloud key={m.at + shown} s={s} chat={chat.id} m={m} auto={m.id === next} onDone={(stopped) => wasRead(m.id, stopped)} />}
                </div>}
              </div>
            </article>
          )
        })}
        {reply && !reply.message && (
          <article aria-label={nameOf(reply.who)} aria-busy="true">
            <Face s={s} c={person(reply.who)} name={nameOf(reply.who)} />
            <div className="says"><b>{nameOf(reply.who)}</b>{reply.text ? <Text text={reply.text} /> : <p className="hint">{waiting}</p>}</div>
          </article>
        )}
      </div>
      <footer>
        {!reply && (group || (last && !last.who)) && (
          <div className="row wrap">
            <span className="hint">{group ? 'Who speaks next?' : 'No answer yet.'}</span>
            {chat.members.map((m) => <button key={m} className="small" disabled={!online || !person(m)} onClick={() => speak(m)}>{group ? nameOf(m) : `Let ${nameOf(m)} answer`}</button>)}
          </div>
        )}
        <div className="row">
          <textarea ref={box} aria-label="Your message" rows={2} value={text} autoFocus placeholder={`Write to ${chat.title}`} onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send() } }} />
          <Mic s={s} onBusy={setMic} onText={(t) => { setText((x) => joined(x, t)); box.current?.focus() }} />
          <div className="send">
            {reply ? <button onClick={() => attempt(() => post(path + '/stop'))}><i className="spin" />Stop</button>
              : <button className="primary" disabled={!online || mic || !text.trim()} onClick={send}>Send</button>}
            <button disabled={!online || !s.conn.caps.image || !said.length} title={s.conn.caps.image ? 'Puts a picture of this moment into the chat' : 'Needs an image model in koboldcpp'} onClick={() => { follow.current = true; attempt(() => post(path + '/draw')) }}>Draw this scene</button>
          </div>
        </div>
      </footer>
      {options && <Options s={s} chat={chat} onClose={() => setOptions(false)} />}
      {open && <Viewer s={s} all={pics} shown={pics} id={open} onOpen={setOpen} />}
    </main>
  )
}

function Options({ s, chat, onClose }: { s: State; chat: Chat; onClose: () => void }) {
  const [v, setV] = useState({ title: chat.title, scenario: chat.scenario, takeTurns: chat.takeTurns, style: chat.style, members: chat.members, persona: chat.persona ?? '', length: chat.length ?? '', mood: chat.mood ?? '', note: chat.note ?? '' })
  const [memory, setMemory] = useState<string | null>(null) // as edited here
  const [voice, setVoice] = useState(usualVoice.get())
  const [aloud, setAloud] = useState(!!readsReplies.get())
  const speaker = s.prefs.services.find((x) => x.id === s.conn.speaker?.service)
  useAutosave(v, (x) => post(`chats/${chat.id}/change`, x.members.length ? x : { ...x, members: undefined }))
  const group = v.members.length > 1
  return (
    <Dialog title="Chat settings" onClose={onClose} side>
      <div className="settings">
        <label className="field"><span>Title</span><input value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} /></label>
        <label className="field"><span>Situation</span><textarea rows={3} value={v.scenario} onChange={(e) => setV({ ...v, scenario: e.target.value })} placeholder="Where you are, and what is going on" /></label>
        <Persona s={s} value={v.persona} onChange={(persona) => setV({ ...v, persona })} />
        <label className="field"><span>How to go on</span><textarea rows={2} value={v.note} onChange={(e) => setV({ ...v, note: e.target.value })} placeholder="Slowly. Someone is listening at the door." />
          <small>A quiet hint for every reply, until you change it. It does not appear in the chat.</small></label>
        <Choice label="Length of replies" value={v.length} options={[['short', 'Short'], ['', 'Normal'], ['long', 'Long']]} onChange={(length) => setV({ ...v, length })} />
        <Choice label="Mood" value={v.mood} options={[['calm', 'Calm'], ['', 'Normal'], ['creative', 'Creative']]} onChange={(mood) => setV({ ...v, mood })}
          help="Calm keeps to what is likely. Creative surprises more, and makes more mistakes. Some models ignore it." />
        <details><summary>Who is here ({v.members.length})</summary><Members s={s} ids={v.members} onChange={(members) => setV({ ...v, members })} />{!v.members.length && <small>Somebody has to stay.</small>}</details>
        {group && <div className="field">
          <label className="switch"><input type="checkbox" checked={v.takeTurns} onChange={(e) => setV({ ...v, takeTurns: e.target.checked })} />Take turns</label>
          <small>Everyone answers each of your messages once. Otherwise you choose who speaks.</small>
        </div>}
        <div className="field">
          <label htmlFor="scene-style">Art style of pictures</label>
          <input id="scene-style" value={v.style} onChange={(e) => setV({ ...v, style: e.target.value })} placeholder="Same as the portrait" />
          <Chips options={styles} value={v.style} onPick={(style) => setV({ ...v, style })} />
        </div>
        <div className="field">
          <label className="switch"><input type="checkbox" checked={aloud} disabled={!canSpeak(s) && !aloud} onChange={(e) => { setAloud(e.target.checked); readsReplies.set(e.target.checked ? 'yes' : '') }} />Read replies aloud</label>
          <small>New replies are read as soon as they are written, in every roleplay.{speaker && !speaker.freeSpeech && ` ${chargesFor(speaker, 'reply that is read')}.`}</small>
        </div>
        <Voice s={s} label="Voice for reading aloud" usual="The usual voice" help="Each character gets a voice that suits them. This one is used if none can be found." value={voice} onChange={(v) => { setVoice(v); usualVoice.set(v) }} />
        <div className="field">
          <label htmlFor="memory">What they remember</label>
          <textarea id="memory" rows={7} value={memory ?? chat.memory} onChange={(e) => setMemory(e.target.value)} placeholder="Nothing yet" />
          <small>Once a chat gets long, older messages are summarised here, so that they are not forgotten. You can correct it or add to it.</small>
          {memory !== null && memory !== chat.memory && <button onClick={() => attempt(async () => { await post(`chats/${chat.id}/change`, { memory }); setMemory(null) })}>Save memory</button>}
        </div>
        <ChatLore s={s} chat={chat} />
        <button onClick={() => confirm('Delete this chat and its pictures? It goes to the trash.') && attempt(async () => { await toTrash(`chats/${chat.id}/delete`, {}, 'The chat is in the trash'); onClose(); go('roleplay') })}>Delete chat</button>
      </div>
    </Dialog>
  )
}

/** What a chat has established, written by the person or by Genwell. */
function ChatLore({ s, chat }: { s: State; chat: Chat }) {
  // What is typed here stays until this closes. was tells Genwell what the person saw when they began.
  const [draft, setDraft] = useState<{ book: Book; was: Book | null } | null>(null)
  const [looking, setLooking] = useState(false)
  const [auto, setAuto] = useState(!!chat.autoLore)
  const flush = useAutosave(draft, async (d) => { if (d) await post(`chats/${chat.id}/change`, { lore: { book: tidy(d.book), was: d.was } }) })
  const payer = payee(s, s.conn.thinker?.service ?? s.conn.service)
  const look = async () => {
    setLooking(true)
    await attempt(async () => {
      await flush()
      const { changed } = await post<{ changed: number }>(`chats/${chat.id}/lore`)
      setDraft(null)
      say(changed ? `${changed} ${changed === 1 ? 'entry' : 'entries'} added or changed` : 'Nothing new worth keeping')
    })
    setLooking(false)
  }
  return (
    <Lorebook title="Lorebook of this chat" help="Places, people and promises that matter later. Each is brought back when its keywords come up, however long ago it was."
      book={draft ? draft.book : chat.book ?? null} onChange={(book) => book && setDraft({ book, was: draft ? draft.was : chat.book ?? null })}>
      <label className="switch"><input type="checkbox" checked={auto} onChange={async (e) => {
        const on = e.target.checked
        setAuto(on)
        if (!await attempt(async () => { await post(`chats/${chat.id}/change`, { autoLore: on }); return true })) setAuto(!on)
      }} />Write it automatically</label>
      <small className="indent">One more request to the text model about every 10 messages.{payer && !payer.onlyFree && ` ${chargesFor(payer, 'request')}.`} What you edit or remove stays that way.</small>
      <div className="row"><button disabled={looking || s.conn.status !== 'online' || !s.conn.caps.text} onClick={look}>{looking ? <><i className="spin" />Looking through the chat…</> : 'Update from the chat'}</button></div>
    </Lorebook>
  )
}

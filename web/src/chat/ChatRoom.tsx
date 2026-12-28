import { Fragment, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { attempt, openChat, post, useChat } from '../api'
import { Dialog } from '../Connect'
import { Failed, Progress, stacks } from '../Gallery'
import { go } from '../nav'
import { Chips, Empty, Face, Notes, useAutosave } from '../Shared'
import { styles } from '../characters/Characters'
import { Viewer } from '../Viewer'
import type { Chat, Message, State } from '../types'

type Props = { s: State; id: string; onConnect: () => void }

export function ChatRoom({ s, id, onConnect }: Props) {
  const chat = useChat()
  const [picking, setPicking] = useState(false)
  const [me, setMe] = useState(false)
  const known = s.chats.some((c) => c.id === id)
  useEffect(() => { attempt(() => openChat(known ? id : '')) }, [id, known])
  useEffect(() => () => { openChat('') }, [])

  return (
    <div className="split chatting">
      <aside className="composer">
        <button className="primary wide" onClick={() => setPicking(true)}>New chat</button>
        <nav className="chats" aria-label="Chats">
          {s.chats.map((c) => (
            <a key={c.id} href={'#chat/' + c.id} aria-current={c.id === id ? 'page' : undefined}>
              <span className="faces">{c.members.slice(0, 3).map((m) => <Face key={m} s={s} c={s.characters.find((x) => x.id === m)} name={c.names[m]} />)}</span>
              <span><b>{c.title}</b><small>{s.replies.some((r) => r.chat === c.id) ? 'Writing…' : new Date(c.updated).toLocaleDateString([], { day: 'numeric', month: 'short' })}</small></span>
            </a>
          ))}
        </nav>
        <div className="actions"><button className="wide" onClick={() => setMe(true)}>About you{s.prefs.me.name && `: ${s.prefs.me.name}`}</button></div>
      </aside>
      {chat && chat.id === id ? <Room key={id} s={s} chat={chat} onConnect={onConnect} /> : (
        <main className="stage">
          <Notes s={s} onConnect={onConnect} pictures={false} />
          {!known && <Empty title={s.chats.length ? 'Choose a chat' : 'Who would you like to talk to?'}>
            <p>{s.characters.length ? 'Start a new chat with one character, or with several at once.' : 'Build a character first, or import a card. Then you can chat with them here.'}</p>
            <button className="primary" onClick={() => (s.characters.length ? setPicking(true) : go('characters'))}>{s.characters.length ? 'New chat' : 'Go to Characters'}</button>
          </Empty>}
        </main>
      )}
      {picking && <Picker s={s} onClose={() => setPicking(false)} onPick={(members) => attempt(async () => { go('chat', (await post<{ id: string }>('chats/new', { members })).id); setPicking(false) })} />}
      {me && <Me s={s} onClose={() => setMe(false)} />}
    </div>
  )
}

function Picker({ s, onClose, onPick }: { s: State; onClose: () => void; onPick: (ids: string[]) => void }) {
  const [ids, setIds] = useState<string[]>([])
  return (
    <Dialog title="New chat" onClose={onClose}>
      {s.characters.length ? <p className="hint">Choose one character, or several for a group.</p> : <p>There are no characters yet. <a href="#characters">Build one</a> first.</p>}
      <Members s={s} ids={ids} onChange={setIds} />
      <button className="primary wide" disabled={!ids.length} onClick={() => onPick(ids)}>Start{ids.length > 1 ? ` with ${ids.length} characters` : ''}</button>
    </Dialog>
  )
}

function Members({ s, ids, onChange }: { s: State; ids: string[]; onChange: (ids: string[]) => void }) {
  return (
    <div className="members">
      {s.characters.map((c) => (
        <label key={c.id} className="switch">
          <input type="checkbox" checked={ids.includes(c.id)} disabled={!ids.includes(c.id) && ids.length >= 8} onChange={(e) => onChange(e.target.checked ? [...ids, c.id] : ids.filter((x) => x !== c.id))} />
          <Face s={s} c={c} /><span>{c.name || 'Unnamed'}</span>
        </label>
      ))}
    </div>
  )
}

function Me({ s, onClose }: { s: State; onClose: () => void }) {
  const [me, setMe] = useState(s.prefs.me)
  return (
    <Dialog title="About you" onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); attempt(async () => { await post('options', { me }); onClose() }) }}>
        <p className="hint">Characters know this about you in every chat. It can be made up.</p>
        <label className="field"><span>Your name</span><input value={me.name} onChange={(e) => setMe({ ...me, name: e.target.value })} placeholder="You" /></label>
        <label className="field"><span>Who you are</span><textarea rows={4} value={me.about} onChange={(e) => setMe({ ...me, about: e.target.value })} placeholder="A ship's doctor, tall, with a grey coat and a bad leg" /></label>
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

function Room({ s, chat, onConnect }: { s: State; chat: Chat; onConnect: () => void }) {
  const [text, setText] = useState('')
  const [options, setOptions] = useState(false)
  const [editing, setEditing] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const list = useRef<HTMLDivElement>(null)
  const follow = useRef(true) // stay at the end while text arrives
  const path = 'chats/' + chat.id
  const reply = s.replies.find((r) => r.chat === chat.id)
  const online = s.conn.status === 'online' && s.conn.caps.text
  const said = chat.messages.filter((m) => !m.picture)
  const last = said.at(-1)
  const group = chat.members.length > 1
  const mine = (x: { app?: string; owner?: string }) => x.app === 'chat' && x.owner === chat.id
  const pics = stacks(s.images.filter(mine), s.jobs.filter(mine))
  const person = (id: string) => s.characters.find((c) => c.id === id)
  const nameOf = (id: string) => (id ? person(id)?.name || chat.names[id] || 'Unnamed' : s.prefs.me.name || 'You')
  const down = () => { if (follow.current && list.current) list.current.scrollTop = list.current.scrollHeight }

  useLayoutEffect(down, [chat.messages, reply?.text, reply?.who, s.jobs, s.images])
  useEffect(() => { if (open && !s.images.some((i) => i.id === open)) setOpen(null) }, [s.images, open])

  const send = () => {
    if (!text.trim() || reply || !online) return
    follow.current = true
    attempt(async () => { await post(path + '/say', { text }); setText('') })
  }
  const speak = (who: string) => { follow.current = true; attempt(() => post(path + '/speak', { who })) }
  const change = (m: Message, body: object) => attempt(async () => { await post(path + '/message', { message: m.id, ...body }); setEditing('') })

  const waiting = reply && s.jobs.some((j) => j.status === 'running') ? 'Waiting for the current picture…' : 'Thinking…'
  return (
    <main className="room">
      <header>
        <span className="faces">{chat.members.slice(0, 4).map((m) => <Face key={m} s={s} c={person(m)} name={chat.names[m]} />)}</span>
        <h2>{chat.title}</h2><span className="grow" />
        <button className="quiet" onClick={() => setOptions(true)}>Chat settings</button>
      </header>
      <div className="messages" ref={list} role="log" aria-label="Messages" tabIndex={0} onScroll={(e) => { const d = e.currentTarget; follow.current = d.scrollHeight - d.scrollTop - d.clientHeight < 60 }}>
        <Notes s={s} onConnect={onConnect} pictures={false} />
        {chat.scenario && <p className="scene hint">{chat.scenario}</p>}
        {!chat.messages.length && <p className="scene hint">Write the first message.</p>}
        {chat.messages.map((m) => {
          if (m.picture) {
            const st = pics.find((x) => x.batch === m.id)
            const pic = st?.versions.at(-1)
            const job = st?.making ?? st?.fixing
            return (
              <figure key={m.id} className="drawn">
                {pic && <button className="open" aria-label="Open the picture" onClick={() => setOpen(pic.id)}><img src={`/api/images/${pic.id}/file`} alt="The scene" onLoad={down} style={{ aspectRatio: `${pic.settings.width} / ${pic.settings.height}` }} /></button>}
                {job && (job.status === 'failed' ? <Failed job={job} /> : <Progress job={job} />)}
                {!st && <p className="hint">This picture was not drawn.</p>}
                <button className="quiet small" onClick={() => change(m, { delete: true })}>Remove picture</button>
              </figure>
            )
          }
          const again = reply?.message === m.id
          const shown = again ? reply!.text : m.texts[m.at] ?? ''
          const name = nameOf(m.who)
          return (
            <article key={m.id} className={m.who ? '' : 'mine'} aria-label={name}>
              <Face s={s} c={person(m.who)} name={name} />
              <div className="says">
                <b>{name}</b>
                {editing === m.id ? <Edit text={shown} onCancel={() => setEditing('')} onSave={(t) => change(m, { text: t })} /> : shown ? <Text text={shown} /> : <p className="hint">{waiting}</p>}
                {editing !== m.id && !reply && <div className="acts">
                  {m.texts.length > 1 && <span className="row">
                    <button className="quiet small" aria-label="Previous version" disabled={m.at === 0} onClick={() => change(m, { at: m.at - 1 })}>‹</button>
                    <small>{m.at + 1} of {m.texts.length}</small>
                    <button className="quiet small" aria-label="Next version" disabled={m.at === m.texts.length - 1} onClick={() => change(m, { at: m.at + 1 })}>›</button>
                  </span>}
                  {m === last && m.who && <button className="quiet small" disabled={!online} onClick={() => { follow.current = true; change(m, { rewrite: true }) }}>Regenerate</button>}
                  <button className="quiet small" onClick={() => setEditing(m.id)}>Edit</button>
                  <button className="quiet small" onClick={() => confirm('Delete this message?') && change(m, { delete: true })}>Delete</button>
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
          <textarea aria-label="Your message" rows={2} value={text} autoFocus placeholder={`Write to ${chat.title}`} onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send() } }} />
          <div className="send">
            {reply ? <button onClick={() => attempt(() => post(path + '/stop'))}><i className="spin" />Stop</button>
              : <button className="primary" disabled={!online || !text.trim()} onClick={send}>Send</button>}
            <button disabled={!online || !s.conn.caps.image || !said.length} title={s.conn.caps.image ? 'Puts a picture of this moment into the chat' : 'Needs an image model in koboldcpp'} onClick={() => { follow.current = true; attempt(() => post(path + '/draw')) }}>Draw this scene</button>
          </div>
        </div>
      </footer>
      {options && <Options s={s} chat={chat} onClose={() => setOptions(false)} />}
      {open && <Viewer s={s} all={pics} shown={pics} id={open} onOpen={setOpen} />}
    </main>
  )
}

function Edit({ text, onSave, onCancel }: { text: string; onSave: (t: string) => void; onCancel: () => void }) {
  const [t, setT] = useState(text)
  return (
    <div className="field">
      <textarea aria-label="Edit message" rows={5} value={t} autoFocus onChange={(e) => setT(e.target.value)} />
      <div className="row"><button className="primary" disabled={!t.trim()} onClick={() => onSave(t)}>Save</button><button onClick={onCancel}>Cancel</button></div>
    </div>
  )
}

function Options({ s, chat, onClose }: { s: State; chat: Chat; onClose: () => void }) {
  const [v, setV] = useState({ title: chat.title, scenario: chat.scenario, takeTurns: chat.takeTurns, style: chat.style, members: chat.members })
  const [memory, setMemory] = useState<string | null>(null) // as edited here
  useAutosave(v, (x) => post(`chats/${chat.id}/change`, x.members.length ? x : { ...x, members: undefined }))
  const group = v.members.length > 1
  return (
    <Dialog title="Chat settings" onClose={onClose} side>
      <div className="settings">
        <label className="field"><span>Title</span><input value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} /></label>
        <label className="field"><span>Situation</span><textarea rows={3} value={v.scenario} onChange={(e) => setV({ ...v, scenario: e.target.value })} placeholder="Where you are, and what is going on" /></label>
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
          <label htmlFor="memory">What they remember</label>
          <textarea id="memory" rows={7} value={memory ?? chat.memory} onChange={(e) => setMemory(e.target.value)} placeholder="Nothing yet" />
          <small>Once a chat gets long, older messages are summarised here, so that they are not forgotten. You can correct it or add to it.</small>
          {memory !== null && memory !== chat.memory && <button onClick={() => attempt(async () => { await post(`chats/${chat.id}/change`, { memory }); setMemory(null) })}>Save memory</button>}
        </div>
        <button onClick={() => confirm('Delete this chat and its pictures? This cannot be undone.') && attempt(async () => { await post(`chats/${chat.id}/delete`); onClose(); go('chat') })}>Delete chat</button>
      </div>
    </Dialog>
  )
}

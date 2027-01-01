import { useLayoutEffect, useRef, useState, type UIEvent } from 'react'
import { Failed, Progress, type Stack } from '../Gallery'
import { fileName } from '../Viewer'
import { attempt, post, say } from '../api'
import { go } from '../nav'
import type { Chat, Message, State } from '../types'

// What Chat and Roleplay have in common.

/** Stays at the end of the messages while text arrives, unless the person scrolled up. */
export function useFollow(changes: unknown[]) {
  const list = useRef<HTMLDivElement>(null)
  const follow = useRef(true)
  const down = () => { if (follow.current && list.current) list.current.scrollTop = list.current.scrollHeight }
  useLayoutEffect(down, changes)
  const onScroll = (e: UIEvent<HTMLDivElement>) => { const d = e.currentTarget; follow.current = d.scrollHeight - d.scrollTop - d.clientHeight < 60 }
  return { list, follow, down, onScroll }
}

export function Edit({ text, onSave, onCancel, label = 'Save', empty }: { text: string; onSave: (t: string) => void; onCancel: () => void; label?: string; empty?: boolean }) {
  const [t, setT] = useState(text)
  return (
    <div className="field">
      <textarea aria-label="Edit message" rows={5} value={t} autoFocus onChange={(e) => setT(e.target.value)} />
      <div className="row"><button className="primary" disabled={!t.trim() && !empty} onClick={() => onSave(t)}>{label}</button><button onClick={onCancel}>Cancel</button></div>
    </div>
  )
}

/** Goes on from a message in a copy of the chat. */
export function Branch({ chat, m, app }: { chat: Chat; m: Message; app: 'chat' | 'roleplay' }) {
  return <button className="quiet small" title="Copies the chat up to here, so that it can go on in another way" onClick={() => attempt(async () => {
    go(app, (await post<{ id: string }>(`chats/${chat.id}/branch`, { message: m.id })).id)
    say('This is a copy. The other chat is as it was')
  })}>Branch</button>
}

export function Versions({ m, onPick }: { m: Message; onPick: (at: number) => void }) {
  return m.texts.length > 1 && <span className="row">
    <button className="quiet small" aria-label="Previous version" disabled={m.at === 0} onClick={() => onPick(m.at - 1)}>‹</button>
    <small>{m.at + 1} of {m.texts.length}</small>
    <button className="quiet small" aria-label="Next version" disabled={m.at === m.texts.length - 1} onClick={() => onPick(m.at + 1)}>›</button>
  </span>
}

/** A picture that was drawn into a chat. */
export function Drawn({ s, m, pics, alt = 'The scene', onOpen, onLoad, onRemove }: { s: State; m: Message; pics: Stack[]; alt?: string; onOpen: (id: string) => void; onLoad: () => void; onRemove: () => void }) {
  const pic = pics.find((x) => x.batch === m.id)?.versions.at(-1)
  const job = s.jobs.find((j) => j.batch === m.id && j.kind !== 'check')
  return (
    <figure className="drawn">
      {pic && <button className="open" aria-label="Open the picture" onClick={() => onOpen(pic.id)}><img src={`/api/images/${pic.id}/file`} alt={alt} onLoad={onLoad} style={{ aspectRatio: `${pic.settings.width} / ${pic.settings.height}` }} /></button>}
      {job && (job.status === 'failed' ? <Failed job={job} /> : <Progress job={job} />)}
      {!pic && !job && <p className="hint">This picture was not drawn.</p>}
      <div className="row">
        {pic && <a className="button quiet small" href={`/api/images/${pic.id}/file`} download={fileName(pic)}>Download picture</a>}
        <button className="quiet small" onClick={onRemove}>Remove picture</button>
      </div>
    </figure>
  )
}

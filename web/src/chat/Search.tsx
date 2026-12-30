import { useEffect, useState, type ReactNode } from 'react'
import { get } from '../api'
import { go } from '../nav'

type Hit = { chat: string; kind?: string; title: string; message?: string; who?: string; text?: string }

/** A field that looks through all chats. The list of chats, as children, makes way for what it finds. */
export function Search({ kind, children }: { kind: 'assistant' | ''; children: ReactNode }) {
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<Hit[] | null>(null)
  useEffect(() => {
    if (!q.trim()) return setHits(null)
    let late = false
    const timer = setTimeout(async () => {
      const r = await get<{ hits: Hit[] }>('search?q=' + encodeURIComponent(q)).catch(() => ({ hits: [] }))
      if (!late) setHits(r.hits)
    }, 200)
    return () => { late = true; clearTimeout(timer) }
  }, [q])
  // Those of this app first. The others are found too, because who remembers where it was.
  const sorted = hits && [...hits].sort((a, b) => Number((a.kind ?? '') !== kind) - Number((b.kind ?? '') !== kind))
  const app = (h: Hit) => (h.kind === 'assistant' ? 'chat' : 'roleplay')
  return <>
    <input type="search" aria-label="Search in chats" placeholder="Search in chats" value={q} onChange={(e) => setQ(e.target.value)} />
    {sorted ? (
      <nav className="chats found" aria-label="Found">
        {!sorted.length && <p className="hint">No chat has all of these words.</p>}
        {sorted.map((h) => (
          <a key={h.chat + h.message} href={`#${app(h)}/${h.chat}${h.message ? '/' + h.message : ''}`} onClick={(e) => { e.preventDefault(); go(app(h), h.chat + (h.message ? '/' + h.message : '')) }}>
            <span><b>{h.title}</b>{h.text && <small>{h.who && h.who + ': '}<Marked text={h.text} words={q.toLowerCase().split(/\s+/).filter(Boolean)} /></small>}{(h.kind ?? '') !== kind && <small>In {h.kind ? 'Chat' : 'Roleplay'}</small>}</span>
          </a>
        ))}
      </nav>
    ) : children}
  </>
}

function Marked({ text, words }: { text: string; words: string[] }) {
  const re = new RegExp(`(${words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi')
  return <>{text.split(re).map((t, i) => (i % 2 ? <mark key={i}>{t}</mark> : t))}</>
}

/** Shows the message a search led to. */
export function useFound(message: string, ready: boolean, follow: { current: boolean }) {
  useEffect(() => {
    if (!message || !ready) return
    const e = document.getElementById('m-' + message)
    if (!e) return
    follow.current = false // it is not the latest one that should be seen
    e.scrollIntoView({ block: 'center' })
    e.classList.add('foundhere')
    const timer = setTimeout(() => e.classList.remove('foundhere'), 2500)
    return () => { clearTimeout(timer); e.classList.remove('foundhere') }
  }, [message, ready])
}

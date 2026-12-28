import type { ReactNode } from 'react'
import { apps, type AppID } from './nav'
import { avatarOf, Notes } from './Shared'
import type { State } from './types'

const glyphs: Record<AppID, ReactNode> = {
  images: <><rect x="3" y="5" width="26" height="22" rx="3" /><circle cx="11" cy="12.5" r="2.5" /><path d="M4 24l8-7 5 4 5-6 6 6" /></>,
  characters: <><circle cx="16" cy="11" r="6" /><path d="M5 28c1-7 5-9 11-9s10 2 11 9" /></>,
  chat: <><path d="M4 6h24v17H15l-6 5v-5H4z" /><path d="M10 12h12M10 17h8" /></>,
  roleplay: <><path d="M4 6h17v12H11l-5 4v-4H4z" /><path d="M25 12h3v11h-2v4l-5-4h-7" /></>,
  comics: <><rect x="4" y="4" width="24" height="10" /><rect x="4" y="18" width="10" height="10" /><rect x="18" y="18" width="10" height="10" /></>,
}

export function Home({ s, onConnect }: { s: State; onConnect: () => void }) {
  const own = s.images.filter((i) => !i.app)
  const covers = s.comics.map((c) => s.images.find((i) => i.batch === c.cover)).filter((x) => x !== undefined)
  const faces = s.characters.map((c) => avatarOf(s, c)).filter((x) => x !== undefined)
  const count = (n: number, one: string) => (n ? `${n} ${one}${n === 1 ? '' : 's'}` : '')
  const more = {
    images: { pics: own, text: count(own.length, 'picture') },
    characters: { pics: faces, text: count(s.characters.length, 'character') },
    chat: { pics: [], text: count(s.chats.filter((c) => c.kind === 'assistant').length, 'chat') },
    roleplay: { pics: [], text: count(s.chats.filter((c) => !c.kind).length, 'chat') },
    comics: { pics: covers, text: count(s.comics.length, 'comic') },
  }
  return (
    <main className="stage welcome">
      <Notes s={s} onConnect={onConnect} />
      <h1>What would you like to make?</h1>
      <div className="apps">
        {apps.map((a) => (
          <a key={a.id} href={'#' + a.id}>
            <svg viewBox="0 0 32 32" width="40" height="40" aria-hidden="true">{glyphs[a.id]}</svg>
            <span><h2>{a.name}</h2><p>{a.about}</p></span>
            {more[a.id].text && (
              <span className="recent">
                {more[a.id].pics.slice(0, 5).map((p) => <img key={p.id} src={`/api/images/${p.id}/thumb`} alt="" />)}
                <small>{more[a.id].text}</small>
              </span>
            )}
          </a>
        ))}
      </div>
    </main>
  )
}

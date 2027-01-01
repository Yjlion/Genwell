import { useEffect, useMemo, useRef, useState } from 'react'
import { attempt, post, say } from '../api'
import { speechModel, Voice } from '../chat/Sound'
import { chargedBy } from '../costs'
import { Failed, Progress, stacks } from '../Gallery'
import { toPNG } from '../Import'
import { LoreList } from '../Lore'
import { go } from '../nav'
import { avatarOf, Chips, Empty, Face, Notes, useAutosave } from '../Shared'
import { Viewer } from '../Viewer'
import type { Character, Lore, State } from '../types'

type Props = { s: State; id: string; onConnect: () => void }

export function Characters({ s, id, onConnect }: Props) {
  const c = s.characters.find((x) => x.id === id)
  if (c) return <Editor key={id} s={s} start={c} onConnect={onConnect} />
  return <Shelf s={s} onConnect={onConnect} />
}

const blank = { name: '', about: '', personality: '', scenario: '', greeting: '', examples: '', look: '' }

const base64 = (f: File) => new Promise<string>((ok, no) => {
  const r = new FileReader()
  r.onload = () => ok(String(r.result).split(',')[1] ?? '')
  r.onerror = () => no(new Error(`${f.name} could not be read`))
  r.readAsDataURL(f)
})

function Shelf({ s, onConnect }: Omit<Props, 'id'>) {
  const input = useRef<HTMLInputElement>(null)
  const create = () => attempt(async () => go('characters', (await post<{ id: string }>('characters/save', blank)).id))
  async function bring(files: File[]) {
    const ids: string[] = []
    for (const f of files) {
      const r = await attempt(async () => {
        if (f.size > 30 << 20) throw new Error(`${f.name} is too large for a character card`)
        return post<{ id: string; note: string }>('characters/import', { file: await base64(f) })
      })
      if (r) { ids.push(r.id); if (r.note) say(r.note) }
    }
    if (ids.length === 1 && files.length === 1) go('characters', ids[0])
  }
  return (
    <main className="stage">
      <Notes s={s} onConnect={onConnect} pictures={false} />
      <div className="toolbar">
        <h2>Characters</h2><span className="grow" />
        <button title="A character card from SillyTavern or a similar program (PNG or JSON)" onClick={() => input.current!.click()}>Import a card</button>
        <input ref={input} type="file" accept=".png,.json,image/png,application/json" multiple hidden aria-label="Character cards" onChange={(e) => { bring([...e.target.files!]); e.target.value = '' }} />
        <button className="primary" onClick={create}>New character</button>
      </div>
      {!s.characters.length && <Empty title="Nobody here yet"><p>Describe someone in a sentence, and Genwell helps with the rest: their story, their voice and their portrait. Then chat with them, or cast them in a comic.</p><button className="primary" onClick={create}>Build a character</button></Empty>}
      <div className="shelf">
        {s.characters.map((c) => {
          const pic = avatarOf(s, c)
          return (
            <a key={c.id} href={'#characters/' + c.id}>
              <span className="portrait">{pic ? <img src={`/api/images/${pic.id}/thumb`} alt="" loading="lazy" /> : <Face s={s} c={c} large />}</span>
              <b>{c.name || 'Unnamed'}</b><small>{c.about || c.idea || 'Not described yet'}</small>
            </a>
          )
        })}
      </div>
    </main>
  )
}

type Key = keyof typeof blank
const fields: [Key, string, string, number][] = [
  ['about', 'About', 'Who they are, what they want, and what they are afraid of.', 6],
  ['personality', 'Personality', 'How they behave and how they talk.', 3],
  ['look', 'Looks', 'Used for every picture of them: age, build, hair, face, clothes. Best in English.', 4],
  ['scenario', 'Situation', 'Where and why you meet them in a chat.', 2],
  ['greeting', 'First message', 'How they begin a chat. Put what they do between *asterisks*.', 5],
  ['examples', 'Example dialogue', 'Shows the text model how they talk. {{user}} stands for you, {{char}} for them.', 5],
]
const all: Key[] = ['name', ...fields.map((f) => f[0])]

export const styles = ['Photo', 'Anime', 'Comic book', 'Watercolour', 'Oil painting', '3D animation']

function Editor({ s, start, onConnect }: { s: State; start: Character; onConnect: () => void }) {
  const [c, setC] = useState(start)
  const [busy, setBusy] = useState('') // what is being written
  const [undo, setUndo] = useState<Partial<Record<Key, string>>>({})
  const [open, setOpen] = useState<string | null>(null)
  const abort = useRef<AbortController | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const gone = useRef(false)
  const flush = useAutosave(c, async (v) => { if (!gone.current) await post('characters/save', v) })
  const latest = useRef(c)
  latest.current = c
  const set = (change: Partial<Character>) => setC((x) => ({ ...x, ...change }))

  useEffect(() => () => {
    abort.current?.abort()
    const v = latest.current // opened and left untouched
    if (!gone.current && !v.idea && all.every((k) => !v[k].trim())) {
      setTimeout(() => { if (!location.hash.endsWith(v.id) && !pics.current.length) post('characters/' + v.id + '/delete').catch(() => {}) }, 300)
    }
  }, [])

  const mine = (x: { app?: string; owner?: string }) => x.app === 'characters' && x.owner === c.id
  const made = useMemo(() => stacks(s.images.filter(mine), s.jobs.filter(mine)), [s.images, s.jobs])
  const pics = useRef(made)
  pics.current = made
  const avatar = avatarOf(s, c)
  const matched = s.characters.find((x) => x.id === c.id)?.matched?.[speechModel(s)]
  const online = s.conn.status === 'online'
  const canThink = online && s.conn.caps.text
  const canDraw = online && s.conn.caps.image
  const paid = s.prefs.services.find((x) => x.id === s.conn.service)
  useEffect(() => { if (open && !s.images.some((i) => i.id === open)) setOpen(null) }, [s.images, open])

  async function write(what: string, f: (signal: AbortSignal) => Promise<Partial<Record<Key, string>>>) {
    abort.current = new AbortController()
    setBusy(what)
    const got = await attempt(() => f(abort.current!.signal))
    setBusy('')
    if (!got) return
    const old: typeof undo = {}
    for (const k of Object.keys(got) as Key[]) if (latest.current[k].trim()) old[k] = latest.current[k]
    setUndo((u) => ({ ...u, ...old }))
    set(got)
  }
  const fill = (what: string, want: Key[]) => write(what, async (signal) => {
    const now = latest.current
    const got = await post<Partial<Record<Key, string>>>('characters/fill', { idea: now.idea ?? '', have: Object.fromEntries(all.map((k) => [k, now[k]])), want }, signal)
    // Whatever was typed meanwhile wins, unless this very field was to be rewritten.
    if (what === 'everything') for (const k of Object.keys(got) as Key[]) if (latest.current[k].trim()) delete got[k]
    return got
  })
  const lore = c.lore ?? []
  async function writeLore() {
    abort.current = new AbortController()
    setBusy('lorebook')
    const now = latest.current
    const got = await attempt(() => post<{ entries: Lore[] }>('characters/lore', { idea: now.idea ?? '', have: Object.fromEntries(all.map((k) => [k, now[k]])), names: lore.map((e) => e.name) }, abort.current!.signal))
    setBusy('')
    if (got) set({ lore: [...(latest.current.lore ?? []), ...got.entries] })
  }
  const missing = all.filter((k) => !c[k].trim())
  const known = !!(c.idea ?? '').trim() || missing.length < all.length

  const draw = () => attempt(async () => {
    await flush()
    await post('draw', {
      app: 'characters', owner: c.id, batch: c.id, apart: true, count: 4, title: c.name || 'Avatar', shape: 'portrait',
      cast: [{ name: c.name || 'The character', look: c.look || c.about || c.idea }], style: c.style || 'Photo',
      shot: 'portrait, head and shoulders, looking at the viewer', scene: 'One person, against a simple background that suits them',
    })
  })
  const own = (f?: File) => f && attempt(async () => {
    const r = await post<{ id: string }>(`characters/${c.id}/portrait`, { picture: await toPNG(f) })
    set({ avatar: r.id })
  })
  const discard = (n: number, ids: string[]) => confirm(`Delete picture ${n} of ${c.name || 'this character'}${ids.length > 1 ? ', with all its versions' : ''}? This cannot be undone.`) && attempt(async () => {
    await post('delete', { ids })
    if (ids.includes(latest.current.avatar ?? '')) set({ avatar: '' }) // the newest of the others takes its place
  })
  const chat = () => attempt(async () => {
    await flush()
    go('roleplay', (await post<{ id: string }>('chats/new', { members: [c.id] })).id)
  })
  const remove = () => confirm(`Delete ${c.name || 'this character'} and all pictures of them? This cannot be undone.`) && attempt(async () => {
    gone.current = true
    await post(`characters/${c.id}/delete`)
    go('characters')
  })
  // The program must know the latest changes before it writes the card.
  const save = (kind: 'png' | 'json') => attempt(async () => {
    await flush()
    const res = await fetch(`/api/cards/${c.id}/${kind}`)
    if (!res.ok) throw new Error((await res.json()).error)
    const a = document.createElement('a')
    a.href = URL.createObjectURL(await res.blob())
    a.download = /filename="?([^";]+)/.exec(res.headers.get('Content-Disposition') ?? '')?.[1] ?? 'character.' + kind
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 10_000)
  })

  const writer = (k: Key, label: string) => (
    <span className="row">
      {undo[k] !== undefined && undo[k] !== c[k] && <button className="quiet small" onClick={() => { set({ [k]: undo[k] }); setUndo((u) => ({ ...u, [k]: undefined })) }}>Undo</button>}
      {busy === k ? <button className="quiet small" onClick={() => abort.current?.abort()}><i className="spin" />Cancel</button>
        : <button className="quiet small" aria-label={`${c[k].trim() ? 'Rewrite' : 'Write'} ${label}`} disabled={!canThink || !!busy || !known} onClick={() => fill(k, [k])}>{c[k].trim() ? 'Rewrite' : 'Write'}</button>}
    </span>
  )

  return (
    <div className="split">
      <aside className="composer">
        <a className="back" href="#characters">All characters</a>
        <div className="portrait big">
          {avatar ? <button className="open" onClick={() => setOpen(avatar.id)} aria-label="Open the avatar"><img src={`/api/images/${avatar.id}/file`} alt={c.name} /></button> : <p className="hint">Their portrait appears here. Fill in <b>Looks</b> first, then draw it.</p>}
        </div>
        {made.length > 0 && <div className="choices" role="group" aria-label="Avatars">
          {made.map((st) => {
            const pic = st.versions.at(-1)
            const job = st.making ?? st.fixing
            return (
              <div key={st.key}>
                {pic && <button aria-pressed={st.versions.some((v) => v.id === avatar?.id)} aria-label={`Use picture ${st.index + 1}`} onClick={() => set({ avatar: pic.id })}><img src={`/api/images/${pic.id}/thumb`} alt="" /></button>}
                {pic && !job && <button className="quiet small" aria-label={`Delete picture ${st.index + 1}`} onClick={() => discard(st.index + 1, st.versions.map((v) => v.id))}>Delete</button>}
                {job && (job.status === 'failed' ? <Failed job={job} /> : <Progress job={job} />)}
              </div>
            )
          })}
        </div>}
        <div className="field">
          <label htmlFor="style">Art style</label>
          <input id="style" value={c.style ?? ''} onChange={(e) => set({ style: e.target.value })} placeholder="Photo" />
          <Chips options={styles} value={c.style ?? ''} onPick={(style) => set({ style })} />
        </div>
        <button className="primary wide" disabled={!canDraw || !(c.look || c.about || c.idea)} onClick={draw}>Draw 4 portraits</button>
        {paid && canDraw && <small>4 pictures, {chargedBy(paid)}.</small>}
        <div className="row wrap">
          <button onClick={() => input.current!.click()}>Use my own picture</button>
          <input ref={input} type="file" accept="image/*" hidden aria-label="Portrait file" onChange={(e) => { own(e.target.files?.[0]); e.target.value = '' }} />
          {avatar && <button disabled={!!busy || !online || !s.conn.caps.vision} title={s.conn.caps.vision ? 'Fills in Looks from the portrait' : 'Needs a vision model in koboldcpp, or an online service'}
            onClick={() => write('look', (signal) => post<{ look: string }>('characters/look', { picture: avatar.id }, signal))}>Describe looks from it</button>}
        </div>
        <div className="actions">
          <button className="wide" disabled={!c.name.trim()} onClick={chat}>Chat with {c.name.trim() || 'them'}</button>
          <div className="row wrap">
            <button className="quiet small" disabled={!c.name.trim() || !avatar} title="A character card for SillyTavern and similar programs" onClick={() => save('png')}>Export card</button>
            <button className="quiet small" disabled={!c.name.trim()} onClick={() => save('json')}>Export as JSON</button>
            <span className="grow" />
            <button className="quiet small" onClick={remove}>Delete</button>
          </div>
        </div>
      </aside>

      <main className="stage sheet">
        <Notes s={s} onConnect={onConnect} pictures={false} />
        <section className="proposal">
          <label htmlFor="who">Describe them in a sentence</label>
          <textarea id="who" rows={2} value={c.idea ?? ''} onChange={(e) => set({ idea: e.target.value })} autoFocus={!c.name} placeholder="A smuggler with a strict code who wants her father's ship back" />
          <div className="row">
            {busy === 'everything' ? <button onClick={() => abort.current?.abort()}><i className="spin" />Writing… Cancel</button>
              : <button className="primary" disabled={!canThink || !!busy || !known || !missing.length} onClick={() => fill('everything', missing)}>Fill in the rest</button>}
            <small>Only writes what is still empty.</small>
          </div>
        </section>
        <div className="field">
          <div className="row"><label htmlFor="name" className="grow">Name</label>{writer('name', 'name')}</div>
          <input id="name" value={c.name} onChange={(e) => set({ name: e.target.value })} />
        </div>
        {fields.map(([k, label, help, rows]) => (
          <div className="field" key={k}>
            <div className="row"><label htmlFor={k} className="grow">{label}</label>{writer(k, label.toLowerCase())}</div>
            <textarea id={k} rows={rows} value={c[k]} onChange={(e) => set({ [k]: e.target.value })} aria-describedby={k + '-help'} />
            <small id={k + '-help'}>{help}</small>
          </div>
        ))}
        <section className="field" aria-labelledby="lorebook">
          <div className="row">
            <h3 id="lorebook" className="grow">Lorebook</h3>
            {busy === 'lorebook' ? <button className="quiet small" onClick={() => abort.current?.abort()}><i className="spin" />Cancel</button>
              : <button className="quiet small" disabled={!canThink || !!busy || !known} onClick={writeLore}>{lore.length ? 'Write more entries' : 'Write lorebook'}</button>}
          </div>
          <small>Places, people and things in their world. The text model is told about each one only when it comes up in a chat.</small>
          <LoreList list={lore} onChange={async (at, _, now) => { set({ lore: now ? [...lore.slice(0, at), now, ...lore.slice(at + 1)] : lore.filter((_, i) => i !== at) }); return true }} />
        </section>
        <Voice s={s} label="Voice" usual={`Match automatically${matched ? ` (${matched})` : ''}`} help="Reads their messages aloud in Roleplay. If you choose none, the text model picks one that suits them the first time they speak." value={c.voice ?? ''} onChange={(voice) => set({ voice })} />
      </main>
      {open && <Viewer s={s} all={made} shown={made} id={open} onOpen={setOpen} use={{ label: 'Use as avatar', chosen: avatar?.id, onUse: (p) => set({ avatar: p.id }) }} />}
    </div>
  )
}

import { useEffect, useMemo, useRef, useState } from 'react'
import { attempt, get, post, say, toTrash } from '../api'
import { nearest } from '../Composer'
import { Dialog } from '../Connect'
import { chargesFor, payee } from '../costs'
import { stacks, type Stack } from '../Gallery'
import { go } from '../nav'
import { Checks, Chips, Empty, Face, Notes, useAutosave } from '../Shared'
import { Viewer } from '../Viewer'
import type { ComicInfo, Picture, State } from '../types'
import { PageView } from './PageView'
import { binPictures, useHistory } from './history'
import { drawPiece, near, piece, pieceHeight, strip, stripWidth } from './webtoon'
import { PanelForm } from './PanelForm'
import { blankDoc, blankPanel, drawPage, fontReady, layoutOf, layouts, letter, looks, newID, papers, rects, shownAs, type Bubble, type Doc, type Kind, type Look, type Page, type Panel, type Paper } from './page'

type Props = { s: State; id: string; onConnect: () => void }
type Saved = ComicInfo & { doc: Doc }

export function Comics({ s, id, onConnect }: Props) {
  const [comic, setComic] = useState<Saved | null>(null)
  const known = s.comics.some((c) => c.id === id)
  useEffect(() => {
    let mine = true
    setComic(null)
    if (known) attempt(async () => { const c = await get<Saved>('comics/' + id); if (mine) setComic({ ...c, doc: { ...blankDoc, ...c.doc } }) })
    return () => { mine = false }
  }, [id, known])
  if (known) return comic?.id === id ? <Editor key={id} s={s} start={comic} onConnect={onConnect} /> : <main className="stage" />

  const create = () => attempt(async () => go('comics', (await post<ComicInfo>('comics/save', { title: '', pages: 0, doc: blankDoc })).id))
  return (
    <main className="stage">
      <Notes s={s} onConnect={onConnect} />
      <div className="toolbar"><h2>Comics</h2><span className="grow" /><button className="primary" onClick={create}>New comic</button></div>
      {!s.comics.length && <Empty title="No comics yet"><p>Start with an idea. Genwell writes a script you can change, draws the panels, and adds the speech bubbles.</p><button className="primary" onClick={create}>Start a comic</button></Empty>}
      <div className="shelf">
        {s.comics.map((c) => {
          const pic = c.cover && s.images.find((i) => i.batch === c.cover)
          return (
            <a key={c.id} href={'#comics/' + c.id}>
              <span className="portrait">{pic ? <img src={`/api/images/${pic.id}/thumb`} alt="" loading="lazy" /> : <span className="hint">Not drawn yet</span>}</span>
              <b>{c.title || 'Untitled'}</b><small>{c.pages === 1 ? '1 page' : `${c.pages} pages`}</small>
            </a>
          )
        })}
      </div>
    </main>
  )
}

/** The version that shows: one chosen by hand, until a newer one is made. */
export function shownIn(p: Panel, st?: Stack): Picture | undefined {
  const last = st?.versions.at(-1)
  const chosen = st?.versions.find((v) => v.id === p.picture)
  return chosen && last && p.picked && last.created <= p.picked ? chosen : last
}

/** What an image model is told instead of these names. "Magazine cover" would make it paint lettering. */
const photographic: Record<string, string> = {
  Photo: 'Realistic photo, like a still from a film, natural skin and light',
  Magazine: 'Glossy editorial photo, professional studio lighting, fashion photography, sharp focus, rich colours',
}
const comicStyles = ['Comic book', 'Photo', 'Magazine', 'Manga, black and white', 'Watercolour', 'Newspaper strip', 'Film noir ink', 'Children’s book']
const varied = [4, 5, 3, 4, 6, 3]
type ScriptPage = { panels: { shot: string; scene: string; cast: string[]; words: { kind: string; who: string; text: string }[] }[] }

function Editor({ s, start, onConnect }: { s: State; start: Saved; onConnect: () => void }) {
  const history = useHistory({ title: start.title, doc: start.doc }, (panels) => binned.current(panels))
  const { now: whole, change } = history
  const { title, doc } = whole
  const setTitle = (title: string) => change((w) => ({ ...w, title }))
  const setDoc = (f: (d: Doc) => Doc) => change((w) => ({ ...w, doc: f(w.doc) }))
  const [tab, setTab] = useState<'story' | 'panel'>('story')
  const [view, setView] = useState<'pages' | 'script'>('pages')
  const [at, setAt] = useState(0)
  const [selected, setSelected] = useState('') // panel
  const [busy, setBusy] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)
  const abort = useRef<AbortController | null>(null)
  const rev = useRef(start.rev)
  const gone = useRef(false)

  const flush = useAutosave(whole, async (v) => {
    if (gone.current) return
    const r = await post<ComicInfo>('comics/save', { id: start.id, rev: rev.current, title: v.title, pages: v.doc.pages.length, cover: v.doc.pages[0]?.panels[0]?.id, doc: v.doc })
    rev.current = r.rev
  })
  useEffect(() => () => abort.current?.abort(), [])

  const mine = (x: { app?: string; owner?: string }) => x.app === 'comics' && x.owner === start.id
  const all = useMemo(() => stacks(s.images.filter(mine), s.jobs.filter(mine)), [s.images, s.jobs])
  const stackOf = (p: Panel) => all.find((x) => x.batch === p.id)
  const pictureOf = (p: Panel) => shownIn(p, stackOf(p))
  useEffect(() => { if (open && !s.images.some((i) => i.id === open)) setOpen(null) }, [s.images, open])

  const { conn } = s
  const online = conn.status === 'online'
  const canThink = online && conn.caps.text
  const canDraw = online && conn.caps.image
  const paid = payee(s, conn.service)
  const index = Math.min(at, Math.max(0, doc.pages.length - 1))
  const page: Page | undefined = doc.pages[index]
  const visible = (p: Page) => p.panels.slice(0, layoutOf(p.layout).rects.length)
  const panel = page && visible(page).find((p) => p.id === selected)

  const set = (change: Partial<Doc>) => setDoc((d) => ({ ...d, ...change }))
  const setPage = (id: string, change: (p: Page) => Page) => setDoc((d) => ({ ...d, pages: d.pages.map((p) => (p.id === id ? change(p) : p)) }))
  const setPanel = (id: string, change: Partial<Panel>) => setDoc((d) => ({ ...d, pages: d.pages.map((p) => (p.panels.some((x) => x.id === id) ? { ...p, panels: p.panels.map((x) => (x.id === id ? { ...x, ...change } : x)) } : p)) }))
  /** Panels a layout has no room for are kept, and come back with a larger one. */
  const setLayout = (id: string, layout: string) => setPage(id, (p) => {
    const need = layoutOf(layout).rects.length - p.panels.length
    return { ...p, layout, panels: need > 0 ? [...p.panels, ...Array.from({ length: need }, blankPanel)] : p.panels }
  })
  const pick = (id: string) => { setSelected(id); if (id) setTab('panel') }

  /** Forgets the pictures of panels that no longer exist. */
  const discard = (pages: Page[]) => history.discard(new Set(pages.flatMap((p) => p.panels.map((x) => x.id))))
  const binned = useRef(async (_: Set<string>) => '')
  binned.current = async (ids) => {
    ids.forEach((batch) => { if (s.jobs.some((j) => j.batch === batch)) attempt(() => post('cancel', { batch })) })
    return (await attempt(() => binPictures(s.images.filter((i) => mine(i) && ids.has(i.batch)).map((i) => i.id)))) ?? ''
  }
  // Undo can change a page that is not on screen, so it is turned to.
  const { n: moves, from } = history.moved
  useEffect(() => {
    const n = moves ? doc.pages.findIndex((p, i) => p !== from[i]) : -1
    if (n >= 0) setAt(n)
  }, [moves])

  async function writeScript() {
    const had = doc.pages
    if (had.length && !confirm('Write a new script? It replaces all pages, their pictures and their lettering. Undo brings them back until you close this comic.')) return
    const { signal } = (abort.current = new AbortController())
    setBusy('Planning the story')
    let end = () => {}
    await attempt(async () => {
      const cast = doc.cast.filter((c) => c.name.trim())
      const outline = await post<{ title: string; cast: { name: string; look: string }[]; pages: string[] }>('comics/outline',
        { idea: doc.idea, pages: doc.pageCount, cast: cast.map(({ name, look }) => ({ name, look })) }, signal)
      const name = title.trim() || outline.title
      end = history.begin()
      const people = [...cast, ...outline.cast.slice(cast.length).map((c) => ({ id: newID(), ...c }))]
      setTitle(name)
      const pages: Page[] = []
      if (doc.cover) {
        const photo = /photo|magazine/i.test(doc.style) // the word "comic" would turn it into a drawing
        pages.push({ id: newID(), layout: '1', panels: [{ ...blankPanel(), shot: photo ? 'dramatic full-length composition' : 'dramatic cover composition', scene: `${photo ? 'The main characters of this story, together' : 'Cover of a comic'}: ${doc.idea}`, cast: people.slice(0, 3).map((c) => c.name),
          bubbles: [{ id: newID(), kind: 'title', who: '', text: name, x: 0.5, y: 0.13, w: 0.86, tx: 0.5, ty: 0.5, size: 1 }] }] })
      }
      setDoc((d) => ({ ...d, cast: people, pages }))
      discard(had)
      setAt(0)
      let before = ''
      for (let n = 0; n < outline.pages.length; n++) {
        setBusy(`Writing page ${n + 1} of ${outline.pages.length}`)
        const count = doc.perPage || varied[n % varied.length]
        const { panels } = await post<ScriptPage>('comics/page', { outline: { ...outline, title: name }, n, panels: count, before, rtl: doc.rtl, captions: doc.look === 'magazine' }, signal)
        before = panels.map((p) => p.scene).join('\n')
        const fit = layouts.filter((l) => l.rects.length === panels.length)
        const names = people.map((c) => c.name)
        const made: Page = { id: newID(), layout: fit[n % fit.length].id, panels: panels.map((p) => ({
          ...blankPanel(), shot: p.shot, scene: p.scene, bubbles: letter(p.words, doc.rtl),
          cast: names.filter((x) => p.cast.some((y) => y.toLowerCase() === x.toLowerCase())),
        })) }
        setDoc((d) => ({ ...d, pages: [...d.pages, made] }))
      }
      setView('script')
    })
    end()
    setBusy('')
  }

  async function draw(list: { page: number; panel: Panel; place: number }[]) {
    await attempt(async () => {
      await flush()
      for (const { page: n, panel: p, place } of list) {
        const [, , w, h] = rects(doc.pages[n], 1000, doc)[place]
        const cast = doc.cast.filter((c) => p.cast.includes(c.name))
        await post('draw', {
          app: 'comics', owner: start.id, batch: p.id, title: `${title || 'Comic'}, page ${n + 1}, panel ${place + 1}`, shape: nearest(w, h), count: 1,
          cast: cast.map((c) => ({ name: c.name, look: c.look, character: c.character ?? '' })), scene: p.scene, style: photographic[doc.style.trim()] ?? doc.style, shot: p.shot, prompt: p.prompt,
        })
      }
    })
  }
  const drawable = (p: Panel) => !!(p.scene.trim() || p.prompt.trim())
  const undrawn = (from: Page[]) => from.flatMap((pg) => visible(pg).map((p, place) => ({ page: doc.pages.indexOf(pg), panel: p, place })))
    .filter(({ panel: p }) => { const st = stackOf(p); return drawable(p) && !st?.versions.length && !st?.making })
  const everything = undrawn(doc.pages)
  const onPage = page ? undrawn([page]) : []
  const drawAll = (list: typeof everything) => (!paid || confirm(`Draw ${list.length} pictures? ${chargesFor(paid, 'picture')}.`)) && draw(list)

  const movePage = (d: number) => {
    const to = index + d
    setDoc((x) => { const pages = [...x.pages]; const [p] = pages.splice(index, 1); pages.splice(to, 0, p); return { ...x, pages } })
    setAt(to)
  }
  const addPage = () => {
    setDoc((d) => { const pages = [...d.pages]; pages.splice(index + 1, 0, { id: newID(), layout: '4a', panels: Array.from({ length: 4 }, blankPanel) }); return { ...d, pages } })
    setAt(doc.pages.length ? index + 1 : 0)
  }
  const removePage = () => {
    if (!page) return
    set({ pages: doc.pages.filter((p) => p !== page) })
    discard([page])
    say(`Page ${index + 1} is deleted. Undo brings it back`)
  }
  const remove = () => confirm('Delete this comic and all its pictures? It goes to the trash.') && attempt(async () => {
    gone.current = true
    await toTrash(`comics/${start.id}/delete`, {}, `${title || 'The comic'} is in the trash`)
    go('comics')
  })
  const drawing = s.jobs.filter((j) => mine(j) && j.status !== 'failed' && j.status !== 'paused' && j.kind === 'image').length

  return (
    <div className="split comic">
      <aside className="composer">
        <a className="back" href="#comics">All comics</a>
        <input className="title" aria-label="Title" value={title} placeholder="Untitled" onChange={(e) => setTitle(e.target.value)} />
        <div className="tabs" role="tablist">
          <button role="tab" aria-selected={tab === 'story'} onClick={() => setTab('story')}>Story</button>
          <button role="tab" aria-selected={tab === 'panel'} onClick={() => { setTab('panel'); setView('pages') }}>Panel</button>
        </div>
        {tab === 'story' ? <>
          <div className="field"><label htmlFor="story">What is it about?</label>
            <textarea id="story" rows={4} value={doc.idea} onChange={(e) => set({ idea: e.target.value })} placeholder="A smuggler and an old sailor race a storm to reach an island that is on no map" /></div>
          <Cast s={s} doc={doc} set={set} />
          <div className="field"><label htmlFor="comic-style">Art style</label>
            <input id="comic-style" value={doc.style} onChange={(e) => set({ style: e.target.value })} />
            <Chips options={comicStyles} value={doc.style} onPick={(style) => set({ style, look: style === 'Magazine' ? 'magazine' : 'comic' })} /></div>
          <div className="field inline"><label htmlFor="pages">Pages</label>
            <input id="pages" className="short" type="number" min={1} max={24} value={doc.pageCount} onChange={(e) => set({ pageCount: Math.max(1, Math.min(24, parseInt(e.target.value) || 1)) })} /></div>
          <div className="field inline"><label htmlFor="per">Panels on each page</label>
            <select id="per" className="short" value={doc.perPage} onChange={(e) => set({ perPage: +e.target.value })}><option value={0}>Varied</option>{[1, 2, 3, 4, 5, 6].map((n) => <option key={n}>{n}</option>)}</select></div>
          <div className="field inline"><label htmlFor="paper">Paper</label>
            <select id="paper" className="short" value={doc.paper} onChange={(e) => set({ paper: e.target.value as Paper })}>{Object.entries(papers).map(([k, p]) => <option key={k} value={k}>{p.name}</option>)}</select></div>
          <div className="field inline"><label htmlFor="look">Page look</label>
            <select id="look" className="short" value={doc.look} onChange={(e) => set({ look: e.target.value as Look })}>{Object.entries(looks).map(([k, name]) => <option key={k} value={k}>{name}</option>)}</select></div>
          <div className="field"><label className="switch"><input type="checkbox" checked={!!doc.rtl} onChange={(e) => set({ rtl: e.target.checked || undefined })} />Read from right to left</label>
            {doc.rtl && doc.pages.some((p) => p.panels.some((x) => x.bubbles.length)) && <small>The panels change places. {doc.look === 'magazine' ? 'Captions' : 'Bubbles'} stay where they are in their panel, so check their order.</small>}</div>
          <label className="switch"><input type="checkbox" checked={doc.cover} onChange={(e) => set({ cover: e.target.checked })} />Add a cover</label>
          <div className="actions">
            {busy ? <button className="wide" onClick={() => abort.current?.abort()}><i className="spin" />{busy}… Cancel</button>
              : <button className={'wide' + (doc.pages.length ? '' : ' primary')} disabled={!canThink || !doc.idea.trim()} onClick={writeScript}>{doc.pages.length ? 'Write a new script' : 'Write the script'}</button>}
            {online && !conn.caps.text && !conn.thinker && <small>Writing needs a text model in koboldcpp, or an online service. You can also add pages and describe the panels yourself.</small>}
            <button className="quiet small" onClick={remove}>Delete comic</button>
          </div>
        </> : panel ? (
          <PanelForm key={panel.id} s={s} doc={doc} panel={panel} stack={stackOf(panel)} picture={pictureOf(panel)} number={page!.panels.indexOf(panel) + 1}
            onChange={(c) => setPanel(panel.id, c)} onOpen={setOpen} canDraw={canDraw && drawable(panel)}
            onDraw={() => draw([{ page: index, panel, place: page!.panels.indexOf(panel) }])} />
        ) : <p className="hint">Choose a panel on the page to change its picture and lettering.</p>}
      </aside>

      <main className="stage">
        <Notes s={s} onConnect={onConnect} />
        <div className="toolbar">
          <div className="tabs" role="tablist" aria-label="View">
            <button role="tab" aria-selected={view === 'pages'} onClick={() => setView('pages')}>Pages</button>
            <button role="tab" aria-selected={view === 'script'} onClick={() => setView('script')}>Script</button>
          </div>
          <button className="quiet icon" aria-label="Undo" title="Undo (Ctrl+Z)" disabled={!history.canUndo || !!busy} onClick={history.undo}><svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path d="M8.5 5 4 9.5 8.5 14M4.5 9.5H14a5 5 0 0 1 0 10H9" /></svg></button>
          <button className="quiet icon" aria-label="Redo" title="Redo (Ctrl+Shift+Z)" disabled={!history.canRedo || !!busy} onClick={history.redo}><svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path d="M15.5 5 20 9.5 15.5 14M19.5 9.5H10a5 5 0 0 0 0 10h5" /></svg></button>
          <Checks s={s} />
          <span className="grow" />
          {drawing > 0 && <span className="hint" role="status">{drawing} to draw</span>}
          <button className={everything.length ? 'primary' : ''} disabled={!canDraw || !everything.length || !!busy} onClick={() => drawAll(everything)}>Draw everything{everything.length ? ` (${everything.length})` : ''}</button>
          <button disabled={!doc.pages.length || !!busy} onClick={() => setExporting(true)}>Export</button>
        </div>
        {canDraw && doc.cast.length > 0 && !conn.profile.edits && everything.length > 0 && (
          <p className="hint">{conn.profile.name} cannot look at portraits, so faces will vary between panels. A model that edits pictures keeps them steadier.</p>
        )}
        {!doc.pages.length ? (
          <Empty title={busy ? busy + '…' : 'Your pages appear here'}><p>Describe the story on the left and press <b>Write the script</b>, or start with an empty page and fill it in yourself.</p>{!busy && <button onClick={addPage}>Add an empty page</button>}</Empty>
        ) : view === 'script' ? <Script doc={doc} visible={visible} setPanel={setPanel} /> : page && <>
          <div className="pagebar">
            <div className="pages" role="group" aria-label="Pages">{doc.pages.map((p, n) => <button key={p.id} aria-pressed={n === index} aria-label={`Page ${n + 1}`} onClick={() => { setAt(n); setSelected('') }}>{n + 1}</button>)}
              <button aria-label="Add a page" disabled={!!busy} onClick={addPage}>+</button></div>
            <span className="grow" />
            <button className="quiet small" disabled={index === 0 || !!busy} onClick={() => movePage(-1)}>Move earlier</button>
            <button className="quiet small" disabled={index === doc.pages.length - 1 || !!busy} onClick={() => movePage(1)}>Move later</button>
            <button className="quiet small" disabled={!!busy} onClick={removePage}>Delete page</button>
          </div>
          <div className="easel">
            <PageView page={page} sheet={doc} pictureOf={pictureOf} stackOf={stackOf} selected={selected} onSelect={pick} onPanel={setPanel} />
            <div className="side">
              <button disabled={!canDraw || !onPage.length} onClick={() => drawAll(onPage)}>Draw this page</button>
              <span className="hint">Layout</span>
              <div className="layouts" role="group" aria-label="Layout">
                {layouts.map((l) => (
                  <button key={l.id} aria-pressed={page.layout === l.id} aria-label={`Layout ${l.id}, ${l.rects.length} panels`} onClick={() => setLayout(page.id, l.id)}>
                    <svg viewBox="-1 -1 32 46" width="30" height="43">{l.rects.map(([x, y, w, h], i) => <rect key={i} x={(doc.rtl ? 1 - x - w : x) * 30 + 1} y={y * 44 + 1} width={w * 30 - 2} height={h * 44 - 2} />)}</svg>
                  </button>
                ))}
              </div>
              {page.panels.length > visible(page).length && <small>{page.panels.length - visible(page).length} more on this page, hidden by the layout.</small>}
            </div>
          </div>
        </>}
      </main>
      {open && <Viewer s={s} all={all} shown={all} id={open} onOpen={setOpen} use={{
        label: 'Use this version',
        chosen: (() => { const st = all.find((x) => x.versions.some((v) => v.id === open)); const p = doc.pages.flatMap((x) => x.panels).find((x) => x.id === st?.batch); return p && shownIn(p, st)?.id })(),
        onUse: (pic) => setPanel(pic.batch, { picture: pic.id, picked: new Date().toISOString() }),
      }} />}
      {exporting && <Export doc={doc} id={start.id} missing={doc.pages.flatMap(visible).filter((p) => !pictureOf(p)).length} pictureOf={pictureOf} flush={flush} onClose={() => setExporting(false)} />}
    </div>
  )
}

function Cast({ s, doc, set }: { s: State; doc: Doc; set: (c: Partial<Doc>) => void }) {
  const change = (id: string, c: object) => set({ cast: doc.cast.map((x) => (x.id === id ? { ...x, ...c } : x)) })
  const rename = (id: string, from: string, name: string) => set({
    cast: doc.cast.map((x) => (x.id === id ? { ...x, name } : x)),
    pages: doc.pages.map((p) => ({ ...p, panels: p.panels.map((q) => ({ ...q, cast: q.cast.map((c) => (c === from ? name : c)) })) })),
  })
  const free = s.characters.filter((c) => c.name && !doc.cast.some((x) => x.character === c.id))
  const keep = (m: Doc['cast'][number]) => attempt(async () => {
    const r = await post<{ id: string }>('characters/save', { name: m.name, look: m.look, about: '', personality: '', scenario: '', greeting: '', examples: '' })
    change(m.id, { character: r.id })
    say(`${m.name} is in Characters now`)
  })
  return (
    <div className="field">
      <span>Cast</span>
      {doc.cast.map((m) => {
        const c = s.characters.find((x) => x.id === m.character)
        return (
          <details key={m.id} className="member">
            <summary><Face s={s} c={c} name={m.name} /> {m.name || 'Unnamed'}</summary>
            <div className="field">
              <input aria-label="Name" value={m.name} onChange={(e) => rename(m.id, m.name, e.target.value)} />
              <textarea aria-label={`Looks of ${m.name}`} rows={3} value={m.look} placeholder="Age, build, hair, face, clothes" onChange={(e) => change(m.id, { look: e.target.value })} />
              <div className="row wrap">
                {c ? <a href={'#characters/' + c.id}>Open in Characters</a> : <button className="small" disabled={!m.name.trim()} onClick={() => keep(m)}>Save to Characters</button>}
                <button className="quiet small" onClick={() => set({ cast: doc.cast.filter((x) => x.id !== m.id) })}>Remove</button>
              </div>
            </div>
          </details>
        )
      })}
      <div className="row">
        {free.length > 0 && <select aria-label="Add a character" value="" onChange={(e) => { const c = free.find((x) => x.id === e.target.value)!; set({ cast: [...doc.cast, { id: newID(), name: c.name, look: c.look || c.about, character: c.id }] }) }}>
          <option value="" disabled>Add a character…</option>{free.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>}
        <button onClick={() => set({ cast: [...doc.cast, { id: newID(), name: '', look: '' }] })}>Add someone new</button>
      </div>
      {!doc.cast.length && <small>Leave this empty to let the script invent them.</small>}
    </div>
  )
}

function Script({ doc, visible, setPanel }: { doc: Doc; visible: (p: Page) => Panel[]; setPanel: (id: string, c: Partial<Panel>) => void }) {
  const name = (b: Bubble) => ({ caption: 'Caption', title: 'Title' } as Partial<Record<Kind, string>>)[shownAs(b.kind, doc.look)]
  return (
    <div className="script">
      <p className="hint">Change anything you like before drawing. The pictures never contain writing: {doc.look === 'magazine' ? 'captions' : 'speech and captions'} are added on top.</p>
      {doc.pages.map((p, n) => (
        <section key={p.id} className="plan">
          <h3>Page {n + 1}</h3>
          <ol>
            {visible(p).map((q, i) => (
              <li key={q.id}>
                <div className="row"><span className="num">{i + 1}</span><input aria-label={`View, page ${n + 1} panel ${i + 1}`} value={q.shot} placeholder="View, such as close-up" onChange={(e) => setPanel(q.id, { shot: e.target.value })} /></div>
                <textarea aria-label={`Scene, page ${n + 1} panel ${i + 1}`} rows={4} value={q.scene} placeholder="What the picture shows" onChange={(e) => setPanel(q.id, { scene: e.target.value })} />
                {q.bubbles.map((b) => (
                  <label key={b.id} className="line"><small>{name(b) ?? `${b.who || 'Someone'}${b.kind === 'speech' ? '' : `, ${b.kind}`}`}</small>
                    <textarea rows={2} value={b.text} onChange={(e) => setPanel(q.id, { bubbles: q.bubbles.map((x) => (x.id === b.id ? { ...x, text: e.target.value } : x)) })} /></label>
                ))}
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  )
}

const load = async (id: string) => createImageBitmap(await (await fetch(`/api/images/${id}/file`)).blob())

function Export({ doc, id, missing, pictureOf, flush, onClose }: { doc: Doc; id: string; missing: number; pictureOf: (p: Panel) => Picture | undefined; flush: () => Promise<void>; onClose: () => void }) {
  const [format, setFormat] = useState('pdf')
  const [busy, setBusy] = useState('')
  const [path, setPath] = useState('')
  const stop = useRef(false)
  useEffect(() => () => { stop.current = true }, [])
  const run = () => attempt(async () => {
    setPath('')
    await flush()
    await fontReady()
    const canvas = document.createElement('canvas')
    if (format === 'webtoon') {
      const { placed, height } = strip(doc)
      const pics = new Map<string, ImageBitmap>()
      const pieces = Math.ceil(height / pieceHeight)
      for (let n = 0; n < pieces && !stop.current; n++) {
        setBusy(`Piece ${n + 1} of ${pieces}`)
        const top = n * pieceHeight
        canvas.width = stripWidth
        canvas.height = Math.min(pieceHeight, height - top)
        const here = near(placed, top, canvas.height)
        pics.forEach((b, id) => { if (!here.some((x) => x.panel.id === id)) { b.close(); pics.delete(id) } })
        for (const { panel: p } of here) { const pic = !pics.has(p.id) && pictureOf(p); if (pic) pics.set(p.id, await load(pic.id)) }
        drawPiece(canvas.getContext('2d')!, doc, here, top, canvas.height, (p) => pics.get(p.id))
        await post(`comics/${id}/page`, { n, page: await piece(canvas), strip: true })
      }
      pics.forEach((b) => b.close())
      if (!stop.current) setPath((await post<{ path: string }>(`comics/${id}/export`, { format, width: 0 })).path)
      return
    }
    canvas.width = Math.round((papers[doc.paper].mm / 25.4) * 300) // 300 dots per inch, as printers like it
    canvas.height = Math.round(canvas.width * papers[doc.paper].ratio)
    const c = canvas.getContext('2d')!
    for (let n = 0; n < doc.pages.length && !stop.current; n++) {
      setBusy(`Page ${n + 1} of ${doc.pages.length}`)
      const pics = new Map<string, ImageBitmap>()
      for (const p of doc.pages[n].panels) { const pic = pictureOf(p); if (pic) pics.set(p.id, await load(pic.id)) }
      drawPage(c, doc.pages[n], canvas.width, doc, (p) => pics.get(p.id))
      pics.forEach((b) => b.close())
      const url = canvas.toDataURL(format === 'png' ? 'image/png' : 'image/jpeg', 0.92)
      await post(`comics/${id}/page`, { n, page: url.split(',')[1] })
    }
    if (!stop.current) setPath((await post<{ path: string }>(`comics/${id}/export`, { format, width: papers[doc.paper].mm })).path)
  }).finally(() => setBusy(''))
  return (
    <Dialog title="Export" onClose={onClose}>
      <div className="field">
        {[['pdf', 'PDF', 'To read, print or send.'], ['cbz', 'CBZ', 'For comic book readers.'], ['png', 'PNG pages', 'A folder with one picture for each page.'], ['webtoon', 'Webtoon', 'One long strip for phones, cut into pictures that Webtoon accepts.']].map(([v, name, help]) => (
          <label key={v} className="switch"><input type="radio" name="format" checked={format === v} onChange={() => setFormat(v)} /><span><b>{name}</b> <small>{help}</small></span></label>
        ))}
      </div>
      {missing > 0 && <p className="hint">{missing === 1 ? '1 panel has' : `${missing} panels have`} no picture yet and will be grey.</p>}
      <button className="primary wide" disabled={!!busy} onClick={run}>{busy ? <><i className="spin" />{busy}</> : 'Export'}</button>
      {path && <p role="status">Saved as <span className="path">{path}</span></p>}
    </Dialog>
  )
}

import { useEffect, useState, type ReactNode } from 'react'
import { attempt, post } from '../api'

/** As it is in a character card. Whatever is not listed here is kept. */
export type Book = { entries: Entry[]; extensions?: object }
export type Entry = {
  keys?: string[]; content?: string; name?: string; comment?: string; enabled?: boolean; constant?: boolean; use_regex?: boolean
  insertion_order?: number; selective?: boolean; secondary_keys?: string[]; extensions?: object
}

/** Without keywords that are only half typed. */
export const tidy = (b: Book): Book => ({ ...b, entries: b.entries.map((e) => ({ ...e, keys: (e.keys ?? []).map((k) => k.trim()).filter(Boolean) })) })

export const nameOf = (e: Entry) => e.name?.trim() || e.comment?.trim() || e.keys?.find((k) => k.trim()) || 'New entry'

/** action is a button beside the title, and children come above the entries. */
export function Lorebook({ book, onChange, title = 'Lorebook', help = 'Facts about their world. In Roleplay, the text model is only told those whose keywords come up, so there can be many.', action, children }: {
  book: Book | null; onChange: (b: Book | null) => void; title?: string; help?: string; action?: ReactNode; children?: ReactNode
}) {
  const entries = Array.isArray(book?.entries) ? book.entries : []
  const [fresh, setFresh] = useState(-1) // the one added just now is open
  const put = (list: Entry[]) => onChange(list.length || book ? { extensions: {}, ...book, entries: list } : null)
  return (
    <section className="lore" aria-label={title}>
      <div className="row"><h3 className="grow">{title}{entries.length > 0 && ` (${entries.length})`}</h3>{action}
        <button onClick={() => { put([...entries, { name: '', keys: [], content: '', enabled: true, insertion_order: entries.length + 1, extensions: {} }]); setFresh(entries.length) }}>Add an entry</button></div>
      <small>{help}</small>
      {children}
      {entries.map((e, i) => (
        <One key={i} e={e} open={i === fresh} onChange={(change) => put(entries.map((x, k) => (k === i ? { ...x, ...change } : x)))}
          onRemove={() => { setFresh(-1); put(entries.filter((_, k) => k !== i)) }} />
      ))}
    </section>
  )
}

function One({ e, open, onChange, onRemove }: { e: Entry; open: boolean; onChange: (e: Partial<Entry>) => void; onRemove: () => void }) {
  const [bad, setBad] = useState<string[]>([])
  const look = () => {
    const keys = (e.keys ?? []).filter((k) => e.use_regex || k.trim().startsWith('/'))
    if (keys.length) attempt(async () => setBad((await post<{ unusable: string[] }>('characters/patterns', { keys, regex: !!e.use_regex })).unusable))
    else setBad([])
  }
  useEffect(look, [])
  const off = e.enabled === false
  return (
    <details className={off ? 'off' : ''} open={open || undefined}>
      <summary>{nameOf(e)}{off ? ' (off)' : e.constant ? ' (always)' : ''}</summary>
      <label className="field"><span>Title</span><input value={e.name ?? ''} onChange={(x) => onChange({ name: x.target.value })} placeholder="Only for you" /></label>
      <label className="field"><span>Keywords</span>
        <textarea rows={2} disabled={!!e.constant} value={(e.keys ?? []).join('\n')} onChange={(x) => onChange({ keys: x.target.value.split('\n') })} onBlur={look} placeholder={'lighthouse\nold tower'} />
        <small>One on each line. Any of them is enough.</small></label>
      {bad.length > 0 && <small className="warn">Genwell cannot use this pattern, so it is ignored: {bad.join(', ')}</small>}
      {e.selective && !!e.secondary_keys?.length && <small>This entry has further conditions from its card ({e.secondary_keys.join(', ')}). They still count.</small>}
      <label className="field"><span>What is true</span><textarea rows={4} value={e.content ?? ''} onChange={(x) => onChange({ content: x.target.value })} placeholder="The lighthouse has been dark since the wreck. Nobody in town talks about it." /></label>
      <div className="row wrap">
        <label className="switch" title="Whether or not a keyword comes up"><input type="checkbox" checked={!!e.constant} onChange={(x) => onChange({ constant: x.target.checked })} />Always tell</label>
        <label className="switch"><input type="checkbox" checked={!off} onChange={(x) => onChange({ enabled: x.target.checked })} />In use</label>
        <span className="grow" />
        <button className="quiet small" onClick={onRemove}>Remove entry</button>
      </div>
    </details>
  )
}

import { attempt, post, restore, say } from './api'
import { Dialog } from './Connect'
import type { Binned, State } from './types'

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`
const what = (b: Binned) => {
  const n = b.count ?? 0
  return { pictures: count(n, 'picture'), character: 'Character' + (n ? `, ${count(n, 'picture')}` : ''), chat: `Chat, ${count(n, 'message')}`, comic: `Comic, ${count(n, 'page')}`, messages: `${count(n, 'message')} from a chat` }[b.kind]
}
export const sized = (bytes: number) => (bytes < 1e6 ? `${Math.max(1, Math.round(bytes / 1e3))} KB` : bytes < 1e9 ? `${(bytes / 1e6).toFixed(bytes < 1e7 ? 1 : 0)} MB` : `${(bytes / 1e9).toFixed(1)} GB`)

/** What was deleted in the last 30 days. */
export function Trash({ s, onClose }: { s: State; onClose: () => void }) {
  const total = s.trash.reduce((n, b) => n + b.size, 0)
  return (
    <Dialog title="Trash" side onClose={onClose}>
      <section className="jobs" aria-label="Trash">
        <header><h3>{s.trash.length ? `${count(s.trash.length, 'item')}, ${sized(total)}` : 'Empty'}</h3>
          <button disabled={!s.trash.length} onClick={() => confirm('Delete everything in the trash for good? This cannot be undone.') && attempt(() => post('empty-trash'))}>Empty trash</button></header>
        <p className="hint">Everything here is deleted for good after 30 days.</p>
        <ul>
          {s.trash.map((b) => {
            const name = b.title || { pictures: 'Picture', character: 'Unnamed', chat: 'New chat', comic: 'Untitled', messages: 'New chat' }[b.kind]
            return (
              <li key={b.id}>
                {b.picture && <img src={`/api/trash/${b.id}`} alt="" loading="lazy" />}
                <div><b title={name}>{name}</b><small>{what(b)}. {sized(b.size)}, deleted {new Date(b.deleted).toLocaleDateString([], { day: 'numeric', month: 'short' })}</small>
                <span className="row wrap">
                  <button className="small" aria-label={`Restore ${name}`} onClick={() => attempt(async () => { await restore(b.id); say('Put back') })}>Restore</button>
                  <button className="quiet small" aria-label={`Delete ${name} for good`} onClick={() => confirm(`Delete “${name}” for good? This cannot be undone.`) && attempt(() => post('delete-trash', { id: b.id }))}>Delete for good</button>
                </span></div>
              </li>
            )
          })}
        </ul>
      </section>
    </Dialog>
  )
}

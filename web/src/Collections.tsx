import { attempt, post, say } from './api'
import type { Collection, State } from './types'

/** Asks for a name and makes a collection, perhaps with pictures in it. */
export async function newCollection(ids: string[] = []): Promise<string | undefined> {
  const name = prompt('Name of the new collection')?.trim()
  if (!name) return
  return attempt(async () => {
    const { id } = await post<{ id: string }>('collection', { name, ids, on: true })
    say(ids.length ? `Added to ${name}` : `${name} is ready`)
    return id
  })
}

export const collect = (c: Collection, ids: string[], on: boolean) => attempt(async () => {
  await post('collection', { id: c.id, ids, on })
  say(on ? `Added to ${c.name}` : `Taken out of ${c.name}`)
})

/** Puts pictures in a collection that is chosen from a list. */
export function AddTo({ s, ids, disabled }: { s: State; ids: string[]; disabled?: boolean }) {
  return (
    <select aria-label="Add to a collection" value="" disabled={disabled} onChange={(e) => {
      const c = s.collections.find((x) => x.id === e.target.value)
      if (c) collect(c, ids, true)
      else newCollection(ids)
    }}>
      <option value="" disabled>Add to a collection…</option>
      {s.collections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
      <option value="new">New collection…</option>
    </select>
  )
}

/** What can be done with the collection that is shown. */
export function Manage({ c, onGone }: { c: Collection; onGone: () => void }) {
  return <>
    <button className="quiet small" onClick={() => { const name = prompt('Name of the collection', c.name)?.trim(); if (name && name !== c.name) attempt(() => post('collection', { id: c.id, name })) }}>Rename</button>
    <button className="quiet small" onClick={() => confirm(`Delete the collection ${c.name}? Its pictures stay.`) && attempt(async () => { await post('delete-collection', { id: c.id }); onGone() })}>Delete collection</button>
  </>
}

/** Which collections all versions of a picture are in, to change. */
export function InCollections({ s, ids, has }: { s: State; ids: string[]; has: string[] }) {
  const here = s.collections.filter((c) => has.includes(c.id))
  return (
    <div className="chips incollections">
      {here.map((c) => <button key={c.id} aria-label={`Take out of ${c.name}`} title="Take out of this collection" onClick={() => collect(c, ids, false)}>{c.name} ×</button>)}
      <AddTo s={{ ...s, collections: s.collections.filter((c) => !here.includes(c)) }} ids={ids} />
    </div>
  )
}

import { useEffect, useMemo, useState } from 'react'
import { attempt, post, say } from './api'
import { Composer, PlanSheet, type Plan, type Reuse } from './Composer'
import { Finder, Gallery, matches, noFilter, stacks } from './Gallery'
import { Import } from './Import'
import { Checks, Notes } from './Shared'
import { Viewer } from './Viewer'
import type { Picture, State } from './types'

export function Images({ s, id, onConnect }: { s: State; id: string; onConnect: () => void }) {
  const [open, setOpen] = useState<string | null>(null)
  const [plan, setPlan] = useState<Plan | null>(null)
  const [reuse, setReuse] = useState<Reuse | null>(null)
  const [filter, setFilter] = useState(noFilter)
  const all = useMemo(() => {
    const mine = (x: { app?: string; collections?: string[] }) => filter.everything || !x.app || (!!filter.collection && !!x.collections?.includes(filter.collection))
    return stacks(s.images.filter(mine), s.jobs.filter(mine))
  }, [s.images, s.jobs, filter.everything, filter.collection])
  const shown = useMemo(() => all.filter((st) => matches(st, filter)), [all, filter])

  // A picture opened from elsewhere, once. location.replace leaves no trace for the back button.
  useEffect(() => {
    if (!id) return
    setOpen(id)
    location.replace('#images')
  }, [id])
  useEffect(() => {
    if (open && !s.images.some((i) => i.id === open)) setOpen(null)
  }, [s.images, open])

  function again(pic: Picture) {
    // An edit or a redrawn area cannot be repeated from the prompt. The picture it was made from can.
    let from: Picture | undefined = pic
    while (from && ['edit', 'area', 'upscale', 'extend'].includes(from.fixKind ?? '')) from = s.images.find((i) => i.id === from!.parent)
    if (from?.mode === 'import') from = undefined // drawn over a photo, which the form cannot do
    setReuse({ pic, seed: from?.seed ?? 0 })
    setOpen(null)
    if (pic.model !== s.conn.caps.imageModel) say(`This was made with ${pic.model}, so the result will differ`)
    else if (from !== pic) say('Later edits to this picture are not included')
  }

  return (
    <div className="split">
      <Composer s={s} plan={plan} onPlan={setPlan} reuse={reuse} />
      <main className="stage">
        <Notes s={s} onConnect={onConnect} />
        <div className="toolbar">
          <Checks s={s} />
          <span className="grow" />
          <Import onOpen={setOpen} />
          <button className="quiet" onClick={() => attempt(() => post('folder'))}>Open folder</button>
        </div>
        {plan && <PlanSheet s={s} plan={plan} onChange={setPlan} />}
        {s.images.length > 0 && <Finder s={s} shown={shown} filter={filter} onFilter={setFilter} others={s.images.some((i) => i.app)} />}
        <Gallery s={s} all={shown} filter={filter} onFilter={setFilter} onOpen={setOpen} empty={!plan && !all.length} />
      </main>
      {open && <Viewer s={s} all={all} shown={shown} id={open} onOpen={setOpen} onReuse={again} />}
    </div>
  )
}

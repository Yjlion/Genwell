import { useEffect, useRef, useState } from 'react'
import { attempt, keepDraft, post } from './api'
import { chargedBy, chargesFor } from './costs'
import { waitsForPicture } from './Shared'
import type { Item, Mode, Picture, Shape, State } from './types'

export type Plan = { mode: Mode; request: string; shape: Shape; negative: string; seed: number; loras?: Lora[]; items: (Item & { key: number })[] }
export type Lora = { name: string; strength: number }

const modes: [Mode, string, string][] = [
  ['single', 'Single', 'One idea, as many tries as you like.'],
  ['variations', 'Variations', 'A set that changes what you choose.'],
  ['sequence', 'Sequence', 'Scenes in order, with the same characters and style.'],
]
const shapes: [Shape, string, number, number][] = [['square', 'Square', 16, 16], ['portrait', 'Portrait', 13, 19], ['landscape', 'Landscape', 19, 13], ['wide', 'Wide', 22, 12]]
const aspects = ['lighting', 'camera angle', 'setting', 'outfit', 'art style', 'mood']
let keys = 0

const maxSeed = 2 ** 31 - 1
export const nearest = (w: number, h: number) => shapes.reduce((a, b) => (Math.abs(Math.log((b[2] * h) / (b[3] * w))) < Math.abs(Math.log((a[2] * h) / (a[3] * w))) ? b : a))[0]

/** A picture to fill the form from. seed is 0 if drawing it again could not repeat it. */
export type Reuse = { pic: Picture; seed: number }

type Better = { model: string; from: string; prompt: string; negative: string; notes: string }

/** Everything in the form, kept so that closing the window loses nothing. */
type Draft = {
  mode: Mode; idea: string; vary: string; shape: Shape; counts: Record<Mode, number>; seed: number; loras: Lora[]
  better: Better | null; useBetter: boolean; typed: { model: string; text: string } | null; plan: Plan | null
}
const blank: Draft = { mode: 'single', idea: '', vary: '', shape: 'square', counts: { single: 1, variations: 4, sequence: 4 }, seed: 0, loras: [], better: null, useBetter: true, typed: null, plan: null }

/** Saves the draft a moment after the last change, and at once when the window closes. */
function useDraft(draft: Draft) {
  const text = JSON.stringify(draft)
  const saved = useRef(text)
  const latest = useRef(text)
  latest.current = text
  const save = () => {
    if (saved.current === latest.current) return
    const body = saved.current = latest.current
    keepDraft(JSON.parse(body))
    const small = body.length < 20_000 // browsers limit what may outlive the page
    fetch('/api/draft', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body, keepalive: small }).then((r) => r.ok || Promise.reject()).catch(() => { saved.current = '' })
  }
  useEffect(() => {
    const timer = setTimeout(save, 800)
    addEventListener('pagehide', save)
    return () => { clearTimeout(timer); removeEventListener('pagehide', save) }
  }, [text])
  useEffect(() => save, []) // another app was opened
}

// koboldcpp reads LoRAs from tags in the prompt.
const loraTag = /<lora:([^:>]+):([^>]+)>/g
const withLoras = (prompt: string, loras: Lora[] | undefined, offered: string[] | undefined) =>
  [prompt, ...(loras ?? []).filter((l) => offered?.includes(l.name)).map((l) => `<lora:${l.name}:${l.strength}>`)].join(' ')
const withoutTags = (text: string) => text.replace(loraTag, '').trim()

const sendPlan = (p: Plan, offered?: string[]) => attempt(() => post('generate', {
  mode: p.mode, request: p.request, shape: p.shape, seed: p.seed, negative: p.negative, count: 1,
  items: p.items.filter((i) => i.prompt.trim()).map(({ title, prompt }) => ({ title, prompt: withLoras(prompt, p.loras, offered) })),
}))

export function Composer({ s, plan, onPlan, reuse }: { s: State; plan: Plan | null; onPlan: (p: Plan | null) => void; reuse: Reuse | null }) {
  const { conn } = s
  const [kept] = useState<Draft>(() => ({ ...blank, ...(s.draft as Partial<Draft> | null) }))
  const [mode, setMode] = useState(kept.mode)
  const [idea, setIdea] = useState(kept.idea)
  const [vary, setVary] = useState(kept.vary)
  const [shape, setShape] = useState(kept.shape)
  const [counts, setCounts] = useState(kept.counts)
  const [anyBetter, setAnyBetter] = useState(kept.better)
  const [useBetter, setUseBetter] = useState(kept.useBetter)
  const [typed, setTyped] = useState(kept.typed) // the negative prompt, if the person changed it
  const [seed, setSeedValue] = useState(kept.seed) // 0 = new every time
  const [loras, setLorasValue] = useState(kept.loras)
  const [busy, setBusy] = useState(false)
  const [undo, setUndo] = useState<(() => void) | null>(null) // brings back what Start over cleared
  const abort = useRef<AbortController | null>(null)
  const ideaBox = useRef<HTMLTextAreaElement>(null)

  const online = conn.status === 'online' && conn.caps.image
  const paid = s.prefs.services.find((x) => x.id === conn.service)
  const canThink = conn.status === 'online' && conn.caps.text
  const rightAway = online && s.prefs.rightAway
  // What was written for one model does not suit another. It returns with its model.
  const model = conn.caps.imageModel + '/' + conn.profile.id
  const better = anyBetter?.model === model ? anyBetter : null
  const negative = typed?.model === model ? typed.text : null
  const setBetter = (b: Omit<Better, 'model'> | null) => setAnyBetter(b && { ...b, model })
  const setNegative = (text: string | null) => setTyped(text === null ? null : { model, text })
  const count = counts[mode]
  // An improved prompt belongs to the idea it was written for.
  const stale = !!better && better.from !== idea
  const improved = better && useBetter && !stale ? better : null
  const keepOut = negative ?? (improved?.negative || conn.negative)
  const drawing = waitsForPicture(s)

  useEffect(() => { if (kept.plan) onPlan({ ...kept.plan, items: kept.plan.items.map((i) => ({ ...i, key: keys++ })) }) }, [])
  useDraft({ mode, idea, vary, shape, counts, seed, loras, better: anyBetter, useBetter, typed, plan })

  useEffect(() => {
    if (!reuse) return
    const { pic } = reuse
    const prompt = withoutTags(pic.prompt)
    const own = pic.mode === 'single' && pic.request ? withoutTags(pic.request) : `${pic.title}: ${prompt}`
    setMode('single')
    setIdea(own)
    setBetter(prompt === own ? null : { from: own, prompt, negative: '', notes: 'The prompt this picture was made with.' })
    setUseBetter(true)
    setNegative(pic.model === conn.caps.imageModel ? pic.negative : pic.negative || null)
    setShape(nearest(pic.settings.width, pic.settings.height))
    setCounts((c) => ({ ...c, single: 1 }))
    setSeed(reuse.seed)
    setLoras([...pic.prompt.matchAll(loraTag)].map((m) => ({ name: m[1], strength: parseFloat(m[2]) || 1 })))
  }, [reuse])

  const empty = !idea && !vary && !anyBetter && !typed && !seed && !plan
  useEffect(() => { if (!empty) setUndo(null) }, [empty])
  function startOver() {
    abort.current?.abort()
    setUndo(() => () => {
      setIdea(idea); setVary(vary); setAnyBetter(anyBetter); setUseBetter(useBetter); setTyped(typed); setSeedValue(seed); onPlan(plan)
    })
    setIdea(''); setVary(''); setAnyBetter(null); setUseBetter(true); setTyped(null); setSeedValue(0); onPlan(null)
    ideaBox.current?.focus()
  }
  function setLoras(v: Lora[]) {
    setLorasValue(v)
    if (plan) onPlan({ ...plan, loras: v })
  }
  function setSeed(v: number) {
    setSeedValue(v)
    if (plan) onPlan({ ...plan, seed: v })
  }
  async function think(f: (signal: AbortSignal) => Promise<void>) {
    abort.current = new AbortController()
    setBusy(true)
    await attempt(() => f(abort.current!.signal))
    setBusy(false)
  }
  const improve = () => think(async (signal) => {
    const r = await post<{ prompt: string; negative: string; notes: string }>('improve', { idea }, signal)
    setBetter({ from: idea, prompt: r.prompt, negative: r.negative, notes: r.notes })
    setUseBetter(true)
  })
  const makePlan = () => think(async (signal) => {
    const r = await post<{ items: Item[]; negative: string }>('plan', { mode, idea, vary, count }, signal)
    const made: Plan = { mode, request: idea, shape, seed, loras, negative: r.negative, items: r.items.map((i) => ({ ...i, key: keys++ })) }
    // If it cannot be generated after all, the plan is still there to try again.
    onPlan(rightAway && (await sendPlan(made, conn.caps.loras)) ? null : made)
  })
  const generate = () => attempt(() => post('generate', {
    mode: 'single', request: idea, shape, count, seed, negative: keepOut,
    items: [{ title: '', prompt: withLoras(improved ? improved.prompt : idea, loras, conn.caps.loras) }],
  }))
  const main = () => {
    if (!idea.trim() || busy) return
    if (mode === 'single') { if (online) generate() } else if (canThink) makePlan()
  }

  const [min, max] = mode === 'single' ? [1, 24] : [2, 24]
  return (
    <aside className="composer" onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); main() } }}>
      <div className="tabs" role="tablist">
        {modes.map(([m, label]) => <button key={m} role="tab" aria-selected={mode === m} onClick={() => setMode(m)}>{label}</button>)}
      </div>
      <p className="hint">{modes.find((m) => m[0] === mode)![2]}</p>

      <div className="field">
        <div className="row">
          <label htmlFor="idea" className="grow">Your idea</label>
          {empty && undo ? <button className="quiet small" onClick={undo}>Undo</button>
            : <button className="quiet small" disabled={empty} title="Empty the idea, prompts, seed and planned pictures" onClick={startOver}>Start over</button>}
        </div>
        <textarea id="idea" ref={ideaBox} value={idea} rows={5} onChange={(e) => setIdea(e.target.value)} autoFocus
          placeholder={mode === 'sequence' ? 'An old lighthouse keeper sails out in a storm and finds an island' : 'A red fox asleep in the snow at sunset'} />
      </div>

      {mode === 'variations' && (
        <div className="field">
          <label htmlFor="vary">What should change?</label>
          <input id="vary" value={vary} onChange={(e) => setVary(e.target.value)} placeholder="Leave empty to let the AI choose" />
          <div className="chips">
            {aspects.map((a) => {
              const list = vary.split(',').map((x) => x.trim()).filter(Boolean)
              const on = list.includes(a)
              return <button key={a} aria-pressed={on} onClick={() => setVary((on ? list.filter((x) => x !== a) : [...list, a]).join(', '))}>{a}</button>
            })}
          </div>
        </div>
      )}

      <div className="field">
        <span>Shape</span>
        <div className="shapes">
          {shapes.map(([v, label, w, h]) => (
            <button key={v} aria-pressed={shape === v} onClick={() => { setShape(v); if (plan) onPlan({ ...plan, shape: v }) }}><i style={{ width: w, height: h }} />{label}</button>
          ))}
        </div>
      </div>

      <div className="field inline">
        <label htmlFor="count">Pictures</label>
        <div className="stepper">
          <button aria-label="Fewer" disabled={count <= min} onClick={() => setCounts({ ...counts, [mode]: count - 1 })}>−</button>
          <input id="count" inputMode="numeric" value={count} onChange={(e) => setCounts({ ...counts, [mode]: Math.max(min, Math.min(max, parseInt(e.target.value) || min)) })} />
          <button aria-label="More" disabled={count >= max} onClick={() => setCounts({ ...counts, [mode]: count + 1 })}>+</button>
        </div>
      </div>

      {mode === 'single' && better && (
        <div className={'better' + (useBetter ? '' : ' off') + (stale ? ' stale' : '')}>
          <div className="tabs small" role="tablist">
            <button role="tab" aria-selected={useBetter} onClick={() => setUseBetter(true)}>Improved</button>
            <button role="tab" aria-selected={!useBetter} onClick={() => setUseBetter(false)}>My own words</button>
          </div>
          {useBetter && <>
            <textarea aria-label="Improved prompt" rows={7} value={better.prompt} onChange={(e) => setBetter({ ...better, prompt: e.target.value })} />
            {stale ? (
              <div className="row"><small className="grow">Your idea has changed, so your own words will be used. Improve it again to match.</small><button onClick={() => setBetter({ ...better, from: idea })}>Use it anyway</button></div>
            ) : <small>{better.notes}</small>}
          </>}
        </div>
      )}

      {mode === 'single' && conn.usesNegative && (
        <details>
          <summary>Keep out of the picture</summary>
          <textarea aria-label="Negative prompt" rows={3} value={keepOut} onChange={(e) => setNegative(e.target.value)} />
        </details>
      )}

      <Loras offered={conn.caps.loras ?? []} chosen={loras} onChange={setLoras} />

      <details open={seed > 0 || undefined}>
        <summary>More options</summary>
        <div className="field">
          <label htmlFor="seed">Seed</label>
          <div className="row">
            <input id="seed" inputMode="numeric" value={seed || ''} placeholder="New every time" onChange={(e) => setSeed(Math.min(maxSeed, parseInt(e.target.value.replace(/\D/g, '')) || 0))} />
            <button disabled={!seed} onClick={() => setSeed(0)}>Clear</button>
          </div>
          {conn.status === 'online' && conn.caps.kind === 'kobold' && !conn.caps.loras?.length && <small>To choose LoRAs here, give koboldcpp a folder of them as its image LoRA.</small>}
          <small>{paid?.passes && conn.service !== 'plugsky' ? `Only some models on ${paid.name} use the seed.` : paid && conn.service !== 'qwen' ? `${paid.name} does not use seeds, so every picture is different.` : seed && mode !== 'sequence' && count > 1 ? 'The first picture uses this seed, and each one after it the next number.' : 'The same seed, prompt and settings give the same picture.'}</small>
        </div>
      </details>

      <div className="actions">
        {busy ? (
          <button className="wide" onClick={() => abort.current?.abort()}>
            <i className="spin" />{drawing ? 'Waiting for the current picture… Cancel' : 'Thinking… Cancel'}
          </button>
        ) : mode === 'single' ? <>
          <button className="wide" disabled={!canThink || !idea.trim()} onClick={improve}>{better ? 'Improve again' : 'Improve my prompt'}</button>
          <button className="primary wide" disabled={!online || !idea.trim()} onClick={generate}>Generate{count > 1 ? ` ${count} pictures` : ''}</button>
        </> : (
          <button className={'wide' + (plan ? '' : ' primary')} disabled={!canThink || !idea.trim()} onClick={makePlan}>{rightAway ? `Plan and generate ${count} pictures` : plan ? 'Plan again' : `Plan ${count} pictures`}</button>
        )}
        {mode !== 'single' && (
          <label className="switch" title="Skip looking at the planned prompts first">
            <input type="checkbox" checked={s.prefs.rightAway} onChange={(e) => attempt(() => post('options', { rightAway: e.target.checked }))} />
            Generate right away
          </label>
        )}
      </div>
      {online && paid && (mode === 'single' || rightAway) && <small>{count === 1 ? '1 picture' : `${count} pictures`}, {chargedBy(paid)}.</small>}
      {conn.status === 'online' && !conn.caps.text && !conn.thinker && <small>Improving and planning need a text model in koboldcpp, or an online service under Connection.</small>}
    </aside>
  )
}

function Loras({ offered, chosen, onChange }: { offered: string[]; chosen: Lora[]; onChange: (l: Lora[]) => void }) {
  if (!offered.length && !chosen.length) return null
  const set = (name: string, strength: number) => onChange(chosen.map((l) => (l.name === name ? { name, strength } : l)))
  const free = offered.filter((n) => !chosen.some((l) => l.name === n))
  return (
    <details open={chosen.length > 0 || undefined}>
      <summary>LoRAs{chosen.length > 0 && ` (${chosen.length})`}</summary>
      <div className="field">
        {chosen.map((l) => {
          const there = offered.includes(l.name)
          return (
            <div className="lora" key={l.name + l.strength}>
              <span title={l.name}>{l.name}{!there && <small> not in koboldcpp, so not used</small>}</span>
              <input type="number" step={0.1} min={-2} max={2} aria-label={`Strength of ${l.name}`} defaultValue={l.strength} disabled={!there}
                onBlur={(e) => { const v = parseFloat(e.target.value); set(l.name, isNaN(v) ? 1 : Math.max(-2, Math.min(2, v))) }}
                onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()} />
              <button className="quiet" aria-label={`Remove ${l.name}`} onClick={() => onChange(chosen.filter((x) => x !== l))}>Remove</button>
            </div>
          )
        })}
        {free.length > 0 && chosen.length < 10 && (
          <select aria-label="Add a LoRA" value="" onChange={(e) => onChange([...chosen, { name: e.target.value, strength: 1 }])}>
            <option value="" disabled>Add a LoRA…</option>
            {free.map((n) => <option key={n}>{n}</option>)}
          </select>
        )}
        <small>A LoRA only works with the kind of model it was made for.</small>
      </div>
    </details>
  )
}

export function PlanSheet({ s, plan, onChange }: { s: State; plan: Plan; onChange: (p: Plan | null) => void }) {
  const ref = useRef<HTMLElement>(null)
  useEffect(() => { ref.current?.scrollIntoView({ block: 'start' }) }, [plan.request])
  const set = (key: number, change: Partial<Item>) => onChange({ ...plan, items: plan.items.map((i) => (i.key === key ? { ...i, ...change } : i)) })
  const ready = plan.items.filter((i) => i.prompt.trim())
  const paid = s.prefs.services.find((x) => x.id === s.conn.service)
  const online = s.conn.status === 'online' && s.conn.caps.image

  async function go() {
    if (await sendPlan(plan, s.conn.caps.loras)) onChange(null)
  }
  return (
    <section className="plan" ref={ref}>
      <header>
        <h2>{plan.mode === 'sequence' ? 'Planned scenes' : 'Planned variations'}</h2>
        <span className="grow" />
        <button className="quiet" onClick={() => onChange(null)}>Discard</button>
        <button className="primary" disabled={!online || !ready.length} onClick={go}>Generate {ready.length} pictures</button>
      </header>
      <p className="hint">Change anything you like. Nothing is generated until you press the button.{paid && ` ${chargesFor(paid, 'picture')}.`}</p>
      <ol>
        {plan.items.map((it, n) => (
          <li key={it.key}>
            <div className="row">
              <span className="num">{n + 1}</span>
              <input aria-label={`Title ${n + 1}`} value={it.title} onChange={(e) => set(it.key, { title: e.target.value })} />
              <button className="quiet" aria-label={`Remove picture ${n + 1}`} onClick={() => onChange(plan.items.length > 1 ? { ...plan, items: plan.items.filter((x) => x.key !== it.key) } : null)}>Remove</button>
            </div>
            <textarea aria-label={`Prompt ${n + 1}`} rows={6} value={it.prompt} onChange={(e) => set(it.key, { prompt: e.target.value })} />
          </li>
        ))}
      </ol>
      <button className="quiet" onClick={() => onChange({ ...plan, items: [...plan.items, { key: keys++, title: 'Another picture', prompt: plan.items.at(-1)?.prompt ?? '' }] })}>Add a picture</button>
      {s.conn.usesNegative && (
        <label className="field"><span>Keep out of every picture</span><textarea rows={2} value={plan.negative} onChange={(e) => onChange({ ...plan, negative: e.target.value })} /></label>
      )}
    </section>
  )
}

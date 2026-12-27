import { attempt, post } from './api'
import { Dialog } from './Connect'
import type { Override, State } from './types'

export function Advanced({ s, onClose }: { s: State; onClose: () => void }) {
  const { conn } = s
  const { override: o, auto, detection: d } = conn
  const saved = d.source === 'saved'
  const save = (override: Override, family = saved ? d.family : '', fast = saved ? d.fast : false) => attempt(() => post('model', { family, fast, override }))
  const how = { saved: 'You chose this.', file: 'Recognised from the model file.', name: 'Recognised from the file name.', unknown: 'Not recognised, so these are safe general settings.' }[d.source]
  const canFast = !s.families.find((f) => f.id === d.family)?.fast
  const paid = !!conn.service // chooses everything but the size itself

  const num = (key: 'steps' | 'cfg' | 'guidance' | 'side', label: string, autoValue: number, help: string, step = 1) => (
    <label className="field">
      <span>{label}</span>
      <input type="number" step={step} min={0} defaultValue={o[key] ?? ''} key={conn.caps.imageModel + key + o[key]} placeholder={`Automatic (${autoValue})`}
        onBlur={(e) => { const v = e.target.value === '' ? undefined : +e.target.value; if (v !== o[key]) save({ ...o, [key]: v }) }}
        onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()} />
      <small>{help}</small>
    </label>
  )
  const pick = (key: 'sampler' | 'scheduler', label: string, autoValue: string | undefined, options: [string, string][]) => (
    <label className="field">
      <span>{label}</span>
      <select value={o[key] ?? ''} onChange={(e) => save({ ...o, [key]: e.target.value || undefined })}>
        <option value="">Automatic{autoValue ? ` (${autoValue})` : ''}</option>
        {options.map(([v, t]) => <option key={v} value={v}>{t}</option>)}
      </select>
    </label>
  )
  const changed = Object.values(o).some((v) => v !== undefined && v !== null) || saved

  return (
    <Dialog title="Model settings" onClose={onClose} side>
      <p>{conn.why}</p>
      {paid ? num('side', 'Size', conn.profile.side, 'Side of a square picture in pixels. Larger pictures cost more, and some services only have a few sizes.', 64) : <>
      <label className="field">
        <span>Kind of model</span>
        <select value={d.family} onChange={(e) => save(o, e.target.value, d.fast)}>{s.families.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}</select>
        <small>{how} Change it if <b>{conn.caps.imageModel}</b> is something else.</small>
      </label>
      {canFast && <label className="switch"><input type="checkbox" checked={d.fast} onChange={(e) => save(o, d.family, e.target.checked)} />Fast version (Turbo, Lightning, Hyper, DMD)</label>}
      {!conn.profile.oneStep && <>
      {num('steps', 'Steps', auto.steps, 'More steps take longer. Past the recommended number, little improves.')}
      {num('cfg', 'CFG', auto.cfg, 'How strictly the prompt is followed. At 1, the negative prompt has no effect.', 0.5)}
      </>}
      {num('guidance', 'Guidance', auto.guidance ?? 0, 'Only used by the Flux family.', 0.5)}
      {num('side', 'Size', conn.profile.side, 'Side of a square picture in pixels. Lower it if you run out of video memory.', 64)}
      {pick('sampler', 'Sampler', auto.sampler, (conn.caps.samplers ?? []).map((x) => [x.aliases?.[0] ?? x.name, x.name]))}
      {pick('scheduler', 'Scheduler', auto.scheduler, (conn.caps.schedulers ?? []).map((x) => [x, x]))}
      </>}
      <p className="hint">Remembered for this model only.</p>
      {changed && <button onClick={() => save({}, '', false)}>Back to automatic</button>}
    </Dialog>
  )
}

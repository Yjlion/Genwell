import { useState } from 'react'
import { post, say } from './api'
import type { Service } from './types'

type Uses = { model: string; models?: string[]; blind?: string[]; unsure?: boolean }

/** Connects to a text server of one's own. path is "think" beside something that draws, or "cloud" if nothing does. */
export function Own({ service, path, uses }: { service: Service; path: 'think' | 'cloud'; uses: Uses | null }) {
  const [typed, setAddress] = useState<string | null>(null) // null: the one in use, which Genwell may have tidied up
  const address = typed ?? service.address ?? ''
  const [key, setKey] = useState('')
  const [remember, setRemember] = useState(service.kept)
  const [consent, setConsent] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const changed = address.trim() !== (service.address ?? '') || key.trim() !== '' || remember !== service.kept

  async function go(extra: object = {}) {
    setBusy(true)
    setError('')
    try {
      await post(path, { service: service.id, address, key, remember, ...extra })
      setConsent(false)
      setKey('')
      setAddress(null)
      say('Your own server writes now')
    } catch (e) {
      const m = (e as Error).message
      if (m === 'cloud-consent') setConsent(true)
      else setError(m.charAt(0).toUpperCase() + m.slice(1) + '.')
    }
    setBusy(false)
  }

  return (
    <form onSubmit={(e) => { e.preventDefault(); go() }}>
      <label className="field">
        <span>Address of your server</span>
        <input value={address} list="own-servers" spellCheck={false} onChange={(e) => { setAddress(e.target.value); setConsent(false) }} placeholder="http://localhost:11434" />
        <datalist id="own-servers"><option value="http://localhost:11434">Ollama</option><option value="http://localhost:1234">LM Studio</option><option value="http://localhost:8080">llama.cpp</option></datalist>
        <small>Ollama, LM Studio, llama.cpp, or another program with an OpenAI-compatible interface. It is not charged for.</small>
      </label>
      <label className="field">
        <span>API key of your server</span>
        <input type="password" value={key} onChange={(e) => setKey(e.target.value)} autoComplete="off" placeholder={service.hasKey ? 'Leave empty to keep the current one' : 'Only if it has one'} />
      </label>
      {(key || service.hasKey) && <>
        <label className="switch"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />Remember the key</label>
        {remember && <small className="indent">It is stored unencrypted in Genwell's folder, so anyone with the USB disk could read it.</small>}
      </>}
      {uses && !changed && <>
        {!!uses.models?.length && <label className="field">
          <span>Text model</span>
          <select value={uses.model} disabled={busy} onChange={(e) => go({ chatModel: e.target.value })}>
            {uses.models.map((m) => <option key={m} value={m}>{uses.blind?.includes(m) && !uses.unsure ? `${m} (cannot look at pictures)` : m}</option>)}
          </select>
        </label>}
        {uses.unsure && <div className="field">
          <label className="switch"><input type="checkbox" checked={!!service.sees} disabled={busy} onChange={(e) => go({ sees: e.target.checked })} />This model can look at pictures</label>
          <small>Your server does not say. If you tick this and it cannot, checks fail.</small>
        </div>}
      </>}
      {error && <p className="error" role="alert">{error}</p>}
      {consent ? (
        <div className="consent" ref={(e) => e?.scrollIntoView({ block: 'nearest' })}>
          <h3>This server is not on this computer</h3>
          <p>Your prompts, chats, characters and comic scripts, and any pictures you check, including your own photos, are sent to <b>{address}</b>. Whoever runs it can read them.</p>
          <div className="row wrap"><button type="button" className="primary" disabled={busy} onClick={() => go({ consent: true })}>Use this server</button><button type="button" onClick={() => setConsent(false)}>Cancel</button></div>
        </div>
      ) : (!uses || changed) && <div className="row"><button className="primary" disabled={busy || !address.trim()}>{busy ? 'Connecting…' : uses ? 'Save' : 'Use your own server'}</button></div>}
    </form>
  )
}

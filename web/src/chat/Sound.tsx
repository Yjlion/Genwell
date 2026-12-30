import { useEffect, useRef, useState } from 'react'
import { attempt, get, post } from '../api'
import type { Message, State } from '../types'
import { base64 } from './Attach'

const RATE = 16000
const LONGEST = 600 // seconds

/** Turns any sound the browser can read into what speech models expect: a 16 kHz mono WAV file. */
export async function toWAV(data: Blob, name: string): Promise<Blob> {
  let sound: AudioBuffer
  try {
    sound = await new OfflineAudioContext(1, 1, RATE).decodeAudioData(await data.arrayBuffer())
  } catch {
    throw new Error(`${name} could not be read. Save it as MP3 or WAV first`)
  }
  if (sound.duration > LONGEST) throw new Error(`${name} is too long. A sound can last ${LONGEST / 60} minutes`)
  const out = new DataView(new ArrayBuffer(44 + sound.length * 2))
  const text = (at: number, t: string) => [...t].forEach((c, i) => out.setUint8(at + i, c.charCodeAt(0)))
  text(0, 'RIFF'); out.setUint32(4, 36 + sound.length * 2, true); text(8, 'WAVEfmt ')
  out.setUint32(16, 16, true); out.setUint16(20, 1, true); out.setUint16(22, 1, true)
  out.setUint32(24, RATE, true); out.setUint32(28, RATE * 2, true); out.setUint16(32, 2, true); out.setUint16(34, 16, true)
  text(36, 'data'); out.setUint32(40, sound.length * 2, true)
  const channels = Array.from({ length: sound.numberOfChannels }, (_, i) => sound.getChannelData(i))
  for (let i = 0; i < sound.length; i++) {
    const v = channels.reduce((sum, c) => sum + c[i], 0) / channels.length
    out.setInt16(44 + i * 2, Math.max(-1, Math.min(1, v)) * 0x7fff, true)
  }
  return new Blob([out], { type: 'audio/wav' })
}

/** Records from the microphone, which is on only until done or cancel is called. */
export function useRecorder() {
  const [seconds, setSeconds] = useState<number | null>(null) // null = not recording
  const rec = useRef<MediaRecorder | null>(null)
  const gone = useRef(false)
  const off = () => { rec.current?.stream.getTracks().forEach((t) => t.stop()); rec.current = null; if (!gone.current) setSeconds(null) }
  useEffect(() => { gone.current = false; return () => { gone.current = true; off() } }, [])
  const on = seconds !== null
  useEffect(() => {
    if (!on) return
    const timer = setInterval(() => setSeconds((n) => (n === null ? n : n + 1)), 1000)
    return () => clearInterval(timer)
  }, [on])

  const start = () => attempt(async () => {
    let mic: MediaStream
    try {
      mic = await navigator.mediaDevices.getUserMedia({ audio: true })
    } catch (e) {
      throw new Error((e as Error).name === 'NotFoundError' ? 'No microphone was found' : 'The microphone cannot be used. Allow it for Genwell in the browser and in the system settings')
    }
    if (gone.current || rec.current) return mic.getTracks().forEach((t) => t.stop())
    rec.current = new MediaRecorder(mic)
    rec.current.start()
    setSeconds(0)
  })
  const done = async (): Promise<Blob> => {
    const r = rec.current!
    const parts: Blob[] = []
    await new Promise<void>((ok) => { r.ondataavailable = (e) => parts.push(e.data); r.onstop = () => ok(); r.stop() })
    off()
    return toWAV(new Blob(parts, { type: r.mimeType }), 'The recording')
  }
  return { seconds, start, done, cancel: off }
}

export const clock = (n: number) => `${Math.floor(n / 60)}:${String(n % 60).padStart(2, '0')}`

/** What is remembered on this device. */
const kept = (key: string) => ({
  get: () => { try { return localStorage.getItem(key) ?? '' } catch { return '' } },
  set: (v: string) => { try { localStorage.setItem(key, v) } catch { /* only until the window closes */ } },
})
export const usualVoice = kept('genwell-voice')
export const readsReplies = kept('genwell-aloud') // 'yes' = replies in Roleplay are read aloud

export const canSpeak = (s: State) => s.conn.status === 'online' && s.conn.caps.speak
const canDictate = (s: State) => s.conn.status === 'online' && s.conn.caps.transcribe

/**
 * The microphone beside a message box. It is only there if dictation is
 * possible. onBusy tells when nothing should be sent yet.
 */
export function Mic({ s, disabled, onText, onBusy }: { s: State; disabled?: boolean; onText: (text: string) => void; onBusy: (busy: boolean) => void }) {
  const rec = useRecorder()
  const [writing, setWriting] = useState(false)
  const recording = rec.seconds !== null
  useEffect(() => { onBusy(recording || writing); return () => onBusy(false) }, [recording, writing])

  const finish = async () => {
    setWriting(true)
    const got = await attempt(async () => post<{ text: string }>('chats/dictate', { sound: await base64(await rec.done()) }))
    setWriting(false)
    if (got) onText(got.text)
  }
  if (writing) return <span className="mic hint" role="status"><i className="spin" />Writing down what you said…</span>
  if (recording) return (
    <span className="mic">
      <span role="status"><i className="dot rec" /> Recording {clock(rec.seconds!)}</span>
      <button className="primary" onClick={finish}>Write it down</button>
      <button onClick={rec.cancel}>Cancel</button>
    </span>
  )
  if (!canDictate(s)) return null
  return (
    <button className="icon" aria-label="Dictate" title="Speak, and it is written into the message" disabled={disabled} onClick={rec.start}>
      <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v3M8.5 21h7" /></svg>
    </button>
  )
}

/** Adds dictated words to what was typed. */
export const joined = (text: string, more: string) => (text.trimEnd() + ' ' + more).trimStart()

/**
 * Reads a message aloud. With auto it starts by itself. onDone is told when it
 * is over, and whether the person or an error stopped it. Characters have
 * voices of their own, which the program knows.
 */
export function Aloud({ s, chat, m, auto, onDone }: { s: State; chat: string; m: Message; auto?: boolean; onDone?: (stopped: boolean) => void }) {
  const [sound, setSound] = useState<{ url: string; name: string } | null>(null)
  const [busy, setBusy] = useState<AbortController | null>(null)
  const running = useRef<AbortController | null>(null)
  const player = useRef<HTMLAudioElement>(null)
  useEffect(() => () => running.current?.abort(), [])
  useEffect(() => () => { if (sound) URL.revokeObjectURL(sound.url) }, [sound])
  // The browser may refuse to play by itself. The controls are there then.
  useEffect(() => { if (sound) player.current?.play().catch(() => onDone?.(true)) }, [sound])
  const start = async () => {
    const stop = running.current = new AbortController()
    setBusy(stop)
    const got = await attempt(() => post<{ sound: string; type: string }>(`chats/${chat}/aloud`, { message: m.id, voice: usualVoice.get() }, stop.signal))
    if (stop.signal.aborted) return
    setBusy(null)
    if (!got) return onDone?.(true)
    const file = new Blob([Uint8Array.from(atob(got.sound), (c) => c.charCodeAt(0))], { type: got.type })
    setSound({ url: URL.createObjectURL(file), name: got.type === 'audio/mpeg' ? 'answer.mp3' : 'answer.wav' })
  }
  useEffect(() => {
    if (!auto || busy) return
    if (sound) player.current?.play().catch(() => onDone?.(true))
    else start()
  }, [auto])

  if (sound) return (
    <span className="sound">
      <audio ref={player} controls src={sound.url} aria-label="Read aloud" onEnded={() => onDone?.(false)} onError={() => onDone?.(true)} onPause={(e) => { if (!e.currentTarget.ended) onDone?.(true) }} />
      <a className="button quiet small" href={sound.url} download={sound.name}>Download sound</a>
    </span>
  )
  if (busy) return <button className="quiet small" onClick={() => { busy.abort(); setBusy(null); onDone?.(true) }}><i className="spin" />Stop reading</button>
  return <button className="quiet small" disabled={!canSpeak(s)} title={canSpeak(s) ? '' : 'Needs a text-to-speech model in koboldcpp, or an online service for speech'} onClick={start}>Read aloud</button>
}

/** What reads aloud, as Genwell remembers matched voices by. */
export const speechModel = (s: State) => (s.conn.speaker ? s.conn.speaker.voice : 'koboldcpp')

/** Chooses who reads aloud. */
export function Voice({ s, label, usual, help, value, onChange }: { s: State; label: string; usual: string; help: string; value: string; onChange: (v: string) => void }) {
  const [voices, setVoices] = useState<string[] | null>(null)
  const speaks = canSpeak(s)
  const model = s.conn.speaker?.voice // each has its own voices
  useEffect(() => {
    setVoices(null)
    if (speaks) attempt(async () => setVoices((await get<{ voices: string[] | null }>('voices')).voices ?? []))
  }, [speaks, model])
  const unknown = value && !voices?.includes(value)
  return (
    <label className="field"><span>{label}</span>
      <select value={value} disabled={!voices?.length && !value} onChange={(e) => onChange(e.target.value)}>
        <option value="">{usual}</option>
        {unknown && <option value={value}>{voices ? `${value} (not in this voice model)` : value}</option>}
        {voices?.map((x) => <option key={x}>{x}</option>)}
      </select>
      <small>{!speaks ? 'Needs a text-to-speech model in koboldcpp, or an online service for speech.' : voices && !voices.length ? 'This voice model does not say which voices it has.' : help}</small>
    </label>
  )
}

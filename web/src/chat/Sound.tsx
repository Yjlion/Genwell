import { useEffect, useRef, useState } from 'react'
import { attempt } from '../api'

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

const key = 'genwell-voice'
export const chosenVoice = () => { try { return localStorage.getItem(key) ?? '' } catch { return '' } }
export const chooseVoice = (v: string) => { try { localStorage.setItem(key, v) } catch { /* only until the window closes */ } }

import { useEffect, useRef, useState } from 'react'
import { attempt, post, say } from './api'

const LONGEST = 2048

/** Reads any picture the browser can, turned the right way up, without the location and other details in the file. */
export async function toPNG(file: File): Promise<string> {
  let bmp: ImageBitmap
  try {
    bmp = await createImageBitmap(file)
  } catch {
    throw new Error(`${file.name} could not be read. Save it as a JPEG or PNG first`)
  }
  const scale = Math.min(1, LONGEST / Math.max(bmp.width, bmp.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bmp.width * scale))
  canvas.height = Math.max(1, Math.round(bmp.height * scale))
  const c = canvas.getContext('2d')!
  c.fillStyle = '#fff' // see-through parts
  c.fillRect(0, 0, canvas.width, canvas.height)
  c.imageSmoothingQuality = 'high'
  c.drawImage(bmp, 0, 0, canvas.width, canvas.height)
  bmp.close()
  return canvas.toDataURL('image/png').split(',')[1]
}

/** Files that are dropped on the window or pasted. pastes says which of the latter to take. Returns whether some are being dragged over it. */
export function useIncoming(onFiles: (files: File[], pasted: boolean) => void, pastes: (f: File) => boolean = () => true) {
  const [over, setOver] = useState(false)
  useEffect(() => {
    let ours = false // dragging a picture out of the gallery is not adding one
    const files = (e: DragEvent) => !ours && !!e.dataTransfer?.types.includes('Files')
    const on: [string, (e: any) => void][] = [
      ['dragstart', () => { ours = true }],
      ['dragend', () => { ours = false }],
      ['dragover', (e: DragEvent) => { if (files(e)) { e.preventDefault(); setOver(true) } }],
      ['dragleave', (e: DragEvent) => { if (!e.relatedTarget) setOver(false) }],
      ['drop', (e: DragEvent) => {
        setOver(false)
        if (!files(e)) return
        e.preventDefault()
        onFiles([...e.dataTransfer!.files], false)
      }],
      ['paste', (e: ClipboardEvent) => {
        const list = [...(e.clipboardData?.files ?? [])].filter(pastes)
        // Text copied from a document can come with a picture of itself.
        if (!list.length || e.clipboardData!.types.includes('text/plain')) return
        e.preventDefault()
        onFiles(list, true)
      }],
    ]
    on.forEach(([k, f]) => addEventListener(k, f))
    return () => on.forEach(([k, f]) => removeEventListener(k, f))
  })
  return over
}

export function Import({ onOpen }: { onOpen: (id: string) => void }) {
  const input = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)

  async function add(files: File[], name?: string) {
    if (!files.length) return
    setBusy(true)
    let added = 0
    let last = ''
    for (const f of files) {
      const r = await attempt(async () => post<{ id: string }>('import', { name: name ?? f.name.replace(/\.[^.]+$/, ''), picture: await toPNG(f) }))
      if (r) { added++; last = r.id }
    }
    setBusy(false)
    if (added === 1 && files.length === 1) onOpen(last)
    else if (added === files.length) say(`${added} pictures added`)
  }

  const over = useIncoming((files, pasted) => add(files, pasted ? 'Pasted picture' : undefined), (f) => f.type.startsWith('image/'))

  return <>
    <button className="quiet" disabled={busy} title="Your own photo or drawing. You can also drop or paste it here." onClick={() => input.current!.click()}>{busy ? 'Adding…' : 'Add a picture'}</button>
    <input ref={input} type="file" accept="image/*" multiple hidden aria-label="Picture files" onChange={(e) => { add([...e.target.files!]); e.target.value = '' }} />
    {over && <div className="dropping">Drop to add to Genwell</div>}
  </>
}

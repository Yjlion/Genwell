import { toPNG } from '../Import'
import { toWAV } from './Sound'

/** A file on its way into a message. It stays in the window until that is sent. */
export type Upload = { key: number; name: string; kind: 'picture' | 'sound' | 'file'; data: string; text?: string; size: number }

const MOST = 20 * 2 ** 20
export const MOST_FILES = 10
let keys = 0

export const base64 = (b: Blob) => new Promise<string>((ok, no) => {
  const r = new FileReader()
  r.onload = () => ok((r.result as string).split(',')[1] ?? '')
  r.onerror = () => no(new Error('The file could not be read'))
  r.readAsDataURL(b)
})

/** The words of a PDF. Its reader is only loaded when somebody attaches one. */
async function pdfText(data: ArrayBuffer): Promise<string> {
  const [pdf, worker] = await Promise.all([import('pdfjs-dist/legacy/build/pdf.mjs'), import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url')])
  pdf.GlobalWorkerOptions.workerSrc = worker.default
  const task = pdf.getDocument({ data })
  try {
    const doc = await task.promise
    const pages: string[] = []
    for (let n = 1; n <= doc.numPages; n++) {
      const { items } = await (await doc.getPage(n)).getTextContent()
      const text = items.map((i) => ('str' in i ? i.str + (i.hasEOL ? '\n' : '') : '')).join('').trim()
      if (text) pages.push(`[Page ${n}]\n${text}`)
    }
    return pages.join('\n\n')
  } finally {
    task.destroy()
  }
}

const sounds = /\.(mp3|wav|ogg|oga|opus|flac|m4a|aac|weba)$/i

export const soundUpload = async (wav: Blob, name: string): Promise<Upload> => ({ key: ++keys, name, kind: 'sound', data: await base64(wav), size: wav.size })

/** Reads a file the way the program wants it, or says why it cannot. */
export async function toUpload(f: File): Promise<Upload> {
  const key = ++keys
  if (f.type.startsWith('image/') && f.type !== 'image/svg+xml') {
    const data = await toPNG(f)
    return { key, name: f.name, kind: 'picture', data, size: Math.floor(data.length * 0.75) }
  }
  if (f.type.startsWith('audio/') || sounds.test(f.name)) return soundUpload(await toWAV(f, f.name), f.name)
  if (f.type.startsWith('video/')) throw new Error(`${f.name} is a video, which Genwell cannot read`)
  if (f.size > MOST) throw new Error(`${f.name} is too large. A file can have 20 MB`)
  let text: string | undefined
  if (f.type === 'application/pdf' || /\.pdf$/i.test(f.name)) {
    try {
      text = await pdfText(await f.arrayBuffer())
    } catch (e) {
      throw new Error((e as Error).name === 'PasswordException' ? `${f.name} has a password` : `${f.name} could not be read as a PDF`)
    }
    if (!text) throw new Error(`${f.name} has no text that can be read. If it is a scan, attach pictures of the pages instead`)
  }
  return { key, name: f.name, kind: 'file', data: await base64(f), text, size: f.size }
}

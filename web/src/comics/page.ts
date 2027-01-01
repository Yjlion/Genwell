// A comic page: how it is divided, and how it is drawn. The same drawing is
// used on screen and for exporting, so that both look the same.
import '@fontsource/comic-neue/latin-700.css'

export type Kind = 'speech' | 'thought' | 'shout' | 'caption' | 'title'
/** Writing in a panel. All places are fractions of the panel: x and y the middle, tx and ty where the tail points. */
export type Bubble = { id: string; kind: Kind; who: string; text: string; x: number; y: number; w: number; tx: number; ty: number; size: number }
export type Panel = {
  id: string; shot: string; scene: string; cast: string[]; bubbles: Bubble[]
  prompt: string // the person's own, or empty
  px: number; py: number // which part of the picture shows, 0 to 1
  picture?: string; picked?: string // a version chosen by hand, and when
}
export type Page = { id: string; layout: string; panels: Panel[] }
export type Member = { id: string; name: string; look: string; character?: string }
export type Paper = 'comic' | 'a4'
/** How the page itself looks: borders, gaps and lettering. */
export type Look = 'comic' | 'magazine'
export type Doc = { idea: string; style: string; look: Look; pageCount: number; perPage: number; cover: boolean; paper: Paper; cast: Member[]; pages: Page[]; rtl?: boolean }
/** What all pages of a comic share. rtl: read from right to left. */
export type Sheet = Pick<Doc, 'paper' | 'look' | 'rtl'>

export const newID = () => [...crypto.getRandomValues(new Uint8Array(6))].map((b) => b.toString(16).padStart(2, '0')).join('')
export const blankPanel = (): Panel => ({ id: newID(), shot: '', scene: '', cast: [], bubbles: [], prompt: '', px: 0.5, py: 0.5 })
export const blankDoc: Doc = { idea: '', style: 'Comic book', look: 'comic', pageCount: 4, perPage: 0, cover: true, paper: 'comic', cast: [], pages: [] }

/** Width of the paper in mm, and its shape. */
export const papers: Record<Paper, { name: string; mm: number; ratio: number }> = {
  comic: { name: 'Comic book', mm: 168, ratio: 260 / 168 },
  a4: { name: 'A4', mm: 210, ratio: 297 / 210 },
}

export type Rect = [x: number, y: number, w: number, h: number]
/** Rows of panels: each row has its height and the widths in it. */
const rows = (...list: [number, ...number[]][]): Rect[] => {
  const high = list.reduce((n, [h]) => n + h, 0)
  let y = 0
  return list.flatMap(([h, ...ws]) => {
    const wide = ws.reduce((a, b) => a + b, 0)
    let x = 0
    const row = ws.map((w): Rect => { const r: Rect = [x / wide, y / high, w / wide, h / high]; x += w; return r })
    y += h
    return row
  })
}
export const layouts: { id: string; rects: Rect[] }[] = [
  { id: '1', rects: rows([1, 1]) },
  { id: '2a', rects: rows([1, 1], [1, 1]) },
  { id: '2b', rects: rows([2, 1], [1, 1]) },
  { id: '3a', rects: rows([1, 1], [1, 1, 1]) },
  { id: '3b', rects: rows([1, 1], [1, 1], [1, 1]) },
  { id: '3c', rects: [[0, 0, 0.55, 1], [0.55, 0, 0.45, 0.5], [0.55, 0.5, 0.45, 0.5]] },
  { id: '4a', rects: rows([1, 1, 1], [1, 1, 1]) },
  { id: '4b', rects: rows([3, 1], [2, 1, 1], [3, 1]) },
  { id: '4c', rects: rows([3, 1], [2, 1, 1, 1]) },
  { id: '5a', rects: rows([1, 1, 1], [1, 1], [1, 1, 1]) },
  { id: '5b', rects: rows([1, 3, 2], [1, 1], [1, 2, 3]) },
  { id: '6a', rects: rows([1, 1, 1], [1, 1, 1], [1, 1, 1]) },
  { id: '6b', rects: rows([1, 3, 2], [1, 2, 3], [1, 3, 2]) },
]
export const layoutOf = (id: string) => layouts.find((l) => l.id === id) ?? layouts[6]

export const looks: Record<Look, string> = { comic: 'Comic book', magazine: 'Magazine' }
const spaces: Record<Look, [margin: number, gutter: number]> = { comic: [0.045, 0.018], magazine: [0.035, 0.008] } // of the page's width
/** Where the panels are, in pixels of a page this wide. */
export function rects(page: Page, W: number, { paper, look, rtl }: Sheet): Rect[] {
  const H = W * papers[paper].ratio
  const [margin, gutter] = page.layout === '1' && look === 'magazine' ? [0, 0] : spaces[look] // a cover without a frame
  const m = margin * W, g = (gutter * W) / 2
  const w = W - 2 * m + 2 * g, h = H - 2 * m + 2 * g
  return layoutOf(page.layout).rects.map(([x, y, a, b]) => [m - g + (rtl ? 1 - x - a : x) * w + g, m - g + y * h + g, a * w - 2 * g, b * h - 2 * g])
}

const families: Record<Look, string> = { comic: '"Comic Neue", "Comic Sans MS", "Noto Sans", system-ui, sans-serif', magazine: '"Helvetica Neue", Helvetica, Arial, "Liberation Sans", "Noto Sans", sans-serif' }
export const fontReady = () => document.fonts.load(`700 20px "Comic Neue"`).then(() => {}, () => {})

function wrap(c: CanvasRenderingContext2D, text: string, width: number): string[] {
  const out: string[] = []
  for (const para of text.split('\n')) {
    let line = ''
    for (let word of para.split(/\s+/)) {
      while (c.measureText(word).width > width && word.length > 1) { // also for scripts without spaces
        let n = word.length - 1
        while (n > 1 && c.measureText(word.slice(0, n)).width > width) n--
        if (line) { out.push(line); line = '' }
        out.push(word.slice(0, n))
        word = word.slice(n)
      }
      const next = line ? line + ' ' + word : word
      if (line && c.measureText(next).width > width) { out.push(line); line = word } else line = next
    }
    out.push(line)
  }
  return out
}

/** A magazine has no bubbles, only captions. What a bubble was is kept for when the look changes back. */
export const shownAs = (kind: Kind, look: Look): Kind => (look === 'magazine' && kind !== 'title' ? 'caption' : kind)

/** The width of the paper, and that of the page the lettering is meant for if it differs. */
type Print = { W: number; look: Look; type?: number }
type Laid = { lines: string[]; font: number; step: number; box: Rect }
/** Measures a bubble. box is what it covers, without the tail. */
export function lay(c: CanvasRenderingContext2D, b: Bubble, [x, y, w, h]: Rect, { W, look, type = W }: Print): Laid {
  const plain = look === 'magazine', kind = shownAs(b.kind, look)
  const font = type * (kind === 'title' ? (plain ? 0.105 : 0.075) : plain ? 0.0185 : kind === 'caption' ? 0.0205 : 0.0215) * (b.size || 1)
  c.font = `${plain && kind !== 'title' ? 400 : 700} ${font}px ${families[look]}`
  const lines = wrap(c, kind === 'shout' || kind === 'title' ? b.text.toUpperCase() : b.text, b.w * w)
  const step = font * (kind === 'title' ? (plain ? 0.95 : 1.05) : plain ? 1.32 : 1.2)
  const tw = Math.max(font, ...lines.map((l) => c.measureText(l).width)), th = lines.length * step
  const [fx, fy, pad] = plain && kind !== 'title' ? [1, 1, 1.3] : kind === 'caption' ? [1, 1, 0.9] : kind === 'title' ? [1, 1, 0.3] : kind === 'shout' ? [1.35, 1.5, 1.4] : [1.18, 1.3, 1.1]
  const bw = tw * fx + font * pad, bh = th * fy + font * pad * 0.8
  // Kept on the page, whatever the panel's size.
  const cx = Math.min(Math.max(x + b.x * w, bw / 2 + 4), W - bw / 2 - 4), cy = Math.max(y + b.y * h, bh / 2 + 4)
  return { lines, font, step, box: [cx - bw / 2, cy - bh / 2, bw, bh] }
}

export function drawBubble(c: CanvasRenderingContext2D, b: Bubble, r: Rect, print: Print) {
  if (!b.text.trim()) return
  const { W, look, type = W } = print
  const plain = look === 'magazine', kind = shownAs(b.kind, look)
  const { lines, font, step, box: [x, y, w, h] } = lay(c, b, r, print)
  const cx = x + w / 2, cy = y + h / 2, line = type * 0.0026
  const tx = r[0] + b.tx * r[2], ty = r[1] + b.ty * r[3]
  c.save()
  c.lineJoin = 'round'
  c.textAlign = 'center'
  c.textBaseline = 'middle'
  if (kind === 'title' && plain) { // a masthead, readable on any picture
    c.fillStyle = '#fff'
    c.shadowColor = 'rgba(0, 0, 0, 0.55)'
    c.shadowBlur = font * 0.25
    lines.forEach((l, i) => c.fillText(l, cx, cy + (i - (lines.length - 1) / 2) * step))
    c.restore()
    return
  }
  if (kind === 'title') {
    c.lineWidth = font * 0.22
    c.strokeStyle = '#111'
    c.fillStyle = '#ffd84d'
    lines.forEach((l, i) => { const ly = cy + (i - (lines.length - 1) / 2) * step; c.strokeText(l, cx, ly); c.fillText(l, cx, ly) })
    c.restore()
    return
  }
  const shape = new Path2D()
  if (kind === 'caption') shape.rect(x, y, w, h)
  else if (kind === 'shout') {
    const n = 22
    for (let i = 0; i <= n * 2; i++) {
      const a = (i / (n * 2)) * 2 * Math.PI, k = i % 2 ? 0.86 : 1.1 + 0.07 * ((i * 7) % 3)
      shape.lineTo(cx + (Math.cos(a) * w * k) / 2, cy + (Math.sin(a) * h * k) / 2)
    }
    shape.closePath()
  } else if (kind === 'thought') {
    const n = Math.max(9, Math.round((w + h) / (font * 2.2)))
    for (let i = 0; i < n; i++) {
      const a = (i / n) * 2 * Math.PI, rad = ((w + h) / n) * 0.62
      const px = cx + Math.cos(a) * (w / 2 - rad * 0.55), py = cy + Math.sin(a) * (h / 2 - rad * 0.55)
      shape.moveTo(px + rad, py)
      shape.arc(px, py, rad, 0, 2 * Math.PI)
    }
    shape.moveTo(cx + w * 0.46, cy)
    shape.ellipse(cx, cy, w * 0.46, h * 0.46, 0, 0, 2 * Math.PI)
  } else shape.ellipse(cx, cy, w / 2, h / 2, 0, 0, 2 * Math.PI)

  // The tail, unless it points into the bubble itself.
  const dx = tx - cx, dy = ty - cy, far = Math.hypot(dx / (w / 2), dy / (h / 2))
  if (kind !== 'caption' && far > 1.05) {
    if (kind === 'thought') {
      for (const [t, k] of [[0.3, 0.42], [0.62, 0.3], [0.9, 0.2]]) {
        const at = 1 / far + (1 - 1 / far) * t, rad = font * k
        shape.moveTo(cx + dx * at + rad, cy + dy * at)
        shape.arc(cx + dx * at, cy + dy * at, rad, 0, 2 * Math.PI)
      }
    } else {
      const len = Math.hypot(dx, dy), half = Math.min(font * 0.75, w / 5)
      const nx = (-dy / len) * half, ny = (dx / len) * half, from = 0.75 / far
      // Clockwise like the bubble, or the part they share would become a hole.
      shape.moveTo(cx + dx * from - nx, cy + dy * from - ny)
      shape.lineTo(tx, ty)
      shape.lineTo(cx + dx * from + nx, cy + dy * from + ny)
      shape.closePath()
    }
  }
  // Outlined first and filled after, so that the parts become one.
  if (!plain) {
    c.strokeStyle = '#111'
    c.lineWidth = line * 2
    c.stroke(shape)
  }
  c.fillStyle = kind === 'caption' && !plain ? '#fff3c4' : '#fff'
  c.fill(shape, 'nonzero')
  c.fillStyle = '#111'
  if (plain) c.textAlign = 'left'
  const left = plain ? x + font * 0.65 : cx
  lines.forEach((l, i) => c.fillText(l, left, cy + (i - (lines.length - 1) / 2) * step + font * 0.04))
  c.restore()
}

/** One panel without its frame and lettering. */
export function drawPanel(c: CanvasRenderingContext2D, p: Panel | undefined, [x, y, w, h]: Rect, im?: CanvasImageSource & { width: number; height: number }) {
  c.save()
  c.beginPath()
  c.rect(x, y, w, h)
  c.fillStyle = '#d9dad7'
  c.fill()
  c.clip()
  if (im && p) {
    const k = Math.max(w / im.width, h / im.height)
    c.imageSmoothingQuality = 'high'
    c.drawImage(im, x - (im.width * k - w) * p.px, y - (im.height * k - h) * p.py, im.width * k, im.height * k)
  }
  c.restore()
}

/** Draws a page as wide as W. Pictures that are missing stay grey. */
export function drawPage(c: CanvasRenderingContext2D, page: Page, W: number, sheet: Sheet, picture: (p: Panel) => CanvasImageSource & { width: number; height: number } | undefined) {
  const { look } = sheet
  const H = Math.round(W * papers[sheet.paper].ratio)
  c.fillStyle = '#fff'
  c.fillRect(0, 0, W, H)
  const places = rects(page, W, sheet)
  places.forEach((r, i) => {
    const [x, y, w, h] = r
    const p = page.panels[i]
    drawPanel(c, p, r, p && picture(p))
    if (look === 'magazine') return
    c.strokeStyle = '#111'
    c.lineWidth = W * 0.0035
    c.strokeRect(x, y, w, h)
  })
  places.forEach((r, i) => page.panels[i]?.bubbles.forEach((b) => drawBubble(c, b, r, { W, look })))
}

/** Lettering from a script, spread so that it reads from the top left, or from the top right. */
export function letter(words: { kind: string; who: string; text: string }[], rtl = false): Bubble[] {
  const spots = [[0.3, 0.14], [0.68, 0.34], [0.34, 0.86]]
  let n = 0
  return words.slice(0, 3).map((w): Bubble => {
    const kind: Kind = w.kind === 'thought' || w.kind === 'shout' || w.kind === 'caption' ? w.kind : 'speech'
    const [x, y] = spots[n++]
    const down = y < 0.5
    const side = (v: number) => (rtl ? 1 - v : v)
    return { id: newID(), kind, who: w.who, text: w.text.trim(), x: side(x), y, w: kind === 'caption' ? 0.5 : 0.42, tx: side(x < 0.5 ? x + 0.12 : x - 0.1), ty: down ? y + 0.3 : y - 0.24, size: 1 }
  })
}

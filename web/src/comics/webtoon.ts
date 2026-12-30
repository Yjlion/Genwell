// All panels under each other, for reading on a phone.
import { drawBubble, drawPanel, layoutOf, rects, type Doc, type Panel, type Rect } from './page'

export const stripWidth = 800
export const pieceHeight = 1280
const pieceBytes = 2_000_000 // the most that Webtoon takes
const between = 44, betweenPages = 130 // pixels
// Lettering as on a page this wide. On a phone, the strip is about half as wide as a page is on a screen.
const type = 1350

export type Placed = { panel: Panel; at: Rect }
/** Where each panel is in the strip, in reading order. */
export function strip(doc: Doc): { placed: Placed[]; height: number } {
  const placed: Placed[] = []
  let y = 0
  for (const page of doc.pages) {
    if (y) y += betweenPages - between
    rects(page, 1000, doc).slice(0, layoutOf(page.layout).rects.length).forEach(([, , w, h], i) => {
      const panel = page.panels[i]
      if (!panel) return
      const high = Math.round(stripWidth * Math.min(1.5, Math.max(0.5, h / w))) // a tall panel would fill several screens
      placed.push({ panel, at: [0, y, stripWidth, high] })
      y += high + between
    })
  }
  return { placed, height: Math.max(0, y - between) }
}

/** Draws the piece of the strip that begins at top. */
export function drawPiece(c: CanvasRenderingContext2D, doc: Doc, placed: Placed[], top: number, height: number, picture: (p: Panel) => CanvasImageSource & { width: number; height: number } | undefined) {
  c.fillStyle = '#fff'
  c.fillRect(0, 0, stripWidth, height)
  c.save()
  c.translate(0, -top)
  for (const { panel, at } of placed) drawPanel(c, panel, at, picture(panel))
  // Bubbles can stand out of their panel, also into the next piece.
  for (const { panel, at } of placed) panel.bubbles.forEach((b) => drawBubble(c, b, at, { W: stripWidth, look: doc.look, type }))
  c.restore()
}
/** Panels that can be seen in a piece, with room for bubbles that stand out. */
export const near = (placed: Placed[], top: number, height: number) => placed.filter(({ at: [, y, , h] }) => y < top + height + 400 && y + h > top - 400)

/** The best JPEG that is not too large. */
export async function piece(canvas: HTMLCanvasElement): Promise<string> {
  for (let q = 0.92; ; q -= 0.12) {
    const url = canvas.toDataURL('image/jpeg', q)
    const data = url.slice(url.indexOf(',') + 1)
    if (data.length * 0.75 <= pieceBytes || q < 0.3) return data
  }
}

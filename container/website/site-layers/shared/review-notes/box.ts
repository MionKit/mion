// Kept apart from target.ts so it loads without the screenshot library.
import type { ReviewNote } from './store'

type Area = NonNullable<ReviewNote['area']>
type Rect = Pick<DOMRect, 'left' | 'top' | 'width' | 'height'>

// A smaller drag is a slip, not a box.
const MIN_SIDE = 8

// Pointer capture keeps reporting past the window edge: a box there would hold no page element.
export const clampToViewport = (x: number, y: number) => ({
  x: Math.min(Math.max(x, 0), document.documentElement.clientWidth),
  y: Math.min(Math.max(y, 0), document.documentElement.clientHeight),
})

export function pageArea(viewportBox: Rect, scrollX: number, scrollY: number): Area | null {
  if (viewportBox.width < MIN_SIDE || viewportBox.height < MIN_SIDE) return null
  const x = Math.round(viewportBox.left + scrollX)
  const y = Math.round(viewportBox.top + scrollY)
  return { x, y, width: Math.round(viewportBox.width), height: Math.round(viewportBox.height) }
}

export const clearQuestion = (count: number) =>
  `Delete all ${count} ${count === 1 ? 'note' : 'notes'} from this browser, on every page? This cannot be undone.`

// The page element under the box's center, never the tool or <html>.
export function elementAt(viewportBox: DOMRect, host: Element): Element {
  const centerX = viewportBox.left + viewportBox.width / 2
  const centerY = viewportBox.top + viewportBox.height / 2
  const root = document.documentElement
  return document.elementsFromPoint(centerX, centerY).find((element) => element !== host && element !== root) ?? document.body
}

export const holds = (rect: DOMRect, viewportBox: DOMRect) =>
  rect.left <= viewportBox.left && rect.top <= viewportBox.top && rect.right >= viewportBox.right && rect.bottom >= viewportBox.bottom

// The smallest page element holding the whole box, climbing from `start`.
export function holderOf(start: Element, viewportBox: DOMRect): Element {
  let node = start
  while (node.parentElement && node.parentElement !== document.documentElement && !holds(node.getBoundingClientRect(), viewportBox)) {
    node = node.parentElement
  }
  return node
}

// A page-long section (a heading's parent is the whole article) keeps only the children one screen around `around`.
// `top`: the viewport y drawn at the picture's top.
export function nearbyOnly(section: Element, around: DOMRect): { filter: (node: Node) => boolean, height: number, top: number } | null {
  const sectionBox = section.getBoundingClientRect()
  if (sectionBox.height <= window.innerHeight * 1.5 || !section.firstElementChild) return null
  const center = (around.top + around.bottom) / 2
  const from = Math.min(around.top, center - window.innerHeight / 2)
  const to = Math.max(around.bottom, center + window.innerHeight / 2)
  const kept = Array.from(section.children).filter((child) => {
    const rect = child.getBoundingClientRect()
    return rect.bottom > from && rect.top < to
  })
  if (!kept.length) return null
  const keep = new Set<Node>(kept)
  const offset = section.firstElementChild.getBoundingClientRect().top - sectionBox.top
  const top = (kept[0] as Element).getBoundingClientRect().top - offset
  const height = (kept.at(-1) as Element).getBoundingClientRect().bottom - top + 24
  return { filter: (node) => node.parentNode !== section || !(node instanceof Element) || keep.has(node), height, top }
}

// The drawn box on the picture, in canvas pixels: `left` / `top` are the viewport point drawn at the picture's corner.
export const outlineRect = (viewportBox: Rect, left: number, top: number, scale: number): [number, number, number, number] => [
  (viewportBox.left - left) * scale,
  (viewportBox.top - top) * scale,
  viewportBox.width * scale,
  viewportBox.height * scale,
]

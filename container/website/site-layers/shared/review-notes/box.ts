// Kept apart from target.ts so it loads without the screenshot library.
import type { ReviewNote } from './store'

type Area = NonNullable<ReviewNote['area']>
type Rect = Pick<DOMRect, 'left' | 'top' | 'width' | 'height'>
type Edges = Pick<DOMRect, 'left' | 'top' | 'right' | 'bottom'>
type Corner = Pick<DOMRect, 'left' | 'top'>
type View = Pick<Window, 'scrollX' | 'scrollY' | 'getComputedStyle'>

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

const holds = (rect: DOMRect, viewportBox: DOMRect) =>
  rect.left <= viewportBox.left && rect.top <= viewportBox.top && rect.right >= viewportBox.right && rect.bottom >= viewportBox.bottom

export function holderOf(start: Element, viewportBox: DOMRect): Element {
  let node = start
  while (node.parentElement && node.parentElement !== document.documentElement && !holds(node.getBoundingClientRect(), viewportBox)) {
    node = node.parentElement
  }
  return node
}

// Room kept around a drawn box in its picture.
export const BOX_PADDING = 32

export const padded = (box: Edges, by: number) => new DOMRect(box.left - by, box.top - by, box.right - box.left + 2 * by, box.bottom - box.top + 2 * by)

// The part of `root` the picture shows, in viewport pixels: a drawn box with some room around it,
// or a picked element across the root's width with about one screen around it (1.5 screens at most).
export function captureRegion(rootBox: Edges, around: Edges, drawn: boolean): DOMRect {
  let { left, top, right, bottom } = drawn
    ? padded(around, BOX_PADDING)
    : { left: rootBox.left, right: rootBox.right, top: around.top, bottom: around.bottom }
  if (!drawn) {
    const center = (top + bottom) / 2
    top = Math.min(top, center - window.innerHeight / 2)
    bottom = Math.min(Math.max(bottom, center + window.innerHeight / 2), top + window.innerHeight * 1.5)
  }
  left = Math.max(left, rootBox.left)
  top = Math.max(top, rootBox.top)
  right = Math.min(right, rootBox.right)
  bottom = Math.min(bottom, rootBox.bottom)
  return new DOMRect(left, top, Math.max(right - left, 1), Math.max(bottom - top, 1))
}

const SVG = 'http://www.w3.org/2000/svg'

// Screenshot filter: what a hidden element or a box outside `region` holds is never cloned. The element itself
// stays, sized as on the page, so the layout holds. An inline element stays whole (emptied, it would reflow its line),
// unless nothing before it can move: it starts below the region, or it sits above it in a code block, holding no line end.
// `region` is in `view`'s viewport pixels as scrolled now: a scroll while the screenshot runs moves nothing.
export function insideOnly(region: Edges, view: View): (node: Node) => boolean {
  const scroll = { x: view.scrollX, y: view.scrollY }
  const emptied = new WeakMap<Element, boolean>()
  const box = (element: Element) => {
    const rect = element.getBoundingClientRect()
    const dx = view.scrollX - scroll.x
    const dy = view.scrollY - scroll.y
    return { left: rect.left + dx, right: rect.right + dx, top: rect.top + dy, bottom: rect.bottom + dy }
  }
  const empties = (element: Element): boolean => {
    let empty = emptied.get(element)
    if (empty !== undefined) return empty
    const { display } = view.getComputedStyle(element)
    if (display === 'none') empty = true
    else if (display === 'contents' || isInline(element, display)) empty = false
    else {
      const rect = box(element)
      empty = rect.bottom < region.top || rect.top > region.bottom || rect.right < region.left || rect.left > region.right
    }
    emptied.set(element, empty)
    return empty
  }
  const dropped = (element: Element): boolean => {
    const style = view.getComputedStyle(element)
    if (!isInline(element, style.display)) return false
    const rect = box(element)
    return rect.top > region.bottom || (style.whiteSpace === 'pre' && rect.bottom < region.top && !element.textContent?.includes('\n'))
  }
  return (node) => !(node.parentElement && empties(node.parentElement)) && !(node instanceof Element && dropped(node))
}
const isInline = (element: Element, display: string) => display === 'inline' && element.namespaceURI !== SVG

// The part of an iframe's view inside `region`: `at` in canvas pixels from the picture's corner, `inner` in the
// iframe's own viewport pixels. `view`: the iframe's content box in viewport pixels. Null when it shows nothing there.
export function frameRegion(view: Edges, region: Edges, scale: number): { at: { x: number, y: number }, inner: DOMRect } | null {
  const left = Math.max(view.left, region.left)
  const top = Math.max(view.top, region.top)
  const right = Math.min(view.right, region.right)
  const bottom = Math.min(view.bottom, region.bottom)
  if (right - left < 1 || bottom - top < 1) return null
  return {
    at: { x: (left - region.left) * scale, y: (top - region.top) * scale },
    inner: new DOMRect(left - view.left, top - view.top, right - left, bottom - top),
  }
}

// Where the cloned root goes so the picture starts at the region's corner. `anchorInClone`: the anchor's offset
// from the clone's corner as laid out: an emptied box loses the margins its children collapsed through it.
export function rootShift(rootBox: Corner, region: Corner, anchor: Corner, anchorInClone: Corner | null): { x: number, y: number } {
  const drift = anchorInClone
    ? { x: anchorInClone.left - (anchor.left - rootBox.left), y: anchorInClone.top - (anchor.top - rootBox.top) }
    : { x: 0, y: 0 }
  return { x: rootBox.left - region.left - drift.x, y: rootBox.top - region.top - drift.y }
}

// Resolves once what changed is on screen: the screenshot holds the page busy, a spinner shown after it is useless.
export const afterPaint = () => new Promise<void>((resolve) => requestAnimationFrame(() => setTimeout(resolve, 0)))

// In canvas pixels; `left` / `top`: the viewport point drawn at the picture's corner.
export const outlineRect = (viewportBox: Rect, left: number, top: number, scale: number): [number, number, number, number] => [
  (viewportBox.left - left) * scale,
  (viewportBox.top - top) * scale,
  viewportBox.width * scale,
  viewportBox.height * scale,
]

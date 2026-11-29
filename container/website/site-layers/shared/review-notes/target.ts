import { domToCanvas } from 'modern-screenshot'

export function cssSelector(element: Element): string {
  const parts: string[] = []
  let node: Element | null = element
  while (node && node !== document.documentElement) {
    const id = node.id && CSS.escape(node.id)
    if (id && document.querySelectorAll(`#${id}`).length === 1) {
      parts.unshift(`#${id}`)
      break
    }
    const tag = node.tagName.toLowerCase()
    const siblings: Element[] = node.parentElement ? Array.from(node.parentElement.children) : []
    const sameTag = siblings.filter((sibling) => sibling.tagName === node!.tagName)
    parts.unshift(sameTag.length > 1 ? `${tag}:nth-of-type(${sameTag.indexOf(node) + 1})` : tag)
    node = node.parentElement
  }
  return parts.join(' > ')
}

// Screenshot area: tall enough to read, never past a screen and a half.
function sectionFor(element: Element): HTMLElement {
  const minHeight = Math.min(360, window.innerHeight * 0.5)
  const maxHeight = window.innerHeight * 1.5
  let node = element as HTMLElement
  const climb = (from: HTMLElement) => from.parentElement && from.parentElement !== document.body ? from.parentElement : null
  const first = climb(node)
  if (first) node = first
  for (let next = climb(node); next && node.getBoundingClientRect().height < minHeight; next = climb(node)) {
    if (next.getBoundingClientRect().height > maxHeight) break
    node = next
  }
  return node
}

// A page-long section (a heading's parent is the whole article) keeps only the children one screen around the target.
// `top`: the viewport y drawn at the picture's top.
function nearbyOnly(section: Element, target: DOMRect): { filter: (node: Node) => boolean, height: number, top: number } | null {
  const box = section.getBoundingClientRect()
  if (box.height <= window.innerHeight * 1.5 || !section.firstElementChild) return null
  const center = (target.top + target.bottom) / 2
  const from = Math.min(target.top, center - window.innerHeight / 2)
  const to = Math.max(target.bottom, center + window.innerHeight / 2)
  const kept = Array.from(section.children).filter((child) => {
    const rect = child.getBoundingClientRect()
    return rect.bottom > from && rect.top < to
  })
  if (!kept.length) return null
  const keep = new Set<Node>(kept)
  const offset = section.firstElementChild.getBoundingClientRect().top - box.top
  const height = offset + kept.at(-1)!.getBoundingClientRect().bottom - kept[0]!.getBoundingClientRect().top + 24
  const top = kept[0]!.getBoundingClientRect().top - offset
  return { filter: (node) => node.parentNode !== section || !(node instanceof Element) || keep.has(node), height, top }
}

function backgroundOf(element: Element): string {
  for (let node: Element | null = element; node; node = node.parentElement) {
    const color = getComputedStyle(node).backgroundColor
    if (color && color !== 'transparent' && !/rgba\(.*,\s*0\)$/.test(color)) return color
  }
  return '#ffffff'
}

// The smallest page element holding the whole drawn box.
export function elementForArea(area: DOMRect, host: Element): Element {
  const atCenter = document.elementsFromPoint(area.left + area.width / 2, area.top + area.height / 2).find((element) => element !== host)
  let node: Element = atCenter ?? document.body
  const holds = (rect: DOMRect) =>
    rect.left <= area.left && rect.top <= area.top && rect.right >= area.right && rect.bottom >= area.bottom
  while (node.parentElement && node.parentElement !== document.documentElement && !holds(node.getBoundingClientRect())) node = node.parentElement
  return node
}

// `area` (viewport pixels): a drawn box, outlined on the picture instead of on the element.
export async function captureSection(element: Element, area?: DOMRect): Promise<Blob | null> {
  const target = element as HTMLElement
  const section = sectionFor(element)
  const saved = { outline: target.style.outline, outlineOffset: target.style.outlineOffset }
  if (!area) {
    target.style.outline = '3px dotted #ef4444'
    target.style.outlineOffset = '-3px'
  }
  try {
    const scale = Math.min(window.devicePixelRatio || 1, 2)
    const box = section.getBoundingClientRect()
    const nearby = nearbyOnly(section, area ?? element.getBoundingClientRect())
    const canvas = await domToCanvas(section, { scale, backgroundColor: backgroundOf(section), timeout: 15000, ...nearby })
    if (area) outlineArea(canvas, scale, area, box.left, nearby?.top ?? box.top)
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  } catch (error) {
    console.warn('review notes: screenshot failed', error)
    return null
  } finally {
    target.style.outline = saved.outline
    target.style.outlineOffset = saved.outlineOffset
  }
}

function outlineArea(canvas: HTMLCanvasElement, scale: number, area: DOMRect, left: number, top: number): void {
  const context = canvas.getContext('2d')
  if (!context) return
  context.strokeStyle = '#ef4444'
  context.lineWidth = 3 * scale
  context.setLineDash([3 * scale, 3 * scale])
  context.strokeRect((area.left - left) * scale, (area.top - top) * scale, area.width * scale, area.height * scale)
}

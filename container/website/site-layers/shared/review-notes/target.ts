// What a note records about the picked element, and the picture of the page section around it.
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

export const elementText = (element: Element): string =>
  ((element as HTMLElement).innerText ?? element.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 300)

// The last h1-h3 at or before the element, so a note reads "under heading X".
export function nearestHeading(element: Element): string {
  let found = ''
  for (const heading of Array.from(document.querySelectorAll('h1, h2, h3'))) {
    const before = heading === element || heading.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING
    if (!before) break
    found = elementText(heading)
  }
  return found
}

// At least one level up, then up until the box is a readable chunk of page, but never past a screen and a half.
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

// A section can still be page-long (a heading's parent is the whole article): keep one screen around the element.
function cropAround(canvas: HTMLCanvasElement, section: Element, element: Element, scale: number): HTMLCanvasElement {
  const box = section.getBoundingClientRect()
  const target = element.getBoundingClientRect()
  const pad = 120
  const height = Math.max(window.innerHeight, target.height + 2 * pad)
  if (box.height <= height) return canvas
  const top = Math.min(Math.max(target.top - box.top - pad, 0), box.height - height)
  const out = document.createElement('canvas')
  out.width = canvas.width
  out.height = Math.round(height * scale)
  out.getContext('2d')!.drawImage(canvas, 0, Math.round(top * scale), canvas.width, out.height, 0, 0, out.width, out.height)
  return out
}

function backgroundOf(element: Element): string {
  for (let node: Element | null = element; node; node = node.parentElement) {
    const color = getComputedStyle(node).backgroundColor
    if (color && color !== 'transparent' && !/rgba\(.*,\s*0\)$/.test(color)) return color
  }
  return '#ffffff'
}

export async function captureSection(element: Element, skip: Node): Promise<Blob | null> {
  const target = element as HTMLElement
  const section = sectionFor(element)
  const saved = { outline: target.style.outline, outlineOffset: target.style.outlineOffset }
  target.style.outline = '3px solid #ef4444'
  target.style.outlineOffset = '-3px'
  try {
    const scale = Math.min(window.devicePixelRatio || 1, 2)
    const canvas = await domToCanvas(section, {
      scale,
      backgroundColor: backgroundOf(section),
      filter: (node) => node !== skip,
      timeout: 15000,
    })
    const cropped = cropAround(canvas, section, element, scale)
    return await new Promise<Blob | null>((resolve) => cropped.toBlob(resolve, 'image/png'))
  } catch (error) {
    console.warn('review notes: screenshot failed', error)
    return null
  } finally {
    target.style.outline = saved.outline
    target.style.outlineOffset = saved.outlineOffset
  }
}

import { domToCanvas } from 'modern-screenshot'
import { holds, nearbyOnly, outlineRect } from './box'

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

// Screenshot area: tall enough to read and holding the drawn box, never past a screen and a half.
function sectionFor(element: Element, viewportBox?: DOMRect): HTMLElement {
  const minHeight = Math.min(360, window.innerHeight * 0.5)
  const maxHeight = window.innerHeight * 1.5
  let node = element as HTMLElement
  const climb = (from: HTMLElement) => from !== document.body && from.parentElement && from.parentElement !== document.body ? from.parentElement : null
  const first = climb(node)
  if (first) node = first
  const tooSmall = (rect: DOMRect) => rect.height < minHeight || (!!viewportBox && !holds(rect, viewportBox))
  for (let next = climb(node); next && tooSmall(node.getBoundingClientRect()); next = climb(node)) {
    if (next.getBoundingClientRect().height > maxHeight) break
    node = next
  }
  return node
}

function backgroundOf(element: Element): string {
  for (let node: Element | null = element; node; node = node.parentElement) {
    const color = getComputedStyle(node).backgroundColor
    if (color && color !== 'transparent' && !/rgba\(.*,\s*0\)$/.test(color)) return color
  }
  return '#ffffff'
}

// `viewportBox`: a drawn box, outlined on the picture instead of on the element, which is then the one under its center.
export async function captureSection(element: Element, viewportBox?: DOMRect): Promise<Blob | null> {
  const target = element as HTMLElement
  const section = sectionFor(element, viewportBox)
  const saved = { outline: target.style.outline, outlineOffset: target.style.outlineOffset }
  if (!viewportBox) {
    target.style.outline = '3px dotted #ef4444'
    target.style.outlineOffset = '-3px'
  }
  try {
    const scale = Math.min(window.devicePixelRatio || 1, 2)
    const sectionBox = section.getBoundingClientRect()
    const nearby = nearbyOnly(section, viewportBox ?? element.getBoundingClientRect())
    const canvas = await domToCanvas(section, {
      scale,
      backgroundColor: backgroundOf(section),
      timeout: 15000,
      ...(nearby && { filter: nearby.filter, height: nearby.height }),
    })
    const context = viewportBox && canvas.getContext('2d')
    if (viewportBox && context) {
      context.strokeStyle = '#ef4444'
      context.lineWidth = 3 * scale
      context.setLineDash([3 * scale, 3 * scale])
      context.strokeRect(...outlineRect(viewportBox, sectionBox.left, nearby?.top ?? sectionBox.top, scale))
    }
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  } catch (error) {
    console.warn('review notes: screenshot failed', error)
    return null
  } finally {
    target.style.outline = saved.outline
    target.style.outlineOffset = saved.outlineOffset
  }
}

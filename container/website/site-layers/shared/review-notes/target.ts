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

export function nearestHeading(element: Element): string {
  let found = ''
  for (const heading of Array.from(document.querySelectorAll('h1, h2, h3'))) {
    const before = heading === element || heading.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING
    if (!before) break
    found = elementText(heading)
  }
  return found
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

// A page-long section (a heading's parent is the whole article) keeps only the children one screen around the element.
function nearbyOnly(section: Element, element: Element): { filter: (node: Node) => boolean, height: number } | null {
  const box = section.getBoundingClientRect()
  if (box.height <= window.innerHeight * 1.5 || !section.firstElementChild) return null
  const target = element.getBoundingClientRect()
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
  return { filter: (node) => node.parentNode !== section || !(node instanceof Element) || keep.has(node), height }
}

function backgroundOf(element: Element): string {
  for (let node: Element | null = element; node; node = node.parentElement) {
    const color = getComputedStyle(node).backgroundColor
    if (color && color !== 'transparent' && !/rgba\(.*,\s*0\)$/.test(color)) return color
  }
  return '#ffffff'
}

export async function captureSection(element: Element): Promise<Blob | null> {
  const target = element as HTMLElement
  const section = sectionFor(element)
  const saved = { outline: target.style.outline, outlineOffset: target.style.outlineOffset }
  target.style.outline = '3px dotted #ef4444'
  target.style.outlineOffset = '-3px'
  try {
    const canvas = await domToCanvas(section, {
      scale: Math.min(window.devicePixelRatio || 1, 2),
      backgroundColor: backgroundOf(section),
      timeout: 15000,
      ...nearbyOnly(section, element),
    })
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  } catch (error) {
    console.warn('review notes: screenshot failed', error)
    return null
  } finally {
    target.style.outline = saved.outline
    target.style.outlineOffset = saved.outlineOffset
  }
}

// Kept apart from target.ts so it loads without the screenshot library.
const clean = (text: string, max: number): string => text.replace(/\s+/g, ' ').trim().slice(0, max).trim()

export const elementText = (element: Element): string =>
  clean((element as HTMLElement).innerText ?? element.textContent ?? '', 300)

// What a screen reader reads: a sliding title's other slides are aria-hidden, so only the shown one is kept.
function readableText(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? ''
  if (node.nodeType !== Node.ELEMENT_NODE) return ''
  const element = node as Element
  if (element.getAttribute('aria-hidden') === 'true' || element.hasAttribute('hidden')) return ''
  const text = Array.from(element.childNodes, readableText).join('')
  return getComputedStyle(element).display.startsWith('inline') ? text : ` ${text} `
}

export function nearestHeading(element: Element): string {
  let found: Element | null = null
  for (const heading of Array.from(document.querySelectorAll('h1, h2, h3'))) {
    const before = heading === element || heading.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING
    if (!before) break
    found = heading
  }
  return found ? clean(readableText(found), 120) : ''
}

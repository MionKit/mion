// Kept apart from target.ts so it loads without the screenshot library.
const clean = (text: string, max: number): string => text.replace(/\s+/g, ' ').trim().slice(0, max).trim()

// What a screen reader reads: a sliding title's later slides are aria-hidden, so only its first one is kept.
function readableText(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? ''
  if (node.nodeType !== Node.ELEMENT_NODE) return ''
  const element = node as Element
  if (element.getAttribute('aria-hidden') === 'true' || element.hasAttribute('hidden')) return ''
  const display = getComputedStyle(element).display
  if (display === 'none') return ''
  const text = Array.from(element.childNodes, readableText).join('')
  return display.startsWith('inline') ? text : ` ${text} `
}

export const elementText = (element: Element): string => clean(readableText(element), 300)

export function nearestHeading(element: Element): string {
  let found: Element | null = null
  for (const heading of Array.from(document.querySelectorAll('h1, h2, h3'))) {
    // A section's own heading is inside it: that one, not the one before.
    if (element.contains(heading)) return clean(readableText(heading), 120)
    if (!(heading.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING)) break
    found = heading
  }
  return found ? clean(readableText(found), 120) : ''
}

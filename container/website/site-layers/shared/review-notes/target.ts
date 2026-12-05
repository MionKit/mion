import { createContext, destroyContext, domToCanvas } from 'modern-screenshot'
import { BOX_PADDING, captureRegion, frameRegion, holderOf, insideOnly, outlineRect, padded, rootShift } from './box'

type Context = Awaited<ReturnType<typeof createContext>>

const ANCHOR = 'data-review-notes-anchor'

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

// Screenshot root for a picked element: tall enough to read, never past a screen and a half.
function sectionFor(element: Element): HTMLElement {
  const minHeight = Math.min(360, window.innerHeight * 0.5)
  const maxHeight = window.innerHeight * 1.5
  let node = element as HTMLElement
  const climb = (from: HTMLElement) => from !== document.body && from.parentElement && from.parentElement !== document.body ? from.parentElement : null
  const first = climb(node)
  if (first) node = first
  for (let next = climb(node); next && node.getBoundingClientRect().height < minHeight; next = climb(node)) {
    if (next.getBoundingClientRect().height > maxHeight) break
    node = next
  }
  return node
}

function backgroundOf(element: Element): string {
  for (let node: Element | null = element; node; node = node.parentElement) {
    const color = node.ownerDocument.defaultView!.getComputedStyle(node).backgroundColor
    if (color && color !== 'transparent' && !/rgba\(.*,\s*0\)$/.test(color)) return color
  }
  return '#ffffff'
}

// The library makes its style sandbox on first use and fills it while it loads: a yield would let the load wipe it.
async function loadedSandbox(): Promise<HTMLIFrameElement> {
  const sandbox = document.createElement('iframe')
  sandbox.width = sandbox.height = '0'
  Object.assign(sandbox.style, { visibility: 'hidden', position: 'fixed' })
  const loaded = new Promise((resolve) => sandbox.addEventListener('load', resolve, { once: true }))
  sandbox.srcdoc = '<!DOCTYPE html><meta charset="UTF-8"><title></title><body>'
  document.body.append(sandbox)
  await loaded
  return sandbox
}

// Hands the page back to the browser every few ms while the screenshot clones it, so it never freezes.
function yielder(): () => Promise<void> {
  let since = performance.now()
  return async () => {
    if (performance.now() - since < 25) return
    await new Promise((resolve) => setTimeout(resolve, 0))
    since = performance.now()
  }
}

// Draws `region` (viewport pixels of `root`'s page) of `root`. `anchorBox`: where the page has the anchor, if any.
async function paint(root: HTMLElement, region: DOMRect, scale: number, anchorBox: DOMRect): Promise<HTMLCanvasElement> {
  const view = root.ownerDocument.defaultView!
  const rootBox = root.getBoundingClientRect()
  const inside = insideOnly(region, view)
  let context: Context | undefined
  let sandbox: HTMLIFrameElement | undefined
  try {
    sandbox = await loadedSandbox()
    context = await createContext(root, {
      scale,
      backgroundColor: backgroundOf(root),
      timeout: 15000,
      maximumCanvasSize: 8192,
      font: { preferredFormat: 'woff2' },
      // With <body> as root: never the tool itself, nor the sandbox (its <html> inside the picture paints nothing).
      // An iframe's page stays out: the library lays it inline, unclipped and unscrolled; `addFrames` draws it.
      filter: (node) =>
        node !== sandbox && (node as Element).id !== 'mion-review-notes' && node.ownerDocument === root.ownerDocument && inside(node),
      onCloneEachNode: yielder(),
      // Draw only the region: the root moves by `rootShift`, the svg and canvas take the region's size.
      // Measured once fonts are embedded, with the picture's styles: other fonts would wrap text differently.
      onEmbedNode: async (clone) => {
        const cloned = clone as HTMLElement
        const anchor = cloned.querySelector(`[${ANCHOR}]`)
        const sandboxDocument = sandbox?.contentDocument
        let anchorInClone = null
        if (anchor && sandboxDocument) {
          const styles = context!.svgStyleElement?.cloneNode(true) as HTMLStyleElement | undefined
          if (styles) sandboxDocument.head.append(styles)
          // A wrapper, as in the picture: a first child's top margin pushes the root down there too.
          const wrapper = sandboxDocument.createElement('div')
          wrapper.style.display = 'flow-root'
          wrapper.append(cloned)
          sandboxDocument.body.append(wrapper)
          wrapper.getBoundingClientRect()
          await sandboxDocument.fonts.ready
          const at = anchor.getBoundingClientRect()
          const from = wrapper.getBoundingClientRect()
          anchorInClone = { left: at.left - from.left, top: at.top - from.top }
          wrapper.remove()
          cloned.remove()
          styles?.remove()
        }
        const { x, y } = rootShift(rootBox, region, anchorBox, anchorInClone)
        // A transform, not margins: a negative top margin would merge with the first child's.
        cloned.style.transform = `translate(${x}px, ${y}px) ${cloned.style.transform === 'none' ? '' : cloned.style.transform}`.trim()
        cloned.style.transformOrigin = '0 0'
      },
      onCreateForeignObjectSvg: (svg) => {
        svg.setAttribute('width', String(region.width))
        svg.setAttribute('height', String(region.height))
        svg.setAttribute('viewBox', `0 0 ${region.width} ${region.height}`)
        context!.width = region.width
        context!.height = region.height
      },
    })
    context.sandbox = sandbox
    const canvas = await domToCanvas(context)
    await addFrames(canvas, root.ownerDocument, region, scale)
    return canvas
  } finally {
    if (context) destroyContext(context)
    else sandbox?.remove()
  }
}

// Draws each same-site iframe's visible part over its spot; another site's page cannot be read and stays blank.
async function addFrames(canvas: HTMLCanvasElement, page: Document, region: DOMRect, scale: number): Promise<void> {
  const context2d = canvas.getContext('2d')
  for (const frame of Array.from(page.querySelectorAll('iframe'))) {
    const body = frame.contentDocument?.body
    if (!body || !context2d) continue
    const rect = frame.getBoundingClientRect()
    const style = page.defaultView!.getComputedStyle(frame)
    const left = rect.left + frame.clientLeft + parseFloat(style.paddingLeft)
    const top = rect.top + frame.clientTop + parseFloat(style.paddingTop)
    const width = frame.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)
    const height = frame.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom)
    const part = frameRegion({ left, top, right: left + width, bottom: top + height }, region, scale)
    if (!part) continue
    const picture = await paint(body, part.inner, scale, body.getBoundingClientRect())
    context2d.drawImage(picture, part.at.x, part.at.y)
  }
}

// `viewportBox`: a drawn box in viewport pixels; `element` is then the one under its center.
// The picture holds only the region around the element or box; nothing outside it is cloned.
export async function captureSection(element: Element, viewportBox?: DOMRect): Promise<Blob | null> {
  const target = element as HTMLElement
  const root = viewportBox ? holderOf(element, padded(viewportBox, BOX_PADDING)) : sectionFor(element)
  const anchorBox = element.getBoundingClientRect()
  const region = captureRegion(root.getBoundingClientRect(), viewportBox ?? anchorBox, !!viewportBox)
  const saved = { outline: target.style.outline, outlineOffset: target.style.outlineOffset }
  target.setAttribute(ANCHOR, '')
  if (!viewportBox) {
    target.style.outline = '3px dotted #ef4444'
    target.style.outlineOffset = '-3px'
  }
  const scale = Math.min(window.devicePixelRatio || 1, 2)
  try {
    const canvas = await paint(root as HTMLElement, region, scale, anchorBox)
    const context2d = canvas.getContext('2d')
    // A picked iframe's own page covers its inset outline: drawn again on top.
    const outlined = viewportBox ?? (target instanceof HTMLIFrameElement ? anchorBox : null)
    if (outlined && context2d) {
      context2d.strokeStyle = '#ef4444'
      context2d.lineWidth = 3 * scale
      context2d.setLineDash([3 * scale, 3 * scale])
      const inset = viewportBox ? 0 : 1.5
      const [x, y, w, h] = outlineRect(outlined, region.left, region.top, scale)
      context2d.strokeRect(x + inset * scale, y + inset * scale, w - 2 * inset * scale, h - 2 * inset * scale)
    }
    return await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  } catch (error) {
    console.warn('review notes: screenshot failed', error)
    return null
  } finally {
    target.removeAttribute(ANCHOR)
    target.style.outline = saved.outline
    target.style.outlineOffset = saved.outlineOffset
  }
}

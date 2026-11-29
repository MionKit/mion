// Plain DOM in a shadow root, so the site's styles and the tool's never mix.
import { clampToViewport, clearQuestion, elementAt, holderOf, pageArea } from './box'
import { notesMarkdown } from './markdown'
import { addNote, allNotes, deleteAllNotes, deleteNote, type ReviewNote } from './store'
import { captureSection, cssSelector } from './target'
import { elementText, nearestHeading } from './text'
import { zip, type ZipEntry } from './zip'

const RED = '#ef4444'

const STYLE = `
:host { all: initial; }
* { box-sizing: border-box; font: 13px/1.4 system-ui, sans-serif; }
.fab { position: fixed; left: 16px; bottom: 16px; z-index: 2147483000; padding: 8px 14px; border-radius: 999px;
  border: 0; background: ${RED}; color: #fff; font-weight: 600; cursor: pointer; box-shadow: 0 4px 14px #0006; }
.panel, .dialog, .banner, .busy > div { position: fixed; z-index: 2147483001; background: #18181b; color: #f4f4f5;
  border: 1px solid #3f3f46; border-radius: 10px; box-shadow: 0 10px 30px #0008; }
.panel { left: 16px; bottom: 60px; width: 320px; max-height: 60vh; overflow: auto; padding: 12px; }
.dialog { left: 50%; top: 50%; transform: translate(-50%, -50%); width: min(480px, calc(100vw - 32px)); padding: 14px; }
.banner { left: 50%; top: 12px; transform: translateX(-50%); padding: 8px 14px; }
.row { display: flex; gap: 8px; margin-top: 10px; }
button.action { flex: 1; padding: 7px 10px; border-radius: 6px; border: 1px solid #52525b; background: #27272a;
  color: inherit; cursor: pointer; }
button.action.primary { background: ${RED}; border-color: ${RED}; color: #fff; }
button.action.danger { border-color: ${RED}; color: ${RED}; }
button.action:disabled { opacity: .5; cursor: default; }
ul { list-style: none; margin: 10px 0 0; padding: 0; }
li { display: flex; gap: 8px; align-items: flex-start; padding: 6px 0; border-top: 1px solid #3f3f46; }
li span { flex: 1; overflow-wrap: anywhere; }
li button { border: 0; background: none; color: #a1a1aa; cursor: pointer; font-size: 15px; }
.muted { color: #a1a1aa; font-size: 12px; overflow-wrap: anywhere; }
textarea { width: 100%; min-height: 110px; margin-top: 10px; padding: 8px; border-radius: 6px; border: 1px solid #52525b;
  background: #09090b; color: inherit; resize: vertical; }
.box { position: fixed; z-index: 2147482999; pointer-events: none; border: 2px dotted ${RED}; border-radius: 3px; }
.box.saved { opacity: .6; }
.draw { position: fixed; inset: 0; z-index: 2147482998; cursor: crosshair; touch-action: none; }
.busy { position: fixed; inset: 0; z-index: 2147483002; display: flex; align-items: center; justify-content: center;
  background: #0006; cursor: progress; }
.busy > div { position: static; display: flex; gap: 10px; align-items: center; padding: 10px 16px; }
.spinner { width: 16px; height: 16px; border-radius: 50%; border: 2px solid #52525b; border-top-color: ${RED};
  animation: spin .8s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
[hidden] { display: none !important; }
`

const escape = (value: string) =>
  value.replace(/[&<>"]/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[char]!)

const samePage = (note: ReviewNote) => new URL(note.url).pathname === location.pathname

type Area = NonNullable<ReviewNote['area']>
const toViewport = (area: Area) => new DOMRect(area.x - scrollX, area.y - scrollY, area.width, area.height)
const noteRect = (note: ReviewNote) => (note.area ? toViewport(note.area) : document.querySelector(note.selector)?.getBoundingClientRect())

function placeBox(box: HTMLElement, rect: DOMRect | undefined): void {
  box.hidden = !rect || (rect.width === 0 && rect.height === 0)
  if (!rect) return
  Object.assign(box.style, { left: `${rect.left - 2}px`, top: `${rect.top - 2}px`, width: `${rect.width + 4}px`, height: `${rect.height + 4}px` })
}

function saveFile(blob: Blob, name: string): void {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 10_000)
}

async function exportZip(notes: ReviewNote[]): Promise<Blob> {
  const encoder = new TextEncoder()
  const entries: ZipEntry[] = []
  const images: (string | null)[] = []
  for (const [i, note] of notes.entries()) {
    const name = note.screenshot ? `images/note-${String(i + 1).padStart(3, '0')}.png` : null
    if (note.screenshot && name) entries.push({ name, data: new Uint8Array(await note.screenshot.arrayBuffer()) })
    images.push(name)
  }
  const json = notes.map(({ screenshot: _, ...note }, i) => ({ ...note, screenshot: images[i] }))
  entries.unshift(
    { name: 'notes.md', data: encoder.encode(notesMarkdown(notes, images)) },
    { name: 'notes.json', data: encoder.encode(JSON.stringify(json, null, 2)) },
  )
  return zip(entries)
}

export function mountReviewNotes(): { refresh: () => void } {
  const host = document.createElement('div')
  host.id = 'mion-review-notes'
  const root = host.attachShadow({ mode: 'open' })
  root.innerHTML = `
    <style>${STYLE}</style>
    <button class="fab" type="button">Notes</button>
    <div class="panel" hidden>
      <div class="row" style="margin-top:0">
        <button class="action primary" data-act="add" type="button">Add note</button>
        <button class="action" data-act="draw" type="button">Draw box</button>
      </div>
      <div class="row">
        <button class="action" data-act="download" type="button">Download</button>
        <button class="action danger" data-act="clear" type="button" hidden>Delete all</button>
      </div>
      <ul></ul>
      <div class="muted others"></div>
    </div>
    <div class="banner" hidden></div>
    <div class="draw" hidden></div>
    <div class="dialog editor" hidden>
      <div class="muted target"></div>
      <textarea placeholder="What should change here?"></textarea>
      <div class="row">
        <button class="action" data-act="cancel" type="button">Cancel</button>
        <button class="action primary" data-act="save" type="button">Save note</button>
      </div>
    </div>
    <div class="dialog confirm" hidden>
      <div class="question"></div>
      <div class="row">
        <button class="action" data-act="keep" type="button">Cancel</button>
        <button class="action primary" data-act="clear-confirmed" type="button">Delete all</button>
      </div>
    </div>
    <div class="busy" hidden><div><span class="spinner"></span><span class="busy-label"></span></div></div>
    <div class="box pick" hidden></div>
    <div class="marks"></div>
  `
  document.body.append(host)

  const query = <T extends Element>(selector: string) => root.querySelector(selector) as T
  const fab = query<HTMLButtonElement>('.fab')
  const panel = query<HTMLElement>('.panel')
  const list = query<HTMLUListElement>('ul')
  const others = query<HTMLElement>('.others')
  const banner = query<HTMLElement>('.banner')
  const drawLayer = query<HTMLElement>('.draw')
  const editor = query<HTMLElement>('.editor')
  const confirmDialog = query<HTMLElement>('.confirm')
  const question = query<HTMLElement>('.question')
  const clearButton = query<HTMLButtonElement>('[data-act="clear"]')
  const busy = query<HTMLElement>('.busy')
  const busyLabel = query<HTMLElement>('.busy-label')
  const editorTarget = query<HTMLElement>('.target')
  const textarea = query<HTMLTextAreaElement>('textarea')
  const saveButton = query<HTMLButtonElement>('[data-act="save"]')
  const pickBox = query<HTMLElement>('.pick')
  const marks = query<HTMLElement>('.marks')

  let notes: ReviewNote[] = []
  let picked: Element | null = null
  let pickedArea: Area | null = null
  let hovered: Element | null = null
  let drawStart: { x: number, y: number } | null = null
  let drawn: DOMRect | null = null
  let marked: ReviewNote[] = []

  // Events from inside the tool arrive retargeted to its host.
  const pageElement = (event: Event): Element | null => {
    const target = event.target
    return target instanceof Element && target !== host && target !== document.documentElement && target !== document.body ? target : null
  }

  function redraw(): void {
    placeBox(pickBox, drawn ?? (pickedArea ? toViewport(pickedArea) : (picked ?? hovered)?.getBoundingClientRect()))
    const boxes = Array.from(marks.children) as HTMLElement[]
    marked.forEach((note, i) => placeBox(boxes[i] as HTMLElement, noteRect(note)))
  }

  function setBusy(label: string | null): void {
    busy.hidden = !label
    busyLabel.textContent = label ?? ''
  }

  async function refresh(): Promise<void> {
    try {
      notes = await allNotes()
    } catch (error) {
      console.error('review notes: browser storage unavailable', error)
      fab.textContent = 'Notes (storage blocked)'
      others.textContent = 'This browser blocks storage for this site, so notes cannot be saved.'
      return
    }
    fab.textContent = notes.length ? `Notes (${notes.length})` : 'Notes'
    clearButton.hidden = !notes.length
    const here = notes.filter(samePage)
    list.innerHTML = here
      .map((note) => `<li><span>${escape(note.note.slice(0, 140))}</span><button data-id="${String(note.id)}" title="Delete note" type="button">×</button></li>`)
      .join('')
    const elsewhere = notes.length - here.length
    others.textContent = here.length ? '' : 'No notes on this page yet.'
    if (elsewhere) others.textContent += ` ${elsewhere} on other pages.`
    marked = panel.hidden ? [] : here.filter((note) => noteRect(note))
    marks.innerHTML = marked.map(() => '<div class="box saved"></div>').join('')
    redraw()
  }

  const onMove = (event: MouseEvent) => {
    hovered = pageElement(event)
    redraw()
  }
  const onBlock = (event: Event) => {
    const element = pageElement(event)
    if (!element) return
    event.preventDefault()
    event.stopPropagation()
    if (event.type === 'click') {
      stopPick()
      openEditor(element)
    }
  }
  const onKey = (event: KeyboardEvent) => {
    if (event.key !== 'Escape') return
    stopPick()
    stopDraw()
    closeEditor()
    confirmDialog.hidden = true
  }
  const BLOCKED = ['pointerdown', 'mousedown', 'mouseup', 'click'] as const

  function startPick(): void {
    stopDraw()
    panel.hidden = true
    banner.textContent = 'Click an element to note it. Esc to cancel.'
    banner.hidden = false
    document.addEventListener('mousemove', onMove, true)
    for (const type of BLOCKED) document.addEventListener(type, onBlock, true)
    void refresh()
  }
  function stopPick(): void {
    banner.hidden = true
    hovered = null
    document.removeEventListener('mousemove', onMove, true)
    for (const type of BLOCKED) document.removeEventListener(type, onBlock, true)
    redraw()
  }

  function startDraw(): void {
    stopPick()
    panel.hidden = true
    banner.textContent = 'Drag to draw a box around what to note. Esc to cancel.'
    banner.hidden = false
    drawLayer.hidden = false
    void refresh()
  }
  function stopDraw(): void {
    banner.hidden = true
    drawLayer.hidden = true
    drawStart = null
    drawn = null
    redraw()
  }

  drawLayer.addEventListener('pointerdown', (event) => {
    drawLayer.setPointerCapture(event.pointerId)
    drawStart = clampToViewport(event.clientX, event.clientY)
  })
  drawLayer.addEventListener('pointermove', (event) => {
    if (!drawStart) return
    const end = clampToViewport(event.clientX, event.clientY)
    drawn = new DOMRect(Math.min(drawStart.x, end.x), Math.min(drawStart.y, end.y), Math.abs(end.x - drawStart.x), Math.abs(end.y - drawStart.y))
    redraw()
  })
  drawLayer.addEventListener('pointerup', () => {
    const viewportBox = drawn
    drawStart = null
    drawn = null
    const area = viewportBox && pageArea(viewportBox, scrollX, scrollY)
    if (!viewportBox || !area) return redraw()
    stopDraw()
    openEditor(elementAt(viewportBox, host), area)
  })

  function openEditor(element: Element, area: Area | null = null): void {
    picked = element
    pickedArea = area
    editorTarget.textContent = area ? `Box ${area.width}x${area.height} in ${cssSelector(holderOf(element, toViewport(area)))}` : cssSelector(element)
    textarea.value = ''
    editor.hidden = false
    redraw()
    textarea.focus()
  }
  function closeEditor(): void {
    picked = null
    pickedArea = null
    editor.hidden = true
    redraw()
  }

  async function save(): Promise<void> {
    const element = picked
    const area = pickedArea
    const text = textarea.value.trim()
    if (saveButton.disabled) return
    if (!element || !text) return textarea.focus()
    saveButton.disabled = true
    editor.hidden = true
    pickBox.hidden = true
    setBusy('Taking screenshot…')
    try {
      const viewportBox = area ? toViewport(area) : undefined
      const subject = viewportBox ? holderOf(element, viewportBox) : element
      const screenshot = await captureSection(element, viewportBox)
      setBusy('Saving note…')
      await addNote({
        createdAt: new Date().toISOString(),
        url: location.href,
        title: document.title,
        heading: nearestHeading(subject),
        selector: cssSelector(subject),
        ...(area && { area }),
        text: elementText(subject),
        note: text,
        screenshot,
      })
      closeEditor()
      panel.hidden = false
      await refresh()
      setBusy(null)
      if (!screenshot) alert('Note saved, but the screenshot failed (see the console).')
    } catch (error) {
      console.error('review notes: saving failed', error)
      editor.hidden = false
      void refresh()
      setBusy(null)
      alert('Saving the note failed (see the console). Your text is still in the editor.')
    } finally {
      saveButton.disabled = false
    }
  }

  function askClearAll(): void {
    question.textContent = clearQuestion(notes.length)
    confirmDialog.hidden = false
  }
  async function clearAll(): Promise<void> {
    confirmDialog.hidden = true
    setBusy('Deleting notes…')
    try {
      await deleteAllNotes().finally(() => setBusy(null))
    } catch (error) {
      console.error('review notes: deleting all failed', error)
      alert('Deleting the notes failed (see the console).')
    }
    await refresh()
  }

  async function download(): Promise<void> {
    const current = await allNotes()
    if (!current.length) return alert('No notes to download yet.')
    setBusy('Preparing download…')
    const blob = await exportZip(current).finally(() => setBusy(null))
    saveFile(blob, `review-notes-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.zip`)
    // confirm() blocks: let the download start first.
    setTimeout(async () => {
      if (!confirm(`Downloaded ${current.length} notes. Delete them from this browser?`)) return
      // Only what the zip holds: another tab may have saved a note since.
      await Promise.all(current.map((note) => deleteNote(note.id!)))
      await refresh()
    }, 500)
  }

  fab.addEventListener('click', () => {
    panel.hidden = !panel.hidden
    void refresh()
  })
  root.addEventListener('click', (event) => {
    const button = (event.target as Element).closest('button')
    const act = button?.dataset.act
    if (act === 'add') startPick()
    else if (act === 'draw') startDraw()
    else if (act === 'clear') askClearAll()
    else if (act === 'keep') confirmDialog.hidden = true
    else if (act === 'clear-confirmed') void clearAll()
    else if (act === 'download') void download()
    else if (act === 'cancel') closeEditor()
    else if (act === 'save') void save()
    else if (button?.dataset.id) void deleteNote(Number(button.dataset.id)).then(refresh)
  })
  textarea.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) void save()
  })
  document.addEventListener('keydown', onKey)
  window.addEventListener('scroll', redraw, { capture: true, passive: true })
  window.addEventListener('resize', redraw)

  void refresh()
  return { refresh: () => void refresh() }
}

import type { Attachment, ReviewNote } from './store'

// Zip paths of a note's pictures.
export interface NoteFiles {
  screenshot: string | null
  attachments: string[]
}

const EXTENSIONS: Record<string, string> = { 'image/jpeg': 'jpg', 'image/svg+xml': 'svg' }

// `images/note-001-added-1.png`: the uploaded name's extension, else the type's.
export function attachmentPath(noteIndex: number, attachmentIndex: number, attachment: Attachment): string {
  const fromName = /\.([a-z][a-z0-9]{0,4})$/i.exec(attachment.name)?.[1]?.toLowerCase()
  const fromType = EXTENSIONS[attachment.type] ?? attachment.type.split('/')[1]?.replace(/\W.*/, '')
  return `images/note-${String(noteIndex + 1).padStart(3, '0')}-added-${attachmentIndex + 1}.${fromName ?? (fromType || 'bin')}`
}

// notes.json: the stored notes with zip paths in place of the pictures.
export const notesJson = (notes: ReviewNote[], files: NoteFiles[]) =>
  notes.map(({ screenshot: _, attachments, ...note }, i) => ({
    ...note,
    screenshot: files[i]?.screenshot ?? null,
    attachments: (attachments ?? []).map(({ name, type }, n) => ({ name, type, path: files[i]?.attachments[n] })),
  }))

// Only images: a paste can carry other files. A pasted image has no name.
export const imageAttachments = (files: Iterable<File>): Attachment[] =>
  Array.from(files)
    .filter((file) => file.type.startsWith('image/'))
    .map((file) => ({ name: file.name || 'pasted.png', type: file.type, data: file }))

export function notesMarkdown(notes: ReviewNote[], files: NoteFiles[]): string {
  const lines = [`# Review notes`, '', `${notes.length} notes, exported ${new Date().toISOString()}.`, '']
  notes.forEach((note, i) => {
    lines.push(`## ${i + 1}. ${note.title || note.url}`, '')
    lines.push(`- Page: ${note.url}`)
    if (note.heading) lines.push(`- Under heading: ${note.heading}`)
    if (note.area) lines.push(`- Drawn box: ${note.area.width}x${note.area.height} at x ${note.area.x}, y ${note.area.y} (page pixels)`)
    lines.push(`- Element: \`${note.selector}\``)
    if (note.text) lines.push(`- Element text: "${note.text}"`)
    lines.push(`- Saved: ${note.createdAt}`)
    if (note.updatedAt) lines.push(`- Edited: ${note.updatedAt}`)
    lines.push('', note.note, '')
    const { screenshot, attachments } = files[i] ?? { screenshot: null, attachments: [] }
    if (screenshot) lines.push(`![note ${i + 1}](${screenshot})`, '')
    attachments.forEach((path, n) => lines.push(`![note ${i + 1}, added image ${n + 1}](${path})`, ''))
  })
  return lines.join('\n')
}

import type { ReviewNote } from './store'

export function notesMarkdown(notes: ReviewNote[], images: (string | null)[]): string {
  const lines = [`# Review notes`, '', `${notes.length} notes, exported ${new Date().toISOString()}.`, '']
  notes.forEach((note, i) => {
    lines.push(`## ${i + 1}. ${note.title || note.url}`, '')
    lines.push(`- Page: ${note.url}`)
    if (note.heading) lines.push(`- Under heading: ${note.heading}`)
    if (note.area) lines.push(`- Drawn box: ${note.area.width}x${note.area.height} at x ${note.area.x}, y ${note.area.y} (page pixels)`)
    lines.push(`- Element: \`${note.selector}\``)
    if (note.text) lines.push(`- Element text: "${note.text}"`)
    lines.push(`- Saved: ${note.createdAt}`, '', note.note, '')
    if (images[i]) lines.push(`![note ${i + 1}](${images[i]})`, '')
  })
  return lines.join('\n')
}

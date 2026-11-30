// No server; IndexedDB because screenshots outgrow localStorage's ~5 MB cap.
export interface ReviewNote {
  id?: number
  createdAt: string
  url: string
  title: string
  heading: string
  selector: string
  // Drawn box notes only, in page pixels (scroll included).
  area?: Required<DOMRectInit>
  text: string
  note: string
  screenshot: Blob | null
  // Images the reviewer added, as uploaded.
  attachments?: Attachment[]
  updatedAt?: string
}

export interface Attachment {
  name: string
  type: string
  data: Blob
}

const DB_NAME = 'mion-review-notes'
const STORE = 'notes'

let dbPromise: Promise<IDBDatabase> | undefined

function openDb(): Promise<IDBDatabase> {
  dbPromise ||= new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, 1)
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id', autoIncrement: true })
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => {
      dbPromise = undefined
      reject(request.error)
    }
  })
  return dbPromise
}

async function run<T>(mode: IDBTransactionMode, action: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await openDb()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE, mode)
    const request = action(tx.objectStore(STORE))
    // A write is stored only once the transaction commits: a full disk aborts it after the request succeeded.
    tx.oncomplete = () => resolve(request.result)
    tx.onabort = tx.onerror = () => reject(tx.error ?? request.error)
  })
}

export const addNote = (note: ReviewNote) => run('readwrite', (store) => store.add(note))
// An edit keeps the note's id, place and screenshot; no images left drops the key.
export function editedNote(note: ReviewNote, text: string, attachments: Attachment[], now = new Date()): ReviewNote {
  const { attachments: _, ...rest } = note
  return { ...rest, note: text, ...(attachments.length && { attachments }), updatedAt: now.toISOString() }
}

export const putNote = (note: ReviewNote) => run('readwrite', (store) => store.put(note))
export const allNotes = () => run<ReviewNote[]>('readonly', (store) => store.getAll())
export const deleteNote = (id: number) => run('readwrite', (store) => store.delete(id))
export const deleteAllNotes = () => run('readwrite', (store) => store.clear())

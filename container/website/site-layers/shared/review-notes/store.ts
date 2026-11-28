// Review notes live in the browser's IndexedDB: no server, and room for screenshots (localStorage caps near 5 MB).
export interface ReviewNote {
  id?: number
  createdAt: string
  url: string
  title: string
  heading: string
  selector: string
  text: string
  note: string
  screenshot: Blob | null
}

const DB_NAME = 'mion-review-notes'
const STORE = 'notes'

let dbPromise: Promise<IDBDatabase> | undefined

function openDb(): Promise<IDBDatabase> {
  dbPromise ||= new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, 1)
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id', autoIncrement: true })
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
  return dbPromise
}

async function run<T>(mode: IDBTransactionMode, action: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await openDb()
  return new Promise((resolve, reject) => {
    const request = action(db.transaction(STORE, mode).objectStore(STORE))
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
}

export const addNote = (note: ReviewNote) => run('readwrite', (store) => store.add(note))
export const allNotes = () => run<ReviewNote[]>('readonly', (store) => store.getAll())
export const deleteNote = (id: number) => run('readwrite', (store) => store.delete(id))
export const clearNotes = () => run('readwrite', (store) => store.clear())

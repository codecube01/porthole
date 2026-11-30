// Thin wrappers over the File System Access API (Chromium on localhost) and
// an IndexedDB store for the folders the user linked. Browser-only and
// untested on purpose: the decisions live in connectModel and settingsEdit.
import { parseDotporthole } from './connectModel'
import { decodeUtf8 } from './settingsEdit'

type Perm = 'granted' | 'denied' | 'prompt'
interface PermHandle {
  queryPermission?: (d: { mode: 'read' | 'readwrite' }) => Promise<Perm>
  requestPermission?: (d: { mode: 'read' | 'readwrite' }) => Promise<Perm>
}
type Picker = (o: { mode: 'readwrite'; id?: string }) => Promise<FileSystemDirectoryHandle>

/** True when this browser can pick a folder and write into it. */
export function canPickFolders(): boolean {
  return typeof (globalThis as { showDirectoryPicker?: unknown }).showDirectoryPicker === 'function'
}

/** Opens the system folder picker; null when the user cancels. */
export async function pickFolder(id: string): Promise<FileSystemDirectoryHandle | null> {
  const pick = (globalThis as unknown as { showDirectoryPicker: Picker }).showDirectoryPicker
  try {
    return await pick({ mode: 'readwrite', id })
  } catch (e) {
    if ((e as Error).name === 'AbortError') return null
    throw e
  }
}

/** Read-write permission right now, without asking. */
export async function hasWriteAccess(h: FileSystemHandle): Promise<boolean> {
  const q = (h as unknown as PermHandle).queryPermission
  if (!q) return true
  return (await q.call(h, { mode: 'readwrite' })) === 'granted'
}

/** Asks for read-write permission; needs a click. */
export async function askWriteAccess(h: FileSystemHandle): Promise<boolean> {
  const r = (h as unknown as PermHandle).requestPermission
  if (!r) return true
  return (await r.call(h, { mode: 'readwrite' })) === 'granted'
}

/** A child folder, or null when it doesn't exist. */
export async function subdir(dir: FileSystemDirectoryHandle, name: string): Promise<FileSystemDirectoryHandle | null> {
  try {
    return await dir.getDirectoryHandle(name)
  } catch (e) {
    if ((e as Error).name === 'NotFoundError' || (e as Error).name === 'TypeMismatchError') return null
    throw e
  }
}

/** Thrown by readText for a file that isn't valid UTF-8. */
export const isEncodingError = (e: unknown) => (e as Error)?.name === 'EncodingError'

/**
 * A file's text, or null when it doesn't exist. Strict UTF-8: invalid bytes
 * throw an EncodingError. A byte-order mark is kept (Blob.text() would drop it).
 */
export async function readText(dir: FileSystemDirectoryHandle, name: string): Promise<string | null> {
  let buf: ArrayBuffer
  try {
    const f = await dir.getFileHandle(name)
    buf = await (await f.getFile()).arrayBuffer()
  } catch (e) {
    if ((e as Error).name === 'NotFoundError' || (e as Error).name === 'TypeMismatchError') return null
    throw e
  }
  const text = decodeUtf8(buf)
  if (text === null) throw Object.assign(new Error(`${name} is not valid UTF-8`), { name: 'EncodingError' })
  return text
}

export async function writeText(dir: FileSystemDirectoryHandle, name: string, text: string): Promise<void> {
  const f = await dir.getFileHandle(name, { create: true })
  const w = await f.createWritable()
  await w.write(text)
  await w.close()
}

/** Deletes a file; a file that is already gone is fine. */
export async function removeFile(dir: FileSystemDirectoryHandle, name: string): Promise<void> {
  try {
    await dir.removeEntry(name)
  } catch (e) {
    if ((e as Error).name !== 'NotFoundError') throw e
  }
}

// ---- linked folders, remembered in IndexedDB (handles can't go to localStorage) ----

const DB = 'porthole'
const STORE = 'folders'

export interface StoredFolder { id: number; handle: FileSystemDirectoryHandle }

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE, { keyPath: 'id', autoIncrement: true })
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

async function tx<T>(mode: IDBTransactionMode, run: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open()
  try {
    return await new Promise<T>((resolve, reject) => {
      const req = run(db.transaction(STORE, mode).objectStore(STORE))
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error)
    })
  } finally {
    db.close()
  }
}

export const listFolders = () => tx<StoredFolder[]>('readonly', (s) => s.getAll() as IDBRequest<StoredFolder[]>)
/** True for the error a missing file or folder raises. */
export const isNotFound = (e: unknown) => (e as Error)?.name === 'NotFoundError'

export const addFolder = (handle: FileSystemDirectoryHandle) => tx('readwrite', (s) => s.add({ handle })) as Promise<IDBValidKey>
export const forgetFolder = (id: number) => tx('readwrite', (s) => s.delete(id))

/**
 * Tunnels named by the folders linked in this browser, for the ones that can
 * be read right now without asking (permission already granted). Never throws.
 */
export async function linkedFolderTunnels(): Promise<string[]> {
  if (!canPickFolders() || typeof indexedDB === 'undefined') return []
  try {
    const out: string[] = []
    for (const f of await listFolders()) {
      try {
        if (!(await hasWriteAccess(f.handle))) continue
        const text = await readText(f.handle, '.porthole')
        const t = text === null ? null : parseDotporthole(text)
        if (t) out.push(t)
      } catch {
        // gone or unreadable: not connected
      }
    }
    return out
  } catch {
    return []
  }
}

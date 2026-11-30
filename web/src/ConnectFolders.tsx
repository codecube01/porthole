import { useCallback, useEffect, useId, useState } from 'react'
import { CopyLine } from './Copy'
import { ApiError, forgetTerminalFolder, getFolders } from './api'
import { dotportholeContent, linkCommand, mergeFolders, parseDotporthole, unlinkCommand } from './connectModel'
import { Source, Step } from './ConnectStep'
import {
  addFolder, askWriteAccess, canPickFolders, forgetFolder, hasWriteAccess, isNotFound, listFolders, pickFolder, readText, removeFile, writeText,
} from './fsAccess'
import { relativeTime } from './helpers'
import { useT } from './lang'
import type { FolderMark, Meta, Profile } from './types'

const DOTFILE = '.porthole'

interface Row {
  id: number
  handle: FileSystemDirectoryHandle
  state: 'ok' | 'removed' | 'broken' | 'no-access' | 'error'
  profile: string
  /** What went wrong reading the folder, for 'error'. */
  message: string
}

async function inspect(id: number, handle: FileSystemDirectoryHandle): Promise<Row> {
  const row: Row = { id, handle, state: 'ok', profile: '', message: '' }
  try {
    if (!(await hasWriteAccess(handle))) return { ...row, state: 'no-access' }
    const text = await readText(handle, DOTFILE)
    if (text === null) return { ...row, state: 'removed' }
    const p = parseDotporthole(text)
    return p ? { ...row, profile: p } : { ...row, state: 'broken' }
  } catch (e) {
    // readText already maps a missing file to null; NotFound here means the folder itself is gone
    return isNotFound(e) ? { ...row, state: 'removed' } : { ...row, state: 'error', message: (e as Error).message }
  }
}

/** Pending "this folder already has a .porthole" question. */
interface Replace { handle: FileSystemDirectoryHandle; current: string | null; known: boolean }

/** A browser-linked folder as the merge sees it: name and the profile its file names ("" when unknown). */
type BrowserItem = Row & { name: string }

const TERMINAL_POLL_MS = 15000

/**
 * Linked folders: the ones picked in this browser (File System Access,
 * remembered in IndexedDB) and the ones the terminal reported to porthole,
 * merged into one list. `canPick` adds the browser part and the picker.
 */
function FolderList({ profile, canPick, onLinked }: { profile: string; canPick: boolean; onLinked: (anyHere: boolean) => void }) {
  const { t } = useT()
  const f = t.connect.folders
  const [rows, setRows] = useState<Row[]>([])
  const [terminal, setTerminal] = useState<FolderMark[]>([])
  const [busy, setBusy] = useState<string | null>(null)
  const [ask, setAsk] = useState<Replace | null>(null)
  /** Terminal entry whose Unlink instruction is open. */
  const [open, setOpen] = useState<string | null>(null)
  const [err, setErr] = useState('')
  const [loadErr, setLoadErr] = useState('')

  const loadBrowser = useCallback(async () => {
    if (!canPick) return
    try {
      const stored = await listFolders()
      setRows(await Promise.all(stored.map((s) => inspect(s.id, s.handle))))
      setLoadErr('')
    } catch (e) {
      setLoadErr(f.loadFailed((e as Error).message))
    }
  }, [f, canPick])
  const loadTerminal = useCallback(async () => {
    try {
      const list = await getFolders()
      setTerminal(Array.isArray(list) ? list : [])
    } catch {
      // the list just stays as it was; the page shows porthole being down elsewhere
    }
  }, [])
  const load = useCallback(async () => { await Promise.all([loadBrowser(), loadTerminal()]) }, [loadBrowser, loadTerminal])
  useEffect(() => {
    void load()
    const timer = setInterval(() => { void loadTerminal() }, TERMINAL_POLL_MS)
    return () => clearInterval(timer)
  }, [load, loadTerminal])

  const items: BrowserItem[] = rows.map((r) => ({ ...r, name: r.handle.name, profile: r.state === 'ok' ? r.profile : '' }))
  const entries = mergeFolders(items, terminal)
  useEffect(
    () => onLinked(rows.some((r) => r.state === 'ok' && r.profile === profile) || terminal.some((x) => x.profile === profile)),
    [rows, terminal, profile, onLinked],
  )

  const known = async (h: FileSystemDirectoryHandle) => {
    for (const r of rows) if (await r.handle.isSameEntry(h)) return true
    return false
  }

  const link = async (h: FileSystemDirectoryHandle, write: boolean, isKnown: boolean) => {
    if (write) await writeText(h, DOTFILE, dotportholeContent(profile))
    if (!isKnown) {
      try {
        await addFolder(h)
      } catch {
        await load()
        setErr(f.notRemembered)
        return
      }
    }
    await load()
  }

  const guarded = async (key: string, run: () => Promise<void>) => {
    setBusy(key)
    setErr('')
    try {
      await run()
    } catch (e) {
      setErr(f.failed((e as Error).message))
    } finally {
      setBusy(null)
    }
  }

  const choose = () => guarded('pick', async () => {
    setAsk(null)
    const h = await pickFolder('porthole-folders')
    if (!h) return
    const isKnown = await known(h)
    const text = await readText(h, DOTFILE)
    const current = text === null ? null : parseDotporthole(text)
    if (text !== null && current !== profile) {
      setAsk({ handle: h, current, known: isKnown })
      return
    }
    await link(h, text === null, isKnown)
  })

  const confirm = () => guarded('pick', async () => {
    if (!ask) return
    const a = ask
    setAsk(null)
    await link(a.handle, true, a.known)
  })

  const allow = (r: Row) => guarded(`b${r.id}`, async () => {
    await askWriteAccess(r.handle)
    await load()
  })

  /**
   * Unlinks a browser-linked folder: deletes its .porthole, forgets the
   * handle and, for a row the terminal also reported, that report too (the
   * hook reports it again if the folder is still linked somehow).
   */
  const unlinkBrowser = (r: Row, terminalPath?: string) => guarded(`b${r.id}`, async () => {
    if (!(await hasWriteAccess(r.handle)) && !(await askWriteAccess(r.handle))) {
      setErr(f.accessDenied)
      return
    }
    await removeFile(r.handle, DOTFILE) // a file (or folder) that is already gone is fine
    await forgetFolder(r.id)
    if (terminalPath) await forgetTerminal(terminalPath)
    await load()
  })

  const forgetTerminal = async (path: string) => {
    try {
      await forgetTerminalFolder(path)
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 404)) throw e
    }
  }
  const forget = (path: string) => guarded(`t${path}`, async () => {
    await forgetTerminal(path)
    setOpen(null)
    await loadTerminal()
  })

  const sub = (r: Row) =>
    r.state === 'removed' ? f.fileRemoved
      : r.state === 'broken' ? f.fileBroken
        : r.state === 'no-access' ? f.needAccess
          : r.state === 'error' ? f.readFailed(r.message)
            : f.inside

  return (
    <>
      {entries.length > 0 && (
        <ul className="cx-list">
          {entries.map((e) => {
            if (e.kind === 'browser') {
              const r = e.browser
              return (
                <li key={`b${r.id}`} className="cx-item">
                  <div>
                    <div className="cx-path">{r.name}</div>
                    <div className={r.state === 'ok' ? 'help' : 'help warn'}>{sub(r)}</div>
                  </div>
                  <div className="cx-to">{r.state === 'ok' && f.via(<strong>{r.profile}</strong>)}</div>
                  <div className="cx-item-actions">
                    {r.state === 'no-access' && (
                      <button type="button" className="btn" onClick={() => allow(r)} disabled={busy !== null}>{f.allow}</button>
                    )}
                    <button type="button" className="btn quiet" onClick={() => unlinkBrowser(r)} disabled={busy !== null}>
                      {busy === `b${r.id}` ? f.unlinking : <>{f.unlink}<span className="sr-only"> {r.name}</span></>}
                    </button>
                  </div>
                </li>
              )
            }
            const tf = e.terminal
            const b = e.browser
            const seen = relativeTime(tf.seen_at, t)
            return (
              <li key={`t${tf.path}`} className="cx-item">
                <div>
                  <div className="cx-path">{tf.path}</div>
                  <div className="help">{b ? f.both(seen) : !seen ? f.inside : tf.source === 'link' ? f.seenLinked(seen) : f.seenInTerminal(seen)}</div>
                </div>
                <div className="cx-to">{f.via(<strong>{b?.profile || tf.profile}</strong>)}</div>
                <div className="cx-item-actions">
                  {b ? (
                    <button type="button" className="btn quiet" onClick={() => unlinkBrowser(b, tf.path)} disabled={busy !== null}>
                      {busy === `b${b.id}` ? f.unlinking : <>{f.unlink}<span className="sr-only"> {tf.path}</span></>}
                    </button>
                  ) : (
                    <button type="button" className="btn quiet" aria-expanded={open === tf.path}
                      onClick={() => setOpen(open === tf.path ? null : tf.path)} disabled={busy !== null}>
                      {f.unlink}<span className="sr-only"> {tf.path}</span>
                    </button>
                  )}
                </div>
                {open === tf.path && !b && (
                  <div className="cx-unlink">
                    <p className="help">{f.unlinkTerminal}</p>
                    <CopyLine text={unlinkCommand(tf.path)} />
                    <div className="cx-row">
                      <span className="help">{f.forgetHint}</span>
                      <button type="button" className="btn" onClick={() => forget(tf.path)} disabled={busy !== null}>
                        {busy === `t${tf.path}` ? f.forgetting : f.forget}
                      </button>
                    </div>
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {ask && (
        <div className="cx-confirm" role="alertdialog" aria-label={ask.handle.name}>
          <p>{ask.current ? f.replaceAsk(ask.handle.name, ask.current, profile) : f.replaceBroken(ask.handle.name, profile)}</p>
          <div className="cx-row">
            <button type="button" className="btn primary" onClick={confirm} autoFocus>{f.replace(profile)}</button>
            <button type="button" className="btn" onClick={() => setAsk(null)}>{ask.current ? f.keep(ask.current) : t.common.cancel}</button>
          </div>
        </div>
      )}
      {canPick ? (
        <div className="cx-row">
          <button type="button" className="btn primary" onClick={choose} disabled={busy !== null}>{f.choose}</button>
          <span className="help">{f.chooseHint}</span>
        </div>
      ) : (
        <LinkByCommand profile={profile} />
      )}
      {loadErr && <p className="error" role="alert">{loadErr}</p>}
      {err && <p className="error" role="alert">{err}</p>}
    </>
  )
}

/** Without File System Access: the porthole link command for a typed path. */
function LinkByCommand({ profile }: { profile: string }) {
  const { t } = useT()
  const f = t.connect.folders
  const [dir, setDir] = useState('')
  const id = useId()
  return (
    <div className="cx-pane">
      <p className="note-line">{f.noApi}</p>
      <div className="cx-row">
        <label htmlFor={id} className="help">{f.folderPath}</label>
        <input id={id} className="cx-host mono" value={dir} placeholder="~/code/my-project" spellCheck={false} autoCapitalize="off"
          onChange={(e) => setDir(e.target.value)} />
      </div>
      <CopyLine text={linkCommand(dir, profile)} />
    </div>
  )
}

export function ConnectFolders({ profile, meta }: { profile: Profile; meta: Meta | null }) {
  const { t } = useT()
  const f = t.connect.folders
  const [linked, setLinked] = useState(false)
  const name = profile.name
  const ago = relativeTime(meta?.hook_seen_at ?? '', t)
  const canPick = canPickFolders()

  const status = ago ? (
    <p className="cx-status ok"><span className="light ok" aria-hidden="true" />{f.connected(ago)}</p>
  ) : (
    <>
      <p className="cx-status"><span className="light" aria-hidden="true" />{f.notConnected}</p>
      <p className="help">{f.notConnectedHelp}</p>
    </>
  )

  return (
    <Source id="cx-folders" title={f.title} text={f.text} covers={f.covers}>
      <Step n={1} title={f.terminalTitle} done={!!ago} modeKey="terminal"
        auto={<>
          <p>{f.terminalAuto}</p>
          <CopyLine text="porthole setup" />
          <p className="help">{f.shellNote}</p>
          <p className="help">{f.noBinary}</p>
          {status}
        </>}
        manual={<>
          <ol className="cx-manual">
            <li>{f.m1}</li>
            <li>{f.m2}<CopyLine text={'eval "$(porthole hook zsh)"'} /><span className="help">{f.m2bash}</span></li>
            <li>{f.m3}</li>
          </ol>
          {status}
        </>}
      />
      <Step n={2} title={f.chooseTitle} done={linked} modeKey="folders"
        auto={<>
          <p>{canPick ? f.chooseAuto : f.chooseAutoCli}</p>
          <FolderList profile={name} canPick={canPick} onLinked={setLinked} />
        </>}
        manual={<>
          <ol className="cx-manual">
            <li>{f.m1Choose}</li>
            <li>{f.m2Choose}<CopyLine text={`echo "tunnel = ${name}" > .porthole`} />
              <span className="help">{f.m2Link}</span><CopyLine text={linkCommand('', name)} /></li>
            <li>{f.m3Choose(name)}<span className="help">{f.m3Hint}</span></li>
          </ol>
          <p className="help">{f.unlinkManual}</p>
        </>}
      />
    </Source>
  )
}

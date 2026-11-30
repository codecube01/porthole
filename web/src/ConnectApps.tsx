import { useEffect, useId, useMemo, useState, type ReactNode } from 'react'
import { CopyLine, CopySnippet } from './Copy'
import { gitAddCommand, gitConfigCommand, gitRemoveCommand, isValidHost } from './connectModel'
import { Source, Step } from './ConnectStep'
import { canPickFolders, isEncodingError, pickFolder, readText, subdir, writeText } from './fsAccess'
import { friendlyError } from './errors'
import { useT } from './lang'
import { lineDiff, withContext } from './lineDiff'
import { envFromClaudeSnippet, mergeClaudeEnv, saveChecked, type EditResult } from './settingsEdit'
import type { Profile, Snippets } from './types'

const EXAMPLE_HOST = 'git.example.com'

// VS Code is not here on purpose: it ignores a workspace http.proxy (that
// setting is application-level) — the Manual pane explains what works.
type ToolId = 'claude'

interface Found {
  id: ToolId
  tool: string
  path: string
  dir: FileSystemDirectoryHandle
  file: string
  before: string
  exists: boolean
  /** The file isn't valid UTF-8: left for a manual edit. */
  notUtf8?: boolean
}

const TOOLS: { id: ToolId; tool: string; folder: string; file: string }[] = [
  { id: 'claude', tool: 'Claude Code', folder: '.claude', file: 'settings.local.json' },
]

function Diff({ path, before, after }: { path: string; before: string; after: string }) {
  const { t } = useT()
  const view = withContext(lineDiff(before, after), 2)
  return (
    <figure className="cx-diff">
      <figcaption>{path}</figcaption>
      <pre>
        {view.map((l, i) =>
          l.kind === 'skip' ? (
            <span key={i} className="skip">{`  ⋯ ${t.connect.apps.unchanged(l.count)}`}</span>
          ) : (
            <span key={i} className={l.kind}>{`${l.kind === 'add' ? '+ ' : l.kind === 'del' ? '- ' : '  '}${l.text}`}</span>
          ),
        )}
      </pre>
    </figure>
  )
}

/** Pick a project, find editor/agent settings files in it, preview and save the proxy settings. */
export function ProjectSettings({ profile, env, loading }: { profile: string; env: [string, string][]; loading: boolean }) {
  const { t } = useT()
  const a = t.connect.apps
  const [project, setProject] = useState<FileSystemDirectoryHandle | null>(null)
  const [found, setFound] = useState<Found[]>([])
  const [unticked, setUnticked] = useState<Set<ToolId>>(new Set())
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  /** A file changed on disk between the preview and Save. */
  const [changed, setChanged] = useState(false)
  const [err, setErr] = useState('')
  useEffect(() => { setSaved(false); setChanged(false) }, [profile])

  const scan = async (h: FileSystemDirectoryHandle) => {
    const out: Found[] = []
    for (const tool of TOOLS) {
      const dir = await subdir(h, tool.folder)
      if (!dir) continue
      const base = { id: tool.id, tool: tool.tool, path: `${tool.folder}/${tool.file}`, dir, file: tool.file }
      try {
        const text = await readText(dir, tool.file)
        out.push({ ...base, before: text ?? '', exists: text !== null })
      } catch (e) {
        if (!isEncodingError(e)) throw e
        out.push({ ...base, before: '', exists: true, notUtf8: true })
      }
    }
    setFound(out)
  }

  const results = useMemo(() => {
    const m = new Map<ToolId, EditResult>()
    for (const f of found) m.set(f.id, f.notUtf8 ? { ok: false, reason: 'not-utf8' } : mergeClaudeEnv(f.before, env))
    return m
  }, [found, env])
  const ready = found.filter((f) => { const r = results.get(f.id); return r?.ok && r.changed })
  // while the profile's settings load, nothing is previewed or saved
  const ticked = loading ? [] : ready.filter((f) => !unticked.has(f.id))

  const run = async (job: () => Promise<void>) => {
    setBusy(true)
    setErr('')
    try {
      await job()
    } catch (e) {
      setErr(a.failed((e as Error).message))
    } finally {
      setBusy(false)
    }
  }

  const pick = () => run(async () => {
    const h = await pickFolder('porthole-projects')
    if (!h) return
    setSaved(false)
    setChanged(false)
    setUnticked(new Set())
    // the previous project goes first: if this scan fails, Save must not
    // write the old project's files under the new name
    setProject(null)
    setFound([])
    await scan(h)
    setProject(h)
  })

  const save = () => run(async () => {
    if (!project) return
    setSaved(false)
    setChanged(false)
    const byId = new Map(found.map((f) => [f.id as string, f]))
    const items = ticked.flatMap((f) => {
      const r = results.get(f.id)
      return r?.ok ? [{ key: f.id, before: f.exists ? f.before : null, after: r.text }] : []
    })
    const out = await saveChecked(items, {
      read: (k) => readText(byId.get(k)!.dir, byId.get(k)!.file),
      write: (k, text) => writeText(byId.get(k)!.dir, byId.get(k)!.file, text),
    })
    await scan(project) // always: shows what is on disk now, including a partial save
    setChanged(out.changed.length > 0)
    setSaved(out.written.length > 0 && out.changed.length === 0 && out.failed.length === 0)
    if (out.failed.length) setErr(a.failed(out.failed.map((x) => x.error).join('; ')))
  })

  const toggle = (id: ToolId) => {
    setSaved(false)
    setChanged(false)
    setUnticked((s) => {
      const n = new Set(s)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  }

  if (!canPickFolders()) return <p className="note-line">{a.noApi}</p>
  const name = project && <span className="mono">{project.name}</span>
  return (
    <>
      <p>{a.editorsAuto}</p>
      <div className="cx-row">
        <button type="button" className={project ? 'btn' : 'btn primary'} onClick={pick} disabled={busy}>
          {project ? a.pickAnother : a.pickProject}
        </button>
      </div>
      {project && found.length === 0 && <p>{a.nothingFound(name)}</p>}
      {project && found.length > 0 && (
        <>
          <p>{a.foundIn(name)}</p>
          <ul className="cx-tools">
            {found.map((f) => {
              const r = results.get(f.id)!
              const label = <>{f.tool} — <span className="mono">{f.path}</span>{!f.exists && <span className="help-inline"> ({a.newFile})</span>}</>
              if (r.ok && r.changed) {
                return (
                  <li key={f.id}>
                    <label className="cx-tool">
                      <input type="checkbox" checked={!unticked.has(f.id)} onChange={() => toggle(f.id)} /> {label}
                    </label>
                  </li>
                )
              }
              return (
                <li key={f.id}>
                  <span className="cx-tool off">{label}<span className="help-inline"> — {r.ok ? a.upToDate : r.reason === 'env-not-object' ? a.badEnv : r.reason === 'bom' ? a.bom : r.reason === 'not-utf8' ? a.notUtf8 : a.notStrict}</span></span>
                </li>
              )
            })}
          </ul>
          {ticked.length > 0 && (
            <div className="cx-diffs" aria-label={a.changes} role="group">
              {ticked.map((f) => {
                const r = results.get(f.id)
                return r?.ok ? <Diff key={f.id} path={f.path} before={f.before} after={r.text} /> : null
              })}
            </div>
          )}
          {ready.length > 0 && (
            <div className="cx-row">
              <button type="button" className="btn primary" onClick={save} disabled={busy || ticked.length === 0}>{busy ? a.saving : a.save}</button>
              <button type="button" className="btn" onClick={() => { setProject(null); setFound([]); setSaved(false); setChanged(false); setErr('') }} disabled={busy}>{t.common.cancel}</button>
              {ticked.length === 0 && <span className="help">{loading ? t.common.loading : a.nothingToSave}</span>}
            </div>
          )}
          {changed && <p className="error" role="alert">{a.changedSince}</p>}
          {saved && <p className="cx-status ok" role="status"><span className="light ok" aria-hidden="true" />{a.saved}</p>}
        </>
      )}
      {err && <p className="error" role="alert">{err}</p>}
    </>
  )
}

function GitStep({ n, profile, port, blocked }: { n: number; profile: string; port: number; blocked: ReactNode }) {
  const { t } = useT()
  const a = t.connect.apps
  const [host, setHost] = useState('')
  const id = useId()
  const h = host.trim()
  const valid = isValidHost(h)
  const shown = valid ? h : EXAMPLE_HOST
  return (
    <Step n={n} title={a.gitTitle} modeKey="git"
      head={<>
        <p>{a.gitText}</p>
        <div className="cx-row">
          <label htmlFor={id} className="help">{a.host}</label>
          <input id={id} className="cx-host mono" value={host} placeholder={EXAMPLE_HOST} spellCheck={false} autoCapitalize="off"
            aria-invalid={h !== '' && !valid} aria-describedby={`${id}e`} onChange={(e) => setHost(e.target.value)} />
        </div>
        <p id={`${id}e`} className={h !== '' && !valid ? 'help warn' : 'sr-only'}>{h !== '' && !valid ? a.hostInvalid : ''}</p>
      </>}
      auto={blocked || <>
        <CopyLine text={gitAddCommand(shown, profile)} muted={!valid} />
        <p className="help">{a.gitAutoHint(<code>{gitRemoveCommand(shown)}</code>)}</p>
      </>}
      manual={blocked || <CopyLine text={gitConfigCommand(shown, port)} muted={!valid} />}
    />
  )
}

export function ConnectApps({ profile, snip, snipErr }: { profile: Profile; snip: Snippets | null; snipErr: string }) {
  const { t } = useT()
  const a = t.connect.apps
  const port = profile.ports[0] ?? 0
  const noPorts = profile.ports.length === 0
  const noPortsMsg = noPorts && <p className="note-line">{a.noPorts}</p>
  // what stands in for a pane that needs the profile's settings
  const blocked = noPortsMsg || (snipErr && <p className="error">{a.snippetsFailed(friendlyError(snipErr, t))}</p>)
  const env = useMemo(() => envFromClaudeSnippet(snip?.claude_json ?? ''), [snip])
  return (
    <Source id="cx-apps" title={a.title} text={a.text} covers={a.covers}>
      <Step n={1} title={a.editorsTitle} modeKey="editors"
        auto={blocked || <ProjectSettings profile={profile.name} env={env} loading={!snip} />}
        manual={blocked || (
          <ol className="cx-manual">
            <li>{a.m1}{snip && <CopySnippet text={snip.claude_json} />}</li>
            <li>{a.m2(<code>code .</code>)}</li>
            <li>{a.m3(<code>127.0.0.1:{port}</code>)}</li>
          </ol>
        )}
      />
      <Step n={2} title={a.javaTitle}>
        <p>{a.javaText}</p>
        {blocked || (snip ? <CopyLine text={snip.jvm} /> : <p className="muted">{t.common.loading}</p>)}
      </Step>
      <GitStep n={3} profile={profile.name} port={port} blocked={noPortsMsg} />
    </Source>
  )
}

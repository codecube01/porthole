import { useEffect, useId, useMemo, useState, type FormEvent } from 'react'
import { deleteProfile, getSources, saveProfile } from './api'
import { Drawer } from './Drawer'
import { friendlyError } from './errors'
import { resolveRef } from './helpers'
import { useT } from './lang'
import { protocolName } from './status'
import type { Meta, NodeRef, Profile, ProfileInput, Source } from './types'

const refKey = (r: NodeRef) => `${r.source_id}|${r.name}|${r.server}|${r.port}`
const splitList = (s: string) => s.split(/[\s,]+/).map((x) => x.trim()).filter(Boolean)
const dash = (range: string) => range.replace('-', '–')

interface Option { ref: NodeRef; name: string; detail: string; missing: boolean }

export function ProfileEditor({ profile, meta, siteCount = 0, onClose, onSaved, onDeleted, onAddKey }: {
  profile: Profile | null
  meta: Meta | null
  /** Sites bound to this tunnel; deleting it unbinds them. */
  siteCount?: number
  onClose: () => void
  onSaved: () => void
  onDeleted: () => void
  onAddKey: () => void
}) {
  const { t } = useT()
  const isNew = profile === null
  const [name, setName] = useState(profile?.name ?? '')
  const [ports, setPorts] = useState(profile?.ports.join(', ') ?? '')
  const [mode, setMode] = useState<string>(profile?.mode ?? 'node')
  const [picked, setPicked] = useState<string[]>(profile?.nodes.map(refKey) ?? [])
  const [expected, setExpected] = useState(profile?.expected_ip.join(', ') ?? '')
  const [noProxy, setNoProxy] = useState(profile?.no_proxy.join(', ') ?? '')
  const [sources, setSources] = useState<Source[] | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const id = useId()

  useEffect(() => {
    getSources().then(setSources, (e: Error) => setErr(e.message))
  }, [])

  const groups = useMemo(() => {
    const seen = new Set<string>()
    const out = (sources ?? []).map((s) => ({
      title: s.name || s.id,
      options: s.nodes.map<Option>((n) => {
        const ref = { source_id: s.id, name: n.name, server: n.server, port: n.port }
        seen.add(refKey(ref))
        return { ref, name: n.name || `${n.server}:${n.port}`, detail: `${protocolName(n.protocol)}  ${n.server}:${n.port}`, missing: false }
      }),
    }))
    // nodes the profile points at that no source has any more stay visible
    const gone = (profile?.nodes ?? []).filter((r) => !seen.has(refKey(r)) && !resolveRef(r, sources ?? []))
    if (sources && gone.length) {
      out.push({
        title: t.editor.goneGroup,
        options: gone.map((ref) => ({ ref, name: ref.name || `${ref.server}:${ref.port}`, detail: t.editor.goneDetail, missing: true })),
      })
    }
    return out
  }, [sources, profile, t])

  // a stored ref the server still resolves (same name, server/port changed)
  // is shown as its current node
  useEffect(() => {
    if (!sources || !profile) return
    const remap = new Map<string, string>()
    for (const r of profile.nodes) {
      const n = resolveRef(r, sources)
      if (n) remap.set(refKey(r), refKey({ source_id: r.source_id, name: n.name, server: n.server, port: n.port }))
    }
    setPicked((p) => p.map((k) => remap.get(k) ?? k))
  }, [sources, profile])

  const allOptions = groups.flatMap((g) => g.options)
  const toggle = (key: string) => {
    if (mode === 'node') setPicked([key])
    else setPicked((p) => (p.includes(key) ? p.filter((k) => k !== key) : [...p, key]))
  }
  const changeMode = (m: string) => {
    setMode(m)
    if (m === 'node') setPicked((p) => p.slice(0, 1))
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const portNums = splitList(ports).map(Number)
    if (!portNums.length || portNums.some((n) => !Number.isInteger(n) || n < 1 || n > 65535)) {
      setErr(t.editor.portsInvalid)
      return
    }
    // sources may not have loaded: fall back to the profile's stored refs
    const refs: NodeRef[] = []
    for (const k of picked) {
      const ref = allOptions.find((o) => refKey(o.ref) === k)?.ref ?? profile?.nodes.find((r) => refKey(r) === k)
      if (!ref) {
        setErr(t.editor.pickedGone)
        return
      }
      refs.push(ref)
    }
    const p: ProfileInput = {
      name: name.trim(),
      ports: portNums,
      mode,
      nodes: refs,
      expected_ip: splitList(expected),
      no_proxy: splitList(noProxy),
    }
    setBusy(true)
    try {
      await saveProfile(p, isNew)
      onSaved()
    } catch (e2) {
      setErr((e2 as Error).message)
      setBusy(false)
    }
  }

  const remove = async () => {
    if (!profile) return
    try {
      await deleteProfile(profile.name)
      onDeleted()
    } catch (e) {
      setErr((e as Error).message)
      setConfirming(false)
    }
  }

  const formId = `${id}form`
  const errLine = err && <p className="error" role="alert">{friendlyError(err, t)}</p>
  const footer = confirming && profile ? (
    <div className="confirm" role="group" aria-label={t.common.confirmDelete}>
      <span>{t.editor.confirmDelete(profile.name)}{siteCount > 0 && ` ${t.editor.unbindsSites(siteCount)}`}</span>
      <button type="button" className="btn danger" onClick={remove}>{t.common.deleteNamed(profile.name)}</button>
      <button type="button" className="btn quiet" onClick={() => setConfirming(false)}>{t.common.keepIt}</button>
    </div>
  ) : (
    <>
      {errLine}
      <button className="btn primary" type="submit" form={formId} disabled={busy}>{busy ? t.editor.saving : isNew ? t.editor.create : t.editor.save}</button>
      <button className="btn quiet" type="button" onClick={onClose}>{t.common.cancel}</button>
      {!isNew && <button className="btn quiet danger push" type="button" onClick={() => setConfirming(true)}>{t.editor.delete}</button>}
    </>
  )

  const help = (key: string, text: string) => <p id={`${id}${key}`} className="help">{text}</p>
  return (
    <Drawer title={isNew ? t.editor.titleNew : t.editor.titleEdit(profile.name)} onClose={onClose} footer={footer}
      intro={isNew ? t.editor.intro : undefined}>
      <form id={formId} className="form" onSubmit={submit} noValidate>
        <ol className="guide" aria-label={t.editor.guide}>
          <li>{isNew ? t.editor.g1New : t.editor.g1Edit}</li>
          <li>{t.editor.g2}</li>
          <li>{t.editor.g3}</li>
          <li>{t.editor.g4}</li>
        </ol>
        <div className="field">
          <label htmlFor={`${id}n`}>{t.editor.name}</label>
          <input id={`${id}n`} className="mono" value={name} onChange={(e) => setName(e.target.value)} disabled={!isNew}
            placeholder="my-project" autoFocus={isNew} autoComplete="off" spellCheck={false} aria-describedby={`${id}nh`} />
          {help('nh', isNew ? t.editor.nameHelp : t.editor.nameFixed)}
        </div>
        <div className="field">
          <label htmlFor={`${id}p`}>{t.editor.ports}</label>
          <input id={`${id}p`} className="mono" value={ports} onChange={(e) => setPorts(e.target.value)} placeholder="1080, 1081"
            inputMode="numeric" autoComplete="off" aria-describedby={`${id}ph`} />
          {help('ph', t.editor.portsHelp(meta ? dash(meta.port_range) : ''))}
        </div>

        <fieldset className="field">
          <legend>{t.editor.mode}</legend>
          <label className="option">
            <input type="radio" name={`${id}mode`} checked={mode === 'node'} onChange={() => changeMode('node')} />
            <span><span className="option-title">{t.editor.modeNode}</span><span className="help">{t.editor.modeNodeHelp}</span></span>
          </label>
          <label className="option">
            <input type="radio" name={`${id}mode`} checked={mode === 'auto'} onChange={() => changeMode('auto')} />
            <span>
              <span className="option-title">{t.editor.modeAuto}</span>
              <span className="help">{t.editor.modeAutoHelp}</span>
            </span>
          </label>
        </fieldset>

        <fieldset className="field">
          <legend>{mode === 'node' ? t.editor.server : t.editor.servers}</legend>
          {sources === null && !err && <p className="muted">{t.editor.loadingKeys}</p>}
          {sources !== null && allOptions.length === 0 && (
            <p className="help">
              {t.editor.noServers(<button type="button" className="linklike" onClick={onAddKey}>{t.editor.addKeyLink}</button>)}
            </p>
          )}
          {groups.map((g) => (
            <div key={g.title} className="nodegroup">
              <div className="nodegroup-title">{g.title}</div>
              {g.options.map((o) => {
                const k = refKey(o.ref)
                return (
                  <label key={k} className={o.missing ? 'option missing' : 'option'}>
                    <input type={mode === 'node' ? 'radio' : 'checkbox'} name={`${id}node`} checked={picked.includes(k)} onChange={() => toggle(k)} />
                    <span><span className="option-title">{o.name}</span><span className={o.missing ? 'help warn' : 'help mono'}>{o.detail}</span></span>
                  </label>
                )
              })}
            </div>
          ))}
        </fieldset>

        <div className="field">
          <label htmlFor={`${id}e`}>{t.editor.expected}</label>
          <input id={`${id}e`} className="mono" value={expected} onChange={(e) => setExpected(e.target.value)} placeholder="203.0.113.7"
            autoComplete="off" spellCheck={false} aria-describedby={`${id}eh`} />
          {help('eh', t.editor.expectedHelp)}
        </div>
        <div className="field">
          <label htmlFor={`${id}x`}>{t.editor.noProxy}</label>
          <input id={`${id}x`} className="mono" value={noProxy} onChange={(e) => setNoProxy(e.target.value)} placeholder="*.corp.example.com"
            autoComplete="off" spellCheck={false} aria-describedby={`${id}xh`} />
          {help('xh', t.editor.noProxyHelp)}
        </div>
      </form>
    </Drawer>
  )
}

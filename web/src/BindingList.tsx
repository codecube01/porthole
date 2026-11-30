import { useState } from 'react'
import { deleteBrowser } from './api'
import { friendlyError } from './errors'
import { useT } from './lang'
import type { BrowserBinding } from './types'

function BindingRow({ b, detail, onRemoved }: { b: BrowserBinding; detail: string; onRemoved: () => void }) {
  const { t } = useT()
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const remove = async () => {
    setBusy(true)
    setErr('')
    try {
      await deleteBrowser(b.label)
      onRemoved()
    } catch (e) {
      setErr(friendlyError((e as Error).message, t))
      setBusy(false)
    }
  }
  return (
    <li>
      <div className="binding">
        <span className="binding-text">
          <span className="binding-name">{b.label}</span>
          <span className="help">{detail}</span>
        </span>
        <button type="button" className="btn quiet" onClick={remove} disabled={busy}>{busy ? t.common.removing : <>{t.common.remove}<span className="sr-only"> {b.label}</span></>}</button>
      </div>
      {err && <p className="error" role="alert">{err}</p>}
    </li>
  )
}

/** Chrome profiles (extension bindings) with a Remove action each. */
export function BindingList({ items, detail, onRemoved }: {
  items: BrowserBinding[]
  detail: (b: BrowserBinding) => string
  onRemoved: () => void
}) {
  return (
    <ul className="bindings">
      {items.map((b) => <BindingRow key={b.label} b={b} detail={detail(b)} onRemoved={onRemoved} />)}
    </ul>
  )
}
